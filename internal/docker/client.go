package docker

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"sync"
	"time"
)

// Client communicates with the Docker Engine over Unix socket or TCP.
type Client struct {
	mu         sync.RWMutex
	host       string
	socketPath string
	baseURL    string
	httpClient *http.Client
	hostPorts  hostPortCache
}

// NewClient creates a Docker Engine client from DOCKER_HOST or /var/run/docker.sock.
func NewClient() *Client {
	c := &Client{}
	host := os.Getenv("DOCKER_HOST")
	if host == "" {
		host = "unix:///var/run/docker.sock"
	}
	c.SetHost(host)
	return c
}

// SetHost updates the Docker Engine endpoint dynamically.
func (c *Client) SetHost(host string) {
	host = strings.TrimSpace(host)
	if host == "" {
		host = "unix:///var/run/docker.sock"
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	c.host = host

	if strings.HasPrefix(host, "unix://") {
		sock := strings.TrimPrefix(host, "unix://")
		c.socketPath = sock
		c.baseURL = "http://docker"
		c.httpClient = &http.Client{
			Transport: &http.Transport{
				DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
					return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", sock)
				},
			},
		}
		return
	}

	c.socketPath = ""
	c.baseURL = strings.TrimRight(strings.Replace(host, "tcp://", "http://", 1), "/")
	c.httpClient = &http.Client{Timeout: 15 * time.Second}
}

// GetHost returns the currently configured Docker endpoint.
func (c *Client) GetHost() string {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.host
}

func (c *Client) snapshot() (socketPath, baseURL string, hc *http.Client) {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.socketPath, c.baseURL, c.httpClient
}

func (c *Client) dialRaw(ctx context.Context) (net.Conn, error) {
	socketPath, baseURL, _ := c.snapshot()
	if socketPath != "" {
		return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "unix", socketPath)
	}
	u, err := url.Parse(baseURL)
	if err != nil {
		return nil, err
	}
	return (&net.Dialer{Timeout: 5 * time.Second}).DialContext(ctx, "tcp", u.Host)
}

func (c *Client) doJSON(ctx context.Context, method, path string, body any, out any) error {
	_, baseURL, hc := c.snapshot()
	var bodyReader io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		bodyReader = bytes.NewReader(b)
	}

	req, err := http.NewRequestWithContext(ctx, method, baseURL+path, bodyReader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}

	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return apiError(resp.StatusCode, msg)
	}
	if out != nil {
		return json.NewDecoder(resp.Body).Decode(out)
	}
	return nil
}

// Overview summarizes Docker engine and container counts.
type Overview struct {
	Available       bool   `json:"available"`
	Error           string `json:"error,omitempty"`
	ServerVersion   string `json:"serverVersion"`
	OperatingSystem string `json:"operatingSystem"`
	Architecture    string `json:"architecture"`
	ContainersTotal int    `json:"containersTotal"`
	Running         int    `json:"running"`
	Stopped         int    `json:"stopped"`
	Paused          int    `json:"paused"`
	Images          int    `json:"images"`
	MemTotalBytes   int64  `json:"memTotalBytes"`
	NCPU            int    `json:"ncpu"`
}

// ContainerSummary represents a simplified Docker container for UI listing.
type ContainerSummary struct {
	ID             string   `json:"id"`
	ShortID        string   `json:"shortId"`
	Name           string   `json:"name"`
	Image          string   `json:"image"`
	State          string   `json:"state"`
	Status         string   `json:"status"`
	Created        int64    `json:"created"`
	ComposeProject string   `json:"composeProject"`
	ComposeService string   `json:"composeService"`
	Ports          []string `json:"ports"`
	ImageID        string   `json:"imageId"`
	// With host networking Docker lists no ports: the TCP ports the image declares.
	HostPorts   []int `json:"hostPorts,omitempty"`
	hostNetwork bool
	// Host-side compose metadata, used for external projects and update checks.
	ComposeConfigFiles string `json:"composeConfigFiles,omitempty"`
	ComposeWorkingDir  string `json:"composeWorkingDir,omitempty"`
	// Hash of the service config the container was created from (to detect unapplied YAML edits).
	ComposeConfigHash string `json:"composeConfigHash,omitempty"`
	// Compose version that created the container: hashes from another version differ.
	ComposeVersion string `json:"composeVersion,omitempty"`
	// Networks the container is attached to (from NetworkSettings.Networks).
	Networks []ContainerNet `json:"networks"`
	// Mounts, so the detail page can draw its Storage rows without waiting for inspect.
	Mounts []ContainerMount `json:"mounts"`
	// A newer image exists for this container (from the last manual check, or already pulled).
	UpdateAvailable bool `json:"updateAvailable,omitempty"`
	// It was stopped on purpose: a non-zero exit code is not a crash.
	ManualStop bool `json:"manualStop,omitempty"`
}

// ContainerMount is one bind mount or volume of a container.
type ContainerMount struct {
	Source   string `json:"source"` // host path, or volume name
	Dest     string `json:"dest"`
	ReadOnly bool   `json:"ro"`
}

// ContainerNet is one network attachment of a container.
type ContainerNet struct {
	Name      string `json:"name"`
	NetworkID string `json:"networkId"`
	IP        string `json:"ip"`
}

// GetOverview fetches /info from Docker Engine.
func (c *Client) GetOverview(ctx context.Context) Overview {
	var raw struct {
		ServerVersion     string `json:"ServerVersion"`
		OperatingSystem   string `json:"OperatingSystem"`
		Architecture      string `json:"Architecture"`
		Containers        int    `json:"Containers"`
		ContainersRunning int    `json:"ContainersRunning"`
		ContainersPaused  int    `json:"ContainersPaused"`
		ContainersStopped int    `json:"ContainersStopped"`
		Images            int    `json:"Images"`
		MemTotal          int64  `json:"MemTotal"`
		NCPU              int    `json:"NCPU"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/info", nil, &raw); err != nil {
		return Overview{Available: false, Error: err.Error()}
	}
	return Overview{
		Available:       true,
		ServerVersion:   raw.ServerVersion,
		OperatingSystem: raw.OperatingSystem,
		Architecture:    raw.Architecture,
		ContainersTotal: raw.Containers,
		Running:         raw.ContainersRunning,
		Stopped:         raw.ContainersStopped,
		Paused:          raw.ContainersPaused,
		Images:          raw.Images,
		MemTotalBytes:   raw.MemTotal,
		NCPU:            raw.NCPU,
	}
}

// ListContainers returns all containers (running and stopped).
func (c *Client) ListContainers(ctx context.Context) ([]ContainerSummary, error) {
	var raw []struct {
		ID      string            `json:"Id"`
		Names   []string          `json:"Names"`
		Image   string            `json:"Image"`
		ImageID string            `json:"ImageID"`
		State   string            `json:"State"`
		Status  string            `json:"Status"`
		Created int64             `json:"Created"`
		Labels  map[string]string `json:"Labels"`
		Ports   []struct {
			PublicPort  int    `json:"PublicPort"`
			PrivatePort int    `json:"PrivatePort"`
			Type        string `json:"Type"`
		} `json:"Ports"`
		HostConfig struct {
			NetworkMode string `json:"NetworkMode"`
		} `json:"HostConfig"`
		NetworkSettings struct {
			Networks map[string]struct {
				NetworkID string `json:"NetworkID"`
				IPAddress string `json:"IPAddress"`
			} `json:"Networks"`
		} `json:"NetworkSettings"`
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/containers/json?all=1", nil, &raw); err != nil {
		return nil, err
	}

	out := make([]ContainerSummary, 0, len(raw))
	for _, item := range raw {
		name := ""
		if len(item.Names) > 0 {
			name = strings.TrimPrefix(item.Names[0], "/")
		}
		shortID := item.ID
		if len(shortID) > 12 {
			shortID = shortID[:12]
		}
		portSet := map[string]bool{}
		var ports []string
		for _, p := range item.Ports {
			if p.PrivatePort == 0 {
				continue
			}
			label := fmt.Sprintf("%d/%s", p.PrivatePort, p.Type)
			if p.PublicPort > 0 {
				label = fmt.Sprintf("%d→%d/%s", p.PublicPort, p.PrivatePort, p.Type)
			}
			if !portSet[label] {
				portSet[label] = true
				ports = append(ports, label)
			}
		}
		sort.Strings(ports)

		nets := make([]ContainerNet, 0, len(item.NetworkSettings.Networks))
		for nName, n := range item.NetworkSettings.Networks {
			nets = append(nets, ContainerNet{Name: nName, NetworkID: n.NetworkID, IP: n.IPAddress})
		}
		sort.Slice(nets, func(i, j int) bool { return nets[i].Name < nets[j].Name })

		mounts := make([]ContainerMount, 0, len(item.Mounts))
		for _, m := range item.Mounts {
			src := m.Source
			if m.Type == "volume" {
				src = m.Name
			}
			mounts = append(mounts, ContainerMount{Source: src, Dest: m.Destination, ReadOnly: !m.RW})
		}

		out = append(out, ContainerSummary{
			ID:             item.ID,
			ShortID:        shortID,
			Name:           name,
			Image:          item.Image,
			State:          strings.ToLower(item.State),
			Status:         item.Status,
			Created:        item.Created,
			ComposeProject: item.Labels["com.docker.compose.project"],
			ComposeService: item.Labels["com.docker.compose.service"],
			Ports:          ports,
			ImageID:        item.ImageID,
			hostNetwork:    item.HostConfig.NetworkMode == "host",

			ComposeConfigFiles: item.Labels["com.docker.compose.project.config_files"],
			ComposeWorkingDir:  item.Labels["com.docker.compose.project.working_dir"],
			ComposeConfigHash:  item.Labels["com.docker.compose.config-hash"],
			ComposeVersion:     item.Labels["com.docker.compose.version"],
			Networks:           nets,
			Mounts:             mounts,
		})
	}
	return out, nil
}

// ContainerAction runs start, stop, restart, or remove on a container. Stopping gives it
// the time it was created with (stop_grace_period, 10 seconds by default).
func (c *Client) ContainerAction(ctx context.Context, id, action string) error {
	id = url.PathEscape(id)
	switch action {
	case "start":
		return c.doJSON(ctx, http.MethodPost, "/containers/"+id+"/start", nil, nil)
	case "stop":
		return c.doJSON(ctx, http.MethodPost, "/containers/"+id+"/stop", nil, nil)
	case "restart":
		return c.doJSON(ctx, http.MethodPost, "/containers/"+id+"/restart", nil, nil)
	case "remove":
		return c.doJSON(ctx, http.MethodDelete, "/containers/"+id+"?force=1", nil, nil)
	default:
		return fmt.Errorf("unsupported action: %s", action)
	}
}

// InspectContainer returns selected inspect details (env, mounts, network, tty).
func (c *Client) InspectContainer(ctx context.Context, id string) (map[string]any, error) {
	var raw map[string]any
	if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &raw); err != nil {
		return nil, err
	}
	return raw, nil
}

// RestartPolicy returns "no", "on-failure", "always" or "unless-stopped".
func (c *Client) RestartPolicy(ctx context.Context, id string) (string, error) {
	var d struct {
		HostConfig struct{ RestartPolicy struct{ Name string } }
	}
	err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &d)
	return d.HostConfig.RestartPolicy.Name, err
}

// OpenLogsStream opens a follow log stream and indicates whether the container uses TTY.
func (c *Client) OpenLogsStream(ctx context.Context, id string, tail int, since string) (io.ReadCloser, bool, error) {
	insp, err := c.InspectContainer(ctx, id)
	tty := false
	if err == nil {
		if cfg, ok := insp["Config"].(map[string]any); ok {
			if b, ok := cfg["Tty"].(bool); ok {
				tty = b
			}
		}
	}

	_, baseURL, hc := c.snapshot()
	path := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&follow=1&timestamps=1&tail=%d", url.PathEscape(id), tail)
	if since != "" {
		path += "&since=" + url.QueryEscape(since)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return nil, tty, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, tty, err
	}
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		_ = resp.Body.Close()
		return nil, tty, apiError(resp.StatusCode, msg)
	}
	return resp.Body, tty, nil
}

// LastLogs returns the end of a container's log as plain text, nothing newer than until:
// a container that restarts by itself is soon writing again.
func (c *Client) LastLogs(ctx context.Context, id string, lines int, until time.Time) (string, error) {
	insp, err := c.InspectContainer(ctx, id)
	if err != nil {
		return "", err
	}
	cfg, _ := insp["Config"].(map[string]any)
	tty, _ := cfg["Tty"].(bool)

	_, baseURL, hc := c.snapshot()
	path := fmt.Sprintf("/containers/%s/logs?stdout=1&stderr=1&tail=%d&until=%d.%09d", url.PathEscape(id), lines, until.Unix(), until.Nanosecond())
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+path, nil)
	if err != nil {
		return "", err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return "", apiError(resp.StatusCode, msg)
	}
	var out strings.Builder
	err = ReadDemuxedLogs(io.LimitReader(resp.Body, 4<<20), tty, func(chunk []byte) error {
		out.Write(chunk)
		return nil
	})
	if err != nil && err != io.EOF {
		return "", err
	}
	return out.String(), nil
}

// ReadDemuxedLogs reads Docker's 8-byte multiplexed stdout/stderr frames and writes clean lines to onChunk.
func ReadDemuxedLogs(r io.Reader, tty bool, onChunk func([]byte) error) error {
	if tty {
		buf := make([]byte, 4096)
		for {
			n, err := r.Read(buf)
			if n > 0 {
				if cbErr := onChunk(buf[:n]); cbErr != nil {
					return cbErr
				}
			}
			if err != nil {
				return err
			}
		}
	}

	header := make([]byte, 8)
	for {
		if _, err := io.ReadFull(r, header); err != nil {
			return err
		}
		size := binary.BigEndian.Uint32(header[4:8])
		if size == 0 {
			continue
		}
		payload := make([]byte, size)
		if _, err := io.ReadFull(r, payload); err != nil {
			return err
		}
		if err := onChunk(payload); err != nil {
			return err
		}
	}
}

// StartExec creates and attaches to an interactive TTY exec session inside a container.
func (c *Client) StartExec(ctx context.Context, containerID, shell string) (execID string, conn net.Conn, reader *bufio.Reader, err error) {
	cmd := []string{shell}
	if shell == "" {
		// Pick the best shell inside the container: bash if present, else sh.
		cmd = []string{"/bin/sh", "-c", "if command -v bash >/dev/null 2>&1; then exec bash; else exec sh; fi"}
	}
	var createResp struct {
		ID string `json:"Id"`
	}
	createBody := map[string]any{
		"AttachStdin":  true,
		"AttachStdout": true,
		"AttachStderr": true,
		"Tty":          true,
		"Cmd":          cmd,
	}
	if err := c.doJSON(ctx, http.MethodPost, "/containers/"+url.PathEscape(containerID)+"/exec", createBody, &createResp); err != nil {
		return "", nil, nil, err
	}

	rawConn, err := c.dialRaw(ctx)
	if err != nil {
		return "", nil, nil, err
	}

	startPayload, _ := json.Marshal(map[string]any{"Detach": false, "Tty": true})
	httpReq := fmt.Sprintf(
		"POST /exec/%s/start HTTP/1.1\r\nHost: docker\r\nContent-Type: application/json\r\nConnection: Upgrade\r\nUpgrade: tcp\r\nContent-Length: %d\r\n\r\n%s",
		url.PathEscape(createResp.ID),
		len(startPayload),
		string(startPayload),
	)
	if _, err := rawConn.Write([]byte(httpReq)); err != nil {
		_ = rawConn.Close()
		return "", nil, nil, err
	}

	br := bufio.NewReader(rawConn)
	resp, err := http.ReadResponse(br, &http.Request{Method: http.MethodPost})
	if err != nil {
		_ = rawConn.Close()
		return "", nil, nil, err
	}
	if resp.StatusCode != http.StatusSwitchingProtocols && resp.StatusCode != http.StatusOK {
		_ = rawConn.Close()
		return "", nil, nil, fmt.Errorf("exec attach failed: %s", resp.Status)
	}

	return createResp.ID, rawConn, br, nil
}

// ResizeExec resizes an active TTY exec session.
func (c *Client) ResizeExec(ctx context.Context, execID string, rows, cols int) error {
	if rows <= 0 || cols <= 0 {
		return nil
	}
	path := fmt.Sprintf("/exec/%s/resize?h=%d&w=%d", url.PathEscape(execID), rows, cols)
	return c.doJSON(ctx, http.MethodPost, path, nil, nil)
}

// ImageSummary represents a Docker image.
type ImageSummary struct {
	ID         string   `json:"id"`
	ShortID    string   `json:"shortId"`
	RepoTags   []string `json:"repoTags"`
	Size       int64    `json:"size"`
	Created    int64    `json:"created"`
	Containers int64    `json:"containers"`
	// Registry digests (repo@sha256:…) the image was pulled as; empty for locally built images.
	RepoDigests []string `json:"-"`
	// Filled by the API layer from the last manual update check (see image_updates.go).
	Update      string `json:"update,omitempty"` // available | current | failed | local
	UpdateError string `json:"updateError,omitempty"`
}

// NetworkSummary represents a Docker network. Containers is filled by the API
// layer from container NetworkSettings, because /networks does not list them.
type NetworkSummary struct {
	ID         string         `json:"id"`
	Name       string         `json:"name"`
	Driver     string         `json:"driver"`
	Scope      string         `json:"scope"`
	Internal   bool           `json:"internal"`
	Created    string         `json:"created"`
	Subnet     string         `json:"subnet"`
	Gateway    string         `json:"gateway"`
	Project    string         `json:"project"`
	System     bool           `json:"system"`
	Containers []NetContainer `json:"containers"`
}

// NetContainer is a container attached to a network.
type NetContainer struct {
	ID    string `json:"id"`
	Name  string `json:"name"`
	IP    string `json:"ip"`
	State string `json:"state"`
}

// SystemNetworks cannot be removed.
var SystemNetworks = map[string]bool{"bridge": true, "host": true, "none": true}

// ListImages returns all local Docker images.
func (c *Client) ListImages(ctx context.Context) ([]ImageSummary, error) {
	var raw []struct {
		ID          string   `json:"Id"`
		RepoTags    []string `json:"RepoTags"`
		RepoDigests []string `json:"RepoDigests"`
		Size        int64    `json:"Size"`
		Created     int64    `json:"Created"`
		Containers  int64    `json:"Containers"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/images/json", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]ImageSummary, 0, len(raw))
	for _, img := range raw {
		short := strings.TrimPrefix(img.ID, "sha256:")
		if len(short) > 12 {
			short = short[:12]
		}
		tags := img.RepoTags
		if len(tags) == 0 {
			tags = []string{"<none>:<none>"}
		}
		out = append(out, ImageSummary{
			ID:         img.ID,
			ShortID:    short,
			RepoTags:   tags,
			Size:       img.Size,
			Created:    img.Created,
			Containers: img.Containers,

			RepoDigests: img.RepoDigests,
		})
	}
	return out, nil
}

// RemoveImage deletes an image by ID.
func (c *Client) RemoveImage(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/images/"+url.PathEscape(id)+"?force=1", nil, nil)
}

// PruneImages removes dangling/unused images and returns reclaimed bytes.
func (c *Client) PruneImages(ctx context.Context) (int64, error) {
	var res struct {
		SpaceReclaimed int64 `json:"SpaceReclaimed"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/images/prune", nil, &res); err != nil {
		return 0, err
	}
	return res.SpaceReclaimed, nil
}

// PullImage pulls an image. Without a tag Docker would download every tag, so :latest is added.
func (c *Client) PullImage(ctx context.Context, ref string) error {
	_, baseURL, hc := c.snapshot()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/images/create?fromImage="+url.QueryEscape(NormalizeRef(ref)), nil)
	if err != nil {
		return err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return fmt.Errorf("pull failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	// The status is sent before the download starts; what fails later is in the stream.
	dec := json.NewDecoder(resp.Body)
	for {
		var line struct {
			Error string `json:"error"`
		}
		if err := dec.Decode(&line); err == io.EOF {
			return nil
		} else if err != nil {
			return fmt.Errorf("the download was interrupted: %w", err)
		}
		if line.Error != "" {
			return errors.New(line.Error)
		}
	}
}

// ListNetworks returns Docker networks (without attached containers).
func (c *Client) ListNetworks(ctx context.Context) ([]NetworkSummary, error) {
	var raw []struct {
		ID       string            `json:"Id"`
		Name     string            `json:"Name"`
		Driver   string            `json:"Driver"`
		Scope    string            `json:"Scope"`
		Internal bool              `json:"Internal"`
		Created  string            `json:"Created"`
		Labels   map[string]string `json:"Labels"`
		IPAM     struct {
			Config []struct {
				Subnet  string `json:"Subnet"`
				Gateway string `json:"Gateway"`
			} `json:"Config"`
		} `json:"IPAM"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/networks", nil, &raw); err != nil {
		return nil, err
	}
	out := make([]NetworkSummary, 0, len(raw))
	for _, n := range raw {
		var subnets, gateways []string
		for _, cfg := range n.IPAM.Config {
			if cfg.Subnet != "" {
				subnets = append(subnets, cfg.Subnet)
			}
			if cfg.Gateway != "" {
				gateways = append(gateways, cfg.Gateway)
			}
		}
		out = append(out, NetworkSummary{
			ID:         n.ID,
			Name:       n.Name,
			Driver:     n.Driver,
			Scope:      n.Scope,
			Internal:   n.Internal,
			Created:    n.Created,
			Subnet:     strings.Join(subnets, ", "),
			Gateway:    strings.Join(gateways, ", "),
			Project:    n.Labels["com.docker.compose.project"],
			System:     SystemNetworks[n.Name],
			Containers: []NetContainer{},
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil
}

// CreateNetwork creates a user-defined network. subnet/gateway are optional.
func (c *Client) CreateNetwork(ctx context.Context, name, driver, subnet, gateway string, internal bool) error {
	if driver == "" {
		driver = "bridge"
	}
	body := map[string]any{
		"Name":           name,
		"Driver":         driver,
		"Internal":       internal,
		"CheckDuplicate": true,
	}
	if subnet != "" {
		cfg := map[string]string{"Subnet": subnet}
		if gateway != "" {
			cfg["Gateway"] = gateway
		}
		body["IPAM"] = map[string]any{"Driver": "default", "Config": []map[string]string{cfg}}
	}
	return c.doJSON(ctx, http.MethodPost, "/networks/create", body, nil)
}

// RemoveNetwork deletes a network by ID or name.
func (c *Client) RemoveNetwork(ctx context.Context, id string) error {
	return c.doJSON(ctx, http.MethodDelete, "/networks/"+url.PathEscape(id), nil, nil)
}

// ContainerStats is a one-shot resource sample for a running container.
type ContainerStats struct {
	CPUPercent float64 `json:"cpuPercent"`
	MemUsage   int64   `json:"memUsage"`
	MemLimit   int64   `json:"memLimit"`
}

// apiError turns a Docker Engine error body ({"message": "..."}) into a short readable error.
func apiError(status int, body []byte) error {
	var e struct {
		Message string `json:"message"`
	}
	msg := strings.TrimSpace(string(body))
	if json.Unmarshal(body, &e) == nil && e.Message != "" {
		msg = e.Message
	}
	if msg == "" {
		msg = http.StatusText(status)
	}
	if len(msg) > 0 {
		msg = strings.ToUpper(msg[:1]) + msg[1:]
	}
	return errors.New(msg)
}

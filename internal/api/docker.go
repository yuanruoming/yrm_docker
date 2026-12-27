package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gorilla/websocket"
	"yrm_docker/internal/docker"
)

// wsReadLimit caps one message from the browser; pasted text arrives as a single message.
const wsReadLimit = 1 << 20

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin:     checkWSOrigin,
}

func (s *Server) handleDockerOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	overview := s.docker.GetOverview(ctx)
	var stopped []docker.ContainerSummary
	if overview.Available {
		if containers, err := s.docker.ListContainers(ctx); err == nil {
			for _, c := range containers {
				if c.State != "running" {
					stopped = append(stopped, c)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"overview": overview,
		"stopped":  stopped,
	})
}

func (s *Server) handleDockerContainers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	s.annotateContainers(ctx, list)
	s.docker.FillHostPorts(ctx, list)
	writeJSON(w, http.StatusOK, map[string]any{"containers": list})
}

func (s *Server) handleDockerInspect(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	raw, err := s.docker.InspectContainer(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, raw)
}

func (s *Server) handleDockerContainerAction(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	action := pathParam(r, "action")
	// Some containers need minutes to stop. Closing the page must not cut a restart in half.
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 5*time.Minute)
	defer cancel()

	if s.inBackup(ctx, id) {
		writeJSON(w, http.StatusConflict, map[string]string{"error": errBackupRunning.Error()})
		return
	}
	if err := s.docker.ContainerAction(ctx, id, action); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

var sinceRe = regexp.MustCompile(`^\d{1,12}(\.\d{1,9})?$`)

func (s *Server) handleDockerLogsWS(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	tail := 200
	if t, err := strconv.Atoi(r.URL.Query().Get("tail")); err == nil && t > 0 && t <= 2000 {
		tail = t
	}
	// since: continue after cached lines ("seconds.nanoseconds").
	since := r.URL.Query().Get("since")
	if !sinceRe.MatchString(since) {
		since = ""
	} else {
		tail = 2000
	}

	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer wsConn.Close()
	wsConn.SetReadLimit(wsReadLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Close stream when client disconnects.
	go func() {
		for {
			if _, _, err := wsConn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	stream, tty, err := s.docker.OpenLogsStream(ctx, id, tail, since)
	if err != nil {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("[error] "+err.Error()+"\n"))
		return
	}
	defer stream.Close()

	_ = docker.ReadDemuxedLogs(stream, tty, func(chunk []byte) error {
		return wsConn.WriteMessage(websocket.TextMessage, chunk)
	})
}

func (s *Server) handleDockerExecWS(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	// Default "auto": bash when the image has it, otherwise sh.
	shell := strings.TrimSpace(r.URL.Query().Get("shell"))
	if shell != "/bin/bash" && shell != "/bin/sh" {
		shell = ""
	}

	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer wsConn.Close()
	wsConn.SetReadLimit(wsReadLimit)

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	execID, rawConn, br, err := s.docker.StartExec(ctx, id, shell)
	if err != nil {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("\r\n[exec error] "+err.Error()+"\r\n"))
		return
	}
	defer rawConn.Close()

	// Container TTY -> WebSocket
	go func() {
		defer cancel()
		// The loop below only notices that the shell ended when the socket closes.
		defer func() {
			bye := websocket.FormatCloseMessage(websocket.CloseNormalClosure, "")
			_ = wsConn.WriteControl(websocket.CloseMessage, bye, time.Now().Add(time.Second))
			_ = wsConn.Close()
		}()
		buf := make([]byte, 4096)
		for {
			n, err := br.Read(buf)
			if n > 0 {
				if writeErr := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// WebSocket -> Container TTY (plus resize control messages)
	for {
		msgType, data, err := wsConn.ReadMessage()
		if err != nil {
			break
		}
		if msgType == websocket.TextMessage && len(data) > 0 && data[0] == '{' {
			var ctrl struct {
				Type string `json:"type"`
				Rows int    `json:"rows"`
				Cols int    `json:"cols"`
			}
			if json.Unmarshal(data, &ctrl) == nil && ctrl.Type == "resize" {
				_ = s.docker.ResizeExec(ctx, execID, ctrl.Rows, ctrl.Cols)
				continue
			}
		}
		if _, err := rawConn.Write(data); err != nil {
			break
		}
	}
}

func (s *Server) handleDockerImages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	images, err := s.docker.ListImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	// /images/json reports Containers as -1 unless asked to compute it; count from containers instead.
	if containers, err := s.docker.ListContainers(ctx); err == nil {
		used := map[string]int64{}
		for _, c := range containers {
			used[c.ImageID]++
		}
		for i := range images {
			images[i].Containers = used[images[i].ID]
		}
	}
	s.annotateImages(ctx, images)
	writeJSON(w, http.StatusOK, map[string]any{"images": images, "lastChecked": s.store.ImageUpdatesCheckedAt()})
}

func (s *Server) handleDockerPullImage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Image string `json:"image"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Image) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "image reference required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Minute)
	defer cancel()

	if err := s.docker.PullImage(ctx, strings.TrimSpace(body.Image)); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerRemoveImage(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := s.docker.RemoveImage(ctx, id); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerPruneImages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	reclaimed, err := s.docker.PruneImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reclaimed": reclaimed})
}

// handleDockerDiskUsage returns `docker system df` totals for the Overview storage card.
func (s *Server) handleDockerDiskUsage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 60*time.Second)
	defer cancel()

	du, err := s.docker.GetDiskUsage(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, du)
}

// handleDockerCleanup prunes the chosen kinds of unused objects. Stopped containers go
// first so the images they held can be freed in the same run.
func (s *Server) handleDockerCleanup(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Targets []string `json:"targets"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	want := map[string]bool{}
	for _, t := range body.Targets {
		want[t] = true
	}
	end, err := s.beginCleanup()
	if err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	defer end()
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Minute)
	defer cancel()

	var total int64
	var errs []string
	for _, kind := range []string{"containers", "images", "buildcache", "volumes"} {
		if !want[kind] {
			continue
		}
		n, err := s.docker.Prune(ctx, kind)
		if err != nil {
			errs = append(errs, kind+": "+err.Error())
			continue
		}
		total += n
	}
	if len(errs) > 0 && total == 0 {
		writeJSON(w, http.StatusBadGateway, map[string]any{"error": strings.Join(errs, "; ")})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reclaimed": total, "errors": errs})
}

func (s *Server) handleDockerNetworks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	networks, err := s.docker.ListNetworks(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	containers, _ := s.docker.ListContainers(ctx)

	// /networks does not report attachments; derive them from each container.
	byID := make(map[string]int, len(networks))
	byName := make(map[string]int, len(networks))
	for i, n := range networks {
		byID[n.ID] = i
		byName[n.Name] = i
	}

	type portEntry struct {
		HostPort      int    `json:"hostPort"`
		ContainerPort int    `json:"containerPort"`
		Protocol      string `json:"protocol"`
		Mapping       string `json:"mapping"`
		Container     string `json:"container"`
		Project       string `json:"project"`
		State         string `json:"state"`
	}
	ports := []portEntry{}
	for _, c := range containers {
		for _, cn := range c.Networks {
			idx, ok := byID[cn.NetworkID]
			if !ok {
				idx, ok = byName[cn.Name]
			}
			if !ok {
				continue
			}
			networks[idx].Containers = append(networks[idx].Containers, docker.NetContainer{
				ID: c.ID, Name: c.Name, IP: cn.IP, State: c.State,
			})
		}
		for _, p := range c.Ports {
			// "8080→80/tcp"
			hostPart, rest, ok := strings.Cut(p, "→")
			if !ok {
				continue
			}
			ctrPart, proto, _ := strings.Cut(rest, "/")
			hp, _ := strconv.Atoi(hostPart)
			cp, _ := strconv.Atoi(ctrPart)
			ports = append(ports, portEntry{
				HostPort: hp, ContainerPort: cp, Protocol: proto, Mapping: p,
				Container: c.Name, Project: c.ComposeProject, State: c.State,
			})
		}
	}
	for i := range networks {
		sort.Slice(networks[i].Containers, func(a, b int) bool {
			return networks[i].Containers[a].Name < networks[i].Containers[b].Name
		})
	}
	sort.Slice(ports, func(i, j int) bool {
		if ports[i].HostPort != ports[j].HostPort {
			return ports[i].HostPort < ports[j].HostPort
		}
		return ports[i].Protocol < ports[j].Protocol
	})

	writeJSON(w, http.StatusOK, map[string]any{
		"networks": networks,
		"ports":    ports,
	})
}

var networkNameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,62}$`)

func (s *Server) handleDockerCreateNetwork(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name     string `json:"name"`
		Driver   string `json:"driver"`
		Subnet   string `json:"subnet"`
		Gateway  string `json:"gateway"`
		Internal bool   `json:"internal"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	name := strings.TrimSpace(body.Name)
	if !networkNameRe.MatchString(name) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid network name (letters, digits, _ . - only)"})
		return
	}
	driver := strings.TrimSpace(body.Driver)
	if driver != "" && driver != "bridge" && driver != "macvlan" && driver != "ipvlan" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported driver"})
		return
	}
	subnet := strings.TrimSpace(body.Subnet)
	gateway := strings.TrimSpace(body.Gateway)
	if subnet != "" {
		if _, _, err := net.ParseCIDR(subnet); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid subnet, use CIDR like 172.30.0.0/16"})
			return
		}
	}
	if gateway != "" && (subnet == "" || net.ParseIP(gateway) == nil) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "gateway needs a valid IP and a subnet"})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	if err := s.docker.CreateNetwork(ctx, name, driver, subnet, gateway, body.Internal); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerRemoveNetwork(w http.ResponseWriter, r *http.Request) {
	id := pathParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	networks, err := s.docker.ListNetworks(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	var target *docker.NetworkSummary
	for i := range networks {
		if networks[i].ID == id || networks[i].Name == id {
			target = &networks[i]
			break
		}
	}
	if target == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "network not found"})
		return
	}
	if target.System {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "built-in networks cannot be deleted"})
		return
	}
	if containers, err := s.docker.ListContainers(ctx); err == nil {
		for _, c := range containers {
			for _, cn := range c.Networks {
				if cn.NetworkID == target.ID || cn.Name == target.Name {
					writeJSON(w, http.StatusConflict, map[string]string{"error": "network is in use by " + c.Name})
					return
				}
			}
		}
	}
	if err := s.docker.RemoveNetwork(ctx, target.ID); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// handleDockerStatsStream pushes live usage as Server-Sent Events while a Docker page needs it:
//
//	event "host"       every second: whole-host CPU % and memory
//	event "containers" every 2 seconds: per running container CPU % and memory
//
// Container numbers come from Docker's own streaming stats (one stream per container),
// which is far cheaper than asking for a fresh one-shot sample each time.
func (s *Server) handleDockerStatsStream(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // keep nginx / NPM from buffering
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx, cancelAll := context.WithCancel(r.Context())
	defer cancelAll()

	type statEntry struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Project string `json:"project"`
		docker.ContainerStats
	}
	var mu sync.Mutex
	latest := map[string]statEntry{}
	streams := map[string]context.CancelFunc{}

	syncContainers := func() {
		lctx, lcancel := context.WithTimeout(ctx, 5*time.Second)
		list, err := s.docker.ListContainers(lctx)
		lcancel()
		if err != nil {
			return
		}
		running := map[string]bool{}
		for _, c := range list {
			if c.State != "running" {
				continue
			}
			running[c.ID] = true
			if _, ok := streams[c.ID]; ok {
				continue
			}
			cctx, ccancel := context.WithCancel(ctx)
			streams[c.ID] = ccancel
			c := c
			go func() {
				_ = s.docker.StreamContainerStats(cctx, c.ID, func(st docker.ContainerStats) {
					mu.Lock()
					latest[c.ID] = statEntry{ID: c.ID, Name: c.Name, Project: c.ComposeProject, ContainerStats: st}
					mu.Unlock()
				})
			}()
		}
		for id, cancel := range streams {
			if !running[id] {
				cancel()
				delete(streams, id)
				mu.Lock()
				delete(latest, id)
				mu.Unlock()
			}
		}
	}

	send := func(event string, v any) bool {
		b, err := json.Marshal(v)
		if err != nil {
			return true
		}
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		flusher.Flush()
		return true
	}

	sendContainers := func() bool {
		mu.Lock()
		out := make([]statEntry, 0, len(latest))
		for _, e := range latest {
			out = append(out, e)
		}
		mu.Unlock()
		sort.Slice(out, func(i, j int) bool { return out[i].CPUPercent > out[j].CPUPercent })
		return send("containers", out)
	}

	syncContainers()
	prevBusy, prevTotal, _ := docker.HostCPUTimes()

	// First numbers as soon as the streams answer, instead of after a full tick.
	select {
	case <-ctx.Done():
		return
	case <-time.After(400 * time.Millisecond):
	}
	mu.Lock()
	early := len(latest) > 0
	mu.Unlock()
	if early && !sendContainers() {
		return
	}
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for n := 1; ; n++ {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}

		host := map[string]any{}
		if busy, total, err := docker.HostCPUTimes(); err == nil {
			if total > prevTotal {
				host["cpu"] = float64(busy-prevBusy) / float64(total-prevTotal) * 100
			}
			prevBusy, prevTotal = busy, total
		}
		if used, total, err := docker.HostMemory(); err == nil {
			host["memUsed"] = used
			host["memTotal"] = total
		}
		if !send("host", host) {
			return
		}

		if n == 1 || n%2 == 0 {
			if !sendContainers() {
				return
			}
		}
		if n%5 == 0 {
			syncContainers()
		}
	}
}

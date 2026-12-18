package docker

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// SelfInfo describes the container yrm_docker itself runs in.
type SelfInfo struct {
	ID             string
	Name           string
	ImageID        string
	ImageRef       string // as written in the compose file, e.g. ghcr.io/a/b:1
	ComposeProject string
	// Folder of yrm_docker's own compose project (same path on the host and inside).
	ComposeWorkingDir string
	Env               []string
	Mounts            []mountSpec
}

type mountSpec struct {
	Type     string `json:"Type"`
	Source   string `json:"Source"`
	Target   string `json:"Target"`
	ReadOnly bool   `json:"ReadOnly"`
}

var (
	selfMu     sync.Mutex
	selfCached *SelfInfo
	reContID   = regexp.MustCompile(`/containers/([0-9a-f]{64})/`)
)

// candidateSelfIDs returns possible IDs/names of our own container:
// the 64-hex ID from /proc/self/mountinfo, then the hostname (short ID by default).
func candidateSelfIDs() []string {
	var out []string
	if b, err := os.ReadFile("/proc/self/mountinfo"); err == nil {
		if m := reContID.FindSubmatch(b); m != nil {
			out = append(out, string(m[1]))
		}
	}
	if h, err := os.Hostname(); err == nil && h != "" {
		out = append(out, h)
	}
	return out
}

// Self inspects and caches the container yrm_docker runs in. Returns an error when
// not running in a container (e.g. local development).
func (c *Client) Self(ctx context.Context) (*SelfInfo, error) {
	selfMu.Lock()
	defer selfMu.Unlock()
	if selfCached != nil {
		return selfCached, nil
	}

	var raw struct {
		ID     string `json:"Id"`
		Name   string `json:"Name"`
		Image  string `json:"Image"`
		Config struct {
			Env    []string          `json:"Env"`
			Image  string            `json:"Image"`
			Labels map[string]string `json:"Labels"`
		} `json:"Config"`
		Mounts []struct {
			Type        string `json:"Type"`
			Name        string `json:"Name"`
			Source      string `json:"Source"`
			Destination string `json:"Destination"`
			RW          bool   `json:"RW"`
		} `json:"Mounts"`
	}
	var lastErr error = fmt.Errorf("not running inside a container")
	found := false
	for _, id := range candidateSelfIDs() {
		if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &raw); err != nil {
			lastErr = err
			continue
		}
		found = true
		break
	}
	if !found {
		return nil, lastErr
	}

	info := &SelfInfo{
		ID:                raw.ID,
		Name:              strings.TrimPrefix(raw.Name, "/"),
		ImageID:           raw.Image,
		ImageRef:          raw.Config.Image,
		ComposeProject:    raw.Config.Labels["com.docker.compose.project"],
		ComposeWorkingDir: raw.Config.Labels["com.docker.compose.project.working_dir"],
		Env:               raw.Config.Env,
	}
	for _, m := range raw.Mounts {
		switch m.Type {
		case "bind":
			info.Mounts = append(info.Mounts, mountSpec{Type: "bind", Source: m.Source, Target: m.Destination, ReadOnly: !m.RW})
		case "volume":
			info.Mounts = append(info.Mounts, mountSpec{Type: "volume", Source: m.Name, Target: m.Destination, ReadOnly: !m.RW})
		}
	}
	selfCached = info
	return info, nil
}

// HelperSpec describes a short-lived container that runs a shell script with the
// same image, environment and mounts as yrm_docker itself.
type HelperSpec struct {
	Name       string
	Script     string
	WorkingDir string
	ExtraEnv   []string
}

// HelperLabel marks short-lived helper containers (self-update).
const HelperLabel = "yrm_docker.role"

// RunHelper creates and starts an auto-removed helper container cloned from self.
// It is not part of any compose project, so recreating yrm_docker does not touch it.
func (c *Client) RunHelper(ctx context.Context, self *SelfInfo, spec HelperSpec) (string, error) {
	env := append([]string{}, self.Env...)
	env = append(env, spec.ExtraEnv...)
	body := map[string]any{
		"Image":      self.ImageID,
		"Entrypoint": []string{"sh", "-c"},
		"Cmd":        []string{spec.Script},
		"Env":        env,
		"WorkingDir": spec.WorkingDir,
		"Labels":     map[string]string{HelperLabel: "helper"},
		// The image's health check probes the panel, which a helper does not run.
		"Healthcheck": map[string]any{"Test": []string{"NONE"}},
		"HostConfig": map[string]any{
			"AutoRemove": true,
			"Mounts":     self.Mounts,
		},
	}
	name := spec.Name
	if name == "" {
		name = fmt.Sprintf("yrm_docker-helper-%d", time.Now().Unix())
	}
	var created struct {
		ID string `json:"Id"`
	}
	if err := c.doJSON(ctx, http.MethodPost, "/containers/create?name="+url.QueryEscape(name), body, &created); err != nil {
		return "", err
	}
	if err := c.doJSON(ctx, http.MethodPost, "/containers/"+url.PathEscape(created.ID)+"/start", nil, nil); err != nil {
		_ = c.doJSON(ctx, http.MethodDelete, "/containers/"+url.PathEscape(created.ID)+"?force=1", nil, nil)
		return "", err
	}
	return created.ID, nil
}

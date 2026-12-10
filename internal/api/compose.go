package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
)

type flushWriter struct {
	w       http.ResponseWriter
	flusher http.Flusher
}

func (fw *flushWriter) Write(p []byte) (int, error) {
	n, err := fw.w.Write(p)
	if fw.flusher != nil {
		fw.flusher.Flush()
	}
	return n, err
}

func (s *Server) getDefaultComposeRoot() string {
	settings, err := s.store.GetPublicSettings()
	if err == nil {
		if v := strings.TrimSpace(settings["default_compose_root"]); v != "" && s.compose.IsAllowedPath(v) {
			return filepath.Clean(v)
		}
	}
	return s.compose.Roots[0]
}

func (s *Server) handleComposeSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"roots":       s.compose.Roots,
		"defaultRoot": s.getDefaultComposeRoot(),
		"dockerHost":  s.docker.GetHost(),
	})
}

func (s *Server) handleUpdateComposeSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		DefaultRoot string `json:"defaultRoot"`
		DockerHost  string `json:"dockerHost"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if strings.TrimSpace(body.DefaultRoot) != "" {
		target := filepath.Clean(strings.TrimSpace(body.DefaultRoot))
		if !s.compose.IsAllowedPath(target) {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path outside allowed stack roots"})
			return
		}
		if err := s.store.SetSetting("default_compose_root", target); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save default root"})
			return
		}
	}
	if strings.TrimSpace(body.DockerHost) != "" {
		host := strings.TrimSpace(body.DockerHost)
		if host != s.docker.GetHost() {
			// A wrong address would cut the whole Docker window off: try it first.
			ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
			err := docker.CheckHost(ctx, host)
			cancel()
			if err != nil {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Cannot reach Docker at " + host + ": " + err.Error()})
				return
			}
		}
		if err := s.store.SetSetting("docker_host", host); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save docker host"})
			return
		}
		s.docker.SetHost(host)
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"defaultRoot": s.getDefaultComposeRoot(),
		"dockerHost":  s.docker.GetHost(),
	})
}

func (s *Server) handleComposeBrowse(w http.ResponseWriter, r *http.Request) {
	dir := strings.TrimSpace(r.URL.Query().Get("path"))
	if dir == "" {
		dir = s.getDefaultComposeRoot()
	}
	dir = filepath.Clean(dir)
	dirs, err := s.compose.Browse(dir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"path":  dir,
		"roots": s.compose.Roots,
		"dirs":  dirs,
	})
}

func (s *Server) handleComposeMkdir(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	target := filepath.Clean(strings.TrimSpace(body.Path))
	if err := s.compose.Mkdir(target); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"path": target})
}

func (s *Server) handleComposeProjects(w http.ResponseWriter, r *http.Request) {
	projects, err := s.compose.ScanProjects()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	containers, _ := s.docker.ListContainers(ctx)

	type counts struct {
		running     int
		total       int
		configFiles string
	}
	byProject := map[string]counts{}
	for _, c := range containers {
		p := strings.ToLower(strings.TrimSpace(c.ComposeProject))
		if p == "" {
			continue
		}
		cur := byProject[p]
		cur.total++
		if cur.configFiles == "" {
			cur.configFiles = c.ComposeConfigFiles
		}
		if c.State == "running" {
			cur.running++
		}
		byProject[p] = cur
	}

	seen := map[string]bool{}
	for i := range projects {
		pName := projects[i].Name
		seen[pName] = true
		if c, ok := byProject[pName]; ok && c.total > 0 {
			projects[i].Running = c.running
			projects[i].Total = c.total
			if c.running == c.total {
				projects[i].Status = "running"
			} else if c.running > 0 {
				projects[i].Status = "partial"
			} else {
				projects[i].Status = "stopped"
			}
		}
	}

	// Include running/stopped Compose projects created outside scanned roots (marked external).
	for pName, c := range byProject {
		if seen[pName] {
			continue
		}
		status := "stopped"
		if c.running == c.total && c.total > 0 {
			status = "running"
		} else if c.running > 0 {
			status = "partial"
		}
		projects = append(projects, compose.Project{
			Name:        pName,
			Dir:         "",
			File:        "",
			Status:      status,
			Running:     c.running,
			Total:       c.total,
			ConfigFiles: c.configFiles,
		})
	}

	if self, err := s.docker.Self(ctx); err == nil && self.ComposeProject != "" {
		for i := range projects {
			if strings.EqualFold(projects[i].Name, self.ComposeProject) {
				projects[i].Self = true
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"projects":    projects,
		"roots":       s.compose.Roots,
		"defaultRoot": s.getDefaultComposeRoot(),
	})
}

func (s *Server) handleComposeReadFile(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("dir")))
	filename, content, err := s.compose.ReadYAML(dir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"dir":      dir,
		"filename": filename,
		"content":  content,
	})
}

func (s *Server) handleComposeSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir      string `json:"dir"`
		Filename string `json:"filename"`
		Content  string `json:"content"`
		Mode     string `json:"mode"` // save | up | build
		Env      string `json:"env"`  // new projects: .env lines entered in the editor
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	savedFile, err := s.compose.SaveYAML(dir, body.Filename, body.Content)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	if strings.TrimSpace(body.Env) != "" {
		if err := s.compose.AddEnv(dir, body.Env); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Could not write .env: " + err.Error()})
			return
		}
	}

	if body.Mode == "" || body.Mode == "save" {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"dir":      dir,
			"filename": savedFile,
		})
		return
	}

	s.streamComposeCommand(w, r, dir, savedFile, body.Mode)
}

func (s *Server) handleComposeAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir      string   `json:"dir"`
		Filename string   `json:"filename"`
		Action   string   `json:"action"` // up | build | stop | restart | down | pull | update
		Project  string   `json:"project"`
		Services []string `json:"services"` // optional: only these services (up / stop / restart)
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	if body.Action == "update" {
		s.streamComposeUpdate(w, r, dir, body.Filename, body.Project)
		return
	}
	s.streamComposeCommand(w, r, dir, body.Filename, body.Action, body.Services...)
}

// handleComposeDelete shuts a project down (optionally with its named volumes)
// and deletes its folder. Streams output like other compose actions.
func (s *Server) handleComposeDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir     string `json:"dir"`
		Project string `json:"project"`
		Volumes bool   `json:"volumes"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	if body.Project != "" && s.isSelfProject(r.Context(), body.Project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker cannot delete itself"})
		return
	}

	action := "down"
	if body.Volumes {
		action = "down-volumes"
	}
	s.runTask(w, r, dir, 5*time.Minute, func(ctx context.Context, fw io.Writer) {
		_, _ = fmt.Fprintf(fw, "$ docker compose %s (%s)\n", action, dir)
		if err := s.compose.RunCompose(ctx, dir, "", action, nil, fw); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		_, _ = fmt.Fprintf(fw, "$ rm -rf %s\n", dir)
		if err := s.compose.RemoveProjectDir(dir); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		_, _ = fmt.Fprintln(fw, "\n[done]")
	})
}

// handleComposeHashes returns the current config hash of each service, so the
// UI can tell which containers do not match the saved YAML yet.
func (s *Server) handleComposeHashes(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("dir")))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	hashes, err := s.compose.ConfigHashes(ctx, dir, "")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hashes": hashes})
}

func (s *Server) streamComposeCommand(w http.ResponseWriter, r *http.Request, dir, filename, action string, services ...string) {
	target := action
	if len(services) > 0 {
		target += " " + strings.Join(services, " ")
	}
	s.runTask(w, r, dir, 15*time.Minute, func(ctx context.Context, fw io.Writer) {
		_, _ = fmt.Fprintf(fw, "$ docker compose %s (%s)\n", target, dir)
		if err := s.compose.RunCompose(ctx, dir, filename, action, services, fw); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		_, _ = fmt.Fprintln(fw, "\n[done]")
	})
}

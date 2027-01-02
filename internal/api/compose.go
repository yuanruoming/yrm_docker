package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"slices"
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

// New projects go into the first stack root by default; the mounts in the
// compose file decide what the roots are.
func (s *Server) getDefaultComposeRoot() string {
	return s.compose.Roots[0]
}

func (s *Server) handleComposeSettings(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"roots":       s.compose.Roots,
		"defaultRoot": s.getDefaultComposeRoot(),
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

// finished reports whether a container did its one job and ended normally, such as a
// database migration. One that Docker keeps running was stopped by somebody instead,
// also when that happened while the panel was not there to see it.
func (s *Server) finished(ctx context.Context, c docker.ContainerSummary) bool {
	if c.State != "exited" || !strings.HasPrefix(c.Status, "Exited (0)") || s.stops.Has(c.ID) {
		return false
	}
	policy, err := s.docker.RestartPolicy(ctx, c.ID)
	return err == nil && policy != "always" && policy != "unless-stopped"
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
		finished    int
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
		} else if s.finished(ctx, c) {
			cur.finished++
		}
		byProject[p] = cur
	}

	seen := map[string]bool{}
	for i := range projects {
		pName := projects[i].Name
		seen[pName] = true
		if c, ok := byProject[pName]; ok && c.total > 0 {
			projects[i].SetCounts(c.running, c.finished, c.total)
		}
	}

	// Include running/stopped Compose projects created outside scanned roots (marked external).
	for pName, c := range byProject {
		if seen[pName] {
			continue
		}
		p := compose.Project{Name: pName, ConfigFiles: c.configFiles}
		p.SetCounts(c.running, c.finished, c.total)
		projects = append(projects, p)
	}

	if self, err := s.docker.Self(ctx); err == nil && self.ComposeProject != "" {
		for i := range projects {
			if strings.EqualFold(projects[i].Name, self.ComposeProject) {
				projects[i].Self = true
			}
		}
	}
	compose.SortForList(projects)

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
	starts := body.Mode != "" && body.Mode != "save"
	if starts && s.isSelfTarget(r.Context(), "", dir) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker can only be updated, using Update"})
		return
	}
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

	if !starts {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":       true,
			"dir":      dir,
			"filename": savedFile,
		})
		return
	}

	s.streamComposeCommand(w, r, dir, savedFile, body.Mode)
}

// handleComposeCheck validates an unsaved compose file. "problem" is null when it is fine.
func (s *Server) handleComposeCheck(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir     string `json:"dir"`
		Content string `json:"content"`
		Env     string `json:"env"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	problem, err := s.compose.Check(ctx, filepath.Clean(strings.TrimSpace(body.Dir)), body.Content, body.Env)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"problem": problem})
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
	if s.isSelfTarget(r.Context(), body.Project, dir) {
		// Recreating itself from inside would stop the panel halfway; self-update uses a helper.
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker can only be updated, using Update"})
		return
	}
	if body.Action == "update" {
		s.streamComposeUpdate(w, r, dir, body.Filename, body.Project)
		return
	}
	s.streamComposeCommand(w, r, dir, body.Filename, body.Action, body.Services...)
}

// handleComposeDelete shuts a project down (optionally with its named volumes)
// and deletes its folder and the given Home apps. Streams output like other compose actions.
func (s *Server) handleComposeDelete(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir     string  `json:"dir"`
		Project string  `json:"project"`
		Volumes bool    `json:"volumes"`
		Apps    []int64 `json:"apps"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	if s.isSelfTarget(r.Context(), body.Project, dir) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker cannot delete itself"})
		return
	}

	action := "down"
	if body.Volumes {
		action = "down-volumes"
	}
	// Before anything is stopped, not after the containers are gone.
	if err := s.compose.CheckRemovable(dir); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.runTask(w, r, dir, 5*time.Minute, func(ctx context.Context, fw io.Writer) {
		_, _ = fmt.Fprintf(fw, "$ docker compose %s (%s)\n", action, dir)
		if err := s.runProject(ctx, dir, "", action, fw); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		_, _ = fmt.Fprintf(fw, "$ rm -rf %s\n", dir)
		if err := s.compose.RemoveProjectDir(dir); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		// Here and not in the page, which may be closed by now.
		for _, id := range body.Apps {
			if err := s.store.DeleteApp(id); err != nil {
				_, _ = fmt.Fprintf(fw, "\n[error] the project is deleted, but not its Home apps: %v\n", err)
				return
			}
		}
		_, _ = fmt.Fprintln(fw, "\n[done]")
	})
}

// handleComposeContainerNames returns the names the project's containers would get.
func (s *Server) handleComposeContainerNames(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("dir")))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	names, err := s.compose.ContainerNames(ctx, dir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"names": names})
}

// handleComposeHashes returns the current config hash of each service, so the
// UI can tell which containers do not match the saved YAML yet, and the containers whose
// service is not in it at all.
func (s *Server) handleComposeHashes(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("dir")))
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()
	type orphan struct {
		ID   string `json:"id"`
		Kept bool   `json:"kept"` // Build does not remove it
	}
	orphans, looked := []orphan{}, make(chan struct{})
	go func() { // starting compose takes a while, so not one after the other
		defer close(looked)
		_, mine, others, _ := s.orphans(ctx, dir, "")
		for _, c := range mine {
			orphans = append(orphans, orphan{c.ID, false})
		}
		for _, c := range others {
			orphans = append(orphans, orphan{c.ID, true})
		}
	}()
	hashes, err := s.compose.ConfigHashes(ctx, dir, "")
	<-looked
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"hashes": hashes, "version": compose.Version(ctx), "orphans": orphans})
}

func (s *Server) streamComposeCommand(w http.ResponseWriter, r *http.Request, dir, filename, action string, services ...string) {
	target := action
	if len(services) > 0 {
		target += " " + strings.Join(services, " ")
	}
	var stops []string
	if action == "stop" {
		stops = services
	}
	s.runTask(w, r, dir, 15*time.Minute, func(ctx context.Context, fw io.Writer) {
		_, _ = fmt.Fprintf(fw, "$ docker compose %s (%s)\n", target, dir)
		run := func() error { return s.compose.RunCompose(ctx, dir, filename, action, services, fw) }
		if len(services) == 0 && slices.Contains([]string{"up", "build", "down"}, action) {
			run = func() error { return s.runProject(ctx, dir, filename, action, fw) }
		}
		if err := run(); err != nil {
			_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
			return
		}
		_, _ = fmt.Fprintln(fw, "\n[done]")
	}, stops...)
}

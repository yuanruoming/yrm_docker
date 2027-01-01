package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/version"
)

// bootID changes on every process start; the UI uses it to tell whether
// yrm_docker was actually recreated by a self-update.
var bootID = strconv.FormatInt(time.Now().UnixNano(), 36)

const selfUpdateLogName = "self-update.log"

func startTextStream(w http.ResponseWriter) *flushWriter {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	flusher, _ := w.(http.Flusher)
	return &flushWriter{w: w, flusher: flusher}
}

// projectImages maps compose service -> image ID for a project's containers.
func (s *Server) projectImages(ctx context.Context, project string) map[string]string {
	out := map[string]string{}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return out
	}
	for _, c := range list {
		if !strings.EqualFold(c.ComposeProject, project) {
			continue
		}
		key := c.ComposeService
		if key == "" {
			key = c.Name
		}
		out[key] = c.ImageID
	}
	return out
}

func (s *Server) isSelfProject(ctx context.Context, project string) bool {
	self, err := s.docker.Self(ctx)
	return err == nil && self.ComposeProject != "" && strings.EqualFold(self.ComposeProject, project)
}

// holdsOwnData: dir is the project folder the panel keeps its data in. Docker is not asked,
// so the panel knows its own project also when Docker does not say which container it is.
func (s *Server) holdsOwnData(dir string) bool {
	data, err := os.Stat(s.store.DataDir)
	if err != nil || !filepath.IsAbs(dir) { // "." is the folder of the program, for projects without one
		return false
	}
	entries, _ := os.ReadDir(dir)
	return slices.ContainsFunc(entries, func(e os.DirEntry) bool {
		info, err := os.Stat(filepath.Join(dir, e.Name()))
		return err == nil && os.SameFile(info, data)
	})
}

// isSelfTarget: the request names yrm_docker's own project, by name or by folder.
func (s *Server) isSelfTarget(ctx context.Context, project, dir string) bool {
	if s.holdsOwnData(dir) {
		return true
	}
	self, err := s.docker.Self(ctx)
	if err != nil {
		return false
	}
	if project != "" && self.ComposeProject != "" && strings.EqualFold(self.ComposeProject, project) {
		return true
	}
	return dir != "" && self.ComposeWorkingDir != "" && filepath.Clean(dir) == filepath.Clean(self.ComposeWorkingDir)
}

// streamComposeUpdate runs `pull` then `up -d` and reports which services got a new image.
func (s *Server) streamComposeUpdate(w http.ResponseWriter, r *http.Request, dir, filename, project string) {
	project = strings.TrimSpace(project)
	if project == "" {
		project = filepath.Base(dir)
	}
	if s.isSelfProject(r.Context(), project) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker cannot update itself in place; use self-update"})
		return
	}
	s.runTask(w, r, dir, 15*time.Minute, func(ctx context.Context, fw io.Writer) {
		s.composeUpdate(ctx, fw, dir, filename, project)
	})
}

func (s *Server) composeUpdate(ctx context.Context, fw io.Writer, dir, filename, project string) {
	before := s.projectImages(ctx, project)

	_, _ = fmt.Fprintf(fw, "$ docker compose pull (%s)\n", dir)
	if err := s.compose.RunCompose(ctx, dir, filename, "pull-update", nil, fw); err != nil {
		_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
		return
	}
	_, _ = fmt.Fprintf(fw, "$ docker compose up -d (%s)\n", dir)
	if err := s.compose.RunCompose(ctx, dir, filename, "up", nil, fw); err != nil {
		_, _ = fmt.Fprintf(fw, "\n[error] %v\n", err)
		return
	}

	after := s.projectImages(ctx, project)
	var changed []string
	for svc, id := range after {
		if old, ok := before[svc]; !ok || old != id {
			changed = append(changed, svc)
		}
	}
	sort.Strings(changed)
	if len(changed) > 0 {
		// Drop the images the updated services used before, so updates don't pile up <none> images.
		for _, svc := range changed {
			old, ok := before[svc]
			if !ok {
				continue
			}
			if removed, err := s.docker.RemoveDanglingImage(ctx, old); err == nil && removed {
				_, _ = fmt.Fprintf(fw, "removed old image of %s (%s)\n", svc, shortImageID(old))
			}
		}
		_, _ = fmt.Fprintf(fw, "\n[result] updated: %s\n", strings.Join(changed, ", "))
	} else {
		_, _ = fmt.Fprintln(fw, "\n[result] up-to-date")
	}
	_, _ = fmt.Fprintln(fw, "[done]")
}

// handleComposeExternalAction starts/stops/restarts the containers of a compose
// project through the Engine API, for projects whose compose file is not mounted.
func (s *Server) handleComposeExternalAction(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Project string `json:"project"`
		Action  string `json:"action"` // start | stop | restart
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	project := strings.TrimSpace(body.Project)
	if project == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "project is required"})
		return
	}
	verb := map[string]string{"start": "Starting", "stop": "Stopping", "restart": "Restarting"}[body.Action]
	if verb == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported action"})
		return
	}

	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), 15*time.Minute)
	defer cancel()
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	var selfID string
	if self, err := s.docker.Self(ctx); err == nil {
		selfID = self.ID
	}

	fw := startTextStream(w)
	_, _ = fmt.Fprintf(fw, "$ %s containers of project %s\n", strings.ToLower(verb), project)
	count, failed := 0, 0
	for _, c := range list {
		if !strings.EqualFold(c.ComposeProject, project) {
			continue
		}
		count++
		if c.ID == selfID {
			_, _ = fmt.Fprintf(fw, "%s %s ... skipped (this is yrm_docker itself)\n", verb, c.Name)
			continue
		}
		if err := s.docker.ContainerAction(ctx, c.ID, body.Action); err != nil {
			failed++
			_, _ = fmt.Fprintf(fw, "%s %s ... failed: %v\n", verb, c.Name, err)
			continue
		}
		_, _ = fmt.Fprintf(fw, "%s %s ... ok\n", verb, c.Name)
	}
	switch {
	case count == 0:
		_, _ = fmt.Fprintln(fw, "\n[error] no containers found for this project")
	case failed > 0:
		_, _ = fmt.Fprintf(fw, "\n[error] %d of %d containers failed\n", failed, count)
	default:
		_, _ = fmt.Fprintln(fw, "\n[done]")
	}
}

func (s *Server) selfUpdateLogPath() string {
	return filepath.Join(s.store.DataDir, selfUpdateLogName)
}

func readSelfUpdateLog(path string) (content string, finished, ok bool, modTime time.Time, exists bool) {
	f, err := os.Open(path)
	if err != nil {
		return "", false, false, time.Time{}, false
	}
	defer f.Close()
	st, _ := f.Stat()
	if st != nil {
		modTime = st.ModTime()
		if st.Size() > 64*1024 {
			_, _ = f.Seek(st.Size()-64*1024, io.SeekStart)
		}
	}
	b, _ := io.ReadAll(f)
	content = string(b)
	ok = strings.Contains(content, "[done]")
	finished = ok || strings.Contains(content, "[error]")
	return content, finished, ok, modTime, true
}

// mountedDir reports whether path lives inside one of yrm_docker's own mounts,
// i.e. a helper container cloned from self would see the same files there.
func mountedDir(path string, targets []string) bool {
	path = filepath.ToSlash(filepath.Clean(path))
	for _, t := range targets {
		t = strings.TrimRight(filepath.ToSlash(filepath.Clean(t)), "/")
		if t != "" && (path == t || strings.HasPrefix(path, t+"/")) {
			return true
		}
	}
	return false
}

const selfUpdateScript = `sleep 1
{
  OLD_IDS=$(docker ps -aq --filter "label=com.docker.compose.project=$YRM_UPD_PROJECT" | xargs -r docker inspect -f '{{.Image}}' | sort -u)
  echo "$ docker compose pull"
  if docker compose -p "$YRM_UPD_PROJECT" -f "$YRM_UPD_FILE" pull --ignore-buildable; then
    echo "$ docker compose up -d"
    if docker compose -p "$YRM_UPD_PROJECT" -f "$YRM_UPD_FILE" up -d; then
      # This helper still runs on the old image, so the new yrm_docker removes these on start.
      echo "$OLD_IDS" > "$YRM_UPD_LOG.old-images"
      echo "[done]"
    else
      echo "[error] docker compose up failed"
    fi
  else
    echo "[error] docker compose pull failed"
  fi
} >> "$YRM_UPD_LOG" 2>&1
`

// handleSelfUpdate updates the project that contains yrm_docker itself. Running
// compose from inside our own container would kill the command when the old
// container stops, so a detached helper container does the pull + up instead.
func (s *Server) handleSelfUpdate(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir      string `json:"dir"`
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if s.backupRunning() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "A backup is running."})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	self, err := s.docker.Self(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker is not running inside a Docker container"})
		return
	}
	if self.ComposeProject == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "yrm_docker was not started with docker compose"})
		return
	}

	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	if !s.compose.IsAllowedPath(dir) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "path outside allowed stack roots"})
		return
	}
	filename := strings.TrimSpace(body.Filename)
	if filename == "" {
		f, ok := compose.FindComposeFile(dir)
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "no compose file found"})
			return
		}
		filename = f
	}
	if strings.ContainsAny(filename, `/\`) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid compose filename"})
		return
	}

	targets := make([]string, 0, len(self.Mounts))
	for _, m := range self.Mounts {
		targets = append(targets, m.Target)
	}
	logPath := s.selfUpdateLogPath()
	if !mountedDir(dir, targets) || !mountedDir(s.store.DataDir, targets) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "the compose directory and data directory must be mounted volumes"})
		return
	}

	if _, finished, _, mod, exists := readSelfUpdateLog(logPath); exists && !finished && time.Since(mod) < 15*time.Minute {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "an update is already running"})
		return
	}
	header := fmt.Sprintf("# self-update started %s\n# project %s (%s/%s)\n", time.Now().Format(time.RFC3339), self.ComposeProject, dir, filename)
	if err := os.WriteFile(logPath, []byte(header), 0o644); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "cannot write update log"})
		return
	}

	_, err = s.docker.RunHelper(ctx, self, dockerHelperSpec(dir, filename, self.ComposeProject, logPath))
	if err != nil {
		_ = os.WriteFile(logPath, []byte(header+"[error] failed to start update helper: "+err.Error()+"\n"), 0o644)
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "failed to start update helper: " + err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "bootId": bootID, "version": version.Short()})
}

func dockerHelperSpec(dir, filename, project, logPath string) docker.HelperSpec {
	return docker.HelperSpec{
		Name:       fmt.Sprintf("yrm_docker-updater-%d", time.Now().Unix()),
		Script:     selfUpdateScript,
		WorkingDir: dir,
		ExtraEnv: []string{
			"YRM_UPD_PROJECT=" + project,
			"YRM_UPD_FILE=" + filename,
			"YRM_UPD_LOG=" + logPath,
		},
	}
}

func (s *Server) handleSelfUpdateStatus(w http.ResponseWriter, _ *http.Request) {
	content, finished, ok, _, exists := readSelfUpdateLog(s.selfUpdateLogPath())
	writeJSON(w, http.StatusOK, map[string]any{
		"bootId":   bootID,
		"version":  version.Short(),
		"exists":   exists,
		"finished": finished,
		"ok":       ok,
		"log":      content,
	})
}

func shortImageID(id string) string {
	id = strings.TrimPrefix(id, "sha256:")
	if len(id) > 12 {
		id = id[:12]
	}
	return id
}

// cleanupAfterSelfUpdate removes the images yrm_docker's project used before a self-update.
// The helper container that ran the update was still on the old image, so it could not.
func (s *Server) cleanupAfterSelfUpdate() {
	// Wait first: the helper writes the list only after `up -d` (which started this
	// process) returns, and its AutoRemove container must be gone before its image can go.
	time.Sleep(30 * time.Second)
	path := s.selfUpdateLogPath() + ".old-images"
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	_ = os.Remove(path)
	ctx, cancel := context.WithTimeout(context.Background(), time.Minute)
	defer cancel()
	for _, id := range strings.Fields(string(data)) {
		if removed, err := s.docker.RemoveDanglingImage(ctx, id); err == nil && removed {
			log.Printf("self-update: removed old image %s", shortImageID(id))
		}
	}
}

package api

import (
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"

	"yrm_docker/internal/version"
)

// handleAbout: version and build of the running yrm_docker (Settings › About).
func (s *Server) handleAbout(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, version.Get())
}

// handleComposeReadEnv returns a project's .env (exists=false when there is none yet).
func (s *Server) handleComposeReadEnv(w http.ResponseWriter, r *http.Request) {
	dir := filepath.Clean(strings.TrimSpace(r.URL.Query().Get("dir")))
	content, exists, err := s.compose.ReadEnv(dir)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"content": content, "exists": exists})
}

// handleComposeSaveEnv writes a project's .env. Applying it is left to the user (Build).
func (s *Server) handleComposeSaveEnv(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Dir     string `json:"dir"`
		Content string `json:"content"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	dir := filepath.Clean(strings.TrimSpace(body.Dir))
	if err := s.compose.SaveEnv(dir, body.Content); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

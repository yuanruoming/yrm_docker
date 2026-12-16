package api

import (
	"errors"
	"net/http"

	"yrm_docker/internal/files"
)

// handleFileText returns a small text file for the viewer, as JSON: it is never rendered.
func (s *Server) handleFileText(w http.ResponseWriter, r *http.Request) {
	text, err := s.files.ReadText(r.URL.Query().Get("path"), s.fileGuard(r.Context()))
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, text)
}

func (s *Server) handleFileTextSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path    string `json:"path"`
		Content string `json:"content"`
		Version string `json:"version"`
		Force   bool   `json:"force"` // also when someone else changed the file
	}
	if !decodeBody(w, r, &body) {
		return
	}
	version, err := s.files.SaveText(body.Path, body.Content, body.Version, body.Force, s.fileGuard(r.Context()))
	if errors.Is(err, files.ErrChanged) {
		writeJSON(w, http.StatusConflict, map[string]any{"error": err.Error(), "changed": true})
		return
	}
	if err != nil {
		writeFileError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"version": version})
}

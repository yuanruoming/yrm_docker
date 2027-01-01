package api

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"yrm_docker/internal/db"
)

func parseIDParam(r *http.Request, name string) (int64, bool) {
	id, err := strconv.ParseInt(pathParam(r, name), 10, 64)
	return id, err == nil && id > 0
}

func (s *Server) handleCreateCategory(w http.ResponseWriter, r *http.Request) {
	var body db.Category
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	name, err := s.checkCategoryName(body.Name, 0)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	body.Name = name
	created, err := s.store.CreateCategory(body)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create category"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var body db.Category
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	body.ID = id
	name, err := s.checkCategoryName(body.Name, id)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	body.Name = name
	if err := s.store.UpdateCategory(body); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update category"})
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleDeleteCategory(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	if err := s.store.DeleteCategory(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete category"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// safeAppURL rejects links that run code in the page (javascript:, data:, vbscript:).
// Other schemes stay allowed: smb://, vnc:// and the like are fine on a home page.
// Browsers ignore whitespace and control characters inside a scheme, so those are
// dropped before comparing.
func safeAppURL(raw string) bool {
	var b strings.Builder
	for _, r := range raw {
		if r > ' ' {
			b.WriteRune(r)
		}
	}
	s := strings.ToLower(b.String())
	for _, bad := range []string{"javascript:", "data:", "vbscript:"} {
		if strings.HasPrefix(s, bad) {
			return false
		}
	}
	return true
}

func (s *Server) handleCreateApp(w http.ResponseWriter, r *http.Request) {
	var body db.App
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	body.URL = strings.TrimSpace(body.URL)
	if body.Name == "" || body.URL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and url required"})
		return
	}
	if !safeAppURL(body.URL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this kind of link cannot be opened from the home page"})
		return
	}
	created, err := s.store.CreateApp(body)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create app"})
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateApp(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var body db.App
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	body.ID = id
	body.Name = strings.TrimSpace(body.Name)
	body.URL = strings.TrimSpace(body.URL)
	if body.Name == "" || body.URL == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "name and url required"})
		return
	}
	if !safeAppURL(body.URL) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this kind of link cannot be opened from the home page"})
		return
	}
	if err := s.store.UpdateApp(body); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update app"})
		return
	}
	writeJSON(w, http.StatusOK, body)
}

func (s *Server) handleDockOrder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		IDs []int64 `json:"ids"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.store.SetDockOrder(body.IDs); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save the order"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleSetAppPin(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	var body struct {
		Pinned bool `json:"pinned"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if err := s.store.SetAppPinned(id, body.Pinned); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update pin"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "pinned": body.Pinned})
}

func (s *Server) handleDeleteApp(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	if !ok {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid id"})
		return
	}
	if err := s.store.DeleteApp(id); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete app"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleUpdateSettings(w http.ResponseWriter, r *http.Request) {
	var body map[string]string
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	allowed := map[string]bool{
		"site_title":         true,
		"wallpaper_url":      true,
		"wallpaper_mode":     true,
		"wallpaper_interval": true,
		"wallpaper_playlist": true,
		"wallpaper_frames":   true,
		"server_address":     true,
	}
	for k, v := range body {
		if !allowed[k] {
			continue
		}
		if err := s.store.SetSetting(k, v); err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save settings"})
			return
		}
	}
	settings, _ := s.store.GetPublicSettings()
	writeJSON(w, http.StatusOK, settings)
}

func (s *Server) handleListWallpapers(w http.ResponseWriter, _ *http.Request) {
	items, err := s.store.ListWallpapers()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to list wallpapers"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"wallpapers": items})
}

// formOverhead is room for the multipart form around a file of the largest allowed size.
const formOverhead = 64 << 10

func (s *Server) handleUploadMedia(subdir string, maxBytes int64) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		r.Body = http.MaxBytesReader(w, r.Body, maxBytes+formOverhead)
		if err := r.ParseMultipartForm(maxBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file too large or invalid form"})
			return
		}
		file, header, err := r.FormFile("file")
		if err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file field required"})
			return
		}
		defer file.Close()

		ext := strings.ToLower(filepath.Ext(header.Filename))
		ok := db.IsWallpaper(header.Filename)
		if subdir == "icons" {
			ok = ok || ext == ".svg" || ext == ".ico"
		}
		if !ok {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported image format"})
			return
		}
		data, err := io.ReadAll(file)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to read file"})
			return
		}
		if subdir == "wallpapers" {
			if url := s.sameWallpaper(data); url != "" {
				writeJSON(w, http.StatusOK, map[string]any{"url": url, "exists": true})
				return
			}
		}

		buf := make([]byte, 8)
		_, _ = rand.Read(buf)
		filename := hex.EncodeToString(buf) + ext
		dest := filepath.Join(s.store.DataDir, subdir, filename)
		if err := os.WriteFile(dest, data, 0o644); err != nil {
			_ = os.Remove(dest) // a full disk leaves half a picture
			writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save file"})
			return
		}
		writeJSON(w, http.StatusCreated, map[string]any{"url": "/media/" + subdir + "/" + filename})
	}
}

// sameWallpaper returns the URL of the wallpaper with exactly this content, or "".
func (s *Server) sameWallpaper(data []byte) string {
	urls, _ := s.store.ListWallpapers()
	for _, url := range urls {
		path := filepath.Join(s.store.DataDir, "wallpapers", filepath.Base(url))
		if info, err := os.Stat(path); err != nil || info.Size() != int64(len(data)) {
			continue
		}
		if old, err := os.ReadFile(path); err == nil && bytes.Equal(old, data) {
			return url
		}
	}
	return ""
}

func (s *Server) handleDeleteWallpaper(w http.ResponseWriter, r *http.Request) {
	name := filepath.Base(pathParam(r, "name"))
	if name == "" || name == "." || name == ".." {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid filename"})
		return
	}
	target := filepath.Join(s.store.DataDir, "wallpapers", name)
	if err := os.Remove(target); err != nil && !os.IsNotExist(err) {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to delete wallpaper"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

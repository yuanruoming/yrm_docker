package api

import (
	"encoding/json"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"yrm_docker/internal/files"
)

// handleFileSearch streams results while it looks, one JSON object per line:
// {items: […]} as they are found, then {done: true, more} or {error}.
func (s *Server) handleFileSearch(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("X-Accel-Buffering", "no")
	out := http.NewResponseController(w)
	send := func(v any) {
		_ = json.NewEncoder(w).Encode(v)
		_ = out.Flush()
	}
	var batch []files.Found
	last := time.Now()
	flush := func() {
		if len(batch) > 0 {
			send(map[string]any{"items": batch})
		}
		batch, last = nil, time.Now()
	}
	// Leaving the page or typing on ends the request, and with it the search.
	more, err := s.files.Search(r.Context(), q.Get("path"), q.Get("q"), s.fileGuard(r.Context()), func(f files.Found) {
		batch = append(batch, f)
		if time.Since(last) > 150*time.Millisecond {
			flush()
		}
	})
	flush()
	if err != nil {
		send(map[string]string{"error": files.Explain(err)})
		return
	}
	send(map[string]bool{"done": true, "more": more})
}

// ---- Favorites ----

const favoritesKey = "files_favorites" // JSON list of folders, in the order they were added

func (s *Server) favorites() []string {
	list := []string{}
	if raw := s.store.GetSetting(favoritesKey); raw != "" {
		_ = json.Unmarshal([]byte(raw), &list)
	}
	return list
}

// changeFavorites saves what change makes of the list.
func (s *Server) changeFavorites(change func([]string) []string) ([]string, error) {
	s.favMu.Lock()
	defer s.favMu.Unlock()
	old := s.favorites()
	list := change(slices.Clone(old))
	if slices.Equal(old, list) {
		return list, nil
	}
	raw, _ := json.Marshal(list)
	return list, s.store.SetSetting(favoritesKey, string(raw))
}

func (s *Server) handleFavorites(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"favorites": s.favorites()})
}

func (s *Server) handleFavoriteSet(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
		On   bool   `json:"on"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	path := filepath.Clean(body.Path)
	if body.On && !s.files.IsDir(path) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "this is not a folder"})
		return
	}
	list, err := s.changeFavorites(func(list []string) []string {
		if !body.On {
			return slices.DeleteFunc(list, func(p string) bool { return p == path })
		}
		if slices.Contains(list, path) {
			return list
		}
		return append(list, path)
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"favorites": list})
}

// favoriteMoved keeps favorites working after a folder, or one it is in, was renamed,
// moved or (to == "") deleted here.
func (s *Server) favoriteMoved(from, to string) {
	from = filepath.Clean(from)
	_, err := s.changeFavorites(func(list []string) []string {
		out := []string{}
		for _, p := range list {
			if pathWithin(p, from) {
				if to == "" {
					continue
				}
				p = filepath.Join(to, strings.TrimPrefix(p, from))
			}
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
		return out
	})
	if err != nil {
		log.Printf("[files] favorites not saved: %v", err)
	}
}

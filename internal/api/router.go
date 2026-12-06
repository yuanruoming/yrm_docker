package api

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"yrm_home/internal/auth"
	"yrm_home/internal/compose"
	"yrm_home/internal/db"
	"yrm_home/internal/docker"
)

// Server holds dependencies for HTTP handlers.
type Server struct {
	store   *db.Store
	auth    *auth.Manager
	docker  *docker.Client
	compose *compose.Manager
	webFS   fs.FS
}

// NewRouter constructs the Chi router with API routes and embedded SPA fallback.
func NewRouter(store *db.Store, authMgr *auth.Manager, dockerClient *docker.Client, composeMgr *compose.Manager, webDist fs.FS) http.Handler {
	s := &Server{
		store:   store,
		auth:    authMgr,
		docker:  dockerClient,
		compose: composeMgr,
		webFS:   webDist,
	}

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	r.Use(middleware.RealIP)

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", s.handleHealth)
		api.Get("/bootstrap", s.handleBootstrap)

		api.Post("/auth/login", s.handleLogin)
		api.Post("/auth/logout", s.handleLogout)
		api.Get("/auth/me", s.handleMe)

		api.Group(func(protected chi.Router) {
			protected.Use(s.auth.RequireAdmin)

			protected.Post("/auth/password", s.handleChangePassword)
			protected.Post("/auth/logout-all", s.handleLogoutAll)

			protected.Post("/categories", s.handleCreateCategory)
			protected.Put("/categories/{id}", s.handleUpdateCategory)
			protected.Delete("/categories/{id}", s.handleDeleteCategory)

			protected.Post("/apps", s.handleCreateApp)
			protected.Put("/apps/{id}", s.handleUpdateApp)
			protected.Post("/apps/{id}/pin", s.handleSetAppPin)
			protected.Delete("/apps/{id}", s.handleDeleteApp)

			protected.Post("/icons/fetch", s.handleFetchIcon)
			protected.Post("/icons/upload", s.handleUploadMedia("icons", 2*1024*1024))

			protected.Get("/wallpapers", s.handleListWallpapers)
			protected.Post("/wallpapers", s.handleUploadMedia("wallpapers", 20*1024*1024))
			protected.Delete("/wallpapers/{name}", s.handleDeleteWallpaper)

			protected.Post("/avatar/upload", s.handleUploadMedia("icons", 5*1024*1024))
			protected.Put("/settings", s.handleUpdateSettings)

			// Docker Center (Phase 3 & 4)
			protected.Get("/docker/overview", s.handleDockerOverview)
			protected.Get("/docker/containers", s.handleDockerContainers)
			protected.Get("/docker/containers/{id}", s.handleDockerInspect)
			protected.Post("/docker/containers/{id}/{action}", s.handleDockerContainerAction)
			protected.Get("/docker/containers/{id}/logs", s.handleDockerLogsWS)
			protected.Get("/docker/containers/{id}/exec", s.handleDockerExecWS)

			protected.Get("/docker/images", s.handleDockerImages)
			protected.Post("/docker/images/pull", s.handleDockerPullImage)
			protected.Post("/docker/images/prune", s.handleDockerPruneImages)
			protected.Delete("/docker/images/{id}", s.handleDockerRemoveImage)
			protected.Get("/docker/networks", s.handleDockerNetworks)

			protected.Get("/docker/compose/settings", s.handleComposeSettings)
			protected.Put("/docker/compose/settings", s.handleUpdateComposeSettings)
			protected.Get("/docker/compose/browse", s.handleComposeBrowse)
			protected.Post("/docker/compose/mkdir", s.handleComposeMkdir)
			protected.Get("/docker/compose/projects", s.handleComposeProjects)
			protected.Get("/docker/compose/file", s.handleComposeReadFile)
			protected.Post("/docker/compose/save", s.handleComposeSave)
			protected.Post("/docker/compose/action", s.handleComposeAction)
		})
	})

	// Serve uploaded wallpapers & icons from dataDir.
	r.Get("/media/*", s.handleMedia)

	// Embedded SPA static files + index.html fallback.
	r.Get("/*", s.handleSPA)

	return r
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func (s *Server) handleHealth(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetPublicSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load settings"})
		return
	}
	categories, err := s.store.ListCategories()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load categories"})
		return
	}
	apps, err := s.store.ListApps()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load apps"})
		return
	}
	wallpapers, _ := s.store.ListWallpapers()

	sess, authenticated := s.auth.CheckAndRenew(w, r)
	csrfToken := ""
	if authenticated && sess != nil {
		csrfToken = sess.CSRFToken
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": authenticated,
		"csrfToken":     csrfToken,
		"settings":      settings,
		"categories":    categories,
		"apps":          apps,
		"wallpapers":    wallpapers,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	clientKey := r.RemoteAddr
	if rem, locked := s.auth.CheckRateLimit(clientKey); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts, try again in %ds", int(rem.Seconds())+1),
		})
		return
	}

	var body struct {
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.auth.VerifyPassword(body.Password) {
		s.auth.RecordLoginFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid password"})
		return
	}

	s.auth.ClearLoginFailures(clientKey)
	sess, err := s.auth.CreateSession(w, r)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"csrfToken":     sess.CSRFToken,
		"expiresAt":     sess.ExpiresAt,
	})
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	s.auth.DestroySession(w, r)
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.DestroyAllSessions(w, r); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to clear sessions"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.auth.CheckAndRenew(w, r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"authenticated": false})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"csrfToken":     sess.CSRFToken,
		"expiresAt":     sess.ExpiresAt,
	})
}

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.auth.VerifyPassword(body.CurrentPassword) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password incorrect"})
		return
	}
	if len(body.NewPassword) < 4 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "password must be at least 4 characters"})
		return
	}
	if err := s.auth.UpdatePassword(body.NewPassword); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update password"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/media/")
	cleaned := filepath.Clean(rel)
	if strings.HasPrefix(cleaned, "..") || (!strings.HasPrefix(cleaned, "wallpapers") && !strings.HasPrefix(cleaned, "icons")) {
		http.NotFound(w, r)
		return
	}
	http.ServeFile(w, r, filepath.Join(s.store.DataDir, cleaned))
}

func (s *Server) handleSPA(w http.ResponseWriter, r *http.Request) {
	if s.webFS == nil {
		http.Error(w, "frontend assets not built", http.StatusServiceUnavailable)
		return
	}

	reqPath := strings.TrimPrefix(r.URL.Path, "/")
	if reqPath == "" {
		reqPath = "index.html"
	}

	if info, err := fs.Stat(s.webFS, reqPath); err == nil && !info.IsDir() {
		http.FileServer(http.FS(s.webFS)).ServeHTTP(w, r)
		return
	}

	data, err := fs.ReadFile(s.webFS, "index.html")
	if err != nil {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

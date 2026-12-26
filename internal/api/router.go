package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"yrm_docker/internal/auth"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/files"
	"yrm_docker/internal/notify"
	"yrm_docker/internal/thumbs"
	"yrm_docker/internal/version"
)

// Server holds dependencies for HTTP handlers.
type Server struct {
	store    *db.Store
	auth     *auth.Manager
	docker   *docker.Client
	compose  *compose.Manager
	files    *files.Manager
	thumbs   *thumbs.Cache
	zips     zipTickets
	webFS    fs.FS
	tasks    *taskManager
	favMu    sync.Mutex
	notifier *notifier
	stops    *notify.Stops
	backups  backups
}

// NewRouter constructs the Chi router with API routes and embedded SPA fallback.
func NewRouter(store *db.Store, authMgr *auth.Manager, dockerClient *docker.Client, composeMgr *compose.Manager, webDist fs.FS) http.Handler {
	s := &Server{
		store:   store,
		auth:    authMgr,
		docker:  dockerClient,
		compose: composeMgr,
		files:   files.NewManager(composeMgr.Roots),
		thumbs:  thumbs.New(filepath.Join(store.DataDir, "thumbs"), 1<<30),
		webFS:   webDist,
		tasks:   newTaskManager(),
	}
	s.files.StateFile = filepath.Join(store.DataDir, "file-jobs.json")
	s.files.FreeSpace = func(dir string) int64 {
		_, free, err := diskSpace(dir)
		if err != nil {
			return -1
		}
		return int64(free)
	}
	s.files.Moved = s.favoriteMoved
	s.files.RemoveLeftovers()
	s.stops = newStops(store)
	s.notifier = newNotifier(s)
	go s.notifier.run()
	go s.cleanupAfterSelfUpdate()
	s.logInterrupted()
	go s.finishInterruptedBackup()
	go s.runSchedules()

	r := chi.NewRouter()
	r.Use(middleware.Recoverer)
	// Note: chi's middleware.RealIP is intentionally NOT used: it trusts X-Forwarded-For
	// from anyone. clientIP() only honours it from TRUSTED_PROXIES.
	r.Use(securityHeaders)

	r.Route("/api", func(api chi.Router) {
		api.Get("/health", s.handleHealth)
		api.Get("/bootstrap", s.handleBootstrap)

		api.Post("/auth/setup", s.handleSetup)
		api.Post("/auth/login", s.handleLogin)
		api.Get("/auth/me", s.handleMe)

		api.Group(func(protected chi.Router) {
			protected.Use(s.auth.RequireAdmin)

			protected.Post("/auth/password", s.handleChangePassword)
			protected.Post("/auth/logout", s.handleLogout)
			protected.Post("/auth/logout-all", s.handleLogoutAll)
			protected.Get("/auth/account", s.handleAccount)

			protected.Get("/notifications", s.handleNotifyGet)
			protected.Put("/notifications", s.handleNotifySave)
			protected.Post("/notifications/detect", s.handleNotifyDetect)
			protected.Post("/notifications/test", s.handleNotifyTest)

			protected.Post("/categories", s.handleCreateCategory)
			protected.Put("/categories/{id}", s.handleUpdateCategory)
			protected.Delete("/categories/{id}", s.handleDeleteCategory)

			protected.Post("/apps", s.handleCreateApp)
			protected.Get("/apps/status", s.handleAppStatus)
			protected.Put("/apps/{id}", s.handleUpdateApp)
			protected.Post("/apps/{id}/pin", s.handleSetAppPin)
			protected.Post("/apps/dock-order", s.handleDockOrder)
			protected.Delete("/apps/{id}", s.handleDeleteApp)

			protected.Post("/icons/fetch", s.handleFetchIcon)
			protected.Post("/icons/upload", s.handleUploadMedia("icons", 2*1024*1024))

			protected.Get("/wallpapers", s.handleListWallpapers)
			protected.Post("/wallpapers", s.handleUploadMedia("wallpapers", 20*1024*1024))
			protected.Delete("/wallpapers/{name}", s.handleDeleteWallpaper)

			protected.Put("/settings", s.handleUpdateSettings)

			// Files
			protected.Get("/files/roots", s.handleFileRoots)
			protected.Get("/files/list", s.handleFileList)
			protected.Get("/files/download", s.handleFileDownload)
			protected.Get("/files/view", s.handleFileView)
			protected.Get("/files/thumb", s.handleFileThumb)
			protected.Get("/files/picture", s.handleFilePicture)
			protected.Get("/files/media", s.handleFileMedia)
			protected.Get("/files/search", s.handleFileSearch)
			protected.Get("/files/favorites", s.handleFavorites)
			protected.Put("/files/favorites", s.handleFavoriteSet)
			protected.Get("/files/text", s.handleFileText)
			protected.Put("/files/text", s.handleFileTextSave)
			protected.Post("/files/summary", s.handleFileSummary)
			protected.Post("/files/zip", s.handleZipPrepare)
			protected.Get("/files/zip/{id}", s.handleZipDownload)
			protected.Get("/files/jobs", s.handleFileJobs)
			protected.Post("/files/jobs", s.handleFileJobStart)
			protected.Delete("/files/jobs/{id}", s.handleFileJobCancel)
			protected.Post("/files/mkdir", s.handleFileMkdir)
			protected.Post("/files/rename", s.handleFileRename)
			protected.Post("/files/delete", s.handleFileDelete)
			protected.Post("/files/upload/start", s.handleUploadStart)
			protected.Post("/files/upload/finish", s.handleUploadFinish)
			protected.Put("/files/upload/{id}", s.handleUploadChunk)
			protected.Delete("/files/upload/{id}", s.handleUploadCancel)

			// Docker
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
			protected.Post("/docker/image-updates/check", s.handleImageUpdateCheck)
			protected.Get("/docker/networks", s.handleDockerNetworks)
			protected.Post("/docker/networks", s.handleDockerCreateNetwork)
			protected.Delete("/docker/networks/{id}", s.handleDockerRemoveNetwork)
			protected.Get("/docker/stats/stream", s.handleDockerStatsStream)
			protected.Get("/docker/events", s.handleDockerEvents)
			protected.Get("/docker/disk-usage", s.handleDockerDiskUsage)
			protected.Post("/docker/cleanup", s.handleDockerCleanup)

			protected.Get("/about", s.handleAbout)
			protected.Post("/about/update-check", s.handleAboutUpdateCheck)
			protected.Get("/docker/compose/settings", s.handleComposeSettings)
			protected.Get("/docker/compose/browse", s.handleComposeBrowse)
			protected.Post("/docker/compose/mkdir", s.handleComposeMkdir)
			protected.Get("/docker/compose/projects", s.handleComposeProjects)
			protected.Get("/docker/compose/file", s.handleComposeReadFile)
			protected.Get("/docker/compose/env", s.handleComposeReadEnv)
			protected.Put("/docker/compose/env", s.handleComposeSaveEnv)
			protected.Get("/docker/compose/hashes", s.handleComposeHashes)
			protected.Get("/docker/compose/container-names", s.handleComposeContainerNames)
			protected.Post("/docker/compose/save", s.handleComposeSave)
			protected.Post("/docker/compose/check", s.handleComposeCheck)
			protected.Post("/docker/compose/action", s.handleComposeAction)
			protected.Post("/docker/compose/delete", s.handleComposeDelete)
			protected.Post("/docker/compose/external-action", s.handleComposeExternalAction)
			protected.Get("/docker/tasks", s.handleTaskList)
			protected.Get("/backups", s.handleBackups)
			protected.Post("/backups", s.handleBackupStart)
			protected.Get("/backups/job", s.handleBackupJob)
			protected.Delete("/backups/job", s.handleBackupCancel)
			protected.Put("/backups/folder", s.handleBackupFolder)
			protected.Put("/backups/schedules", s.handleScheduleSave)
			protected.Delete("/backups/schedules/{id}", s.handleScheduleDelete)
			protected.Post("/backups/schedules/{id}/run", s.handleScheduleRun)
			protected.Get("/backups/sizes", s.handleBackupSizes)
			protected.Get("/backups/contents", s.handleBackupContents)
			protected.Post("/backups/restore", s.handleBackupRestoreStart)
			protected.Get("/backup", s.handleBackupDownload)
			protected.Post("/backup/inspect", s.handleBackupInspect)
			protected.Post("/backup/restore", s.handleBackupRestore)
			protected.Delete("/backup/pending", s.handleBackupDiscard)
			protected.Get("/docker/tasks/{id}/stream", s.handleTaskStream)
			protected.Post("/docker/compose/self-update", s.handleSelfUpdate)
			protected.Get("/docker/compose/self-update", s.handleSelfUpdateStatus)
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

// handleHealth is what Docker's HEALTHCHECK asks: the server answers and the database
// works. Docker being unreachable does not make yrm_docker unhealthy (the home page still works).
func (s *Server) handleHealth(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()
	if err := s.store.DB.PingContext(ctx); err != nil {
		log.Printf("[health] database: %v", err)
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "database unavailable"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "version": version.Short()})
}

// handleBootstrap returns everything the home page needs. Visitors who are not
// signed in only get what the full-screen login page needs (title + wallpaper).
func (s *Server) handleBootstrap(w http.ResponseWriter, r *http.Request) {
	settings, err := s.store.GetPublicSettings()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to load settings"})
		return
	}
	wallpapers, _ := s.store.ListWallpapers()

	sess, authenticated := s.auth.CheckAndRenew(w, r)
	if !authenticated || sess == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated":      false,
			"setupRequired":      s.auth.IsSetupRequired(),
			"setupTokenRequired": s.auth.SetupTokenRequired(),
			"settings":           lockScreenSettings(settings, wallpapers),
		})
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

	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated":      true,
		"setupRequired":      false,
		"setupTokenRequired": false,
		"csrfToken":          sess.CSRFToken,
		"settings":           settings,
		"categories":         categories,
		"apps":               apps,
		"wallpapers":         wallpapers,
	})
}

// lockScreenSettings picks the title and a single static wallpaper for the login page.
func lockScreenSettings(all map[string]string, wallpapers []string) map[string]string {
	out := map[string]string{}
	for _, k := range []string{"site_title", "wallpaper_frames"} {
		out[k] = all[k]
	}
	url := all["wallpaper_url"]
	if all["wallpaper_mode"] == "slideshow" {
		var playlist []string
		_ = json.Unmarshal([]byte(all["wallpaper_playlist"]), &playlist)
		exists := map[string]bool{}
		for _, wp := range wallpapers {
			exists[wp] = true
		}
		url = ""
		for _, u := range playlist {
			if exists[u] {
				url = u
				break
			}
		}
		if url == "" && len(wallpapers) > 0 {
			url = wallpapers[0]
		}
	}
	out["wallpaper_url"] = url
	return out
}

func (s *Server) handleSetup(w http.ResponseWriter, r *http.Request) {
	if !s.auth.IsSetupRequired() {
		writeJSON(w, http.StatusForbidden, map[string]string{"error": "already initialized"})
		return
	}
	clientKey := "setup:" + clientIP(r)
	if rem, locked := s.auth.CheckRateLimit(clientKey); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts, try again in %ds", int(rem.Seconds())+1),
		})
		return
	}
	var body struct {
		Username   string `json:"username"`
		Password   string `json:"password"`
		SetupToken string `json:"setupToken"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.auth.CheckSetupToken(body.SetupToken) {
		s.auth.RecordLoginFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid setup token (see container logs)"})
		return
	}
	user := strings.TrimSpace(body.Username)
	if msg := auth.ValidateCredentialsInput(user, body.Password); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	if err := s.auth.SetupAdmin(user, body.Password); err != nil {
		if errors.Is(err, auth.ErrAlreadyInitialized) {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "already initialized"})
			return
		}
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save credentials"})
		return
	}
	s.auth.ClearLoginFailures(clientKey)
	sess, err := s.auth.CreateSession(w, r, true)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to create session"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"setupRequired": false,
		"csrfToken":     sess.CSRFToken,
		"expiresAt":     sess.ExpiresAt,
	})
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	if s.auth.IsSetupRequired() {
		writeJSON(w, http.StatusConflict, map[string]any{"error": "setup required", "setupRequired": true})
		return
	}
	clientKey := clientIP(r)
	if rem, locked := s.auth.CheckRateLimit(clientKey); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts, try again in %ds", int(rem.Seconds())+1),
		})
		return
	}

	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember *bool  `json:"remember"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	if !s.auth.VerifyCredentials(strings.TrimSpace(body.Username), body.Password) {
		s.auth.RecordLoginFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "invalid username or password"})
		return
	}

	s.auth.ClearLoginFailures(clientKey)
	remember := body.Remember == nil || *body.Remember
	sess, err := s.auth.CreateSession(w, r, remember)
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

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	sess, ok := s.auth.CheckAndRenew(w, r)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"authenticated": false,
			"setupRequired": s.auth.IsSetupRequired(),
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"authenticated": true,
		"setupRequired": false,
		"csrfToken":     sess.CSRFToken,
		"expiresAt":     sess.ExpiresAt,
	})
}

func (s *Server) handleAccount(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"username": s.auth.Username()})
}

// handleLogout signs this browser out (other devices stay signed in).
func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.DestroySession(w, r); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "sign out failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleLogoutAll signs every browser out, this one included.
func (s *Server) handleLogoutAll(w http.ResponseWriter, r *http.Request) {
	if err := s.auth.DestroyAllSessions(w, r); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "sign out failed"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// handleChangePassword updates the admin username and/or password. The current
// password is always required, and every other session is signed out afterwards.

func (s *Server) handleChangePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		CurrentPassword string `json:"currentPassword"`
		NewUsername     string `json:"newUsername"`
		NewPassword     string `json:"newPassword"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	clientKey := "pw:" + clientIP(r)
	if rem, locked := s.auth.CheckRateLimit(clientKey); locked {
		writeJSON(w, http.StatusTooManyRequests, map[string]string{
			"error": fmt.Sprintf("too many failed attempts, try again in %ds", int(rem.Seconds())+1),
		})
		return
	}
	if !s.auth.VerifyPassword(body.CurrentPassword) {
		s.auth.RecordLoginFailure(clientKey)
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "current password incorrect"})
		return
	}
	s.auth.ClearLoginFailures(clientKey)

	newUser := strings.TrimSpace(body.NewUsername)
	if newUser == "" {
		newUser = s.auth.Username()
	}
	checkPass := body.NewPassword
	if checkPass == "" {
		checkPass = strings.Repeat("x", auth.MinPasswordLength) // username-only change
	}
	if msg := auth.ValidateCredentialsInput(newUser, checkPass); msg != "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": msg})
		return
	}
	if err := s.auth.UpdateCredentials(newUser, body.NewPassword); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to update credentials"})
		return
	}
	_ = s.auth.DestroyOtherSessions(r)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "username": newUser})
}

func (s *Server) handleMedia(w http.ResponseWriter, r *http.Request) {
	rel := strings.TrimPrefix(r.URL.Path, "/media/")
	cleaned := filepath.ToSlash(filepath.Clean(rel))
	if strings.Contains(cleaned, "..") || (!strings.HasPrefix(cleaned, "wallpapers/") && !strings.HasPrefix(cleaned, "icons/")) {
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
		if strings.HasPrefix(reqPath, "assets/") {
			// Their names change with their content.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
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

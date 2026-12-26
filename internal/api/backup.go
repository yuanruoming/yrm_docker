package api

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/version"
)

// Backup: one .zip with the home page (settings, categories, apps, wallpapers, icons)
// and every Compose project's compose file and .env. Container data / volumes, the
// account and sessions are not included. Restore is two steps: upload (inspect what
// is inside), then restore the parts the user ticked. Nothing is started afterwards.

const (
	backupApp          = "yrm_docker"
	backupFormat       = 1
	backupMaxUpload    = 512 << 20
	backupMaxEntry     = 64 << 20
	backupPendingName  = "restore-pending.zip"
	backupManifestName = "manifest.json"
	backupHomeName     = "home.json"
)

var backupMediaDirs = []string{"wallpapers", "icons"}

type backupProject struct {
	Name string `json:"name"`
	Dir  string `json:"dir"`
	File string `json:"file"`
	Env  bool   `json:"env"`
	Path string `json:"path"` // folder inside the zip
}

type backupManifest struct {
	App        string          `json:"app"`
	Format     int             `json:"format"`
	Version    string          `json:"version"`
	Created    int64           `json:"created"`
	Apps       int             `json:"apps"`
	Categories int             `json:"categories"`
	Wallpapers int             `json:"wallpapers"`
	Icons      int             `json:"icons"`
	Projects   []backupProject `json:"projects"`
}

func (s *Server) handleBackupDownload(w http.ResponseWriter, _ *http.Request) {
	home, err := s.store.ExportHome()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	projects, _ := s.compose.ScanProjects()

	m := backupManifest{
		App: backupApp, Format: backupFormat, Version: version.Short(), Created: time.Now().Unix(),
		Apps: len(home.Apps), Categories: len(home.Categories),
	}
	media := map[string][]string{}
	for _, sub := range backupMediaDirs {
		entries, _ := os.ReadDir(filepath.Join(s.store.DataDir, sub))
		for _, e := range entries {
			if e.Type().IsRegular() {
				media[sub] = append(media[sub], e.Name())
			}
		}
	}
	m.Wallpapers, m.Icons = len(media["wallpapers"]), len(media["icons"])

	type projectFiles struct {
		compose []byte
		env     string
	}
	var files []projectFiles
	for _, p := range projects {
		b, err := os.ReadFile(filepath.Join(p.Dir, p.File))
		if err != nil {
			continue
		}
		env, hasEnv, _ := s.compose.ReadEnv(p.Dir)
		m.Projects = append(m.Projects, backupProject{
			Name: p.Name, Dir: p.Dir, File: p.File, Env: hasEnv,
			Path: fmt.Sprintf("projects/%d", len(m.Projects)+1),
		})
		files = append(files, projectFiles{compose: b, env: env})
	}

	name := "yrm_docker-backup-" + time.Now().Format("2006-01-02-1504") + ".zip"
	w.Header().Set("Content-Type", "application/zip")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Header().Set("Cache-Control", "no-store")
	zw := zip.NewWriter(w)
	defer zw.Close()

	add := func(name string, data []byte) error {
		f, err := zw.Create(name)
		if err != nil {
			return err
		}
		_, err = f.Write(data)
		return err
	}
	addJSON := func(name string, v any) error {
		b, err := json.MarshalIndent(v, "", "  ")
		if err != nil {
			return err
		}
		return add(name, b)
	}
	fail := func(err error) { log.Printf("[backup] writing zip failed: %v", err) }

	if err := addJSON(backupManifestName, m); err != nil {
		fail(err)
		return
	}
	if err := addJSON(backupHomeName, home); err != nil {
		fail(err)
		return
	}
	for _, sub := range backupMediaDirs {
		for _, n := range media[sub] {
			b, err := os.ReadFile(filepath.Join(s.store.DataDir, sub, n))
			if err != nil {
				continue
			}
			if err := add("media/"+sub+"/"+n, b); err != nil {
				fail(err)
				return
			}
		}
	}
	for i, p := range m.Projects {
		if err := add(p.Path+"/"+p.File, files[i].compose); err != nil {
			fail(err)
			return
		}
		if p.Env {
			if err := add(p.Path+"/.env", []byte(files[i].env)); err != nil {
				fail(err)
				return
			}
		}
	}
}

func (s *Server) pendingBackupPath() string {
	return filepath.Join(s.store.DataDir, backupPendingName)
}

func readZipFile(f *zip.File) ([]byte, error) {
	if f.UncompressedSize64 > backupMaxEntry {
		return nil, fmt.Errorf("%s is too large", f.Name)
	}
	rc, err := f.Open()
	if err != nil {
		return nil, err
	}
	defer rc.Close()
	return io.ReadAll(io.LimitReader(rc, backupMaxEntry))
}

func openBackup(p string) (*zip.ReadCloser, map[string]*zip.File, backupManifest, error) {
	var m backupManifest
	zr, err := zip.OpenReader(p)
	if err != nil {
		return nil, nil, m, errors.New("This is not a zip file.")
	}
	files := map[string]*zip.File{}
	for _, f := range zr.File {
		files[f.Name] = f
	}
	mf, ok := files[backupManifestName]
	if !ok {
		zr.Close()
		return nil, nil, m, errors.New("This zip is not a yrm_docker backup.")
	}
	b, err := readZipFile(mf)
	if err == nil {
		err = json.Unmarshal(b, &m)
	}
	if err != nil || m.App != backupApp {
		zr.Close()
		return nil, nil, m, errors.New("This zip is not a yrm_docker backup.")
	}
	if m.Format > backupFormat {
		zr.Close()
		return nil, nil, m, errors.New("This backup was made by a newer yrm_docker. Update first.")
	}
	return zr, files, m, nil
}

// handleBackupInspect stores the uploaded zip and describes what it contains.
func (s *Server) handleBackupInspect(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, backupMaxUpload)
	if err := r.ParseMultipartForm(32 << 20); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "The file is too large or the upload failed."})
		return
	}
	defer r.MultipartForm.RemoveAll()
	file, _, err := r.FormFile("file")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "file field required"})
		return
	}
	defer file.Close()

	dest := s.pendingBackupPath()
	// The zip holds .env passwords. Opening an existing file would keep its old mode.
	_ = os.Remove(dest)
	out, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	_, err = io.Copy(out, file)
	out.Close()
	if err != nil {
		_ = os.Remove(dest)
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}

	zr, _, m, err := openBackup(dest)
	if err != nil {
		_ = os.Remove(dest)
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	zr.Close()

	type projectInfo struct {
		Index   int    `json:"index"`
		Name    string `json:"name"`
		Dir     string `json:"dir"`
		Env     bool   `json:"env"`
		Exists  bool   `json:"exists"`
		Allowed bool   `json:"allowed"` // inside this yrm_docker's stack roots
	}
	list := make([]projectInfo, 0, len(m.Projects))
	for i, p := range m.Projects {
		_, exists := compose.FindComposeFile(p.Dir)
		list = append(list, projectInfo{
			Index: i, Name: p.Name, Dir: p.Dir, Env: p.Env,
			Exists: exists, Allowed: s.compose.IsAllowedPath(p.Dir),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"created":    m.Created,
		"version":    m.Version,
		"apps":       m.Apps,
		"categories": m.Categories,
		"wallpapers": m.Wallpapers,
		"icons":      m.Icons,
		"projects":   list,
	})
}

// handleBackupRestore restores the ticked parts of the uploaded backup.
func (s *Server) handleBackupRestore(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Home     bool  `json:"home"`
		Projects []int `json:"projects"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 64*1024)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	zr, files, m, err := openBackup(s.pendingBackupPath())
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Upload the backup again."})
		return
	}
	defer zr.Close()

	var restored, failed []string
	if body.Home {
		if err := s.restoreHome(files); err != nil {
			failed = append(failed, "Home page: "+err.Error())
		} else {
			restored = append(restored, "Home page")
		}
	}
	for _, i := range body.Projects {
		if i < 0 || i >= len(m.Projects) {
			continue
		}
		p := m.Projects[i]
		if err := s.restoreProject(files, p); err != nil {
			failed = append(failed, p.Name+": "+err.Error())
		} else {
			restored = append(restored, p.Name)
		}
	}
	log.Printf("[backup] restored: %s; failed: %d", strings.Join(restored, ", "), len(failed))
	writeJSON(w, http.StatusOK, map[string]any{"restored": restored, "failed": failed})
}

func (s *Server) restoreHome(files map[string]*zip.File) error {
	f, ok := files[backupHomeName]
	if !ok {
		return errors.New("missing from the backup")
	}
	b, err := readZipFile(f)
	if err != nil {
		return err
	}
	var home db.HomeData
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&home); err != nil {
		return err
	}
	// Media first: the restored settings and apps point at these files.
	for name, f := range files {
		dir, base := path.Split(name)
		sub := strings.TrimSuffix(strings.TrimPrefix(dir, "media/"), "/")
		if !strings.HasPrefix(dir, "media/") || base == "" || strings.ContainsAny(base, `/\`) || strings.HasPrefix(base, ".") {
			continue
		}
		if sub != "wallpapers" && sub != "icons" {
			continue
		}
		data, err := readZipFile(f)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(s.store.DataDir, sub, base), data, 0o644); err != nil {
			return err
		}
	}
	apps := home.Apps[:0]
	for _, a := range home.Apps {
		if u, _ := a["url"].(string); safeAppURL(u) {
			apps = append(apps, a)
		}
	}
	home.Apps = apps
	return s.store.ImportHome(home)
}

func (s *Server) restoreProject(files map[string]*zip.File, p backupProject) error {
	if !s.compose.IsAllowedPath(p.Dir) {
		return errors.New("folder is outside this yrm_docker's stack roots")
	}
	f, ok := files[p.Path+"/"+p.File]
	if !ok {
		return errors.New("compose file missing from the backup")
	}
	content, err := readZipFile(f)
	if err != nil {
		return err
	}
	if _, err := s.compose.SaveYAML(p.Dir, p.File, string(content)); err != nil {
		return err
	}
	if p.Env {
		if ef, ok := files[p.Path+"/.env"]; ok {
			env, err := readZipFile(ef)
			if err != nil {
				return err
			}
			if err := s.compose.SaveEnv(p.Dir, string(env)); err != nil {
				return err
			}
		}
	}
	return nil
}

// handleBackupDiscard drops an uploaded backup the user decided not to restore.
func (s *Server) handleBackupDiscard(w http.ResponseWriter, _ *http.Request) {
	_ = os.Remove(s.pendingBackupPath())
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

package api

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/files"
	"yrm_docker/internal/version"
)

// Project backups (Settings › Backup): one .tar.gz per project in a folder the user chose.
// Projects whose data is included are stopped one after another, so that no database is
// copied while it is written to, and started again whatever happens.

const (
	backupDirKey    = "backup_dir"
	backupDiskKey   = "backup_disk"   // backup.DiskID of that folder
	backupResumeKey = "backup_resume" // what to put right when the panel is killed meanwhile
	backupMargin    = 64 << 20
)

// isBackupName goes by the ending only: what is in a file says whether it is a backup, so
// that one may be renamed or come from another server.
func isBackupName(name string) bool {
	return strings.HasSuffix(name, ".tar.gz") && !strings.HasPrefix(name, ".")
}

type backups struct {
	mu       sync.Mutex
	job      *backupJob
	infos    map[string]backupInfo // archives already looked into
	sizes    map[string]int64      // volumes
	sizesAt  time.Time
	sizeLock sync.Mutex
	cleaning bool // Clean Up is running

	logLock      sync.Mutex
	scheduleLock sync.Mutex
}

// ---- Where the backups go ----

// checkBackupDir says why backups cannot be kept in dir.
func (s *Server) checkBackupDir(dir string, g files.Guard) error {
	if !s.files.IsDir(dir) {
		return errors.New("Backup folder unavailable")
	}
	if !s.files.Writable(dir, g) {
		return errors.New("yrm_docker's own folder cannot hold the backups.")
	}
	for _, p := range g.Projects {
		if pathWithin(dir, p) || pathWithin(realDir(dir), realDir(p)) {
			return fmt.Errorf("This folder belongs to the project %s.", filepath.Base(p))
		}
	}
	for _, r := range s.compose.Roots {
		if realDir(dir) == realDir(r) {
			return errors.New("Projects are kept here. Choose or create a folder in it.")
		}
	}
	return nil
}

func realDir(p string) string {
	if r, err := filepath.EvalSymlinks(p); err == nil {
		return r
	}
	return filepath.Clean(p)
}

// backupDir returns the chosen folder, with an error when it cannot be used now.
func (s *Server) backupDir(g files.Guard) (string, error) {
	dir := s.store.GetSetting(backupDirKey)
	if dir == "" {
		return "", errors.New("Choose a folder first.")
	}
	if err := s.checkBackupDir(dir, g); err != nil {
		return dir, err
	}
	if id := s.store.GetSetting(backupDiskKey); id != "" && id != backup.DiskID(dir) {
		return dir, errors.New("Another disk than before is at this folder. Is the right one mounted? If so, choose the folder again.")
	}
	return dir, nil
}

func (s *Server) handleBackupFolder(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path string `json:"path"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	if s.backupRunning() {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "A backup is running."})
		return
	}
	dir := filepath.Clean(body.Path)
	err := s.checkBackupDir(dir, s.fileGuard(r.Context()))
	if err == nil {
		err = errors.Join(s.store.SetSetting(backupDirKey, dir), s.store.SetSetting(backupDiskKey, backup.DiskID(dir)))
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ---- What a project consists of ----

type backupPart struct {
	ID       string `json:"id"`
	Kind     string `json:"kind"` // folder | files | volume | mount
	Label    string `json:"label"`
	Optional bool   `json:"optional"` // outside the project folder: only when asked for
	Problem  string `json:"problem,omitempty"`
	source   string
	paths    []string // files: the loose files of the project folder
}

// hostPath reports mounts that are part of the system, not data of an app.
func hostPath(p string) bool {
	if p == "/" {
		return true
	}
	for _, sys := range []string{"/proc", "/sys", "/dev", "/run", "/var/run", "/etc", "/usr", "/lib", "/boot", "/tmp", "/var/lib/docker", "/var/log"} {
		if pathWithin(p, sys) {
			return true
		}
	}
	return false
}

// backupParts lists the data of a project besides its compose file and .env.
func (s *Server) backupParts(ctx context.Context, p compose.Project, list []docker.ContainerSummary, volumes map[string]string, dest string, projects []compose.Project) ([]backupPart, error) {
	entries, err := os.ReadDir(p.Dir)
	if err != nil {
		return nil, err
	}
	var parts []backupPart
	loose := backupPart{ID: "files", Kind: "files", Label: "Other files", source: p.Dir}
	for _, e := range entries {
		name := e.Name()
		switch {
		case name == p.File, name == ".env", name == "lost+found", strings.HasPrefix(name, files.RestorePrefix):
		case e.IsDir():
			part := backupPart{ID: "folder:" + name, Kind: "folder", Label: name, source: filepath.Join(p.Dir, name)}
			if !utf8.ValidString(name) { // backup.json could not hold it, so it could not be imported
				part.Problem = "The folder name is not UTF-8"
			}
			parts = append(parts, part)
		default:
			loose.paths = append(loose.paths, filepath.Join(p.Dir, name))
		}
	}
	if len(loose.paths) > 0 {
		parts = append(parts, loose)
	}

	var mounts []compose.Volume
	created := false
	for _, c := range list {
		if strings.EqualFold(c.ComposeProject, p.Name) {
			created = true
			for _, m := range c.Mounts {
				mounts = append(mounts, compose.Volume{Source: m.Source, Dest: m.Dest})
			}
		}
	}
	if !created {
		if mounts, err = s.compose.Volumes(ctx, p.Dir); err != nil {
			parts = append(parts, backupPart{ID: "unknown", Kind: "volume", Label: "Volumes", Problem: "The compose file could not be read"})
		}
	}
	// Also those of a container that was deleted: the label is on the volume itself.
	for name, project := range volumes {
		if project != "" && strings.EqualFold(project, p.Name) {
			mounts = append(mounts, compose.Volume{Source: name})
		}
	}
	// Docker lists them in a different order every time.
	slices.SortStableFunc(mounts, func(a, b compose.Volume) int { return strings.Compare(a.Source, b.Source) })
	seen := map[string]bool{}
	for _, m := range mounts {
		if m.Source == "" || seen[m.Source] {
			continue
		}
		seen[m.Source] = true
		if !strings.HasPrefix(m.Source, "/") {
			if _, there := volumes[m.Source]; there {
				label := m.Source
				if len(label) == 64 && m.Dest != "" { // made by Docker, because the compose file does not mention it
					label = m.Dest
				}
				parts = append(parts, backupPart{ID: "volume:" + m.Source, Kind: "volume", Label: label, source: m.Source})
			}
			continue
		}
		src := realDir(m.Source)
		if hostPath(src) || pathWithin(src, p.Dir) || slices.ContainsFunc(projects, func(o compose.Project) bool { return pathWithin(o.Dir, src) }) {
			continue
		}
		part := backupPart{ID: "mount:" + src, Kind: "mount", Label: src, Optional: true, source: src}
		if part.Problem = s.mountProblem(src, dest); !s.visible(src) {
			part.Problem = "Not visible to YRM Docker"
		}
		parts = append(parts, part)
	}
	return parts, nil
}

func (s *Server) mountProblem(src, dest string) string {
	switch {
	case slices.ContainsFunc(append(slices.Clone(s.files.Roots), s.compose.Roots...), func(r string) bool { return pathWithin(filepath.Clean(r), src) }):
		return "Whole location, not included"
	case dest != "" && pathWithin(realDir(dest), realDir(src)):
		return "Holds the backups"
	}
	return ""
}

// visible: path is a folder or file of the host that is mounted into the panel.
func (s *Server) visible(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	if s.compose.IsAllowedPath(path) {
		return true
	}
	return s.files.Exists(path) == nil
}

// ownData: the panel's own folder needs a copy of the database instead of the live one.
func (s *Server) ownData(snapshot string) *backup.OwnData {
	info, err := os.Stat(s.store.DataDir)
	if err != nil {
		return nil
	}
	return &backup.OwnData{Dir: info, DB: "yrm_docker.db", Snapshot: snapshot, Skip: []string{
		"yrm_docker.db-wal", "yrm_docker.db-shm", "thumbs", backupPendingName, backupSnapshotName,
	}}
}

const backupSnapshotName = "backup-snapshot.db"

// ---- The page ----

type backupInfo struct {
	Path    string `json:"path"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
	Created int64  `json:"created"`
	Size    int64  `json:"size"`

	schedule string
	mod      time.Time
}

// listBackups finds the backups in dir and in the folders in it, newest first.
func (s *Server) listBackups(dir string) []backupInfo {
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	known := map[string]backupInfo{}
	out := []backupInfo{}
	add := func(path string, it os.DirEntry) {
		info, err := it.Info()
		if err != nil || !info.Mode().IsRegular() || !isBackupName(it.Name()) {
			return
		}
		b, ok := s.backups.infos[path]
		if !ok || b.Size != info.Size() || !b.mod.Equal(info.ModTime()) {
			m, err := backup.ReadManifest(path)
			if err != nil {
				return
			}
			b = backupInfo{Path: path, Project: m.Project, Dir: m.Dir, Created: m.Created, Size: info.Size(), schedule: m.Schedule, mod: info.ModTime()}
		}
		known[path] = b
		out = append(out, b)
	}
	items, _ := os.ReadDir(dir)
	for _, it := range items {
		path := filepath.Join(dir, it.Name())
		if !it.IsDir() {
			add(path, it)
			continue
		}
		inside, _ := os.ReadDir(path)
		for _, f := range inside {
			add(filepath.Join(path, f.Name()), f)
		}
	}
	s.backups.infos = known
	sort.SliceStable(out, func(i, j int) bool { return out[i].Created > out[j].Created })
	return out
}

func (s *Server) handleBackups(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	projects, err := s.compose.ScanProjects()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	volumes, _ := s.docker.Volumes(ctx)
	g := s.fileGuard(ctx)

	type folder struct {
		Path     string `json:"path"`
		Problem  string `json:"problem,omitempty"`
		Free     uint64 `json:"free"`
		SameDisk bool   `json:"sameDisk"`
	}
	dir, problem := s.backupDir(g)
	to := folder{Path: dir}
	found := []backupInfo{}
	if dir != "" && problem != nil {
		to.Problem = problem.Error()
	}
	if problem == nil {
		_, to.Free, _ = diskSpace(dir)
		to.SameDisk = slices.ContainsFunc(s.compose.Roots, func(root string) bool { return backup.SameDisk(dir, root) })
		found = s.listBackups(dir)
	}

	type item struct {
		Name    string       `json:"name"`
		Dir     string       `json:"dir"`
		Self    bool         `json:"self,omitempty"`
		Running bool         `json:"running"` // has to be stopped for its data
		Env     bool         `json:"env"`
		Parts   []backupPart `json:"parts"`
	}
	failed := s.failedBackups()
	maps.DeleteFunc(failed, func(dir string, _ backupFailure) bool {
		return !slices.ContainsFunc(projects, func(p compose.Project) bool { return p.Dir == dir })
	})
	type plan struct {
		schedule
		Next int64 `json:"next"`
	}
	planned := []plan{}
	for _, c := range s.schedules() {
		planned = append(planned, plan{c, c.next(time.Now()).Unix()})
	}
	items := make([]item, len(projects))
	for i, p := range projects {
		_, env, _ := s.compose.ReadEnv(p.Dir)
		it := item{Name: p.Name, Dir: p.Dir, Env: env, Self: s.isSelfTarget(ctx, p.Name, p.Dir), Parts: []backupPart{}}
		it.Running = !it.Self && len(activeContainers(list, p.Name)) > 0
		if parts, err := s.backupParts(ctx, p, list, volumes, dir, projects); err == nil && parts != nil {
			it.Parts = parts
		}
		items[i] = it
	}
	sort.SliceStable(items, func(i, j int) bool { return !items[i].Self && items[j].Self })
	writeJSON(w, http.StatusOK, map[string]any{"folder": to, "projects": items, "backups": found, "runs": s.backupRuns(), "failed": failed, "schedules": planned, "job": s.backupStatus()})
}

func (s *Server) volumeSizes(ctx context.Context) map[string]int64 {
	s.backups.sizeLock.Lock()
	defer s.backups.sizeLock.Unlock()
	if time.Since(s.backups.sizesAt) > time.Minute {
		if sizes, err := s.docker.VolumeSizes(ctx); err == nil {
			s.backups.sizes, s.backups.sizesAt = sizes, time.Now()
		}
	}
	return s.backups.sizes
}

// partSize returns -1 when it could not be counted (in time).
func (s *Server) partSize(ctx context.Context, p backupPart) int64 {
	if p.Problem != "" {
		return -1
	}
	if p.Kind == "volume" {
		if n, ok := s.volumeSizes(ctx)[p.source]; ok {
			return n
		}
		return -1
	}
	paths := p.paths
	if p.Kind != "files" {
		paths = []string{p.source}
	}
	var sum int64
	for _, path := range paths {
		n, err := backup.Measure(ctx, path, s.ownData(""))
		if err != nil {
			return -1
		}
		sum += n
	}
	return sum
}

func (s *Server) handleBackupSizes(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	p, parts, err := s.projectParts(ctx, filepath.Clean(r.URL.Query().Get("dir")), "")
	if err != nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	sizes := map[string]int64{}
	for _, part := range parts {
		sizes[part.ID] = s.partSize(ctx, part)
	}
	writeJSON(w, http.StatusOK, map[string]any{"dir": p.Dir, "sizes": sizes})
}

func (s *Server) projectParts(ctx context.Context, dir, dest string) (compose.Project, []backupPart, error) {
	projects, err := s.compose.ScanProjects()
	if err != nil {
		return compose.Project{}, nil, err
	}
	i := slices.IndexFunc(projects, func(p compose.Project) bool { return p.Dir == dir })
	if i < 0 {
		return compose.Project{}, nil, errors.New("The project is not there any more.")
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return projects[i], nil, err
	}
	volumes, err := s.docker.Volumes(ctx)
	if err != nil {
		return projects[i], nil, err
	}
	parts, err := s.backupParts(ctx, projects[i], list, volumes, dest, projects)
	return projects[i], parts, err
}

// backupFile checks that path is one of the backups in the chosen folder, which it returns
// too.
func (s *Server) backupFile(path string) (file, dir string, err error) {
	file = filepath.Clean(path)
	if dir, err = s.backupDir(s.fileGuard(context.Background())); err != nil {
		return "", "", err
	}
	parent := filepath.Dir(file)
	info, err := os.Lstat(file)
	if parent != filepath.Clean(dir) && filepath.Dir(parent) != filepath.Clean(dir) || !isBackupName(filepath.Base(file)) || err != nil || !info.Mode().IsRegular() {
		return "", "", errors.New("This is not a backup.")
	}
	return file, dir, nil
}

// ---- Backing up ----

type backupItem struct {
	Name  string `json:"name"`
	Dir   string `json:"dir"`
	State string `json:"state"` // waiting | checking | preparing | stopping | packing | unpacking | starting | saving | done | failed | canceled
	Error string `json:"error,omitempty"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`

	parts []string
	pick  *scheduleProject // instead of parts
}

type backupJob struct {
	mu      sync.Mutex
	id      string
	kind    string
	items   []backupItem
	running bool
	cancel  context.CancelFunc

	schedule string // ID, with how many of its backups are kept
	keep     int
}

func newBackupJob(kind string) (*backupJob, context.Context) {
	ctx, cancel := context.WithCancel(context.Background())
	return &backupJob{id: fmt.Sprint(time.Now().UnixNano()), kind: kind, running: true, cancel: cancel}, ctx
}

func (j *backupJob) update(i int, f func(*backupItem)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f(&j.items[i])
}

func (s *Server) currentBackup() *backupJob {
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	return s.backups.job
}

func (s *Server) backupRunning() bool {
	j := s.currentBackup()
	if j == nil {
		return false
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.running
}

func (s *Server) backupStatus() any {
	j := s.currentBackup()
	if j == nil {
		return nil
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	return map[string]any{"id": j.id, "kind": j.kind, "running": j.running, "items": slices.Clone(j.items)}
}

func (s *Server) handleBackupJob(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"job": s.backupStatus()})
}

func (s *Server) handleBackupCancel(w http.ResponseWriter, _ *http.Request) {
	if j := s.currentBackup(); j != nil {
		j.cancel()
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleBackupStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Projects []struct {
			Dir   string   `json:"dir"`
			Parts []string `json:"parts"`
		} `json:"projects"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	dir, err := s.backupDir(s.fileGuard(r.Context()))
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	projects, err := s.compose.ScanProjects()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	job, ctx := newBackupJob(kindBackup)
	for _, b := range body.Projects {
		i := slices.IndexFunc(projects, func(p compose.Project) bool { return p.Dir == b.Dir })
		if i >= 0 {
			job.items = append(job.items, backupItem{Name: projects[i].Name, Dir: b.Dir, State: "waiting", parts: b.Parts})
		}
	}
	if len(job.items) == 0 {
		job.cancel()
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Nothing is selected."})
		return
	}
	if err := s.beginJob(job); err != nil {
		job.cancel()
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	go s.runBackup(ctx, job, dir)
	writeJSON(w, http.StatusOK, map[string]any{"job": s.backupStatus()})
}

var errBackupRunning = errors.New("A backup is running.")

// backupsBusy says why neither a job nor Clean Up can start. The caller holds backups.mu.
func (s *Server) backupsBusy() error {
	if old := s.backups.job; old != nil {
		old.mu.Lock()
		defer old.mu.Unlock()
		if old.running {
			return errBackupRunning
		}
	}
	// Its data is needed to put things right, and the next job would replace it.
	if s.store.GetSetting(backupResumeKey) != "" {
		return errors.New("The last backup or restore was interrupted and is being put right. Try again in a minute, or restart YRM Docker.")
	}
	if s.backups.cleaning {
		return errors.New("Clean Up is running.")
	}
	return nil
}

// beginJob makes job the current one. Only one runs at a time.
func (s *Server) beginJob(job *backupJob) error {
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	if err := s.backupsBusy(); err != nil {
		return err
	}
	s.backups.job = job
	return nil
}

// beginCleanup keeps jobs from starting until end is called: the containers of a project
// that is stopped for its backup would be deleted, and its volumes with them.
func (s *Server) beginCleanup() (end func(), err error) {
	s.backups.mu.Lock()
	defer s.backups.mu.Unlock()
	if err := s.backupsBusy(); err != nil {
		return nil, err
	}
	s.backups.cleaning = true
	return func() {
		s.backups.mu.Lock()
		defer s.backups.mu.Unlock()
		s.backups.cleaning = false
	}, nil
}

// inBackup reports whether a backup or import has the project of this container stopped.
func (s *Server) inBackup(ctx context.Context, id string) bool {
	held := s.tasks.held()
	if len(held) == 0 {
		return false
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return false
	}
	i := slices.IndexFunc(list, func(c docker.ContainerSummary) bool { return c.ID == id || c.ShortID == id || c.Name == id })
	if i < 0 || list[i].ComposeProject == "" {
		return false
	}
	projects, _ := s.compose.ScanProjects()
	return slices.ContainsFunc(projects, func(p compose.Project) bool {
		return strings.EqualFold(p.Name, list[i].ComposeProject) && slices.Contains(held, p.Dir)
	})
}

// finish sets how item i ended.
func (j *backupJob) finish(i int, err error) {
	j.update(i, func(it *backupItem) {
		switch {
		case errors.Is(err, context.Canceled):
			it.State = "canceled"
		case err != nil:
			it.State, it.Error = "failed", files.Explain(err)
			log.Printf("[backup] %s: %v", it.Name, err)
		default:
			it.State = "done"
		}
	})
}

// worse adds what went wrong while things were put right after err. That is not a cancel
// any more: it would be shown as if nothing had happened.
func worse(err error, what string, e error) error {
	why := "Canceled"
	switch {
	case err == nil:
		return fmt.Errorf("%s: %w", what, e)
	case !errors.Is(err, context.Canceled):
		why = strings.TrimSuffix(files.Explain(err), ".")
	}
	return fmt.Errorf("%s. %s: %v", why, what, e)
}

func (j *backupJob) end() {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.running = false
}

func (s *Server) runBackup(ctx context.Context, job *backupJob, dest string) {
	defer job.cancel()
	started := time.Now()
	s.saveJournal(job.kind, started, job.items)
	for i := range job.items {
		job.finish(i, s.backupProject(ctx, job, i, dest, started))
		s.saveJournal(job.kind, started, job.items)
	}
	s.logRun(job.kind, started, job.items)
	s.clearJournal()
	job.end()
}

// forgetJob keeps a panel that starts with this copy from thinking it was interrupted.
func forgetJob(ctx context.Context, snapshot string) error {
	db, err := sql.Open("sqlite", snapshot)
	if err != nil {
		return err
	}
	_, err = db.ExecContext(ctx, `DELETE FROM settings WHERE key = ?`, backupJobKey)
	return errors.Join(err, db.Close())
}

// resumeInfo is stored while a project is down, for a panel that is killed meanwhile.
type resumeInfo struct {
	Temp       string            `json:"temp"`
	Dir        string            `json:"dir"`
	File       string            `json:"file"`
	Containers map[string]string `json:"containers"` // ID → service

	Restore *restoreInfo `json:"restore,omitempty"`
	Up      bool         `json:"up,omitempty"`   // the compose file is another one now: `up` instead of `start`
	Skip    []string     `json:"skip,omitempty"` // services that were stopped before
}

func (s *Server) saveResume(r *resumeInfo) {
	v := ""
	if r != nil {
		b, _ := json.Marshal(r)
		v = string(b)
	}
	if err := s.store.SetSetting(backupResumeKey, v); err != nil {
		log.Printf("[backup] %v", err)
	}
}

func (s *Server) backupProject(ctx context.Context, job *backupJob, n int, dest string, started time.Time) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("internal error: %v", v)
		}
	}()
	if err := ctx.Err(); err != nil {
		return err
	}
	state := func(name string) { job.update(n, func(it *backupItem) { it.State = name }) }
	state("preparing")
	it := job.items[n] // the fields read here do not change any more

	release, ok := s.tasks.hold(it.Dir)
	if !ok {
		return errors.New("Another task is running.")
	}
	defer release()

	g := s.fileGuard(ctx)
	if _, err := s.backupDir(g); err != nil {
		return err
	}
	p, all, err := s.projectParts(ctx, it.Dir, dest)
	if err != nil {
		return err
	}
	if it.pick != nil {
		it.parts = it.pick.chosen(all)
	}
	var parts []backupPart
	var volumes []string
	var total int64
	for _, id := range it.parts {
		i := slices.IndexFunc(all, func(b backupPart) bool { return b.ID == id })
		if i < 0 {
			_, name, _ := strings.Cut(id, ":")
			return fmt.Errorf("%s is not there any more", name)
		}
		part := all[i]
		if part.Problem != "" {
			return fmt.Errorf("%s: %s", part.Label, part.Problem)
		}
		if size := s.partSize(ctx, part); size > 0 {
			total += size
		}
		if part.Kind == "volume" {
			volumes = append(volumes, part.source)
		}
		parts = append(parts, part)
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	job.update(n, func(it *backupItem) { it.Total = total })
	if _, free, err := diskSpace(dest); err == nil && int64(free) < total+backupMargin {
		return errors.New("There is not enough space for this in the backup folder.")
	}

	// Before anything about this backup is stored in the database.
	self := s.isSelfTarget(ctx, p.Name, p.Dir)
	var own *backup.OwnData
	if self && len(parts) > 0 {
		snapshot := filepath.Join(s.store.DataDir, backupSnapshotName)
		_ = os.Remove(snapshot)
		if _, err := s.store.DB.ExecContext(ctx, `VACUUM INTO ?`, snapshot); err != nil {
			return err
		}
		defer os.Remove(snapshot)
		if err := forgetJob(ctx, snapshot); err != nil {
			return err
		}
		own = s.ownData(snapshot)
	}

	// The file, next to the older backups of this project.
	if err := s.files.Mkdir(dest, p.Name, g); err != nil && !errors.Is(err, files.ErrExists) {
		return err
	}
	folder := filepath.Join(dest, p.Name)
	like, err := os.Stat(folder)
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(folder, files.BackupPrefix+"*") // only readable by its owner: .env holds passwords
	if err != nil {
		return err
	}
	resume := &resumeInfo{Temp: f.Name(), Dir: p.Dir, File: p.File}
	s.saveResume(resume)
	finished := false
	defer func() {
		if !finished {
			f.Close()
			_ = os.Remove(f.Name())
		}
		s.saveResume(nil)
	}()

	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return err
	}
	var reader *docker.VolumeReader
	if len(volumes) > 0 {
		if reader, err = s.docker.OpenVolumes(ctx, s.helperImage(ctx, list, p.Name), volumes); err != nil {
			return err
		}
		defer reader.Close()
	}

	start := func() error { return nil }
	if active := activeContainers(list, p.Name); len(parts) > 0 && !self && len(active) > 0 {
		state("stopping")
		resume.Containers = active
		s.saveResume(resume)
		start = sync.OnceValue(func() error {
			state("starting")
			return s.startAgain(*resume)
		})
		defer func() {
			e := start()
			if e == nil || errors.Is(err, errSavedNotStarted) {
				return
			}
			if ctx.Err() != nil {
				err = ctx.Err()
			}
			err = worse(err, "The project did not start again", e)
		}()
		if err := s.stopForBackup(ctx, *resume); err != nil {
			return err
		}
	}

	state("packing")
	m := backup.Manifest{App: backup.App, Format: backup.Format, Version: version.Short(), Created: started.Unix(), Project: p.Name, Dir: p.Dir, File: p.File, Config: true, Schedule: job.schedule}
	for i, part := range parts {
		mp := backup.Part{Kind: part.Kind, Label: part.Label, Source: part.source}
		switch part.Kind {
		case "files":
			mp.Path = "project"
		case "folder":
			mp.Path = "project/" + part.Label
		case "volume":
			mp.Path = "volumes/" + part.source
		case "mount":
			mp.Path = fmt.Sprintf("mounts/%d/%s", i, filepath.Base(part.source))
		}
		m.Parts = append(m.Parts, mp)
	}
	out, err := backup.NewWriter(f, m)
	if err != nil {
		return err
	}
	out.Own = own
	out.Progress = func(b int64) { job.update(n, func(it *backupItem) { it.Done += b }) }
	if err := out.AddFolder(p.Dir, "project"); err != nil {
		return err
	}
	for _, name := range []string{p.File, ".env"} {
		if err := out.Add(ctx, filepath.Join(p.Dir, name), "project/"+name); err != nil && !(name == ".env" && errors.Is(err, fs.ErrNotExist)) {
			return err
		}
	}
	for i, part := range parts {
		switch part.Kind {
		case "volume":
			err = addVolume(ctx, out, reader, part.source, m.Parts[i].Path)
		case "files":
			for _, path := range part.paths {
				if err = out.Add(ctx, path, "project/"+filepath.Base(path)); err != nil {
					break
				}
			}
		default:
			err = out.Add(ctx, part.source, m.Parts[i].Path)
		}
		if err != nil {
			return err
		}
	}
	if err := out.Close(); err != nil {
		return err
	}

	startErr := start()
	state("saving")
	if err := errors.Join(f.Sync(), f.Close()); err != nil {
		return err
	}
	backup.GiveTo(f.Name(), like)
	name := p.Name + "_" + started.Format("2006-01-02_1504")
	target := filepath.Join(folder, name+".tar.gz")
	for i := 2; ; i++ {
		if _, err := os.Lstat(target); errors.Is(err, fs.ErrNotExist) {
			break
		}
		target = filepath.Join(folder, fmt.Sprintf("%s-%d.tar.gz", name, i))
	}
	if err := os.Rename(f.Name(), target); err != nil {
		return err
	}
	finished = true
	if job.schedule != "" {
		s.pruneScheduled(dest, folder, p.Name, job.schedule, job.keep, target)
	}
	if startErr != nil {
		return fmt.Errorf("The backup is saved, but %w: %w", errSavedNotStarted, startErr)
	}
	return nil
}

func addVolume(ctx context.Context, out *backup.Writer, reader *docker.VolumeReader, volume, name string) error {
	r, err := reader.Tar(ctx, volume)
	if err != nil {
		return err
	}
	defer r.Close()
	return out.AddTar(ctx, r, name)
}

// helperImage is an image that is surely there, for a container that never runs.
func (s *Server) helperImage(ctx context.Context, list []docker.ContainerSummary, project string) string {
	if self, err := s.docker.Self(ctx); err == nil {
		return self.ImageID
	}
	for _, c := range list {
		if strings.EqualFold(c.ComposeProject, project) {
			return c.ImageID
		}
	}
	if len(list) > 0 {
		return list[0].ImageID
	}
	return ""
}

// activeContainers returns the containers of a project that are up: ID → service.
func activeContainers(list []docker.ContainerSummary, project string) map[string]string {
	out := map[string]string{}
	for _, c := range list {
		if strings.EqualFold(c.ComposeProject, project) && (c.State == "running" || c.State == "restarting" || c.State == "paused") {
			out[c.ID] = c.ComposeService
		}
	}
	return out
}

// stillWrong returns the containers of r that are not up (want true) or not down, and the
// services whose container was deleted meanwhile without another one in its place.
func (s *Server) stillWrong(ctx context.Context, r resumeInfo, want bool) (wrong []docker.ContainerSummary, gone []string, err error) {
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return nil, nil, err
	}
	there, running := map[string]bool{}, activeContainers(list, compose.ProjectName(r.Dir, r.File))
	for _, c := range list {
		there[c.ID] = true
		up := c.State == "running" || c.State == "restarting" || c.State == "paused"
		if _, ours := r.Containers[c.ID]; ours && up != want {
			wrong = append(wrong, c)
		}
	}
	replaced := slices.Collect(maps.Values(running))
	for id, service := range r.Containers {
		if !there[id] && !slices.Contains(replaced, service) && !slices.Contains(gone, service) {
			gone = append(gone, service)
		}
	}
	slices.Sort(gone)
	return wrong, gone, nil
}

// switchContainers uses compose, which knows the order, and Docker itself for what is
// left: compose refuses a file with an error in it.
func (s *Server) switchContainers(ctx context.Context, r resumeInfo, action string) error {
	var services []string
	for _, name := range r.Containers {
		if name != "" && !slices.Contains(services, name) {
			services = append(services, name)
		}
	}
	slices.Sort(services)
	if len(services) > 0 {
		if err := s.compose.RunCompose(ctx, r.Dir, r.File, action, services, io.Discard); err != nil {
			log.Printf("[backup] compose %s in %s: %v", action, r.Dir, err)
		}
	}
	left, gone, err := s.stillWrong(ctx, r, action == "start")
	if err != nil {
		return err
	}
	for _, c := range left {
		if e := s.docker.ContainerAction(ctx, c.ID, action); e != nil {
			err = errors.Join(err, fmt.Errorf("%s could not be %s: %w", c.Name, map[string]string{"start": "started", "stop": "stopped"}[action], e))
		}
	}
	if action == "start" && len(gone) > 0 {
		err = errors.Join(err, fmt.Errorf("the container of %s was deleted", strings.Join(gone, ", ")))
	}
	return err
}

func (s *Server) stopForBackup(ctx context.Context, r resumeInfo) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	return s.switchContainers(ctx, r, "stop")
}

// startAgain also runs after a cancel, so it has a time limit of its own.
func (s *Server) startAgain(r resumeInfo) error {
	limit := 10 * time.Minute
	if r.Up {
		limit = time.Hour // on a new server every image has to be downloaded
	}
	ctx, cancel := context.WithTimeout(context.Background(), limit)
	defer cancel()
	if r.Up {
		return s.upAgain(ctx, r)
	}
	return s.switchContainers(ctx, r, "start")
}

// upAgain applies a restored compose file. What was stopped before stays stopped.
func (s *Server) upAgain(ctx context.Context, r resumeInfo) error {
	all, err := s.compose.ConfigHashes(ctx, r.Dir, r.File)
	if err != nil {
		return fmt.Errorf("the project did not start: %w", err)
	}
	var services []string
	for name := range all {
		if !slices.Contains(r.Skip, name) {
			services = append(services, name)
		}
	}
	if len(services) == 0 {
		return nil
	}
	slices.Sort(services)
	var out bytes.Buffer
	if err := s.compose.RunCompose(ctx, r.Dir, r.File, "up", services, &out); err != nil {
		lines := strings.Split(strings.TrimSpace(out.String()), "\n")
		return fmt.Errorf("the project did not start: %s", strings.TrimSpace(lines[len(lines)-1]))
	}
	return nil
}

// finishInterruptedBackup starts what a killed panel had stopped, and removes its
// unfinished file.
func (s *Server) finishInterruptedBackup() {
	raw := s.store.GetSetting(backupResumeKey)
	if raw == "" {
		return
	}
	var r resumeInfo
	err := json.Unmarshal([]byte(raw), &r)
	if err != nil {
		s.saveResume(nil)
		return
	}
	log.Printf("[backup] the last backup of %s was interrupted", r.Dir)
	if strings.HasPrefix(filepath.Base(r.Temp), files.BackupPrefix) {
		_ = os.Remove(r.Temp)
	}
	_ = os.Remove(filepath.Join(s.store.DataDir, backupSnapshotName))
	release, ok := s.tasks.hold(r.Dir)
	if ok {
		defer release()
	}
	for try := 0; try < 10; try++ {
		if try > 0 {
			time.Sleep(15 * time.Second)
		}
		if err = s.putRight(&r); err == nil {
			break
		}
		log.Printf("[backup] %v", err)
	}
	// Without its old data back, a project must not start, and the next try needs to
	// know what to do.
	if r.Restore == nil {
		s.saveResume(nil)
	}
}

func (s *Server) putRight(r *resumeInfo) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	s.docker.RemoveBackupHelpers(ctx) // one may still be at work
	if r.Restore != nil {
		if err := s.settle(ctx, r.Restore); err != nil {
			return err
		}
		r.Restore = nil
	}
	if len(r.Containers) == 0 && !r.Up {
		return nil
	}
	return s.startAgain(*r)
}

package api

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/files"
)

// Restoring a backup (Docker › Compose › Import). The archive is read to the end before anything
// is touched. Then the project stops, the data is unpacked next to the old data and both
// are swapped: until that has worked for every part, the old data can be brought back.

var volumeNameRE = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]*$`)

type restorePart struct {
	ID       int    `json:"id"`
	Kind     string `json:"kind"`
	Label    string `json:"label"`
	Optional bool   `json:"optional"` // replaces something outside the project: only when asked for
	Problem  string `json:"problem,omitempty"`
	target   string // folder, file or volume
	missing  bool   // volume that has to be created
}

type restorePlan struct {
	manifest backup.Manifest
	project  string
	dir      string
	file     string // name of the compose file in dir
	exists   bool
	self     bool
	active   map[string]string // containers that are up: ID → service
	list     []docker.ContainerSummary
	parts    []restorePart
}

// planRestore says what of a backup can go where. The manifest is only a file in a
// folder, so every target in it is checked again.
func (s *Server) planRestore(ctx context.Context, file, dest string) (*restorePlan, error) {
	m, err := backup.ReadManifest(file)
	if err != nil {
		return nil, fmt.Errorf("The backup cannot be read: %w", err)
	}
	if m.Format > backup.Format {
		return nil, errors.New("This backup was made by a newer YRM Docker.")
	}
	projects, err := s.compose.ScanProjects()
	if err != nil {
		return nil, err
	}
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return nil, err
	}
	volumes, err := s.docker.VolumeNames(ctx)
	if err != nil {
		return nil, err
	}
	p := &restorePlan{manifest: m, project: m.Project, dir: m.Dir, file: m.File, list: list}
	if i := slices.IndexFunc(projects, func(o compose.Project) bool { return o.Dir == m.Dir }); i >= 0 {
		p.exists, p.project, p.file = true, projects[i].Name, projects[i].File
	} else if err := s.checkNewProject(m, projects); err != nil {
		return nil, err
	}
	p.self = s.isSelfTarget(ctx, p.project, p.dir)
	p.active = activeContainers(list, p.project)
	for i, part := range m.Parts {
		r := restorePart{ID: i, Kind: part.Kind, Label: part.Label, target: part.Source}
		switch part.Kind {
		case "files":
			r.target = p.dir
		case "folder":
			r.target = filepath.Join(p.dir, part.Label)
			if part.Label == "" || part.Label != filepath.Base(part.Label) || part.Label == ".." || part.Label == "." {
				return nil, errors.New("The backup cannot be read: unexpected folder name")
			}
			if info, err := os.Lstat(r.target); err == nil && !info.IsDir() {
				r.Problem = "Not a folder any more"
			}
		case "volume":
			if !volumeNameRE.MatchString(part.Source) {
				return nil, errors.New("The backup cannot be read: unexpected volume name")
			}
			if r.missing = !volumes[part.Source]; r.missing && len(part.Source) == 64 {
				r.Problem = "This unnamed volume is gone"
			}
		case "mount":
			_, err := os.Lstat(part.Source)
			r.Optional = !errors.Is(err, fs.ErrNotExist)
			r.Problem = s.restoreMountProblem(part.Source, dest, p.dir, projects)
		default:
			return nil, errors.New("This backup was made by a newer YRM Docker.")
		}
		p.parts = append(p.parts, r)
	}
	return p, nil
}

func (s *Server) checkNewProject(m backup.Manifest, projects []compose.Project) error {
	inside := slices.ContainsFunc(projects, func(o compose.Project) bool { return pathWithin(m.Dir, o.Dir) || pathWithin(o.Dir, m.Dir) })
	isRoot := slices.ContainsFunc(s.compose.Roots, func(r string) bool { return pathWithin(filepath.Clean(r), m.Dir) })
	switch {
	case !filepath.IsAbs(m.Dir) || filepath.Clean(m.Dir) != m.Dir || !s.compose.IsAllowedPath(m.Dir) || inside || isRoot || !compose.IsComposeFile(m.File):
		return fmt.Errorf("This backup belongs in %s, which is not a place for projects here.", m.Dir)
	case !m.Config:
		return errors.New("The project is gone, and this backup has no compose file to bring it back.")
	}
	return nil
}

func (s *Server) restoreMountProblem(src, dest, dir string, projects []compose.Project) string {
	if !filepath.IsAbs(src) || filepath.Clean(src) != src || hostPath(src) || pathWithin(src, dir) ||
		slices.ContainsFunc(projects, func(o compose.Project) bool { return pathWithin(o.Dir, src) || pathWithin(src, o.Dir) }) {
		return "Cannot be restored here"
	}
	// It may have been deleted; then its parent folder has to be there.
	if _, err := os.Lstat(src); err != nil && !s.visible(filepath.Dir(src)) || err == nil && !s.visible(src) {
		return "Not visible to YRM Docker"
	}
	if realDir(src) != src {
		return "This is a link now"
	}
	return s.mountProblem(src, dest)
}

func (s *Server) handleBackupContents(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	file, dir, err := s.backupFile(r.URL.Query().Get("path"))
	var p *restorePlan
	if err == nil {
		p, err = s.planRestore(ctx, file, dir)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	parts := p.parts
	if parts == nil {
		parts = []restorePart{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"project": p.project, "exists": p.exists, "self": p.self, "config": p.manifest.Config, "parts": parts,
	})
}

func (s *Server) handleBackupRestoreStart(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Path        string `json:"path"`
		Config      bool   `json:"config"`
		Parts       []int  `json:"parts"`
		BackupFirst bool   `json:"backupFirst"`
	}
	if !decodeBody(w, r, &body) {
		return
	}
	file, dir, err := s.backupFile(body.Path)
	var p *restorePlan
	if err == nil {
		p, err = s.planRestore(r.Context(), file, dir)
	}
	if err == nil {
		err = p.check(body.Config, body.Parts)
	}
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	ctx, cancel := context.WithCancel(context.Background())
	job := &backupJob{id: fmt.Sprint(time.Now().UnixNano()), kind: "restore", running: true, cancel: cancel,
		items: []backupItem{{Name: p.project, Dir: p.dir, State: "waiting"}}}
	if err := s.beginJob(job); err != nil {
		cancel()
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	go func() {
		defer cancel()
		started := time.Now()
		job.finish(0, s.restoreProjectBackup(ctx, job, file, dir, body.Config, body.Parts, body.BackupFirst))
		s.logRun("restore", started, job.items)
		job.end()
	}()
	writeJSON(w, http.StatusOK, map[string]any{"job": s.backupStatus()})
}

func (p *restorePlan) check(config bool, ids []int) error {
	if p.self {
		return errors.New("YRM Docker cannot replace its own data while it is running.")
	}
	if !config && len(ids) == 0 {
		return errors.New("Nothing is selected.")
	}
	if config && !p.manifest.Config {
		return errors.New("This backup has no compose file.")
	}
	if !config && !p.exists {
		return errors.New("The project is gone. Restore its compose file too.")
	}
	for _, id := range ids {
		if id < 0 || id >= len(p.parts) {
			return errors.New("This is not in the backup.")
		}
		if part := p.parts[id]; part.Problem != "" {
			return fmt.Errorf("%s: %s", part.Label, part.Problem)
		}
	}
	return nil
}

// wanted returns the chosen parts, without folders that are inside another chosen one:
// that one brings them along.
func (p *restorePlan) wanted(ids []int) []restorePart {
	var out []restorePart
	for _, part := range p.parts {
		inOther := func(id int) bool {
			o := p.parts[id]
			return part.Kind == "mount" && o.Kind == "mount" && o.target != part.target && pathWithin(part.target, o.target)
		}
		if slices.Contains(ids, part.ID) && !slices.ContainsFunc(ids, inOther) {
			out = append(out, part)
		}
	}
	return out
}

// restoreInfo is the part of resumeInfo that brings the old data back, or cleans up when
// the new data is already in place.
type restoreInfo struct {
	Stages  []backup.Stage `json:"stages,omitempty"`
	Volumes []string       `json:"volumes,omitempty"`
	Created []string       `json:"created,omitempty"` // volumes that did not exist
	Name    string         `json:"name"`
	Done    bool           `json:"done,omitempty"`
}

// settle undoes a restore, or finishes one that has worked.
func (s *Server) settle(ctx context.Context, r *restoreInfo) error {
	action := "undo"
	if r.Done {
		action = "finish"
	}
	var err error
	// Backwards: folders that were created are removed from the inside out.
	for _, st := range slices.Backward(r.Stages) {
		if r.Done {
			err = errors.Join(err, st.Finish())
		} else {
			err = errors.Join(err, st.Undo())
		}
	}
	if len(r.Volumes) > 0 {
		err = errors.Join(err, s.onVolumes(ctx, action, r))
	}
	if err == nil && !r.Done {
		for _, v := range r.Created {
			if e := s.docker.RemoveVolume(ctx, v); e != nil {
				log.Printf("[backup] %v", e)
			}
		}
	}
	return err
}

// onVolumes changes volumes with this same program in a helper container.
func (s *Server) onVolumes(ctx context.Context, action string, r *restoreInfo) error {
	self, err := s.docker.Self(ctx)
	if err != nil {
		return err
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	return s.docker.RunOnVolumes(ctx, self.ImageID, r.Volumes, []string{exe, "restore", action, r.Name})
}

var errSavedNotStarted = errors.New("the project did not start again")

func (s *Server) restoreProjectBackup(ctx context.Context, job *backupJob, file, dest string, config bool, ids []int, backupFirst bool) (err error) {
	defer func() {
		if v := recover(); v != nil {
			err = fmt.Errorf("internal error: %v", v)
		}
	}()
	state := func(name string) {
		job.update(0, func(it *backupItem) { it.State, it.Done, it.Total = name, 0, 0 })
	}

	// Before the safety backup: afterwards a project that does not start looks stopped.
	first, err := s.planRestore(ctx, file, dest)
	if err != nil {
		return err
	}
	if err := first.check(config, ids); err != nil {
		return err
	}
	parts := first.wanted(ids)

	state("checking")
	info, err := os.Stat(file)
	if err != nil {
		return err
	}
	progress := func(n int64) {
		job.update(0, func(it *backupItem) { it.Done += n })
	}
	total := func() { job.update(0, func(it *backupItem) { it.Total = info.Size() }) }
	total()
	content, err := checkArchive(ctx, file, first, parts, progress)
	if err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return fmt.Errorf("The backup is damaged, nothing was changed: %w", err)
	}

	if backupFirst && first.exists {
		if err := s.backupBeforeRestore(ctx, job, first, parts, config, dest); err != nil && !errors.Is(err, errSavedNotStarted) {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return fmt.Errorf("The current state could not be backed up, nothing was changed: %w", err)
		}
	}

	state("preparing")
	release, ok := s.tasks.hold(first.dir)
	if !ok {
		return errors.New("Another task is running.")
	}
	defer release()
	p, err := s.planRestore(ctx, file, dest)
	if err != nil {
		return err
	}
	if err := p.check(config, ids); err != nil {
		return err
	}
	parts = p.wanted(ids)
	p.active = first.active

	undo := &restoreInfo{Name: files.RestorePrefix + job.id}
	un := newUnpacker(s, p, config, undo)
	if err := un.plan(parts, content); err != nil {
		return err
	}
	if err := un.checkSpace(); err != nil {
		return err
	}
	if _, err := s.docker.Self(ctx); err != nil && len(undo.Volumes) > 0 {
		return errors.New("Volumes can only be restored when YRM Docker runs in its own container.")
	}
	var reader *docker.VolumeReader
	resume := &resumeInfo{Name: p.project, Dir: p.dir, File: p.file, Restore: undo}
	settled := false
	finish := func() error {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
		defer cancel()
		err := s.settle(c, undo)
		settled = err == nil
		return err
	}
	stop := len(p.active) > 0 && len(parts) > 0
	if stop {
		resume.Containers = p.active
	}
	s.saveResume(resume)
	defer func() {
		if err != nil && !undo.Done {
			if e := finish(); e != nil {
				log.Printf("[backup] undo in %s: %v", p.dir, e)
				err = fmt.Errorf("%w. The old data could not be put back yet, restart YRM Docker to try again: %v", err, e)
				return // the project stays down and what is needed for another try stays stored
			}
			if stop {
				state("starting")
				if e := s.startAgain(*resume); e != nil {
					err = errors.Join(err, e)
				}
			}
		}
		if settled {
			s.saveResume(nil)
		}
	}()

	if stop {
		state("stopping")
		if err := s.stopForBackup(ctx, *resume); err != nil {
			return err
		}
	}

	state("unpacking")
	total()
	for _, part := range parts {
		if part.Kind == "volume" && part.missing {
			if err := s.docker.CreateVolume(ctx, part.target, p.project); err != nil {
				return err
			}
		}
	}
	if len(undo.Volumes) > 0 {
		if reader, err = s.docker.OpenVolumesForWriting(ctx, s.helperImage(ctx, p.list, p.project), undo.Volumes); err != nil {
			return err
		}
		defer reader.Close()
	}
	for _, st := range undo.Stages {
		if err := st.Prepare(); err != nil {
			return err
		}
	}
	un.reader = reader
	if err := un.run(ctx, file, progress); err != nil {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// From here on it takes a moment only, and is not interrupted any more.
	job.update(0, func(it *backupItem) { it.State = "saving" })
	before := s.configOf(p)
	for _, st := range undo.Stages {
		if err := st.Swap(); err != nil {
			return err
		}
	}
	if len(undo.Volumes) > 0 {
		c, cancel := context.WithTimeout(context.Background(), 10*time.Minute)
		err := s.onVolumes(c, "swap", undo)
		cancel()
		if err != nil {
			return err
		}
	}
	// The project runs afterwards, as the restored file says. What was stopped before while
	// the rest of it was up stays stopped.
	resume.Up = len(p.active) == 0 || !bytes.Equal(before, s.configOf(p))
	if resume.Up && len(p.active) > 0 {
		for _, c := range p.list {
			if _, up := p.active[c.ID]; !up && strings.EqualFold(c.ComposeProject, p.project) {
				resume.Skip = append(resume.Skip, c.ComposeService)
			}
		}
	}
	undo.Done = true
	s.saveResume(resume)
	if e := finish(); e != nil {
		// The restored data is in place; only the old data is still there too.
		log.Printf("[backup] cleaning up in %s: %v", p.dir, e)
		settled = true
	}
	if !stop && !resume.Up {
		return nil
	}
	state("starting")
	if e := s.startAgain(*resume); e != nil {
		return fmt.Errorf("The backup is restored, but %w", e)
	}
	return nil
}

func (s *Server) configOf(p *restorePlan) []byte {
	yaml, _ := os.ReadFile(filepath.Join(p.dir, p.file))
	env, _ := os.ReadFile(filepath.Join(p.dir, ".env"))
	return append(append(yaml, 0), env...)
}

// backupBeforeRestore saves what the restore is going to replace.
func (s *Server) backupBeforeRestore(ctx context.Context, job *backupJob, p *restorePlan, parts []restorePart, config bool, dest string) error {
	_, now, err := s.projectParts(ctx, p.dir, dest)
	if err != nil {
		return err
	}
	var ids []string
	for _, part := range parts {
		id := map[string]string{"files": "files", "folder": "folder:" + part.Label, "volume": "volume:" + part.target, "mount": "mount:" + part.target}[part.Kind]
		if slices.ContainsFunc(now, func(b backupPart) bool { return b.ID == id && b.Problem == "" }) {
			ids = append(ids, id)
		}
	}
	if !config && len(ids) == 0 {
		return nil
	}
	job.update(0, func(it *backupItem) { it.parts, it.Done, it.Total = ids, 0, 0 })
	return s.backupProject(ctx, job, 0, dest, time.Now())
}

// ---- Unpacking ----

type archiveContent struct {
	bytes map[int]int64 // part → size
	file  map[int]bool  // part is a single file
	conf  int64
}

const configPart, noPart = -1, -2

// locate finds the part an entry belongs to and its name in that part ("." is the part
// itself). The project folder itself counts to the compose file.
func (p *restorePlan) locate(name string) (part int, rel string) {
	for i, mp := range p.manifest.Parts {
		if mp.Kind == "files" {
			continue
		}
		if name == mp.Path {
			return i, "."
		}
		if rest, ok := strings.CutPrefix(name, mp.Path+"/"); ok {
			return i, rest
		}
	}
	rest, ok := strings.CutPrefix(name, "project/")
	switch {
	case name == "project":
		return configPart, "."
	case !ok || strings.Contains(rest, "/"):
		return noPart, ""
	case rest == p.manifest.File || rest == ".env":
		return configPart, rest
	}
	i := slices.IndexFunc(p.manifest.Parts, func(mp backup.Part) bool { return mp.Kind == "files" })
	if i < 0 {
		return noPart, ""
	}
	return i, rest
}

func checkArchive(ctx context.Context, file string, p *restorePlan, parts []restorePart, progress func(int64)) (*archiveContent, error) {
	c := &archiveContent{bytes: map[int]int64{}, file: map[int]bool{}}
	seen := map[int]bool{}
	conf := false
	err := backup.Read(ctx, file, progress, func(hdr *tar.Header, _ io.Reader) error {
		name, err := backup.EntryName(hdr.Name)
		if err != nil {
			return err
		}
		i, rel := p.locate(name)
		if i == noPart {
			return fmt.Errorf("unexpected entry %s", name)
		}
		if hdr.Typeflag == tar.TypeLink {
			link, err := backup.EntryName(hdr.Linkname)
			if err != nil {
				return err
			}
			if j, _ := p.locate(link); j != i {
				return fmt.Errorf("%s is a link into another part", name)
			}
		}
		if i == configPart {
			conf = conf || rel == p.manifest.File
			c.conf += hdr.Size
			return nil
		}
		seen[i] = true
		c.file[i] = c.file[i] || rel == "." && hdr.Typeflag != tar.TypeDir
		c.bytes[i] += hdr.Size
		return nil
	})
	if err != nil {
		return nil, err
	}
	if p.manifest.Config && !conf {
		return nil, errors.New("the compose file is missing")
	}
	for _, part := range parts {
		if !seen[part.ID] {
			return nil, fmt.Errorf("%s is missing", part.Label)
		}
	}
	return c, nil
}

// unpacker sends each part of an archive to where it belongs.
type unpacker struct {
	s      *Server
	p      *restorePlan
	config bool
	undo   *restoreInfo
	reader *docker.VolumeReader

	stage  map[int]backup.Stage
	volume map[int]string
	needs  map[string]int64 // folder → bytes
	base   map[int]string   // part that is a single file → its name

	open  map[string]*backup.Extractor // by stage folder
	now   string                       // volume being written
	pipe  *io.PipeWriter
	tw    *tar.Writer
	ended chan error
}

func newUnpacker(s *Server, p *restorePlan, config bool, undo *restoreInfo) *unpacker {
	return &unpacker{s: s, p: p, config: config, undo: undo, stage: map[int]backup.Stage{}, volume: map[int]string{},
		needs: map[string]int64{}, base: map[int]string{}, open: map[string]*backup.Extractor{}}
}

func (u *unpacker) plan(parts []restorePart, c *archiveContent) error {
	add := func(i int, st backup.Stage, size int64) {
		if _, err := os.Lstat(st.Dir); err != nil {
			st.Created = true
		}
		u.stage[i] = st
		u.needs[st.Dir] += size
		if !slices.ContainsFunc(u.undo.Stages, func(o backup.Stage) bool { return o.Name == st.Name && o.Dir == st.Dir }) {
			u.undo.Stages = append(u.undo.Stages, st)
		}
	}
	// The project folder comes first: it may have to be created for the others.
	name := u.undo.Name
	if u.config {
		add(configPart, backup.Stage{Dir: u.p.dir, Name: name, Partial: true}, c.conf)
	}
	for _, part := range parts {
		size := c.bytes[part.ID]
		switch {
		case part.Kind == "volume":
			u.volume[part.ID] = part.target
			u.undo.Volumes = append(u.undo.Volumes, part.target)
			if part.missing {
				u.undo.Created = append(u.undo.Created, part.target)
			}
			u.needs["/"] += size // volumes are on Docker's disk, like this container
		case part.Kind == "files":
			add(part.ID, backup.Stage{Dir: part.target, Name: name, Partial: true}, size)
		case c.file[part.ID]:
			if info, err := os.Lstat(part.target); err == nil && info.IsDir() {
				return fmt.Errorf("%s is a folder now", part.Label)
			}
			u.base[part.ID] = filepath.Base(part.target)
			add(part.ID, backup.Stage{Dir: filepath.Dir(part.target), Name: fmt.Sprintf("%s-%d", name, part.ID), Partial: true}, size)
		default:
			if info, err := os.Lstat(part.target); err == nil && !info.IsDir() {
				return fmt.Errorf("%s is not a folder any more", part.Label)
			}
			add(part.ID, backup.Stage{Dir: part.target, Name: name}, size)
		}
	}
	return nil
}

// checkSpace: old and new data exist side by side for a while.
func (u *unpacker) checkSpace() error {
	disks := map[string]int64{}
	for dir, n := range u.needs {
		for {
			if _, err := os.Stat(dir); err == nil || dir == filepath.Dir(dir) {
				break
			}
			dir = filepath.Dir(dir)
		}
		id := backup.DiskID(dir)
		disks[id] += n
		if _, free, err := diskSpace(dir); err == nil && int64(free) < disks[id]+backupMargin {
			return errors.New("There is not enough space. The old data is only deleted after the backup is unpacked.")
		}
	}
	return nil
}

func (u *unpacker) run(ctx context.Context, file string, progress func(int64)) (err error) {
	defer func() {
		for _, e := range u.open {
			err = errors.Join(err, e.Close())
		}
		if err != nil {
			u.abort(err)
		} else {
			err = u.endVolume()
		}
	}()
	return backup.Read(ctx, file, progress, func(hdr *tar.Header, r io.Reader) error {
		name, err := backup.EntryName(hdr.Name)
		if err != nil {
			return err
		}
		i, rel := u.p.locate(name)
		link := ""
		if hdr.Typeflag == tar.TypeLink {
			_, link = u.p.locate(path.Clean(hdr.Linkname))
		}
		if v, ok := u.volume[i]; ok {
			return u.toVolume(ctx, v, hdr, rel, link, r)
		}
		st, ok := u.stage[i]
		if !ok {
			return nil
		}
		if i == configPart && rel == u.p.manifest.File {
			rel = u.p.file
		}
		if base := u.base[i]; base != "" {
			rel = base
		}
		ex := u.open[st.New()]
		if ex == nil {
			if ex, err = backup.NewExtractor(st.New()); err != nil {
				return err
			}
			u.open[st.New()] = ex
		}
		return ex.Put(hdr, rel, link, r)
	})
}

func (u *unpacker) toVolume(ctx context.Context, volume string, hdr *tar.Header, rel, link string, r io.Reader) error {
	if u.now != volume {
		if err := u.endVolume(); err != nil {
			return err
		}
		pr, pw := io.Pipe()
		u.now, u.pipe, u.tw, u.ended = volume, pw, tar.NewWriter(pw), make(chan error, 1)
		go func(done chan error) {
			// Docker answers at the end marker, before the last bytes are sent: without
			// NopCloser that would close the pipe while they are written.
			err := u.reader.Put(ctx, volume, io.NopCloser(pr))
			if err == nil {
				_, err = io.Copy(io.Discard, pr)
			}
			pr.CloseWithError(errors.Join(err, io.ErrClosedPipe))
			done <- err
		}(u.ended)
	}
	at := path.Join(u.undo.Name, "new")
	if err := u.tw.WriteHeader(backup.Retarget(hdr, path.Join(at, rel), path.Join(at, link))); err != nil {
		return err
	}
	_, err := io.Copy(u.tw, r)
	return err
}

func (u *unpacker) endVolume() error {
	if u.now == "" {
		return nil
	}
	err := errors.Join(u.tw.Close(), u.pipe.Close(), <-u.ended)
	u.now = ""
	return err
}

func (u *unpacker) abort(err error) {
	if u.now != "" {
		u.pipe.CloseWithError(err)
		<-u.ended
		u.now = ""
	}
}

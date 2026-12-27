package files

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"sort"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Copy, move, compress and extract run as jobs: they outlive the request that started
// them. Results are built under a hidden name and renamed into place when complete, so a
// failed or canceled job leaves nothing behind.
const (
	jobPrefix  = partPrefix + "job-"
	jobKeep    = 10 * time.Minute // finished jobs stay listed this long
	copyStep   = 8 << 20
	checkEvery = 64 << 20  // look at the free space after writing this much
	reserve    = 512 << 20 // and stop before the disk is completely full
)

var (
	ErrNoSpace = errors.New("not enough free space on this disk")
	errJobKind = errors.New("unknown action")
)

// JobItem is one selected file or folder.
type JobItem struct {
	Path     string `json:"path"`
	Conflict string `json:"conflict"` // "" (refuse) | "replace" | "keep"
}

// JobRequest starts a job. Dest is the folder that receives the result.
type JobRequest struct {
	Kind  string    `json:"kind"` // copy | move | compress | extract
	Items []JobItem `json:"items"`
	Dest  string    `json:"dest"`
	Name  string    `json:"name"` // compress: the new archive
}

// JobStatus is what the Files window shows.
type JobStatus struct {
	ID      string `json:"id"`
	Kind    string `json:"kind"`
	Name    string `json:"name"` // first item
	Count   int    `json:"count"`
	Source  string `json:"source"` // folder of the first item
	Dest    string `json:"dest"`
	State   string `json:"state"` // running | done | error | canceled
	Done    int64  `json:"done"`
	Total   int64  `json:"total"` // 0: not known (yet)
	Skipped int    `json:"skipped"`
	Result  string `json:"result"` // name of the first created item
	Error   string `json:"error"`
}

type job struct {
	m        *Manager
	ctx      context.Context
	cancel   context.CancelFunc
	finished chan struct{}
	dest     string
	unseen   int64 // written since the last look at the free space

	mu     sync.Mutex
	status JobStatus
	ended  time.Time
}

func (j *job) snapshot() JobStatus {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.status
}

func (j *job) update(f func(*JobStatus)) {
	j.mu.Lock()
	defer j.mu.Unlock()
	f(&j.status)
}

func (j *job) progress(n int64) { j.update(func(s *JobStatus) { s.Done += n }) }
func (j *job) skip()            { j.update(func(s *JobStatus) { s.Skipped++ }) }

func (j *job) created(name string) {
	j.update(func(s *JobStatus) {
		if s.Result == "" {
			s.Result = name
		}
	})
}

// expect adds to the total and refuses what cannot fit.
func (j *job) expect(size int64) error {
	j.update(func(s *JobStatus) { s.Total += size })
	if free := j.m.free(j.dest); free >= 0 && size > free {
		return ErrNoSpace
	}
	return nil
}

// wrote stops the job before it fills the disk: databases on it would break.
func (j *job) wrote(n int64) error {
	if j.unseen += n; j.unseen >= checkEvery {
		j.unseen = 0
		if free := j.m.free(j.dest); free >= 0 && free < reserve {
			return ErrNoSpace
		}
	}
	return j.ctx.Err()
}

func (m *Manager) free(dir string) int64 {
	if m.FreeSpace == nil {
		return -1
	}
	return m.FreeSpace(dir)
}

// StartJob checks the request, then works in the background. Quick jobs are already
// finished in the returned status.
func (m *Manager) StartJob(req JobRequest, g Guard) (JobStatus, error) {
	if len(req.Items) == 0 {
		return JobStatus{}, errors.New("nothing selected")
	}
	root, rel, err := m.open(req.Dest)
	if err != nil {
		return JobStatus{}, err
	}
	defer root.Close()
	req.Dest = filepath.Clean(req.Dest)
	if err := checkWritable(req.Dest, g); err != nil {
		return JobStatus{}, err
	}
	if info, err := root.Stat(rel); err != nil {
		return JobStatus{}, err
	} else if !info.IsDir() {
		return JobStatus{}, errors.New("the destination is not a folder")
	}
	for i := range req.Items {
		it := &req.Items[i]
		if err := m.Exists(it.Path); err != nil {
			return JobStatus{}, err
		}
		it.Path = filepath.Clean(it.Path)
	}

	var work func(*job, JobRequest) error
	switch req.Kind {
	case "copy", "move":
		for _, it := range req.Items {
			if err := m.checkTransfer(it.Path, req, g); err != nil {
				return JobStatus{}, err
			}
		}
		work = m.transfer
	case "compress":
		if err := ValidateName(req.Name); err != nil {
			return JobStatus{}, err
		}
		if _, err := root.Lstat(filepath.Join(rel, req.Name)); err == nil {
			return JobStatus{}, ErrExists
		}
		work = m.compress
	case "extract":
		for _, it := range req.Items {
			if _, _, ok := archiveType(filepath.Base(it.Path)); !ok {
				return JobStatus{}, errors.New("this type of archive is not supported")
			}
		}
		work = m.extract
	default:
		return JobStatus{}, errJobKind
	}

	var id [8]byte
	_, _ = rand.Read(id[:])
	first := req.Items[0].Path
	ctx, cancel := context.WithCancel(context.Background())
	j := &job{m: m, ctx: ctx, cancel: cancel, finished: make(chan struct{}), dest: req.Dest, status: JobStatus{
		ID: hex.EncodeToString(id[:]), Kind: req.Kind, State: "running",
		Name: filepath.Base(first), Count: len(req.Items), Source: filepath.Dir(first), Dest: req.Dest,
	}}
	m.jobMu.Lock()
	if m.jobs == nil {
		m.jobs = map[string]*job{}
	}
	m.jobs[j.status.ID] = j
	m.jobMu.Unlock()

	go j.run(func() error { return work(j, req) })
	select {
	case <-j.finished:
	case <-time.After(300 * time.Millisecond):
	}
	return j.snapshot(), nil
}

func (j *job) run(work func() error) {
	defer close(j.finished)
	defer j.cancel()
	err := func() (err error) {
		defer func() { // the archive readers may trip over damaged files
			if p := recover(); p != nil {
				log.Printf("[files] job failed: %v\n%s", p, debug.Stack())
				err = errors.New("unexpected error, the file may be damaged")
			}
		}()
		return work()
	}()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ended = time.Now()
	switch {
	case err == nil:
		j.status.State = "done"
	case j.ctx.Err() != nil:
		j.status.State = "canceled"
	default:
		j.status.State = "error"
		j.status.Error = Explain(err)
	}
}

// Jobs lists running and recently finished jobs.
func (m *Manager) Jobs() []JobStatus {
	m.jobMu.Lock()
	defer m.jobMu.Unlock()
	out := []JobStatus{}
	for id, j := range m.jobs {
		j.mu.Lock()
		old := !j.ended.IsZero() && time.Since(j.ended) > jobKeep
		s := j.status
		j.mu.Unlock()
		if old {
			delete(m.jobs, id)
			continue
		}
		out = append(out, s)
	}
	sort.Slice(out, func(a, b int) bool { return out[a].ID < out[b].ID })
	return out
}

// CancelJob stops a job; it cleans up after itself.
func (m *Manager) CancelJob(id string) {
	m.jobMu.Lock()
	j := m.jobs[id]
	m.jobMu.Unlock()
	if j != nil {
		j.cancel()
	}
}

// ---- Temporary results ----

// newTemp names a temporary item in the destination and remembers it, so that it can be
// removed even if the panel is killed meanwhile. done removes whatever is left of it.
func (j *job) newTemp(root *os.Root, dirRel string, n int) (rel string, done func()) {
	name := fmt.Sprintf("%s%s-%d", jobPrefix, j.status.ID, n)
	rel, abs := filepath.Join(dirRel, name), filepath.Join(j.dest, name)
	j.m.rememberTemp(abs, true)
	return rel, func() {
		if err := root.RemoveAll(rel); err != nil {
			log.Printf("[files] could not remove %s: %v", abs, err)
			return // tried again at the next start
		}
		j.m.rememberTemp(abs, false)
	}
}

func (m *Manager) rememberTemp(abs string, add bool) {
	m.jobMu.Lock()
	defer m.jobMu.Unlock()
	if m.temps == nil {
		m.temps = map[string]bool{}
	}
	if add {
		m.temps[abs] = true
	} else {
		delete(m.temps, abs)
	}
	if m.StateFile == "" {
		return
	}
	list := make([]string, 0, len(m.temps))
	for p := range m.temps {
		list = append(list, p)
	}
	b, _ := json.Marshal(list)
	if err := os.WriteFile(m.StateFile, b, 0o600); err != nil {
		log.Printf("[files] %v", err)
	}
}

// RemoveLeftovers deletes what jobs left when the panel was killed. Call it before
// any job is started.
func (m *Manager) RemoveLeftovers() {
	b, err := os.ReadFile(m.StateFile)
	if err != nil {
		return
	}
	var list []string
	_ = json.Unmarshal(b, &list)
	for _, p := range list {
		if !strings.HasPrefix(filepath.Base(p), jobPrefix) {
			continue
		}
		root, rel, err := m.open(p)
		if err != nil {
			continue
		}
		if err := root.RemoveAll(rel); err != nil {
			log.Printf("[files] could not remove %s: %v", p, err)
		} else {
			log.Printf("[files] removed unfinished %s", p)
		}
		root.Close()
	}
	_ = os.Remove(m.StateFile)
}

// ---- Copy and move ----

func resolved(path string) string {
	if p, err := filepath.EvalSymlinks(path); err == nil {
		return p
	}
	return filepath.Clean(path)
}

func (m *Manager) checkTransfer(src string, req JobRequest, g Guard) error {
	if within(resolved(req.Dest), realPath(src)) {
		return errors.New("a folder cannot be put inside itself")
	}
	if req.Kind == "copy" {
		return nil
	}
	if err := m.checkChange(src, g); err != nil {
		return err
	}
	if resolved(filepath.Dir(src)) == resolved(req.Dest) {
		return errors.New("it is already in this folder")
	}
	return CheckMounts(src)
}

func (m *Manager) transfer(j *job, req JobRequest) error {
	dst, dstRel, err := m.open(req.Dest)
	if err != nil {
		return err
	}
	defer dst.Close()
	move := req.Kind == "move"

	// On the same disk, moving is only a rename. Everything else is copied.
	todo := map[int]JobItem{}
	for i, it := range req.Items {
		if move {
			moved, err := m.tryRename(j, it, dst, dstRel)
			if err != nil {
				return itemError(it.Path, err)
			}
			if moved {
				continue
			}
		}
		size, err := m.measurePath(j.ctx, it.Path)
		if err != nil {
			return itemError(it.Path, err)
		}
		if err := j.expect(size); err != nil {
			return err
		}
		todo[i] = it
	}
	if total := j.snapshot().Total; total > 0 {
		if free := m.free(j.dest); free >= 0 && total > free {
			return ErrNoSpace
		}
	}
	for i := range req.Items {
		if it, ok := todo[i]; ok {
			if err := m.copyItem(j, it, dst, dstRel, i, move); err != nil {
				return itemError(it.Path, err)
			}
		}
	}
	return nil
}

func itemError(path string, err error) error {
	return fmt.Errorf("%s: %w", filepath.Base(path), err)
}

func (m *Manager) tryRename(j *job, it JobItem, dst *os.Root, dstRel string) (bool, error) {
	src, rel, err := m.open(it.Path)
	if err != nil {
		return false, err
	}
	defer src.Close()
	if src.Name() != dst.Name() {
		return false, nil
	}
	info, err := src.Lstat(rel)
	if err != nil {
		return false, err
	}
	name, old, err := pickName(dst, dstRel, filepath.Base(it.Path), it.Conflict, info.IsDir())
	if err != nil {
		return false, err
	}
	target := filepath.Join(dstRel, name)
	if err := dst.Rename(rel, target); err != nil {
		if errors.Is(err, syscall.EXDEV) {
			return false, nil
		}
		return false, err
	}
	if old != nil {
		applyOwner(dst, target, old, old.Mode().Perm())
	}
	j.created(name)
	m.moved(it.Path, filepath.Join(j.dest, name))
	return true, nil
}

func (m *Manager) copyItem(j *job, it JobItem, dst *os.Root, dstRel string, n int, move bool) error {
	src, rel, err := m.open(it.Path)
	if err != nil {
		return err
	}
	defer src.Close()
	info, err := src.Lstat(rel)
	if err != nil {
		return err
	}
	pick := func() (string, os.FileInfo, error) {
		return pickName(dst, dstRel, filepath.Base(it.Path), it.Conflict, info.IsDir())
	}
	if _, _, err := pick(); err != nil { // better now than after a long copy
		return err
	}
	like, err := dst.Stat(dstRel)
	if err != nil {
		return err
	}
	disk, err := dst.Open(dstRel) // before writing: it reports the errors since then
	if err != nil {
		return err
	}
	defer disk.Close()
	tmp, done := j.newTemp(dst, dstRel, n)
	defer done()
	skipped := j.snapshot().Skipped
	c := copier{j: j, src: src, dst: dst, like: like, keep: move, seen: map[string]os.FileInfo{}}
	if err := c.copy(rel, tmp); err != nil {
		return err
	}
	if !info.IsDir() && j.snapshot().Skipped > skipped {
		return nil // a socket or the like: there is no copy
	}
	if err := j.ctx.Err(); err != nil {
		return err
	}
	if move {
		if err := syncDisk(disk); err != nil {
			return err
		}
	}
	name, old, err := pick()
	if err != nil {
		return err
	}
	if old != nil {
		applyOwner(dst, tmp, old, old.Mode().Perm())
	}
	if err := dst.Rename(tmp, filepath.Join(dstRel, name)); err != nil {
		return err
	}
	j.created(name)
	if !move {
		return nil
	}
	if j.snapshot().Skipped > skipped {
		return errors.New("copied, but the original was kept: it contains special files that cannot be moved")
	}
	// The new name has to be on the disk too: after a power failure the temporary one is
	// taken for a leftover and deleted.
	if err := syncDisk(disk); err != nil {
		return fmt.Errorf("copied, but the original was kept: %w", err)
	}
	// First look at everything, so that a changed folder is kept as a whole.
	err = c.removeCopied(rel, false)
	if err == nil {
		err = c.removeCopied(rel, true)
	}
	if errors.Is(err, errSourceChanged) {
		return err
	}
	if err != nil {
		return fmt.Errorf("copied, but the original could not be removed: %w", err)
	}
	m.moved(it.Path, filepath.Join(j.dest, name))
	return nil
}

func (m *Manager) measurePath(ctx context.Context, path string) (int64, error) {
	root, rel, err := m.open(path)
	if err != nil {
		return 0, err
	}
	defer root.Close()
	return measure(ctx, root, rel)
}

// measure adds up the size of everything in rel.
func measure(ctx context.Context, root *os.Root, rel string) (int64, error) {
	if err := ctx.Err(); err != nil {
		return 0, err
	}
	info, err := root.Lstat(rel)
	if err != nil {
		return 0, err
	}
	if info.Mode().IsRegular() {
		return info.Size(), nil
	}
	if !info.IsDir() {
		return 0, nil
	}
	names, err := readNames(root, rel)
	if err != nil {
		return 0, err
	}
	var sum int64
	for _, name := range names {
		n, err := measure(ctx, root, filepath.Join(rel, name))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return 0, err
		}
		sum += n
	}
	return sum, nil
}

// readNames lists a folder without the panel's own temporary files.
func readNames(root *os.Root, rel string) ([]string, error) {
	f, err := root.Open(rel)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	all, err := f.Readdirnames(-1)
	if err != nil {
		return nil, err
	}
	names := all[:0]
	for _, n := range all {
		if !strings.HasPrefix(n, partPrefix) {
			names = append(names, n)
		}
	}
	sort.Strings(names)
	return names, nil
}

type copier struct {
	j        *job
	src, dst *os.Root
	like     os.FileInfo            // destination folder: new items get its owner
	keep     bool                   // move: owner and mode stay as they were
	seen     map[string]os.FileInfo // move: what was copied, as it was before copying
}

var errSourceChanged = errors.New("copied, but the original was kept: it changed during the move")

// removeCopied deletes the original after a move to another disk, but only what was
// copied: a file that was added or written to meanwhile exists nowhere else. Without
// remove it only checks.
func (c copier) removeCopied(rel string, remove bool) error {
	info, err := c.src.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	was := c.seen[rel]
	if was == nil || was.Mode().Type() != info.Mode().Type() {
		return errSourceChanged
	}
	if !info.IsDir() {
		if info.Size() != was.Size() || !info.ModTime().Equal(was.ModTime()) {
			return errSourceChanged
		}
		if remove {
			return c.src.Remove(rel)
		}
		return nil
	}
	names, err := readNames(c.src, rel)
	if err != nil {
		return err
	}
	for _, name := range names {
		if err := c.removeCopied(filepath.Join(rel, name), remove); err != nil {
			return err
		}
	}
	if !remove {
		return nil
	}
	if err := removeParts(c.src, rel); err != nil {
		return err
	}
	err = c.src.Remove(rel)
	if errors.Is(err, fs.ErrExist) { // not empty: something was added just now
		return errSourceChanged
	}
	return err
}

// removeParts deletes the panel's own temporary files in a folder that is going away.
func removeParts(root *os.Root, rel string) error {
	f, err := root.Open(rel)
	if err != nil {
		return err
	}
	defer f.Close()
	all, err := f.Readdirnames(-1)
	if err != nil {
		return err
	}
	for _, n := range all {
		if strings.HasPrefix(n, partPrefix) {
			if err := root.RemoveAll(filepath.Join(rel, n)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c copier) finish(rel string, info os.FileInfo) {
	if c.keep {
		applyOwner(c.dst, rel, info, info.Mode()&(fs.ModePerm|fs.ModeSetgid|fs.ModeSetuid|fs.ModeSticky))
	} else {
		inheritFrom(c.dst, rel, c.like, info.IsDir(), info.Mode()&0o100 != 0)
		c.keepPrivate(rel, info)
	}
	_ = c.dst.Chtimes(rel, info.ModTime(), info.ModTime())
}

// keepPrivate: a copy follows its new folder, but what was closed to the group or to
// others (a key with mode 600) stays closed to them.
func (c copier) keepPrivate(rel string, info os.FileInfo) {
	var closed fs.FileMode
	for _, who := range []fs.FileMode{0o070, 0o007} {
		if info.Mode().Perm()&who == 0 {
			closed |= who
		}
	}
	if closed == 0 {
		return
	}
	if now, err := c.dst.Lstat(rel); err == nil && now.Mode().Perm()&closed != 0 {
		_ = c.dst.Chmod(rel, now.Mode()&(fs.ModePerm|fs.ModeSetgid)&^closed)
	}
}

func (c copier) copy(from, to string) error {
	if err := c.j.ctx.Err(); err != nil {
		return err
	}
	info, err := c.src.Lstat(from)
	if err != nil {
		return err
	}
	if c.keep {
		c.seen[from] = info
	}
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := c.src.Readlink(from)
		if err != nil {
			return err
		}
		if err := c.dst.Symlink(target, to); err != nil {
			return err
		}
		owner := c.like
		if c.keep {
			owner = info
		}
		if uid, gid, ok := ownerOf(owner); ok {
			_ = c.dst.Lchown(to, uid, gid)
		}
		return nil
	case info.IsDir():
		if err := c.dst.Mkdir(to, 0o700); err != nil {
			return err
		}
		names, err := readNames(c.src, from)
		if err != nil {
			return err
		}
		for _, name := range names {
			if err := c.copy(filepath.Join(from, name), filepath.Join(to, name)); err != nil {
				return err
			}
		}
		c.finish(to, info)
		return nil
	case info.Mode().IsRegular():
		if err := c.copyFile(from, to); err != nil {
			return err
		}
		c.finish(to, info)
		return nil
	}
	c.j.skip() // sockets, pipes, devices
	return nil
}

func (c copier) copyFile(from, to string) error {
	in, err := c.src.Open(from)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := c.dst.OpenFile(to, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	for {
		n, err := io.CopyN(out, in, copyStep) // done by the kernel where possible
		c.j.progress(n)
		if stop := c.j.wrote(n); stop != nil && (err == nil || err == io.EOF) {
			err = stop
		}
		if err == io.EOF {
			return out.Close()
		}
		if err != nil {
			out.Close()
			return err
		}
	}
}

// Explain turns an error into a message for the user.
func Explain(err error) string {
	known := ""
	switch {
	case errors.Is(err, fs.ErrNotExist):
		known = "it no longer exists"
	case errors.Is(err, fs.ErrPermission):
		known = "permission denied"
	case errors.Is(err, syscall.ENOSPC):
		known = "the disk is full"
	case errors.Is(err, syscall.EROFS):
		known = "this folder is mounted read-only"
	default:
		return err.Error()
	}
	// Keep what was put in front of the system error ("name: …").
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return strings.Replace(err.Error(), pe.Error(), known, 1)
	}
	return known
}

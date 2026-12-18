// Package files is the file manager behind the Files window. Everything goes through
// os.Root, so neither ".." nor a symlink can reach outside the configured roots.
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"
)

// Errors shown to the user as they are.
var (
	ErrOutside   = errors.New("path outside the allowed folders")
	ErrExists    = errors.New("an item with this name already exists")
	ErrProtected = errors.New("this is managed on the Compose page")
	ErrReadOnly  = errors.New("yrm_docker's own folder is read-only here")
	ErrRoot      = errors.New("this is a top-level folder")
	ErrNotFile   = errors.New("not a regular file")
)

// Manager serves the folders listed in FILE_ROOTS.
type Manager struct {
	Roots []string

	uploadMu sync.Mutex
	uploads  map[string]bool // upload IDs with a chunk being written

	textMu sync.Mutex // one save at a time

	FreeSpace func(dir string) int64 // negative when unknown; optional
	StateFile string                 // remembers unfinished results; optional
	Moved     func(from, to string)  // called after something was renamed or moved; optional

	jobMu sync.Mutex
	jobs  map[string]*job
	temps map[string]bool // unfinished results of running jobs
}

// NewManager reads FILE_ROOTS (comma-separated); without it, the compose folders are served.
func NewManager(fallback []string) *Manager {
	var roots []string
	for _, part := range strings.Split(os.Getenv("FILE_ROOTS"), ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		p := filepath.Clean(part)
		if !filepath.IsAbs(p) || p == filepath.Dir(p) {
			log.Printf("[files] ignoring FILE_ROOTS entry %q: must be an absolute folder other than /", part)
			continue
		}
		roots = append(roots, p)
	}
	if len(roots) == 0 {
		roots = fallback
	}
	return &Manager{Roots: roots}
}

// Guard says which paths must not be changed from the Files window.
type Guard struct {
	SelfDir  string   // yrm_docker's own project folder: look and download only
	Projects []string // compose project folders: their contents are free, the folder itself is not
	Files    []string // compose files: without them a project can no longer be managed
}

// Entry is one row of a folder listing.
type Entry struct {
	Name     string    `json:"name"`
	Dir      bool      `json:"dir"`
	Size     int64     `json:"size"`
	Modified time.Time `json:"modified"`
	Link     bool      `json:"link,omitempty"`
	Broken   bool      `json:"broken,omitempty"` // a link to nowhere, or out of the allowed folders
	Special  bool      `json:"special,omitempty"`
	Locked   bool      `json:"locked,omitempty"`   // no rename / delete
	ReadOnly bool      `json:"readOnly,omitempty"` // folder: nothing can be created in it
}

func within(path, root string) bool {
	if path == root {
		return true
	}
	return strings.HasPrefix(path, strings.TrimSuffix(root, string(filepath.Separator))+string(filepath.Separator))
}

// open finds the root holding path (the longest match) and opens it.
// The caller closes the returned root.
func (m *Manager) open(path string) (*os.Root, string, error) {
	if !filepath.IsAbs(path) || strings.ContainsRune(path, 0) {
		return nil, "", ErrOutside
	}
	path = filepath.Clean(path)
	best := ""
	for _, r := range m.Roots {
		if within(path, r) && len(r) > len(best) {
			best = r
		}
	}
	if best == "" {
		return nil, "", ErrOutside
	}
	rel, err := filepath.Rel(best, path)
	if err != nil {
		return nil, "", ErrOutside
	}
	root, err := os.OpenRoot(best)
	if err != nil {
		return nil, "", err
	}
	return root, rel, nil
}

// realPath resolves links in the parent folder, not in the last element:
// renaming or deleting a link acts on the link itself.
func realPath(path string) string {
	path = filepath.Clean(path)
	if parent, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(parent, filepath.Base(path))
	}
	return path
}

// checkChange returns why path itself may not be renamed or deleted.
func (m *Manager) checkChange(path string, g Guard) error {
	for _, p := range []string{filepath.Clean(path), realPath(path)} {
		if g.SelfDir != "" && within(p, g.SelfDir) {
			return ErrReadOnly
		}
		for _, r := range m.Roots {
			if within(r, p) {
				return ErrRoot
			}
		}
		if g.SelfDir != "" && within(g.SelfDir, p) {
			return ErrProtected
		}
		for _, dir := range g.Projects {
			if within(dir, p) {
				return ErrProtected
			}
		}
		if slices.Contains(g.Files, p) {
			return ErrProtected
		}
	}
	return nil
}

// checkWritable returns why nothing may be created in dir.
func checkWritable(dir string, g Guard) error {
	if g.SelfDir == "" {
		return nil
	}
	dir = filepath.Clean(dir)
	if within(dir, g.SelfDir) {
		return ErrReadOnly
	}
	if real, err := filepath.EvalSymlinks(dir); err == nil && within(real, g.SelfDir) {
		return ErrReadOnly
	}
	return nil
}

// Writable reports whether dir accepts new items.
func (m *Manager) Writable(dir string, g Guard) bool { return checkWritable(dir, g) == nil }

// ValidateName checks the name of a new or renamed item.
func ValidateName(name string) error {
	switch {
	case strings.TrimSpace(name) == "":
		return errors.New("enter a name")
	case name == "." || name == "..", strings.ContainsAny(name, `/\`):
		return errors.New(`a name cannot contain / or \`)
	case len(name) > 255:
		return errors.New("the name is too long")
	case strings.HasPrefix(name, partPrefix):
		return errors.New("this name is reserved")
	}
	for _, r := range name {
		if r < 0x20 || r == 0x7f {
			return errors.New("the name contains an invalid character")
		}
	}
	return nil
}

// List returns the contents of dir, folders first.
func (m *Manager) List(dir string, g Guard) ([]Entry, error) {
	root, rel, err := m.open(dir)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	items, err := readDir(root, rel)
	if err != nil {
		return nil, err
	}
	out := make([]Entry, 0, len(items))
	for _, it := range items {
		if e, ok := m.entry(root, dir, rel, it, g); ok {
			out = append(out, e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Dir != out[j].Dir {
			return out[i].Dir
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out, nil
}

// entry describes one item of the folder dir (rel inside root); false: it is not shown.
func (m *Manager) entry(root *os.Root, dir, rel string, it fs.DirEntry, g Guard) (Entry, bool) {
	e := Entry{Name: it.Name()}
	if strings.HasPrefix(e.Name, partPrefix) {
		return e, false
	}
	info, err := it.Info()
	if err != nil {
		return e, false // removed meanwhile
	}
	if info.Mode()&fs.ModeSymlink != 0 {
		e.Link = true
		if target, err := root.Stat(filepath.Join(rel, e.Name)); err == nil {
			info = target
		} else {
			e.Broken = true
		}
	}
	e.Dir = info.IsDir()
	e.Modified = info.ModTime()
	if info.Mode().IsRegular() {
		e.Size = info.Size()
	} else if !e.Dir && !e.Broken {
		e.Special = true
	}
	if e.Dir && !e.Link && e.Name == "lost+found" && emptyDir(root, filepath.Join(rel, e.Name)) {
		return e, false
	}
	e.Locked = m.checkChange(filepath.Join(dir, e.Name), g) != nil
	e.ReadOnly = e.Dir && !m.Writable(filepath.Join(dir, e.Name), g)
	return e, true
}

// emptyDir is used for lost+found: every ext4 disk has one, and it only matters once
// a disk check has put recovered files into it.
func emptyDir(root *os.Root, rel string) bool {
	f, err := root.Open(rel)
	if err != nil {
		return false
	}
	defer f.Close()
	_, err = f.ReadDir(1)
	return errors.Is(err, io.EOF)
}

// OpenFile opens a regular file for reading.
func (m *Manager) OpenFile(path string) (*os.File, os.FileInfo, error) {
	root, rel, err := m.open(path)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	// Checked before opening: opening a named pipe would wait for a writer.
	info, err := root.Stat(rel)
	if err != nil {
		return nil, nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, nil, ErrNotFile
	}
	f, err := root.Open(rel)
	if err != nil {
		return nil, nil, err
	}
	return f, info, nil
}

// inherit gives a new item the owner of the folder it is in and matching permissions.
// The panel runs as root; without this, SMB or SSH users could not change its files.
func inherit(root *os.Root, parentRel, rel string, dir bool) {
	if like, err := root.Stat(parentRel); err == nil {
		inheritFrom(root, rel, like, dir, false)
	}
}

func inheritFrom(root *os.Root, rel string, like os.FileInfo, dir, executable bool) {
	mode := like.Mode().Perm()
	if dir {
		mode |= like.Mode() & fs.ModeSetgid
	} else if !executable {
		mode &= 0o666
	}
	applyOwner(root, rel, like, mode)
}

// applyOwner is best effort: FAT / NTFS disks have no owners to set.
func applyOwner(root *os.Root, rel string, like os.FileInfo, mode fs.FileMode) {
	if uid, gid, ok := ownerOf(like); ok {
		_ = root.Lchown(rel, uid, gid)
	}
	_ = root.Chmod(rel, mode) // after chown, which clears setgid
}

// Mkdir creates a folder.
func (m *Manager) Mkdir(dir, name string, g Guard) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if err := checkWritable(dir, g); err != nil {
		return err
	}
	root, rel, err := m.open(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	target := filepath.Join(rel, name)
	if err := root.Mkdir(target, 0o755); err != nil {
		if errors.Is(err, fs.ErrExist) {
			return ErrExists
		}
		return err
	}
	inherit(root, rel, target, true)
	return nil
}

// Rename changes the name of an item inside its folder; it never overwrites.
func (m *Manager) Rename(path, name string, g Guard) error {
	if err := ValidateName(name); err != nil {
		return err
	}
	if err := m.checkChange(path, g); err != nil {
		return err
	}
	root, rel, err := m.open(path)
	if err != nil {
		return err
	}
	defer root.Close()
	src, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if src.IsDir() {
		if err := CheckMounts(path); err != nil {
			return err
		}
	}
	target := filepath.Join(filepath.Dir(rel), name)
	// The same item under the new name: only the case changes, on a disk that ignores case.
	if dst, err := root.Lstat(target); err == nil && !os.SameFile(src, dst) {
		return ErrExists
	}
	if err := root.Rename(rel, target); err != nil {
		return err
	}
	m.moved(path, filepath.Join(filepath.Dir(filepath.Clean(path)), name))
	return nil
}

func (m *Manager) moved(from, to string) {
	if m.Moved != nil {
		m.Moved(from, to)
	}
}

// Delete removes a file, or a folder with everything in it. Links are removed, not followed.
func (m *Manager) Delete(path string, g Guard) error {
	if err := m.checkChange(path, g); err != nil {
		return err
	}
	root, rel, err := m.open(path)
	if err != nil {
		return err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return root.Remove(rel)
	}
	if err := CheckMounts(path); err != nil {
		return err
	}
	return root.RemoveAll(rel)
}

// CheckMounts refuses folders that are, or contain, the mount point of another disk:
// deleting them would empty that disk.
func CheckMounts(path string) error {
	real := realPath(path)
	for _, mp := range mountPoints() {
		if within(mp, real) {
			return fmt.Errorf("another disk is mounted at %s; unmount it first", mp)
		}
	}
	return nil
}

// Summary is what a delete would remove.
type Summary struct {
	Dir      bool  `json:"dir"`
	Files    int   `json:"files"`
	Folders  int   `json:"folders"`
	Bytes    int64 `json:"bytes"`
	Complete bool  `json:"complete"` // false: too large to count in time
}

// Summarize counts the contents of path until ctx ends.
func (m *Manager) Summarize(ctx context.Context, path string) (Summary, error) {
	var sum Summary
	root, rel, err := m.open(path)
	if err != nil {
		return sum, err
	}
	defer root.Close()
	info, err := root.Lstat(rel)
	if err != nil {
		return sum, err
	}
	if !info.IsDir() {
		return Summary{Files: 1, Bytes: info.Size(), Complete: true}, nil
	}
	sum.Dir = true
	err = fs.WalkDir(root.FS(), filepath.ToSlash(rel), func(p string, d fs.DirEntry, err error) error {
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if err != nil {
			return nil // unreadable or removed meanwhile: skip it
		}
		if d.IsDir() {
			if p != filepath.ToSlash(rel) {
				sum.Folders++
			}
			return nil
		}
		sum.Files++
		if info, err := d.Info(); err == nil && info.Mode().IsRegular() {
			sum.Bytes += info.Size()
		}
		return nil
	})
	sum.Complete = err == nil
	return sum, nil
}

package backup

import (
	"archive/tar"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/klauspost/compress/gzip"
)

// Read passes every entry after the manifest to fn, up to the checksum at the very end,
// so that a damaged archive is always noticed. progress counts the bytes of the file.
func Read(ctx context.Context, file string, progress func(int64), fn func(*tar.Header, io.Reader) error) error {
	f, err := os.Open(file)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(&countingReader{ctx, f, progress})
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for first := true; ; first = false {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		if first {
			if hdr.Name != manifestName {
				return errors.New("not a yrm_docker backup")
			}
			continue
		}
		if err := fn(hdr, tr); err != nil {
			return err
		}
	}
	_, err = io.Copy(io.Discard, gz)
	return err
}

type countingReader struct {
	ctx      context.Context
	r        io.Reader
	progress func(int64)
}

func (c *countingReader) Read(p []byte) (int, error) {
	if err := c.ctx.Err(); err != nil {
		return 0, err
	}
	n, err := c.r.Read(p)
	c.progress(int64(n))
	return n, err
}

// EntryName returns the cleaned name of an entry; names that lead out of the archive are
// refused. Not with fs.ValidPath: names on Linux need not be UTF-8.
func EntryName(name string) (string, error) {
	clean := strings.TrimSuffix(name, "/")
	for _, part := range strings.Split(clean, "/") {
		if part == "" || part == "." || part == ".." || strings.ContainsRune(part, 0) {
			return "", fmt.Errorf("unexpected name in the backup: %q", name)
		}
	}
	return clean, nil
}

// Extractor unpacks entries into one folder and never writes outside it.
type Extractor struct {
	root *os.Root
	dirs []folderTime
}

type folderTime struct {
	name string
	mod  time.Time
}

func NewExtractor(dir string) (*Extractor, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, err
	}
	return &Extractor{root: root}, nil
}

// Put unpacks one entry as rel; "." is the folder itself. link is the target of a hard
// link, relative to the same folder.
func (e *Extractor) Put(hdr *tar.Header, rel, link string, r io.Reader) error {
	rel, link = filepath.FromSlash(rel), filepath.FromSlash(link)
	if parent := filepath.Dir(rel); parent != "." {
		if err := e.root.MkdirAll(parent, 0o755); err != nil {
			return err
		}
	}
	mode := hdr.FileInfo().Mode()
	switch hdr.Typeflag {
	case tar.TypeDir:
		if rel != "." {
			if err := e.root.Mkdir(rel, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				return err
			}
		}
		d, err := e.root.Open(rel)
		if err != nil {
			return err
		}
		defer d.Close()
		e.dirs = append(e.dirs, folderTime{rel, hdr.ModTime})
		return setMeta(d, mode, hdr)
	case tar.TypeReg:
		f, err := e.root.OpenFile(rel, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = io.Copy(f, r)
		if err == nil {
			err = setMeta(f, mode, hdr)
		}
		if err = errors.Join(err, f.Close()); err != nil {
			return err
		}
		return e.root.Chtimes(rel, time.Time{}, hdr.ModTime)
	case tar.TypeSymlink:
		if err := e.root.Symlink(hdr.Linkname, rel); err != nil {
			return err
		}
		return ignoreDenied(lchown(e.root, rel, hdr.Uid, hdr.Gid))
	case tar.TypeLink:
		return e.root.Link(link, rel)
	}
	return nil
}

// Close sets the dates of the folders, which changed while they were filled.
func (e *Extractor) Close() error {
	for _, d := range slices.Backward(e.dirs) {
		_ = e.root.Chtimes(d.name, time.Time{}, d.mod)
	}
	return e.root.Close()
}

// Stage unpacks next to the data it replaces and then swaps the two, inside the folder
// they belong to: that works for a volume or a mounted disk too, where the folder itself
// cannot be renamed. Until Finish, Undo brings the old data back, also from another
// process after this one was killed.
type Stage struct {
	Dir     string `json:"dir"`
	Name    string `json:"name"`              // of the temporary folder in Dir
	Partial bool   `json:"partial,omitempty"` // replaces only what is in the backup, not everything in Dir
	Created bool   `json:"created,omitempty"` // Dir was not there before
}

func (s Stage) path(p ...string) string {
	return filepath.Join(append([]string{s.Dir, s.Name}, p...)...)
}

// New is the folder to unpack into.
func (s Stage) New() string { return s.path("new") }

func (s Stage) Prepare() error {
	if err := os.MkdirAll(s.Dir, 0o755); err != nil {
		return err
	}
	if err := os.Mkdir(s.path(), 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return err
	}
	return os.MkdirAll(s.New(), 0o755)
}

func names(dir string) ([]string, error) {
	f, err := os.Open(dir)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return f.Readdirnames(-1)
}

func exists(p string) bool {
	_, err := os.Lstat(p)
	return err == nil
}

// Swap puts the new data in place and the old data aside.
func (s Stage) Swap() error {
	incoming, err := names(s.New())
	if err != nil {
		return err
	}
	outgoing := incoming
	if !s.Partial {
		if outgoing, err = names(s.Dir); err != nil {
			return err
		}
	}
	if err := os.MkdirAll(s.path("old"), 0o700); err != nil {
		return err
	}
	if err := os.WriteFile(s.path("names.tmp"), packNames(incoming), 0o600); err != nil {
		return err
	}
	if err := os.Rename(s.path("names.tmp"), s.path("names")); err != nil {
		return err
	}
	for _, n := range outgoing {
		from := filepath.Join(s.Dir, n)
		if s.keeps(n) || !exists(from) {
			continue
		}
		if err := os.Rename(from, s.path("old", n)); err != nil {
			return err
		}
	}
	for _, n := range incoming {
		if s.keeps(n) {
			continue
		}
		if err := os.Rename(s.path("new", n), filepath.Join(s.Dir, n)); err != nil {
			return err
		}
	}
	return nil
}

// Bytes, because JSON would change names that are not UTF-8.
func packNames(names []string) []byte {
	list := make([][]byte, len(names))
	for i, n := range names {
		list[i] = []byte(n)
	}
	b, _ := json.Marshal(list)
	return b
}

func unpackNames(b []byte) ([]string, error) {
	var list [][]byte
	if err := json.Unmarshal(b, &list); err != nil {
		return nil, err
	}
	names := make([]string, len(list))
	for i, n := range list {
		names[i] = string(n)
	}
	return names, nil
}

func (s Stage) keeps(name string) bool { return name == s.Name || name == "lost+found" }

// Undo returns to the old data, whatever point Prepare or Swap had reached.
func (s Stage) Undo() error {
	if !exists(s.path()) {
		if s.Created {
			_ = os.Remove(s.Dir)
		}
		return nil
	}
	var incoming []string
	if b, err := os.ReadFile(s.path("names")); err == nil {
		if incoming, err = unpackNames(b); err != nil {
			return err
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, n := range incoming {
		if at := filepath.Join(s.Dir, n); !s.keeps(n) && !exists(s.path("new", n)) && exists(at) {
			if err := os.Rename(at, s.path("new", n)); err != nil {
				return err
			}
		}
	}
	old, err := names(s.path("old"))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	for _, n := range old {
		if err := os.Rename(s.path("old", n), filepath.Join(s.Dir, n)); err != nil {
			return err
		}
	}
	if err := os.RemoveAll(s.path()); err != nil {
		return err
	}
	if s.Created {
		_ = os.Remove(s.Dir)
	}
	return nil
}

// Finish gives the folder the owner and permissions it had and deletes the old data.
func (s Stage) Finish() error {
	info, err := os.Stat(s.New())
	if errors.Is(err, fs.ErrNotExist) {
		return os.RemoveAll(s.path())
	}
	if err != nil {
		return err
	}
	if !s.Partial || s.Created {
		if err := copyMeta(s.New(), info, s.Dir); err != nil {
			return err
		}
	}
	// "new" goes last: without it a second run knows the folder has been dealt with.
	return errors.Join(os.RemoveAll(s.path("old")), os.RemoveAll(s.path()))
}

// RunStages is what `yrm_docker restore` does in a helper container, which sees volumes
// as folders. args: swap | undo | finish, the stage name, then the folders.
func RunStages(args []string) error {
	if len(args) < 3 {
		return errors.New("usage: restore swap|undo|finish <name> <folder>…")
	}
	var stages []Stage
	for _, dir := range args[2:] {
		stages = append(stages, Stage{Dir: dir, Name: args[1]})
	}
	var err error
	for _, s := range stages {
		switch args[0] {
		case "swap":
			if err == nil {
				err = s.Swap()
			}
		case "undo":
			err = errors.Join(err, s.Undo())
		case "finish":
			err = errors.Join(err, s.Finish())
		default:
			return fmt.Errorf("unknown action %q", args[0])
		}
	}
	return err
}

// Retarget rewrites an entry for a tar stream that is unpacked elsewhere.
func Retarget(hdr *tar.Header, name, link string) *tar.Header {
	h := *hdr
	h.Name = path.Clean(name)
	if h.Typeflag == tar.TypeDir {
		h.Name += "/"
	}
	if h.Typeflag == tar.TypeLink {
		h.Linkname = path.Clean(link)
	}
	h.Format = tar.FormatPAX
	return &h
}

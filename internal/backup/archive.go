// Package backup writes one project's files into a .tar.gz that any tar can unpack:
//
//	backup.json      what is inside and where it belongs
//	project/…        the project folder: compose file, .env, data
//	volumes/<name>/… named volumes
//	mounts/<n>/…     folders the containers use outside the project folder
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

const (
	App          = "yrm_docker"
	Format       = 1
	manifestName = "backup.json"
	manifestMax  = 4 << 20
)

// Part is one piece of data in an archive.
type Part struct {
	Kind   string `json:"kind"` // folder | files | volume | mount
	Label  string `json:"label"`
	Source string `json:"source"` // host path or volume name
	Path   string `json:"path"`   // inside the archive
}

type Manifest struct {
	App     string `json:"app"`
	Format  int    `json:"format"`
	Version string `json:"version"`
	Created int64  `json:"created"`
	Project string `json:"project"`
	Dir     string `json:"dir"`
	File    string `json:"file"`
	Config  bool   `json:"config"` // compose file and .env
	Parts   []Part `json:"parts"`

	Schedule string `json:"schedule,omitempty"` // ID of the one that made it
}

// OwnData describes the panel's own data folder: it keeps running while it is backed up,
// so a snapshot takes the place of its database.
type OwnData struct {
	Dir      os.FileInfo
	DB       string // name of the database in Dir
	Snapshot string // file with the copy
	Skip     []string
}

func (o *OwnData) skips(dir os.FileInfo, name string) bool {
	return o != nil && os.SameFile(o.Dir, dir) && slices.Contains(o.Skip, name)
}

type Writer struct {
	gz    *gzip.Writer
	tw    *tar.Writer
	links map[fileID]string // files with several names are stored once per part
	buf   []byte

	Own      *OwnData
	Progress func(n int64)
}

func NewWriter(w io.Writer, m Manifest) (*Writer, error) {
	// The project is down meanwhile: fast matters more than small.
	gz, err := gzip.NewWriterLevel(w, gzip.BestSpeed)
	if err != nil {
		return nil, err
	}
	out := &Writer{gz: gz, tw: tar.NewWriter(gz), links: map[fileID]string{}, buf: make([]byte, 1<<20), Progress: func(int64) {}}
	b, err := json.MarshalIndent(m, "", "  ")
	if err != nil {
		return nil, err
	}
	hdr := &tar.Header{Typeflag: tar.TypeReg, Name: manifestName, Mode: 0o600, Size: int64(len(b)), ModTime: time.Unix(m.Created, 0)}
	if err := out.tw.WriteHeader(hdr); err != nil {
		return nil, err
	}
	_, err = out.tw.Write(b)
	return out, err
}

func (w *Writer) Close() error {
	return errors.Join(w.tw.Close(), w.gz.Close())
}

// AddFolder stores only the folder itself: its owner and permissions.
func (w *Writer) AddFolder(source, name string) error {
	info, err := os.Stat(source)
	if err != nil {
		return err
	}
	return w.header(info, "", name, source)
}

// Add stores source with everything in it as name. Links are stored, not followed.
func (w *Writer) Add(ctx context.Context, source, name string) error {
	clear(w.links) // a link must not depend on a part that may not be restored with it
	return w.addAll(ctx, source, name)
}

func (w *Writer) addAll(ctx context.Context, source, name string) error {
	source = filepath.Clean(source)
	root, err := os.OpenRoot(filepath.Dir(source))
	if err != nil {
		return err
	}
	defer root.Close()
	if _, err := root.Lstat(filepath.Base(source)); err != nil {
		return err
	}
	return w.add(ctx, root, filepath.Dir(source), filepath.Base(source), name)
}

func (w *Writer) header(info os.FileInfo, link, name, abs string) error {
	hdr, err := tar.FileInfoHeader(info, link)
	if err != nil {
		return err
	}
	hdr.Name = name
	if info.IsDir() {
		hdr.Name += "/"
	}
	// Names would come from this container's /etc/passwd; the numbers are what counts.
	hdr.Uname, hdr.Gname = "", ""
	hdr.AccessTime, hdr.ChangeTime = time.Time{}, time.Time{}
	hdr.Format = tar.FormatPAX
	if link == "" {
		hdr.PAXRecords = xattrs(abs)
	}
	return w.tw.WriteHeader(hdr)
}

func (w *Writer) add(ctx context.Context, root *os.Root, base, rel, name string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	info, err := root.Lstat(rel)
	if err != nil {
		return ignoreGone(err)
	}
	abs := filepath.Join(base, rel)
	switch {
	case info.Mode()&fs.ModeSymlink != 0:
		target, err := root.Readlink(rel)
		if err != nil {
			return ignoreGone(err)
		}
		return w.header(info, target, name, abs)
	case info.Mode().IsRegular():
		return w.addFile(ctx, root, rel, name, abs, info)
	case !info.IsDir():
		return nil // sockets and pipes belong to a running program
	}
	f, err := root.Open(rel)
	if err != nil {
		return ignoreGone(err)
	}
	names, err := f.Readdirnames(-1)
	f.Close()
	if err != nil {
		return err
	}
	if err := w.header(info, "", name, abs); err != nil {
		return err
	}
	slices.Sort(names)
	for _, n := range names {
		if w.Own.skips(info, n) {
			continue
		}
		if w.Own != nil && n == w.Own.DB && os.SameFile(w.Own.Dir, info) {
			if err := w.addAll(ctx, w.Own.Snapshot, path.Join(name, n)); err != nil {
				return err
			}
			continue
		}
		if err := w.add(ctx, root, base, filepath.Join(rel, n), path.Join(name, n)); err != nil {
			return err
		}
	}
	return nil
}

func (w *Writer) addFile(ctx context.Context, root *os.Root, rel, name, abs string, info os.FileInfo) error {
	id, several := idOf(info)
	if first, ok := w.links[id]; several && ok {
		return w.tw.WriteHeader(&tar.Header{Typeflag: tar.TypeLink, Name: name, Linkname: first, ModTime: info.ModTime(), Mode: int64(info.Mode().Perm()), Format: tar.FormatPAX})
	}
	f, err := root.Open(rel)
	if err != nil {
		return ignoreGone(err)
	}
	defer f.Close()
	if info, err = f.Stat(); err != nil {
		return err
	}
	if err := w.header(info, "", name, abs); err != nil {
		return err
	}
	if several {
		w.links[id] = name
	}
	// Something else may still write to it: never more than the header promised.
	n, err := w.copy(ctx, io.LimitReader(f, info.Size()))
	if err == nil && n < info.Size() {
		err = fmt.Errorf("%s became smaller while it was read", abs)
	}
	return err
}

func (w *Writer) copy(ctx context.Context, r io.Reader) (int64, error) {
	var sum int64
	for {
		if err := ctx.Err(); err != nil {
			return sum, err
		}
		n, err := r.Read(w.buf)
		if n > 0 {
			if _, err := w.tw.Write(w.buf[:n]); err != nil {
				return sum, err
			}
			sum += int64(n)
			w.Progress(int64(n))
		}
		if err == io.EOF {
			return sum, nil
		}
		if err != nil {
			return sum, err
		}
	}
}

// AddTar stores the contents of a tar stream with one folder at its top, as Docker
// sends them, under name.
func (w *Writer) AddTar(ctx context.Context, r io.Reader, name string) error {
	tr := tar.NewReader(r)
	move := func(p string) string {
		_, rest, _ := strings.Cut(strings.TrimPrefix(path.Clean(p), "/"), "/")
		return path.Join(name, rest)
	}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeReg, tar.TypeDir, tar.TypeSymlink, tar.TypeLink:
		default:
			continue
		}
		hdr.Name = move(hdr.Name)
		if hdr.Typeflag == tar.TypeDir {
			hdr.Name += "/"
		}
		if hdr.Typeflag == tar.TypeLink {
			hdr.Linkname = move(hdr.Linkname)
		}
		hdr.Uname, hdr.Gname = "", ""
		hdr.AccessTime, hdr.ChangeTime = time.Time{}, time.Time{}
		hdr.Format = tar.FormatPAX
		if err := w.tw.WriteHeader(hdr); err != nil {
			return err
		}
		if _, err := w.copy(ctx, tr); err != nil {
			return err
		}
	}
}

// ignoreGone: a file that disappears between listing and reading was a temporary one.
func ignoreGone(err error) error {
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	return err
}

// ReadManifest reads what an archive contains; it is the first entry, so this is quick.
func ReadManifest(file string) (Manifest, error) {
	var m Manifest
	f, err := os.Open(file)
	if err != nil {
		return m, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return m, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	hdr, err := tr.Next()
	if err != nil {
		return m, err
	}
	if hdr.Name != manifestName || hdr.Size > manifestMax {
		return m, errors.New("not a yrm_docker backup")
	}
	if err := json.NewDecoder(tr).Decode(&m); err != nil {
		return m, err
	}
	if m.App != App {
		return m, errors.New("not a yrm_docker backup")
	}
	return m, nil
}

// Measure adds up the size of the files in source.
func Measure(ctx context.Context, source string, own *OwnData) (int64, error) {
	var sum int64
	seen := map[fileID]bool{}
	var walk func(p string) error
	walk = func(p string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		info, err := os.Lstat(p)
		if err != nil {
			return ignoreGone(err)
		}
		if info.Mode().IsRegular() {
			id, several := idOf(info)
			if !several || !seen[id] {
				sum += info.Size()
			}
			if several {
				seen[id] = true
			}
			return nil
		}
		if !info.IsDir() {
			return nil
		}
		f, err := os.Open(p)
		if err != nil {
			return ignoreGone(err)
		}
		names, err := f.Readdirnames(-1)
		f.Close()
		if err != nil {
			return err
		}
		for _, n := range names {
			if own.skips(info, n) {
				continue
			}
			if err := walk(filepath.Join(p, n)); err != nil {
				return err
			}
		}
		return nil
	}
	err := walk(filepath.Clean(source))
	return sum, err
}

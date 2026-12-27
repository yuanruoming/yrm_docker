package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path"
	"path/filepath"
	"reflect"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/klauspost/compress/gzip"
)

// Links stay links, special files are left out, owner and attributes are kept.
func TestSpecialFiles(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "d", "a"), "content")
	if err := os.Link(filepath.Join(dir, "d", "a"), filepath.Join(dir, "d", "b")); err != nil {
		t.Fatal(err)
	}
	_ = os.Symlink("/etc/passwd", filepath.Join(dir, "d", "link"))
	_ = syscall.Mkfifo(filepath.Join(dir, "d", "pipe"), 0o600)
	attr := syscall.Setxattr(filepath.Join(dir, "d", "a"), "user.note", []byte("x\x00y"), 0) == nil

	var buf bytes.Buffer
	w, _ := NewWriter(&buf, Manifest{App: App})
	if err := w.Add(context.Background(), filepath.Join(dir, "d"), "d"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	gz, _ := gzip.NewReader(&buf)
	tr := tar.NewReader(gz)
	got := map[string]*tar.Header{}
	for {
		h, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		got[h.Name] = h
	}
	if h := got["d/b"]; h == nil || h.Typeflag != tar.TypeLink || h.Linkname != "d/a" {
		t.Errorf("hard link: %+v", h)
	}
	if h := got["d/link"]; h == nil || h.Linkname != "/etc/passwd" {
		t.Errorf("symlink: %+v", h)
	}
	if got["d/pipe"] != nil {
		t.Error("the pipe was stored")
	}
	if h := got["d/a"]; h.Uid != os.Getuid() || h.Mode != 0o640 {
		t.Errorf("owner or mode: %+v", h)
	}
	if attr && got["d/a"].PAXRecords["SCHILY.xattr.user.note"] != "x\x00y" {
		t.Errorf("attributes: %v", got["d/a"].PAXRecords)
	}
	if n, _ := Measure(context.Background(), filepath.Join(dir, "d"), nil); n != 7 {
		t.Errorf("size = %d, want the linked file once", n)
	}
}

// Names in GBK, as old Windows programs leave them, can be restored and put back.
func TestNamesThatAreNotUTF8(t *testing.T) {
	const name = "\xb2\xe2\xca\xd4"
	base := t.TempDir()
	put(t, filepath.Join(base, "d", name, name), "new")
	file := filepath.Join(base, "x.tar.gz")
	f, _ := os.Create(file)
	w, _ := NewWriter(f, Manifest{App: App})
	if err := w.Add(context.Background(), filepath.Join(base, "d"), "d"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	_ = f.Close()

	s := Stage{Dir: filepath.Join(base, "target"), Name: ".stage"}
	put(t, filepath.Join(s.Dir, name, "old"), "old")
	unpack := func() {
		t.Helper()
		if err := s.Prepare(); err != nil {
			t.Fatal(err)
		}
		e, err := NewExtractor(s.New())
		if err != nil {
			t.Fatal(err)
		}
		defer e.Close()
		err = Read(context.Background(), file, func(int64) {}, func(h *tar.Header, r io.Reader) error {
			n, err := EntryName(h.Name)
			if err != nil {
				return err
			}
			rel, inside := strings.CutPrefix(n, "d/")
			if !inside {
				rel = "."
			}
			return e.Put(h, rel, "", r)
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := s.Swap(); err != nil {
			t.Fatal(err)
		}
	}
	unpack()
	if err := s.Undo(); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, s.Dir); !reflect.DeepEqual(got, map[string]string{name + "/old": "old"}) {
		t.Errorf("put back: %q", got)
	}
	unpack()
	if err := s.Finish(); err != nil {
		t.Fatal(err)
	}
	if got := tree(t, s.Dir); !reflect.DeepEqual(got, map[string]string{name + "/" + name: "new"}) {
		t.Errorf("restored: %q", got)
	}
}

// What was packed comes back with owners, permissions, links, attributes and dates.
func TestRoundTrip(t *testing.T) {
	src, dst := filepath.Join(t.TempDir(), "d"), t.TempDir()
	put(t, filepath.Join(src, "sub", "a"), "content")
	_ = os.Link(filepath.Join(src, "sub", "a"), filepath.Join(src, "b"))
	_ = os.Symlink("sub/a", filepath.Join(src, "link"))
	if os.Getuid() == 0 {
		_ = os.Lchown(filepath.Join(src, "link"), 5, 6)
		_ = os.Chown(filepath.Join(src, "sub", "a"), 70, 71)
		_ = os.Chown(filepath.Join(src, "sub"), 1000, 1001)
	}
	_ = os.Chmod(filepath.Join(src, "sub", "a"), 0o750|os.ModeSetuid)
	_ = os.Chmod(filepath.Join(src, "sub"), 0o711)
	_ = syscall.Setxattr(filepath.Join(src, "sub", "a"), "user.note", []byte("x\x00y"), 0)
	day := time.Unix(1700000000, 0)
	_ = os.Chtimes(filepath.Join(src, "sub", "a"), day, day)
	_ = os.Chtimes(filepath.Join(src, "sub"), day, day)

	file := filepath.Join(t.TempDir(), "x.tar.gz")
	f, _ := os.Create(file)
	w, _ := NewWriter(f, Manifest{App: App})
	if err := w.Add(context.Background(), src, "d"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	_ = f.Close()
	e, err := NewExtractor(dst)
	if err != nil {
		t.Fatal(err)
	}
	rel := func(p string) string { return path.Join(".", strings.TrimPrefix(strings.TrimSuffix(p, "/"), "d")) }
	clean := func(p string) string {
		if p = strings.TrimPrefix(rel(p), "/"); p == "" {
			return "."
		}
		return p
	}
	err = Read(context.Background(), file, func(int64) {}, func(h *tar.Header, r io.Reader) error {
		return e.Put(h, clean(h.Name), clean(h.Linkname), r)
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = e.Close()
	for _, n := range []string{"sub", "sub/a", "b", "link"} {
		a, err1 := os.Lstat(filepath.Join(src, n))
		b, err2 := os.Lstat(filepath.Join(dst, n))
		if err1 != nil || err2 != nil {
			t.Fatal(err1, err2)
		}
		x, y := a.Sys().(*syscall.Stat_t), b.Sys().(*syscall.Stat_t)
		if a.Mode() != b.Mode() || x.Uid != y.Uid || x.Gid != y.Gid || n != "link" && (!a.ModTime().Equal(b.ModTime()) || !reflect.DeepEqual(xattrs(filepath.Join(src, n)), xattrs(filepath.Join(dst, n)))) {
			t.Errorf("%s: %v %d:%d %v, want %v %d:%d %v", n, b.Mode(), y.Uid, y.Gid, b.ModTime(), a.Mode(), x.Uid, x.Gid, a.ModTime())
		}
	}
	a, _ := os.Stat(filepath.Join(dst, "sub", "a"))
	b, _ := os.Stat(filepath.Join(dst, "b"))
	if !os.SameFile(a, b) {
		t.Error("the hard link became a copy")
	}
}

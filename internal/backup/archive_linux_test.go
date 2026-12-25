package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"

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

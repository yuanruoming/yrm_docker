package backup

import (
	"archive/tar"
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/klauspost/compress/gzip"
)

func put(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o640); err != nil {
		t.Fatal(err)
	}
}

func contents(t *testing.T, b []byte) map[string]string {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(b))
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]string{}
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			return out
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		out[hdr.Name] = string(data) + hdr.Linkname
	}
}

func TestArchive(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "data", "a.txt"), "hello")
	put(t, filepath.Join(dir, "data", "sub", "b.txt"), "world")

	var inner bytes.Buffer
	tw := tar.NewWriter(&inner)
	_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeDir, Name: "0/", Mode: 0o700})
	_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeReg, Name: "0/db/x", Mode: 0o600, Size: 2})
	_, _ = tw.Write([]byte("pg"))
	_ = tw.WriteHeader(&tar.Header{Typeflag: tar.TypeLink, Name: "0/db/y", Linkname: "0/db/x"})
	_ = tw.Close()

	var buf bytes.Buffer
	w, err := NewWriter(&buf, Manifest{App: App, Format: Format, Project: "demo", Config: true})
	if err != nil {
		t.Fatal(err)
	}
	var done int64
	w.Progress = func(n int64) { done += n }
	if err := w.Add(context.Background(), filepath.Join(dir, "data"), "project/data"); err != nil {
		t.Fatal(err)
	}
	if err := w.AddTar(context.Background(), &inner, "volumes/pg"); err != nil {
		t.Fatal(err)
	}
	if err := w.Close(); err != nil {
		t.Fatal(err)
	}
	got := contents(t, buf.Bytes())
	for name, want := range map[string]string{
		"project/data/a.txt": "hello", "project/data/sub/b.txt": "world",
		"volumes/pg/db/x": "pg", "volumes/pg/db/y": "volumes/pg/db/x",
	} {
		if got[name] != want {
			t.Errorf("%s = %q, want %q", name, got[name], want)
		}
	}
	if _, ok := got["volumes/pg/"]; !ok {
		t.Error("the volume's own folder is missing")
	}
	if done != 12 {
		t.Errorf("progress = %d, want 12", done)
	}

	file := filepath.Join(dir, "x.tar.gz")
	put(t, file, buf.String())
	if m, err := ReadManifest(file); err != nil || m.Project != "demo" || !m.Config {
		t.Errorf("manifest: %+v, %v", m, err)
	}
	put(t, file, "something else")
	if _, err := ReadManifest(file); err == nil {
		t.Error("another file was taken for a backup")
	}
}

func TestOwnDatabaseIsReplaced(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "data", "own.db"), "live")
	put(t, filepath.Join(dir, "data", "own.db-wal"), "wal")
	put(t, filepath.Join(dir, "data", "icons", "own.db"), "not the database")
	put(t, filepath.Join(dir, "snapshot"), "copy")
	info, err := os.Stat(filepath.Join(dir, "data"))
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	w, _ := NewWriter(&buf, Manifest{App: App})
	w.Own = &OwnData{Dir: info, DB: "own.db", Snapshot: filepath.Join(dir, "snapshot"), Skip: []string{"own.db-wal"}}
	if err := w.Add(context.Background(), filepath.Join(dir, "data"), "project/data"); err != nil {
		t.Fatal(err)
	}
	_ = w.Close()
	got := contents(t, buf.Bytes())
	if got["project/data/own.db"] != "copy" || got["project/data/icons/own.db"] != "not the database" {
		t.Errorf("got %v", got)
	}
	if _, ok := got["project/data/own.db-wal"]; ok {
		t.Error("the live WAL file was stored")
	}
	if n, err := Measure(context.Background(), filepath.Join(dir, "data"), w.Own); err != nil || n != 20 {
		t.Errorf("size = %d, %v", n, err)
	}
}

func TestCancelAndMissing(t *testing.T) {
	dir := t.TempDir()
	put(t, filepath.Join(dir, "a"), "x")
	w, _ := NewWriter(io.Discard, Manifest{App: App})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := w.Add(ctx, filepath.Join(dir, "a"), "a"); !errors.Is(err, context.Canceled) {
		t.Errorf("canceled: %v", err)
	}
	if err := w.Add(context.Background(), filepath.Join(dir, "gone"), "gone"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("missing: %v", err)
	}
}

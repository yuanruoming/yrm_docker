package files

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func setup(t *testing.T) (*Manager, string) {
	t.Helper()
	root, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return &Manager{Roots: []string{root}}, root
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func TestStaysInsideRoots(t *testing.T) {
	m, root := setup(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "secret"), "x")
	for _, p := range []string{outside, filepath.Dir(root), root + "-sibling", "", "relative", root + "/../x"} {
		if _, err := m.List(p, Guard{}); !errors.Is(err, ErrOutside) {
			t.Errorf("List(%q) = %v", p, err)
		}
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if _, err := m.List(filepath.Join(root, "link"), Guard{}); err == nil {
		t.Error("listed a folder outside through a link")
	}
	if _, _, err := m.OpenFile(filepath.Join(root, "link", "secret")); err == nil {
		t.Error("read a file outside through a link")
	}
	if err := m.Mkdir(filepath.Join(root, "link"), "new", Guard{}); err == nil {
		t.Error("created a folder outside through a link")
	}
	items, err := m.List(root, Guard{})
	if err != nil || len(items) != 1 || !items[0].Link || !items[0].Broken {
		t.Errorf("list = %+v, %v", items, err)
	}
	// Deleting the link leaves its target alone.
	if err := m.Delete(filepath.Join(root, "link"), Guard{}); err != nil {
		t.Fatal(err)
	}
	if !exists(filepath.Join(outside, "secret")) {
		t.Error("the link's target was deleted")
	}
}

func TestDeleteFolderKeepsLinkTargets(t *testing.T) {
	m, root := setup(t)
	outside := t.TempDir()
	write(t, filepath.Join(outside, "keep"), "x")
	write(t, filepath.Join(root, "dir", "a"), "x")
	if err := os.Symlink(outside, filepath.Join(root, "dir", "link")); err != nil {
		t.Skip("no symlinks here:", err)
	}
	if err := m.Delete(filepath.Join(root, "dir"), Guard{}); err != nil {
		t.Fatal(err)
	}
	if exists(filepath.Join(root, "dir")) || !exists(filepath.Join(outside, "keep")) {
		t.Error("wrong things deleted")
	}
}

func TestGuard(t *testing.T) {
	m, root := setup(t)
	self, app, nested := filepath.Join(root, "panel"), filepath.Join(root, "sql"), filepath.Join(root, "group", "app")
	for _, d := range []string{self, app, nested} {
		write(t, filepath.Join(d, "data", "file"), "x")
	}
	g := Guard{SelfDir: self, Projects: []string{self, app, nested}}

	for _, p := range []string{root, self, filepath.Join(self, "data"), filepath.Join(self, "data", "file"), app, nested, filepath.Dir(nested)} {
		if err := m.Delete(p, g); err == nil {
			t.Errorf("deleted %s", p)
		}
		if err := m.Rename(p, "other", g); err == nil {
			t.Errorf("renamed %s", p)
		}
	}
	if m.Mkdir(filepath.Join(self, "data"), "x", g) == nil {
		t.Error("created a folder inside yrm_docker's own folder")
	}
	if _, _, err := m.StartUpload(Upload{Dir: self, Name: "x", Size: 1}, -1, g); err == nil {
		t.Error("uploaded into yrm_docker's own folder")
	}
	if os.Symlink("panel", filepath.Join(root, "alias")) == nil {
		if m.Delete(filepath.Join(root, "alias", "data"), g) == nil || m.Mkdir(filepath.Join(root, "alias"), "x", g) == nil {
			t.Error("changed yrm_docker's own folder through a link")
		}
	}
	// What is inside another project is free.
	if err := m.Delete(filepath.Join(app, "data"), g); err != nil {
		t.Error(err)
	}
	if f, _, err := m.OpenFile(filepath.Join(self, "data", "file")); err != nil {
		t.Error("own folder must stay readable:", err)
	} else {
		f.Close()
	}
}

func TestRename(t *testing.T) {
	m, root := setup(t)
	write(t, filepath.Join(root, "a"), "a")
	write(t, filepath.Join(root, "b"), "b")
	if err := m.Rename(filepath.Join(root, "a"), "b", Guard{}); !errors.Is(err, ErrExists) {
		t.Errorf("overwrite = %v", err)
	}
	for _, bad := range []string{"", " ", ".", "..", "x/y", `x\y`, "a\nb", partPrefix + "x", strings.Repeat("x", 256)} {
		if m.Rename(filepath.Join(root, "a"), bad, Guard{}) == nil {
			t.Errorf("accepted name %q", bad)
		}
	}
	if err := m.Rename(filepath.Join(root, "a"), "照片 1.jpg", Guard{}); err != nil || !exists(filepath.Join(root, "照片 1.jpg")) {
		t.Errorf("rename = %v", err)
	}
}

func TestUploadResumes(t *testing.T) {
	m, root := setup(t)
	u := Upload{Dir: root, Name: "db.mdf", Size: 10, Modified: 1700000000000}
	id, off, err := m.StartUpload(u, 100, Guard{})
	if err != nil || off != 0 {
		t.Fatalf("start = %d, %v", off, err)
	}
	if off, err = m.WriteChunk(root, id, 0, strings.NewReader("01234"), Guard{}); err != nil || off != 5 {
		t.Fatalf("chunk = %d, %v", off, err)
	}
	if items, _ := m.List(root, Guard{}); len(items) != 0 {
		t.Errorf("part file is listed: %+v", items)
	}
	if _, err := m.FinishUpload(u, Guard{}); !errors.Is(err, ErrOffset) {
		t.Errorf("finished an incomplete upload: %v", err)
	}
	// A fresh manager (server restart) finds the same part file.
	m = &Manager{Roots: []string{root}}
	id2, off, err := m.StartUpload(u, 100, Guard{})
	if err != nil || id2 != id || off != 5 {
		t.Fatalf("resume = %s %d, %v", id2, off, err)
	}
	if _, err := m.WriteChunk(root, id, 0, strings.NewReader("01234"), Guard{}); !errors.Is(err, ErrOffset) {
		t.Errorf("accepted a repeated chunk: %v", err)
	}
	if _, err := m.WriteChunk(root, id, 5, strings.NewReader("56789"), Guard{}); err != nil {
		t.Fatal(err)
	}
	name, err := m.FinishUpload(u, Guard{})
	if err != nil || name != "db.mdf" || read(t, filepath.Join(root, name)) != "0123456789" {
		t.Fatalf("finish = %q, %v", name, err)
	}
	if info, _ := os.Stat(filepath.Join(root, name)); info.ModTime().UnixMilli() != u.Modified {
		t.Errorf("modified = %v", info.ModTime())
	}
}

func put(t *testing.T, m *Manager, u Upload, content string) (string, error) {
	t.Helper()
	u.Size = int64(len(content))
	id, _, err := m.StartUpload(u, -1, Guard{})
	if err != nil {
		return "", err
	}
	if _, err := m.WriteChunk(u.Dir, id, 0, strings.NewReader(content), Guard{}); err != nil {
		return "", err
	}
	return m.FinishUpload(u, Guard{})
}

func TestUploadConflicts(t *testing.T) {
	m, root := setup(t)
	write(t, filepath.Join(root, "a.txt"), "old")
	write(t, filepath.Join(root, "dir", "x"), "x")
	if _, err := put(t, m, Upload{Dir: root, Name: "a.txt"}, "new"); !errors.Is(err, ErrExists) {
		t.Errorf("no choice = %v", err)
	}
	if name, err := put(t, m, Upload{Dir: root, Name: "a.txt", Conflict: "keep"}, "new"); err != nil || name != "a (1).txt" {
		t.Errorf("keep = %q, %v", name, err)
	}
	if read(t, filepath.Join(root, "a.txt")) != "old" {
		t.Error("keep both changed the original")
	}
	if _, err := put(t, m, Upload{Dir: root, Name: "a.txt", Conflict: "replace"}, "new"); err != nil || read(t, filepath.Join(root, "a.txt")) != "new" {
		t.Errorf("replace = %v", err)
	}
	if _, err := put(t, m, Upload{Dir: root, Name: "dir", Conflict: "replace"}, "new"); err == nil {
		t.Error("replaced a folder with a file")
	}
}

func TestUploadSpaceAndCleanup(t *testing.T) {
	m, root := setup(t)
	if _, _, err := m.StartUpload(Upload{Dir: root, Name: "big", Size: 100}, 50, Guard{}); err == nil {
		t.Error("accepted a file larger than the disk")
	}
	id, _, err := m.StartUpload(Upload{Dir: root, Name: "a", Size: 1}, -1, Guard{})
	if err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-8 * 24 * time.Hour)
	_ = os.Chtimes(filepath.Join(root, partPrefix+id), old, old)
	id2, _, err := m.StartUpload(Upload{Dir: root, Name: "b", Size: 1}, -1, Guard{})
	if err != nil || exists(filepath.Join(root, partPrefix+id)) {
		t.Errorf("stale part kept, %v", err)
	}
	if err := m.CancelUpload(root, id2, Guard{}); err != nil || exists(filepath.Join(root, partPrefix+id2)) {
		t.Errorf("cancel = %v", err)
	}
	if err := m.CancelUpload(root, "../../etc", Guard{}); err == nil {
		t.Error("accepted a bad id")
	}
}

func TestSummarize(t *testing.T) {
	m, root := setup(t)
	write(t, filepath.Join(root, "d", "a"), "12345")
	write(t, filepath.Join(root, "d", "sub", "b"), "123")
	sum, err := m.Summarize(context.Background(), filepath.Join(root, "d"))
	if err != nil || sum != (Summary{Dir: true, Files: 2, Folders: 1, Bytes: 8, Complete: true}) {
		t.Errorf("summary = %+v, %v", sum, err)
	}
}

func TestEmptyLostAndFoundIsHidden(t *testing.T) {
	m, root := setup(t)
	dir := filepath.Join(root, "lost+found")
	if err := os.Mkdir(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if items, err := m.List(root, Guard{}); err != nil || len(items) != 0 {
		t.Errorf("empty: %+v, %v", items, err)
	}
	write(t, filepath.Join(dir, "#123"), "recovered")
	if items, err := m.List(root, Guard{}); err != nil || len(items) != 1 {
		t.Errorf("with recovered files: %+v, %v", items, err)
	}
}

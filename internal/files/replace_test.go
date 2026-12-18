package files

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReplaceFile(t *testing.T) {
	_, root := setup(t)
	p := filepath.Join(root, ".env")
	if err := ReplaceFile(p, []byte("one"), 0o644); err != nil || read(t, p) != "one" {
		t.Fatal(err)
	}
	_ = os.Chmod(p, 0o600)
	if err := ReplaceFile(p, []byte("two"), 0o644); err != nil || read(t, p) != "two" {
		t.Fatal(err)
	}
	if info, _ := os.Stat(p); os.PathSeparator == '/' && info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode())
	}
	link := filepath.Join(root, "link")
	if os.Symlink(p, link) == nil {
		if err := ReplaceFile(link, []byte("three"), 0o644); err != nil || read(t, p) != "three" {
			t.Error("link target not written:", err)
		}
		if info, _ := os.Lstat(link); info.Mode()&os.ModeSymlink == 0 {
			t.Error("the link was replaced by a file")
		}
	}
	noTemps(t, root)
}

// What appears or changes in a folder while it is moved to another disk must survive.
func TestMoveKeepsChangedOriginal(t *testing.T) {
	changes := map[string]func(t *testing.T, dir string){
		"new file":     func(t *testing.T, dir string) { write(t, filepath.Join(dir, "sub", "new"), "x") },
		"written file": func(t *testing.T, dir string) { write(t, filepath.Join(dir, "sub", "b"), "longer") },
		"nothing":      nil,
	}
	for name, change := range changes {
		_, a := setup(t)
		_, b := setup(t)
		dir := filepath.Join(a, "dir")
		write(t, filepath.Join(dir, "a"), "a")
		write(t, filepath.Join(dir, "sub", "b"), "b")
		write(t, filepath.Join(dir, partPrefix+"old"), "unfinished upload")
		src, _ := os.OpenRoot(a)
		dst, _ := os.OpenRoot(b)
		like, _ := dst.Stat(".")
		m := &Manager{Roots: []string{a, b}}
		c := copier{j: testJob(m, b), src: src, dst: dst, like: like, keep: true, seen: map[string]os.FileInfo{}}
		if err := c.copy("dir", "dir"); err != nil {
			t.Fatal(name, err)
		}
		if change == nil {
			if err := c.removeCopied("dir", false); err != nil || !exists(filepath.Join(dir, "a")) {
				t.Error("the check failed or removed something:", err)
			}
			if err := c.removeCopied("dir", true); err != nil || exists(dir) {
				t.Error("original not removed:", err)
			}
		} else {
			change(t, dir)
			if err := c.removeCopied("dir", false); err != errSourceChanged {
				t.Errorf("%s: check = %v", name, err)
			}
			// Even when the change comes after the check.
			if err := c.removeCopied("dir", true); err != errSourceChanged || !exists(filepath.Join(dir, "sub")) {
				t.Errorf("%s: removed: %v", name, err)
			}
		}
		src.Close()
		dst.Close()
	}
}

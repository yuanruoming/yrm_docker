package files

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// New items get the owner of their folder, whoever the panel runs as.
func TestInheritsOwner(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	m, root := setup(t)
	if err := os.Chown(root, 1234, 1235); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(root, 0o775); err != nil {
		t.Fatal(err)
	}
	if err := m.Mkdir(root, "dir", Guard{}); err != nil {
		t.Fatal(err)
	}
	if _, err := put(t, m, Upload{Dir: root, Name: "file"}, "x"); err != nil {
		t.Fatal(err)
	}
	for name, mode := range map[string]os.FileMode{"dir": 0o775, "file": 0o664} {
		info, err := os.Stat(filepath.Join(root, name))
		if err != nil {
			t.Fatal(err)
		}
		st := info.Sys().(*syscall.Stat_t)
		if st.Uid != 1234 || st.Gid != 1235 || info.Mode().Perm() != mode {
			t.Errorf("%s: %d:%d %v", name, st.Uid, st.Gid, info.Mode())
		}
	}
	// Replacing keeps the owner and permissions the file had.
	p := filepath.Join(root, "file")
	_ = os.Chown(p, 77, 78)
	_ = os.Chmod(p, 0o600)
	if _, err := put(t, m, Upload{Dir: root, Name: "file", Conflict: "replace"}, "y"); err != nil {
		t.Fatal(err)
	}
	info, _ := os.Stat(p)
	if st := info.Sys().(*syscall.Stat_t); st.Uid != 77 || st.Gid != 78 || info.Mode().Perm() != 0o600 {
		t.Errorf("replaced: %d:%d %v", st.Uid, st.Gid, info.Mode())
	}
}

func TestRefusesMountPoints(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	m, root := setup(t)
	disk := filepath.Join(root, "disks", "my disk")
	if err := os.MkdirAll(disk, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mount("tmpfs", disk, "tmpfs", 0, ""); err != nil {
		t.Skip("cannot mount:", err)
	}
	defer syscall.Unmount(disk, 0)
	write(t, filepath.Join(disk, "keep"), "x")
	if m.Delete(filepath.Join(root, "disks"), Guard{}) == nil || m.Delete(disk, Guard{}) == nil {
		t.Error("deleted a mounted disk")
	}
	if !exists(filepath.Join(disk, "keep")) {
		t.Error("emptied a mounted disk")
	}
	if err := m.Delete(filepath.Join(disk, "keep"), Guard{}); err != nil {
		t.Error(err)
	}
}

func TestNamedPipeDoesNotBlock(t *testing.T) {
	m, root := setup(t)
	if err := syscall.Mkfifo(filepath.Join(root, "pipe"), 0o644); err != nil {
		t.Skip(err)
	}
	if _, _, err := m.OpenFile(filepath.Join(root, "pipe")); err != ErrNotFile {
		t.Errorf("open = %v", err)
	}
}

func TestCopyKeepsPrivateFilesPrivate(t *testing.T) {
	m, a, b := twoRoots(t)
	_ = os.Chmod(b, 0o775)
	for name, modes := range map[string][2]os.FileMode{"key": {0o600, 0o600}, "doc": {0o644, 0o664}, "group": {0o640, 0o660}} {
		p := filepath.Join(a, name)
		write(t, p, "x")
		_ = os.Chmod(p, modes[0])
		runJob(t, m, JobRequest{Kind: "copy", Items: items("", p), Dest: b}, Guard{})
		if info, err := os.Stat(filepath.Join(b, name)); err != nil || info.Mode().Perm() != modes[1] {
			t.Errorf("%s: %v %v, want %v", name, info.Mode(), err, modes[1])
		}
	}
}

func TestReplaceFileOnFullDisk(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	_, root := setup(t)
	if err := syscall.Mount("tmpfs", root, "tmpfs", 0, "size=64k"); err != nil {
		t.Skip("cannot mount:", err)
	}
	defer syscall.Unmount(root, 0)
	p := filepath.Join(root, "compose.yaml")
	write(t, p, "old")
	if ReplaceFile(p, make([]byte, 1<<20), 0o644) == nil {
		t.Fatal("no error on a full disk")
	}
	if read(t, p) != "old" {
		t.Error("the old file was damaged")
	}
	noTemps(t, root)
}

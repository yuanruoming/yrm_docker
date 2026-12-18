package compose

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRemoveProjectDirRefusesMountedDisk(t *testing.T) {
	if os.Getuid() != 0 {
		t.Skip("needs root")
	}
	m, _, dir := newTestProject(t)
	disk := filepath.Join(dir, "media")
	_ = os.Mkdir(disk, 0o755)
	if err := syscall.Mount("tmpfs", disk, "tmpfs", 0, ""); err != nil {
		t.Skip("cannot mount:", err)
	}
	defer syscall.Unmount(disk, 0)
	_ = os.WriteFile(filepath.Join(disk, "keep"), []byte("x"), 0o644)
	if m.CheckRemovable(dir) == nil || m.RemoveProjectDir(dir) == nil {
		t.Error("a project with a mounted disk was accepted")
	}
	for _, p := range []string{filepath.Join(disk, "keep"), filepath.Join(dir, "docker-compose.yml")} {
		if _, err := os.Stat(p); err != nil {
			t.Error("deleted:", err)
		}
	}
}

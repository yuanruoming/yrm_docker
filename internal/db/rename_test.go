package db

import (
	"os"
	"path/filepath"
	"testing"
)

// An install from before the rename keeps its data: home.db becomes yrm_docker.db
// and the untouched default title follows the new name.
func TestLegacyDatabaseIsRenamed(t *testing.T) {
	dir := t.TempDir()
	old, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := old.SetSetting("site_title", "YRM Home"); err != nil {
		t.Fatal(err)
	}
	if err := old.SetSetting("wallpaper_mode", "slideshow"); err != nil {
		t.Fatal(err)
	}
	old.Close()
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if _, err := os.Stat(filepath.Join(dir, dbFile+suffix)); err == nil {
			if err := os.Rename(filepath.Join(dir, dbFile+suffix), filepath.Join(dir, legacyDBFile+suffix)); err != nil {
				t.Fatal(err)
			}
		}
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if _, err := os.Stat(filepath.Join(dir, legacyDBFile)); !os.IsNotExist(err) {
		t.Fatalf("home.db still there: %v", err)
	}
	if got := s.GetSetting("wallpaper_mode"); got != "slideshow" {
		t.Fatalf("data lost: wallpaper_mode = %q", got)
	}
	if got := s.GetSetting("site_title"); got != "YRM Docker" {
		t.Fatalf("site_title = %q", got)
	}
}

func TestCustomTitleIsKept(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	_ = s.SetSetting("site_title", "My Lab")
	s.Close()
	s, err = Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	if got := s.GetSetting("site_title"); got != "My Lab" {
		t.Fatalf("site_title = %q", got)
	}
}

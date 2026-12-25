package api

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/files"
)

func backupServer(t *testing.T) (s *Server, stacks, data string, g files.Guard) {
	t.Helper()
	stacks, data = t.TempDir(), t.TempDir()
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { store.Close() })
	web := filepath.Join(stacks, "web")
	for _, d := range []string{filepath.Join(web, "data"), filepath.Join(stacks, "_backup"), filepath.Join(data, "backup")} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	s = &Server{store: store, compose: &compose.Manager{Roots: []string{stacks}}, files: &files.Manager{Roots: []string{stacks, data}}}
	return s, stacks, data, files.Guard{Projects: []string{web}}
}

func TestCheckBackupDir(t *testing.T) {
	s, stacks, data, g := backupServer(t)
	for dir, want := range map[string]string{
		filepath.Join(data, "backup"):        "",
		data:                                 "",
		filepath.Join(stacks, "_backup"):     "",
		stacks:                               "Projects are kept here",
		filepath.Join(stacks, "web"):         "belongs to the project web",
		filepath.Join(stacks, "web", "data"): "belongs to the project web",
		filepath.Join(data, "gone"):          "not there",
		t.TempDir():                          "not there", // outside the folders of Files
	} {
		err := s.checkBackupDir(dir, g)
		if (want == "") != (err == nil) || err != nil && !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", dir, err, want)
		}
	}
}

func TestBackupDirOnAnotherDisk(t *testing.T) {
	s, _, data, g := backupServer(t)
	if _, err := s.backupDir(g); err == nil {
		t.Error("no folder chosen, but accepted")
	}
	_ = s.store.SetSetting(backupDirKey, data)
	_ = s.store.SetSetting(backupDiskKey, backup.DiskID(data))
	if _, err := s.backupDir(g); err != nil {
		t.Error(err)
	}
	_ = s.store.SetSetting(backupDiskKey, "other")
	if _, err := s.backupDir(g); err == nil {
		t.Error("a folder on another disk was accepted")
	}
}

func TestListBackups(t *testing.T) {
	s, _, data, _ := backupServer(t)
	save := func(rel string, created int64) {
		t.Helper()
		var b bytes.Buffer
		w, err := backup.NewWriter(&b, backup.Manifest{App: "yrm_docker", Format: 1, Created: created, Project: "web", Dir: "/docker/web", Config: true, Parts: []backup.Part{{Kind: "folder", Label: "data"}}})
		if err == nil {
			err = w.Close()
		}
		if err == nil {
			err = os.MkdirAll(filepath.Dir(filepath.Join(data, rel)), 0o755)
		}
		if err == nil {
			err = os.WriteFile(filepath.Join(data, rel), b.Bytes(), 0o600)
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	save("web/2026-12-25_1000.tar.gz", 100)
	save("web/2026-12-25_1000-2.tar.gz", 200)
	save("web/mine.tar.gz", 300)
	save("web/.yrm-upload-backup-1", 400)
	_ = os.WriteFile(filepath.Join(data, "web", "2026-12-25_1100.tar.gz"), []byte("not a backup"), 0o600)

	list := s.listBackups(data)
	if len(list) != 2 || list[0].Created != 200 || list[1].Created != 100 {
		t.Fatalf("list = %+v", list)
	}
	if b := list[0]; b.Project != "web" || !b.Config || len(b.Parts) != 1 || b.Parts[0] != "data" || b.Size == 0 {
		t.Errorf("backup = %+v", b)
	}
	// The same path with another content is read again.
	save("web/2026-12-25_1000.tar.gz", 123456)
	if list = s.listBackups(data); list[0].Created != 123456 {
		t.Errorf("replaced file: %+v", list[0])
	}
}

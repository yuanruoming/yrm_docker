package api

import (
	"bytes"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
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
	s = &Server{store: store, docker: docker.NewClient(), compose: &compose.Manager{Roots: []string{stacks}}, files: &files.Manager{Roots: []string{stacks, data}}}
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
		filepath.Join(data, "gone"):          "unavailable",
		t.TempDir():                          "unavailable", // outside the folders of Files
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
	save("web/web_2026-12-25_1000.tar.gz", 300)
	save("from another server.tar.gz", 50)
	save("web/deeper/a.tar.gz", 500)
	save("web/.yrm-upload-backup-1", 400)
	_ = os.WriteFile(filepath.Join(data, "web", "2026-12-25_1100.tar.gz"), []byte("not a backup"), 0o600)

	list := s.listBackups(data)
	created := []int64{}
	for _, b := range list {
		created = append(created, b.Created)
	}
	if !slices.Equal(created, []int64{300, 200, 100, 50}) {
		t.Fatalf("list = %+v", list)
	}
	if b := list[0]; b.Project != "web" || b.Dir != "/docker/web" || b.Size == 0 {
		t.Errorf("backup = %+v", b)
	}
	// The same path with another content is read again.
	save("web/2026-12-25_1000.tar.gz", 123456)
	if list = s.listBackups(data); list[0].Created != 123456 {
		t.Errorf("replaced file: %+v", list[0])
	}
}

func TestBackupFile(t *testing.T) {
	s, stacks, data, _ := backupServer(t)
	_ = s.store.SetSetting(backupDirKey, data)
	for _, p := range []string{filepath.Join(data, "web"), filepath.Join(data, "a", "b")} {
		_ = os.MkdirAll(p, 0o755)
	}
	good := []string{filepath.Join(data, "x.tar.gz"), filepath.Join(data, "web", "x.tar.gz")}
	bad := []string{filepath.Join(data, "a", "b", "x.tar.gz"), filepath.Join(stacks, "x.tar.gz"), filepath.Join(data, "web", "x.txt")}
	for _, p := range append(slices.Clone(good), bad...) {
		_ = os.WriteFile(p, nil, 0o600)
	}
	for _, p := range good {
		if file, dir, err := s.backupFile(p); err != nil || file != p || dir != data {
			t.Errorf("%s: %q %q %v", p, file, dir, err)
		}
	}
	for _, p := range append(bad, filepath.Join(data, "gone.tar.gz"), data) {
		if _, _, err := s.backupFile(p); err == nil {
			t.Errorf("%s was accepted", p)
		}
	}
}

func TestLogRun(t *testing.T) {
	s, _, _, _ := backupServer(t)
	a := backupItem{Name: "a", Dir: "/docker/a", State: "done"}
	b := backupItem{Name: "b", Dir: "/docker/b", State: "failed", Error: "no space"}
	s.logRun("backup", time.Unix(1, 0), []backupItem{a, b})
	s.logRun("backup", time.Unix(2, 0), []backupItem{a})
	if f := s.failedBackups(); len(f) != 1 || f["/docker/b"].Error != "no space" {
		t.Fatalf("another project's backup hides the failure: %+v", f)
	}
	// Importing it says nothing about its backups.
	b.State, b.Error = "done", ""
	s.logRun("restore", time.Unix(3, 0), []backupItem{b})
	if len(s.failedBackups()) != 1 {
		t.Error("an import cleared the failure")
	}
	s.logRun("backup", time.Unix(4, 0), []backupItem{b, {Name: "c", Dir: "/docker/c", State: "canceled"}})
	if len(s.failedBackups()) != 0 {
		t.Error("the failure stays after a backup that worked")
	}
	runs := s.backupRuns()
	states := []string{}
	for _, r := range runs {
		states = append(states, r.State)
	}
	if !slices.Equal(states, []string{"canceled", "done", "done", "failed"}) || runs[3].Failed[0].Name != "b" || runs[0].At != 4 {
		t.Errorf("runs = %+v", runs)
	}
	for range backupLogMax {
		s.logRun("backup", time.Unix(9, 0), []backupItem{a})
	}
	if n := len(s.backupRuns()); n != backupLogMax {
		t.Errorf("%d runs are kept", n)
	}
}

package api

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
)

func TestBackupRoundTrip(t *testing.T) {
	root := t.TempDir()
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Server{store: store, compose: &compose.Manager{Roots: []string{root}}, tasks: newTaskManager()}

	proj := filepath.Join(root, "kuma")
	_ = os.MkdirAll(proj, 0o755)
	_ = os.WriteFile(filepath.Join(proj, "docker-compose.yml"), []byte("services: {}\n"), 0o644)
	_ = os.WriteFile(filepath.Join(proj, ".env"), []byte("PASSWORD=x\n"), 0o644)
	_ = os.WriteFile(filepath.Join(store.DataDir, "wallpapers", "w.jpg"), []byte("jpg"), 0o644)
	if _, err := store.DB.Exec(`INSERT INTO apps(name, url) VALUES('Kuma', 'http://x')`); err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	s.handleBackupDownload(rec, httptest.NewRequest("GET", "/api/backup", nil))
	if rec.Code != 200 || !strings.Contains(rec.Header().Get("Content-Disposition"), ".zip") {
		t.Fatalf("download: %d %s", rec.Code, rec.Body.String())
	}

	// Lose everything, then restore from the zip.
	_ = os.RemoveAll(proj)
	_ = os.Remove(filepath.Join(store.DataDir, "wallpapers", "w.jpg"))
	_, _ = store.DB.Exec(`DELETE FROM apps`)
	if err := os.WriteFile(s.pendingBackupPath(), rec.Body.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
	res := httptest.NewRecorder()
	s.handleBackupRestore(res, httptest.NewRequest("POST", "/api/backup/restore", strings.NewReader(`{"home":true,"projects":[0]}`)))
	if res.Code != 200 || strings.Contains(res.Body.String(), `"failed":[`) {
		t.Fatalf("restore: %d %s", res.Code, res.Body.String())
	}

	if b, _ := os.ReadFile(filepath.Join(proj, "docker-compose.yml")); string(b) != "services: {}\n" {
		t.Errorf("compose file = %q", b)
	}
	if b, _ := os.ReadFile(filepath.Join(proj, ".env")); string(b) != "PASSWORD=x\n" {
		t.Errorf(".env = %q", b)
	}
	if _, err := os.Stat(filepath.Join(store.DataDir, "wallpapers", "w.jpg")); err != nil {
		t.Error("wallpaper not restored")
	}
	var n int
	_ = store.DB.QueryRow(`SELECT COUNT(*) FROM apps WHERE name = 'Kuma'`).Scan(&n)
	if n != 1 {
		t.Errorf("apps restored = %d", n)
	}
}

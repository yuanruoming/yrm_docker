package db

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestHomeExportImport(t *testing.T) {
	src, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	mustExec := func(s *Store, q string, args ...any) {
		t.Helper()
		if _, err := s.DB.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	mustExec(src, `INSERT INTO categories(id, name) VALUES(7, 'Media')`)
	mustExec(src, `INSERT INTO apps(name, url, category_id, pinned) VALUES('Kuma', 'http://x:3001', 7, 1)`)
	mustExec(src, `UPDATE settings SET value = 'My Home' WHERE key = 'site_title'`)
	mustExec(src, `INSERT INTO settings(key, value) VALUES('admin_username', 'alice'), ('backup_dir', '/data/backup')`)

	home, err := src.ExportHome()
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := home.Settings["admin_username"]; ok {
		t.Error("account settings must not be exported")
	}
	if _, ok := home.Settings["backup_dir"]; ok {
		t.Error("the backup folder of this server must not be exported")
	}
	if public, err := src.GetPublicSettings(); err != nil || public["backup_dir"] != "" {
		t.Errorf("backup folder in the public settings: %v", err)
	}

	// Through JSON, as in a real backup file.
	b, _ := json.Marshal(home)
	var back HomeData
	dec := json.NewDecoder(bytes.NewReader(b))
	dec.UseNumber()
	if err := dec.Decode(&back); err != nil {
		t.Fatal(err)
	}

	dst, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer dst.Close()
	mustExec(dst, `INSERT INTO apps(name, url) VALUES('Old', 'http://old')`)
	mustExec(dst, `INSERT INTO settings(key, value) VALUES('admin_username', 'bob')`)
	if err := dst.ImportHome(back); err != nil {
		t.Fatal(err)
	}

	var name, url string
	var cat, pinned int
	if err := dst.DB.QueryRow(`SELECT name, url, category_id, pinned FROM apps`).Scan(&name, &url, &cat, &pinned); err != nil {
		t.Fatal(err)
	}
	if name != "Kuma" || url != "http://x:3001" || cat != 7 || pinned != 1 {
		t.Errorf("app = %s %s %d %d", name, url, cat, pinned)
	}
	var n int
	_ = dst.DB.QueryRow(`SELECT COUNT(*) FROM apps`).Scan(&n)
	if n != 1 {
		t.Errorf("apps = %d, want 1 (old ones replaced)", n)
	}
	var title, user string
	_ = dst.DB.QueryRow(`SELECT value FROM settings WHERE key = 'site_title'`).Scan(&title)
	_ = dst.DB.QueryRow(`SELECT value FROM settings WHERE key = 'admin_username'`).Scan(&user)
	if title != "My Home" || user != "bob" {
		t.Errorf("title = %q, admin = %q", title, user)
	}
}

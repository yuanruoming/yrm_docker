package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/crypto/bcrypt"
	_ "modernc.org/sqlite"
)

// Store wraps the SQLite database connection and data directory path.
type Store struct {
	DB      *sql.DB
	DataDir string
}

// Open initializes directories, opens SQLite with WAL mode, and runs schema migrations.
func Open(dataDir string) (*Store, error) {
	for _, sub := range []string{"", "wallpapers", "icons"} {
		if err := os.MkdirAll(filepath.Join(dataDir, sub), 0o755); err != nil {
			return nil, fmt.Errorf("create data dir: %w", err)
		}
	}

	dbPath := filepath.Join(dataDir, "home.db")
	dsn := fmt.Sprintf("file:%s?_pragma=journal_mode(WAL)&_pragma=foreign_keys(1)&_pragma=busy_timeout(5000)", dbPath)
	sqlDB, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	sqlDB.SetMaxOpenConns(1)

	store := &Store{DB: sqlDB, DataDir: dataDir}
	if err := store.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	if err := store.seedDefaults(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return store, nil
}

// Close closes the underlying database connection.
func (s *Store) Close() error {
	return s.DB.Close()
}

func (s *Store) migrate() error {
	schema := `
CREATE TABLE IF NOT EXISTS categories (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	name TEXT NOT NULL,
	icon TEXT NOT NULL DEFAULT '📁',
	sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS apps (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	category_id INTEGER NULL REFERENCES categories(id) ON DELETE SET NULL,
	name TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	url TEXT NOT NULL,
	icon TEXT NOT NULL DEFAULT '🌐',
	pinned INTEGER NOT NULL DEFAULT 0,
	docker_container TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0,
	open_new_tab INTEGER NOT NULL DEFAULT 1,
	created_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP,
	updated_at TEXT NOT NULL DEFAULT CURRENT_TIMESTAMP
);

CREATE TABLE IF NOT EXISTS settings (
	key TEXT PRIMARY KEY,
	value TEXT NOT NULL DEFAULT ''
);

CREATE TABLE IF NOT EXISTS sessions (
	token TEXT PRIMARY KEY,
	csrf_token TEXT NOT NULL,
	expires_at INTEGER NOT NULL,
	created_at INTEGER NOT NULL,
	last_seen_at INTEGER NOT NULL
);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}

func (s *Store) seedDefaults() error {
	defaults := map[string]string{
		"site_title":      "YRM Home",
		"wallpaper_url":   "",
		"wallpaper_pos_x": "50",
		"wallpaper_pos_y": "50",
		"wallpaper_scale": "1",
		"wallpaper_blur":       "0",
		"wallpaper_dim":        "0.2",
		"wallpaper_mode":       "static",
		"wallpaper_interval":   "10",
		"wallpaper_playlist":   "[]",
		"avatar_url":           "",
		"avatar_pos_x":         "50",
		"avatar_pos_y":         "50",
		"avatar_scale":         "1",
		"docker_host":          "unix:///var/run/docker.sock",
		"default_compose_root": "/docker",
	}
	for k, v := range defaults {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return fmt.Errorf("seed setting %s: %w", k, err)
		}
	}

	var existingHash string
	err := s.DB.QueryRow(`SELECT value FROM settings WHERE key = 'admin_password_hash'`).Scan(&existingHash)
	if err == sql.ErrNoRows || existingHash == "" {
		initialPass := os.Getenv("ADMIN_PASSWORD")
		if initialPass == "" {
			initialPass = "admin"
		}
		hash, err := bcrypt.GenerateFromPassword([]byte(initialPass), bcrypt.DefaultCost)
		if err != nil {
			return fmt.Errorf("hash initial password: %w", err)
		}
		if _, err := s.DB.Exec(
			`INSERT INTO settings(key, value) VALUES('admin_password_hash', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
			string(hash),
		); err != nil {
			return fmt.Errorf("seed admin password: %w", err)
		}
	} else if err != nil {
		return fmt.Errorf("check admin password: %w", err)
	}

	return nil
}

// GetPublicSettings returns all settings except sensitive keys.
func (s *Store) GetPublicSettings() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings WHERE key != 'admin_password_hash'`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make(map[string]string)
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[k] = v
	}
	return out, rows.Err()
}

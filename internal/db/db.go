package db

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"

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

	dbPath := filepath.Join(dataDir, "yrm_docker.db")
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
	open_new_tab INTEGER NOT NULL DEFAULT 1, -- unused, v1.2 and older read it
	built_in_window INTEGER NOT NULL DEFAULT 0,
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
	last_seen_at INTEGER NOT NULL,
	remember INTEGER NOT NULL DEFAULT 1
);

-- Result of the last update check per image reference (e.g. nginx:latest);
-- local_id is the local image the tag pointed to when it was checked.
CREATE TABLE IF NOT EXISTS image_updates (
	ref TEXT PRIMARY KEY,
	remote_digest TEXT NOT NULL DEFAULT '',
	checked_at INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT '',
	local_id TEXT NOT NULL DEFAULT ''
);

-- Containers that were stopped on purpose, so their exit code is not a crash.
CREATE TABLE IF NOT EXISTS stopped_containers (
	id TEXT PRIMARY KEY
);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	// Added after v1.2: CREATE TABLE IF NOT EXISTS leaves an existing table as it is.
	var n int
	if err := s.DB.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('apps') WHERE name = 'built_in_window'`).Scan(&n); err != nil {
		return fmt.Errorf("migrate apps: %w", err)
	}
	if n == 0 {
		if _, err := s.DB.Exec(`ALTER TABLE apps ADD COLUMN built_in_window INTEGER NOT NULL DEFAULT 0`); err != nil {
			return fmt.Errorf("migrate apps: %w", err)
		}
	}
	return nil
}

func (s *Store) seedDefaults() error {
	defaults := map[string]string{
		"site_title":         "YRM Docker",
		"wallpaper_url":      "",
		"wallpaper_mode":     "static",
		"wallpaper_interval": "10",
		"wallpaper_playlist": "[]",
		"wallpaper_frames":   "{}",
	}
	for k, v := range defaults {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return fmt.Errorf("seed setting %s: %w", k, err)
		}
	}
	return nil
}

// GetPublicSettings returns all settings except the account (admin_*), notification
// (notify_*, holds the bot token) and backup (backup_*, of this server only) keys.
func (s *Store) GetPublicSettings() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings WHERE key NOT LIKE 'admin\_%' ESCAPE '\' AND key NOT LIKE 'notify\_%' ESCAPE '\' AND key NOT LIKE 'backup\_%' ESCAPE '\'`)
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

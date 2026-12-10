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

	dbPath := filepath.Join(dataDir, dbFile)
	if err := renameLegacyDB(dataDir); err != nil {
		return nil, err
	}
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
	last_seen_at INTEGER NOT NULL,
	remember INTEGER NOT NULL DEFAULT 1
);

-- Result of the last manual "Check for Updates" per image reference (e.g. nginx:latest).
CREATE TABLE IF NOT EXISTS image_updates (
	ref TEXT PRIMARY KEY,
	remote_digest TEXT NOT NULL DEFAULT '',
	checked_at INTEGER NOT NULL DEFAULT 0,
	error TEXT NOT NULL DEFAULT ''
);
`
	if _, err := s.DB.Exec(schema); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}

	// image_updates remembers which local image a check was about.
	if !s.hasColumn("image_updates", "local_id") {
		if _, err := s.DB.Exec(`ALTER TABLE image_updates ADD COLUMN local_id TEXT NOT NULL DEFAULT ''`); err != nil {
			return fmt.Errorf("migrate image_updates.local_id: %w", err)
		}
	}

	// sessions.remember: whether "Remember me" was ticked (sessions without it count as remembered).
	if !s.hasColumn("sessions", "remember") {
		if _, err := s.DB.Exec(`ALTER TABLE sessions ADD COLUMN remember INTEGER NOT NULL DEFAULT 1`); err != nil {
			return fmt.Errorf("migrate sessions.remember: %w", err)
		}
	}

	// Session tokens are stored as SHA-256 hashes. A database without this marker may
	// hold plaintext tokens, so its sessions are dropped once (everyone signs in again).
	var hashed string
	_ = s.DB.QueryRow(`SELECT value FROM settings WHERE key = 'admin_sessions_hashed'`).Scan(&hashed)
	if hashed != "1" {
		if _, err := s.DB.Exec(`DELETE FROM sessions`); err != nil {
			return fmt.Errorf("migrate sessions: %w", err)
		}
		if _, err := s.DB.Exec(`INSERT OR REPLACE INTO settings(key, value) VALUES('admin_sessions_hashed', '1')`); err != nil {
			return fmt.Errorf("migrate sessions: %w", err)
		}
	}
	return nil
}

func (s *Store) hasColumn(table, column string) bool {
	rows, err := s.DB.Query(`SELECT name FROM pragma_table_info(?)`, table)
	if err != nil {
		return false
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if rows.Scan(&name) == nil && name == column {
			return true
		}
	}
	return false
}

func (s *Store) seedDefaults() error {
	defaults := map[string]string{
		"site_title":           "YRM Docker",
		"wallpaper_url":        "",
		"wallpaper_pos_x":      "50",
		"wallpaper_pos_y":      "50",
		"wallpaper_scale":      "1",
		"wallpaper_blur":       "0",
		"wallpaper_dim":        "0.2",
		"wallpaper_mode":       "static",
		"wallpaper_interval":   "10",
		"wallpaper_playlist":   "[]",
		"wallpaper_frames":     "{}",
		"docker_host":          "unix:///var/run/docker.sock",
		"default_compose_root": "/docker",
	}
	for k, v := range defaults {
		if _, err := s.DB.Exec(`INSERT OR IGNORE INTO settings(key, value) VALUES(?, ?)`, k, v); err != nil {
			return fmt.Errorf("seed setting %s: %w", k, err)
		}
	}
	// The app was called YRM Home before; a title nobody changed follows the new name.
	if _, err := s.DB.Exec(`UPDATE settings SET value = 'YRM Docker' WHERE key = 'site_title' AND value = 'YRM Home'`); err != nil {
		return fmt.Errorf("rename site_title: %w", err)
	}
	return nil
}

const (
	dbFile       = "yrm_docker.db"
	legacyDBFile = "home.db" // name used while the app was called yrm_home
)

// renameLegacyDB moves home.db (and its WAL / shared-memory files) to the current
// name, once, so an existing install keeps its data. The main file goes last: if
// anything fails midway, the next start simply tries again.
func renameLegacyDB(dataDir string) error {
	newPath := filepath.Join(dataDir, dbFile)
	oldPath := filepath.Join(dataDir, legacyDBFile)
	if _, err := os.Stat(newPath); err == nil {
		return nil
	}
	if _, err := os.Stat(oldPath); err != nil {
		return nil
	}
	for _, suffix := range []string{"-wal", "-shm", ""} {
		if _, err := os.Stat(oldPath + suffix); err != nil {
			continue
		}
		if err := os.Rename(oldPath+suffix, newPath+suffix); err != nil {
			return fmt.Errorf("rename %s: %w", legacyDBFile+suffix, err)
		}
	}
	return nil
}

// GetPublicSettings returns all settings except the account (admin_*) and
// notification (notify_*, holds the bot token) keys.
func (s *Store) GetPublicSettings() (map[string]string, error) {
	rows, err := s.DB.Query(`SELECT key, value FROM settings WHERE key NOT LIKE 'admin\_%' ESCAPE '\' AND key NOT LIKE 'notify\_%' ESCAPE '\'`)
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

package db

import (
	"database/sql"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

// Category represents an app group in Launchpad.
type Category struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Icon      string `json:"icon"`
	SortOrder int    `json:"sortOrder"`
}

// App represents a launcher item on the Dock / Launchpad.
type App struct {
	ID              int64  `json:"id"`
	CategoryID      *int64 `json:"categoryId"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	URL             string `json:"url"`
	Icon            string `json:"icon"`
	Pinned          bool   `json:"pinned"`
	DockerContainer string `json:"dockerContainer"`
	SortOrder       int    `json:"sortOrder"`     // place in the Dock, 0 when not pinned
	BuiltInWindow   bool   `json:"builtInWindow"` // in a window of the panel instead of a new tab
}

// SetSetting upserts a setting key/value pair.
func (s *Store) SetSetting(key, value string) error {
	_, err := s.DB.Exec(
		`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		key, value,
	)
	return err
}

// GetSetting returns one setting ("" when it is not set).
func (s *Store) GetSetting(key string) string {
	var v string
	_ = s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, key).Scan(&v)
	return v
}

// ListCategories returns all categories ordered by sort_order, id.
func (s *Store) ListCategories() ([]Category, error) {
	rows, err := s.DB.Query(`SELECT id, name, icon, sort_order FROM categories ORDER BY sort_order, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]Category, 0)
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Icon, &c.SortOrder); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// CreateCategory inserts a new category.
func (s *Store) CreateCategory(c Category) (Category, error) {
	if c.Icon == "" {
		c.Icon = "📁"
	}
	res, err := s.DB.Exec(`INSERT INTO categories(name, icon, sort_order) VALUES(?, ?, ?)`, c.Name, c.Icon, c.SortOrder)
	if err != nil {
		return c, err
	}
	c.ID, _ = res.LastInsertId()
	return c, nil
}

// UpdateCategory updates an existing category.
func (s *Store) UpdateCategory(c Category) error {
	_, err := s.DB.Exec(`UPDATE categories SET name = ?, icon = ?, sort_order = ? WHERE id = ?`, c.Name, c.Icon, c.SortOrder, c.ID)
	return err
}

// DeleteCategory removes a category (apps become uncategorized).
func (s *Store) DeleteCategory(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM categories WHERE id = ?`, id)
	return err
}

// ListApps returns all apps ordered by pinned DESC, sort_order, id.
func (s *Store) ListApps() ([]App, error) {
	rows, err := s.DB.Query(`
		SELECT id, category_id, name, description, url, icon, pinned, docker_container, sort_order, built_in_window
		FROM apps
		ORDER BY pinned DESC, sort_order, id
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]App, 0)
	for rows.Next() {
		var a App
		var catID sql.NullInt64
		var pinnedInt, windowInt int
		if err := rows.Scan(&a.ID, &catID, &a.Name, &a.Description, &a.URL, &a.Icon, &pinnedInt, &a.DockerContainer, &a.SortOrder, &windowInt); err != nil {
			return nil, err
		}
		if catID.Valid {
			v := catID.Int64
			a.CategoryID = &v
		}
		a.Pinned = pinnedInt != 0
		a.BuiltInWindow = windowInt != 0
		out = append(out, a)
	}
	return out, rows.Err()
}

// A newly pinned app goes to the end of the Dock, a pinned one stays where it is.
// Parameter: the new pinned.
const dockPlace = `CASE WHEN NOT ? THEN 0 WHEN pinned THEN sort_order
	ELSE (SELECT COALESCE(MAX(sort_order), 0) + 1 FROM apps WHERE pinned) END`

// CreateApp inserts a new app; a pinned one goes to the end of the Dock.
func (s *Store) CreateApp(a App) (App, error) {
	if a.Icon == "" {
		a.Icon = "🌐"
	}
	a.SortOrder = 0
	if a.Pinned {
		if err := s.DB.QueryRow(`SELECT COALESCE(MAX(sort_order), 0) + 1 FROM apps WHERE pinned`).Scan(&a.SortOrder); err != nil {
			return a, err
		}
	}
	res, err := s.DB.Exec(`
		INSERT INTO apps(category_id, name, description, url, icon, pinned, docker_container, sort_order, built_in_window)
		VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		a.CategoryID, a.Name, a.Description, a.URL, a.Icon, boolToInt(a.Pinned), a.DockerContainer, a.SortOrder, boolToInt(a.BuiltInWindow),
	)
	if err != nil {
		return a, err
	}
	a.ID, _ = res.LastInsertId()
	return a, nil
}

// UpdateApp updates an existing app. Its place in the Dock is not taken from a.
func (s *Store) UpdateApp(a App) error {
	_, err := s.DB.Exec(`
		UPDATE apps
		SET category_id = ?, name = ?, description = ?, url = ?, icon = ?, sort_order = `+dockPlace+`, pinned = ?, docker_container = ?, built_in_window = ?, updated_at = CURRENT_TIMESTAMP
		WHERE id = ?`,
		a.CategoryID, a.Name, a.Description, a.URL, a.Icon, boolToInt(a.Pinned), boolToInt(a.Pinned), a.DockerContainer, boolToInt(a.BuiltInWindow), a.ID,
	)
	return err
}

// SetAppPinned toggles whether an app is pinned to the Dock.
func (s *Store) SetAppPinned(id int64, pinned bool) error {
	_, err := s.DB.Exec(`UPDATE apps SET sort_order = `+dockPlace+`, pinned = ?, updated_at = CURRENT_TIMESTAMP WHERE id = ?`,
		boolToInt(pinned), boolToInt(pinned), id)
	return err
}

// SetDockOrder puts the pinned apps in this order.
func (s *Store) SetDockOrder(ids []int64) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	for i, id := range ids {
		if _, err := tx.Exec(`UPDATE apps SET sort_order = ? WHERE id = ? AND pinned`, i+1, id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// DeleteApp removes an app.
func (s *Store) DeleteApp(id int64) error {
	_, err := s.DB.Exec(`DELETE FROM apps WHERE id = ?`, id)
	return err
}

// ListWallpapers returns filenames of uploaded wallpapers in data/wallpapers.
func (s *Store) ListWallpapers() ([]string, error) {
	dir := filepath.Join(s.DataDir, "wallpapers")
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	out := make([]string, 0)
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if IsWallpaper(e.Name()) {
			out = append(out, "/media/wallpapers/"+e.Name())
		}
	}
	sort.Strings(out)
	return out, nil
}

// IsWallpaper reports whether a file name has an extension used for wallpapers.
func IsWallpaper(name string) bool {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jpg", ".jpeg", ".png", ".webp", ".avif":
		return true
	}
	return false
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

// Notification settings (Settings › Notifications). Kept out of GetPublicSettings.
const (
	NotifyConfigKey      = "notify_config"       // JSON: bot token, chat ID, which events
	NotifyUpdatesSeenKey = "notify_updates_seen" // image updates already announced
)

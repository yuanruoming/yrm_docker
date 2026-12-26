package db

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"strings"
)

// HomeData is the home page part of a backup: settings, categories and apps.
// The account (admin_* settings) and sessions are never part of it.
type HomeData struct {
	Settings   map[string]string `json:"settings"`
	Categories []map[string]any  `json:"categories"`
	Apps       []map[string]any  `json:"apps"`
}

// Settings kept out of backups: the account, notifications (they hold the bot token),
// and machine-local state.
func backupSkipsSetting(key string) bool {
	return strings.HasPrefix(key, "admin_") || strings.HasPrefix(key, "notify_") || strings.HasPrefix(key, "backup_") || key == "server_address" || key == imageUpdatesCheckedKey
}

func (s *Store) ExportHome() (HomeData, error) {
	out := HomeData{Settings: map[string]string{}}
	rows, err := s.DB.Query(`SELECT key, value FROM settings`)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			rows.Close()
			return out, err
		}
		if !backupSkipsSetting(k) {
			out.Settings[k] = v
		}
	}
	rows.Close()
	if out.Categories, err = s.dumpTable("categories"); err != nil {
		return out, err
	}
	if out.Apps, err = s.dumpTable("apps"); err != nil {
		return out, err
	}
	return out, nil
}

func (s *Store) dumpTable(table string) ([]map[string]any, error) {
	rows, err := s.DB.Query(`SELECT * FROM ` + table + ` ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	out := []map[string]any{}
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := map[string]any{}
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return out, rows.Err()
}

func (s *Store) tableColumns(tx *sql.Tx, table string) (map[string]bool, error) {
	rows, err := tx.Query(`PRAGMA table_info(` + table + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols := map[string]bool{}
	for rows.Next() {
		var cid, notnull, pk int
		var name, typ string
		var def any
		if err := rows.Scan(&cid, &name, &typ, &notnull, &def, &pk); err != nil {
			return nil, err
		}
		cols[name] = true
	}
	return cols, rows.Err()
}

// jsonValue turns a decoded JSON value into something SQLite can store.
func jsonValue(v any) any {
	if n, ok := v.(json.Number); ok {
		if i, err := n.Int64(); err == nil {
			return i
		}
		if f, err := n.Float64(); err == nil {
			return f
		}
		return n.String()
	}
	return v
}

func (s *Store) loadTable(tx *sql.Tx, table string, rows []map[string]any) error {
	cols, err := s.tableColumns(tx, table)
	if err != nil {
		return err
	}
	for _, row := range rows {
		var names []string
		var args []any
		for k, v := range row {
			if cols[k] { // a backup from another version may carry columns this table lacks
				names = append(names, k)
				args = append(args, jsonValue(v))
			}
		}
		if len(names) == 0 {
			continue
		}
		q := fmt.Sprintf(`INSERT INTO %s(%s) VALUES(%s)`, table, strings.Join(names, ", "),
			strings.TrimSuffix(strings.Repeat("?, ", len(names)), ", "))
		if _, err := tx.Exec(q, args...); err != nil {
			return fmt.Errorf("%s: %w", table, err)
		}
	}
	return nil
}

// ImportHome replaces categories and apps with the backup's and writes its settings.
// The account and sessions stay as they are.
func (s *Store) ImportHome(h HomeData) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM apps`); err != nil {
		return err
	}
	if _, err := tx.Exec(`DELETE FROM categories`); err != nil {
		return err
	}
	if err := s.loadTable(tx, "categories", h.Categories); err != nil {
		return err
	}
	if err := s.loadTable(tx, "apps", h.Apps); err != nil {
		return err
	}
	for k, v := range h.Settings {
		if backupSkipsSetting(k) {
			continue
		}
		if _, err := tx.Exec(`INSERT INTO settings(key, value) VALUES(?, ?) ON CONFLICT(key) DO UPDATE SET value = excluded.value`, k, v); err != nil {
			return err
		}
	}
	return tx.Commit()
}

package db

import (
	"strconv"
	"strings"
)

// ImageUpdate is what the registry said about one image reference at the last check.
// RemoteDigest is kept from an earlier successful check when the latest one failed.
type ImageUpdate struct {
	Ref          string
	RemoteDigest string
	CheckedAt    int64 // unix seconds of the last successful check of this ref
	Error        string
	LocalID      string // image ID the tag pointed to on this host when it was checked
}

const imageUpdatesCheckedKey = "image_updates_checked_at"

// ListImageUpdates returns all stored check results keyed by reference.
func (s *Store) ListImageUpdates() (map[string]ImageUpdate, error) {
	rows, err := s.DB.Query(`SELECT ref, remote_digest, checked_at, error, local_id FROM image_updates`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]ImageUpdate{}
	for rows.Next() {
		var u ImageUpdate
		if err := rows.Scan(&u.Ref, &u.RemoteDigest, &u.CheckedAt, &u.Error, &u.LocalID); err != nil {
			return nil, err
		}
		out[u.Ref] = u
	}
	return out, rows.Err()
}

// SaveImageUpdates replaces all check results (references no longer present are dropped).
func (s *Store) SaveImageUpdates(list []ImageUpdate) error {
	tx, err := s.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM image_updates`); err != nil {
		return err
	}
	for _, u := range list {
		if _, err := tx.Exec(`INSERT INTO image_updates(ref, remote_digest, checked_at, error, local_id) VALUES(?, ?, ?, ?, ?)`,
			u.Ref, u.RemoteDigest, u.CheckedAt, u.Error, u.LocalID); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// SaveImageUpdate stores the result for one reference and leaves the others.
func (s *Store) SaveImageUpdate(u ImageUpdate) error {
	_, err := s.DB.Exec(`INSERT OR REPLACE INTO image_updates(ref, remote_digest, checked_at, error, local_id) VALUES(?, ?, ?, ?, ?)`,
		u.Ref, u.RemoteDigest, u.CheckedAt, u.Error, u.LocalID)
	return err
}

// ImageUpdatesCheckedAt is the time of the last check that reached a registry (0 = never).
func (s *Store) ImageUpdatesCheckedAt() int64 {
	var v string
	_ = s.DB.QueryRow(`SELECT value FROM settings WHERE key = ?`, imageUpdatesCheckedKey).Scan(&v)
	n, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
	return n
}

// SetImageUpdatesCheckedAt records a successful check.
func (s *Store) SetImageUpdatesCheckedAt(ts int64) error {
	return s.SetSetting(imageUpdatesCheckedKey, strconv.FormatInt(ts, 10))
}

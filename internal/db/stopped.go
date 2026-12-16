package db

// StoppedContainers returns the IDs of containers that were stopped on purpose.
func (s *Store) StoppedContainers() ([]string, error) {
	rows, err := s.DB.Query(`SELECT id FROM stopped_containers`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// SetContainerStopped adds or removes one container ID.
func (s *Store) SetContainerStopped(id string, stopped bool) error {
	q := `DELETE FROM stopped_containers WHERE id = ?`
	if stopped {
		q = `INSERT OR IGNORE INTO stopped_containers(id) VALUES(?)`
	}
	_, err := s.DB.Exec(q, id)
	return err
}

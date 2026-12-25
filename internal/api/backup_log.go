package api

import (
	"encoding/json"
	"log"
	"time"
)

// How the last backups and imports ended, for Settings › Backup › Overview.

const (
	backupLogKey    = "backup_log"
	backupFailedKey = "backup_failed"
	backupLogMax    = 50
)

type backupFailure struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

type backupRun struct {
	At     int64           `json:"at"`
	Kind   string          `json:"kind"`  // backup | restore
	State  string          `json:"state"` // done | failed | canceled
	Names  []string        `json:"names"`
	Failed []backupFailure `json:"failed,omitempty"`
}

func (s *Server) loadBackupValue(key string, v any) {
	if raw := s.store.GetSetting(key); raw != "" {
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			log.Printf("[backup] %s: %v", key, err)
		}
	}
}

func (s *Server) saveBackupValue(key string, v any) {
	b, err := json.Marshal(v)
	if err == nil {
		err = s.store.SetSetting(key, string(b))
	}
	if err != nil {
		log.Printf("[backup] %s: %v", key, err)
	}
}

// backupRuns returns the last runs, newest first.
func (s *Server) backupRuns() []backupRun {
	runs := []backupRun{}
	s.loadBackupValue(backupLogKey, &runs)
	return runs
}

// failedBackups returns the projects whose last backup failed, by folder. A project stays
// in it until a backup of it works, whatever else is backed up meanwhile.
func (s *Server) failedBackups() map[string]backupFailure {
	failed := map[string]backupFailure{}
	s.loadBackupValue(backupFailedKey, &failed)
	return failed
}

// logRun records how a job has ended.
func (s *Server) logRun(kind string, at time.Time, items []backupItem) {
	run := backupRun{At: at.Unix(), Kind: kind, State: "done", Names: []string{}}
	failed := s.failedBackups()
	for _, it := range items {
		run.Names = append(run.Names, it.Name)
		switch it.State {
		case "failed":
			run.State = "failed"
			f := backupFailure{Name: it.Name, Error: it.Error}
			run.Failed = append(run.Failed, f)
			failed[it.Dir] = f
		case "done":
			delete(failed, it.Dir)
		default:
			if run.State == "done" {
				run.State = "canceled"
			}
		}
	}
	runs := append([]backupRun{run}, s.backupRuns()...)
	s.saveBackupValue(backupLogKey, runs[:min(len(runs), backupLogMax)])
	if kind == "backup" {
		s.saveBackupValue(backupFailedKey, failed)
	}
}

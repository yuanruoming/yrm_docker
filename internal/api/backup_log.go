package api

import (
	"encoding/json"
	"log"
	"slices"
	"strings"
	"time"

	"yrm_docker/internal/notify"
)

// How the last backups and imports ended, for Settings › Backup › Overview.

const (
	backupLogKey    = "backup_log"
	backupFailedKey = "backup_failed"
	backupJobKey    = "backup_job" // the job that is running, for a panel that is killed meanwhile
	backupLogMax    = 50
)

const (
	kindBackup   = "backup"
	kindSchedule = "schedule"
	kindRestore  = "restore"
)

type backupFailure struct {
	Name  string `json:"name"`
	Error string `json:"error"`
}

type backupRun struct {
	At     int64           `json:"at"`
	Kind   string          `json:"kind"`
	State  string          `json:"state"` // done | failed | canceled | skipped
	Names  []string        `json:"names"`
	Failed []backupFailure `json:"failed,omitempty"`
	Reason string          `json:"reason,omitempty"` // why it was skipped
}

func (s *Server) loadBackupValue(key string, v any) {
	if raw := s.store.GetSetting(key); raw != "" {
		if err := json.Unmarshal([]byte(raw), v); err != nil {
			log.Printf("[backup] %s: %v", key, err)
		}
	}
}

func (s *Server) saveBackupValue(key string, v any) error {
	b, err := json.Marshal(v)
	if err == nil {
		err = s.store.SetSetting(key, string(b))
	}
	if err != nil {
		log.Printf("[backup] %s: %v", key, err)
	}
	return err
}

// backupRuns returns the last runs, newest first.
func (s *Server) backupRuns() []backupRun {
	runs := []backupRun{}
	s.loadBackupValue(backupLogKey, &runs)
	return runs
}

func (s *Server) addRun(run backupRun) {
	s.backups.logLock.Lock()
	defer s.backups.logLock.Unlock()
	runs := append([]backupRun{run}, s.backupRuns()...)
	_ = s.saveBackupValue(backupLogKey, runs[:min(len(runs), backupLogMax)])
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
	s.addRun(run)
	if kind != kindRestore {
		_ = s.saveBackupValue(backupFailedKey, failed)
	}
	if cfg := s.notifier; cfg != nil && kind == kindSchedule && len(run.Failed) > 0 && cfg.config().Events.Backup {
		cfg.send(notify.Message{Title: "🔴 Scheduled backup failed", Detail: failureText(run.Failed)})
	}
}

// failureText names projects that failed for the same reason together.
func failureText(failed []backupFailure) string {
	var reasons, lines []string
	for _, f := range failed {
		if !slices.Contains(reasons, f.Error) {
			reasons = append(reasons, f.Error)
		}
	}
	for _, reason := range reasons {
		var names []string
		for _, f := range failed {
			if f.Error == reason {
				names = append(names, f.Name)
			}
		}
		lines = append(lines, strings.Join(names, ", ")+": "+reason)
	}
	return strings.Join(lines, "\n")
}

// backupJournal is kept in the database while a job runs.
type backupJournal struct {
	Kind  string       `json:"kind"`
	At    int64        `json:"at"`
	Items []backupItem `json:"items"`
}

func (s *Server) saveJournal(kind string, at time.Time, items []backupItem) {
	_ = s.saveBackupValue(backupJobKey, backupJournal{Kind: kind, At: at.Unix(), Items: items})
}

func (s *Server) clearJournal() {
	if err := s.store.SetSetting(backupJobKey, ""); err != nil {
		log.Printf("[backup] %v", err)
	}
}

// logInterrupted records a job that ended with the panel. It has to run before another
// job can start.
func (s *Server) logInterrupted() {
	var j backupJournal
	s.loadBackupValue(backupJobKey, &j)
	if len(j.Items) > 0 {
		for i := range j.Items {
			if it := &j.Items[i]; !slices.Contains([]string{"done", "failed", "canceled"}, it.State) {
				it.State, it.Error = "failed", "Interrupted by a restart of YRM Docker."
			}
		}
		s.logRun(j.Kind, time.Unix(j.At, 0), j.Items)
	}
	s.clearJournal()
}

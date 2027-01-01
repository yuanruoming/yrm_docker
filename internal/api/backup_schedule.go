package api

import (
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"

	"github.com/go-chi/chi/v5"

	"yrm_docker/internal/compose"
)

// Scheduled backups (Settings › Backup › Manage). Times are in the time zone of the
// container (TZ).

const (
	backupSchedulesKey = "backup_schedules"
	// A backup that is due while the panel restarts still runs. After more than this it is
	// skipped: a server that is turned on in the morning must not stop its projects then.
	scheduleGrace = time.Hour
	// How long it waits for another job to end.
	scheduleWait = 6 * time.Hour
)

var scheduleTimeRE = regexp.MustCompile(`^([01]\d|2[0-3]):[0-5]\d$`)

// scheduleProject is a choice, not a list of parts: a folder that is new since then is
// backed up too.
type scheduleProject struct {
	Dir   string   `json:"dir"`
	Name  string   `json:"name"`
	Data  bool     `json:"data"`
	Skip  []string `json:"skip"`  // parts of the project that were turned off
	Extra []string `json:"extra"` // places outside its folder that were turned on
}

type schedule struct {
	ID       string            `json:"id"`
	On       bool              `json:"on"`
	Days     []int             `json:"days"` // 0 is Sunday
	Time     string            `json:"time"` // 15:04
	Keep     int               `json:"keep"`
	Projects []scheduleProject `json:"projects"`
	Handled  int64             `json:"handled"` // up to when nothing is due any more
}

// chosen returns the IDs of the parts to back up. What was asked for and cannot be read now,
// or is not there any more, makes the backup fail instead of being left out.
func (p scheduleProject) chosen(parts []backupPart) []string {
	var ids []string
	if !p.Data {
		return ids
	}
	for _, part := range parts {
		if !part.Optional && !slices.Contains(p.Skip, part.ID) {
			ids = append(ids, part.ID)
		}
	}
	return append(ids, p.Extra...)
}

// slot returns when the schedule is due on the day that is off days from now's day.
func (c schedule) slot(now time.Time, off int) (time.Time, bool) {
	t, err := time.Parse("15:04", c.Time)
	if err != nil {
		return time.Time{}, false
	}
	at := time.Date(now.Year(), now.Month(), now.Day()+off, t.Hour(), t.Minute(), 0, 0, now.Location())
	return at, slices.Contains(c.Days, int(at.Weekday()))
}

// due returns the last time up to now at which the schedule had to run.
func (c schedule) due(now time.Time) time.Time {
	for off := 0; off >= -7; off-- {
		if at, ok := c.slot(now, off); ok && !at.After(now) {
			return at
		}
	}
	return time.Time{}
}

func (c schedule) next(now time.Time) time.Time {
	for off := 0; off <= 7; off++ {
		if at, ok := c.slot(now, off); ok && at.After(now) {
			return at
		}
	}
	return time.Time{}
}

func (s *Server) schedules() []schedule {
	// Before v1.6.0 there was one day, or every day.
	var saved []struct {
		schedule
		Every string `json:"every"`
		Day   int    `json:"day"`
	}
	s.loadBackupValue(backupSchedulesKey, &saved)
	list := []schedule{}
	for _, c := range saved {
		if len(c.Days) == 0 {
			c.Days = []int{0, 1, 2, 3, 4, 5, 6}
			if c.Every == "week" {
				c.Days = []int{c.Day}
			}
		}
		// Up to v1.6.5 the panel itself could be chosen.
		chosen := len(c.Projects)
		c.Projects = slices.DeleteFunc(c.Projects, func(p scheduleProject) bool { return s.holdsOwnData(p.Dir) })
		if chosen > 0 && len(c.Projects) == 0 {
			continue
		}
		list = append(list, c.schedule)
	}
	return list
}

func (s *Server) changeSchedules(f func([]schedule) ([]schedule, error)) error {
	s.backups.scheduleLock.Lock()
	defer s.backups.scheduleLock.Unlock()
	list, err := f(s.schedules())
	if err != nil {
		return err
	}
	return s.saveBackupValue(backupSchedulesKey, list)
}

func (s *Server) setHandled(id string, at time.Time) {
	_ = s.changeSchedules(func(list []schedule) ([]schedule, error) {
		for i := range list {
			if list[i].ID == id {
				list[i].Handled = at.Unix()
			}
		}
		return list, nil
	})
}

func (s *Server) runSchedules() {
	waiting := map[string]bool{}
	for {
		s.checkSchedules(time.Now(), waiting, s.startSchedule)
		time.Sleep(20 * time.Second)
	}
}

// checkSchedules starts what is due. While another job runs the schedule waits.
func (s *Server) checkSchedules(now time.Time, waiting map[string]bool, start func(schedule) error) {
	for _, c := range s.schedules() {
		if !c.On {
			delete(waiting, c.ID)
			continue
		}
		if c.Handled > now.Unix() { // the clock was wrong before
			s.setHandled(c.ID, now)
			continue
		}
		due := c.due(now)
		if due.Unix() <= c.Handled {
			continue
		}
		if !waiting[c.ID] && now.Sub(due) > scheduleGrace {
			s.setHandled(c.ID, due)
			s.addRun(backupRun{At: due.Unix(), Kind: kindSchedule, State: "skipped", Names: c.names(), Reason: "YRM Docker was not running"})
			continue
		}
		waiting[c.ID] = true
		if err := start(c); err != nil {
			if now.Sub(due) <= scheduleWait {
				continue
			}
			items := []backupItem{}
			for _, p := range c.Projects {
				items = append(items, backupItem{Name: p.Name, Dir: p.Dir, State: "failed", Error: err.Error()})
			}
			s.logRun(kindSchedule, due, items)
		}
		delete(waiting, c.ID)
		s.setHandled(c.ID, due)
	}
}

func (c schedule) names() []string {
	names := []string{}
	for _, p := range c.Projects {
		names = append(names, p.Name)
	}
	return names
}

// startSchedule returns an error when it has to be tried again later.
func (s *Server) startSchedule(c schedule) error {
	projects, err := s.compose.ScanProjects()
	if err != nil {
		return err
	}
	job, ctx := newBackupJob(kindSchedule)
	job.schedule, job.keep = c.ID, c.Keep
	for _, p := range c.Projects {
		// One that was deleted is left out. After an import it takes part again.
		if i := slices.IndexFunc(projects, func(o compose.Project) bool { return o.Dir == p.Dir }); i >= 0 {
			job.items = append(job.items, backupItem{Name: projects[i].Name, Dir: p.Dir, State: "waiting", pick: &p})
		}
	}
	if len(job.items) == 0 {
		job.cancel()
		s.addRun(backupRun{At: time.Now().Unix(), Kind: kindSchedule, State: "skipped", Names: c.names(), Reason: "None of the projects exists"})
		return nil
	}
	if err := s.beginJob(job); err != nil {
		job.cancel()
		return err
	}
	go s.runBackup(ctx, job, s.store.GetSetting(backupDirKey))
	return nil
}

// pruneScheduled deletes the oldest backups of a project that this schedule made. Manual
// ones, those of other schedules and renamed ones stay. So does made, the one just made,
// also when a wrong clock dates it before the others.
func (s *Server) pruneScheduled(dest, folder, project, id string, keep int, made string) {
	name := regexp.MustCompile(`^` + regexp.QuoteMeta(project) + `_\d{4}-\d\d-\d\d_\d{4}(-\d+)?\.tar\.gz$`)
	n := 1
	for _, b := range s.listBackups(dest) {
		if b.Path == made || b.schedule != id || filepath.Dir(b.Path) != folder || !name.MatchString(filepath.Base(b.Path)) {
			continue
		}
		if n++; n > keep {
			if err := os.Remove(b.Path); err != nil {
				log.Printf("[backup] old backup not deleted: %v", err)
			}
		}
	}
}

// ---- HTTP ----

func (s *Server) handleScheduleSave(w http.ResponseWriter, r *http.Request) {
	var c schedule
	if !decodeBody(w, r, &c) {
		return
	}
	slices.Sort(c.Days)
	c.Days = slices.Compact(c.Days)
	projects, err := s.compose.ScanProjects()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	err = s.changeSchedules(func(list []schedule) ([]schedule, error) {
		i := slices.IndexFunc(list, func(o schedule) bool { return o.ID == c.ID })
		if c.ID != "" && i < 0 {
			return nil, errors.New("This schedule was deleted.")
		}
		known := func(dir string) bool {
			return slices.ContainsFunc(projects, func(p compose.Project) bool { return p.Dir == dir }) ||
				i >= 0 && slices.ContainsFunc(list[i].Projects, func(p scheduleProject) bool { return p.Dir == dir })
		}
		switch {
		case len(c.Days) == 0 || slices.ContainsFunc(c.Days, func(d int) bool { return d < 0 || d > 6 }) || !scheduleTimeRE.MatchString(c.Time):
			return nil, errors.New("Choose a day and a time.")
		case c.Keep < 1 || c.Keep > 99:
			return nil, errors.New("Keep 1 to 99 backups.")
		case len(c.Projects) == 0 || slices.ContainsFunc(c.Projects, func(p scheduleProject) bool { return !known(p.Dir) }):
			return nil, errors.New("Choose projects that exist.")
		}
		if i < 0 {
			c.ID, c.Handled = fmt.Sprint(time.Now().UnixNano()), time.Now().Unix()
			return append(list, c), nil
		}
		// Only from now on: what a new time would have meant this morning does not matter.
		if o := list[i]; !o.On || !slices.Equal(o.Days, c.Days) || o.Time != c.Time {
			c.Handled = time.Now().Unix()
		} else {
			c.Handled = o.Handled
		}
		list[i] = c
		return list, nil
	})
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleScheduleDelete(w http.ResponseWriter, r *http.Request) {
	err := s.changeSchedules(func(list []schedule) ([]schedule, error) {
		return slices.DeleteFunc(list, func(c schedule) bool { return c.ID == chi.URLParam(r, "id") }), nil
	})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleScheduleRun(w http.ResponseWriter, r *http.Request) {
	list := s.schedules()
	i := slices.IndexFunc(list, func(c schedule) bool { return c.ID == chi.URLParam(r, "id") })
	if i < 0 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "This schedule was deleted."})
		return
	}
	if err := s.startSchedule(list[i]); err != nil {
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"job": s.backupStatus()})
}

package api

import (
	"bytes"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"

	"yrm_docker/internal/backup"
	"yrm_docker/internal/notify"
)

var everyDay = []int{0, 1, 2, 3, 4, 5, 6}

func TestScheduleTimes(t *testing.T) {
	at := func(day, hour, min int) time.Time { return time.Date(2026, 12, day, hour, min, 0, 0, time.Local) }
	daily := schedule{Days: everyDay, Time: "04:00"}
	weekly := schedule{Days: []int{0}, Time: "03:00"}
	some := schedule{Days: []int{1, 3, 5}, Time: "03:00"} // 2026-12-27 is a Sunday
	for _, c := range []struct {
		s              schedule
		now, due, next time.Time
	}{
		{daily, at(25, 3, 59), at(24, 4, 0), at(25, 4, 0)},
		{daily, at(25, 4, 0), at(25, 4, 0), at(26, 4, 0)},
		{daily, at(31, 12, 0), at(31, 4, 0), at(32, 4, 0)},
		{weekly, at(25, 12, 0), at(20, 3, 0), at(27, 3, 0)},
		{weekly, at(27, 2, 59), at(20, 3, 0), at(27, 3, 0)},
		{weekly, at(27, 3, 0), at(27, 3, 0), at(34, 3, 0)},
		{some, at(26, 12, 0), at(25, 3, 0), at(28, 3, 0)},
		{some, at(28, 3, 0), at(28, 3, 0), at(30, 3, 0)},
	} {
		if due, next := c.s.due(c.now), c.s.next(c.now); !due.Equal(c.due) || !next.Equal(c.next) {
			t.Errorf("%v at %v: due %v, next %v", c.s.Days, c.now, due, next)
		}
	}
}

func TestCheckSchedules(t *testing.T) {
	s, _, _, _ := backupServer(t)
	four := time.Date(2026, 12, 25, 4, 0, 0, 0, time.Local)
	set := func(handled time.Time) {
		_ = s.saveBackupValue(backupSchedulesKey, []schedule{{ID: "1", On: true, Days: everyDay, Time: "04:00", Keep: 1, Handled: handled.Unix(), Projects: []scheduleProject{{Dir: "/docker/a", Name: "a"}}}})
	}
	started, busy := 0, false
	waiting := map[string]bool{}
	check := func(now time.Time) {
		s.checkSchedules(now, waiting, func(schedule) error {
			if busy {
				return errors.New("busy")
			}
			started++
			return nil
		})
	}
	expect := func(step string, n, runs int) {
		t.Helper()
		if got := len(s.backupRuns()); started != n || got != runs {
			t.Fatalf("%s: started %d, recorded %d", step, started, got)
		}
	}
	set(four.Add(-24 * time.Hour))
	check(four.Add(-time.Second))
	expect("too early", 0, 0)
	check(four.Add(time.Second))
	check(four.Add(30 * time.Second))
	expect("once a day", 1, 0)

	busy = true
	check(four.Add(24 * time.Hour))
	busy = false
	check(four.Add(27 * time.Hour))
	expect("waits for another job", 2, 0)

	check(four.Add(4*24*time.Hour + 5*time.Hour))
	check(four.Add(4*24*time.Hour + 6*time.Hour))
	expect("missed days are one entry", 2, 1)
	if r := s.backupRuns()[0]; r.State != "skipped" || r.Reason == "" || r.Names[0] != "a" {
		t.Errorf("%+v", r)
	}

	busy = true
	check(four.Add(5 * 24 * time.Hour))
	check(four.Add(5*24*time.Hour + 7*time.Hour))
	expect("does not wait forever", 2, 2)
	if s.failedBackups()["/docker/a"].Error != "busy" {
		t.Error("a backup that never ran is not a failure")
	}
	busy = false

	set(four.Add(1000 * time.Hour))
	check(four)
	check(four.Add(24 * time.Hour))
	expect("after a wrong clock", 3, 2)
}

func TestScheduleChoice(t *testing.T) {
	parts := []backupPart{{ID: "folder:data"}, {ID: "folder:cache"}, {ID: "volume:unread", Problem: "x"}, {ID: "mount:/m", Optional: true}, {ID: "mount:/n", Optional: true, Problem: "x"}, {ID: "mount:/o", Optional: true}}
	p := scheduleProject{Data: true, Skip: []string{"folder:cache"}, Extra: []string{"mount:/m", "mount:/n", "mount:/gone"}}
	if got := p.chosen(parts); !slices.Equal(got, []string{"folder:data", "volume:unread", "mount:/m", "mount:/n", "mount:/gone"}) {
		t.Errorf("%v", got)
	}
	p.Data = false
	if got := p.chosen(parts); len(got) != 0 {
		t.Errorf("%v", got)
	}
}

func TestPruneScheduled(t *testing.T) {
	s, _, data, _ := backupServer(t)
	save := func(rel, id string, created int64) {
		var b bytes.Buffer
		w, err := backup.NewWriter(&b, backup.Manifest{App: backup.App, Format: 1, Created: created, Project: "web", Dir: "/docker/web", Schedule: id})
		if err = errors.Join(err, w.Close(), os.MkdirAll(filepath.Dir(filepath.Join(data, rel)), 0o755), os.WriteFile(filepath.Join(data, rel), b.Bytes(), 0o600)); err != nil {
			t.Fatal(err)
		}
	}
	for i := 1; i <= 4; i++ {
		save(fmt.Sprintf("web/web_2026-12-0%d_0400.tar.gz", i), "1", int64(i))
	}
	stay := []string{"web/web_2026-12-01_0500.tar.gz", "web/web_2026-12-01_0600.tar.gz", "web/keep this.tar.gz", "other/web_2026-12-01_0400.tar.gz"}
	for i, id := range []string{"", "2", "1", "1"} {
		save(stay[i], id, 0)
	}
	s.pruneScheduled(data, filepath.Join(data, "web"), "web", "1", 2, filepath.Join(data, "web", "web_2026-12-04_0400.tar.gz"))
	var left []string
	for _, b := range s.listBackups(data) {
		rel, _ := filepath.Rel(data, b.Path)
		left = append(left, filepath.ToSlash(rel))
	}
	want := append(stay, "web/web_2026-12-03_0400.tar.gz", "web/web_2026-12-04_0400.tar.gz")
	slices.Sort(left)
	slices.Sort(want)
	if !slices.Equal(left, want) {
		t.Errorf("left %v", left)
	}
}

func TestScheduleSave(t *testing.T) {
	s, stacks, _, _ := backupServer(t)
	web := filepath.Join(stacks, "web")
	if err := os.WriteFile(filepath.Join(web, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	save := func(body string) int {
		rec := httptest.NewRecorder()
		s.handleScheduleSave(rec, httptest.NewRequest("PUT", "/", strings.NewReader(body)))
		return rec.Code
	}
	body := func(id, clock string, keep int, dir string) string {
		return fmt.Sprintf(`{"id":%q,"on":true,"days":[5,1,1],"time":%q,"keep":%d,"projects":[{"dir":%q,"name":"web","data":true}]}`, id, clock, keep, dir)
	}
	for _, b := range []string{strings.Replace(body("", "04:00", 7, web), "[5,1,1]", "[]", 1), strings.Replace(body("", "04:00", 7, web), "5", "7", 1), body("", "24:00", 7, web), body("", "4:00", 7, web), body("", "04:00", 0, web), body("", "04:00", 7, "/etc"), body("9", "04:00", 7, web)} {
		if code := save(b); code != http.StatusBadRequest {
			t.Errorf("%s: %d", b, code)
		}
	}
	if code := save(body("", "04:00", 7, web)); code != http.StatusOK || len(s.schedules()) != 1 {
		t.Fatalf("%d %+v", code, s.schedules())
	}
	c := s.schedules()[0]
	if !slices.Equal(c.Days, []int{1, 5}) {
		t.Errorf("%v", c.Days)
	}
	if c.ID == "" || time.Now().Unix()-c.Handled > 5 {
		t.Errorf("a new schedule is due at once: %+v", c)
	}
	s.setHandled(c.ID, time.Unix(5, 0))
	_ = save(body(c.ID, "04:00", 3, web))
	if got := s.schedules()[0]; got.Keep != 3 || got.Handled != 5 {
		t.Errorf("%+v", got)
	}
	_ = save(body(c.ID, "05:00", 3, web))
	if got := s.schedules()[0]; got.Handled == 5 {
		t.Error("a new time counts for the past")
	}
}

func TestOldSchedules(t *testing.T) {
	s, _, _, _ := backupServer(t)
	_ = s.store.SetSetting(backupSchedulesKey, `[{"id":"1","on":true,"every":"week","day":3,"time":"02:00","keep":7},{"id":"2","every":"day","day":0,"time":"04:00","keep":1}]`)
	got := s.schedules()
	if len(got) != 2 || !slices.Equal(got[0].Days, []int{3}) || got[0].Time != "02:00" || !got[0].On || !slices.Equal(got[1].Days, everyDay) {
		t.Errorf("%+v", got)
	}
}

func TestInterruptedJob(t *testing.T) {
	s, _, _, _ := backupServer(t)
	s.saveJournal(kindSchedule, time.Unix(7, 0), []backupItem{{Name: "a", Dir: "/a", State: "done"}, {Name: "b", Dir: "/b", State: "packing"}, {Name: "c", Dir: "/c", State: "waiting"}})

	snapshot := filepath.Join(t.TempDir(), "copy.db")
	if _, err := s.store.DB.Exec(`VACUUM INTO ?`, snapshot); err != nil {
		t.Fatal(err)
	}
	if err := forgetJob(t.Context(), snapshot); err != nil {
		t.Fatal(err)
	}
	db, _ := sql.Open("sqlite", snapshot)
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM settings WHERE key = ?`, backupJobKey).Scan(&n); err != nil || n != 0 {
		t.Errorf("the copy knows about the job: %d %v", n, err)
	}

	s.logInterrupted()
	s.logInterrupted()
	runs := s.backupRuns()
	if len(runs) != 1 || runs[0].At != 7 || len(runs[0].Failed) != 2 || len(s.failedBackups()) != 2 {
		t.Errorf("%+v", runs)
	}
	if got := failureText(append(runs[0].Failed, backupFailure{"d", "x"})); got != "b, c: Interrupted by a restart of YRM Docker.\nd: x" {
		t.Error(got)
	}
}

func TestMissingFolderSendsMessage(t *testing.T) {
	s, stacks, data, _ := backupServer(t)
	s.tasks = newTaskManager()
	web := filepath.Join(stacks, "web")
	if err := os.WriteFile(filepath.Join(web, "compose.yaml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	sent := make(chan string, 5)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent <- string(b)
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	defer srv.Close()
	old := notify.TelegramAPI
	notify.TelegramAPI = srv.URL
	defer func() { notify.TelegramAPI = old }()
	s.notifier = newNotifier(s)
	cfg := s.notifier.config()
	cfg.Token, cfg.ChatID = "1:x", "1"
	s.notifier.setConfig(cfg)
	_ = s.store.SetSetting(backupDirKey, filepath.Join(data, "gone"))
	_ = s.saveBackupValue(backupSchedulesKey, []schedule{{ID: "1", Keep: 1, Projects: []scheduleProject{{Dir: web, Name: "web", Data: true}}}})

	r := chi.NewRouter()
	r.Post("/{id}/run", s.handleScheduleRun)
	rec := httptest.NewRecorder()
	r.ServeHTTP(rec, httptest.NewRequest("POST", "/1/run", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("%d %s", rec.Code, rec.Body)
	}
	select {
	case m := <-sent:
		if !strings.Contains(m, "Scheduled backup failed") || !strings.Contains(m, "folder unavailable") {
			t.Error(m)
		}
	case <-time.After(10 * time.Second):
		t.Fatal("no message")
	}
	for running := true; running; time.Sleep(10 * time.Millisecond) {
		s.backups.job.mu.Lock()
		running = s.backups.job.running
		s.backups.job.mu.Unlock()
	}
}

// The clock was wrong once: whatever the dates say, the backup just made is the newest.
func TestPruneKeepsTheNewOne(t *testing.T) {
	s, _, data, _ := backupServer(t)
	folder := filepath.Join(data, "web")
	save := func(name string, created int64) string {
		var b bytes.Buffer
		w, err := backup.NewWriter(&b, backup.Manifest{App: backup.App, Format: 1, Created: created, Project: "web", Dir: "/docker/web", Schedule: "1"})
		path := filepath.Join(folder, name)
		if err = errors.Join(err, w.Close(), os.MkdirAll(folder, 0o755), os.WriteFile(path, b.Bytes(), 0o600)); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for _, c := range []struct {
		keep int
		want []string
	}{
		{3, []string{"web_2026-12-02_0400.tar.gz", "web_2026-12-03_0400.tar.gz", "web_2031-01-01_0400.tar.gz"}},
		{1, []string{"web_2026-12-03_0400.tar.gz"}},
	} {
		save("web_2026-12-01_0400.tar.gz", 1)
		save("web_2026-12-02_0400.tar.gz", 2)
		save("web_2031-01-01_0400.tar.gz", 99)
		s.pruneScheduled(data, folder, "web", "1", c.keep, save("web_2026-12-03_0400.tar.gz", 3))
		var left []string
		for _, b := range s.listBackups(data) {
			left = append(left, filepath.Base(b.Path))
		}
		slices.Sort(left)
		if !slices.Equal(left, c.want) {
			t.Errorf("keep %d: left %v", c.keep, left)
		}
	}
}

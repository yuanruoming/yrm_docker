package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/go-chi/chi/v5"

	"yrm_docker/internal/docker"
)

type fakeContainer struct{ id, project, service, state string }

// fakeEngine answers like Docker for what a backup asks. compose is not there, so the
// containers are stopped and started one by one.
type fakeEngine struct {
	mu         sync.Mutex
	containers []fakeContainer
	volumes    map[string]string // name → project
	startError string
	onStop     func() // while the project is down
}

func (e *fakeEngine) change(f func()) {
	e.mu.Lock()
	defer e.mu.Unlock()
	f()
}

func (e *fakeEngine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	fail := func(status int, msg string) {
		w.WriteHeader(status)
		_ = json.NewEncoder(w).Encode(map[string]string{"message": msg})
	}
	p := r.URL.Path
	e.mu.Lock()
	defer e.mu.Unlock()
	switch {
	case p == "/containers/json":
		out := []map[string]any{}
		for _, c := range e.containers {
			out = append(out, map[string]any{"Id": c.id, "Names": []string{"/" + c.id}, "State": c.state,
				"Labels": map[string]string{"com.docker.compose.project": c.project, "com.docker.compose.service": c.service}})
		}
		_ = json.NewEncoder(w).Encode(out)
	case p == "/volumes":
		out := []map[string]any{}
		for n, project := range e.volumes {
			out = append(out, map[string]any{"Name": n, "Labels": map[string]string{"com.docker.compose.project": project}})
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"Volumes": out})
	case strings.HasSuffix(p, "/prune"):
		_ = json.NewEncoder(w).Encode(map[string]any{"SpaceReclaimed": 1})
	case strings.HasSuffix(p, "/stop"), strings.HasSuffix(p, "/start"):
		i := slices.IndexFunc(e.containers, func(c fakeContainer) bool { return c.id == strings.Split(p, "/")[2] })
		switch {
		case i < 0:
			fail(http.StatusNotFound, "No such container")
		case strings.HasSuffix(p, "/stop"):
			e.containers[i].state = "exited"
			if e.onStop != nil {
				e.mu.Unlock()
				e.onStop()
				e.mu.Lock()
			}
		case e.startError != "":
			fail(http.StatusInternalServerError, e.startError)
		default:
			e.containers[i].state = "running"
		}
	default:
		fail(http.StatusNotFound, "not found")
	}
}

func engineServer(t *testing.T) (s *Server, e *fakeEngine, web, dest string) {
	t.Helper()
	e = &fakeEngine{volumes: map[string]string{}, containers: []fakeContainer{{"c1", "web", "app", "running"}, {"c2", "other", "app", "exited"}}}
	srv := httptest.NewServer(e)
	t.Cleanup(srv.Close)
	t.Setenv("DOCKER_HOST", srv.URL)
	t.Setenv("PATH", t.TempDir()) // no compose
	s, stacks, data, _ := backupServer(t)
	s.docker, s.tasks = docker.NewClient(), newTaskManager()
	web, dest = filepath.Join(stacks, "web"), filepath.Join(data, "backup")
	if err := errors.Join(os.WriteFile(filepath.Join(web, "compose.yaml"), []byte("services: {}\n"), 0o644), os.WriteFile(filepath.Join(web, "data", "f"), []byte("x"), 0o644)); err != nil {
		t.Fatal(err)
	}
	_ = s.store.SetSetting(backupDirKey, dest)
	return s, e, web, dest
}

func (s *Server) backupWeb(web, dest string, during func(*backupJob)) backupItem {
	job, ctx := newBackupJob(kindBackup)
	job.items = []backupItem{{Name: "web", Dir: web, State: "waiting", parts: []string{"folder:data"}}}
	during(job)
	if err := s.beginJob(job); err != nil {
		return backupItem{State: err.Error()}
	}
	s.runBackup(ctx, job, dest)
	return job.items[0]
}

func TestProjectThatStaysDownIsReported(t *testing.T) {
	s, e, web, dest := engineServer(t)
	expect := func(what, state string, during func(*backupJob), texts ...string) {
		t.Helper()
		e.change(func() { e.containers[0].state = "running" })
		it := s.backupWeb(web, dest, during)
		if it.State != state {
			t.Errorf("%s: %s %q", what, it.State, it.Error)
		}
		for _, text := range texts {
			if !strings.Contains(it.Error, text) {
				t.Errorf("%s: %q does not say %q", what, it.Error, text)
			}
		}
	}
	expect("canceled", "canceled", func(j *backupJob) { e.onStop = j.cancel })
	e.startError = "port taken"
	const down = "project did not start again: c1 could not be started: Port taken"
	expect("canceled, down", "failed", func(j *backupJob) { e.onStop = j.cancel }, "Canceled. ", down)
	expect("saved, down", "failed", func(*backupJob) { e.onStop = nil }, "The backup is saved", down)
	expect("failed, down", "failed", func(*backupJob) { e.onStop = func() { _ = os.RemoveAll(filepath.Join(web, "data")) } }, "no longer exists. ", down)
}

func TestImportThatCannotBeUndoneIsNotCanceled(t *testing.T) {
	j := &backupJob{items: []backupItem{{}}}
	j.finish(0, worse(context.Canceled, "The old data could not be put back yet", errors.New("read error")))
	if it := j.items[0]; it.State != "failed" || it.Error != "Canceled. The old data could not be put back yet: read error" {
		t.Errorf("%+v", it)
	}
}

// Nothing else may start or delete the containers of a project that is being backed up.
func TestProjectInBackupIsLeftAlone(t *testing.T) {
	s, e, web, dest := engineServer(t)
	r := chi.NewRouter()
	r.Post("/cleanup", s.handleDockerCleanup)
	r.Post("/containers/{id}/{action}", s.handleDockerContainerAction)
	post := func(path string, want int) {
		t.Helper()
		rec := httptest.NewRecorder()
		r.ServeHTTP(rec, httptest.NewRequest("POST", path, strings.NewReader(`{"targets":["containers","volumes"]}`)))
		if rec.Code != want || want == http.StatusConflict && !strings.Contains(rec.Body.String(), "A backup is running.") {
			t.Errorf("%s: %d %s", path, rec.Code, rec.Body)
		}
	}
	asked := false
	it := s.backupWeb(web, dest, func(*backupJob) {
		e.onStop = func() {
			asked = true
			post("/cleanup", http.StatusConflict)
			post("/containers/c1/start", http.StatusConflict)
			post("/containers/c1/remove", http.StatusConflict)
			post("/containers/c2/start", http.StatusOK)
		}
	})
	if !asked || it.State != "done" {
		t.Errorf("asked: %v, %+v", asked, it)
	}
	e.onStop = nil
	post("/cleanup", http.StatusOK)
	post("/containers/c1/stop", http.StatusOK)

	end, err := s.beginCleanup()
	if err != nil {
		t.Fatal(err)
	}
	if it := s.backupWeb(web, dest, func(*backupJob) {}); it.State != "Clean Up is running." {
		t.Errorf("during Clean Up: %+v", it)
	}
	end()
	if it := s.backupWeb(web, dest, func(*backupJob) {}); it.State != "done" {
		t.Errorf("after Clean Up: %+v", it)
	}
}

func TestDeletedContainerIsNoticed(t *testing.T) {
	s, e, web, dest := engineServer(t)
	replace := func(with ...fakeContainer) func(*backupJob) {
		return func(*backupJob) {
			e.onStop = func() { e.change(func() { e.containers = with }) }
		}
	}
	if it := s.backupWeb(web, dest, replace(fakeContainer{"c3", "web", "app", "running"})); it.State != "done" {
		t.Errorf("made again: %+v", it)
	}
	if it := s.backupWeb(web, dest, replace()); it.State != "failed" || !strings.Contains(it.Error, "the container of app was deleted") {
		t.Errorf("deleted: %+v", it)
	}
}

func TestVolumesOfDeletedContainers(t *testing.T) {
	s, e, web, dest := engineServer(t)
	e.volumes = map[string]string{"web_db": "web", "other_db": "other", "loose": ""}
	_, parts, err := s.projectParts(context.Background(), web, dest)
	if err != nil {
		t.Fatal(err)
	}
	var ids []string
	for _, p := range parts {
		ids = append(ids, p.ID)
	}
	if !slices.Equal(ids, []string{"folder:data", "volume:web_db"}) {
		t.Errorf("%v", ids)
	}
}

func TestFolderNameThatIsNotUTF8(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("every name is Unicode here")
	}
	s, _, web, dest := engineServer(t)
	if err := os.Mkdir(filepath.Join(web, "\xb2\xe2"), 0o755); err != nil {
		t.Fatal(err)
	}
	job, ctx := newBackupJob(kindSchedule)
	job.items = []backupItem{{Name: "web", Dir: web, State: "waiting", pick: &scheduleProject{Dir: web, Data: true}}}
	s.runBackup(ctx, job, dest)
	if it := job.items[0]; it.State != "failed" || !strings.Contains(it.Error, "not UTF-8") {
		t.Errorf("%+v", it)
	}
}

// A project that is down has no containers to ask, and its compose file cannot be read.
func TestScheduleFailsWithoutKnowingTheVolumes(t *testing.T) {
	s, e, web, dest := engineServer(t)
	e.containers = nil
	job, ctx := newBackupJob(kindSchedule)
	job.items = []backupItem{{Name: "web", Dir: web, State: "waiting", pick: &scheduleProject{Dir: web, Data: true}}}
	s.runBackup(ctx, job, dest)
	if it := job.items[0]; it.State != "failed" || !strings.Contains(it.Error, "compose file could not be read") {
		t.Errorf("%+v", it)
	}
	if list := s.listBackups(dest); len(list) != 0 {
		t.Errorf("saved: %v", list)
	}
}

// Docker does not say here which container the panel is: its data folder has to be enough.
func TestPanelLeavesItselfAlone(t *testing.T) {
	s, e, web, dest := engineServer(t)
	panel := filepath.Join(filepath.Dir(web), "panel")
	s.store.DataDir = filepath.Join(panel, "data")
	if err := errors.Join(os.MkdirAll(s.store.DataDir, 0o755), os.WriteFile(filepath.Join(panel, "compose.yaml"), []byte("services: {}\n"), 0o644)); err != nil {
		t.Fatal(err)
	}
	e.change(func() { e.containers = append(e.containers, fakeContainer{"c3", "panel", "app", "running"}) })
	up := func(what string) {
		t.Helper()
		e.change(func() {
			if got := e.containers[2].state; got != "running" {
				t.Errorf("%s: the panel is %s", what, got)
			}
		})
	}

	// From an old page, or from a schedule.
	job, ctx := newBackupJob(kindBackup)
	job.items = []backupItem{
		{Name: "panel", Dir: panel, State: "waiting", parts: []string{"folder:data"}},
		{Name: "web", Dir: web, State: "waiting", parts: []string{"folder:data"}},
	}
	s.runBackup(ctx, job, dest)
	if it := job.items[0]; it.State != "failed" || it.Error != "YRM Docker cannot back up itself." {
		t.Errorf("%s %q", it.State, it.Error)
	}
	if it := job.items[1]; it.State != "done" {
		t.Errorf("the next project: %s %q", it.State, it.Error)
	}
	if _, err := os.Stat(filepath.Join(dest, "panel")); err == nil {
		t.Error("a folder was made for the panel")
	}
	up("backup")

	_ = s.store.SetSetting(backupSchedulesKey, mustJSON(t, []schedule{
		{ID: "both", On: true, Days: everyDay, Time: "04:00", Keep: 1, Projects: []scheduleProject{{Dir: panel, Name: "panel", Data: true}, {Dir: web, Name: "web", Data: true}}},
		{ID: "panel", On: true, Days: everyDay, Time: "05:00", Keep: 1, Projects: []scheduleProject{{Dir: panel, Name: "panel", Data: true}}},
	}))
	w := httptest.NewRecorder()
	s.handleBackups(w, httptest.NewRequest("GET", "/", nil))
	var page struct {
		Projects  []struct{ Name string }
		Failed    map[string]any
		Schedules []schedule
	}
	if err := json.Unmarshal(w.Body.Bytes(), &page); err != nil {
		t.Fatal(err)
	}
	if len(page.Projects) != 1 || page.Projects[0].Name != "web" || len(page.Failed) != 0 {
		t.Errorf("projects %v, failed %v", page.Projects, page.Failed)
	}
	if len(page.Schedules) != 1 || !slices.Equal(page.Schedules[0].names(), []string{"web"}) {
		t.Errorf("schedules %+v", page.Schedules)
	}

	for what, call := range map[string]struct {
		handle http.HandlerFunc
		body   map[string]any
	}{
		"stop":   {s.handleComposeAction, map[string]any{"dir": panel, "action": "stop"}},
		"down":   {s.handleComposeAction, map[string]any{"dir": panel, "action": "down"}},
		"update": {s.handleComposeAction, map[string]any{"dir": panel, "action": "update"}},
		"save":   {s.handleComposeSave, map[string]any{"dir": panel, "filename": "compose.yaml", "content": "services: {}", "mode": "up"}},
		"delete": {s.handleComposeDelete, map[string]any{"dir": panel}},
	} {
		w := httptest.NewRecorder()
		call.handle(w, httptest.NewRequest("POST", "/", strings.NewReader(mustJSON(t, call.body))))
		if w.Code != http.StatusBadRequest || !strings.Contains(w.Body.String(), "yrm_docker can") {
			t.Errorf("%s: %d %s", what, w.Code, w.Body)
		}
		up(what)
	}

	// External projects have no folder, which arrives as ".": the program's own one.
	t.Chdir(panel)
	if s.isSelfTarget(t.Context(), "", ".") || s.isSelfTarget(t.Context(), "web", web) {
		t.Error("another project was taken for the panel")
	}
}

func mustJSON(t *testing.T, v any) string {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

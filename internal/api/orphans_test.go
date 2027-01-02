package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"

	"yrm_docker/internal/docker"
)

// The test program is also the `docker` that the tests put in the PATH: it answers what
// compose would and writes down what it was asked to do.
func TestMain(m *testing.M) {
	if log := os.Getenv("FAKE_COMPOSE_LOG"); log != "" && strings.HasPrefix(filepath.Base(os.Args[0]), "docker") {
		args := strings.Join(os.Args[1:], " ")
		if strings.Contains(args, " config ") {
			if os.Getenv("FAKE_COMPOSE_ERROR") != "" {
				_, _ = fmt.Fprintln(os.Stderr, os.Getenv("FAKE_COMPOSE_ERROR"))
				os.Exit(1)
			}
			if strings.Contains(args, "--hash") {
				fmt.Println("db 123")
			} else {
				fmt.Println(`{"name":"app","services":{"db":{},"off":{"profiles":["extra"]}}}`)
			}
			return
		}
		if step := os.Getenv("FAKE_COMPOSE_FAIL"); step != "" && strings.Contains(args+" ", step) {
			_, _ = fmt.Fprintln(os.Stderr, "no such image")
			os.Exit(1)
		}
		f, _ := os.OpenFile(log, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
		_, _ = fmt.Fprintln(f, args)
		_ = f.Close()
		return
	}
	os.Exit(m.Run())
}

type made struct{ name, service, dir, files string }

// orphanServer has the project "app" with the services db and off, and these containers.
func orphanServer(t *testing.T, dir string, containers ...made) (s *Server, compose, engine func() []string) {
	t.Helper()
	bin, log := t.TempDir(), filepath.Join(t.TempDir(), "log")
	name := "docker"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if os.Link(self, filepath.Join(bin, name)) != nil {
		b, err := os.ReadFile(self)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	t.Setenv("PATH", bin)
	t.Setenv("FAKE_COMPOSE_LOG", log)

	var mu sync.Mutex
	var calls []string // what was changed without compose
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/volumes" {
			_, _ = fmt.Fprint(w, `{"Volumes":[
				{"Name":"app_old","Labels":{"com.docker.compose.project":"app"}},
				{"Name":"app_shared","Labels":{"com.docker.compose.project":"app"}},
				{"Name":"app_used","Labels":{"com.docker.compose.project":"app"}},
				{"Name":"web_data","Labels":{"com.docker.compose.project":"web"}},
				{"Name":"loose"}]}`)
			return
		}
		if r.Method == http.MethodDelete && r.URL.Path == "/volumes/app_used" {
			w.WriteHeader(http.StatusConflict)
			_, _ = fmt.Fprint(w, `{"message":"volume is in use"}`)
			return
		}
		if r.URL.Path != "/containers/json" {
			if r.Method != http.MethodGet {
				mu.Lock()
				calls = append(calls, r.Method+" "+r.URL.Path)
				mu.Unlock()
			}
			return
		}
		out := []map[string]any{}
		for _, c := range containers {
			out = append(out, map[string]any{"Id": c.name, "Names": []string{"/" + c.name}, "State": "running", "Labels": map[string]string{
				"com.docker.compose.project": "app", "com.docker.compose.service": c.service,
				"com.docker.compose.project.working_dir": c.dir, "com.docker.compose.project.config_files": c.files,
			}})
		}
		_ = json.NewEncoder(w).Encode(out)
	}))
	t.Cleanup(srv.Close)
	t.Setenv("DOCKER_HOST", srv.URL)
	s, _, _, _ = backupServer(t)
	s.docker, s.tasks = docker.NewClient(), newTaskManager()
	s.compose.Roots = []string{filepath.Dir(dir)}
	return s, func() []string {
			b, _ := os.ReadFile(log)
			_ = os.Remove(log)
			return strings.FieldsFunc(string(b), func(r rune) bool { return r == '\n' || r == '\r' })
		}, func() []string {
			mu.Lock()
			defer mu.Unlock()
			out := calls
			calls = nil
			return out
		}
}

func appFolder(t *testing.T) (dir, file string) {
	t.Helper()
	dir = filepath.Join(t.TempDir(), "app")
	file = filepath.Join(dir, "compose.yaml")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir, file
}

func (s *Server) deleteProject(t *testing.T, dir string, volumes bool) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleComposeDelete(w, httptest.NewRequest("POST", "/", strings.NewReader(mustJSON(t, map[string]any{"dir": dir, "volumes": volumes}))))
	return w.Body.String()
}

func (s *Server) act(t *testing.T, dir, action string, services ...string) string {
	t.Helper()
	w := httptest.NewRecorder()
	s.handleComposeAction(w, httptest.NewRequest("POST", "/", strings.NewReader(mustJSON(t, map[string]any{"dir": dir, "action": action, "services": services}))))
	return w.Body.String()
}

func TestServiceTakenOutOfTheYAML(t *testing.T) {
	dir, file := appFolder(t)
	db, off := made{"app-db", "db", dir, file}, made{"app-off", "off", dir, file}
	s, asked, engine := orphanServer(t, dir, db, off, made{"app-admin", "admin", dir, file})

	const up, missing = "compose -f compose.yaml up -d", "compose -f compose.yaml pull --policy missing --ignore-buildable"
	removed := []string{"POST /containers/app-admin/stop", "DELETE /containers/app-admin"}
	for action, want := range map[string][]string{
		"up":     {missing, up},
		"build":  {missing, "compose -f compose.yaml build", up + " --build --force-recreate"},
		"down":   {"compose --profile * -f compose.yaml down"},
		"update": {"compose -f compose.yaml pull --ignore-buildable", missing, up},
	} {
		out := s.act(t, dir, action)
		if got := asked(); !slices.Equal(got, want) {
			t.Errorf("%s ran %q", action, got)
		}
		if got := engine(); !slices.Equal(got, removed) {
			t.Errorf("%s: %q", action, got)
		}
		if !strings.Contains(out, "Removed app-admin: not in the YAML\n") || strings.Contains(out, "app-off") || !strings.HasSuffix(out, "\n[done]\n") {
			t.Errorf("%s said %q", action, out)
		}
	}
	// These are not about the whole YAML.
	s.act(t, dir, "up", "db")
	s.act(t, dir, "stop")
	s.act(t, dir, "restart")
	if got := asked(); len(got) != 3 {
		t.Errorf("ran %q", got)
	}

	w := httptest.NewRecorder()
	s.handleComposeHashes(w, httptest.NewRequest("GET", "/?dir="+strings.ReplaceAll(filepath.ToSlash(dir), " ", "%20"), nil))
	if !strings.Contains(w.Body.String(), `"orphans":[{"id":"app-admin","kept":false}]`) {
		t.Errorf("the page gets %s", w.Body)
	}
	if got := engine(); len(got) != 0 {
		t.Errorf("more than asked for: %q", got)
	}
}

// The image of the new service cannot be downloaded or built: what runs now keeps running.
func TestOrphansStayWhenTheImagesFail(t *testing.T) {
	dir, file := appFolder(t)
	s, asked, engine := orphanServer(t, dir, made{"app-admin", "admin", dir, file})
	for _, step := range []string{" pull ", " build"} {
		t.Setenv("FAKE_COMPOSE_FAIL", step)
		out := s.act(t, dir, "build")
		if got := engine(); len(got) != 0 || !strings.Contains(out, "[error]") || strings.Contains(strings.Join(asked(), " "), " up ") {
			t.Errorf("%s: %q %s", step, got, out)
		}
	}
}

// Nothing was taken out: no extra steps.
func TestNothingTakenOut(t *testing.T) {
	dir, file := appFolder(t)
	s, asked, engine := orphanServer(t, dir, made{"app-db", "db", dir, file})
	s.act(t, dir, "up")
	if got := asked(); !slices.Equal(got, []string{"compose -f compose.yaml up -d"}) || len(engine()) != 0 {
		t.Errorf("ran %q", got)
	}
}

func TestOtherFolderWithTheSameName(t *testing.T) {
	dir, file := appFolder(t)
	other := filepath.Join(filepath.Dir(dir), "other")
	theirs := made{"other-web", "web", other, filepath.Join(other, "compose.yaml")}
	s, _, engine := orphanServer(t, dir, theirs, made{"app-admin", "admin", dir, file})
	for _, action := range []string{"build", "down"} {
		out := s.act(t, dir, action)
		if got := engine(); !slices.Equal(got, []string{"POST /containers/app-admin/stop", "DELETE /containers/app-admin"}) {
			t.Errorf("%s: %q", action, got)
		}
		if !strings.Contains(out, "Kept other-web: made from "+theirs.files) {
			t.Errorf("%s said %q", action, out)
		}
	}
}

func TestMadeFrom(t *testing.T) {
	dir, file := appFolder(t)
	override := filepath.Join(dir, "compose.override.yaml")
	if err := os.WriteFile(override, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		dir, files string
		want       bool
	}{
		"this file":             {dir, file, true},
		"its old name":          {dir, filepath.Join(dir, "docker-compose.yml"), true},
		"relative":              {dir, "compose.yaml", true},
		"with an override":      {dir, file + "," + override, false},
		"a file somewhere else": {dir, filepath.Join(filepath.Dir(dir), "x.yaml"), false},
		"another folder":        {dir + "2", file, false},
		"no labels":             {"", "", false},
		"no file label":         {dir, "", false},
	} {
		if got := madeFrom(docker.ContainerSummary{ComposeWorkingDir: c.dir, ComposeConfigFiles: c.files}, dir, "compose.yaml"); got != c.want {
			t.Errorf("%s: %v", what, got)
		}
	}
}

// Not knowing what belongs to the project: Delete must not remove the folder and leave them.
func TestDeleteStopsWhenOrphansAreUnknown(t *testing.T) {
	dir, file := appFolder(t)
	s, asked, _ := orphanServer(t, dir, made{"app-admin", "admin", dir, file})
	t.Setenv("FAKE_COMPOSE_ERROR", "yaml: line 3: bad")
	out := s.deleteProject(t, dir, true)
	if _, err := os.Stat(file); err != nil || len(asked()) != 0 || !strings.Contains(out, "[error] yaml: line 3: bad") {
		t.Errorf("%v %s", err, out)
	}
	s.act(t, dir, "up") // says itself what is wrong
	if got := asked(); !slices.Equal(got, []string{"compose -f compose.yaml up -d"}) {
		t.Errorf("up ran %q", got)
	}
}

// Delete with "Also delete named volumes": also those that no service uses any more.
func TestDeleteTakesEveryVolume(t *testing.T) {
	dir, file := appFolder(t)
	root := filepath.Dir(dir)
	write := func(path, text string) {
		t.Helper()
		_ = os.MkdirAll(filepath.Dir(path), 0o755)
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	const old, shared = "DELETE /volumes/app_old", "DELETE /volumes/app_shared"
	other := filepath.Join(root, "other", "compose.yaml")
	for what, c := range map[string]struct {
		own, other, env string
		want            []string
	}{
		"nobody else":             {"services: {}", "services: {}", "", []string{old, shared}},
		"another project":         {"services: {}", "volumes:\n  app_shared:\n    external: true\n", "", []string{old}},
		"through its .env":        {"services: {}", "services: {}", "VOL=app_shared\n", []string{old}},
		"a longer name":           {"services: {}", "volumes: {my-app_shared: {}, app_shared2: {}}", "", []string{old, shared}},
		"external here":           {"volumes: {x: {name: app_shared, external: true}}", "services: {}", "", []string{old}},
		"only named here":         {"volumes: {x: {name: app_shared}}", "services: {}", "", []string{old, shared}},
		"the same project name":   {"services: {}", "name: app\nservices: {}", "", nil},
		"the same name, but .env": {"services: {}", "services: {}", "COMPOSE_PROJECT_NAME=app\n", nil},
	} {
		write(file, c.own)
		write(other, c.other)
		write(filepath.Join(filepath.Dir(other), ".env"), c.env)
		s, _, engine := orphanServer(t, dir)
		out := s.deleteProject(t, dir, true)
		if got := engine(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q\n%s", what, got, out)
		}
		if _, err := os.Stat(dir); !os.IsNotExist(err) || !strings.Contains(out, "Kept volume app_used: ") {
			t.Errorf("%s: %v %s", what, err, out)
		}
	}
	write(file, "services: {}")
	write(other, "services: {}")
	_ = os.Remove(filepath.Join(filepath.Dir(other), ".env"))
	s, _, engine := orphanServer(t, dir)
	if out := s.deleteProject(t, dir, false); len(engine()) != 0 || strings.Contains(out, "volume") {
		t.Errorf("not asked for: %s", out)
	}
}

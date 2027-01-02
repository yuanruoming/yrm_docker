package api

import (
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"yrm_docker/internal/docker"
)

// With a real Docker and the image alpine:3, as root in a throwaway Linux:
//
//	go test -c -o api.test ./internal/api && YRM_DOCKER=1 ./api.test -test.run Real -test.v
func TestRealOrphans(t *testing.T) {
	if os.Getenv("YRM_DOCKER") == "" {
		t.Skip("needs Docker")
	}
	sh := func(script string) string {
		t.Helper()
		out, err := exec.Command("sh", "-c", script).CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v\n%s", script, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	clean := func() {
		sh(`ids=$(docker ps -aq --filter name=yrmt-); [ -z "$ids" ] || docker rm -f $ids; docker network ls -q --filter name=yrmt- | xargs -r docker network rm`)
	}
	clean()
	t.Cleanup(clean)
	there := func(what string, want ...string) {
		t.Helper()
		got := strings.Fields(sh(`docker ps --filter name=yrmt- --format '{{.Names}}' | sort`))
		if !slices.Equal(got, want) {
			t.Errorf("%s: running %v, want %v", what, got, want)
		}
	}

	root := t.TempDir()
	s, _, _, _ := backupServer(t)
	s.docker, s.tasks, s.compose.Roots = docker.NewClient(), newTaskManager(), []string{root}
	const service = "  %: {image: 'alpine:3', container_name: yrmt-%, command: sleep 9999, init: true, stop_grace_period: 1s"
	write := func(folder, project string, services ...string) string {
		t.Helper()
		dir := filepath.Join(root, folder)
		text := "name: " + project + "\nservices:\n"
		for _, name := range services {
			name, more, _ := strings.Cut(name, " ")
			text += strings.ReplaceAll(service, "%", name) + more + "}\n"
		}
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	do := func(dir, action string) string {
		t.Helper()
		out := s.act(t, dir, action)
		if !strings.HasSuffix(out, "\n[done]\n") {
			t.Errorf("%s: %s", action, out)
		}
		return out
	}

	app := write("app", "yrmt-app", "db", "admin")
	do(app, "up")
	there("up", "yrmt-admin", "yrmt-db")
	write("app", "yrmt-app", "db")
	if out := do(app, "build"); !strings.Contains(out, "Removed yrmt-admin: not in the YAML") {
		t.Errorf("build: %s", out)
	}
	there("build", "yrmt-db")

	// Another name for the service, the same name for the container.
	sh("sed -i 's/^  db:/  database:/' " + filepath.Join(app, "compose.yaml"))
	do(app, "up")
	there("renamed", "yrmt-db")
	if got := sh(`docker inspect -f '{{index .Config.Labels "com.docker.compose.service"}}' yrmt-db`); got != "database" {
		t.Errorf("renamed: still %s", got)
	}

	// The image of the new one does not exist: the old one keeps running.
	sh("sed -i 's/^  database:/  next:/; s/alpine:3/yrmt-missing.invalid\\/x:1/' " + filepath.Join(app, "compose.yaml"))
	if out := s.act(t, app, "build"); !strings.Contains(out, "[error]") {
		t.Errorf("missing image: %s", out)
	}
	there("missing image", "yrmt-db")
	write("app", "yrmt-app", "db")
	do(app, "up")

	// A second folder with the same project name keeps its containers.
	second := write("second", "yrmt-app", "web")
	if out := do(second, "up"); !strings.Contains(out, "Kept yrmt-db: made from "+filepath.Join(app, "compose.yaml")) {
		t.Errorf("second folder: %s", out)
	}
	there("second folder", "yrmt-db", "yrmt-web")
	write("second", "yrmt-app", "other")
	do(second, "down")
	there("second folder down", "yrmt-db")

	// A service that was running when its profile was turned off, and one that was taken out.
	write("app", "yrmt-app", "db", "off", "admin")
	do(app, "up")
	write("app", "yrmt-app", "db", "off , profiles: [extra], env_file: missing.env")
	do(app, "up")
	there("profile off", "yrmt-db", "yrmt-off")
	write("app", "yrmt-app", "db", "off", "admin")
	do(app, "up")
	write("app", "yrmt-app", "db", "off , profiles: [extra], env_file: missing.env")
	w := httptest.NewRecorder()
	s.handleComposeDelete(w, httptest.NewRequest("POST", "/", strings.NewReader(mustJSON(t, map[string]any{"dir": app}))))
	there("deleted")
	if _, err := os.Stat(app); !os.IsNotExist(err) || !strings.Contains(w.Body.String(), "[done]") {
		t.Errorf("deleted: %v %s", err, w.Body)
	}
	if got := sh(`docker network ls -q --filter name=yrmt-`); got != "" {
		t.Errorf("networks stay: %s", got)
	}

	// Volumes that no service uses any more, one of them without a name.
	before := sh(`docker volume ls -q`)
	text := func(folder, text string) string {
		t.Helper()
		dir := write(folder, "x", "x")
		if err := os.WriteFile(filepath.Join(dir, "compose.yaml"), []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
		return dir
	}
	one := func(name, more string) string { return strings.ReplaceAll(service, "%", name) + more + "}\n" }
	vol := text("vol", "name: yrmt-vol\nservices:\n"+one("db", ", volumes: ['used:/a']")+one("admin", ", volumes: ['old:/b', 'own:/c', 'shared:/d', /anonymous]")+"volumes: {used: {}, old: {}, own: {}, shared: {}}\n")
	do(vol, "up")
	text("vol", "name: yrmt-vol\nservices:\n"+one("db", ", volumes: ['used:/a']")+"volumes: {used: {}, own: {name: yrmt-vol_own, external: true}}\n")
	text("borrower", "services:\n"+one("web", ", volumes: ['yrmt-vol_shared:/a']")+"volumes: {yrmt-vol_shared: {external: true}}\n")
	out := s.deleteProject(t, vol, true)
	after := strings.Fields(sh(`docker volume ls -q`))
	after = slices.DeleteFunc(after, func(name string) bool { return slices.Contains(strings.Fields(before), name) })
	slices.Sort(after)
	if !slices.Equal(after, []string{"yrmt-vol_own", "yrmt-vol_shared"}) || !strings.HasSuffix(out, "\n[done]\n") {
		t.Errorf("volumes that stay: %v\n%s", after, out)
	}
	there("volumes")
	sh("docker volume rm yrmt-vol_own yrmt-vol_shared")
}

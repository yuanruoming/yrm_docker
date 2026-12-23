package compose

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestProject(t *testing.T) (*Manager, string, string) {
	t.Helper()
	root := t.TempDir()
	dir := filepath.Join(root, "app")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "docker-compose.yml"), []byte("services: {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return &Manager{Roots: []string{root}}, root, dir
}

func TestIsAllowedPath(t *testing.T) {
	m, root, dir := newTestProject(t)
	cases := map[string]bool{
		root:                                   true,
		dir:                                    true,
		filepath.Join(dir, "not-yet", "there"): true,
		filepath.Join(root, "..", "elsewhere"): false,
		filepath.Dir(root):                     false,
		root + "-sibling":                      false, // shares the prefix, but is not inside
	}
	for p, want := range cases {
		if got := m.IsAllowedPath(p); got != want {
			t.Errorf("IsAllowedPath(%s) = %v, want %v", p, got, want)
		}
	}
}

func TestRemoveProjectDir(t *testing.T) {
	m, root, dir := newTestProject(t)

	if err := m.RemoveProjectDir(root); err == nil {
		t.Error("removing a stack root must be refused")
	}
	plain := filepath.Join(root, "no-compose")
	_ = os.MkdirAll(plain, 0o755)
	if err := m.RemoveProjectDir(plain); err == nil {
		t.Error("a folder without a compose file must be refused")
	}
	outside := t.TempDir()
	_ = os.WriteFile(filepath.Join(outside, "docker-compose.yml"), []byte("services: {}\n"), 0o644)
	if err := m.RemoveProjectDir(outside); err == nil {
		t.Error("a folder outside the stack roots must be refused")
	}
	if _, err := os.Stat(outside); err != nil {
		t.Error("the outside folder was touched")
	}

	if err := m.RemoveProjectDir(dir); err != nil {
		t.Fatalf("removing a project: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Error("project folder still exists")
	}
}

func TestAddEnv(t *testing.T) {
	m, _, dir := newTestProject(t)
	envPath := filepath.Join(dir, ".env")

	// No .env yet: written as given.
	if err := m.AddEnv(dir, "A=1\n"); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(envPath); string(b) != "A=1\n" {
		t.Errorf("new .env = %q", b)
	}

	// Existing .env: its values win, only new variables are appended.
	// WriteFile keeps the mode of an existing file, so set 0600 explicitly.
	_ = os.WriteFile(envPath, []byte("# keep me\nA=1"), 0o600)
	_ = os.Chmod(envPath, 0o600)
	if err := m.AddEnv(dir, "A=2\nB=3\n"); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(envPath)
	if string(b) != "# keep me\nA=1\nB=3\n" {
		t.Errorf("merged .env = %q", b)
	}
	if st, _ := os.Stat(envPath); st != nil && st.Mode().Perm() != 0o600 && os.PathSeparator == '/' {
		t.Errorf("permissions changed to %v", st.Mode().Perm())
	}

	// Nothing new: file left alone.
	if err := m.AddEnv(dir, "B=9\n"); err != nil {
		t.Fatal(err)
	}
	if b2, _ := os.ReadFile(envPath); string(b2) != string(b) {
		t.Errorf(".env changed although nothing was new: %q", b2)
	}
}

func TestSaveEnvNeedsComposeFile(t *testing.T) {
	m, root, _ := newTestProject(t)
	empty := filepath.Join(root, "empty")
	_ = os.MkdirAll(empty, 0o755)
	if err := m.SaveEnv(empty, "A=1\n"); err == nil {
		t.Error(".env must not be written where there is no compose file")
	}
}

// Only standard compose file names reach `docker compose -f`.
func TestResolveFile(t *testing.T) {
	m, _, dir := newTestProject(t)
	if got, err := m.resolveFile(dir, ""); err != nil || got != "docker-compose.yml" {
		t.Errorf("found %q, %v", got, err)
	}
	if _, err := m.resolveFile(dir, "compose.yaml"); err != nil {
		t.Errorf("standard name rejected: %v", err)
	}
	for _, bad := range []string{"/etc/compose.yaml", "../other/compose.yaml", "custom.yml"} {
		if _, err := m.resolveFile(dir, bad); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

func TestSetCounts(t *testing.T) {
	for _, c := range []struct {
		running, finished, total int
		want                     string
	}{
		{2, 0, 2, "running"},
		{1, 1, 2, "running"},
		{1, 0, 2, "partial"},
		{1, 1, 3, "partial"},
		{0, 0, 2, "stopped"},
		{0, 1, 1, "stopped"},
	} {
		var p Project
		if p.SetCounts(c.running, c.finished, c.total); p.Status != c.want {
			t.Errorf("%d running, %d finished of %d: %s, want %s", c.running, c.finished, c.total, p.Status, c.want)
		}
	}
}

func TestContainerNames(t *testing.T) {
	got, err := containerNames([]byte(`{"name":"blog","services":{"web":{"container_name":"my-blog"},"db":{}}}`))
	if err != nil || len(got) != 2 || got[0] != "blog-db-1" || got[1] != "my-blog" {
		t.Errorf("containerNames = %v, %v", got, err)
	}
}

func TestSortForList(t *testing.T) {
	list := []Project{
		{Name: "yrm_docker", Dir: "/docker/yrm_docker", Self: true},
		{Name: "outside-b"},
		{Name: "yrm_transfer", Dir: "/docker/yrm_transfer"},
		{Name: "outside-a"},
		{Name: "kuma", Dir: "/docker/kuma"},
	}
	SortForList(list)
	var got []string
	for _, p := range list {
		got = append(got, p.Name)
	}
	if s := strings.Join(got, " "); s != "kuma yrm_transfer outside-a outside-b yrm_docker" {
		t.Errorf("order: %s", s)
	}
}

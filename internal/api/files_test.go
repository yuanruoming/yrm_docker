package api

import (
	"io"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"yrm_docker/internal/docker"
	"yrm_docker/internal/files"
)

func TestFileDownloadResumes(t *testing.T) {
	root := t.TempDir()
	p := filepath.Join(root, "数据 1.mdf")
	if err := os.WriteFile(p, []byte("0123456789"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &Server{files: &files.Manager{Roots: []string{root}}}
	get := func(rng, ifRange string) *httptest.ResponseRecorder {
		r := httptest.NewRequest("GET", "/api/files/download?path="+url.QueryEscape(p), nil)
		if rng != "" {
			r.Header.Set("Range", rng)
			r.Header.Set("If-Range", ifRange)
		}
		w := httptest.NewRecorder()
		s.handleFileDownload(w, r)
		return w
	}
	full := get("", "")
	if full.Code != 200 || full.Body.String() != "0123456789" {
		t.Fatalf("full = %d %q", full.Code, full.Body.String())
	}
	if cd := full.Header().Get("Content-Disposition"); !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, url.PathEscape("数据 1.mdf")) {
		t.Errorf("Content-Disposition = %q", cd)
	}
	part := get("bytes=4-", full.Header().Get("ETag"))
	if b, _ := io.ReadAll(part.Body); part.Code != 206 || string(b) != "456789" {
		t.Errorf("part = %d %q", part.Code, b)
	}
	// The file changed since: start over instead of joining two versions.
	if again := get("bytes=4-", `"other"`); again.Code != 200 {
		t.Errorf("changed file = %d", again.Code)
	}
}

func TestMountUsers(t *testing.T) {
	root := t.TempDir()
	stacks, data := filepath.Join(root, "docker"), filepath.Join(root, "data")
	c := func(id, state, src string) docker.ContainerSummary {
		return docker.ContainerSummary{ID: id, Name: id, State: state, Mounts: []docker.ContainerMount{{Source: src}}}
	}
	list := []docker.ContainerSummary{
		c("sql", "running", filepath.Join(stacks, "sql", "data")),
		c("off", "exited", filepath.Join(stacks, "sql", "data")),
		c("crash", "restarting", filepath.Join(stacks, "crash")),
		c("media", "running", data),
		c("panel", "running", stacks),
		c("other", "running", stacks),
		c("volume", "running", "sql_data"),
	}
	cases := map[string][]string{
		filepath.Join(stacks, "sql", "data", "a.mdf"): {"sql"},
		filepath.Join(stacks, "sql"):                  {"sql"},
		filepath.Join(stacks, "sql", "notes.txt"):     {},
		filepath.Join(stacks, "crash", "db"):          {"crash"},
		filepath.Join(data, "photo.jpg"):              {},
		data:                                          {"media"},
	}
	for path, want := range cases {
		if got := mountUsers(list, path, []string{stacks}, "panel"); !reflect.DeepEqual(got, want) {
			t.Errorf("%s: %v, want %v", path, got, want)
		}
	}
}

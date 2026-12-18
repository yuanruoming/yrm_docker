package docker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"testing"
)

func TestParseRegistryRef(t *testing.T) {
	cases := map[string]registryRef{
		"nginx:alpine":                          {"registry-1.docker.io", "library/nginx", "alpine"},
		"busybox":                               {"registry-1.docker.io", "library/busybox", "latest"},
		"louislam/uptime-kuma:1":                {"registry-1.docker.io", "louislam/uptime-kuma", "1"},
		"docker.io/traefik/whoami:latest":       {"registry-1.docker.io", "traefik/whoami", "latest"},
		"ghcr.io/yuanruoming/yrm_docker:latest": {"ghcr.io", "yuanruoming/yrm_docker", "latest"},
		"localhost:5000/app":                    {"localhost:5000", "app", "latest"},
		"registry.example.com:5000/a/b:v1.2.3":  {"registry.example.com:5000", "a/b", "v1.2.3"},
	}
	for in, want := range cases {
		got, ok := parseRegistryRef(in)
		if !ok || got != want {
			t.Errorf("%s: got %+v, want %+v", in, got, want)
		}
	}
	if _, ok := parseRegistryRef("nginx@sha256:abc"); ok {
		t.Error("digest references should not be parsed")
	}
}

func TestParseChallenge(t *testing.T) {
	ch, ok := parseChallenge(`Bearer realm="https://auth.docker.io/token",service="registry.docker.io",scope="repository:library/nginx:pull"`)
	if !ok || ch.realm != "https://auth.docker.io/token" || ch.service != "registry.docker.io" {
		t.Errorf("got %+v", ch)
	}
	if _, ok := parseChallenge(`Basic realm="x"`); ok {
		t.Error("basic auth is not a token challenge")
	}
}

func TestRemoteLabels(t *testing.T) {
	answers := map[string]string{
		"/v2/a/b/manifests/sha256:index": `{"manifests":[
			{"digest":"sha256:other","platform":{"os":"linux","architecture":"none"}},
			{"digest":"sha256:mine","platform":{"os":"linux","architecture":"` + runtime.GOARCH + `"}}]}`,
		"/v2/a/b/manifests/sha256:mine":   `{"config":{"digest":"sha256:conf"}}`,
		"/v2/a/b/manifests/sha256:single": `{"config":{"digest":"sha256:conf"}}`,
		"/v2/a/b/blobs/sha256:conf":       `{"config":{"Labels":{"org.opencontainers.image.version":"v1.2.0"}}}`,
	}
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a, ok := answers[r.URL.Path]; ok {
			_, _ = w.Write([]byte(a))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	old := registryHTTP
	registryHTTP = srv.Client()
	defer func() { registryHTTP = old }()

	ref := strings.TrimPrefix(srv.URL, "https://") + "/a/b:1"
	for _, digest := range []string{"sha256:index", "sha256:single"} {
		labels, err := RemoteLabels(context.Background(), ref, digest)
		if err != nil || labels["org.opencontainers.image.version"] != "v1.2.0" {
			t.Errorf("%s: %v, %v", digest, labels, err)
		}
	}
	if _, err := RemoteLabels(context.Background(), ref, "sha256:gone"); err == nil {
		t.Error("no error for a missing image")
	}
}

package docker

import "testing"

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

package docker

import "testing"

func TestNormalizeRef(t *testing.T) {
	cases := map[string]string{
		"nginx":                             "nginx:latest",
		"nginx:alpine":                      "nginx:alpine",
		"docker.io/library/nginx:1":         "nginx:1",
		"louislam/uptime-kuma":              "louislam/uptime-kuma:latest",
		"ghcr.io/yuanruoming/yrm_docker":    "ghcr.io/yuanruoming/yrm_docker:latest",
		"localhost:5000/app":                "localhost:5000/app:latest",
		"nginx@sha256:abc":                  "nginx@sha256:abc",
		"registry.example.com:5000/a/b:1.2": "registry.example.com:5000/a/b:1.2",
	}
	for in, want := range cases {
		if got := NormalizeRef(in); got != want {
			t.Errorf("NormalizeRef(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestHasDigest(t *testing.T) {
	digests := []string{"nginx@sha256:aaa", "docker.io/library/nginx@sha256:bbb"}
	if !HasDigest(digests, "sha256:bbb") {
		t.Error("should find sha256:bbb")
	}
	if HasDigest(digests, "sha256:ccc") || HasDigest(nil, "sha256:aaa") {
		t.Error("should not find a digest that is not there")
	}
}

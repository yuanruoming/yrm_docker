package api

import (
	"context"
	"testing"

	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
)

func TestAnnotateImages(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s := &Server{store: store}

	err = store.SaveImageUpdates([]db.ImageUpdate{
		// Registry has a newer digest than the local image → available.
		{Ref: "nginx:latest", RemoteDigest: "sha256:new", CheckedAt: 100, LocalID: "img-nginx"},
		// Same digest as local → current.
		{Ref: "redis:alpine", RemoteDigest: "sha256:r1", CheckedAt: 100, LocalID: "img-redis"},
		// Checked when the tag pointed to another image; pulled since → current.
		{Ref: "app:1", RemoteDigest: "sha256:newer", CheckedAt: 100, LocalID: "img-app-old"},
		// The registry could not be asked.
		{Ref: "busybox:latest", Error: "timeout", LocalID: "img-busybox"},
		// Stored by an older version (no local ID): only the digest decides.
		{Ref: "old:1", RemoteDigest: "sha256:x", CheckedAt: 100},
	})
	if err != nil {
		t.Fatal(err)
	}

	images := []docker.ImageSummary{
		{ID: "img-nginx", RepoTags: []string{"nginx:latest"}, RepoDigests: []string{"nginx@sha256:old"}},
		{ID: "img-redis", RepoTags: []string{"redis:alpine"}, RepoDigests: []string{"redis@sha256:r1"}},
		{ID: "img-app-new", RepoTags: []string{"app:1"}, RepoDigests: []string{"app@sha256:pulled"}},
		{ID: "img-busybox", RepoTags: []string{"busybox:latest"}, RepoDigests: []string{"busybox@sha256:b"}},
		{ID: "img-old", RepoTags: []string{"old:1"}, RepoDigests: []string{"old@sha256:y"}},
		{ID: "img-built", RepoTags: []string{"mine:dev"}},
		{ID: "img-none", RepoTags: []string{"<none>:<none>"}},
		{ID: "img-unchecked", RepoTags: []string{"alpine:latest"}, RepoDigests: []string{"alpine@sha256:a"}},
	}
	s.annotateImages(context.Background(), images)

	want := map[string]string{
		"img-nginx":     "available",
		"img-redis":     "current",
		"img-app-new":   "current",
		"img-busybox":   "failed",
		"img-old":       "available",
		"img-built":     "local",
		"img-none":      "",
		"img-unchecked": "",
	}
	for _, img := range images {
		if img.Update != want[img.ID] {
			t.Errorf("%s: update = %q, want %q", img.ID, img.Update, want[img.ID])
		}
	}
	if images[3].UpdateError != "timeout" {
		t.Errorf("failed image should carry the error, got %q", images[3].UpdateError)
	}
}

func TestCheckableRefs(t *testing.T) {
	images := []docker.ImageSummary{
		{ID: "a", RepoTags: []string{"nginx:latest", "nginx:1"}, RepoDigests: []string{"nginx@sha256:1"}},
		{ID: "b", RepoTags: []string{"unused:1"}, RepoDigests: []string{"unused@sha256:1"}},
		{ID: "c", RepoTags: []string{"built:dev"}},
		{ID: "d", RepoTags: []string{"<none>:<none>"}, RepoDigests: []string{"x@sha256:1"}},
	}
	refs, local := checkableRefs(images, map[string]bool{"a": true, "c": true, "d": true})
	if len(refs) != 2 || refs[0] != "nginx:latest" || refs[1] != "nginx:1" {
		t.Errorf("refs = %v (only used, pulled, tagged images)", refs)
	}
	if local["nginx:1"] != "a" {
		t.Errorf("local ID for nginx:1 = %q", local["nginx:1"])
	}
}

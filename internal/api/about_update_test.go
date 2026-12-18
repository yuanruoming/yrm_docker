package api

import (
	"testing"

	"yrm_docker/internal/docker"
)

func TestSelfImages(t *testing.T) {
	images := []docker.ImageSummary{
		{ID: "old", RepoTags: []string{"<none>:<none>"}},
		{ID: "new", RepoTags: []string{"ghcr.io/a/b:1", "ghcr.io/a/b:latest"}},
	}
	// A newer image was pulled, the container still runs on the old one.
	running, tagged := selfImages(images, "old", "ghcr.io/a/b:1")
	if running == nil || running.ID != "old" || tagged != "new" {
		t.Errorf("got %+v, %q", running, tagged)
	}
	if running, tagged = selfImages(images, "gone", "ghcr.io/a/b:2"); running != nil || tagged != "" {
		t.Errorf("got %+v, %q", running, tagged)
	}
}

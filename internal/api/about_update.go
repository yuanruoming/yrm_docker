package api

import (
	"context"
	"log"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"time"

	"yrm_docker/internal/compose"
	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
)

var releaseTagRE = regexp.MustCompile(`^v\d+\.\d+\.\d+`)

// handleAboutUpdateCheck asks the registry whether there is a newer image of yrm_docker
// itself. It downloads nothing; the update is the one of the Compose page.
func (s *Server) handleAboutUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()
	fail := func(status int, msg string) { writeJSON(w, status, map[string]string{"error": msg}) }

	self, err := s.docker.Self(ctx)
	if err != nil || self.ComposeProject == "" {
		fail(http.StatusBadRequest, "yrm_docker was not started with docker compose")
		return
	}
	images, err := s.docker.ListImages(ctx)
	if err != nil {
		fail(http.StatusBadGateway, err.Error())
		return
	}
	ref := docker.NormalizeRef(self.ImageRef)
	running, tagged := selfImages(images, self.ImageID, ref)
	if running != nil && len(running.RepoDigests) == 0 {
		fail(http.StatusBadRequest, "this image was built locally")
		return
	}
	digest, _, err := s.docker.CheckDigest(ctx, ref)
	if err != nil {
		log.Printf("[updates] %s: %v", ref, err)
		fail(http.StatusBadGateway, "could not reach the registry")
		return
	}
	// So that the Compose and Images pages say the same.
	if tagged != "" {
		if err := s.store.SaveImageUpdate(db.ImageUpdate{Ref: ref, RemoteDigest: digest, CheckedAt: time.Now().Unix(), LocalID: tagged}); err != nil {
			log.Printf("[updates] %v", err)
		}
	}

	out := map[string]any{"available": running == nil || !docker.HasDigest(running.RepoDigests, digest)}
	if out["available"] == true {
		labels, err := docker.RemoteLabels(ctx, ref, digest)
		if err != nil { // then the new version just has no name
			log.Printf("[updates] labels of %s: %v", ref, err)
		}
		if v := labels["org.opencontainers.image.version"]; releaseTagRE.MatchString(v) {
			out["version"] = v
		}
		out["name"], out["dir"] = self.ComposeProject, self.ComposeWorkingDir
		out["file"], _ = compose.FindComposeFile(self.ComposeWorkingDir)
	}
	writeJSON(w, http.StatusOK, out)
}

// selfImages finds the image yrm_docker runs on, and the ID its tag points to now: they
// differ when a newer image was pulled but the container was not recreated yet.
func selfImages(images []docker.ImageSummary, id, ref string) (running *docker.ImageSummary, tagged string) {
	for i := range images {
		if images[i].ID == id {
			running = &images[i]
		}
		if slices.ContainsFunc(images[i].RepoTags, func(t string) bool { return strings.EqualFold(docker.NormalizeRef(t), ref) }) {
			tagged = images[i].ID
		}
	}
	return running, tagged
}

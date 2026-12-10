package api

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"yrm_home/internal/db"
	"yrm_home/internal/docker"
)

// Manual image update check. Nothing runs in the background and nothing is pulled:
// "Check for Updates" asks each registry which digest a tag points to now, stores it,
// and the image / container lists compare it with what is on this host.

const updateCheckWorkers = 4

// checkableRefs lists the tags worth asking a registry about: pulled images only
// (locally built ones have no repo digest) and never <none>.
func checkableRefs(images []docker.ImageSummary) []string {
	seen := map[string]bool{}
	var refs []string
	for _, img := range images {
		if len(img.RepoDigests) == 0 {
			continue
		}
		for _, t := range img.RepoTags {
			if strings.HasPrefix(t, "<none>") || seen[t] {
				continue
			}
			seen[t] = true
			refs = append(refs, t)
		}
	}
	return refs
}

func (s *Server) handleImageUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	images, err := s.docker.ListImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	refs := checkableRefs(images)
	prev, _ := s.store.ListImageUpdates()

	results := make([]db.ImageUpdate, len(refs))
	var wg sync.WaitGroup
	sem := make(chan struct{}, updateCheckWorkers)
	now := time.Now().Unix()
	for i, ref := range refs {
		wg.Add(1)
		go func(i int, ref string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			rctx, rcancel := context.WithTimeout(ctx, 20*time.Second)
			defer rcancel()
			digest, err := s.docker.RemoteDigest(rctx, ref)
			if err != nil || digest == "" {
				// Keep what an earlier check learned; only flag this one as failed.
				old := prev[ref]
				msg := "No digest returned"
				if err != nil {
					msg = err.Error()
				}
				results[i] = db.ImageUpdate{Ref: ref, RemoteDigest: old.RemoteDigest, CheckedAt: old.CheckedAt, Error: msg}
				return
			}
			results[i] = db.ImageUpdate{Ref: ref, RemoteDigest: digest, CheckedAt: now}
		}(i, ref)
	}
	wg.Wait()

	failed := 0
	firstErr := ""
	for _, u := range results {
		if u.Error != "" {
			failed++
			if firstErr == "" {
				firstErr = u.Error
			}
		}
	}
	if err := s.store.SaveImageUpdates(results); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	// "Last checked" only moves when at least one registry answered.
	if len(refs) == 0 || failed < len(refs) {
		_ = s.store.SetImageUpdatesCheckedAt(now)
	} else {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": "Could not reach any registry: " + firstErr})
		return
	}

	s.annotateImages(ctx, images)
	available := 0
	for _, img := range images {
		if img.Update == "available" {
			available++
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"checked":     len(refs),
		"failed":      failed,
		"available":   available,
		"lastChecked": now,
	})
}

// annotateImages fills Update / UpdateError / LastUpdated from the stored check results.
func (s *Server) annotateImages(ctx context.Context, images []docker.ImageSummary) {
	results, _ := s.store.ListImageUpdates()
	for i := range images {
		img := &images[i]
		if len(img.RepoDigests) == 0 {
			if !strings.HasPrefix(img.RepoTags[0], "<none>") {
				img.Update = "local"
			}
			continue
		}
		img.LastUpdated = s.docker.ImageTagTime(ctx, img.ID)
		var available, current, failed bool
		for _, t := range img.RepoTags {
			u, ok := results[t]
			if !ok {
				continue
			}
			if u.Error != "" {
				failed = true
				img.UpdateError = u.Error
				continue
			}
			if u.RemoteDigest == "" {
				continue
			}
			// Pulled again after the check → whatever we learned then is stale.
			if docker.HasDigest(img.RepoDigests, u.RemoteDigest) || img.LastUpdated > u.CheckedAt {
				current = true
			} else {
				available = true
			}
		}
		switch {
		case available:
			img.Update = "available"
		case failed:
			img.Update = "failed"
		case current:
			img.Update = "current"
		}
	}
}

// annotateContainers marks containers whose image has a newer version: either the
// last check found one, or a newer image was already pulled and the tag moved on
// (Docker then shows the container's image as a bare sha256 ID).
func (s *Server) annotateContainers(ctx context.Context, list []docker.ContainerSummary) {
	results, _ := s.store.ListImageUpdates()
	var byID map[string]docker.ImageSummary
	for i := range list {
		c := &list[i]
		if strings.HasPrefix(c.Image, "sha256:") {
			c.UpdateAvailable = true
			continue
		}
		u, ok := results[docker.NormalizeRef(c.Image)]
		if !ok || u.Error != "" || u.RemoteDigest == "" {
			continue
		}
		if byID == nil {
			byID = map[string]docker.ImageSummary{}
			if images, err := s.docker.ListImages(ctx); err == nil {
				for _, img := range images {
					byID[img.ID] = img
				}
			}
		}
		img, ok := byID[c.ImageID]
		if !ok || len(img.RepoDigests) == 0 || docker.HasDigest(img.RepoDigests, u.RemoteDigest) {
			continue
		}
		if s.docker.ImageTagTime(ctx, img.ID) > u.CheckedAt {
			continue
		}
		c.UpdateAvailable = true
	}
}

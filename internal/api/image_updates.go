package api

import (
	"context"
	"encoding/json"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yrm_home/internal/db"
	"yrm_home/internal/docker"
)

// Manual image update check. Nothing runs in the background and nothing is pulled:
// "Check for Updates" asks each registry which digest a tag points to now, stores it,
// and the image / container lists compare it with what is on this host.
// Only images used by a container are checked: an unused image gets cleaned up, not updated.

const (
	updateCheckWorkers = 8
	updateCheckTimeout = 20 * time.Second
)

// checkableRefs lists the tags worth asking a registry about: pulled images (locally
// built ones have no repo digest) that some container uses, never <none>. The map
// gives the local image each tag points to now.
func checkableRefs(images []docker.ImageSummary, inUse map[string]bool) ([]string, map[string]string) {
	seen := map[string]string{}
	var refs []string
	for _, img := range images {
		if len(img.RepoDigests) == 0 || !inUse[img.ID] {
			continue
		}
		for _, t := range img.RepoTags {
			if _, dup := seen[t]; dup || strings.HasPrefix(t, "<none>") {
				continue
			}
			seen[t] = img.ID
			refs = append(refs, t)
		}
	}
	return refs, seen
}

// handleImageUpdateCheck streams one JSON object per line:
// {"total":n} first, {"done":i} after each reference, then {"result":{...}} or {"error":"..."}.
func (s *Server) handleImageUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	images, err := s.docker.ListImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	containers, err := s.docker.ListContainers(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	inUse := map[string]bool{}
	for _, c := range containers {
		inUse[c.ImageID] = true
	}
	refs, localID := checkableRefs(images, inUse)
	prev, _ := s.store.ListImageUpdates()

	w.Header().Set("Content-Type", "application/x-ndjson")
	w.Header().Set("Cache-Control", "no-store")
	flusher, _ := w.(http.Flusher)
	var outMu sync.Mutex
	send := func(v any) {
		outMu.Lock()
		defer outMu.Unlock()
		_ = json.NewEncoder(w).Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	send(map[string]int{"total": len(refs)})

	started := time.Now()
	results := make([]db.ImageUpdate, len(refs))
	took := make([]time.Duration, len(refs))
	via := make([]string, len(refs))
	var wg sync.WaitGroup
	var doneCount atomic.Int32
	sem := make(chan struct{}, updateCheckWorkers)
	now := time.Now().Unix()
	for i, ref := range refs {
		wg.Add(1)
		go func(i int, ref string) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			t0 := time.Now()
			rctx, rcancel := context.WithTimeout(ctx, updateCheckTimeout)
			digest, how, err := s.docker.CheckDigest(rctx, ref)
			timedOut := rctx.Err() == context.DeadlineExceeded
			rcancel()
			took[i] = time.Since(t0)
			via[i] = how
			if err != nil {
				// Keep what an earlier check learned; only flag this one as failed.
				old := prev[ref]
				msg := err.Error()
				if timedOut {
					msg = "The registry did not answer in time"
				}
				log.Printf("[updates] %s failed via %s after %.1fs: %v", ref, how, took[i].Seconds(), err)
				results[i] = db.ImageUpdate{Ref: ref, RemoteDigest: old.RemoteDigest, CheckedAt: old.CheckedAt, Error: msg, LocalID: old.LocalID}
			} else {
				results[i] = db.ImageUpdate{Ref: ref, RemoteDigest: digest, CheckedAt: now, LocalID: localID[ref]}
			}
			send(map[string]int32{"done": doneCount.Add(1)})
		}(i, ref)
	}
	wg.Wait()

	failed := 0
	firstErr := ""
	slowest := -1
	daemonCount := 0
	for i, u := range results {
		if u.Error != "" {
			failed++
			if firstErr == "" {
				firstErr = u.Error
			}
		}
		if via[i] == "daemon" {
			daemonCount++
		}
		if slowest < 0 || took[i] > took[slowest] {
			slowest = i
		}
	}
	if slowest >= 0 {
		log.Printf("[updates] %d images in %.1fs (direct %d, daemon %d), %d failed, slowest: %s %.1fs",
			len(refs), time.Since(started).Seconds(), len(refs)-daemonCount, daemonCount, failed, refs[slowest], took[slowest].Seconds())
	}
	if err := s.store.SaveImageUpdates(results); err != nil {
		send(map[string]string{"error": err.Error()})
		return
	}
	// "Last checked" only moves when at least one registry answered.
	if len(refs) > 0 && failed == len(refs) {
		send(map[string]string{"error": "Could not reach any registry: " + firstErr})
		return
	}
	_ = s.store.SetImageUpdatesCheckedAt(now)

	s.annotateImages(ctx, images)
	available := 0
	for _, img := range images {
		if img.Update == "available" {
			available++
		}
	}
	send(map[string]any{"result": map[string]any{
		"checked":     len(refs),
		"failed":      failed,
		"available":   available,
		"lastChecked": now,
	}})
}

// A check result is about the local image the tag pointed to at the time. If the tag
// now points to another image, it was pulled since (Compose update, self-update, a
// manual pull…) and the old answer says nothing about it: count it as current.
// (Docker's LastTagTime cannot be used for this: the containerd image store leaves it empty.)
func staleResult(u db.ImageUpdate, imageID string) bool {
	return u.LocalID != "" && u.LocalID != imageID
}

// annotateImages fills Update / UpdateError from the stored check results.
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
			if docker.HasDigest(img.RepoDigests, u.RemoteDigest) || staleResult(u, img.ID) {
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
		if !ok || len(img.RepoDigests) == 0 || docker.HasDigest(img.RepoDigests, u.RemoteDigest) || staleResult(u, img.ID) {
			continue
		}
		c.UpdateAvailable = true
	}
}

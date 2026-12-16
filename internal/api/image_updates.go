package api

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
)

// Image update check. Nothing is pulled: "Check for Updates" (or the daily check, only
// when that notification is switched on) asks each registry which digest a tag points
// to now, stores it, and the image / container lists compare it with this host.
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
// updateCheckResult sums up one check; Available lists the tags with a newer version.
type updateCheckResult struct {
	Checked     int
	Failed      int
	Available   []string
	LastChecked int64
}

// runImageUpdateCheck asks the registries about every tag in use. onTotal runs once
// the list is known, onDone after each tag (both may be nil).
func (s *Server) runImageUpdateCheck(ctx context.Context, onTotal func(int), onDone func(int32)) (updateCheckResult, error) {
	var res updateCheckResult
	images, err := s.docker.ListImages(ctx)
	if err != nil {
		return res, err
	}
	containers, err := s.docker.ListContainers(ctx)
	if err != nil {
		return res, err
	}
	inUse := map[string]bool{}
	for _, c := range containers {
		inUse[c.ImageID] = true
	}
	refs, localID := checkableRefs(images, inUse)
	prev, _ := s.store.ListImageUpdates()
	if onTotal != nil {
		onTotal(len(refs))
	}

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
			n := doneCount.Add(1)
			if onDone != nil {
				onDone(n)
			}
		}(i, ref)
	}
	wg.Wait()

	firstErr := ""
	slowest := -1
	daemonCount := 0
	for i, u := range results {
		if u.Error != "" {
			res.Failed++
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
			len(refs), time.Since(started).Seconds(), len(refs)-daemonCount, daemonCount, res.Failed, refs[slowest], took[slowest].Seconds())
	}
	res.Checked = len(refs)
	if err := s.store.SaveImageUpdates(results); err != nil {
		return res, err
	}
	// "Last checked" only moves when at least one registry answered.
	if len(refs) > 0 && res.Failed == len(refs) {
		return res, errors.New("Could not reach any registry: " + firstErr)
	}
	_ = s.store.SetImageUpdatesCheckedAt(now)
	res.LastChecked = now

	s.annotateImages(ctx, images)
	for _, img := range images {
		if img.Update != "available" {
			continue
		}
		for _, tag := range img.RepoTags {
			if tag != "<none>:<none>" {
				res.Available = append(res.Available, tag)
			}
		}
	}
	return res, nil
}

func (s *Server) handleImageUpdateCheck(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 2*time.Minute)
	defer cancel()

	flusher, _ := w.(http.Flusher)
	var outMu sync.Mutex
	streaming := false
	send := func(v any) {
		outMu.Lock()
		defer outMu.Unlock()
		_ = json.NewEncoder(w).Encode(v)
		if flusher != nil {
			flusher.Flush()
		}
	}
	res, err := s.runImageUpdateCheck(ctx, func(total int) {
		streaming = true
		w.Header().Set("Content-Type", "application/x-ndjson")
		w.Header().Set("Cache-Control", "no-store")
		send(map[string]int{"total": total})
	}, func(done int32) {
		send(map[string]int32{"done": done})
	})
	if err != nil {
		if !streaming {
			writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
			return
		}
		send(map[string]string{"error": err.Error()})
		return
	}
	send(map[string]any{"result": map[string]any{
		"checked":     res.Checked,
		"failed":      res.Failed,
		"available":   len(res.Available),
		"lastChecked": res.LastChecked,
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
// (Docker then shows the container's image as a bare sha256 ID). It also marks the
// ones that were stopped on purpose.
func (s *Server) annotateContainers(ctx context.Context, list []docker.ContainerSummary) {
	results, _ := s.store.ListImageUpdates()
	var byID map[string]docker.ImageSummary
	for i := range list {
		c := &list[i]
		c.ManualStop = s.stops.Has(c.ID)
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

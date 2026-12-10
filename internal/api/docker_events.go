package api

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"yrm_docker/internal/docker"
)

// handleDockerEvents tells an open Docker window that something changed
// (container started/stopped, image pulled, network created…), so it can
// refresh quietly. Server-Sent Events: "change" (debounced), plus keep-alives.
func (s *Server) handleDockerEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)
	flusher.Flush()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	changed := make(chan struct{}, 1)
	go func() {
		defer cancel()
		_ = s.docker.StreamEvents(ctx, func(ev docker.Event) {
			if !ev.Relevant() {
				return
			}
			select {
			case changed <- struct{}{}:
			default:
			}
		})
	}()

	keepAlive := time.NewTicker(25 * time.Second)
	defer keepAlive.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		case <-changed:
			// Bursts (compose up = many events) collapse into one refresh.
			select {
			case <-ctx.Done():
				return
			case <-time.After(500 * time.Millisecond):
			}
			select {
			case <-changed:
			default:
			}
			if _, err := fmt.Fprint(w, "event: change\ndata: {}\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

package notify

import (
	"sync"
	"time"

	"yrm_docker/internal/docker"
)

// Stops remembers which containers were stopped on purpose. Docker only keeps the
// exit code, and many programs exit with an error code when told to stop.
type Stops struct {
	mu      sync.Mutex
	killed  map[string]time.Time // container ID → last kill
	stopped map[string]bool      // container ID
	save    func(id string, stopped bool)
}

// NewStops starts from the stored IDs; save is called for every change.
func NewStops(ids []string, save func(id string, stopped bool)) *Stops {
	s := &Stops{killed: map[string]time.Time{}, stopped: map[string]bool{}, save: save}
	for _, id := range ids {
		s.stopped[id] = true
	}
	return s
}

func (s *Stops) set(id string, stopped bool) {
	if s.stopped[id] == stopped {
		return
	}
	if stopped {
		s.stopped[id] = true
	} else {
		delete(s.stopped, id)
	}
	s.save(id, stopped)
}

func (s *Stops) Event(ev docker.Event, now time.Time) {
	if ev.Type != "container" {
		return
	}
	id := ev.Actor.ID
	s.mu.Lock()
	defer s.mu.Unlock()
	switch ev.Action {
	case "kill":
		s.killed[id] = now
	case "die":
		k, ok := s.killed[id]
		delete(s.killed, id)
		s.set(id, ok && now.Sub(k) < killGrace)
	case "stop":
		// Also covers what "kill" + "die" miss: a slow shutdown, and stopping a
		// container that was waiting for its next restart.
		s.set(id, true)
	case "start", "destroy":
		delete(s.killed, id)
		s.set(id, false)
	}
}

// Sync drops containers that were started or removed while nobody was watching.
func (s *Stops) Sync(list []docker.ContainerSummary) {
	down := map[string]bool{}
	for _, c := range list {
		down[c.ID] = c.State == "exited"
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for id := range s.stopped {
		if !down[id] {
			s.set(id, false)
		}
	}
}

func (s *Stops) Has(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.stopped[id]
}

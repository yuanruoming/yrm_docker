package notify

import (
	"testing"
	"time"

	"yrm_docker/internal/docker"
)

func TestStops(t *testing.T) {
	stored := map[string]bool{}
	save := func(id string, stopped bool) {
		if stopped {
			stored[id] = true
		} else {
			delete(stored, id)
		}
	}
	s := NewStops(nil, save)
	check := func(step string, want bool) {
		t.Helper()
		if s.Has("a1") != want || stored["a1"] != want {
			t.Fatalf("%s: has %v, stored %v, want %v", step, s.Has("a1"), stored["a1"], want)
		}
	}
	at := func(sec int) time.Time { return t0.Add(time.Duration(sec) * time.Second) }

	s.Event(ev("kill", "a1", "whoami", "signal", "15"), at(0))
	s.Event(ev("die", "a1", "whoami", "exitCode", "2"), at(1))
	check("stopped", true)
	s.Event(ev("stop", "a1", "whoami"), at(1))
	s.Event(ev("start", "a1", "whoami"), at(5))
	check("started again", false)
	s.Event(ev("die", "a1", "whoami", "exitCode", "2"), at(6))
	check("crashed right after a restart", false)

	s.Event(ev("stop", "a1", "whoami"), at(8))
	check("stopped while waiting to restart", true)

	s = NewStops([]string{"a1"}, save)
	check("after a panel restart", true)
	s.Sync([]docker.ContainerSummary{{ID: "a1", State: "exited"}})
	check("still stopped", true)
	s.Sync([]docker.ContainerSummary{{ID: "a1", State: "running"}})
	check("started while not watching", false)

	s.Event(ev("stop", "a1", "whoami"), at(20))
	s.Event(ev("destroy", "a1", "whoami"), at(21))
	check("removed", false)
}

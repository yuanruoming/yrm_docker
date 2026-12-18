package notify

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yrm_docker/internal/docker"
)

func ev(action, id, name string, attrs ...string) docker.Event {
	var e docker.Event
	e.Type = "container"
	e.Action = action
	e.Actor.ID = id
	e.Actor.Attributes = map[string]string{"name": name, "com.docker.compose.project": "kuma"}
	for i := 0; i+1 < len(attrs); i += 2 {
		e.Actor.Attributes[attrs[i]] = attrs[i+1]
	}
	return e
}

func titles(ms []Message) string {
	var out []string
	for _, m := range ms {
		out = append(out, m.Title)
	}
	return strings.Join(out, "; ")
}

var t0 = time.Date(2026, 12, 11, 12, 0, 0, 0, time.UTC)

func TestCrashNotifies(t *testing.T) {
	tr := NewTracker()
	got := tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0, DefaultPrefs())
	if titles(got) != "🔴 kuma crashed" || !strings.Contains(got[0].Detail, "Exit code 1 · project kuma") {
		t.Fatalf("got %+v", got)
	}
}

func TestStopIsNotACrash(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	tr.Event(ev("kill", "a1", "kuma", "signal", "15"), t0, p)
	if got := tr.Event(ev("die", "a1", "kuma", "exitCode", "143"), t0.Add(2*time.Second), p); len(got) != 0 {
		t.Fatalf("stop announced: %+v", got)
	}
	// Long after the kill, an exit is the container's own doing again.
	if got := tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0.Add(5*time.Minute), p); len(got) != 1 {
		t.Fatalf("crash after old kill not announced: %+v", got)
	}
}

func TestCleanExitIsNotACrash(t *testing.T) {
	tr := NewTracker()
	if got := tr.Event(ev("die", "a1", "job", "exitCode", "0"), t0, DefaultPrefs()); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestOutOfMemory(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	tr.Event(ev("oom", "a1", "kuma"), t0, p)
	got := tr.Event(ev("die", "a1", "kuma", "exitCode", "137"), t0, p)
	if len(got) != 1 || !strings.HasPrefix(got[0].Detail, "Out of memory") {
		t.Fatalf("got %+v", got)
	}
}

func TestRestartLoopAndCooldown(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	var all []string
	for i := 0; i < 6; i++ {
		now := t0.Add(time.Duration(i) * time.Minute)
		tr.Event(ev("start", "a1", "kuma"), now, p)
		if got := tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), now.Add(10*time.Second), p); len(got) > 0 {
			all = append(all, titles(got))
		}
	}
	want := "🔴 kuma crashed|🔁 kuma keeps crashing"
	if strings.Join(all, "|") != want {
		t.Fatalf("got %q, want %q", strings.Join(all, "|"), want)
	}
}

func TestCrashOffStillTracksLoop(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	p.Crash = false
	var n int
	for i := 0; i < 3; i++ {
		n += len(tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0.Add(time.Duration(i)*time.Minute), p))
	}
	if n != 1 {
		t.Fatalf("want only the loop message, got %d", n)
	}
}

func TestRecovered(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0, p)
	tr.Event(ev("start", "a1", "kuma"), t0.Add(5*time.Second), p)
	running := []docker.ContainerSummary{{Name: "kuma", State: "running", Status: "Up 1 minute"}}
	if got := tr.Check(running, t0.Add(30*time.Second), p); len(got) != 0 {
		t.Fatalf("recovered too early: %+v", got)
	}
	got := tr.Check(running, t0.Add(70*time.Second), p)
	if titles(got) != "🟢 kuma is running again" {
		t.Fatalf("got %+v", got)
	}
	if tr.Pending() {
		t.Fatal("problem still open")
	}
}

func TestGoneContainerIsForgotten(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0, p)
	if got := tr.Check(nil, t0.Add(time.Hour), p); len(got) != 0 || tr.Pending() {
		t.Fatalf("got %+v, pending %v", got, tr.Pending())
	}
}

func TestUnhealthyAndBack(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	got := tr.Event(ev("health_status: unhealthy", "a1", "kuma"), t0, p)
	if titles(got) != "🟠 kuma is unhealthy" {
		t.Fatalf("got %+v", got)
	}
	// Repeats inside the cooldown are quiet.
	if got := tr.Event(ev("health_status: unhealthy", "a1", "kuma"), t0.Add(time.Minute), p); len(got) != 0 {
		t.Fatalf("repeat announced: %+v", got)
	}
	got = tr.Event(ev("health_status: healthy", "a1", "kuma"), t0.Add(2*time.Minute), p)
	if titles(got) != "🟢 kuma is healthy again" {
		t.Fatalf("got %+v", got)
	}
}

func TestNoRecoveryMessageWhenProblemWasNotSent(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	p.Unhealthy = false
	tr.Event(ev("health_status: unhealthy", "a1", "kuma"), t0, p)
	if got := tr.Event(ev("health_status: healthy", "a1", "kuma"), t0.Add(time.Minute), p); len(got) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestDiskWatch(t *testing.T) {
	var d DiskWatch
	p := DefaultPrefs()
	steps := []struct {
		pct  float64
		want bool
	}{{80, false}, {91, true}, {95, false}, {88, false}, {92, false}, {70, false}, {93, true}}
	for i, s := range steps {
		if got := d.Check("/docker", s.pct, 1<<30, p) != nil; got != s.want {
			t.Fatalf("step %d (%.0f%%): got %v, want %v", i, s.pct, got, s.want)
		}
	}
}

func TestTelegram(t *testing.T) {
	var sent map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/botGOOD/sendMessage":
			_ = json.NewDecoder(r.Body).Decode(&sent)
			_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
		case "/botGOOD/getUpdates":
			_, _ = w.Write([]byte(`{"ok":true,"result":[{"update_id":1,"message":{"chat":{"id":42,"first_name":"Ruo","last_name":"Ming"}}},{"update_id":2,"my_chat_member":{}}]}`))
		default:
			w.WriteHeader(http.StatusUnauthorized)
			_, _ = w.Write([]byte(`{"ok":false,"description":"Unauthorized"}`))
		}
	}))
	defer srv.Close()
	old := TelegramAPI
	TelegramAPI = srv.URL
	defer func() { TelegramAPI = old }()
	ctx := context.Background()

	if err := Send(ctx, "GOOD", "42", "hello"); err != nil || sent["text"] != "hello" || sent["chat_id"] != "42" {
		t.Fatalf("send: %v %+v", err, sent)
	}
	chat, err := DetectChat(ctx, "GOOD")
	if err != nil || chat.ID != "42" || chat.Name != "Ruo Ming" {
		t.Fatalf("detect: %+v %v", chat, err)
	}
	if err := Send(ctx, "BAD", "42", "x"); err == nil || !strings.Contains(err.Error(), "not valid") {
		t.Fatalf("bad token: %v", err)
	}
}

func TestHelperContainersIgnored(t *testing.T) {
	tr := NewTracker()
	got := tr.Event(ev("health_status: unhealthy", "h1", "yrm_docker-updater-1", docker.HelperLabel, "helper"), t0, DefaultPrefs())
	got = append(got, tr.Event(ev("die", "h1", "yrm_docker-updater-1", docker.HelperLabel, "helper", "exitCode", "1"), t0, DefaultPrefs())...)
	if len(got) != 0 {
		t.Fatalf("helper reported: %s", titles(got))
	}
}

func TestCrashRightAfterRestart(t *testing.T) {
	tr := NewTracker()
	p := DefaultPrefs()
	tr.Event(ev("kill", "a1", "kuma", "signal", "15"), t0, p)
	if got := tr.Event(ev("die", "a1", "kuma", "exitCode", "143"), t0.Add(time.Second), p); len(got) != 0 {
		t.Fatalf("restart announced: %+v", got)
	}
	tr.Event(ev("start", "a1", "kuma"), t0.Add(2*time.Second), p)
	if got := tr.Event(ev("die", "a1", "kuma", "exitCode", "1"), t0.Add(10*time.Second), p); titles(got) != "🔴 kuma crashed" {
		t.Fatalf("got %+v", got)
	}
}

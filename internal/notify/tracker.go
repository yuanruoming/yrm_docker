package notify

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"

	"yrm_docker/internal/docker"
)

// Prefs says which kinds of notification are on.
type Prefs struct {
	Crash     bool `json:"crash"`
	Unhealthy bool `json:"unhealthy"`
	Restart   bool `json:"restart"`
	Recovered bool `json:"recovered"`
	Disk      bool `json:"disk"`
	Updates   bool `json:"updates"`
	Backup    bool `json:"backup"` // a scheduled one failed
}

// DefaultPrefs: every problem on, daily update check off.
func DefaultPrefs() Prefs {
	return Prefs{Crash: true, Unhealthy: true, Restart: true, Recovered: true, Disk: true, Backup: true}
}

// Message is one notification: a title line and an optional detail line.
type Message struct {
	Title  string
	Detail string
	// Set on messages about a failing container: whose log explains it, and up to when.
	Container string
	At        time.Time
	Log       string // end of that log, when it is sent along
}

func (m Message) Text() string {
	if m.Detail == "" {
		return m.Title
	}
	return m.Title + "\n" + m.Detail
}

const (
	// A stop, restart, recreate or `compose down` sends "kill" before "die";
	// a die without one shortly before is the container's own doing.
	killGrace = 60 * time.Second
	// The same container + kind is announced at most once per cooldown.
	cooldown = 10 * time.Minute
	// This many crashes inside loopWindow is a restart loop (one message per loopCooldown).
	loopCrashes  = 3
	loopWindow   = 10 * time.Minute
	loopCooldown = 30 * time.Minute
	// A crashed container counts as recovered once it has kept running this long.
	recoverAfter = 60 * time.Second
)

type problem struct {
	kind      string // crash | unhealthy
	project   string
	notified  bool      // a message went out, so a "running again" one makes sense
	startedAt time.Time // last start after the problem (crash only)
}

// Tracker turns Docker events into notifications. Containers are keyed by name,
// which survives a recreate; kill events by ID. Safe for concurrent use.
type Tracker struct {
	mu       sync.Mutex
	killed   map[string]time.Time   // container ID → last kill
	oom      map[string]time.Time   // container ID → last out-of-memory event
	crashes  map[string][]time.Time // name → recent crashes
	problems map[string]*problem    // name → open problem
	sent     map[string]time.Time   // name|kind → last message
}

func NewTracker() *Tracker {
	return &Tracker{
		killed:   map[string]time.Time{},
		oom:      map[string]time.Time{},
		crashes:  map[string][]time.Time{},
		problems: map[string]*problem{},
		sent:     map[string]time.Time{},
	}
}

func (t *Tracker) allow(key string, every time.Duration, now time.Time) bool {
	if last, ok := t.sent[key]; ok && now.Sub(last) < every {
		return false
	}
	t.sent[key] = now
	return true
}

func projectNote(project string) string {
	if project == "" {
		return ""
	}
	return " · project " + project
}

// Event handles one Docker event and returns what to send (usually nothing).
func (t *Tracker) Event(ev docker.Event, now time.Time, p Prefs) []Message {
	if ev.Type != "container" || ev.Attr(docker.HelperLabel) != "" {
		return nil
	}
	id := ev.Actor.ID
	name := ev.Attr("name")
	project := ev.Attr("com.docker.compose.project")
	at := now
	if ev.TimeNano > 0 {
		at = time.Unix(0, ev.TimeNano)
	}
	t.mu.Lock()
	defer t.mu.Unlock()

	switch ev.Action {
	case "kill":
		t.killed[id] = now
	case "oom":
		t.oom[id] = now
	case "destroy":
		delete(t.killed, id)
		delete(t.oom, id)
	case "start":
		// A restart: what happens from here on is no longer part of the stop.
		delete(t.killed, id)
		delete(t.oom, id)
		if pr := t.problems[name]; pr != nil && pr.kind == "crash" {
			pr.startedAt = now
		}
	case "die":
		return t.die(id, name, project, ev.Attr("exitCode"), now, at, p)
	case "health_status: unhealthy":
		pr := t.problems[name]
		if pr == nil || pr.kind != "unhealthy" {
			pr = &problem{kind: "unhealthy", project: project}
			t.problems[name] = pr
		}
		if p.Unhealthy && t.allow(name+"|unhealthy", cooldown, now) {
			pr.notified = true
			return []Message{{Title: "🟠 " + name + " is unhealthy", Detail: "Its health check is failing" + projectNote(project), Container: id, At: at}}
		}
	case "health_status: healthy":
		if pr := t.problems[name]; pr != nil && pr.kind == "unhealthy" {
			delete(t.problems, name)
			if pr.notified && p.Recovered {
				return []Message{{Title: "🟢 " + name + " is healthy again", Detail: strings.TrimPrefix(projectNote(pr.project), " · ")}}
			}
		}
	}
	return nil
}

func (t *Tracker) die(id, name, project, exitCode string, now, at time.Time, p Prefs) []Message {
	if k, ok := t.killed[id]; ok && now.Sub(k) < killGrace {
		return nil // stopped on purpose (by you, compose, an update…)
	}
	oom := false
	if o, ok := t.oom[id]; ok && now.Sub(o) < killGrace {
		oom = true
	}
	if exitCode == "0" && !oom {
		return nil // finished normally
	}

	recent := t.crashes[name][:0]
	for _, c := range t.crashes[name] {
		if now.Sub(c) < loopWindow {
			recent = append(recent, c)
		}
	}
	recent = append(recent, now)
	t.crashes[name] = recent

	pr := t.problems[name]
	if pr == nil || pr.kind != "crash" {
		pr = &problem{kind: "crash", project: project}
		t.problems[name] = pr
	}
	pr.startedAt = time.Time{}

	reason := "Exit code " + exitCode
	if oom {
		reason = "Out of memory"
	}
	if len(recent) >= loopCrashes {
		if p.Restart && t.allow(name+"|loop", loopCooldown, now) {
			pr.notified = true
			return []Message{{
				Title:     "🔁 " + name + " keeps crashing",
				Detail:    fmt.Sprintf("%d times in %d minutes · %s%s", len(recent), int(loopWindow.Minutes()), reason, projectNote(project)),
				Container: id, At: at,
			}}
		}
		return nil
	}
	if p.Crash && t.allow(name+"|crash", cooldown, now) {
		pr.notified = true
		return []Message{{Title: "🔴 " + name + " crashed", Detail: reason + projectNote(project), Container: id, At: at}}
	}
	return nil
}

// Pending reports whether a crashed container is waiting to be seen running again.
func (t *Tracker) Pending() bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	for _, pr := range t.problems {
		if pr.kind == "crash" {
			return true
		}
	}
	return false
}

// Check looks at the current containers: a crashed one that has kept running for a
// minute is announced as recovered; problems of containers that are gone are dropped.
func (t *Tracker) Check(list []docker.ContainerSummary, now time.Time, p Prefs) []Message {
	byName := map[string]docker.ContainerSummary{}
	for _, c := range list {
		byName[c.Name] = c
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	var names []string
	for n := range t.problems {
		names = append(names, n)
	}
	sort.Strings(names)
	var out []Message
	for _, name := range names {
		pr := t.problems[name]
		c, ok := byName[name]
		if !ok {
			delete(t.problems, name)
			continue
		}
		if pr.kind != "crash" || pr.startedAt.IsZero() || now.Sub(pr.startedAt) < recoverAfter {
			continue
		}
		if c.State != "running" || strings.Contains(c.Status, "unhealthy") || strings.Contains(c.Status, "starting") {
			continue
		}
		delete(t.problems, name)
		if pr.notified && p.Recovered {
			out = append(out, Message{Title: "🟢 " + name + " is running again", Detail: strings.TrimPrefix(projectNote(pr.project), " · ")})
		}
	}
	return out
}

// DiskWatch announces a disk crossing the threshold once, and again only after
// it has dropped back below the reset level.
type DiskWatch struct {
	mu   sync.Mutex
	full map[string]bool
}

const (
	DiskThreshold = 90.0
	diskReset     = 85.0
)

func (d *DiskWatch) Check(path string, usedPct float64, freeBytes uint64, p Prefs) *Message {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.full == nil {
		d.full = map[string]bool{}
	}
	switch {
	case usedPct >= DiskThreshold && !d.full[path]:
		d.full[path] = true
		if p.Disk {
			return &Message{
				Title:  fmt.Sprintf("💾 Disk %.0f%% full", usedPct),
				Detail: fmt.Sprintf("%s free on the disk of %s", formatBytes(freeBytes), path),
			}
		}
	case usedPct < diskReset:
		d.full[path] = false
	}
	return nil
}

func formatBytes(n uint64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := uint64(unit), 0
	for m := n / unit; m >= unit; m /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %cB", float64(n)/float64(div), "KMGTPE"[exp])
}

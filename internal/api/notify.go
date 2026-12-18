package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"yrm_docker/internal/db"
	"yrm_docker/internal/docker"
	"yrm_docker/internal/notify"
)

// Problem notifications (Settings › Notifications). A watcher follows Docker events
// and sends a Telegram message when a container crashes, turns unhealthy, keeps
// restarting or recovers; it also watches disk space and, only if switched on, runs
// the image update check once a day. It never changes anything on the host.

type notifyConfig struct {
	Enabled  bool         `json:"enabled"` // the on/off switch; token and chat stay when off
	Token    string       `json:"token"`
	ChatID   string       `json:"chatId"`
	ChatName string       `json:"chatName"`
	Events   notify.Prefs `json:"events"`
	Logs     bool         `json:"logs"` // send the last log lines along; off by default, logs can hold secrets
}

func (c notifyConfig) enabled() bool {
	return c.Enabled && strings.TrimSpace(c.Token) != "" && strings.TrimSpace(c.ChatID) != ""
}

type notifier struct {
	s       *Server
	mu      sync.RWMutex
	cfg     notifyConfig
	tracker *notify.Tracker
	disk    notify.DiskWatch
}

func newStops(store *db.Store) *notify.Stops {
	ids, err := store.StoppedContainers()
	if err != nil {
		log.Printf("[docker] stopped containers not loaded: %v", err)
	}
	return notify.NewStops(ids, func(id string, stopped bool) {
		if err := store.SetContainerStopped(id, stopped); err != nil {
			log.Printf("[docker] stopped container not saved: %v", err)
		}
	})
}

func newNotifier(s *Server) *notifier {
	n := &notifier{s: s, tracker: notify.NewTracker()}
	n.cfg = loadNotifyConfig(s.store)
	return n
}

func loadNotifyConfig(store *db.Store) notifyConfig {
	// Enabled defaults to true so a config saved before the switch existed stays on.
	cfg := notifyConfig{Enabled: true, Events: notify.DefaultPrefs()}
	if raw := store.GetSetting(db.NotifyConfigKey); raw != "" {
		_ = json.Unmarshal([]byte(raw), &cfg)
	}
	return cfg
}

func (n *notifier) config() notifyConfig {
	n.mu.RLock()
	defer n.mu.RUnlock()
	return n.cfg
}

func (n *notifier) setConfig(cfg notifyConfig) {
	n.mu.Lock()
	n.cfg = cfg
	n.mu.Unlock()
}

func (n *notifier) send(msgs ...notify.Message) {
	cfg := n.config()
	if !cfg.enabled() {
		return
	}
	for _, m := range msgs {
		go func(m notify.Message) {
			ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
			defer cancel()
			if cfg.Logs && m.Container != "" {
				m.Log = n.lastLog(ctx, m)
			}
			if err := notify.SendMessage(ctx, cfg.Token, cfg.ChatID, m); err != nil {
				log.Printf("[notify] %q not sent: %v", m.Title, err)
				return
			}
			log.Printf("[notify] sent: %s", m.Title)
		}(m)
	}
}

// lastLog never holds a message up for long: without a log it is sent as it is.
func (n *notifier) lastLog(ctx context.Context, m notify.Message) string {
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	raw, err := n.s.docker.LastLogs(ctx, m.Container, 50, m.At) // more than shown: blank lines are dropped
	if err != nil {
		log.Printf("[notify] log for %q not read: %v", m.Title, err)
	}
	return notify.Excerpt(raw)
}

func (n *notifier) run() {
	go n.watchEvents()
	go n.periodic()
}

// watchEvents always follows Docker events, to know which containers were stopped
// on purpose; messages are only sent while notifications are on.
func (n *notifier) watchEvents() {
	failing := false
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if list, err := n.s.docker.ListContainers(ctx); err == nil {
			n.s.stops.Sync(list)
		}
		cancel()
		err := n.s.docker.StreamEvents(context.Background(), func(ev docker.Event) {
			now := time.Now()
			n.s.stops.Event(ev, now)
			if cfg := n.config(); cfg.enabled() {
				n.send(n.tracker.Event(ev, now, cfg.Events)...)
			}
		})
		if err != nil && !failing {
			log.Printf("[docker] events unavailable, retrying: %v", err)
		}
		failing = err != nil
		time.Sleep(10 * time.Second)
	}
}

// periodic: recovery checks every 30s, disk every 10 minutes, the daily update
// check (when switched on) looked at every hour.
func (n *notifier) periodic() {
	tick := time.NewTicker(30 * time.Second)
	defer tick.Stop()
	var lastDisk, lastUpdates time.Time
	start := time.Now()
	for range tick.C {
		cfg := n.config()
		if !cfg.enabled() {
			continue
		}
		now := time.Now()
		if n.tracker.Pending() {
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			list, err := n.s.docker.ListContainers(ctx)
			cancel()
			if err == nil {
				n.send(n.tracker.Check(list, now, cfg.Events)...)
			}
		}
		if now.Sub(lastDisk) >= 10*time.Minute {
			lastDisk = now
			n.checkDisk(cfg)
		}
		if cfg.Events.Updates && now.Sub(start) > 2*time.Minute && now.Sub(lastUpdates) >= time.Hour {
			lastUpdates = now
			n.dailyUpdates()
		}
	}
}

// checkDisk looks at the disks holding the data folder, the stack roots and the Files locations
// (inside the container those are mounts from the host).
func (n *notifier) checkDisk(cfg notifyConfig) {
	dockerPaths := 1 + len(n.s.compose.Roots)
	paths := append([]string{n.s.store.DataDir}, n.s.compose.Roots...)
	paths = append(paths, n.s.files.Roots...)
	seen := map[[2]uint64]bool{}
	for i, p := range paths {
		total, free, err := diskSpace(p)
		if err != nil || total == 0 {
			continue
		}
		key := [2]uint64{total, free / (1 << 26)} // same filesystem → same numbers
		if seen[key] {
			continue
		}
		seen[key] = true
		used := float64(total-free) / float64(total) * 100
		if m := n.disk.Check(p, used, free, cfg.Events); m != nil {
			if i < dockerPaths {
				m.Detail += " · Docker › Overview › Clean Up can free space"
			}
			n.send(*m)
		}
	}
}

// dailyUpdates runs the update check when the last one (manual or automatic) is a
// day old, and announces tags that have a newer version not announced before.
func (n *notifier) dailyUpdates() {
	last := n.s.store.ImageUpdatesCheckedAt()
	if last > 0 && time.Since(time.Unix(last, 0)) < 24*time.Hour {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	res, err := n.s.runImageUpdateCheck(ctx, nil, nil)
	if err != nil {
		log.Printf("[notify] daily update check failed: %v", err)
		return
	}
	digests, _ := n.s.store.ListImageUpdates()
	seen := map[string]string{}
	_ = json.Unmarshal([]byte(n.s.store.GetSetting(db.NotifyUpdatesSeenKey)), &seen)
	current := map[string]string{}
	var fresh []string
	for _, ref := range res.Available {
		d := digests[ref].RemoteDigest
		current[ref] = d
		if seen[ref] != d {
			fresh = append(fresh, ref)
		}
	}
	raw, _ := json.Marshal(current)
	_ = n.s.store.SetSetting(db.NotifyUpdatesSeenKey, string(raw))
	if len(fresh) == 0 {
		return
	}
	sort.Strings(fresh)
	list := fresh
	if len(list) > 8 {
		list = append(list[:8:8], "…")
	}
	title := "⬆️ 1 image update available"
	if len(fresh) > 1 {
		title = fmt.Sprintf("⬆️ %d image updates available", len(fresh))
	}
	n.send(notify.Message{Title: title, Detail: strings.Join(list, ", ") + "\nUpdate from Docker when it suits you."})
}

// ---- HTTP ----

func (s *Server) handleNotifyGet(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, s.notifier.config())
}

func (s *Server) handleNotifySave(w http.ResponseWriter, r *http.Request) {
	var cfg notifyConfig
	if err := json.NewDecoder(r.Body).Decode(&cfg); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	cfg.Token = strings.TrimSpace(cfg.Token)
	cfg.ChatID = strings.TrimSpace(cfg.ChatID)
	if cfg.Token == "" || cfg.ChatID == "" {
		cfg.Enabled = false
	}
	raw, _ := json.Marshal(cfg)
	if err := s.store.SetSetting(db.NotifyConfigKey, string(raw)); err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "failed to save"})
		return
	}
	s.notifier.setConfig(cfg)
	writeJSON(w, http.StatusOK, cfg)
}

func (s *Server) handleNotifyDetect(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token string `json:"token"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	chat, err := notify.DetectChat(r.Context(), body.Token)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, chat)
}

func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Token  string `json:"token"`
		ChatID string `json:"chatId"`
	}
	_ = json.NewDecoder(r.Body).Decode(&body)
	text := "✅ yrm_docker can reach you\nProblems with your containers will show up here."
	if err := notify.Send(r.Context(), body.Token, body.ChatID, text); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sort"
	"sync"
	"time"
)

// Compose tasks run on the server, not inside the HTTP request that started them:
// closing or reloading the page never interrupts a half-done `up -d`. The request
// only follows the output; GET /docker/tasks lists running tasks and
// GET /docker/tasks/{id}/stream follows one again from the start.

const (
	taskOutputLimit = 4 << 20          // keep at most 4 MB of output per task
	taskKeepAfter   = 10 * time.Minute // finished tasks stay listed this long
)

type task struct {
	ID      string
	Dir     string
	Label   string // opaque JSON from the UI (kind, title…), echoed back when listing
	Started time.Time
	stops   []string // set when the task only stops these services
	hidden  bool     // holds the project for something else, not a task of its own

	mu       sync.Mutex
	out      []byte
	done     bool
	finished time.Time
	wake     chan struct{} // closed on every write / finish
}

func (t *task) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if len(t.out) < taskOutputLimit {
		room := taskOutputLimit - len(t.out)
		if len(p) > room {
			t.out = append(t.out, p[:room]...)
			t.out = append(t.out, "\n[output truncated]\n"...)
		} else {
			t.out = append(t.out, p...)
		}
	}
	close(t.wake)
	t.wake = make(chan struct{})
	return len(p), nil
}

func (t *task) finish() {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.done = true
	t.finished = time.Now()
	close(t.wake)
	t.wake = make(chan struct{})
}

// read returns the output from offset on, whether the task is over, and a channel
// that is closed when there is more.
func (t *task) read(from int) ([]byte, bool, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	var chunk []byte
	if from < len(t.out) {
		chunk = append([]byte(nil), t.out[from:]...)
	}
	return chunk, t.done, t.wake
}

type taskManager struct {
	mu    sync.Mutex
	tasks map[string]*task
}

func newTaskManager() *taskManager {
	return &taskManager{tasks: map[string]*task{}}
}

// start registers a task, refusing a second one for the same project folder.
// Stopping different services (stops) is the exception: those cannot get in each
// other's way, while up / restart may touch the services they depend on.
func (m *taskManager) start(dir, label string, stops ...string) (*task, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	for id, t := range m.tasks {
		t.mu.Lock()
		done, finished := t.done, t.finished
		t.mu.Unlock()
		if done && time.Since(finished) > taskKeepAfter {
			delete(m.tasks, id)
			continue
		}
		if !done && dir != "" && t.Dir == dir && !separateStops(t.stops, stops) {
			return nil, false
		}
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	if len(label) > 2048 {
		label = ""
	}
	t := &task{ID: hex.EncodeToString(b), Dir: dir, Label: label, Started: time.Now(), stops: stops, wake: make(chan struct{})}
	m.tasks[t.ID] = t
	return t, true
}

// separateStops reports whether both tasks only stop services, and different ones.
func separateStops(a, b []string) bool {
	if len(a) == 0 || len(b) == 0 {
		return false
	}
	for _, name := range a {
		if slices.Contains(b, name) {
			return false
		}
	}
	return true
}

// hold keeps tasks away from a project folder until release is called.
func (m *taskManager) hold(dir string) (release func(), ok bool) {
	t, ok := m.start(dir, "")
	if !ok {
		return nil, false
	}
	t.mu.Lock()
	t.hidden = true
	t.mu.Unlock()
	return t.finish, true
}

// held lists the project folders that hold keeps tasks away from.
func (m *taskManager) held() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	var dirs []string
	for _, t := range m.tasks {
		t.mu.Lock()
		if t.hidden && !t.done {
			dirs = append(dirs, t.Dir)
		}
		t.mu.Unlock()
	}
	return dirs
}

func (m *taskManager) get(id string) *task {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.tasks[id]
}

// runTask starts fn in the background (detached from the request, with its own
// timeout) and streams its output to this request while the client stays.
func (s *Server) runTask(w http.ResponseWriter, r *http.Request, dir string, timeout time.Duration, fn func(ctx context.Context, out io.Writer), stops ...string) {
	t, ok := s.tasks.start(dir, r.Header.Get("X-Task-Label"), stops...)
	if !ok {
		writeJSON(w, http.StatusConflict, map[string]string{"error": "Another task is running."})
		return
	}
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		defer cancel()
		defer t.finish()
		defer func() {
			if v := recover(); v != nil {
				_, _ = fmt.Fprintf(t, "\n[error] internal error: %v\n", v)
			}
		}()
		fn(ctx, t)
	}()
	w.Header().Set("X-Task-Id", t.ID)
	s.followTask(w, r, t)
}

func (s *Server) followTask(w http.ResponseWriter, r *http.Request, t *task) {
	fw := startTextStream(w)
	off := 0
	for {
		chunk, done, wake := t.read(off)
		if len(chunk) > 0 {
			off += len(chunk)
			if _, err := fw.Write(chunk); err != nil {
				return
			}
			continue
		}
		if done {
			return
		}
		select {
		case <-wake:
		case <-r.Context().Done():
			return // the task keeps running
		}
	}
}

func (s *Server) handleTaskList(w http.ResponseWriter, _ *http.Request) {
	type item struct {
		ID      string `json:"id"`
		Dir     string `json:"dir"`
		Label   string `json:"label"`
		Running bool   `json:"running"`
		Started int64  `json:"started"`
	}
	s.tasks.mu.Lock()
	list := make([]item, 0, len(s.tasks.tasks))
	for _, t := range s.tasks.tasks {
		t.mu.Lock()
		if !t.hidden {
			list = append(list, item{ID: t.ID, Dir: t.Dir, Label: t.Label, Running: !t.done, Started: t.Started.Unix()})
		}
		t.mu.Unlock()
	}
	s.tasks.mu.Unlock()
	sort.Slice(list, func(i, j int) bool { return list[i].Started < list[j].Started })
	writeJSON(w, http.StatusOK, map[string]any{"tasks": list})
}

func (s *Server) handleTaskStream(w http.ResponseWriter, r *http.Request) {
	t := s.tasks.get(pathParam(r, "id"))
	if t == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "task not found"})
		return
	}
	s.followTask(w, r, t)
}

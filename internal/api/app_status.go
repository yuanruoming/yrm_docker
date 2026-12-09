package api

import (
	"context"
	"net/http"
	"strings"
	"time"
)

// appStatus is the state of the container linked to an app (apps.docker_container, by name).
type appStatus struct {
	State       string `json:"state"` // running | stopped | problem | missing
	ContainerID string `json:"containerId,omitempty"`
	Container   string `json:"container"`
	Status      string `json:"status,omitempty"` // Docker's text, e.g. "Exited (1) 2 minutes ago"
}

// handleAppStatus returns { [appId]: appStatus } for apps linked to a container.
// Polled by the home page to show a dot on stopped apps.
func (s *Server) handleAppStatus(w http.ResponseWriter, r *http.Request) {
	apps, err := s.store.ListApps()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	out := map[int64]appStatus{}
	linked := false
	for _, a := range apps {
		if strings.TrimSpace(a.DockerContainer) != "" {
			linked = true
			break
		}
	}
	if !linked {
		writeJSON(w, http.StatusOK, map[string]any{"apps": out})
		return
	}

	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		// Docker unreachable: report nothing rather than marking every app as down.
		writeJSON(w, http.StatusOK, map[string]any{"apps": out, "error": err.Error()})
		return
	}
	byName := map[string]int{}
	for i, c := range list {
		byName[strings.ToLower(c.Name)] = i
	}
	for _, a := range apps {
		name := strings.TrimPrefix(strings.TrimSpace(a.DockerContainer), "/")
		if name == "" {
			continue
		}
		i, ok := byName[strings.ToLower(name)]
		if !ok {
			out[a.ID] = appStatus{State: "missing", Container: name}
			continue
		}
		c := list[i]
		st := appStatus{ContainerID: c.ID, Container: c.Name, Status: c.Status}
		switch {
		case c.State == "running" && strings.Contains(c.Status, "(unhealthy)"):
			st.State = "problem"
		case c.State == "running":
			st.State = "running"
		case c.State == "restarting" || c.State == "dead":
			st.State = "problem"
		default:
			st.State = "stopped"
		}
		out[a.ID] = st
	}
	writeJSON(w, http.StatusOK, map[string]any{"apps": out})
}

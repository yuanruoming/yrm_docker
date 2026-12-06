package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"
	"yrm_home/internal/docker"
)

var wsUpgrader = websocket.Upgrader{
	ReadBufferSize:  4096,
	WriteBufferSize: 4096,
	CheckOrigin: func(r *http.Request) bool {
		return true
	},
}

func (s *Server) handleDockerOverview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	overview := s.docker.GetOverview(ctx)
	var stopped []docker.ContainerSummary
	if overview.Available {
		if containers, err := s.docker.ListContainers(ctx); err == nil {
			for _, c := range containers {
				if c.State != "running" {
					stopped = append(stopped, c)
				}
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"overview": overview,
		"stopped":  stopped,
	})
}

func (s *Server) handleDockerContainers(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"containers": list})
}

func (s *Server) handleDockerInspect(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()

	raw, err := s.docker.InspectContainer(ctx, id)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, raw)
}

func (s *Server) handleDockerContainerAction(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	action := chi.URLParam(r, "action")
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()

	if err := s.docker.ContainerAction(ctx, id, action); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerLogsWS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	tail := 200
	if t, err := strconv.Atoi(r.URL.Query().Get("tail")); err == nil && t > 0 && t <= 2000 {
		tail = t
	}

	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer wsConn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	// Close stream when client disconnects.
	go func() {
		for {
			if _, _, err := wsConn.ReadMessage(); err != nil {
				cancel()
				return
			}
		}
	}()

	stream, tty, err := s.docker.OpenLogsStream(ctx, id, tail)
	if err != nil {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("[error] "+err.Error()+"\n"))
		return
	}
	defer stream.Close()

	_ = docker.ReadDemuxedLogs(stream, tty, func(chunk []byte) error {
		return wsConn.WriteMessage(websocket.TextMessage, chunk)
	})
}

func (s *Server) handleDockerExecWS(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	shell := strings.TrimSpace(r.URL.Query().Get("shell"))
	if shell != "/bin/bash" && shell != "/bin/sh" && shell != "sh" && shell != "bash" {
		shell = "/bin/sh"
	}

	wsConn, err := wsUpgrader.Upgrade(w, r, nil)
	if err != nil {
		return
	}
	defer wsConn.Close()

	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	execID, rawConn, br, err := s.docker.StartExec(ctx, id, shell)
	if err != nil {
		_ = wsConn.WriteMessage(websocket.TextMessage, []byte("\r\n[exec error] "+err.Error()+"\r\n"))
		return
	}
	defer rawConn.Close()

	// Container TTY -> WebSocket
	go func() {
		defer cancel()
		buf := make([]byte, 4096)
		for {
			n, err := br.Read(buf)
			if n > 0 {
				if writeErr := wsConn.WriteMessage(websocket.BinaryMessage, buf[:n]); writeErr != nil {
					return
				}
			}
			if err != nil {
				return
			}
		}
	}()

	// WebSocket -> Container TTY (plus resize control messages)
	for {
		msgType, data, err := wsConn.ReadMessage()
		if err != nil {
			break
		}
		if msgType == websocket.TextMessage && len(data) > 0 && data[0] == '{' {
			var ctrl struct {
				Type string `json:"type"`
				Rows int    `json:"rows"`
				Cols int    `json:"cols"`
			}
			if json.Unmarshal(data, &ctrl) == nil && ctrl.Type == "resize" {
				_ = s.docker.ResizeExec(ctx, execID, ctrl.Rows, ctrl.Cols)
				continue
			}
		}
		if _, err := rawConn.Write(data); err != nil {
			break
		}
	}
}

func (s *Server) handleDockerImages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()

	images, err := s.docker.ListImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"images": images})
}

func (s *Server) handleDockerPullImage(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Image string `json:"image"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil || strings.TrimSpace(body.Image) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "image reference required"})
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()

	if err := s.docker.PullImage(ctx, strings.TrimSpace(body.Image)); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerRemoveImage(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	if err := s.docker.RemoveImage(ctx, id); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleDockerPruneImages(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 30*time.Second)
	defer cancel()

	reclaimed, err := s.docker.PruneImages(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"reclaimed": reclaimed})
}

func (s *Server) handleDockerNetworks(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 8*time.Second)
	defer cancel()

	networks, err := s.docker.ListNetworks(ctx)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
		return
	}
	containers, _ := s.docker.ListContainers(ctx)

	type portEntry struct {
		Mapping   string `json:"mapping"`
		Container string `json:"container"`
		State     string `json:"state"`
	}
	var ports []portEntry
	for _, c := range containers {
		for _, p := range c.Ports {
			if strings.Contains(p, "→") {
				ports = append(ports, portEntry{
					Mapping:   p,
					Container: c.Name,
					State:     c.State,
				})
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"networks": networks,
		"ports":    ports,
	})
}


package api

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/gorilla/websocket"

	"yrm_docker/internal/docker"
)

// The browser only learns that the shell ended when the server closes the socket.
func TestTerminalClosesWhenShellExits(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasSuffix(r.URL.Path, "/start") {
			w.WriteHeader(http.StatusCreated)
			_, _ = io.WriteString(w, `{"Id":"e1"}`)
			return
		}
		conn, _, err := w.(http.Hijacker).Hijack()
		if err != nil {
			return
		}
		_, _ = io.WriteString(conn, "HTTP/1.1 101 UPGRADED\r\nConnection: Upgrade\r\nUpgrade: tcp\r\n\r\nexit\r\n")
		_ = conn.Close()
	}))
	defer engine.Close()

	client := docker.NewClient()
	client.SetHost("tcp://" + strings.TrimPrefix(engine.URL, "http://"))
	s := &Server{docker: client}
	router := chi.NewRouter()
	router.Get("/containers/{id}/exec", s.handleDockerExecWS)
	panel := httptest.NewServer(router)
	defer panel.Close()

	ws, _, err := websocket.DefaultDialer.Dial("ws"+strings.TrimPrefix(panel.URL, "http")+"/containers/c1/exec", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer ws.Close()
	_ = ws.SetReadDeadline(time.Now().Add(5 * time.Second))

	_, data, err := ws.ReadMessage()
	if err != nil || string(data) != "exit\r\n" {
		t.Fatalf("last output: %q, %v", data, err)
	}
	if _, _, err = ws.ReadMessage(); !websocket.IsCloseError(err, websocket.CloseNormalClosure) {
		t.Fatalf("want a normal close, got %v", err)
	}
}

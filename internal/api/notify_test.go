package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"yrm_docker/internal/docker"
	"yrm_docker/internal/notify"
)

// The log goes along only when switched on, and a log that cannot be read does not stop the message.
func TestNotifyLog(t *testing.T) {
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case strings.Contains(r.URL.Path, "/gone/"):
			w.WriteHeader(http.StatusNotFound)
		case strings.HasSuffix(r.URL.Path, "/json"):
			_, _ = w.Write([]byte(`{"Config":{"Tty":true}}`))
		default:
			_, _ = w.Write([]byte("starting\r\nDB_PASSWORD=abc\r\ncannot open config\r\n"))
		}
	}))
	defer engine.Close()
	texts := make(chan string, 1)
	telegram := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Text string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		texts <- body.Text
		_, _ = w.Write([]byte(`{"ok":true,"result":{}}`))
	}))
	defer telegram.Close()
	old := notify.TelegramAPI
	notify.TelegramAPI = telegram.URL
	defer func() { notify.TelegramAPI = old }()

	c := docker.NewClient()
	c.SetHost("tcp://" + strings.TrimPrefix(engine.URL, "http://"))
	n := &notifier{s: &Server{docker: c}}
	const plain = "web crashed\nExit code 1"
	for _, tc := range []struct {
		logs            bool
		container, want string
	}{
		{false, "c1", plain},
		{true, "c1", plain + "\n\nstarting\nDB_PASSWORD=•••\ncannot open config"},
		{true, "gone", plain},
		{true, "", plain},
	} {
		n.setConfig(notifyConfig{Enabled: true, Token: "t", ChatID: "1", Logs: tc.logs})
		n.send(notify.Message{Title: "web crashed", Detail: "Exit code 1", Container: tc.container, At: time.Now()})
		select {
		case got := <-texts:
			if got != tc.want {
				t.Errorf("logs %v, container %q: %q", tc.logs, tc.container, got)
			}
		case <-time.After(5 * time.Second):
			t.Fatal("nothing sent")
		}
	}
}

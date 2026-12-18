package docker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPullImage(t *testing.T) {
	var asked, body string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked = r.URL.Query().Get("fromImage")
		_, _ = w.Write([]byte(body))
	}))
	defer srv.Close()
	c := &Client{}
	c.SetHost(strings.Replace(srv.URL, "http://", "tcp://", 1))

	body = "{\"status\":\"Pulling\"}\r\n{\"status\":\"Done\"}\r\n"
	if err := c.PullImage(context.Background(), "nginx"); err != nil || asked != "nginx:latest" {
		t.Errorf("asked %q, %v", asked, err)
	}
	body = "{\"status\":\"Pulling\"}\r\n{\"errorDetail\":{\"message\":\"no space left\"},\"error\":\"no space left\"}\r\n"
	if err := c.PullImage(context.Background(), "ghcr.io/a/b:1"); err == nil || err.Error() != "no space left" || asked != "ghcr.io/a/b:1" {
		t.Errorf("asked %q, %v", asked, err)
	}
	body = "{\"status\":\"Pull"
	if err := c.PullImage(context.Background(), "nginx"); err == nil {
		t.Error("a broken download counts as pulled")
	}
}

func TestLastLogs(t *testing.T) {
	var query string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/json") {
			_, _ = w.Write([]byte(`{"Config":{"Tty":false}}`))
			return
		}
		query = r.URL.RawQuery
		_, _ = w.Write([]byte("\x01\x00\x00\x00\x00\x00\x00\x03ab\n\x02\x00\x00\x00\x00\x00\x00\x03cd\n"))
	}))
	defer srv.Close()
	c := NewClient()
	c.SetHost("tcp://" + strings.TrimPrefix(srv.URL, "http://"))
	got, err := c.LastLogs(context.Background(), "x", 50, time.Unix(1700000000, 5))
	if err != nil || got != "ab\ncd\n" {
		t.Fatalf("%q, %v", got, err)
	}
	if !strings.Contains(query, "until=1700000000.000000005") || strings.Contains(query, "follow") {
		t.Fatalf("query %s", query)
	}
}

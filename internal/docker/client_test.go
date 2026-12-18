package docker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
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

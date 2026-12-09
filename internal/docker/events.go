package docker

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
)

// Event is one Docker Engine event, reduced to what the UI needs.
type Event struct {
	Type   string `json:"Type"`
	Action string `json:"Action"`
}

// Relevant reports whether an event changes what the Docker pages show.
// Exec sessions (the web terminal), health checks and similar noise are ignored.
func (e Event) Relevant() bool {
	a := e.Action
	if strings.HasPrefix(a, "exec_") || strings.HasPrefix(a, "health_status") {
		return false
	}
	switch a {
	case "top", "attach", "detach", "resize", "copy", "archive-path", "export", "commit":
		return false
	}
	return true
}

// StreamEvents follows /events for containers, images, networks and volumes
// until ctx ends, calling onEvent for each one.
func (c *Client) StreamEvents(ctx context.Context, onEvent func(Event)) error {
	_, baseURL, hc := c.snapshot()
	filters := url.QueryEscape(`{"type":["container","image","network","volume"]}`)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/events?filters="+filters, nil)
	if err != nil {
		return err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
		return apiError(resp.StatusCode, msg)
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var ev Event
		if err := dec.Decode(&ev); err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return nil
			}
			return err
		}
		onEvent(ev)
	}
}

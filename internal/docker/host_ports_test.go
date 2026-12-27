package docker

import (
	"context"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
)

func TestFillHostPorts(t *testing.T) {
	inspected := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/containers/json" {
			_, _ = w.Write([]byte(`[
				{"Id":"sync","Names":["/syncthing"],"HostConfig":{"NetworkMode":"host"},"Ports":[]},
				{"Id":"web","Names":["/web"],"HostConfig":{"NetworkMode":"web_default"},"Ports":[{"PublicPort":8080,"PrivatePort":80,"Type":"tcp"}]}]`))
			return
		}
		inspected++
		if r.URL.Path != "/containers/sync/json" {
			t.Errorf("asked for %s", r.URL.Path)
		}
		_, _ = w.Write([]byte(`{"Config":{"ExposedPorts":{"22000/tcp":{},"22000/udp":{},"21027/udp":{},"8384/tcp":{}}}}`))
	}))
	defer srv.Close()
	c := &Client{}
	c.SetHost(strings.Replace(srv.URL, "http://", "tcp://", 1))

	for range 2 {
		list, err := c.ListContainers(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		c.FillHostPorts(context.Background(), list)
		if !slices.Equal(list[0].HostPorts, []int{8384, 22000}) || list[1].HostPorts != nil {
			t.Errorf("got %v and %v", list[0].HostPorts, list[1].HostPorts)
		}
	}
	if inspected != 1 {
		t.Errorf("inspected %d times, want 1", inspected)
	}
}

package docker

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
)

// hostPortCache keeps the declared ports per container ID: they never change after create.
type hostPortCache struct {
	mu    sync.Mutex
	ports map[string][]int
}

// FillHostPorts sets HostPorts on containers with host networking. Docker lists no ports
// for them, so the TCP ports their image declares are the only hint.
func (c *Client) FillHostPorts(ctx context.Context, list []ContainerSummary) {
	c.hostPorts.mu.Lock()
	defer c.hostPorts.mu.Unlock()
	known := map[string][]int{}
	for i := range list {
		if !list[i].hostNetwork {
			continue
		}
		id := list[i].ID
		ports, ok := c.hostPorts.ports[id]
		if !ok {
			var err error
			if ports, err = c.exposedTCP(ctx, id); err != nil {
				continue // asked again next time
			}
		}
		known[id] = ports
		list[i].HostPorts = ports
	}
	c.hostPorts.ports = known
}

func (c *Client) exposedTCP(ctx context.Context, id string) ([]int, error) {
	var d struct {
		Config struct{ ExposedPorts map[string]struct{} }
	}
	if err := c.doJSON(ctx, http.MethodGet, "/containers/"+url.PathEscape(id)+"/json", nil, &d); err != nil {
		return nil, err
	}
	var ports []int
	for p := range d.Config.ExposedPorts {
		num, proto, _ := strings.Cut(p, "/")
		if n, err := strconv.Atoi(num); err == nil && proto == "tcp" {
			ports = append(ports, n)
		}
	}
	slices.Sort(ports)
	return ports, nil
}

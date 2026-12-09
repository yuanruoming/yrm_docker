package docker

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
)

// rawStats is one frame of /containers/{id}/stats.
type rawStats struct {
	CPUStats struct {
		CPUUsage struct {
			TotalUsage  uint64   `json:"total_usage"`
			PercpuUsage []uint64 `json:"percpu_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
		OnlineCPUs  int    `json:"online_cpus"`
	} `json:"cpu_stats"`
	PreCPUStats struct {
		CPUUsage struct {
			TotalUsage uint64 `json:"total_usage"`
		} `json:"cpu_usage"`
		SystemUsage uint64 `json:"system_cpu_usage"`
	} `json:"precpu_stats"`
	MemoryStats struct {
		Usage uint64            `json:"usage"`
		Limit uint64            `json:"limit"`
		Stats map[string]uint64 `json:"stats"`
	} `json:"memory_stats"`
}

// toStats computes CPU% and memory the same way `docker stats` does.
func (raw rawStats) toStats() ContainerStats {
	var out ContainerStats
	cpuDelta := float64(raw.CPUStats.CPUUsage.TotalUsage) - float64(raw.PreCPUStats.CPUUsage.TotalUsage)
	sysDelta := float64(raw.CPUStats.SystemUsage) - float64(raw.PreCPUStats.SystemUsage)
	online := raw.CPUStats.OnlineCPUs
	if online == 0 {
		online = len(raw.CPUStats.CPUUsage.PercpuUsage)
	}
	if online == 0 {
		online = 1
	}
	if cpuDelta > 0 && sysDelta > 0 {
		out.CPUPercent = cpuDelta / sysDelta * float64(online) * 100
	}

	// Exclude page cache (cgroup v2: inactive_file, v1: total_inactive_file).
	usage := raw.MemoryStats.Usage
	cache := raw.MemoryStats.Stats["inactive_file"]
	if cache == 0 {
		cache = raw.MemoryStats.Stats["total_inactive_file"]
	}
	if cache < usage {
		usage -= cache
	}
	out.MemUsage = int64(usage)
	out.MemLimit = int64(raw.MemoryStats.Limit)
	return out
}

// StreamContainerStats follows /stats?stream=true (the daemon pushes about one frame per
// second) and calls onSample for each frame until ctx ends or the container stops.
func (c *Client) StreamContainerStats(ctx context.Context, id string, onSample func(ContainerStats)) error {
	_, baseURL, hc := c.snapshot()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, baseURL+"/containers/"+url.PathEscape(id)+"/stats?stream=true", nil)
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
		return fmt.Errorf("stats failed (%d): %s", resp.StatusCode, strings.TrimSpace(string(msg)))
	}
	dec := json.NewDecoder(resp.Body)
	for {
		var raw rawStats
		if err := dec.Decode(&raw); err != nil {
			if ctx.Err() != nil || err == io.EOF {
				return nil
			}
			return err
		}
		onSample(raw.toStats())
	}
}

// HostCPUTimes reads the aggregate "cpu" line of /proc/stat. /proc/stat is not
// namespaced, so inside the container this is the whole host.
func HostCPUTimes() (busy, total uint64, err error) {
	f, err := os.Open("/proc/stat")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 5 || fields[0] != "cpu" {
			continue
		}
		var vals []uint64
		for _, v := range fields[1:] {
			n, _ := strconv.ParseUint(v, 10, 64)
			vals = append(vals, n)
		}
		// user nice system idle iowait irq softirq steal (guest is already in user)
		for i, v := range vals {
			if i >= 8 {
				break
			}
			total += v
			if i != 3 && i != 4 { // idle, iowait
				busy += v
			}
		}
		return busy, total, nil
	}
	return 0, 0, fmt.Errorf("no cpu line in /proc/stat")
}

// HostMemory returns used and total bytes from /proc/meminfo (host-wide, like `free`).
func HostMemory() (used, total int64, err error) {
	f, err := os.Open("/proc/meminfo")
	if err != nil {
		return 0, 0, err
	}
	defer f.Close()
	var memTotal, memAvail int64
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		if len(fields) < 2 {
			continue
		}
		n, _ := strconv.ParseInt(fields[1], 10, 64)
		switch fields[0] {
		case "MemTotal:":
			memTotal = n * 1024
		case "MemAvailable:":
			memAvail = n * 1024
		}
	}
	if memTotal == 0 {
		return 0, 0, fmt.Errorf("no MemTotal in /proc/meminfo")
	}
	return memTotal - memAvail, memTotal, nil
}

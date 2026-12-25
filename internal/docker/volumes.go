package docker

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

// VolumeNames lists the volumes that exist.
func (c *Client) VolumeNames(ctx context.Context) (map[string]bool, error) {
	var raw struct {
		Volumes []struct {
			Name string `json:"Name"`
		} `json:"Volumes"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/volumes", nil, &raw); err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for _, v := range raw.Volumes {
		out[v.Name] = true
	}
	return out, nil
}

// VolumeSizes asks Docker how large each volume is. It counts the files, so this is slow.
func (c *Client) VolumeSizes(ctx context.Context) (map[string]int64, error) {
	var raw struct {
		Volumes []struct {
			Name      string `json:"Name"`
			UsageData *struct {
				Size int64 `json:"Size"`
			} `json:"UsageData"`
		} `json:"Volumes"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/system/df?type=volume", nil, &raw); err != nil {
		return nil, err
	}
	out := map[string]int64{}
	for _, v := range raw.Volumes {
		if v.UsageData != nil && v.UsageData.Size >= 0 {
			out[v.Name] = v.UsageData.Size
		}
	}
	return out, nil
}

// VolumeReader reads volumes, which the panel cannot see itself, through a container
// that is created but never started.
type VolumeReader struct {
	c    *Client
	id   string
	path map[string]string
}

func (c *Client) OpenVolumes(ctx context.Context, image string, names []string) (*VolumeReader, error) {
	v := &VolumeReader{c: c, path: map[string]string{}}
	mounts := make([]map[string]any, 0, len(names))
	for i, n := range names {
		v.path[n] = fmt.Sprintf("/yrm_volumes/%d", i)
		mounts = append(mounts, map[string]any{
			"Type": "volume", "Source": n, "Target": v.path[n], "ReadOnly": true,
			"VolumeOptions": map[string]any{"NoCopy": true},
		})
	}
	body := map[string]any{
		"Image":       image,
		"Entrypoint":  []string{"true"},
		"Labels":      map[string]string{HelperLabel: "helper"},
		"Healthcheck": map[string]any{"Test": []string{"NONE"}},
		"HostConfig":  map[string]any{"Mounts": mounts, "NetworkMode": "none"},
	}
	var created struct {
		ID string `json:"Id"`
	}
	name := fmt.Sprintf("yrm_docker-backup-%d", time.Now().UnixNano())
	if err := c.doJSON(ctx, http.MethodPost, "/containers/create?name="+name, body, &created); err != nil {
		return nil, err
	}
	v.id = created.ID
	return v, nil
}

// Tar streams a volume with its folder as the only item at the top.
func (v *VolumeReader) Tar(ctx context.Context, name string) (io.ReadCloser, error) {
	_, baseURL, hc := v.c.snapshot()
	u := baseURL + "/containers/" + url.PathEscape(v.id) + "/archive?path=" + url.QueryEscape(v.path[name])
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := hc.Do(req)
	if err != nil {
		return nil, err
	}
	if resp.StatusCode >= 400 {
		defer resp.Body.Close()
		msg, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		return nil, apiError(resp.StatusCode, msg)
	}
	return resp.Body, nil
}

// Close removes the container, never the volumes.
func (v *VolumeReader) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	return v.c.doJSON(ctx, http.MethodDelete, "/containers/"+url.PathEscape(v.id)+"?force=1", nil, nil)
}

// RemoveBackupHelpers deletes the containers of OpenVolumes a killed panel left behind.
func (c *Client) RemoveBackupHelpers(ctx context.Context) {
	filters := url.QueryEscape(`{"name":["^/yrm_docker-backup-"],"label":["` + HelperLabel + `=helper"]}`)
	var raw []struct {
		ID string `json:"Id"`
	}
	if c.doJSON(ctx, http.MethodGet, "/containers/json?all=1&filters="+filters, nil, &raw) != nil {
		return
	}
	for _, x := range raw {
		_ = c.doJSON(ctx, http.MethodDelete, "/containers/"+url.PathEscape(x.ID)+"?force=1", nil, nil)
	}
}

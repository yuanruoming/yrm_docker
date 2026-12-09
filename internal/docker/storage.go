package docker

import (
	"context"
	"net/http"
	"net/url"
)

// DiskUsageItem is one row of `docker system df`.
type DiskUsageItem struct {
	Count       int   `json:"count"`
	Active      int   `json:"active"`
	Size        int64 `json:"size"`
	Reclaimable int64 `json:"reclaimable"`
}

// DiskUsage mirrors `docker system df`: what Docker stores and what a cleanup could free.
type DiskUsage struct {
	Images     DiskUsageItem `json:"images"`
	Containers DiskUsageItem `json:"containers"`
	Volumes    DiskUsageItem `json:"volumes"`
	BuildCache DiskUsageItem `json:"buildCache"`
}

// GetDiskUsage calls /system/df and reduces it to totals per category.
func (c *Client) GetDiskUsage(ctx context.Context) (DiskUsage, error) {
	var raw struct {
		Images []struct {
			Size       int64 `json:"Size"`
			SharedSize int64 `json:"SharedSize"`
			Containers int64 `json:"Containers"`
		} `json:"Images"`
		Containers []struct {
			State  string `json:"State"`
			SizeRw int64  `json:"SizeRw"`
		} `json:"Containers"`
		Volumes []struct {
			UsageData *struct {
				Size     int64 `json:"Size"`
				RefCount int64 `json:"RefCount"`
			} `json:"UsageData"`
		} `json:"Volumes"`
		BuildCache []struct {
			Size   int64 `json:"Size"`
			InUse  bool  `json:"InUse"`
			Shared bool  `json:"Shared"`
		} `json:"BuildCache"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/system/df", nil, &raw); err != nil {
		return DiskUsage{}, err
	}

	var du DiskUsage

	// Images: shared layers are counted once, like `docker system df`.
	var maxShared int64
	for _, im := range raw.Images {
		du.Images.Count++
		unique := im.Size
		if im.SharedSize > 0 {
			unique = im.Size - im.SharedSize
			if im.SharedSize > maxShared {
				maxShared = im.SharedSize
			}
		}
		du.Images.Size += unique
		if im.Containers > 0 {
			du.Images.Active++
		} else {
			du.Images.Reclaimable += unique
		}
	}
	du.Images.Size += maxShared

	for _, ct := range raw.Containers {
		du.Containers.Count++
		du.Containers.Size += ct.SizeRw
		if ct.State == "running" || ct.State == "paused" || ct.State == "restarting" {
			du.Containers.Active++
		} else {
			du.Containers.Reclaimable += ct.SizeRw
		}
	}

	for _, v := range raw.Volumes {
		du.Volumes.Count++
		if v.UsageData == nil {
			continue
		}
		if v.UsageData.Size > 0 {
			du.Volumes.Size += v.UsageData.Size
		}
		if v.UsageData.RefCount > 0 {
			du.Volumes.Active++
		} else if v.UsageData.Size > 0 {
			du.Volumes.Reclaimable += v.UsageData.Size
		}
	}

	for _, b := range raw.BuildCache {
		du.BuildCache.Count++
		if !b.Shared {
			du.BuildCache.Size += b.Size
		}
		if b.InUse {
			du.BuildCache.Active++
		} else if !b.Shared {
			du.BuildCache.Reclaimable += b.Size
		}
	}
	return du, nil
}

// Prune removes unused objects of one kind and returns the bytes freed.
//
//	containers: stopped containers
//	images:     images not used by any container (not only dangling ones)
//	buildcache: unused build cache
//	volumes:    volumes not used by any container (named ones too)
func (c *Client) Prune(ctx context.Context, kind string) (int64, error) {
	var path string
	switch kind {
	case "containers":
		path = "/containers/prune"
	case "images":
		path = "/images/prune?filters=" + url.QueryEscape(`{"dangling":["false"]}`)
	case "buildcache":
		path = "/build/prune"
	case "volumes":
		path = "/volumes/prune?filters=" + url.QueryEscape(`{"all":["true"]}`)
	default:
		return 0, nil
	}
	var res struct {
		SpaceReclaimed int64 `json:"SpaceReclaimed"`
	}
	if err := c.doJSON(ctx, http.MethodPost, path, nil, &res); err != nil {
		return 0, err
	}
	return res.SpaceReclaimed, nil
}

// RemoveDanglingImage deletes an image only if it has no tags and no container uses it
// (no force). Used to clean the previous image after an update. Returns true if removed.
func (c *Client) RemoveDanglingImage(ctx context.Context, id string) (bool, error) {
	var img struct {
		RepoTags []string `json:"RepoTags"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/images/"+url.PathEscape(id)+"/json", nil, &img); err != nil {
		return false, err
	}
	if len(img.RepoTags) > 0 {
		return false, nil
	}
	// Without force Docker refuses to delete an image a container still uses.
	if err := c.doJSON(ctx, http.MethodDelete, "/images/"+url.PathEscape(id), nil, nil); err != nil {
		return false, err
	}
	return true, nil
}

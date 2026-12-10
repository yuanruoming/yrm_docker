package docker

import (
	"context"
	"net/http"
	"strings"
)

// RemoteDigest asks the registry (through the Docker daemon, using its credentials)
// which manifest a reference such as nginx:latest points to now. Nothing is downloaded.
func (c *Client) RemoteDigest(ctx context.Context, ref string) (string, error) {
	var res struct {
		Descriptor struct {
			Digest string `json:"digest"`
		} `json:"Descriptor"`
	}
	if err := c.doJSON(ctx, http.MethodGet, "/distribution/"+ref+"/json", nil, &res); err != nil {
		return "", err
	}
	return res.Descriptor.Digest, nil
}

// NormalizeRef turns a container's image reference into the form used in RepoTags
// ("nginx" → "nginx:latest", "docker.io/library/nginx:1" → "nginx:1").
func NormalizeRef(ref string) string {
	ref = strings.TrimPrefix(ref, "docker.io/")
	ref = strings.TrimPrefix(ref, "library/")
	if strings.Contains(ref, "@") {
		return ref
	}
	last := ref[strings.LastIndex(ref, "/")+1:]
	if !strings.Contains(last, ":") {
		ref += ":latest"
	}
	return ref
}

// HasDigest reports whether one of the image's repo digests is the given manifest digest.
func HasDigest(repoDigests []string, digest string) bool {
	for _, d := range repoDigests {
		if i := strings.LastIndex(d, "@"); i >= 0 && d[i+1:] == digest {
			return true
		}
	}
	return false
}

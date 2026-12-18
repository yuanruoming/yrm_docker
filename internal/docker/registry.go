package docker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Asking a registry directly is much faster than going through the daemon's
// /distribution endpoint: connections and pull tokens are reused, and a HEAD request
// returns the digest (on Docker Hub it does not count against the pull limit).
// Only anonymous (public) access is attempted; anything else falls back to the daemon.

const manifestAccept = "application/vnd.oci.image.index.v1+json, " +
	"application/vnd.docker.distribution.manifest.list.v2+json, " +
	"application/vnd.docker.distribution.manifest.v2+json, " +
	"application/vnd.oci.image.manifest.v1+json"

var registryHTTP = &http.Client{
	Transport: &http.Transport{
		Proxy:               http.ProxyFromEnvironment,
		ForceAttemptHTTP2:   true,
		MaxIdleConnsPerHost: 8,
		IdleConnTimeout:     90 * time.Second,
		TLSHandshakeTimeout: 10 * time.Second,
	},
}

type registryRef struct{ host, repo, tag string }

// parseRegistryRef splits "nginx:alpine" / "ghcr.io/a/b:1" into registry host, repository and tag.
func parseRegistryRef(ref string) (registryRef, bool) {
	if ref == "" || strings.Contains(ref, "@") {
		return registryRef{}, false
	}
	name, tag := ref, "latest"
	if i := strings.LastIndex(ref, ":"); i > strings.LastIndex(ref, "/") {
		name, tag = ref[:i], ref[i+1:]
	}
	host := "registry-1.docker.io"
	if i := strings.Index(name, "/"); i >= 0 {
		first := name[:i]
		if strings.ContainsAny(first, ".:") || first == "localhost" {
			host, name = first, name[i+1:]
		}
	}
	if host == "docker.io" || host == "index.docker.io" {
		host = "registry-1.docker.io"
	}
	if host == "registry-1.docker.io" && !strings.Contains(name, "/") {
		name = "library/" + name
	}
	return registryRef{host: host, repo: name, tag: tag}, true
}

type authChallenge struct{ realm, service string }

type cachedToken struct {
	token   string
	expires time.Time
}

var (
	regMu      sync.Mutex
	challenges = map[string]authChallenge{} // host → where to get tokens
	tokens     = map[string]cachedToken{}   // host|repo → pull token
)

var challengeParamRE = regexp.MustCompile(`(\w+)="([^"]*)"`)

func parseChallenge(h string) (authChallenge, bool) {
	if !strings.HasPrefix(strings.ToLower(h), "bearer ") {
		return authChallenge{}, false
	}
	var ch authChallenge
	for _, m := range challengeParamRE.FindAllStringSubmatch(h, -1) {
		switch strings.ToLower(m[1]) {
		case "realm":
			ch.realm = m[2]
		case "service":
			ch.service = m[2]
		}
	}
	return ch, ch.realm != ""
}

func pullToken(ctx context.Context, ch authChallenge, r registryRef) (string, error) {
	key := r.host + "|" + r.repo
	regMu.Lock()
	t, ok := tokens[key]
	regMu.Unlock()
	if ok && time.Now().Before(t.expires) {
		return t.token, nil
	}
	q := url.Values{}
	if ch.service != "" {
		q.Set("service", ch.service)
	}
	q.Set("scope", "repository:"+r.repo+":pull")
	sep := "?"
	if strings.Contains(ch.realm, "?") {
		sep = "&"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, ch.realm+sep+q.Encode(), nil)
	if err != nil {
		return "", err
	}
	resp, err := registryHTTP.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, resp.Body)
		return "", fmt.Errorf("token request answered %s", resp.Status)
	}
	var res struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&res); err != nil {
		return "", err
	}
	tok := res.Token
	if tok == "" {
		tok = res.AccessToken
	}
	if tok == "" {
		return "", errors.New("no token returned")
	}
	life := time.Duration(res.ExpiresIn) * time.Second
	if life <= 0 {
		life = 60 * time.Second
	}
	regMu.Lock()
	tokens[key] = cachedToken{token: tok, expires: time.Now().Add(life - 10*time.Second)}
	regMu.Unlock()
	return tok, nil
}

func headManifest(ctx context.Context, r registryRef, token string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, "https://"+r.host+"/v2/"+r.repo+"/manifests/"+r.tag, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", manifestAccept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := registryHTTP.Do(req)
	if err != nil {
		return nil, err
	}
	resp.Body.Close()
	return resp, nil
}

// DirectDigest asks the registry itself which manifest digest a tag points to now.
func DirectDigest(ctx context.Context, ref string) (string, error) {
	r, ok := parseRegistryRef(ref)
	if !ok {
		return "", errors.New("unsupported reference")
	}
	// Known registry: fetch the token first and save the 401 round trip.
	token := ""
	regMu.Lock()
	ch, known := challenges[r.host]
	regMu.Unlock()
	if known {
		t, err := pullToken(ctx, ch, r)
		if err != nil {
			return "", err
		}
		token = t
	}
	resp, err := headManifest(ctx, r, token)
	if err != nil {
		return "", err
	}
	if resp.StatusCode == http.StatusUnauthorized && token == "" {
		ch, ok := parseChallenge(resp.Header.Get("WWW-Authenticate"))
		if !ok {
			return "", errors.New("registry requires a login")
		}
		regMu.Lock()
		challenges[r.host] = ch
		regMu.Unlock()
		if token, err = pullToken(ctx, ch, r); err != nil {
			return "", err
		}
		if resp, err = headManifest(ctx, r, token); err != nil {
			return "", err
		}
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("registry answered %s", resp.Status)
	}
	d := resp.Header.Get("Docker-Content-Digest")
	if d == "" {
		return "", errors.New("registry returned no digest")
	}
	return d, nil
}

// registryJSON reads a manifest or blob, with the token DirectDigest already got.
func registryJSON(ctx context.Context, r registryRef, path string, out any) error {
	token := ""
	regMu.Lock()
	ch, known := challenges[r.host]
	regMu.Unlock()
	if known {
		t, err := pullToken(ctx, ch, r)
		if err != nil {
			return err
		}
		token = t
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+r.host+"/v2/"+r.repo+path, nil)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", manifestAccept)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	resp, err := registryHTTP.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("registry answered %s", resp.Status)
	}
	return json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
}

// RemoteLabels reads the labels of an image in a registry without downloading it.
// digest is what DirectDigest returned for ref.
func RemoteLabels(ctx context.Context, ref, digest string) (map[string]string, error) {
	r, ok := parseRegistryRef(ref)
	if !ok {
		return nil, errors.New("unsupported reference")
	}
	type manifest struct {
		Manifests []struct {
			Digest   string `json:"digest"`
			Platform struct {
				OS   string `json:"os"`
				Arch string `json:"architecture"`
			} `json:"platform"`
		} `json:"manifests"`
		Config struct {
			Digest string `json:"digest"`
		} `json:"config"`
	}
	var m manifest
	if err := registryJSON(ctx, r, "/manifests/"+digest, &m); err != nil {
		return nil, err
	}
	for _, p := range m.Manifests { // an index: one manifest for each platform
		if p.Platform.OS == "linux" && p.Platform.Arch == runtime.GOARCH {
			m = manifest{}
			if err := registryJSON(ctx, r, "/manifests/"+p.Digest, &m); err != nil {
				return nil, err
			}
			break
		}
	}
	if m.Config.Digest == "" {
		return nil, errors.New("no image for this platform")
	}
	var image struct {
		Config struct {
			Labels map[string]string `json:"Labels"`
		} `json:"config"`
	}
	if err := registryJSON(ctx, r, "/blobs/"+m.Config.Digest, &image); err != nil {
		return nil, err
	}
	return image.Config.Labels, nil
}

// CheckDigest tries the registry directly and falls back to the daemon (which can use
// stored logins for private registries). via is "direct" or "daemon".
func (c *Client) CheckDigest(ctx context.Context, ref string) (digest, via string, err error) {
	dctx, cancel := context.WithTimeout(ctx, 10*time.Second)
	digest, derr := DirectDigest(dctx, ref)
	cancel()
	if derr == nil {
		return digest, "direct", nil
	}
	if ctx.Err() != nil {
		return "", "direct", derr
	}
	digest, err = c.RemoteDigest(ctx, ref)
	if err == nil && digest == "" {
		err = errors.New("no digest returned")
	}
	if err != nil {
		return "", "daemon", fmt.Errorf("%v (direct: %v)", err, derr)
	}
	return digest, "daemon", nil
}

package api

import (
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	linkTagRe  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	relAttrRe  = regexp.MustCompile(`(?is)\brel\s*=\s*["']?([^"'>\s]+(?:\s+[^"'>\s]+)*)["']?`)
	hrefAttrRe = regexp.MustCompile(`(?is)\bhref\s*=\s*["']([^"']+)["']`)
)

func newIconHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // Allow self-signed internal services
		},
	}
}

func (s *Server) handleFetchIcon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rawURL := strings.TrimSpace(body.URL)
	parsed, err := url.Parse(rawURL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "valid http/https url required"})
		return
	}

	client := newIconHTTPClient()
	candidates := discoverIconCandidates(client, parsed)

	for _, candidate := range candidates {
		if savedPath, ok := s.downloadAndCacheIcon(client, candidate); ok {
			writeJSON(w, http.StatusOK, map[string]string{"icon": savedPath})
			return
		}
	}

	writeJSON(w, http.StatusNotFound, map[string]string{"error": "no favicon found"})
}

func discoverIconCandidates(client *http.Client, base *url.URL) []string {
	var out []string
	seen := map[string]bool{}
	add := func(u string) {
		if u != "" && !seen[u] {
			seen[u] = true
			out = append(out, u)
		}
	}

	req, err := http.NewRequest(http.MethodGet, base.String(), nil)
	if err == nil {
		req.Header.Set("User-Agent", "Mozilla/5.0 YRM-Home/2.0")
		if resp, err := client.Do(req); err == nil {
			defer resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 400 {
				limited, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
				html := string(limited)
				for _, tag := range linkTagRe.FindAllString(html, -1) {
					relMatch := relAttrRe.FindStringSubmatch(tag)
					hrefMatch := hrefAttrRe.FindStringSubmatch(tag)
					if len(relMatch) < 2 || len(hrefMatch) < 2 {
						continue
					}
					rel := strings.ToLower(relMatch[1])
					if strings.Contains(rel, "icon") {
						if ref, err := url.Parse(strings.TrimSpace(hrefMatch[1])); err == nil {
							add(base.ResolveReference(ref).String())
						}
					}
				}
			}
		}
	}

	rootFavicon := &url.URL{Scheme: base.Scheme, Host: base.Host, Path: "/favicon.ico"}
	add(rootFavicon.String())
	rootPNG := &url.URL{Scheme: base.Scheme, Host: base.Host, Path: "/favicon.png"}
	add(rootPNG.String())
	return out
}

func (s *Server) downloadAndCacheIcon(client *http.Client, iconURL string) (string, bool) {
	req, err := http.NewRequest(http.MethodGet, iconURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 YRM-Home/2.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", false
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", false
	}

	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil || len(data) == 0 {
		return "", false
	}

	ext := extFromContentTypeOrURL(resp.Header.Get("Content-Type"), iconURL)
	if ext == "" {
		return "", false
	}

	sum := sha256.Sum256([]byte(iconURL))
	filename := hex.EncodeToString(sum[:12]) + ext
	dest := filepath.Join(s.store.DataDir, "icons", filename)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return "", false
	}
	return "/media/icons/" + filename, true
}

func extFromContentTypeOrURL(ct, rawURL string) string {
	ct = strings.ToLower(ct)
	switch {
	case strings.Contains(ct, "svg"):
		return ".svg"
	case strings.Contains(ct, "png"):
		return ".png"
	case strings.Contains(ct, "webp"):
		return ".webp"
	case strings.Contains(ct, "jpeg"), strings.Contains(ct, "jpg"):
		return ".jpg"
	case strings.Contains(ct, "icon"), strings.Contains(ct, "ico"):
		return ".ico"
	case strings.Contains(ct, "gif"):
		return ".gif"
	}

	if parsed, err := url.Parse(rawURL); err == nil {
		ext := strings.ToLower(filepath.Ext(parsed.Path))
		switch ext {
		case ".svg", ".png", ".webp", ".jpg", ".jpeg", ".ico", ".gif":
			return ext
		}
	}
	return ""
}

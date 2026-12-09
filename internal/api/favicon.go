package api

import (
	"bytes"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
)

var (
	linkTagRe  = regexp.MustCompile(`(?is)<link\b[^>]*>`)
	relAttrRe  = regexp.MustCompile(`(?is)\brel\s*=\s*["']?([^"'>]+?)["'\s>]`)
	hrefAttrRe = regexp.MustCompile(`(?is)\bhref\s*=\s*["']([^"']+)["']`)
	sizesRe    = regexp.MustCompile(`(?is)\bsizes\s*=\s*["']?(\d+)x\d+`)
	typeAttrRe = regexp.MustCompile(`(?is)\btype\s*=\s*["']([^"']+)["']`)
	titleRe    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
	slugCharRe = regexp.MustCompile(`[^a-z0-9-]+`)
)

// Icon library used when a site has no usable icon of its own:
// https://github.com/homarr-labs/dashboard-icons (icons for self-hosted apps).
const iconLibraryBase = "https://cdn.jsdelivr.net/gh/homarr-labs/dashboard-icons"

func newIconHTTPClient() *http.Client {
	return &http.Client{
		Timeout: 6 * time.Second,
		Transport: &http.Transport{
			TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, // allow self-signed internal services
		},
	}
}

// handleFetchIcon finds the best icon for an app and caches it under /media/icons.
// Order: the site's own icons (largest / SVG first), then the icon library by
// app name or image name. Also returns the page <title> to prefill the app name.
func (s *Server) handleFetchIcon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL   string `json:"url"`
		Name  string `json:"name"`  // optional hint for the icon library
		Image string `json:"image"` // optional container image, e.g. louislam/uptime-kuma:1
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid json"})
		return
	}
	rawURL := strings.TrimSpace(body.URL)
	parsed, err := url.Parse(rawURL)
	if err != nil || (parsed.Scheme != "http" && parsed.Scheme != "https") || parsed.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Enter a full http:// or https:// address."})
		return
	}

	client := newIconHTTPClient()
	page, pageErr := fetchPage(client, parsed)

	for _, candidate := range iconCandidates(client, page, parsed) {
		if savedPath, ok := s.downloadAndCacheIcon(client, candidate); ok {
			writeJSON(w, http.StatusOK, map[string]string{"icon": savedPath, "title": page.title, "source": "site"})
			return
		}
	}

	for _, slug := range librarySlugs(body.Name, body.Image, page.title, parsed) {
		for _, u := range []string{iconLibraryBase + "/svg/" + slug + ".svg", iconLibraryBase + "/png/" + slug + ".png"} {
			if savedPath, ok := s.downloadAndCacheIcon(client, u); ok {
				writeJSON(w, http.StatusOK, map[string]string{"icon": savedPath, "title": page.title, "source": "library"})
				return
			}
		}
	}

	msg := "This site has no icon we can use. Upload one instead."
	if pageErr != nil {
		msg = "Could not reach " + parsed.Host + " from yrm_home. Check the address, or upload an icon."
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": msg, "title": page.title})
}

type pageInfo struct {
	base  *url.URL // final URL after redirects
	html  string
	title string
}

func fetchPage(client *http.Client, u *url.URL) (pageInfo, error) {
	info := pageInfo{base: u}
	req, err := http.NewRequest(http.MethodGet, u.String(), nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 yrm_home")
	resp, err := client.Do(req)
	if err != nil {
		return info, err
	}
	defer resp.Body.Close()
	if resp.Request != nil && resp.Request.URL != nil {
		info.base = resp.Request.URL
	}
	if resp.StatusCode >= 400 {
		return info, errors.New(resp.Status)
	}
	data, _ := io.ReadAll(io.LimitReader(resp.Body, 512*1024))
	info.html = string(data)
	if m := titleRe.FindStringSubmatch(info.html); len(m) == 2 {
		info.title = strings.Join(strings.Fields(html.UnescapeString(m[1])), " ")
		if len(info.title) > 60 {
			info.title = ""
		}
	}
	return info, nil
}

type iconCandidate struct {
	url   string
	score int
}

// iconCandidates lists icon URLs best first: SVG and large icons (apple-touch,
// manifest) before small favicons.
func iconCandidates(client *http.Client, page pageInfo, origin *url.URL) []string {
	var list []iconCandidate
	seen := map[string]bool{}
	add := func(raw string, base *url.URL, score int) {
		ref, err := url.Parse(strings.TrimSpace(raw))
		if err != nil || raw == "" {
			return
		}
		u := base.ResolveReference(ref).String()
		if seen[u] {
			return
		}
		seen[u] = true
		list = append(list, iconCandidate{u, score})
	}

	base := page.base
	var manifestURL string
	for _, tag := range linkTagRe.FindAllString(page.html, -1) {
		relM := relAttrRe.FindStringSubmatch(tag)
		hrefM := hrefAttrRe.FindStringSubmatch(tag)
		if len(relM) < 2 || len(hrefM) < 2 {
			continue
		}
		rel := strings.ToLower(relM[1])
		href := html.UnescapeString(hrefM[1])
		if strings.Contains(rel, "manifest") {
			manifestURL = href
			continue
		}
		if !strings.Contains(rel, "icon") || strings.Contains(rel, "mask-icon") {
			continue
		}
		score := 32
		if m := sizesRe.FindStringSubmatch(tag); len(m) == 2 {
			if n, err := strconv.Atoi(m[1]); err == nil {
				score = n
			}
		}
		if strings.Contains(rel, "apple-touch-icon") && score < 180 {
			score = 180
		}
		if t := typeAttrRe.FindStringSubmatch(tag); len(t) == 2 && strings.Contains(t[1], "svg") || strings.HasSuffix(strings.ToLower(href), ".svg") {
			score = 1000
		}
		add(href, base, score)
	}

	if manifestURL != "" {
		if ref, err := url.Parse(manifestURL); err == nil {
			mu := base.ResolveReference(ref)
			for _, ic := range manifestIcons(client, mu) {
				add(ic.url, mu, ic.score)
			}
		}
	}

	root := &url.URL{Scheme: origin.Scheme, Host: origin.Host}
	add("/apple-touch-icon.png", root, 179)
	add("/favicon.svg", root, 999)
	add("/favicon.ico", root, 16)
	add("/favicon.png", root, 15)

	sort.SliceStable(list, func(i, j int) bool { return list[i].score > list[j].score })
	out := make([]string, len(list))
	for i, c := range list {
		out[i] = c.url
	}
	return out
}

func manifestIcons(client *http.Client, u *url.URL) []iconCandidate {
	resp, err := client.Get(u.String())
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	var m struct {
		Icons []struct {
			Src   string `json:"src"`
			Sizes string `json:"sizes"`
			Type  string `json:"type"`
		} `json:"icons"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256*1024)).Decode(&m); err != nil {
		return nil
	}
	var out []iconCandidate
	for _, ic := range m.Icons {
		score := 48
		if f := strings.Fields(ic.Sizes); len(f) > 0 {
			if n, err := strconv.Atoi(strings.SplitN(f[len(f)-1], "x", 2)[0]); err == nil {
				score = n
			}
		}
		if strings.Contains(ic.Type, "svg") {
			score = 1000
		}
		if score > 512 && score != 1000 {
			score = 512 // huge PNGs are no better on a 68 px tile
		}
		out = append(out, iconCandidate{ic.Src, score})
	}
	return out
}

// librarySlugs guesses icon-library names: "louislam/uptime-kuma:1" → "uptime-kuma".
func librarySlugs(name, image, title string, u *url.URL) []string {
	var out []string
	seen := map[string]bool{}
	add := func(v string) {
		v = strings.ToLower(strings.TrimSpace(v))
		v = strings.NewReplacer(" ", "-", "_", "-", ".", "-").Replace(v)
		v = strings.Trim(slugCharRe.ReplaceAllString(v, ""), "-")
		if len(v) >= 2 && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	if image != "" {
		img := image
		if i := strings.LastIndex(img, "@"); i > 0 {
			img = img[:i]
		}
		if i := strings.LastIndex(img, ":"); i > strings.LastIndex(img, "/") {
			img = img[:i]
		}
		parts := strings.Split(img, "/")
		add(parts[len(parts)-1])
	}
	add(name)
	add(title)
	// kuma.example.com → kuma
	if host := u.Hostname(); host != "" && strings.Contains(host, ".") && !isIPHost(host) {
		add(strings.Split(host, ".")[0])
	}
	return out
}

func isIPHost(h string) bool {
	return strings.Trim(h, "0123456789.:[]abcdef") == ""
}

func (s *Server) downloadAndCacheIcon(client *http.Client, iconURL string) (string, bool) {
	req, err := http.NewRequest(http.MethodGet, iconURL, nil)
	if err != nil {
		return "", false
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 yrm_home")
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

	// Trust the bytes, not the URL: single-page apps answer every path with their HTML page.
	ext := sniffImageExt(data)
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

func sniffImageExt(data []byte) string {
	head := bytes.ToLower(bytes.TrimSpace(data[:min(len(data), 1024)]))
	if bytes.Contains(head, []byte("<svg")) && !bytes.Contains(head, []byte("<html")) {
		return ".svg"
	}
	if len(data) >= 4 && data[0] == 0 && data[1] == 0 && data[2] == 1 && data[3] == 0 {
		return ".ico"
	}
	switch http.DetectContentType(data) {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	case "image/x-icon", "image/vnd.microsoft.icon":
		return ".ico"
	}
	return ""
}

package api

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"yrm_docker/internal/docker"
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

// iconLibraryClient checks certificates; siteIconClient does not, because internal
// services are often self-signed.
var (
	iconLibraryClient = &http.Client{Timeout: 3 * time.Second}
	siteIconClient    = &http.Client{
		Timeout:   3 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
	}
)

// handleFetchIcon finds the best icon for an app and caches it under /media/icons.
// Order: the site's own icons (SVG / large first), then the icon library by
// image name or app name. Also returns the page <title> to prefill the app name.
//
// Everything runs in parallel under one deadline, so a slow or unreachable
// address costs a few seconds at most. When the app is linked to a container
// and its LAN address is not reachable from inside yrm_docker (common: the host
// firewall blocks containers from the host's own IP), the page is fetched
// through the Docker network instead (gateway:hostPort or containerIP:port).
func (s *Server) handleFetchIcon(w http.ResponseWriter, r *http.Request) {
	var body struct {
		URL       string `json:"url"`
		Name      string `json:"name"`      // optional hint for the icon library
		Image     string `json:"image"`     // optional container image, e.g. louislam/uptime-kuma:1
		Container string `json:"container"` // optional linked container name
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

	start := time.Now()
	ctx, cancel := context.WithTimeout(r.Context(), 6*time.Second)
	defer cancel()
	client := siteIconClient

	image := body.Image
	bases := []*url.URL{parsed}
	if body.Container != "" {
		alts, img := s.containerAddresses(ctx, body.Container, parsed)
		bases = append(bases, alts...)
		if image == "" {
			image = img
		}
	}

	page, via, pageErr := firstPage(ctx, client, bases)
	tPage := time.Since(start)

	icon, source := "", ""
	if pageErr == nil {
		if data, u, ok := firstImage(ctx, client, iconCandidates(ctx, client, page)); ok {
			icon, source = s.saveIcon(u, data), "site"
		}
	}
	tSite := time.Since(start)

	if icon == "" {
		var lib []string
		for _, slug := range librarySlugs(body.Name, image, page.title, parsed) {
			lib = append(lib, iconLibraryBase+"/svg/"+slug+".svg", iconLibraryBase+"/png/"+slug+".png")
		}
		if data, u, ok := firstImage(ctx, iconLibraryClient, lib); ok {
			icon, source = s.saveIcon(u, data), "library"
		}
	}

	viaText := "-"
	if via != nil {
		viaText = via.Host
	}
	tried := make([]string, 0, len(bases))
	for _, b := range bases {
		tried = append(tried, b.Host)
	}
	log.Printf("[icons] %s via %s (tried %s): page %v (%v), site icons done %v, total %v → %s",
		parsed.Host, viaText, strings.Join(tried, ", "), tPage.Round(time.Millisecond), errText(pageErr),
		tSite.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), orDash(source))

	if icon != "" {
		writeJSON(w, http.StatusOK, map[string]string{"icon": icon, "title": page.title, "source": source})
		return
	}
	msg := "This site has no icon we can use. Upload one instead."
	if pageErr != nil {
		msg = "Could not reach " + parsed.Host + " from yrm_docker. Check the address, or upload an icon."
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": msg, "title": page.title})
}

func errText(err error) string {
	if err == nil {
		return "ok"
	}
	return err.Error()
}

func orDash(s string) string {
	if s == "" {
		return "none"
	}
	return s
}

// containerAddresses returns other ways to reach a linked container's web port from
// inside yrm_docker: the Docker gateway with the published port, and the container's
// own IP with the container port. Also returns the container's image.
func (s *Server) containerAddresses(ctx context.Context, name string, orig *url.URL) ([]*url.URL, string) {
	list, err := s.docker.ListContainers(ctx)
	if err != nil {
		return nil, ""
	}
	var c *docker.ContainerSummary
	for i := range list {
		if strings.EqualFold(list[i].Name, name) {
			c = &list[i]
			break
		}
	}
	if c == nil {
		return nil, ""
	}
	type mapping struct{ host, cont string }
	var maps []mapping
	for _, p := range c.Ports {
		m := portRe.FindStringSubmatch(p)
		if len(m) == 3 {
			maps = append(maps, mapping{m[1], m[2]})
		}
	}
	// The mapping that matches the URL's port; otherwise the first one.
	var pick *mapping
	for i := range maps {
		if maps[i].host == orig.Port() {
			pick = &maps[i]
			break
		}
	}
	if pick == nil && len(maps) > 0 {
		pick = &maps[0]
	}
	if pick == nil {
		return nil, c.Image
	}
	mk := func(host string) *url.URL {
		return &url.URL{Scheme: "http", Host: host, Path: orig.Path, RawQuery: orig.RawQuery}
	}
	var out []*url.URL
	if gw := defaultGateway(); gw != "" {
		out = append(out, mk(net.JoinHostPort(gw, pick.host)))
	}
	for _, n := range c.Networks {
		if n.IP != "" {
			out = append(out, mk(net.JoinHostPort(n.IP, pick.cont)))
		}
	}
	return out, c.Image
}

var portRe = regexp.MustCompile(`^(\d+)→(\d+)/tcp$`)

// defaultGateway reads this container's default gateway (the Docker bridge on the host).
func defaultGateway() string {
	data, err := os.ReadFile("/proc/net/route")
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(data), "\n")[1:] {
		f := strings.Fields(line)
		if len(f) < 3 || f[1] != "00000000" {
			continue
		}
		v, err := strconv.ParseUint(f[2], 16, 32)
		if err != nil || v == 0 {
			continue
		}
		return net.IPv4(byte(v), byte(v>>8), byte(v>>16), byte(v>>24)).String()
	}
	return ""
}

// firstPage loads every base address at once and keeps the earliest one in the
// list that answered (the real URL wins when it works).
func firstPage(ctx context.Context, client *http.Client, bases []*url.URL) (pageInfo, *url.URL, error) {
	type res struct {
		page pageInfo
		err  error
	}
	results := make([]chan res, len(bases))
	for i, b := range bases {
		results[i] = make(chan res, 1)
		go func(i int, b *url.URL) {
			p, err := fetchPage(ctx, client, b)
			results[i] <- res{p, err}
		}(i, b)
	}
	var firstErr error
	for i := range bases {
		r := <-results[i]
		if r.err == nil {
			return r.page, bases[i], nil
		}
		if firstErr == nil {
			firstErr = r.err
		}
	}
	return pageInfo{base: bases[0]}, nil, firstErr
}

// firstImage downloads up to 8 URLs at once and returns the earliest one in the
// list (best ranked) whose bytes are really an image.
func firstImage(ctx context.Context, client *http.Client, urls []string) ([]byte, string, bool) {
	if len(urls) > 8 {
		urls = urls[:8]
	}
	results := make([]chan []byte, len(urls))
	for i, u := range urls {
		results[i] = make(chan []byte, 1)
		go func(i int, u string) {
			results[i] <- downloadImage(ctx, client, u)
		}(i, u)
	}
	for i := range urls {
		if data := <-results[i]; data != nil {
			return data, urls[i], true
		}
	}
	return nil, "", false
}

type pageInfo struct {
	base  *url.URL // final URL after redirects
	html  string
	title string
}

func fetchPage(ctx context.Context, client *http.Client, u *url.URL) (pageInfo, error) {
	info := pageInfo{base: u}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return info, err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 yrm_docker")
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
func iconCandidates(ctx context.Context, client *http.Client, page pageInfo) []string {
	origin := page.base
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
			for _, ic := range manifestIcons(ctx, client, mu) {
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

func manifestIcons(ctx context.Context, client *http.Client, u *url.URL) []iconCandidate {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return nil
	}
	resp, err := client.Do(req)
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

// downloadImage returns the bytes when the URL really serves an image, else nil.
func downloadImage(ctx context.Context, client *http.Client, iconURL string) []byte {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, iconURL, nil)
	if err != nil {
		return nil
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 yrm_docker")
	resp, err := client.Do(req)
	if err != nil {
		return nil
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1024*1024))
	if err != nil || len(data) == 0 || sniffImageExt(data) == "" {
		// Trust the bytes, not the URL: single-page apps answer every path with their HTML page.
		return nil
	}
	return data
}

func (s *Server) saveIcon(iconURL string, data []byte) string {
	sum := sha256.Sum256([]byte(iconURL))
	filename := hex.EncodeToString(sum[:12]) + sniffImageExt(data)
	dest := filepath.Join(s.store.DataDir, "icons", filename)
	if err := os.WriteFile(dest, data, 0o644); err != nil {
		return ""
	}
	return "/media/icons/" + filename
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

package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// handleAppEmbed says whether an app refuses to be shown inside the panel
// (?panel=<origin of the panel>). The browser knows, but does not tell the page.
// An app that cannot be reached from here counts as not blocked.
func (s *Server) handleAppEmbed(w http.ResponseWriter, r *http.Request) {
	id, ok := parseIDParam(r, "id")
	panel, err := url.Parse(r.URL.Query().Get("panel"))
	if !ok || err != nil || panel.Host == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid request"})
		return
	}
	apps, err := s.store.ListApps()
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": err.Error()})
		return
	}
	for _, a := range apps {
		if a.ID != id {
			continue
		}
		ctx, cancel := context.WithTimeout(r.Context(), 4*time.Second)
		defer cancel()
		blocked := false
		if app, err := url.Parse(strings.TrimSpace(a.URL)); err == nil && (app.Scheme == "http" || app.Scheme == "https") && app.Host != "" {
			bases := []*url.URL{app}
			// Only for a plain published port: a proxy in front may change the headers.
			if a.DockerContainer != "" && app.Scheme == "http" && app.Port() != "" {
				alts, _ := s.containerAddresses(ctx, a.DockerContainer, app)
				bases = append(bases, alts...)
			}
			if h, final, err := firstHeaders(ctx, bases); err == nil {
				blocked = embedBlocked(h, final, panel)
			}
		}
		writeJSON(w, http.StatusOK, map[string]any{"blocked": blocked})
		return
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "app not found"})
}

// firstHeaders asks every address at once and keeps the earliest one in the list that
// answered, with the address the browser would end up at.
func firstHeaders(ctx context.Context, bases []*url.URL) (http.Header, *url.URL, error) {
	client := newIconHTTPClient()
	defer client.CloseIdleConnections()
	type res struct {
		header http.Header
		final  *url.URL
		err    error
	}
	results := make([]chan res, len(bases))
	for i, b := range bases {
		results[i] = make(chan res, 1)
		go func() {
			req, err := http.NewRequestWithContext(ctx, http.MethodGet, b.String(), nil)
			if err != nil {
				results[i] <- res{err: err}
				return
			}
			req.Header.Set("User-Agent", "Mozilla/5.0 yrm_docker")
			resp, err := client.Do(req)
			if err != nil {
				results[i] <- res{err: err}
				return
			}
			_ = resp.Body.Close()
			final := resp.Request.URL
			if i > 0 {
				final = bases[0] // the browser does not use the inner address
			}
			results[i] <- res{resp.Header, final, nil}
		}()
	}
	for _, ch := range results {
		if r := <-ch; r.err == nil {
			return r.header, r.final, nil
		}
	}
	return nil, nil, errors.New("not reachable")
}

// embedBlocked applies the browser's rules: frame-ancestors decides when present,
// X-Frame-Options otherwise.
func embedBlocked(h http.Header, app, panel *url.URL) bool {
	found := false
	for _, policy := range strings.Split(strings.Join(h.Values("Content-Security-Policy"), ","), ",") {
		for _, directive := range strings.Split(policy, ";") {
			f := strings.Fields(strings.ToLower(directive))
			if len(f) == 0 || f[0] != "frame-ancestors" {
				continue
			}
			found = true
			allowed := false
			for _, source := range f[1:] {
				allowed = allowed || sourceMatches(source, app, panel)
			}
			if !allowed {
				return true // every policy has to allow it
			}
			break // a repeated directive is ignored
		}
	}
	if found {
		return false
	}
	for _, v := range strings.Split(strings.Join(h.Values("X-Frame-Options"), ","), ",") {
		switch strings.ToLower(strings.TrimSpace(v)) {
		case "deny":
			return true
		case "sameorigin":
			if !sameOrigin(app, panel) {
				return true
			}
		}
	}
	return false
}

func sourceMatches(source string, app, panel *url.URL) bool {
	switch {
	case source == "*":
		return true
	case source == "'self'":
		return sameOrigin(app, panel)
	case strings.HasPrefix(source, "'"): // 'none'
		return false
	case strings.HasSuffix(source, ":"):
		return schemeMatches(strings.TrimSuffix(source, ":"), panel.Scheme)
	}
	scheme, rest, ok := strings.Cut(source, "://")
	if !ok {
		scheme, rest = app.Scheme, source
	}
	if !schemeMatches(scheme, panel.Scheme) {
		return false
	}
	rest, _, _ = strings.Cut(rest, "/")
	host, port := rest, ""
	if h, p, err := net.SplitHostPort(rest); err == nil {
		host, port = h, p
	}
	if port != "*" && port != portOf(panel) && (port != "" || portOf(panel) != defaultPort(panel.Scheme)) {
		return false
	}
	name := strings.ToLower(panel.Hostname())
	if suffix, wild := strings.CutPrefix(host, "*"); wild {
		return strings.HasSuffix(name, suffix)
	}
	return strings.Trim(host, "[]") == name
}

// A source for http also covers https.
func schemeMatches(source, scheme string) bool {
	return source == scheme || source == "http" && scheme == "https"
}

func sameOrigin(a, b *url.URL) bool {
	return a.Scheme == b.Scheme && strings.EqualFold(a.Hostname(), b.Hostname()) && portOf(a) == portOf(b)
}

func portOf(u *url.URL) string {
	if p := u.Port(); p != "" {
		return p
	}
	return defaultPort(u.Scheme)
}

func defaultPort(scheme string) string {
	if scheme == "https" {
		return "443"
	}
	return "80"
}

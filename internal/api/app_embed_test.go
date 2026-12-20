package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
)

func mustURL(t *testing.T, s string) *url.URL {
	t.Helper()
	u, err := url.Parse(s)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestEmbedBlocked(t *testing.T) {
	const lan, domain = "http://192.168.1.5:10443", "https://panel.example.com"
	for _, c := range []struct {
		xfo, csp, panel string
		want            bool
	}{
		{"", "", lan, false},
		{"DENY", "", lan, true},
		{"SAMEORIGIN", "", lan, true}, // same host, other port
		{"SameOrigin", "", "http://192.168.1.5:3001", false},
		{"ALLOWALL", "", lan, false},
		{"", "default-src 'self'", lan, false},
		{"", "default-src 'self'; frame-ancestors 'none'", lan, true},
		{"", "frame-ancestors 'self'", lan, true},
		{"", "frame-ancestors", lan, true},
		{"DENY", "frame-ancestors *", lan, false}, // frame-ancestors wins
		{"", "frame-ancestors 'self' http://192.168.1.5:10443", lan, false},
		{"", "frame-ancestors 192.168.1.5:*", lan, false},
		{"", "frame-ancestors 192.168.1.5", lan, true},
		{"", "frame-ancestors https:", lan, true},
		{"", "frame-ancestors https:", domain, false},
		{"", "frame-ancestors https://*.example.com", domain, false},
		{"", "frame-ancestors panel.example.com", domain, false},
		{"", "frame-ancestors https://*.other.com", domain, true},
		{"", "frame-ancestors *, frame-ancestors 'none'", lan, true},
	} {
		h := http.Header{}
		if c.xfo != "" {
			h.Set("X-Frame-Options", c.xfo)
		}
		if c.csp != "" {
			h.Set("Content-Security-Policy", c.csp)
		}
		if got := embedBlocked(h, mustURL(t, "http://192.168.1.5:3001/"), mustURL(t, c.panel)); got != c.want {
			t.Errorf("xfo %q csp %q panel %s: blocked = %v", c.xfo, c.csp, c.panel, got)
		}
	}
}

func TestFirstHeaders(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/login", http.StatusFound)
			return
		}
		w.Header().Set("X-Frame-Options", "DENY")
		w.WriteHeader(http.StatusUnauthorized)
	}))
	defer up.Close()
	gone := httptest.NewServer(nil)
	gone.Close()

	// The page after a redirect counts, also when it asks for a login.
	h, final, err := firstHeaders(context.Background(), []*url.URL{mustURL(t, up.URL+"/")})
	if err != nil || h.Get("X-Frame-Options") != "DENY" || final.Path != "/login" {
		t.Errorf("direct: %v %v %v", h, final, err)
	}
	// Reached another way, the app still has the address the browser uses.
	h, final, err = firstHeaders(context.Background(), []*url.URL{mustURL(t, gone.URL), mustURL(t, up.URL+"/")})
	if err != nil || h.Get("X-Frame-Options") != "DENY" || final.String() != gone.URL {
		t.Errorf("fallback: %v %v %v", h, final, err)
	}
	if _, _, err = firstHeaders(context.Background(), []*url.URL{mustURL(t, gone.URL)}); err == nil {
		t.Error("unreachable: want an error")
	}
}

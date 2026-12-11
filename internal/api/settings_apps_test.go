package api

import "testing"

func TestSafeAppURL(t *testing.T) {
	cases := map[string]bool{
		"http://192.168.0.5:3000": true,
		"https://example.com":     true,
		"smb://nas/share":         true,
		"/relative/path":          true,
		"javascript:alert(1)":     false,
		"JavaScript:alert(1)":     false,
		" java\tscript:alert(1)":  false,
		"data:text/html,<b>x</b>": false,
		"vbscript:msgbox":         false,
	}
	for u, want := range cases {
		if got := safeAppURL(u); got != want {
			t.Errorf("safeAppURL(%q) = %v, want %v", u, got, want)
		}
	}
}

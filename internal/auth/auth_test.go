package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"yrm_docker/internal/db"
)

// Signing out removes only this browser's session.
func TestDestroySessionKeepsOtherDevices(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	m := NewManager(store)

	cookieOf := func() string {
		rec := httptest.NewRecorder()
		if _, err := m.CreateSession(rec, httptest.NewRequest("POST", "/api/auth/login", nil), true); err != nil {
			t.Fatal(err)
		}
		for _, c := range rec.Result().Cookies() {
			if c.Name == SessionCookieName {
				return c.Value
			}
		}
		t.Fatal("no session cookie")
		return ""
	}
	mine, other := cookieOf(), cookieOf()

	req := httptest.NewRequest("POST", "/api/auth/logout", nil)
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: mine})
	rec := httptest.NewRecorder()
	if err := m.DestroySession(rec, req); err != nil {
		t.Fatal(err)
	}
	cleared := false
	for _, c := range rec.Result().Cookies() {
		if c.Name == SessionCookieName && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Error("cookie not cleared")
	}

	alive := func(token string) bool {
		r := httptest.NewRequest("GET", "/api/auth/me", nil)
		r.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})
		_, ok := m.CheckAndRenew(httptest.NewRecorder(), r)
		return ok
	}
	if alive(mine) {
		t.Error("signed-out session still valid")
	}
	if !alive(other) {
		t.Error("other device was signed out too")
	}
}

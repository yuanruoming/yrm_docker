package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"net/http"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"yrm_home/internal/db"
)

const (
	SessionCookieName = "yrm_session"
	SessionTTL        = 30 * 24 * time.Hour
	MaxLoginFailures  = 5
	LockoutDuration   = 60 * time.Second
)

// Session represents an authenticated admin session.
type Session struct {
	Token     string
	CSRFToken string
	ExpiresAt time.Time
}

type failRecord struct {
	count       int
	lockedUntil time.Time
}

// Manager handles admin password verification, rate limiting, and 30-day sliding sessions.
type Manager struct {
	store *db.Store
	mu    sync.Mutex
	fails map[string]*failRecord
}

// NewManager creates a new auth Manager.
func NewManager(store *db.Store) *Manager {
	return &Manager{
		store: store,
		fails: make(map[string]*failRecord),
	}
}

func randomHex(bytesLen int) (string, error) {
	buf := make([]byte, bytesLen)
	if _, err := rand.Read(buf); err != nil {
		return "", err
	}
	return hex.EncodeToString(buf), nil
}

// CheckRateLimit returns remaining lockout duration if the client key is currently locked out.
func (m *Manager) CheckRateLimit(clientKey string) (time.Duration, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rec, ok := m.fails[clientKey]
	if !ok {
		return 0, false
	}
	if time.Now().Before(rec.lockedUntil) {
		return time.Until(rec.lockedUntil), true
	}
	return 0, false
}

// RecordLoginFailure increments the failure count and locks out after MaxLoginFailures.
func (m *Manager) RecordLoginFailure(clientKey string) {
	m.mu.Lock()
	defer m.mu.Unlock()

	rec, ok := m.fails[clientKey]
	if !ok || time.Now().After(rec.lockedUntil.Add(5*time.Minute)) {
		rec = &failRecord{}
		m.fails[clientKey] = rec
	}
	rec.count++
	if rec.count >= MaxLoginFailures {
		rec.lockedUntil = time.Now().Add(LockoutDuration)
		rec.count = 0
	}
}

// ClearLoginFailures resets failure tracking after a successful login.
func (m *Manager) ClearLoginFailures(clientKey string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.fails, clientKey)
}

// VerifyPassword checks the plaintext password against the stored bcrypt hash.
func (m *Manager) VerifyPassword(password string) bool {
	var hash string
	err := m.store.DB.QueryRow(`SELECT value FROM settings WHERE key = 'admin_password_hash'`).Scan(&hash)
	if err != nil || hash == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}

// UpdatePassword updates the stored admin bcrypt hash.
func (m *Manager) UpdatePassword(newPassword string) error {
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	_, err = m.store.DB.Exec(
		`INSERT INTO settings(key, value) VALUES('admin_password_hash', ?) ON CONFLICT(key) DO UPDATE SET value=excluded.value`,
		string(hash),
	)
	return err
}

// CreateSession creates a 30-day session in SQLite and sets the session cookie.
func (m *Manager) CreateSession(w http.ResponseWriter, r *http.Request) (*Session, error) {
	token, err := randomHex(32)
	if err != nil {
		return nil, err
	}
	csrf, err := randomHex(24)
	if err != nil {
		return nil, err
	}

	now := time.Now()
	expires := now.Add(SessionTTL)
	_, err = m.store.DB.Exec(
		`INSERT INTO sessions(token, csrf_token, expires_at, created_at, last_seen_at) VALUES(?, ?, ?, ?, ?)`,
		token, csrf, expires.Unix(), now.Unix(), now.Unix(),
	)
	if err != nil {
		return nil, err
	}

	sess := &Session{Token: token, CSRFToken: csrf, ExpiresAt: expires}
	setSessionCookie(w, r, token, expires)
	return sess, nil
}

// CheckAndRenew validates the cookie, deletes expired sessions, and extends valid sessions by 30 days.
func (m *Manager) CheckAndRenew(w http.ResponseWriter, r *http.Request) (*Session, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return nil, false
	}

	var csrf string
	var expiresUnix int64
	err = m.store.DB.QueryRow(
		`SELECT csrf_token, expires_at FROM sessions WHERE token = ?`,
		c.Value,
	).Scan(&csrf, &expiresUnix)
	if err == sql.ErrNoRows || err != nil {
		return nil, false
	}

	now := time.Now()
	if now.Unix() > expiresUnix {
		_, _ = m.store.DB.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
		clearSessionCookie(w, r)
		return nil, false
	}

	newExpiry := now.Add(SessionTTL)
	_, _ = m.store.DB.Exec(
		`UPDATE sessions SET expires_at = ?, last_seen_at = ? WHERE token = ?`,
		newExpiry.Unix(), now.Unix(), c.Value,
	)
	setSessionCookie(w, r, c.Value, newExpiry)

	return &Session{Token: c.Value, CSRFToken: csrf, ExpiresAt: newExpiry}, true
}

// DestroySession removes the current session from SQLite and clears the cookie.
func (m *Manager) DestroySession(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(SessionCookieName); err == nil && c.Value != "" {
		_, _ = m.store.DB.Exec(`DELETE FROM sessions WHERE token = ?`, c.Value)
	}
	clearSessionCookie(w, r)
}

// DestroyAllSessions removes all active sessions from SQLite and clears the current cookie.
func (m *Manager) DestroyAllSessions(w http.ResponseWriter, r *http.Request) error {
	if _, err := m.store.DB.Exec(`DELETE FROM sessions`); err != nil {
		return err
	}
	clearSessionCookie(w, r)
	return nil
}

// RequireAdmin enforces a valid session and CSRF token on state-changing HTTP methods.
func (m *Manager) RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sess, ok := m.CheckAndRenew(w, r)
		if !ok {
			http.Error(w, `{"error":"authentication required"}`, http.StatusUnauthorized)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead && r.Method != http.MethodOptions {
			provided := r.Header.Get("X-CSRF-Token")
			if provided == "" || subtle.ConstantTimeCompare([]byte(provided), []byte(sess.CSRFToken)) != 1 {
				http.Error(w, `{"error":"invalid csrf token"}`, http.StatusForbidden)
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || r.Header.Get("X-Forwarded-Proto") == "https"
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(SessionTTL.Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		MaxAge:   -1,
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

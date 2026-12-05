package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"muse-multi-web/internal/crypto"
	"muse-multi-web/internal/db"
)

const (
	SessionCookieName = "muse_multi_session"
	sessionTTL        = 24 * time.Hour
	maxLoginFailures  = 5
	lockoutWindow     = 15 * time.Minute
)

type failRecord struct {
	Count       int
	WindowStart time.Time
	LockedUntil time.Time
}

// Manager provides single-owner authentication, brute-force rate limiting,
// HMAC-signed HttpOnly session cookies, and CSRF/security header enforcement.
type Manager struct {
	store         *db.Store
	adminUsername string
	defaultHash   string
	sessionSecret []byte
	cookieSecure  bool

	mu       sync.Mutex
	failures map[string]*failRecord
}

// NewManager creates an auth Manager backed by SQLite app_settings for password overrides and token_version.
func NewManager(store *db.Store, adminUsername, defaultHash, sessionSecret string, cookieSecure bool) *Manager {
	sum := sha256.Sum256([]byte(sessionSecret))
	return &Manager{
		store:         store,
		adminUsername: adminUsername,
		defaultHash:   defaultHash,
		sessionSecret: sum[:],
		cookieSecure:  cookieSecure,
		failures:      make(map[string]*failRecord),
	}
}

func (m *Manager) currentPasswordHash(ctx context.Context) string {
	if override, err := m.store.GetSetting(ctx, "admin_password_hash_override"); err == nil && strings.TrimSpace(override) != "" {
		return override
	}
	return m.defaultHash
}

func (m *Manager) currentTokenVersion(ctx context.Context) int {
	raw, err := m.store.GetSetting(ctx, "token_version")
	if err != nil || raw == "" {
		return 1
	}
	v, err := strconv.Atoi(raw)
	if err != nil || v < 1 {
		return 1
	}
	return v
}

func (m *Manager) bumpTokenVersion(ctx context.Context) (int, error) {
	next := m.currentTokenVersion(ctx) + 1
	if err := m.store.SetSetting(ctx, "token_version", strconv.Itoa(next)); err != nil {
		return 0, err
	}
	return next, nil
}

// Authenticate verifies username/password against rate limits and returns a signed session token.
func (m *Manager) Authenticate(ctx context.Context, ip, username, password string) (string, int, error) {
	key := rateLimitKey(ip, username)
	if retrySec := m.checkLocked(key); retrySec > 0 {
		return "", retrySec, errors.New("terlalu banyak percobaan login gagal; coba lagi nanti")
	}

	userMatch := subtle.ConstantTimeCompare([]byte(strings.TrimSpace(username)), []byte(m.adminUsername)) == 1
	pwHash := m.currentPasswordHash(ctx)
	pwMatch, _ := crypto.VerifyPassword(password, pwHash)

	if !userMatch || !pwMatch {
		retrySec := m.recordFailure(key)
		if retrySec > 0 {
			return "", retrySec, errors.New("terlalu banyak percobaan login gagal; coba lagi nanti")
		}
		return "", 0, errors.New("Username atau password salah.")
	}

	m.clearFailure(key)
	ver := m.currentTokenVersion(ctx)
	token := m.signToken(m.adminUsername, ver, time.Now().Add(sessionTTL))
	return token, 0, nil
}

// ChangePassword verifies currentPassword, sets a new Argon2id hash, and bumps token_version.
func (m *Manager) ChangePassword(ctx context.Context, currentPassword, newPassword string) (string, error) {
	pwHash := m.currentPasswordHash(ctx)
	ok, err := crypto.VerifyPassword(currentPassword, pwHash)
	if err != nil || !ok {
		return "", errors.New("password saat ini tidak cocok")
	}
	newHash, err := crypto.HashPassword(newPassword)
	if err != nil {
		return "", err
	}
	if err := m.store.SetSetting(ctx, "admin_password_hash_override", newHash); err != nil {
		return "", err
	}
	ver, err := m.bumpTokenVersion(ctx)
	if err != nil {
		return "", err
	}
	return m.signToken(m.adminUsername, ver, time.Now().Add(sessionTTL)), nil
}

// SetSessionCookie writes the signed HttpOnly session cookie.
func (m *Manager) SetSessionCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    token,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.cookieSecure,
		MaxAge:   int(sessionTTL.Seconds()),
	})
}

// ClearSessionCookie deletes the session cookie from the browser.
func (m *Manager) ClearSessionCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{
		Name:     SessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   m.cookieSecure,
		MaxAge:   -1,
	})
}

// VerifyRequest validates the caller's session cookie against HMAC signature, expiry, and token_version.
func (m *Manager) VerifyRequest(r *http.Request) (string, bool) {
	c, err := r.Cookie(SessionCookieName)
	if err != nil || c.Value == "" {
		return "", false
	}
	username, ver, exp, ok := m.verifyToken(c.Value)
	if !ok {
		return "", false
	}
	if time.Now().Unix() > exp {
		return "", false
	}
	if subtle.ConstantTimeCompare([]byte(username), []byte(m.adminUsername)) != 1 {
		return "", false
	}
	if ver != m.currentTokenVersion(r.Context()) {
		return "", false
	}
	return username, true
}

// RequireAuth enforces a valid owner session and CSRF checks on mutating API calls.
func (m *Manager) RequireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if _, ok := m.VerifyRequest(r); !ok {
			if strings.HasPrefix(r.URL.Path, "/api/") {
				writeJSONError(w, http.StatusUnauthorized, "Sesi tidak valid atau telah berakhir")
				return
			}
			http.Error(w, "Unauthorized", http.StatusUnauthorized)
			return
		}

		if strings.HasPrefix(r.URL.Path, "/api/") && isMutatingMethod(r.Method) {
			if !m.validateCSRF(r) {
				writeJSONError(w, http.StatusForbidden, "Validasi CSRF gagal")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// SecurityHeaders adds hardened HTTP response headers across the entire server.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		if strings.HasPrefix(r.URL.Path, "/vnc-static/") {
			w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		} else if !strings.HasPrefix(r.URL.Path, "/proxy/") {
			w.Header().Set("X-Frame-Options", "DENY")
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) validateCSRF(r *http.Request) bool {
	if r.Header.Get("X-Requested-With") != "MuseMultiWeb" {
		return false
	}
	origin := strings.TrimSpace(r.Header.Get("Origin"))
	if origin != "" {
		u, err := url.Parse(origin)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	referer := strings.TrimSpace(r.Header.Get("Referer"))
	if origin == "" && referer != "" {
		u, err := url.Parse(referer)
		if err != nil || !strings.EqualFold(u.Host, r.Host) {
			return false
		}
	}
	return true
}

func (m *Manager) signToken(username string, ver int, expiresAt time.Time) string {
	payload := fmt.Sprintf("%s|%d|%d", base64.RawURLEncoding.EncodeToString([]byte(username)), ver, expiresAt.Unix())
	mac := hmac.New(sha256.New, m.sessionSecret)
	_, _ = mac.Write([]byte(payload))
	sig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	return payload + "." + sig
}

func (m *Manager) verifyToken(token string) (string, int, int64, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 2 {
		return "", 0, 0, false
	}
	payload, sigB64 := parts[0], parts[1]
	mac := hmac.New(sha256.New, m.sessionSecret)
	_, _ = mac.Write([]byte(payload))
	expectedSig := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if subtle.ConstantTimeCompare([]byte(sigB64), []byte(expectedSig)) != 1 {
		return "", 0, 0, false
	}

	fields := strings.Split(payload, "|")
	if len(fields) != 3 {
		return "", 0, 0, false
	}
	userBytes, err := base64.RawURLEncoding.DecodeString(fields[0])
	if err != nil {
		return "", 0, 0, false
	}
	ver, err := strconv.Atoi(fields[1])
	if err != nil {
		return "", 0, 0, false
	}
	exp, err := strconv.ParseInt(fields[2], 10, 64)
	if err != nil {
		return "", 0, 0, false
	}
	return string(userBytes), ver, exp, true
}

func (m *Manager) checkLocked(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.failures[key]
	if !ok {
		return 0
	}
	now := time.Now()
	if !rec.LockedUntil.IsZero() && now.Before(rec.LockedUntil) {
		return int(rec.LockedUntil.Sub(now).Seconds()) + 1
	}
	if now.Sub(rec.WindowStart) > lockoutWindow {
		delete(m.failures, key)
	}
	return 0
}

func (m *Manager) recordFailure(key string) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now()
	rec, ok := m.failures[key]
	if !ok || now.Sub(rec.WindowStart) > lockoutWindow {
		rec = &failRecord{Count: 0, WindowStart: now}
		m.failures[key] = rec
	}
	rec.Count++
	if rec.Count >= maxLoginFailures {
		rec.LockedUntil = now.Add(lockoutWindow)
		return int(lockoutWindow.Seconds())
	}
	return 0
}

func (m *Manager) clearFailure(key string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.failures, key)
}

func rateLimitKey(ip, username string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(ip))
	if err != nil {
		host = strings.TrimSpace(ip)
	}
	return strings.ToLower(host) + "|" + strings.ToLower(strings.TrimSpace(username))
}

func isMutatingMethod(method string) bool {
	switch method {
	case http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{"error": msg})
}

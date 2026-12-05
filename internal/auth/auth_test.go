package auth

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"muse-multi-web/internal/crypto"
	"muse-multi-web/internal/db"
)

func TestAuthenticateRateLimitAndSessionLifecycle(t *testing.T) {
	store, err := db.Open(t.TempDir())
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer store.Close()

	hash, err := crypto.HashPassword("StrongPass#2026")
	if err != nil {
		t.Fatalf("HashPassword failed: %v", err)
	}

	mgr := NewManager(store, "admin", hash, strings.Repeat("s", 64), false)
	ctx := context.Background()

	// Wrong username vs wrong password should both return generic message
	_, _, errWrongUser := mgr.Authenticate(ctx, "127.0.0.1:1234", "unknown", "StrongPass#2026")
	_, _, errWrongPass := mgr.Authenticate(ctx, "127.0.0.1:1234", "admin", "badpass")
	if errWrongUser == nil || errWrongPass == nil || errWrongUser.Error() != errWrongPass.Error() {
		t.Fatalf("expected identical generic error message, got %v vs %v", errWrongUser, errWrongPass)
	}

	// Trigger 5 failures for lockout
	for i := 0; i < 4; i++ {
		_, _, _ = mgr.Authenticate(ctx, "127.0.0.1:5555", "admin", "badpass")
	}
	_, retrySec, errLock := mgr.Authenticate(ctx, "127.0.0.1:5555", "admin", "StrongPass#2026")
	if errLock == nil || retrySec == 0 {
		t.Fatalf("expected 5th failed attempt to lock out IP+user, err=%v retry=%d", errLock, retrySec)
	}

	// Successful login from clean IP
	token, _, err := mgr.Authenticate(ctx, "10.0.0.5:9000", "admin", "StrongPass#2026")
	if err != nil || token == "" {
		t.Fatalf("expected successful login, got err=%v", err)
	}

	// Verify request with valid cookie
	req := httptest.NewRequest(http.MethodPost, "/api/accounts", nil)
	req.Host = "localhost:8080"
	req.AddCookie(&http.Cookie{Name: SessionCookieName, Value: token})

	// Without CSRF header should get 403
	rrNoCSRF := httptest.NewRecorder()
	mgr.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rrNoCSRF, req)
	if rrNoCSRF.Code != http.StatusForbidden {
		t.Fatalf("expected 403 without CSRF header, got %d", rrNoCSRF.Code)
	}

	// With CSRF header should get 200
	req.Header.Set("X-Requested-With", "MuseMultiWeb")
	req.Header.Set("Origin", "http://localhost:8080")
	rrOK := httptest.NewRecorder()
	mgr.RequireAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})).ServeHTTP(rrOK, req)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid session and CSRF header, got %d", rrOK.Code)
	}

	// Change password should invalidate old token
	newToken, err := mgr.ChangePassword(ctx, "StrongPass#2026", "NewStrongPass#2026")
	if err != nil || newToken == "" {
		t.Fatalf("ChangePassword failed: %v", err)
	}
	if _, valid := mgr.VerifyRequest(req); valid {
		t.Fatal("expected old session token to be invalidated after password change")
	}
}

package browser

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"muse-multi-web/internal/db"
)

func TestProfileDirGuardAndLockCleanup(t *testing.T) {
	tempDir := t.TempDir()
	store, err := db.Open(tempDir)
	if err != nil {
		t.Fatalf("db.Open failed: %v", err)
	}
	defer store.Close()

	mgr := NewManager(store, tempDir)

	if _, err := mgr.ProfileDir("../etc/passwd"); err == nil {
		t.Fatal("expected path traversal account ID to fail")
	}
	if _, err := mgr.ProfileDir(""); err == nil {
		t.Fatal("expected empty account ID to fail")
	}

	dir, err := mgr.ProfileDir("muse_acc_1")
	if err != nil {
		t.Fatalf("expected valid ProfileDir, got %v", err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Default"), 0o750); err != nil {
		t.Fatalf("mkdir failed: %v", err)
	}
	lockPath := filepath.Join(dir, "SingletonLock")
	if err := os.WriteFile(lockPath, []byte("stale"), 0o600); err != nil {
		t.Fatalf("write lock failed: %v", err)
	}
	cleanStaleLocks(dir)
	if _, err := os.Stat(lockPath); !os.IsNotExist(err) {
		t.Fatal("expected stale SingletonLock to be removed")
	}

	// Simulate Cookies file presence
	if mgr.HasProfileData("muse_acc_1") {
		t.Fatal("expected HasProfileData false before Cookies/Local State exist")
	}
	if err := os.WriteFile(filepath.Join(dir, "Default", "Cookies"), []byte("sqlite"), 0o600); err != nil {
		t.Fatalf("write cookies marker failed: %v", err)
	}
	if !mgr.HasProfileData("muse_acc_1") {
		t.Fatal("expected HasProfileData true once Cookies file exists")
	}
}

func TestParseBridgeMessagesAndObserverSanity(t *testing.T) {
	if !strings.Contains(ObserverScript, "fetchSubscriptionAction") || !strings.Contains(ObserverScript, "MuseWebBridge") {
		t.Fatal("ObserverScript missing required Muse subscription or bridge hooks")
	}

	rawUsage := `{"type":"usage","payload":{"quota":{"plan_name":"Muse Pro","weekly_used_percent":22,"weekly_reset_text":"Dec 12"},"is_manual":true}}`
	ev, err := ParseBridgeMessage(rawUsage)
	if err != nil || ev.Type != "usage" {
		t.Fatalf("ParseBridgeMessage usage failed: %v", err)
	}
	var up UsageEventPayload
	if err := json.Unmarshal(ev.Payload, &up); err != nil {
		t.Fatalf("unmarshal usage payload failed: %v", err)
	}
	if up.Quota.WeeklyUsedPercent == nil || *up.Quota.WeeklyUsedPercent != 22 {
		t.Fatalf("unexpected weekly_used_percent: %+v", up.Quota.WeeklyUsedPercent)
	}

	rawSession := `{"type":"session","payload":{"vm_state":"running","vm_name":"hatch-vm-1","expired":false}}`
	evSess, err := ParseBridgeMessage(rawSession)
	if err != nil || evSess.Type != "session" {
		t.Fatalf("ParseBridgeMessage session failed: %v", err)
	}
	var sp SessionEventPayload
	if err := json.Unmarshal(evSess.Payload, &sp); err != nil || sp.VMState != "running" {
		t.Fatalf("unexpected session payload: %+v err=%v", sp, err)
	}

	if !IsFailoverWorthy(ErrSessionExpired) || !IsFailoverWorthy(errors.New("HTTP 429 quota exceeded")) {
		t.Fatal("expected session expired and quota errors to trigger failover")
	}
	if IsFailoverWorthy(errors.New("invalid local prompt syntax")) {
		t.Fatal("unexpected failover flag for non-failover error")
	}
}

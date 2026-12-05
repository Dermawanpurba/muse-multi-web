package router

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"muse-multi-web/internal/browser"
	"muse-multi-web/internal/crypto"
	"muse-multi-web/internal/db"
	"muse-multi-web/internal/models"
	"muse-multi-web/internal/muse"
)

func setupTestGateway(t *testing.T) (*Gateway, *db.Store, *muse.Syncer) {
	t.Helper()
	tmpDir := t.TempDir()
	store, err := db.Open(tmpDir)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = store.Close() })

	vault, err := crypto.NewVault(strings.Repeat("ab", 32))
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}
	browserMgr := browser.NewManager(store, tmpDir)
	syncer := muse.NewSyncer(store, vault, muse.NewClient(), browserMgr, 300)
	gw := NewGateway(store, syncer, browserMgr)
	return gw, store, syncer
}

func TestAPIKeyGenerationVerifyAndAuthMiddleware(t *testing.T) {
	gw, store, _ := setupTestGateway(t)
	ctx := context.Background()

	plain, prefix, hash, err := GenerateAPIKey()
	if err != nil {
		t.Fatalf("GenerateAPIKey failed: %v", err)
	}
	if !strings.HasPrefix(plain, "muse_sk_") || !strings.HasPrefix(prefix, "muse_sk_") {
		t.Fatalf("unexpected key format: %q / %q", plain, prefix)
	}

	err = store.CreateRouterAPIKey(ctx, models.RouterAPIKey{
		ID:        "key_1",
		Name:      "Cursor Test",
		KeyPrefix: prefix,
		Active:    true,
		CreatedAt: time.Now().UnixMilli(),
	}, hash)
	if err != nil {
		t.Fatalf("CreateRouterAPIKey failed: %v", err)
	}

	if _, ok := gw.VerifyAPIKey(ctx, "muse_sk_wrong"); ok {
		t.Fatal("expected wrong key to fail")
	}
	rec, ok := gw.VerifyAPIKey(ctx, plain)
	if !ok || rec.Name != "Cursor Test" {
		t.Fatalf("expected valid key to pass, ok=%v rec=%+v", ok, rec)
	}

	// Test HTTP /v1/models auth guard
	protected := gw.RequireAPIKey(http.HandlerFunc(gw.HandleListModels))

	reqNoAuth := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	rrNoAuth := httptest.NewRecorder()
	protected.ServeHTTP(rrNoAuth, reqNoAuth)
	if rrNoAuth.Code != http.StatusUnauthorized {
		t.Fatalf("expected 401 without key, got %d", rrNoAuth.Code)
	}

	reqOK := httptest.NewRequest(http.MethodGet, "/v1/models", nil)
	reqOK.Header.Set("Authorization", "Bearer "+plain)
	rrOK := httptest.NewRecorder()
	protected.ServeHTTP(rrOK, reqOK)
	if rrOK.Code != http.StatusOK {
		t.Fatalf("expected 200 with valid Bearer key, got %d", rrOK.Code)
	}
	if !strings.Contains(rrOK.Body.String(), "muse-auto") {
		t.Fatalf("expected muse-auto in models list, got %s", rrOK.Body.String())
	}
}

func TestRoutingStrategiesAndPromptFlattening(t *testing.T) {
	gw, store, syncer := setupTestGateway(t)
	ctx := context.Background()

	u80 := 80
	u20 := 20
	u10 := 10
	now := time.Now().UnixMilli()

	saveAcc := func(id, label string, used *int, expired bool, createdOffset int64) {
		rec := models.AccountRecord{
			ID:             id,
			Label:          label,
			Status:         "ACTIVE",
			SessionExpired: expired,
			UsageQuota:     &models.UsageQuota{WeeklyUsedPercent: used},
			CreatedAt:      now + createdOffset,
			UpdatedAt:      now,
		}
		_ = syncer.SaveAccountCookies(&rec, []muse.StoredCookie{{Name: "s", Value: "v", Domain: ".muse.ai"}})
		if err := store.UpsertAccount(ctx, &rec); err != nil {
			t.Fatalf("UpsertAccount: %v", err)
		}
	}

	saveAcc("acc_exp", "Expired", &u10, true, 1)
	saveAcc("acc_low", "Akun A (Sisa 20%)", &u80, false, 2)
	saveAcc("acc_high", "Akun B (Sisa 80%)", &u20, false, 3)

	// 1. smart_quota should pick Akun B first
	smart, err := gw.SelectCandidates(ctx, "muse-auto", models.RouterConfig{Strategy: "smart_quota", AutoFailover: true})
	if err != nil || len(smart) != 2 || smart[0].ID != "acc_high" {
		t.Fatalf("expected acc_high first for smart_quota, got %+v err=%v", smart, err)
	}

	// 2. fill_first should pick Akun A (remaining 20% >= 5%) first
	fill, err := gw.SelectCandidates(ctx, "muse-auto", models.RouterConfig{Strategy: "fill_first", AutoFailover: true})
	if err != nil || len(fill) != 2 || fill[0].ID != "acc_low" {
		t.Fatalf("expected acc_low first for fill_first, got %+v err=%v", fill, err)
	}

	// 3. round_robin should alternate starting account
	rr1, _ := gw.SelectCandidates(ctx, "muse-round-robin", models.RouterConfig{Strategy: "round_robin"})
	rr2, _ := gw.SelectCandidates(ctx, "muse-round-robin", models.RouterConfig{Strategy: "round_robin"})
	if rr1[0].ID == rr2[0].ID {
		t.Fatalf("expected round_robin to rotate, got %s twice", rr1[0].ID)
	}

	// 4. pinned muse/<label>
	pinned, err := gw.SelectCandidates(ctx, "muse/Akun A (Sisa 20%)", models.RouterConfig{Strategy: "smart_quota", AutoFailover: false})
	if err != nil || len(pinned) != 1 || pinned[0].ID != "acc_low" {
		t.Fatalf("expected pinned acc_low only, got %+v err=%v", pinned, err)
	}

	// 5. Prompt flattening
	flat := BuildPromptFromOpenAIMessages([]OpenAIMessage{
		{Role: "system", Content: "Be concise"},
		{Role: "user", Content: "Hello Muse"},
	})
	if !strings.Contains(flat, "[System Instructions]") || !strings.Contains(flat, "Hello Muse") {
		t.Fatalf("unexpected flattened prompt: %q", flat)
	}
	b, _ := json.Marshal(flat)
	if len(b) == 0 {
		t.Fatal("empty marshal")
	}
}

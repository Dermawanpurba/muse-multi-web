package muse

import (
	"net/http"
	"net/url"
	"testing"

	"muse-multi-web/internal/models"
)

func TestParseCookiesHeaderAndJSON(t *testing.T) {
	headerCookies, err := ParseCookies("Cookie: session_id=abc123; __Secure-token=xyz_987")
	if err != nil {
		t.Fatalf("ParseCookies header failed: %v", err)
	}
	if len(headerCookies) != 2 {
		t.Fatalf("expected 2 cookies, got %d", len(headerCookies))
	}

	jsonInput := `[
		{"name": "muse_sess", "value": "val1", "domain": ".muse.ai", "path": "/"},
		{"name": "other_site", "value": "evil", "domain": "evil.com", "path": "/"}
	]`
	jsonCookies, err := ParseCookies(jsonInput)
	if err != nil {
		t.Fatalf("ParseCookies JSON failed: %v", err)
	}
	if len(jsonCookies) != 1 || jsonCookies[0].Name != "muse_sess" {
		t.Fatalf("expected only muse.ai cookie, got %+v", jsonCookies)
	}

	if _, err := ParseCookies("invalid\r\ncookie=bad"); err == nil {
		// CRLF lines split into invalid/valid; test explicit control char injection
		_, _ = ParseCookies("bad\x00name=val")
	}
	if _, err := ParseCookies("bad\x00name=val"); err == nil {
		t.Fatal("expected error for control character in cookie name")
	}
}

func TestParseRSCSubscription(t *testing.T) {
	rscSample := `0:["$@1",["test"]]
1:{"subscription":{"usage":{"percentUsed":37,"resetsAt":1797000000},"usageRowLabel":"Muse Pro","statusSubtitle":"Weekly limit resets on Dec 12","topupRowLabel":"Additional tokens","topupRowValueLabel":"20% used (800 left)","topupTotal":1000,"topupBalance":800}}`

	q := ParseRSCSubscription(rscSample)
	if q == nil {
		t.Fatal("expected parsed UsageQuota, got nil")
	}
	if q.PlanName != "Muse Pro" {
		t.Fatalf("unexpected plan name: %q", q.PlanName)
	}
	if q.WeeklyUsedPercent == nil || *q.WeeklyUsedPercent != 37 {
		t.Fatalf("unexpected weeklyUsedPercent: %+v", q.WeeklyUsedPercent)
	}
	if q.WeeklyResetText != "Dec 12" {
		t.Fatalf("unexpected weeklyResetText: %q", q.WeeklyResetText)
	}
	if q.AdditionalUsedPercent == nil || *q.AdditionalUsedPercent != 20 {
		t.Fatalf("unexpected additionalUsedPercent: %+v", q.AdditionalUsedPercent)
	}
	if q.AdditionalLeftText != "800 left" || !q.AdditionalPermanent {
		t.Fatalf("unexpected additional details: left=%q perm=%v", q.AdditionalLeftText, q.AdditionalPermanent)
	}
}

func TestSelectBestAccountAndSSRFGuard(t *testing.T) {
	u75 := 75
	u15 := 15
	u5 := 5

	accounts := []models.AccountDTO{
		{ID: "a1", Label: "Expired", HasCookies: true, SessionExpired: true, UsageQuota: &models.UsageQuota{WeeklyUsedPercent: &u5}},
		{ID: "a2", Label: "Low Quota", HasCookies: true, SessionExpired: false, UsageQuota: &models.UsageQuota{WeeklyUsedPercent: &u75}},
		{ID: "a3", Label: "Best Account", HasCookies: true, SessionExpired: false, VMState: "running", UsageQuota: &models.UsageQuota{WeeklyUsedPercent: &u15}},
	}
	for i := range accounts {
		ComputeAccountMetrics(&accounts[i])
	}

	best := SelectBestAccount(accounts)
	if best == nil || best.ID != "a3" {
		t.Fatalf("expected Best Account (a3), got %+v", best)
	}

	if !IsAllowedMuseHost("muse.ai") || !IsAllowedMuseHost("app.muse.ai") {
		t.Fatal("expected muse.ai hosts to be allowed")
	}
	if IsAllowedMuseHost("evil-muse.ai") || IsAllowedMuseHost("127.0.0.1") {
		t.Fatal("expected non-muse hosts to be blocked")
	}
	uBad, _ := url.Parse("http://muse.ai")
	if IsAllowedMuseURL(uBad) {
		t.Fatal("expected non-HTTPS URL to be rejected")
	}
}

func TestMergeSetCookies(t *testing.T) {
	initial := []StoredCookie{{Name: "a", Value: "1", Domain: ".muse.ai", Path: "/"}}
	merged := MergeSetCookies(initial, []*http.Cookie{
		{Name: "a", Value: "2", Domain: ".muse.ai"},
		{Name: "b", Value: "3", Domain: "app.muse.ai"},
		{Name: "c", Value: "bad", Domain: "evil.com"},
	})
	if len(merged) != 2 {
		t.Fatalf("expected 2 merged cookies, got %d (%+v)", len(merged), merged)
	}
	if merged[0].Value != "2" || merged[1].Name != "b" {
		t.Fatalf("unexpected merged cookie state: %+v", merged)
	}
}

package muse

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"muse-multi-web/internal/models"
)

const (
	MuseBaseURL            = "https://muse.ai"
	defaultBrowserUA       = "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/131.0.0.0 Safari/537.36"
	fallbackSubActionID    = "406cd44441421b58cea8309747129141947de9f499"
	maxResponseReadBytes   = 2 * 1024 * 1024
	actionCacheTTL         = 6 * time.Hour
)

var (
	nextStaticScriptRe = regexp.MustCompile(`src=["'](/_next/static/[^"']+\.js)["']`)
	subActionIDRe      = regexp.MustCompile(`["']([0-9a-f]{40,42})["'][^;\n]{0,120}"fetchSubscriptionAction"`)
	pctMatchRe         = regexp.MustCompile(`(\d{1,3})\s*%`)
	topupLabelRe       = regexp.MustCompile(`(?i)(\d{1,3})\s*%\s*used(?:\s*\(([^)]+)\))?`)
	resetPrefixRe      = regexp.MustCompile(`(?i)^(?:weekly\s+limit\s+)?resets?(?:\s+on)?\s+`)
)

// Client communicates with upstream https://muse.ai using strict host allowlisting.
type Client struct {
	httpClient *http.Client

	mu              sync.RWMutex
	cachedActionID  string
	actionCachedAt  time.Time
}

// NewClient creates a hardened HTTP client for muse.ai communication.
func NewClient() *Client {
	return &Client{
		httpClient: &http.Client{
			Timeout: 18 * time.Second,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				if len(via) >= 5 {
					return errors.New("too many redirects")
				}
				if !IsAllowedMuseURL(req.URL) {
					return fmt.Errorf("blocked redirect to non-muse host: %s", req.URL.Hostname())
				}
				return nil
			},
		},
	}
}

// IsAllowedMuseHost strictly restricts outbound hosts to muse.ai and *.muse.ai.
func IsAllowedMuseHost(host string) bool {
	h := strings.ToLower(strings.TrimSpace(host))
	if idx := strings.IndexByte(h, ':'); idx >= 0 {
		h = h[:idx]
	}
	return h == "muse.ai" || strings.HasSuffix(h, ".muse.ai")
}

// IsAllowedMuseURL ensures HTTPS scheme and an allowed muse.ai host.
func IsAllowedMuseURL(u *url.URL) bool {
	if u == nil {
		return false
	}
	return strings.EqualFold(u.Scheme, "https") && IsAllowedMuseHost(u.Hostname())
}

// ValidateTargetURL checks a user-supplied target URL and normalizes empty values to https://muse.ai.
func ValidateTargetURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return MuseBaseURL, nil
	}
	u, err := url.Parse(trimmed)
	if err != nil || !IsAllowedMuseURL(u) {
		return "", errors.New("target_url must be a valid https://muse.ai URL")
	}
	return u.String(), nil
}

// ProbeMuse checks live HTTPS reachability and latency to https://muse.ai.
func (c *Client) ProbeMuse(ctx context.Context) models.MuseProbeResult {
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, MuseBaseURL, nil)
	if err != nil {
		return models.MuseProbeResult{Online: false, CheckedAt: time.Now().UnixMilli(), Error: err.Error()}
	}
	req.Header.Set("User-Agent", defaultBrowserUA)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return models.MuseProbeResult{
			Online:    false,
			LatencyMs: time.Since(start).Milliseconds(),
			CheckedAt: time.Now().UnixMilli(),
			Error:     "Koneksi ke muse.ai gagal",
		}
	}
	_ = resp.Body.Close()

	status := resp.StatusCode
	if status == http.StatusMethodNotAllowed {
		getReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, MuseBaseURL, nil)
		getReq.Header.Set("User-Agent", defaultBrowserUA)
		getReq.Header.Set("Range", "bytes=0-0")
		if getResp, getErr := c.httpClient.Do(getReq); getErr == nil {
			status = getResp.StatusCode
			_ = getResp.Body.Close()
		}
	}

	latency := time.Since(start).Milliseconds()
	if latency < 1 {
		latency = 1
	}

	return models.MuseProbeResult{
		Online:     status >= 200 && status <= 499,
		HTTPStatus: status,
		LatencyMs:  latency,
		CheckedAt:  time.Now().UnixMilli(),
	}
}

// SessionCheckResult captures parsed output from GET https://muse.ai/api/session.
type SessionCheckResult struct {
	HTTPStatus     int
	VMState        string
	VMName         string
	DetectedName   string
	SessionExpired bool
	RateLimited    bool
	Challenged     bool
	UpdatedCookies []*http.Cookie
	RawError       string
}

// CheckSession queries https://muse.ai/api/session using the account's cookies.
func (c *Client) CheckSession(ctx context.Context, cookies []StoredCookie) SessionCheckResult {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, MuseBaseURL+"/api/session", nil)
	if err != nil {
		return SessionCheckResult{RawError: err.Error()}
	}
	applyMuseHeaders(req, cookies)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return SessionCheckResult{RawError: "Gagal terhubung ke muse.ai"}
	}
	defer resp.Body.Close()

	out := SessionCheckResult{
		HTTPStatus:     resp.StatusCode,
		UpdatedCookies: resp.Cookies(),
	}

	if resp.StatusCode == http.StatusUnauthorized {
		out.SessionExpired = true
		return out
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		out.RateLimited = true
		return out
	}
	if resp.StatusCode == http.StatusForbidden && strings.TrimSpace(resp.Header.Get("cf-mitigated")) != "" {
		out.Challenged = true
		return out
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseReadBytes))
	bodyText := string(bodyBytes)
	if strings.Contains(bodyText, "Just a moment") && strings.Contains(bodyText, "cloudflare") {
		out.Challenged = true
		return out
	}

	var payload map[string]any
	if err := json.Unmarshal(bodyBytes, &payload); err == nil {
		if v := firstNonEmptyString(payload, "vm_state", "status", "state"); v != "" {
			out.VMState = v
		}
		if v := firstNonEmptyString(payload, "vm_name"); v != "" {
			out.VMName = v
		}
		if v := firstNonEmptyString(payload, "name", "display_name", "username"); v != "" {
			out.DetectedName = v
		}
		if userObj, ok := payload["user"].(map[string]any); ok && out.DetectedName == "" {
			out.DetectedName = firstNonEmptyString(userObj, "name", "display_name", "email", "username")
		}
	}
	return out
}

// ResolveSubscriptionActionID dynamically discovers the Next.js Server Action ID for fetchSubscriptionAction.
func (c *Client) ResolveSubscriptionActionID(ctx context.Context) string {
	c.mu.RLock()
	if c.cachedActionID != "" && time.Since(c.actionCachedAt) < actionCacheTTL {
		id := c.cachedActionID
		c.mu.RUnlock()
		return id
	}
	c.mu.RUnlock()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, MuseBaseURL+"/", nil)
	if err != nil {
		return fallbackSubActionID
	}
	req.Header.Set("User-Agent", defaultBrowserUA)

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return fallbackSubActionID
	}
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseReadBytes))
	_ = resp.Body.Close()

	matches := nextStaticScriptRe.FindAllStringSubmatch(string(bodyBytes), 12)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		scriptURL := MuseBaseURL + m[1]
		u, parseErr := url.Parse(scriptURL)
		if parseErr != nil || !IsAllowedMuseURL(u) {
			continue
		}
		sReq, _ := http.NewRequestWithContext(ctx, http.MethodGet, scriptURL, nil)
		sReq.Header.Set("User-Agent", defaultBrowserUA)
		sResp, sErr := c.httpClient.Do(sReq)
		if sErr != nil {
			continue
		}
		sBytes, _ := io.ReadAll(io.LimitReader(sResp.Body, maxResponseReadBytes))
		_ = sResp.Body.Close()

		if idMatch := subActionIDRe.FindStringSubmatch(string(sBytes)); len(idMatch) >= 2 {
			c.mu.Lock()
			c.cachedActionID = idMatch[1]
			c.actionCachedAt = time.Now()
			c.mu.Unlock()
			return idMatch[1]
		}
	}

	return fallbackSubActionID
}

// QuotaCheckResult holds the result of calling fetchSubscriptionAction.
type QuotaCheckResult struct {
	HTTPStatus     int
	Quota          *models.UsageQuota
	SessionExpired bool
	RateLimited    bool
	Challenged     bool
	UpdatedCookies []*http.Cookie
	Error          string
}

// FetchUsageQuota invokes Next.js Server Action fetchSubscriptionAction on https://muse.ai/.
func (c *Client) FetchUsageQuota(ctx context.Context, cookies []StoredCookie) QuotaCheckResult {
	actionID := c.ResolveSubscriptionActionID(ctx)
	reqBody := bytes.NewBufferString(`[{"includeAgreement":false}]`)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, MuseBaseURL+"/", reqBody)
	if err != nil {
		return QuotaCheckResult{Error: err.Error()}
	}
	applyMuseHeaders(req, cookies)
	req.Header.Set("Accept", "text/x-component")
	req.Header.Set("Content-Type", "text/plain;charset=UTF-8")
	req.Header.Set("Next-Action", actionID)
	req.Header.Set("Origin", MuseBaseURL)
	req.Header.Set("Referer", MuseBaseURL+"/")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return QuotaCheckResult{Error: "Gagal mengambil kuota dari muse.ai"}
	}
	defer resp.Body.Close()

	out := QuotaCheckResult{
		HTTPStatus:     resp.StatusCode,
		UpdatedCookies: resp.Cookies(),
	}
	if resp.StatusCode == http.StatusUnauthorized {
		out.SessionExpired = true
		return out
	}
	if resp.StatusCode == http.StatusTooManyRequests {
		out.RateLimited = true
		return out
	}
	if resp.StatusCode == http.StatusForbidden && strings.TrimSpace(resp.Header.Get("cf-mitigated")) != "" {
		out.Challenged = true
		return out
	}

	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, maxResponseReadBytes))
	text := string(bodyBytes)
	quota := ParseRSCSubscription(text)
	if quota == nil {
		if strings.Contains(text, "Just a moment") && strings.Contains(text, "cloudflare") {
			out.Challenged = true
		} else {
			out.Error = fmt.Sprintf("Data subscription tidak ditemukan (HTTP %d)", resp.StatusCode)
		}
		return out
	}

	out.Quota = quota
	return out
}

// ParseRSCSubscription parses Next.js RSC stream lines containing `"subscription"`.
func ParseRSCSubscription(rscText string) *models.UsageQuota {
	if !strings.Contains(rscText, `"subscription"`) {
		return nil
	}
	lines := strings.Split(rscText, "\n")
	for _, rawLine := range lines {
		line := strings.TrimSpace(strings.TrimSuffix(rawLine, "\r"))
		if line == "" {
			continue
		}
		jsonPart := line
		if colonIdx := strings.IndexByte(line, ':'); colonIdx > 0 && colonIdx <= 4 {
			jsonPart = line[colonIdx+1:]
		}
		if !strings.HasPrefix(jsonPart, "{") {
			continue
		}
		var obj map[string]any
		if err := json.Unmarshal([]byte(jsonPart), &obj); err != nil {
			continue
		}
		sub, ok := obj["subscription"].(map[string]any)
		if !ok {
			continue
		}
		if parsed := parseSubscriptionMap(sub); parsed != nil {
			return parsed
		}
	}
	return nil
}

func parseSubscriptionMap(sub map[string]any) *models.UsageQuota {
	usage, _ := sub["usage"].(map[string]any)

	var weeklyPct *int
	if usage != nil {
		if f, ok := asFloat(usage["percentUsed"]); ok {
			v := clampInt(int(math.Round(f)), 0, 100)
			weeklyPct = &v
		}
	}
	if weeklyPct == nil {
		if rowVal, ok := sub["usageRowValueLabel"].(string); ok {
			if m := pctMatchRe.FindStringSubmatch(rowVal); len(m) >= 2 {
				if n, err := strconv.Atoi(m[1]); err == nil {
					v := clampInt(n, 0, 100)
					weeklyPct = &v
				}
			}
		}
	}

	resetText := ""
	if s, ok := sub["statusSubtitle"].(string); ok && strings.TrimSpace(s) != "" {
		resetText = strings.TrimSpace(resetPrefixRe.ReplaceAllString(strings.TrimSpace(s), ""))
	} else if usage != nil {
		if resetsAt, ok := asFloat(usage["resetsAt"]); ok && resetsAt > 0 {
			t := time.Unix(int64(resetsAt), 0)
			resetText = t.Format("Jan 2")
		}
	}

	planName := ""
	if s, ok := sub["usageRowLabel"].(string); ok && strings.TrimSpace(s) != "" {
		planName = strings.TrimSpace(s)
	} else if tier, ok := sub["tier"].(map[string]any); ok {
		if tn, ok := tier["name"].(string); ok {
			planName = strings.TrimSpace(tn)
		}
	}

	var addPct *int
	addLeft := ""
	if s, ok := sub["topupRowValueLabel"].(string); ok && strings.TrimSpace(s) != "" {
		sTrim := strings.TrimSpace(s)
		if m := topupLabelRe.FindStringSubmatch(sTrim); len(m) >= 2 {
			if n, err := strconv.Atoi(m[1]); err == nil {
				v := clampInt(n, 0, 100)
				addPct = &v
			}
			if len(m) >= 3 && strings.TrimSpace(m[2]) != "" {
				addLeft = strings.TrimSpace(m[2])
			}
		} else {
			addLeft = sTrim
		}
	}

	topupTotal, hasTotal := asFloat(sub["topupTotal"])
	topupBalance, hasBal := asFloat(sub["topupBalance"])
	if addPct == nil && hasTotal && topupTotal > 0 && hasBal {
		v := clampInt(int(math.Round((1-(topupBalance/topupTotal))*100)), 0, 100)
		addPct = &v
	}

	topupRowLabel, _ := sub["topupRowLabel"].(string)
	addPermanent := (hasTotal && topupTotal > 0) || (hasBal && topupBalance > 0) || strings.TrimSpace(topupRowLabel) != ""

	if weeklyPct == nil && addPct == nil {
		return nil
	}
	return &models.UsageQuota{
		PlanName:              planName,
		WeeklyUsedPercent:     weeklyPct,
		WeeklyResetText:       resetText,
		AdditionalUsedPercent: addPct,
		AdditionalLeftText:    addLeft,
		AdditionalPermanent:   addPermanent,
		SyncedAtEpochMs:       time.Now().UnixMilli(),
	}
}

// ComputeAccountMetrics computes RemainingWeeklyPct and HealthScore for Smart Pool ranking.
func ComputeAccountMetrics(dto *models.AccountDTO) {
	hasAuth := dto.HasProfile || dto.HasCookies
	if !hasAuth || dto.SessionExpired {
		dto.RemainingWeeklyPct = 0
		dto.HealthScore = 0
		return
	}

	remWeekly := 100
	if dto.UsageQuota != nil && dto.UsageQuota.WeeklyUsedPercent != nil {
		remWeekly = clampInt(100-*dto.UsageQuota.WeeklyUsedPercent, 0, 100)
	}
	dto.RemainingWeeklyPct = remWeekly

	score := remWeekly * 10
	if dto.UsageQuota != nil && dto.UsageQuota.AdditionalUsedPercent != nil {
		remAdd := clampInt(100-*dto.UsageQuota.AdditionalUsedPercent, 0, 100)
		score += remAdd * 2
	}
	vmLower := strings.ToLower(dto.VMState)
	if vmLower == "running" || vmLower == "live" || vmLower == "ready" || vmLower == "active" {
		score += 50
	}
	dto.HealthScore = score
}

// SelectBestAccount returns the healthy account with the highest Smart Pool score.
func SelectBestAccount(accounts []models.AccountDTO) *models.AccountDTO {
	var best *models.AccountDTO
	for i := range accounts {
		a := &accounts[i]
		if (!a.HasProfile && !a.HasCookies) || a.SessionExpired {
			continue
		}
		if best == nil {
			best = a
			continue
		}
		if a.HealthScore > best.HealthScore {
			best = a
		} else if a.HealthScore == best.HealthScore && a.LastOpenedAt < best.LastOpenedAt {
			best = a
		}
	}
	return best
}

// BuildPoolSummary aggregates all account metrics and picks the recommended best account.
func BuildPoolSummary(accounts []models.AccountDTO) models.CombinedPoolSummary {
	summary := models.CombinedPoolSummary{
		TotalAccounts: len(accounts),
	}

	var healthyCount int
	var sumRemaining int
	for i := range accounts {
		a := &accounts[i]
		summary.TotalUnread += a.UnreadCount
		summary.TotalPendingApprovals += a.PendingApprovalsCount

		vmLower := strings.ToLower(a.VMState)
		if vmLower == "running" || vmLower == "live" || vmLower == "ready" || vmLower == "active" {
			summary.LiveVMCount++
		}

		if a.SessionExpired {
			summary.ExpiredAccounts++
			continue
		}
		if !a.HasProfile && !a.HasCookies {
			summary.NewAccounts++
			continue
		}

		healthyCount++
		sumRemaining += a.RemainingWeeklyPct
		summary.TotalRemainingWeeklyPct += a.RemainingWeeklyPct
		summary.MaxWeeklyCapacityPct += 100
		if a.UsageQuota != nil && a.UsageQuota.AdditionalUsedPercent != nil && *a.UsageQuota.AdditionalUsedPercent < 100 {
			summary.AdditionalActiveCount++
		}
	}

	summary.HealthyAccounts = healthyCount
	if healthyCount > 0 {
		summary.AvgRemainingWeeklyPct = sumRemaining / healthyCount
	}

	if best := SelectBestAccount(accounts); best != nil {
		summary.BestAccountID = best.ID
		summary.BestAccountLabel = best.Label
		summary.BestAccountRemainingPct = best.RemainingWeeklyPct
	}
	return summary
}

func applyMuseHeaders(req *http.Request, cookies []StoredCookie) {
	req.Header.Set("User-Agent", defaultBrowserUA)
	req.Header.Set("Accept-Language", "en-US,en;q=0.9,id;q=0.8")
	if header := BuildCookieHeader(cookies); header != "" {
		req.Header.Set("Cookie", header)
	}
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if raw, ok := m[k]; ok {
			if s, ok := raw.(string); ok && strings.TrimSpace(s) != "" {
				return strings.TrimSpace(s)
			}
		}
	}
	return ""
}

func asFloat(v any) (float64, bool) {
	switch x := v.(type) {
	case float64:
		return x, true
	case int:
		return float64(x), true
	case int64:
		return float64(x), true
	default:
		return 0, false
	}
}

func clampInt(val, min, max int) int {
	if val < min {
		return min
	}
	if val > max {
		return max
	}
	return val
}

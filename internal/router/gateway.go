package router

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"sync/atomic"
	"time"

	"muse-multi-web/internal/browser"
	"muse-multi-web/internal/db"
	"muse-multi-web/internal/models"
	"muse-multi-web/internal/muse"
)

// Gateway routes OpenAI, Anthropic, and native Chat/Agent prompts across connected Muse accounts
// with 9Router-style strategies (smart_quota, round_robin, fill_first) and automatic failover.
type Gateway struct {
	store      *db.Store
	syncer     *muse.Syncer
	browserMgr *browser.Manager
	rrIndex    atomic.Uint64
}

// ExecutionResult captures the winning Muse account and response metadata.
type ExecutionResult struct {
	AccountID     string
	AccountLabel  string
	Model         string
	ResponseText  string
	FailoverCount int
	LatencyMs     int64
}

// OpenAIMessage represents a message in OpenAI /v1/chat/completions format.
type OpenAIMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// AnthropicMessage represents a message in Anthropic /v1/messages format.
type AnthropicMessage struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// NewGateway constructs a Gateway.
func NewGateway(store *db.Store, syncer *muse.Syncer, browserMgr *browser.Manager) *Gateway {
	return &Gateway{
		store:      store,
		syncer:     syncer,
		browserMgr: browserMgr,
	}
}

// GenerateAPIKey creates a new `muse_sk_...` key, returning plaintext (once), prefix, and SHA-256 hex digest.
func GenerateAPIKey() (plaintext, prefix, sha256Hex string, err error) {
	buf := make([]byte, 24)
	if _, err = io.ReadFull(rand.Reader, buf); err != nil {
		return "", "", "", err
	}
	hexSecret := hex.EncodeToString(buf)
	plaintext = "muse_sk_" + hexSecret
	prefix = plaintext[:16] + "..."
	sha256Hex = HashAPIKey(plaintext)
	return plaintext, prefix, sha256Hex, nil
}

// HashAPIKey computes the SHA-256 hex digest of an API key.
func HashAPIKey(raw string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(raw)))
	return hex.EncodeToString(sum[:])
}

// VerifyAPIKey validates rawKey against SQLite active keys using constant-time digest comparison.
func (g *Gateway) VerifyAPIKey(ctx context.Context, rawKey string) (*models.RouterAPIKey, bool) {
	trimmed := strings.TrimSpace(rawKey)
	if trimmed == "" {
		return nil, false
	}
	digest := HashAPIKey(trimmed)
	keyRec, storedHash, err := g.store.FindRouterAPIKeyByHash(ctx, digest)
	if err != nil || keyRec == nil {
		return nil, false
	}
	if subtle.ConstantTimeCompare([]byte(digest), []byte(storedHash)) != 1 {
		return nil, false
	}
	return keyRec, true
}

// VirtualModels lists all routable model identifiers (virtual router modes + pinned per-account models).
func (g *Gateway) VirtualModels(ctx context.Context) []string {
	list := []string{"muse-auto", "muse-round-robin", "muse-fill-first", "muse-agent"}
	records, err := g.store.ListAccounts(ctx)
	if err != nil {
		return list
	}
	for _, r := range records {
		dto := g.syncer.ToDTO(r)
		if (dto.HasProfile || dto.HasCookies) && !dto.SessionExpired {
			slug := strings.TrimSpace(r.Label)
			if slug != "" {
				list = append(list, "muse/"+slug)
			}
		}
	}
	return list
}

// SelectCandidates orders eligible Muse accounts according to requestedModel and RouterConfig.Strategy.
func (g *Gateway) SelectCandidates(ctx context.Context, requestedModel string, cfg models.RouterConfig) ([]models.AccountRecord, error) {
	records, err := g.store.ListAccounts(ctx)
	if err != nil {
		return nil, err
	}

	type scored struct {
		rec models.AccountRecord
		dto models.AccountDTO
	}
	healthy := make([]scored, 0, len(records))
	for _, r := range records {
		dto := g.syncer.ToDTO(r)
		if (dto.HasProfile || dto.HasCookies) && !dto.SessionExpired {
			healthy = append(healthy, scored{rec: r, dto: dto})
		}
	}
	if len(healthy) == 0 {
		return nil, errors.New("tidak ada akun Muse aktif di pool — login minimal 1 akun di Workspace terlebih dahulu")
	}

	modelLower := strings.ToLower(strings.TrimSpace(requestedModel))
	if strings.HasPrefix(modelLower, "muse/") {
		target := strings.TrimSpace(strings.TrimPrefix(modelLower, "muse/"))
		var pinned []models.AccountRecord
		var others []models.AccountRecord
		for _, h := range healthy {
			if strings.EqualFold(h.rec.ID, target) || strings.EqualFold(h.rec.Label, target) {
				pinned = append(pinned, h.rec)
			} else {
				others = append(others, h.rec)
			}
		}
		if len(pinned) == 0 {
			return nil, fmt.Errorf("akun target %q tidak ditemukan atau sesi kedaluwarsa", requestedModel)
		}
		if cfg.AutoFailover {
			return append(pinned, others...), nil
		}
		return pinned, nil
	}

	strategy := cfg.Strategy
	if modelLower == "muse-round-robin" {
		strategy = "round_robin"
	} else if modelLower == "muse-fill-first" {
		strategy = "fill_first"
	}

	switch strategy {
	case "round_robin":
		sort.SliceStable(healthy, func(i, j int) bool {
			return healthy[i].rec.CreatedAt < healthy[j].rec.CreatedAt
		})
		start := int(g.rrIndex.Add(1)-1) % len(healthy)
		out := make([]models.AccountRecord, 0, len(healthy))
		for i := 0; i < len(healthy); i++ {
			out = append(out, healthy[(start+i)%len(healthy)].rec)
		}
		return out, nil

	case "fill_first":
		// Prefer accounts with smallest remaining quota >= 5% so one account is drained before moving on
		sort.SliceStable(healthy, func(i, j int) bool {
			ri := healthy[i].dto.RemainingWeeklyPct
			rj := healthy[j].dto.RemainingWeeklyPct
			if ri >= 5 && rj < 5 {
				return true
			}
			if rj >= 5 && ri < 5 {
				return false
			}
			if ri != rj {
				return ri < rj
			}
			return healthy[i].rec.LastOpenedAt < healthy[j].rec.LastOpenedAt
		})

	default: // "smart_quota"
		sort.SliceStable(healthy, func(i, j int) bool {
			if healthy[i].dto.HealthScore != healthy[j].dto.HealthScore {
				return healthy[i].dto.HealthScore > healthy[j].dto.HealthScore
			}
			return healthy[i].rec.LastOpenedAt < healthy[j].rec.LastOpenedAt
		})
	}

	out := make([]models.AccountRecord, 0, len(healthy))
	for _, h := range healthy {
		out = append(out, h.rec)
	}
	return out, nil
}

// ExecuteWithFailover runs prompt against ordered candidate Muse accounts, streaming deltas from the winning run.
func (g *Gateway) ExecuteWithFailover(
	ctx context.Context,
	apiKeyName string,
	protocol string,
	requestedModel string,
	prompt string,
	onDelta func(delta string),
) (*ExecutionResult, error) {
	cfg, err := g.store.GetRouterConfig(ctx)
	if err != nil {
		cfg = models.RouterConfig{Strategy: "smart_quota", AutoFailover: true, MaxFailoverAttempts: 3, PromptTimeoutSeconds: 90}
	}

	candidates, err := g.SelectCandidates(ctx, requestedModel, cfg)
	if err != nil {
		_ = g.store.AddRouterLog(ctx, models.RouterLog{
			APIKeyName:  apiKeyName,
			Model:       requestedModel,
			Protocol:    protocol,
			Status:      "ERROR",
			PromptChars: len(prompt),
			ErrorMsg:    err.Error(),
		})
		return nil, err
	}

	maxAttempts := 1
	if cfg.AutoFailover {
		maxAttempts = cfg.MaxFailoverAttempts
		if maxAttempts > len(candidates) {
			maxAttempts = len(candidates)
		}
	}

	overallStart := time.Now()
	var lastErr error
	failovers := 0

	for i := 0; i < maxAttempts; i++ {
		acc := candidates[i]
		timeout := time.Duration(cfg.PromptTimeoutSeconds) * time.Second
		if timeout < 20*time.Second {
			timeout = 90 * time.Second
		}
		attemptCtx, cancel := context.WithTimeout(ctx, timeout)
		attemptStart := time.Now()

		emittedAny := false
		respText, execErr := g.browserMgr.ExecutePrompt(attemptCtx, acc, prompt, func(delta string) {
			if delta != "" {
				emittedAny = true
				if onDelta != nil {
					onDelta(delta)
				}
			}
		})
		cancel()

		if execErr == nil && strings.TrimSpace(respText) != "" {
			latency := time.Since(overallStart).Milliseconds()
			_ = g.store.AddRouterLog(ctx, models.RouterLog{
				APIKeyName:    apiKeyName,
				Model:         requestedModel,
				Protocol:      protocol,
				AccountID:     acc.ID,
				AccountLabel:  acc.Label,
				Status:        "OK",
				FailoverCount: failovers,
				PromptChars:   len(prompt),
				ResponseChars: len(respText),
				LatencyMs:     latency,
			})
			return &ExecutionResult{
				AccountID:     acc.ID,
				AccountLabel:  acc.Label,
				Model:         requestedModel,
				ResponseText:  respText,
				FailoverCount: failovers,
				LatencyMs:     latency,
			}, nil
		}

		lastErr = execErr
		if lastErr == nil {
			lastErr = errors.New("respons kosong dari Muse")
		}
		_ = g.store.AddRouterLog(ctx, models.RouterLog{
			APIKeyName:    apiKeyName,
			Model:         requestedModel,
			Protocol:      protocol,
			AccountID:     acc.ID,
			AccountLabel:  acc.Label,
			Status:        "ERROR",
			FailoverCount: failovers,
			PromptChars:   len(prompt),
			LatencyMs:     time.Since(attemptStart).Milliseconds(),
			ErrorMsg:      lastErr.Error(),
		})

		// If partial output already streamed to caller, stop failing over to prevent mixed output
		if emittedAny || ctx.Err() != nil || !cfg.AutoFailover || !browser.IsFailoverWorthy(lastErr) {
			break
		}
		failovers++
	}

	return nil, lastErr
}

// BuildPromptFromOpenAIMessages flattens OpenAI chat messages into a clean prompt for Muse.
func BuildPromptFromOpenAIMessages(messages []OpenAIMessage) string {
	var b strings.Builder
	for i, m := range messages {
		text := extractAnyContentText(m.Content)
		if text == "" {
			continue
		}
		role := strings.ToLower(strings.TrimSpace(m.Role))
		if len(messages) == 1 && role == "user" {
			return text
		}
		if i > 0 {
			b.WriteString("\n\n")
		}
		switch role {
		case "system", "developer":
			b.WriteString("[System Instructions]\n")
			b.WriteString(text)
		case "assistant":
			b.WriteString("[Assistant]\n")
			b.WriteString(text)
		default:
			b.WriteString("[User]\n")
			b.WriteString(text)
		}
	}
	return strings.TrimSpace(b.String())
}

// BuildPromptFromAnthropic flattens Anthropic system + messages into a clean prompt for Muse.
func BuildPromptFromAnthropic(system any, messages []AnthropicMessage) string {
	var parts []OpenAIMessage
	if sysText := extractAnyContentText(system); sysText != "" {
		parts = append(parts, OpenAIMessage{Role: "system", Content: sysText})
	}
	for _, m := range messages {
		parts = append(parts, OpenAIMessage{Role: m.Role, Content: m.Content})
	}
	return BuildPromptFromOpenAIMessages(parts)
}

func extractAnyContentText(raw any) string {
	if raw == nil {
		return ""
	}
	switch v := raw.(type) {
	case string:
		return strings.TrimSpace(v)
	case []any:
		var out []string
		for _, item := range v {
			if m, ok := item.(map[string]any); ok {
				if t, ok := m["text"].(string); ok && strings.TrimSpace(t) != "" {
					out = append(out, strings.TrimSpace(t))
				}
			}
		}
		return strings.Join(out, "\n")
	default:
		return ""
	}
}

package muse

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"sync"
	"time"

	"muse-multi-web/internal/browser"
	"muse-multi-web/internal/crypto"
	"muse-multi-web/internal/db"
	"muse-multi-web/internal/models"
)

// Syncer orchestrates manual and periodic background synchronization of Muse accounts.
// When Remote Chromium is available, it prefers native CDP browser sync over raw HTTP cookie calls.
type Syncer struct {
	store      *db.Store
	vault      *crypto.Vault
	client     *Client
	browserMgr *browser.Manager

	mu              sync.RWMutex
	nextSync        time.Time
	lastProbe       models.MuseProbeResult
	defaultInterval int
}

// NewSyncer initializes a Syncer and records an initial schedule timestamp.
func NewSyncer(store *db.Store, vault *crypto.Vault, client *Client, browserMgr *browser.Manager, defaultIntervalSec int) *Syncer {
	if defaultIntervalSec < 60 {
		defaultIntervalSec = 300
	}
	return &Syncer{
		store:           store,
		vault:           vault,
		client:          client,
		browserMgr:      browserMgr,
		defaultInterval: defaultIntervalSec,
		nextSync:        time.Now().Add(time.Duration(defaultIntervalSec) * time.Second),
	}
}

// Start launches the background periodic sync loop until ctx is canceled.
func (s *Syncer) Start(ctx context.Context) {
	go func() {
		probeCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		p := s.client.ProbeMuse(probeCtx)
		cancel()
		s.mu.Lock()
		s.lastProbe = p
		s.mu.Unlock()

		for {
			settings, err := s.store.GetAppSettings(ctx, s.defaultInterval)
			if err != nil {
				settings = models.AppSettings{SyncIntervalSeconds: s.defaultInterval, BackgroundSyncEnabled: true}
			}
			jitter := time.Duration(rand.Intn(21)) * time.Second
			waitDur := time.Duration(settings.SyncIntervalSeconds)*time.Second + jitter
			s.mu.Lock()
			s.nextSync = time.Now().Add(waitDur)
			s.mu.Unlock()

			timer := time.NewTimer(waitDur)
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}

			settings, err = s.store.GetAppSettings(ctx, s.defaultInterval)
			if err == nil && settings.BackgroundSyncEnabled {
				syncCtx, cancelSync := context.WithTimeout(ctx, 90*time.Second)
				_, _ = s.SyncAll(syncCtx, true)
				cancelSync()
			}
		}
	}()
}

// NextSyncAtEpochMs returns the next scheduled background sync timestamp in Unix milliseconds.
func (s *Syncer) NextSyncAtEpochMs() int64 {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.nextSync.UnixMilli()
}

// LastProbe returns the latest cached Muse probe, or runs one if empty.
func (s *Syncer) LastProbe(ctx context.Context, force bool) models.MuseProbeResult {
	s.mu.RLock()
	p := s.lastProbe
	s.mu.RUnlock()
	if force || p.CheckedAt == 0 || time.Since(time.UnixMilli(p.CheckedAt)) > 2*time.Minute {
		fresh := s.client.ProbeMuse(ctx)
		s.mu.Lock()
		s.lastProbe = fresh
		s.mu.Unlock()
		return fresh
	}
	return p
}

// LoadAccountCookies decrypts stored cookies for a given AccountRecord.
func (s *Syncer) LoadAccountCookies(rec *models.AccountRecord) ([]StoredCookie, error) {
	if rec == nil || rec.EncryptedCookies == "" {
		return nil, nil
	}
	plain, err := s.vault.Decrypt(rec.EncryptedCookies)
	if err != nil {
		return nil, err
	}
	var cookies []StoredCookie
	if err := json.Unmarshal([]byte(plain), &cookies); err != nil {
		return nil, fmt.Errorf("unmarshal cookies: %w", err)
	}
	return cookies, nil
}

// SaveAccountCookies encrypts and sets cookie fields on an AccountRecord.
func (s *Syncer) SaveAccountCookies(rec *models.AccountRecord, cookies []StoredCookie) error {
	if len(cookies) == 0 {
		rec.EncryptedCookies = ""
		rec.CookieCount = 0
		rec.CookieNames = []string{}
		return nil
	}
	raw, err := json.Marshal(cookies)
	if err != nil {
		return err
	}
	enc, err := s.vault.Encrypt(string(raw))
	if err != nil {
		return err
	}
	rec.EncryptedCookies = enc
	rec.CookieCount = len(cookies)
	rec.CookieNames = CookieNames(cookies)
	return nil
}

// ToDTO converts an AccountRecord into a safe AccountDTO enriched with browser profile state.
func (s *Syncer) ToDTO(rec models.AccountRecord) models.AccountDTO {
	dto := ToAccountDTO(rec)
	if s.browserMgr != nil {
		dto.HasProfile = s.browserMgr.HasProfileData(rec.ID)
		dto.ProfileSizeBytes = s.browserMgr.ProfileSizeBytes(rec.ID)
		dto.IsWarm = s.browserMgr.IsWarm(rec.ID)
		if dto.HasProfile && dto.Status == "NEW" {
			dto.Status = "ACTIVE"
		}
		ComputeAccountMetrics(&dto)
	}
	return dto
}

// SyncAccount refreshes quota/session status for one account.
func (s *Syncer) SyncAccount(ctx context.Context, accountID string) (*models.AccountDTO, error) {
	rec, err := s.store.GetAccount(ctx, accountID)
	if err != nil {
		return nil, err
	}
	if rec == nil {
		return nil, errors.New("account not found")
	}

	// Prefer real Chromium CDP sync whenever browser profile exists and Chromium is installed
	if s.browserMgr != nil && s.browserMgr.Capabilities().Available && s.browserMgr.HasProfileData(rec.ID) {
		syncErr := s.browserMgr.SyncAccount(ctx, *rec)
		updated, _ := s.store.GetAccount(ctx, accountID)
		if updated != nil {
			dto := s.ToDTO(*updated)
			return &dto, syncErr
		}
		return nil, syncErr
	}

	if rec.EncryptedCookies == "" {
		return nil, errors.New("akun belum login di Workspace dan belum memiliki cookie tersimpan")
	}

	cookies, err := s.LoadAccountCookies(rec)
	if err != nil {
		return nil, fmt.Errorf("dekripsi cookie gagal: %w", err)
	}
	if len(cookies) == 0 {
		return nil, errors.New("akun belum memiliki cookie valid")
	}

	start := time.Now()
	sessRes := s.client.CheckSession(ctx, cookies)
	cookies = MergeSetCookies(cookies, sessRes.UpdatedCookies)

	var quotaRes QuotaCheckResult
	if !sessRes.SessionExpired && !sessRes.RateLimited && !sessRes.Challenged {
		quotaRes = s.client.FetchUsageQuota(ctx, cookies)
		cookies = MergeSetCookies(cookies, quotaRes.UpdatedCookies)
	}
	latency := time.Since(start).Milliseconds()

	now := time.Now().UnixMilli()
	rec.LastSyncedAt = now
	rec.UpdatedAt = now
	_ = s.SaveAccountCookies(rec, cookies)

	logStatus := "OK"
	httpCode := quotaRes.HTTPStatus
	if httpCode == 0 {
		httpCode = sessRes.HTTPStatus
	}
	var msg string

	switch {
	case sessRes.SessionExpired || quotaRes.SessionExpired:
		rec.SessionExpired = true
		rec.SyncError = "Sesi kedaluwarsa (HTTP 401) — silakan login ulang di Workspace"
		rec.ConsecutiveFailures++
		logStatus = "EXPIRED"
		httpCode = 401
		msg = rec.SyncError
	case sessRes.RateLimited || quotaRes.RateLimited:
		rec.SyncError = "Rate limit dari muse.ai (HTTP 429) — ditunda sementara"
		rec.ConsecutiveFailures++
		logStatus = "RATE_LIMIT"
		httpCode = 429
		msg = rec.SyncError
	case sessRes.Challenged || quotaRes.Challenged:
		rec.SyncError = "Proteksi anti-bot/Cloudflare aktif — buka via Remote Chromium Workspace"
		rec.ConsecutiveFailures++
		logStatus = "CHALLENGE"
		httpCode = 403
		msg = rec.SyncError
	case quotaRes.Quota != nil:
		rec.SessionExpired = false
		rec.Status = "ACTIVE"
		rec.UsageQuota = quotaRes.Quota
		rec.SyncError = ""
		rec.ConsecutiveFailures = 0
		if sessRes.VMState != "" {
			rec.VMState = sessRes.VMState
		}
		if sessRes.VMName != "" {
			rec.VMName = sessRes.VMName
		}
		if sessRes.DetectedName != "" {
			rec.DetectedName = sessRes.DetectedName
		}
		pctStr := "-"
		if quotaRes.Quota.WeeklyUsedPercent != nil {
			pctStr = fmt.Sprintf("%d%%", *quotaRes.Quota.WeeklyUsedPercent)
		}
		msg = fmt.Sprintf("Sinkron sukses (Weekly used: %s)", pctStr)
	default:
		errMsg := quotaRes.Error
		if errMsg == "" {
			errMsg = sessRes.RawError
		}
		if errMsg == "" {
			errMsg = "Respons tidak lengkap dari muse.ai"
		}
		rec.SyncError = errMsg
		rec.ConsecutiveFailures++
		logStatus = "ERROR"
		msg = errMsg
	}

	if err := s.store.UpsertAccount(ctx, rec); err != nil {
		return nil, err
	}
	_ = s.store.AddSyncLog(ctx, models.SyncLog{
		AccountID:    rec.ID,
		AccountLabel: rec.Label,
		Status:       logStatus,
		HTTPStatus:   httpCode,
		Message:      msg,
		LatencyMs:    latency,
		CreatedAt:    now,
	})

	dto := s.ToDTO(*rec)
	return &dto, nil
}

// SyncAll synchronizes all accounts that have a Chromium profile or cookies.
func (s *Syncer) SyncAll(ctx context.Context, background bool) (int, error) {
	records, err := s.store.ListAccounts(ctx)
	if err != nil {
		return 0, err
	}
	synced := 0
	for _, rec := range records {
		hasProfile := s.browserMgr != nil && s.browserMgr.HasProfileData(rec.ID)
		if !hasProfile && rec.EncryptedCookies == "" {
			continue
		}
		if background {
			if rec.SessionExpired || rec.ConsecutiveFailures >= 3 {
				continue
			}
		}
		if _, err := s.SyncAccount(ctx, rec.ID); err == nil {
			synced++
		}
	}
	return synced, nil
}

// ToAccountDTO converts an internal AccountRecord into a safe frontend AccountDTO (without cookies).
func ToAccountDTO(rec models.AccountRecord) models.AccountDTO {
	names := rec.CookieNames
	if names == nil {
		names = []string{}
	}
	tasks := rec.ScheduledTasks
	if tasks == nil {
		tasks = []string{}
	}
	dto := models.AccountDTO{
		ID:                    rec.ID,
		Label:                 rec.Label,
		AccentID:              rec.AccentID,
		Status:                rec.Status,
		TargetURL:             rec.TargetURL,
		HasCookies:            rec.EncryptedCookies != "" && rec.CookieCount > 0,
		CookieCount:           rec.CookieCount,
		CookieNames:           names,
		DetectedName:          rec.DetectedName,
		VMState:               rec.VMState,
		VMName:                rec.VMName,
		SessionExpired:        rec.SessionExpired,
		UnreadCount:           rec.UnreadCount,
		PendingApprovalsCount: rec.PendingApprovalsCount,
		ScheduledTasks:        tasks,
		UsageQuota:            rec.UsageQuota,
		OpenCount:             rec.OpenCount,
		LastOpenedAt:          rec.LastOpenedAt,
		LastSyncedAt:          rec.LastSyncedAt,
		SyncError:             rec.SyncError,
		ConsecutiveFailures:   rec.ConsecutiveFailures,
		CreatedAt:             rec.CreatedAt,
		UpdatedAt:             rec.UpdatedAt,
	}
	ComputeAccountMetrics(&dto)
	return dto
}

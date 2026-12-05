package db

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"muse-multi-web/internal/models"

	_ "modernc.org/sqlite"
)

// Store wraps SQLite WAL persistence for accounts, activity, sync logs, and settings.
type Store struct {
	db     *sql.DB
	dbPath string
}

// Open initializes the SQLite database in WAL mode and runs idempotent schema migrations.
func Open(dataDir string) (*Store, error) {
	if err := os.MkdirAll(dataDir, 0o750); err != nil {
		return nil, fmt.Errorf("create data dir: %w", err)
	}
	dbPath := filepath.Join(dataDir, "muse-multi.db")
	sqlDB, err := sql.Open("sqlite", dbPath)
	if err != nil {
		return nil, fmt.Errorf("sql.Open: %w", err)
	}
	// Single connection keeps SQLite WAL writes serialized and eliminates SQLITE_BUSY contention.
	sqlDB.SetMaxOpenConns(1)
	sqlDB.SetMaxIdleConns(1)

	pragmas := []string{
		"PRAGMA journal_mode=WAL;",
		"PRAGMA busy_timeout=5000;",
		"PRAGMA foreign_keys=ON;",
		"PRAGMA synchronous=NORMAL;",
	}
	for _, p := range pragmas {
		if _, err := sqlDB.Exec(p); err != nil {
			_ = sqlDB.Close()
			return nil, fmt.Errorf("exec %q: %w", p, err)
		}
	}

	store := &Store{db: sqlDB, dbPath: dbPath}
	if err := store.migrate(); err != nil {
		_ = sqlDB.Close()
		return nil, err
	}
	return store, nil
}

// Close closes the underlying SQLite handle.
func (s *Store) Close() error {
	return s.db.Close()
}

// Ping verifies database connectivity.
func (s *Store) Ping(ctx context.Context) error {
	return s.db.PingContext(ctx)
}

// DBFileSize returns the size in bytes of the main DB + WAL/SHM files.
func (s *Store) DBFileSize() int64 {
	var total int64
	for _, suffix := range []string{"", "-wal", "-shm"} {
		if info, err := os.Stat(s.dbPath + suffix); err == nil {
			total += info.Size()
		}
	}
	return total
}

func (s *Store) migrate() error {
	ddl := `
	CREATE TABLE IF NOT EXISTS accounts (
		id TEXT PRIMARY KEY,
		label TEXT NOT NULL,
		accent_id TEXT NOT NULL DEFAULT 'mint',
		status TEXT NOT NULL DEFAULT 'NEW',
		target_url TEXT NOT NULL DEFAULT 'https://muse.ai',
		encrypted_cookies TEXT NOT NULL DEFAULT '',
		cookie_count INTEGER NOT NULL DEFAULT 0,
		cookie_names_json TEXT NOT NULL DEFAULT '[]',
		detected_name TEXT NOT NULL DEFAULT '',
		vm_state TEXT NOT NULL DEFAULT '',
		vm_name TEXT NOT NULL DEFAULT '',
		session_expired INTEGER NOT NULL DEFAULT 0,
		unread_count INTEGER NOT NULL DEFAULT 0,
		pending_approvals_count INTEGER NOT NULL DEFAULT 0,
		scheduled_tasks_json TEXT NOT NULL DEFAULT '[]',
		usage_quota_json TEXT NOT NULL DEFAULT '',
		open_count INTEGER NOT NULL DEFAULT 0,
		last_opened_at INTEGER NOT NULL DEFAULT 0,
		last_synced_at INTEGER NOT NULL DEFAULT 0,
		sync_error TEXT NOT NULL DEFAULT '',
		consecutive_failures INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_accounts_updated_at ON accounts(updated_at DESC);

	CREATE TABLE IF NOT EXISTS daily_activity (
		day_key TEXT PRIMARY KEY,
		open_count INTEGER NOT NULL DEFAULT 0
	);

	CREATE TABLE IF NOT EXISTS sync_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		account_id TEXT NOT NULL,
		account_label TEXT NOT NULL,
		status TEXT NOT NULL,
		http_status INTEGER NOT NULL DEFAULT 0,
		message TEXT NOT NULL DEFAULT '',
		latency_ms INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	);

	CREATE INDEX IF NOT EXISTS idx_sync_logs_created ON sync_logs(created_at DESC);

	CREATE TABLE IF NOT EXISTS app_settings (
		key TEXT PRIMARY KEY,
		value TEXT NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS router_api_keys (
		id TEXT PRIMARY KEY,
		name TEXT NOT NULL,
		key_prefix TEXT NOT NULL,
		key_hash TEXT NOT NULL UNIQUE,
		active INTEGER NOT NULL DEFAULT 1,
		request_count INTEGER NOT NULL DEFAULT 0,
		last_used_at INTEGER NOT NULL DEFAULT 0,
		created_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS router_logs (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		api_key_name TEXT NOT NULL,
		model TEXT NOT NULL,
		protocol TEXT NOT NULL,
		account_id TEXT NOT NULL DEFAULT '',
		account_label TEXT NOT NULL DEFAULT '',
		status TEXT NOT NULL,
		failover_count INTEGER NOT NULL DEFAULT 0,
		prompt_chars INTEGER NOT NULL DEFAULT 0,
		response_chars INTEGER NOT NULL DEFAULT 0,
		latency_ms INTEGER NOT NULL DEFAULT 0,
		error_msg TEXT NOT NULL DEFAULT '',
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_router_logs_created ON router_logs(created_at DESC);

	CREATE TABLE IF NOT EXISTS chat_threads (
		id TEXT PRIMARY KEY,
		title TEXT NOT NULL,
		mode TEXT NOT NULL DEFAULT 'chat',
		model TEXT NOT NULL DEFAULT 'muse-auto',
		created_at INTEGER NOT NULL,
		updated_at INTEGER NOT NULL
	);

	CREATE TABLE IF NOT EXISTS chat_messages (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		thread_id TEXT NOT NULL REFERENCES chat_threads(id) ON DELETE CASCADE,
		role TEXT NOT NULL,
		content TEXT NOT NULL,
		account_id TEXT NOT NULL DEFAULT '',
		account_label TEXT NOT NULL DEFAULT '',
		model TEXT NOT NULL DEFAULT '',
		failover_count INTEGER NOT NULL DEFAULT 0,
		latency_ms INTEGER NOT NULL DEFAULT 0,
		agent_steps_json TEXT NOT NULL DEFAULT '[]',
		created_at INTEGER NOT NULL
	);
	CREATE INDEX IF NOT EXISTS idx_chat_messages_thread ON chat_messages(thread_id, id ASC);
	`
	if _, err := s.db.Exec(ddl); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}

// ListAccounts returns all stored accounts ordered by newest created/updated.
func (s *Store) ListAccounts(ctx context.Context) ([]models.AccountRecord, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, label, accent_id, status, target_url, encrypted_cookies, cookie_count,
		       cookie_names_json, detected_name, vm_state, vm_name, session_expired,
		       unread_count, pending_approvals_count, scheduled_tasks_json, usage_quota_json,
		       open_count, last_opened_at, last_synced_at, sync_error, consecutive_failures,
		       created_at, updated_at
		FROM accounts
		ORDER BY created_at ASC, label ASC
	`)
	if err != nil {
		return nil, fmt.Errorf("list accounts: %w", err)
	}
	defer rows.Close()

	result := make([]models.AccountRecord, 0)
	for rows.Next() {
		rec, err := scanAccount(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, rec)
	}
	return result, rows.Err()
}

// GetAccount fetches a single account by ID.
func (s *Store) GetAccount(ctx context.Context, id string) (*models.AccountRecord, error) {
	row := s.db.QueryRowContext(ctx, `
		SELECT id, label, accent_id, status, target_url, encrypted_cookies, cookie_count,
		       cookie_names_json, detected_name, vm_state, vm_name, session_expired,
		       unread_count, pending_approvals_count, scheduled_tasks_json, usage_quota_json,
		       open_count, last_opened_at, last_synced_at, sync_error, consecutive_failures,
		       created_at, updated_at
		FROM accounts
		WHERE id = ?
	`, id)
	rec, err := scanAccount(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, nil
		}
		return nil, err
	}
	return &rec, nil
}

// UpsertAccount inserts or updates a full AccountRecord.
func (s *Store) UpsertAccount(ctx context.Context, rec *models.AccountRecord) error {
	cookieNamesJSON, _ := json.Marshal(nonNilStrings(rec.CookieNames))
	tasksJSON, _ := json.Marshal(nonNilStrings(rec.ScheduledTasks))
	quotaJSON := ""
	if rec.UsageQuota != nil {
		b, err := json.Marshal(rec.UsageQuota)
		if err == nil {
			quotaJSON = string(b)
		}
	}
	expiredInt := 0
	if rec.SessionExpired {
		expiredInt = 1
	}

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO accounts (
			id, label, accent_id, status, target_url, encrypted_cookies, cookie_count,
			cookie_names_json, detected_name, vm_state, vm_name, session_expired,
			unread_count, pending_approvals_count, scheduled_tasks_json, usage_quota_json,
			open_count, last_opened_at, last_synced_at, sync_error, consecutive_failures,
			created_at, updated_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			label = excluded.label,
			accent_id = excluded.accent_id,
			status = excluded.status,
			target_url = excluded.target_url,
			encrypted_cookies = excluded.encrypted_cookies,
			cookie_count = excluded.cookie_count,
			cookie_names_json = excluded.cookie_names_json,
			detected_name = excluded.detected_name,
			vm_state = excluded.vm_state,
			vm_name = excluded.vm_name,
			session_expired = excluded.session_expired,
			unread_count = excluded.unread_count,
			pending_approvals_count = excluded.pending_approvals_count,
			scheduled_tasks_json = excluded.scheduled_tasks_json,
			usage_quota_json = excluded.usage_quota_json,
			open_count = excluded.open_count,
			last_opened_at = excluded.last_opened_at,
			last_synced_at = excluded.last_synced_at,
			sync_error = excluded.sync_error,
			consecutive_failures = excluded.consecutive_failures,
			updated_at = excluded.updated_at
	`,
		rec.ID, rec.Label, rec.AccentID, rec.Status, rec.TargetURL, rec.EncryptedCookies, rec.CookieCount,
		string(cookieNamesJSON), rec.DetectedName, rec.VMState, rec.VMName, expiredInt,
		rec.UnreadCount, rec.PendingApprovalsCount, string(tasksJSON), quotaJSON,
		rec.OpenCount, rec.LastOpenedAt, rec.LastSyncedAt, rec.SyncError, rec.ConsecutiveFailures,
		rec.CreatedAt, rec.UpdatedAt,
	)
	if err != nil {
		return fmt.Errorf("upsert account %s: %w", rec.ID, err)
	}
	return nil
}

// DeleteAccount removes an account by ID.
func (s *Store) DeleteAccount(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM accounts WHERE id = ?`, id)
	if err != nil {
		return false, fmt.Errorf("delete account: %w", err)
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// RecordOpen increments account open count and today's daily activity atomically.
func (s *Store) RecordOpen(ctx context.Context, accountID string) error {
	now := time.Now().UnixMilli()
	dayKey := time.Now().Format("2006-01-02")

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		UPDATE accounts
		SET open_count = open_count + 1,
		    last_opened_at = ?,
		    updated_at = ?
		WHERE id = ?
	`, now, now, accountID); err != nil {
		return err
	}

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO daily_activity (day_key, open_count)
		VALUES (?, 1)
		ON CONFLICT(day_key) DO UPDATE SET open_count = open_count + 1
	`, dayKey); err != nil {
		return err
	}

	return tx.Commit()
}

// GetRecentDailyActivity returns the last N days of activity with Indonesian day labels.
func (s *Store) GetRecentDailyActivity(ctx context.Context, days int) ([]models.DailyActivityPoint, error) {
	if days <= 0 {
		days = 7
	}
	rows, err := s.db.QueryContext(ctx, `SELECT day_key, open_count FROM daily_activity`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	counts := make(map[string]int)
	for rows.Next() {
		var k string
		var c int
		if err := rows.Scan(&k, &c); err != nil {
			return nil, err
		}
		counts[k] = c
	}

	idDays := map[time.Weekday]string{
		time.Sunday:    "Min",
		time.Monday:    "Sen",
		time.Tuesday:   "Sel",
		time.Wednesday: "Rab",
		time.Thursday:  "Kam",
		time.Friday:    "Jum",
		time.Saturday:  "Sab",
	}

	now := time.Now()
	points := make([]models.DailyActivityPoint, 0, days)
	for i := days - 1; i >= 0; i-- {
		d := now.AddDate(0, 0, -i)
		key := d.Format("2006-01-02")
		points = append(points, models.DailyActivityPoint{
			DayKey:   key,
			DayLabel: idDays[d.Weekday()],
			Count:    counts[key],
		})
	}
	return points, nil
}

// AddSyncLog inserts a sync log and retains only the latest 200 entries.
func (s *Store) AddSyncLog(ctx context.Context, logEntry models.SyncLog) error {
	if logEntry.CreatedAt == 0 {
		logEntry.CreatedAt = time.Now().UnixMilli()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO sync_logs (account_id, account_label, status, http_status, message, latency_ms, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?)
	`, logEntry.AccountID, logEntry.AccountLabel, logEntry.Status, logEntry.HTTPStatus, logEntry.Message, logEntry.LatencyMs, logEntry.CreatedAt)
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `
		DELETE FROM sync_logs WHERE id NOT IN (SELECT id FROM sync_logs ORDER BY id DESC LIMIT 200)
	`)
	return nil
}

// ListSyncLogs returns the latest N sync logs.
func (s *Store) ListSyncLogs(ctx context.Context, limit int) ([]models.SyncLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, account_id, account_label, status, http_status, message, latency_ms, created_at
		FROM sync_logs
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]models.SyncLog, 0)
	for rows.Next() {
		var l models.SyncLog
		if err := rows.Scan(&l.ID, &l.AccountID, &l.AccountLabel, &l.Status, &l.HTTPStatus, &l.Message, &l.LatencyMs, &l.CreatedAt); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// GetSetting retrieves a string setting from app_settings.
func (s *Store) GetSetting(ctx context.Context, key string) (string, error) {
	var val string
	err := s.db.QueryRowContext(ctx, `SELECT value FROM app_settings WHERE key = ?`, key).Scan(&val)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return val, err
}

// SetSetting upserts a key/value pair into app_settings.
func (s *Store) SetSetting(ctx context.Context, key, value string) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO app_settings (key, value, updated_at)
		VALUES (?, ?, ?)
		ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at
	`, key, value, time.Now().UnixMilli())
	return err
}

// GetAppSettings returns operational settings with safe fallbacks.
func (s *Store) GetAppSettings(ctx context.Context, defaultSyncInterval int) (models.AppSettings, error) {
	out := models.AppSettings{
		SyncIntervalSeconds:   defaultSyncInterval,
		BackgroundSyncEnabled: true,
		IdleSleepMinutes:      30,
	}
	if raw, err := s.GetSetting(ctx, "sync_interval_seconds"); err == nil && raw != "" {
		if n, convErr := strconv.Atoi(raw); convErr == nil && n >= 60 && n <= 3600 {
			out.SyncIntervalSeconds = n
		}
	}
	if raw, err := s.GetSetting(ctx, "background_sync_enabled"); err == nil && raw != "" {
		out.BackgroundSyncEnabled = strings.EqualFold(raw, "true") || raw == "1"
	}
	if raw, err := s.GetSetting(ctx, "idle_sleep_minutes"); err == nil && raw != "" {
		if n, convErr := strconv.Atoi(raw); convErr == nil && n >= 0 && n <= 1440 {
			out.IdleSleepMinutes = n
		}
	}
	return out, nil
}

// SaveAppSettings persists operational settings.
func (s *Store) SaveAppSettings(ctx context.Context, cfg models.AppSettings) error {
	if cfg.SyncIntervalSeconds < 60 {
		cfg.SyncIntervalSeconds = 60
	}
	if cfg.SyncIntervalSeconds > 3600 {
		cfg.SyncIntervalSeconds = 3600
	}
	if cfg.IdleSleepMinutes < 0 {
		cfg.IdleSleepMinutes = 0
	}
	if cfg.IdleSleepMinutes > 1440 {
		cfg.IdleSleepMinutes = 1440
	}
	if err := s.SetSetting(ctx, "sync_interval_seconds", strconv.Itoa(cfg.SyncIntervalSeconds)); err != nil {
		return err
	}
	enabled := "false"
	if cfg.BackgroundSyncEnabled {
		enabled = "true"
	}
	if err := s.SetSetting(ctx, "background_sync_enabled", enabled); err != nil {
		return err
	}
	return s.SetSetting(ctx, "idle_sleep_minutes", strconv.Itoa(cfg.IdleSleepMinutes))
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanAccount(s rowScanner) (models.AccountRecord, error) {
	var rec models.AccountRecord
	var cookieNamesJSON, tasksJSON, quotaJSON string
	var expiredInt int

	err := s.Scan(
		&rec.ID, &rec.Label, &rec.AccentID, &rec.Status, &rec.TargetURL, &rec.EncryptedCookies, &rec.CookieCount,
		&cookieNamesJSON, &rec.DetectedName, &rec.VMState, &rec.VMName, &expiredInt,
		&rec.UnreadCount, &rec.PendingApprovalsCount, &tasksJSON, &quotaJSON,
		&rec.OpenCount, &rec.LastOpenedAt, &rec.LastSyncedAt, &rec.SyncError, &rec.ConsecutiveFailures,
		&rec.CreatedAt, &rec.UpdatedAt,
	)
	if err != nil {
		return rec, err
	}

	rec.SessionExpired = expiredInt == 1
	if cookieNamesJSON != "" {
		_ = json.Unmarshal([]byte(cookieNamesJSON), &rec.CookieNames)
	}
	if tasksJSON != "" {
		_ = json.Unmarshal([]byte(tasksJSON), &rec.ScheduledTasks)
	}
	if quotaJSON != "" {
		var q models.UsageQuota
		if err := json.Unmarshal([]byte(quotaJSON), &q); err == nil {
			rec.UsageQuota = &q
		}
	}
	return rec, nil
}

func nonNilStrings(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

// GetRouterConfig returns 9Router routing and failover settings with safe defaults.
func (s *Store) GetRouterConfig(ctx context.Context) (models.RouterConfig, error) {
	cfg := models.RouterConfig{
		Strategy:             "smart_quota",
		AutoFailover:         true,
		MaxFailoverAttempts:  3,
		PromptTimeoutSeconds: 90,
	}
	if v, err := s.GetSetting(ctx, "router_strategy"); err == nil && v != "" {
		switch v {
		case "smart_quota", "round_robin", "fill_first":
			cfg.Strategy = v
		}
	}
	if v, err := s.GetSetting(ctx, "router_auto_failover"); err == nil && v != "" {
		cfg.AutoFailover = strings.EqualFold(v, "true") || v == "1"
	}
	if v, err := s.GetSetting(ctx, "router_max_failover"); err == nil && v != "" {
		if n, convErr := strconv.Atoi(v); convErr == nil && n >= 1 && n <= 10 {
			cfg.MaxFailoverAttempts = n
		}
	}
	if v, err := s.GetSetting(ctx, "router_prompt_timeout"); err == nil && v != "" {
		if n, convErr := strconv.Atoi(v); convErr == nil && n >= 20 && n <= 300 {
			cfg.PromptTimeoutSeconds = n
		}
	}
	return cfg, nil
}

// SaveRouterConfig persists 9Router routing and failover settings.
func (s *Store) SaveRouterConfig(ctx context.Context, cfg models.RouterConfig) error {
	switch cfg.Strategy {
	case "smart_quota", "round_robin", "fill_first":
	default:
		cfg.Strategy = "smart_quota"
	}
	if cfg.MaxFailoverAttempts < 1 {
		cfg.MaxFailoverAttempts = 1
	}
	if cfg.MaxFailoverAttempts > 10 {
		cfg.MaxFailoverAttempts = 10
	}
	if cfg.PromptTimeoutSeconds < 20 {
		cfg.PromptTimeoutSeconds = 20
	}
	if cfg.PromptTimeoutSeconds > 300 {
		cfg.PromptTimeoutSeconds = 300
	}
	if err := s.SetSetting(ctx, "router_strategy", cfg.Strategy); err != nil {
		return err
	}
	af := "false"
	if cfg.AutoFailover {
		af = "true"
	}
	if err := s.SetSetting(ctx, "router_auto_failover", af); err != nil {
		return err
	}
	if err := s.SetSetting(ctx, "router_max_failover", strconv.Itoa(cfg.MaxFailoverAttempts)); err != nil {
		return err
	}
	return s.SetSetting(ctx, "router_prompt_timeout", strconv.Itoa(cfg.PromptTimeoutSeconds))
}

// CreateRouterAPIKey inserts a hashed API key record.
func (s *Store) CreateRouterAPIKey(ctx context.Context, key models.RouterAPIKey, keyHash string) error {
	activeInt := 0
	if key.Active {
		activeInt = 1
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO router_api_keys (id, name, key_prefix, key_hash, active, request_count, last_used_at, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)
	`, key.ID, key.Name, key.KeyPrefix, keyHash, activeInt, key.RequestCount, key.LastUsedAt, key.CreatedAt)
	return err
}

// ListRouterAPIKeys returns all API keys without their hashes.
func (s *Store) ListRouterAPIKeys(ctx context.Context) ([]models.RouterAPIKey, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, name, key_prefix, active, request_count, last_used_at, created_at
		FROM router_api_keys
		ORDER BY created_at DESC
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.RouterAPIKey, 0)
	for rows.Next() {
		var k models.RouterAPIKey
		var activeInt int
		if err := rows.Scan(&k.ID, &k.Name, &k.KeyPrefix, &activeInt, &k.RequestCount, &k.LastUsedAt, &k.CreatedAt); err != nil {
			return nil, err
		}
		k.Active = activeInt == 1
		out = append(out, k)
	}
	return out, rows.Err()
}

// FindRouterAPIKeyByHash looks up an active API key by its SHA-256 hex digest.
func (s *Store) FindRouterAPIKeyByHash(ctx context.Context, keyHash string) (*models.RouterAPIKey, string, error) {
	var k models.RouterAPIKey
	var storedHash string
	var activeInt int
	err := s.db.QueryRowContext(ctx, `
		SELECT id, name, key_prefix, key_hash, active, request_count, last_used_at, created_at
		FROM router_api_keys
		WHERE key_hash = ? AND active = 1
	`, keyHash).Scan(&k.ID, &k.Name, &k.KeyPrefix, &storedHash, &activeInt, &k.RequestCount, &k.LastUsedAt, &k.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", err
	}
	k.Active = activeInt == 1
	return &k, storedHash, nil
}

// IncrementAPIKeyUsage updates request_count and last_used_at for a RouterAPIKey.
func (s *Store) IncrementAPIKeyUsage(ctx context.Context, id string) {
	_, _ = s.db.ExecContext(ctx, `
		UPDATE router_api_keys
		SET request_count = request_count + 1, last_used_at = ?
		WHERE id = ?
	`, time.Now().UnixMilli(), id)
}

// DeleteRouterAPIKey deletes an API key by ID.
func (s *Store) DeleteRouterAPIKey(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM router_api_keys WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AddRouterLog appends a router request log and retains the newest 300 entries.
func (s *Store) AddRouterLog(ctx context.Context, entry models.RouterLog) error {
	if entry.CreatedAt == 0 {
		entry.CreatedAt = time.Now().UnixMilli()
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO router_logs (
			api_key_name, model, protocol, account_id, account_label,
			status, failover_count, prompt_chars, response_chars, latency_ms, error_msg, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		entry.APIKeyName, entry.Model, entry.Protocol, entry.AccountID, entry.AccountLabel,
		entry.Status, entry.FailoverCount, entry.PromptChars, entry.ResponseChars, entry.LatencyMs, entry.ErrorMsg, entry.CreatedAt,
	)
	if err != nil {
		return err
	}
	_, _ = s.db.ExecContext(ctx, `
		DELETE FROM router_logs WHERE id NOT IN (SELECT id FROM router_logs ORDER BY id DESC LIMIT 300)
	`)
	return nil
}

// ListRouterLogs returns up to limit recent router request logs.
func (s *Store) ListRouterLogs(ctx context.Context, limit int) ([]models.RouterLog, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, api_key_name, model, protocol, account_id, account_label,
		       status, failover_count, prompt_chars, response_chars, latency_ms, error_msg, created_at
		FROM router_logs
		ORDER BY id DESC
		LIMIT ?
	`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	logs := make([]models.RouterLog, 0)
	for rows.Next() {
		var l models.RouterLog
		if err := rows.Scan(
			&l.ID, &l.APIKeyName, &l.Model, &l.Protocol, &l.AccountID, &l.AccountLabel,
			&l.Status, &l.FailoverCount, &l.PromptChars, &l.ResponseChars, &l.LatencyMs, &l.ErrorMsg, &l.CreatedAt,
		); err != nil {
			return nil, err
		}
		logs = append(logs, l)
	}
	return logs, rows.Err()
}

// CreateChatThread creates a new conversation thread.
func (s *Store) CreateChatThread(ctx context.Context, t models.ChatThread) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO chat_threads (id, title, mode, model, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?)
	`, t.ID, t.Title, t.Mode, t.Model, t.CreatedAt, t.UpdatedAt)
	return err
}

// ListChatThreads returns threads ordered by most recently updated.
func (s *Store) ListChatThreads(ctx context.Context) ([]models.ChatThread, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, title, mode, model, created_at, updated_at
		FROM chat_threads
		ORDER BY updated_at DESC
		LIMIT 50
	`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ChatThread, 0)
	for rows.Next() {
		var t models.ChatThread
		if err := rows.Scan(&t.ID, &t.Title, &t.Mode, &t.Model, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetChatThread returns one thread by ID.
func (s *Store) GetChatThread(ctx context.Context, id string) (*models.ChatThread, error) {
	var t models.ChatThread
	err := s.db.QueryRowContext(ctx, `
		SELECT id, title, mode, model, created_at, updated_at
		FROM chat_threads
		WHERE id = ?
	`, id).Scan(&t.ID, &t.Title, &t.Mode, &t.Model, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &t, nil
}

// UpdateChatThreadMeta updates title, mode, model, and updated_at.
func (s *Store) UpdateChatThreadMeta(ctx context.Context, id, title, mode, model string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE chat_threads SET title = ?, mode = ?, model = ?, updated_at = ? WHERE id = ?
	`, title, mode, model, time.Now().UnixMilli(), id)
	return err
}

// DeleteChatThread removes a thread and cascades its messages.
func (s *Store) DeleteChatThread(ctx context.Context, id string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM chat_threads WHERE id = ?`, id)
	if err != nil {
		return false, err
	}
	n, _ := res.RowsAffected()
	return n > 0, nil
}

// AddChatMessage inserts a message and bumps thread.updated_at.
func (s *Store) AddChatMessage(ctx context.Context, msg *models.ChatMessage) error {
	if msg.CreatedAt == 0 {
		msg.CreatedAt = time.Now().UnixMilli()
	}
	stepsJSON := "[]"
	if len(msg.AgentSteps) > 0 {
		if b, err := json.Marshal(msg.AgentSteps); err == nil {
			stepsJSON = string(b)
		}
	}
	res, err := s.db.ExecContext(ctx, `
		INSERT INTO chat_messages (
			thread_id, role, content, account_id, account_label, model,
			failover_count, latency_ms, agent_steps_json, created_at
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
	`,
		msg.ThreadID, msg.Role, msg.Content, msg.AccountID, msg.AccountLabel, msg.Model,
		msg.FailoverCount, msg.LatencyMs, stepsJSON, msg.CreatedAt,
	)
	if err != nil {
		return err
	}
	if id, idErr := res.LastInsertId(); idErr == nil {
		msg.ID = id
	}
	_, _ = s.db.ExecContext(ctx, `UPDATE chat_threads SET updated_at = ? WHERE id = ?`, msg.CreatedAt, msg.ThreadID)
	return nil
}

// ListChatMessages returns chronological messages for a thread.
func (s *Store) ListChatMessages(ctx context.Context, threadID string) ([]models.ChatMessage, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT id, thread_id, role, content, account_id, account_label, model,
		       failover_count, latency_ms, agent_steps_json, created_at
		FROM chat_messages
		WHERE thread_id = ?
		ORDER BY id ASC
	`, threadID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	out := make([]models.ChatMessage, 0)
	for rows.Next() {
		var m models.ChatMessage
		var stepsJSON string
		if err := rows.Scan(
			&m.ID, &m.ThreadID, &m.Role, &m.Content, &m.AccountID, &m.AccountLabel, &m.Model,
			&m.FailoverCount, &m.LatencyMs, &stepsJSON, &m.CreatedAt,
		); err != nil {
			return nil, err
		}
		if stepsJSON != "" && stepsJSON != "[]" {
			_ = json.Unmarshal([]byte(stepsJSON), &m.AgentSteps)
		}
		out = append(out, m)
	}
	return out, rows.Err()
}

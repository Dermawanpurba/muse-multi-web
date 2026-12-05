package models

// UsageQuota represents parsed Muse subscription weekly and additional token usage.
type UsageQuota struct {
	PlanName              string `json:"plan_name"`
	WeeklyUsedPercent     *int   `json:"weekly_used_percent"`
	WeeklyResetText       string `json:"weekly_reset_text"`
	AdditionalUsedPercent *int   `json:"additional_used_percent"`
	AdditionalLeftText    string `json:"additional_left_text"`
	AdditionalPermanent   bool   `json:"additional_permanent"`
	SyncedAtEpochMs       int64  `json:"synced_at_epoch_ms"`
}

// AccountRecord represents the internal SQLite row including encrypted cookies.
// Never serialize AccountRecord directly into API responses.
type AccountRecord struct {
	ID                    string
	Label                 string
	AccentID              string
	Status                string // "ACTIVE" | "NEW"
	TargetURL             string
	EncryptedCookies      string
	CookieCount           int
	CookieNames           []string
	DetectedName          string
	VMState               string
	VMName                string
	SessionExpired        bool
	UnreadCount           int
	PendingApprovalsCount int
	ScheduledTasks        []string
	UsageQuota            *UsageQuota
	OpenCount             int
	LastOpenedAt          int64
	LastSyncedAt          int64
	SyncError             string
	ConsecutiveFailures   int
	CreatedAt             int64
	UpdatedAt             int64
}

// AccountDTO is the safe public representation returned to the frontend.
// It deliberately omits EncryptedCookies and any raw cookie values.
type AccountDTO struct {
	ID                    string      `json:"id"`
	Label                 string      `json:"label"`
	AccentID              string      `json:"accent_id"`
	Status                string      `json:"status"`
	TargetURL             string      `json:"target_url"`
	HasCookies            bool        `json:"has_cookies"`
	HasProfile            bool        `json:"has_profile"`
	ProfileSizeBytes      int64       `json:"profile_size_bytes"`
	IsWarm                bool        `json:"is_warm"`
	CookieCount           int         `json:"cookie_count"`
	CookieNames           []string    `json:"cookie_names"`
	DetectedName          string      `json:"detected_name"`
	VMState               string      `json:"vm_state"`
	VMName                string      `json:"vm_name"`
	SessionExpired        bool        `json:"session_expired"`
	UnreadCount           int         `json:"unread_count"`
	PendingApprovalsCount int         `json:"pending_approvals_count"`
	ScheduledTasks        []string    `json:"scheduled_tasks"`
	UsageQuota            *UsageQuota `json:"usage_quota"`
	RemainingWeeklyPct    int         `json:"remaining_weekly_percent"`
	HealthScore           int         `json:"health_score"`
	OpenCount             int         `json:"open_count"`
	LastOpenedAt          int64       `json:"last_opened_at"`
	LastSyncedAt          int64       `json:"last_synced_at"`
	SyncError             string      `json:"sync_error"`
	ConsecutiveFailures   int         `json:"consecutive_failures"`
	CreatedAt             int64       `json:"created_at"`
	UpdatedAt             int64       `json:"updated_at"`
}

// CombinedPoolSummary aggregates capacity and health across all configured Muse accounts.
type CombinedPoolSummary struct {
	TotalAccounts           int    `json:"total_accounts"`
	HealthyAccounts         int    `json:"healthy_accounts"`
	ExpiredAccounts         int    `json:"expired_accounts"`
	NewAccounts             int    `json:"new_accounts"`
	LiveVMCount             int    `json:"live_vm_count"`
	TotalUnread             int    `json:"total_unread"`
	TotalPendingApprovals   int    `json:"total_pending_approvals"`
	AvgRemainingWeeklyPct   int    `json:"avg_remaining_weekly_percent"`
	TotalRemainingWeeklyPct int    `json:"total_remaining_weekly_percent"`
	MaxWeeklyCapacityPct    int    `json:"max_weekly_capacity_percent"`
	AdditionalActiveCount   int    `json:"additional_active_count"`
	BestAccountID           string `json:"best_account_id"`
	BestAccountLabel        string `json:"best_account_label"`
	BestAccountRemainingPct int    `json:"best_account_remaining_percent"`
}

// DailyActivityPoint captures daily workspace opens for the 7-day Monitor chart.
type DailyActivityPoint struct {
	DayKey   string `json:"day_key"`
	DayLabel string `json:"day_label"`
	Count    int    `json:"count"`
}

// SyncLog records individual upstream Muse sync/probe executions.
type SyncLog struct {
	ID           int64  `json:"id"`
	AccountID    string `json:"account_id"`
	AccountLabel string `json:"account_label"`
	Status       string `json:"status"` // "OK" | "EXPIRED" | "RATE_LIMIT" | "CHALLENGE" | "ERROR"
	HTTPStatus   int    `json:"http_status"`
	Message      string `json:"message"`
	LatencyMs    int64  `json:"latency_ms"`
	CreatedAt    int64  `json:"created_at"`
}

// AppSettings holds mutable operational configuration persisted in SQLite.
type AppSettings struct {
	SyncIntervalSeconds   int  `json:"sync_interval_seconds"`
	BackgroundSyncEnabled bool `json:"background_sync_enabled"`
	IdleSleepMinutes      int  `json:"idle_sleep_minutes"`
}

// BrowserStatus reports Remote Chromium + noVNC state on the server.
type BrowserStatus struct {
	Available          bool   `json:"browser_available"`
	VNCAvailable       bool   `json:"vnc_available"`
	ActiveAccountID    string `json:"active_account_id"`
	ActiveAccountLabel string `json:"active_account_label"`
	ActiveSinceEpochMs int64  `json:"active_since_epoch_ms"`
	HeadlessSyncing    bool   `json:"headless_syncing"`
	TotalProfileBytes  int64  `json:"total_profile_bytes"`
	ViewportMode       string `json:"viewport_mode"`
}

// WorkspaceDebugStatus exposes live Xvfb/VNC/Chromium/CDP diagnostics.
type WorkspaceDebugStatus struct {
	ActiveAccountID string `json:"active_account_id"`
	XvfbRunning     bool   `json:"xvfb_running"`
	VNCRunning      bool   `json:"vnc_running"`
	VNCPortOpen     bool   `json:"vnc_port_open"`
	ChromiumRunning bool   `json:"chromium_running"`
	CDPConnected    bool   `json:"cdp_connected"`
	ViewportMode    string `json:"viewport_mode"`
	CurrentURL      string `json:"current_url"`
	PageTitle       string `json:"page_title"`
	LastError       string `json:"last_error"`
}

// RouterConfig configures 9Router-style multi-account routing and failover.
type RouterConfig struct {
	Strategy             string `json:"strategy"` // "smart_quota" | "round_robin" | "fill_first"
	AutoFailover         bool   `json:"auto_failover"`
	MaxFailoverAttempts  int    `json:"max_failover_attempts"`
	PromptTimeoutSeconds int    `json:"prompt_timeout_seconds"`
}

// RouterAPIKey holds masked metadata for a /v1/* gateway API key (never exposes KeyHash).
type RouterAPIKey struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	KeyPrefix    string `json:"key_prefix"`
	Active       bool   `json:"active"`
	RequestCount int64  `json:"request_count"`
	LastUsedAt   int64  `json:"last_used_at"`
	CreatedAt    int64  `json:"created_at"`
}

// RouterLog captures each /v1/* or Chat/Agent prompt execution and failover count.
type RouterLog struct {
	ID            int64  `json:"id"`
	APIKeyName    string `json:"api_key_name"`
	Model         string `json:"model"`
	Protocol      string `json:"protocol"` // "openai" | "anthropic" | "chat" | "agent" | "test"
	AccountID     string `json:"account_id"`
	AccountLabel  string `json:"account_label"`
	Status        string `json:"status"` // "OK" | "ERROR"
	FailoverCount int    `json:"failover_count"`
	PromptChars   int    `json:"prompt_chars"`
	ResponseChars int    `json:"response_chars"`
	LatencyMs     int64  `json:"latency_ms"`
	ErrorMsg      string `json:"error_msg"`
	CreatedAt     int64  `json:"created_at"`
}

// ChatThread represents a conversation in Chat & Agent Studio.
type ChatThread struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Mode      string `json:"mode"` // "chat" | "agent"
	Model     string `json:"model"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

// AgentStep records one autonomous phase inside Agent Mode.
type AgentStep struct {
	Step         int    `json:"step"`
	Title        string `json:"title"`
	Status       string `json:"status"` // "running" | "done" | "error"
	AccountLabel string `json:"account_label,omitempty"`
	Output       string `json:"output,omitempty"`
	LatencyMs    int64  `json:"latency_ms,omitempty"`
}

// ChatMessage represents a persisted message inside a ChatThread.
type ChatMessage struct {
	ID             int64       `json:"id"`
	ThreadID       string      `json:"thread_id"`
	Role           string      `json:"role"` // "user" | "assistant" | "system"
	Content        string      `json:"content"`
	AccountID      string      `json:"account_id,omitempty"`
	AccountLabel   string      `json:"account_label,omitempty"`
	Model          string      `json:"model,omitempty"`
	FailoverCount  int         `json:"failover_count"`
	LatencyMs      int64       `json:"latency_ms"`
	AgentSteps     []AgentStep `json:"agent_steps,omitempty"`
	CreatedAt      int64       `json:"created_at"`
}

// MuseProbeResult captures live HTTPS reachability & latency to https://muse.ai.
type MuseProbeResult struct {
	Online     bool   `json:"online"`
	HTTPStatus int    `json:"http_status"`
	LatencyMs  int64  `json:"latency_ms"`
	CheckedAt  int64  `json:"checked_at"`
	Error      string `json:"error,omitempty"`
}

// TelemetrySnapshot powers the Monitor & Ops screen.
type TelemetrySnapshot struct {
	GoHeapAllocMB      float64              `json:"go_heap_alloc_mb"`
	GoHeapSysMB        float64              `json:"go_heap_sys_mb"`
	GoGoroutines       int                  `json:"go_goroutines"`
	DBSizeBytes        int64                `json:"db_size_bytes"`
	TotalAccounts      int                  `json:"total_accounts"`
	EncryptedAccounts  int                  `json:"encrypted_accounts"`
	NextSyncAtEpochMs  int64                `json:"next_sync_at_epoch_ms"`
	SyncIntervalSec    int                  `json:"sync_interval_seconds"`
	BackgroundSyncOn   bool                 `json:"background_sync_enabled"`
	MuseProbe          MuseProbeResult      `json:"muse_probe"`
	DailyActivity      []DailyActivityPoint `json:"daily_activity"`
	RecentLogs         []SyncLog            `json:"recent_logs"`
	PoolSummary        CombinedPoolSummary  `json:"pool_summary"`
	BrowserStatus      BrowserStatus        `json:"browser_status"`
}

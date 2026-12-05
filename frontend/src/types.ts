export type AccountStatus = 'ACTIVE' | 'NEW'

export type AccentId = 'mint' | 'amber' | 'coral' | 'lavender' | 'emerald' | 'cyan'

export interface UsageQuota {
  plan_name: string
  weekly_used_percent: number | null
  weekly_reset_text: string
  additional_used_percent: number | null
  additional_left_text: string
  additional_permanent: boolean
  synced_at_epoch_ms: number
}

export interface AccountDTO {
  id: string
  label: string
  accent_id: AccentId
  status: AccountStatus
  target_url: string
  has_cookies: boolean
  has_profile: boolean
  profile_size_bytes: number
  is_warm: boolean
  cookie_count: number
  cookie_names: string[]
  detected_name: string
  vm_state: string
  vm_name: string
  session_expired: boolean
  unread_count: number
  pending_approvals_count: number
  scheduled_tasks: string[]
  usage_quota: UsageQuota | null
  remaining_weekly_percent: number
  health_score: number
  open_count: number
  last_opened_at: number
  last_synced_at: number
  sync_error: string
  consecutive_failures: number
  created_at: number
  updated_at: number
}

export interface CombinedPoolSummary {
  total_accounts: number
  healthy_accounts: number
  expired_accounts: number
  new_accounts: number
  live_vm_count: number
  total_unread: number
  total_pending_approvals: number
  avg_remaining_weekly_percent: number
  total_remaining_weekly_percent: number
  max_weekly_capacity_percent: number
  additional_active_count: number
  best_account_id: string
  best_account_label: string
  best_account_remaining_percent: number
}

export interface DailyActivityPoint {
  day_key: string
  day_label: string
  count: number
}

export interface SyncLog {
  id: number
  account_id: string
  account_label: string
  status: 'OK' | 'EXPIRED' | 'RATE_LIMIT' | 'CHALLENGE' | 'ERROR'
  http_status: number
  message: string
  latency_ms: number
  created_at: number
}

export interface MuseProbeResult {
  online: boolean
  http_status: number
  latency_ms: number
  checked_at: number
  error?: string
}

export interface BrowserStatus {
  browser_available: boolean
  vnc_available: boolean
  active_account_id: string
  active_account_label: string
  active_since_epoch_ms: number
  headless_syncing: boolean
  total_profile_bytes: number
  viewport_mode: 'desktop' | 'iphone13'
}

export interface WorkspaceDebugStatus {
  active_account_id: string
  xvfb_running: boolean
  vnc_running: boolean
  vnc_port_open: boolean
  chromium_running: boolean
  cdp_connected: boolean
  viewport_mode: 'desktop' | 'iphone13'
  current_url: string
  page_title: string
  last_error: string
}

export type RouterStrategy = 'smart_quota' | 'round_robin' | 'fill_first'

export interface RouterConfig {
  strategy: RouterStrategy
  auto_failover: boolean
  max_failover_attempts: number
  prompt_timeout_seconds: number
}

export interface RouterAPIKey {
  id: string
  name: string
  key_prefix: string
  active: boolean
  request_count: number
  last_used_at: number
  created_at: number
}

export interface RouterLog {
  id: number
  api_key_name: string
  model: string
  protocol: string
  account_id: string
  account_label: string
  status: string
  failover_count: number
  prompt_chars: number
  response_chars: number
  latency_ms: number
  error_msg: string
  created_at: number
}

export interface ChatThread {
  id: string
  title: string
  mode: 'chat' | 'agent'
  model: string
  created_at: number
  updated_at: number
}

export interface AgentStep {
  step: number
  title: string
  status: 'running' | 'done' | 'error'
  account_label?: string
  output?: string
  latency_ms?: number
}

export interface ChatMessage {
  id: number
  thread_id: string
  role: 'user' | 'assistant' | 'system'
  content: string
  account_id?: string
  account_label?: string
  model?: string
  failover_count: number
  latency_ms: number
  agent_steps?: AgentStep[]
  created_at: number
}

export interface TelemetrySnapshot {
  go_heap_alloc_mb: number
  go_heap_sys_mb: number
  go_goroutines: number
  db_size_bytes: number
  total_accounts: number
  encrypted_accounts: number
  next_sync_at_epoch_ms: number
  sync_interval_seconds: number
  background_sync_enabled: boolean
  muse_probe: MuseProbeResult
  daily_activity: DailyActivityPoint[]
  recent_logs: SyncLog[]
  pool_summary: CombinedPoolSummary
  browser_status: BrowserStatus
}

export interface AppSettings {
  sync_interval_seconds: number
  background_sync_enabled: boolean
  idle_sleep_minutes: number
}

export const ACCENT_PRESETS: Record<AccentId, { label: string; color: string; bg: string; ink: string }> = {
  mint: { label: 'Teal', color: '#2A7566', bg: '#E6F4EF', ink: '#14493F' },
  amber: { label: 'Yellow', color: '#F6B531', bg: '#FFF6D4', ink: '#5C3D00' },
  coral: { label: 'Pink', color: '#F4768B', bg: '#FFEDEF', ink: '#A3203E' },
  lavender: { label: 'Violet', color: '#4F49C4', bg: '#EEEDFF', ink: '#4F49C4' },
  emerald: { label: 'Orange', color: '#F59A5B', bg: '#FFEBDB', ink: '#6E3300' },
  cyan: { label: 'Sky', color: '#0284C7', bg: '#E0F2FE', ink: '#0369A1' },
}

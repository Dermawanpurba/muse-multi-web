import type {
  AccountDTO,
  AppSettings,
  BrowserStatus,
  CombinedPoolSummary,
  MuseProbeResult,
  TelemetrySnapshot,
  WorkspaceDebugStatus,
} from './types'

export class ApiError extends Error {
  status: number
  retryAfterSeconds?: number

  constructor(message: string, status: number, retryAfterSeconds?: number) {
    super(message)
    this.status = status
    this.retryAfterSeconds = retryAfterSeconds
  }
}

async function request<T>(url: string, init: RequestInit = {}): Promise<T> {
  const method = (init.method || 'GET').toUpperCase()
  const headers: Record<string, string> = {
    'Accept': 'application/json',
    ...(init.headers as Record<string, string> | undefined),
  }
  if (method !== 'GET' && method !== 'HEAD') {
    headers['X-Requested-With'] = 'MuseMultiWeb'
    if (init.body && !headers['Content-Type']) {
      headers['Content-Type'] = 'application/json'
    }
  }

  const res = await fetch(url, {
    ...init,
    credentials: 'same-origin',
    headers,
  })

  const data = await res.json().catch(() => ({}))
  if (!res.ok) {
    throw new ApiError(
      data.error || `Terjadi kesalahan (HTTP ${res.status})`,
      res.status,
      typeof data.retry_after_seconds === 'number' ? data.retry_after_seconds : undefined
    )
  }
  return data as T
}

export const api = {
  me: () => request<{ authenticated: boolean; username?: string }>('/api/auth/me'),
  login: (username: string, password: string) =>
    request<{ authenticated: boolean; username: string }>('/api/auth/login', {
      method: 'POST',
      body: JSON.stringify({ username, password }),
    }),
  logout: () => request<{ authenticated: boolean }>('/api/auth/logout', { method: 'POST' }),
  changePassword: (current_password: string, new_password: string) =>
    request<{ updated: boolean }>('/api/auth/change-password', {
      method: 'POST',
      body: JSON.stringify({ current_password, new_password }),
    }),

  listAccounts: () =>
    request<{ accounts: AccountDTO[]; pool_summary: CombinedPoolSummary; browser_status?: BrowserStatus }>('/api/accounts'),
  createAccount: (payload: {
    label: string
    accent_id: string
    target_url: string
    raw_cookies: string
    test_on_save: boolean
  }) =>
    request<{ account: AccountDTO; sync_warning?: string }>('/api/accounts', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  updateAccount: (
    id: string,
    payload: {
      label?: string
      accent_id?: string
      target_url?: string
      raw_cookies?: string
      test_on_save?: boolean
    }
  ) =>
    request<{ account: AccountDTO; sync_warning?: string }>(`/api/accounts/${encodeURIComponent(id)}`, {
      method: 'PUT',
      body: JSON.stringify(payload),
    }),
  deleteAccount: (id: string) =>
    request<{ deleted: boolean; id: string }>(`/api/accounts/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  syncAccount: (id: string) =>
    request<{ account: AccountDTO }>(`/api/accounts/${encodeURIComponent(id)}/sync`, {
      method: 'POST',
    }),
  syncAll: () => request<{ synced_count: number }>('/api/accounts/sync-all', { method: 'POST' }),
  resetSession: (id: string) =>
    request<{ account: AccountDTO }>(`/api/accounts/${encodeURIComponent(id)}/reset-session`, {
      method: 'POST',
    }),
  recordOpen: (id: string) =>
    request<{ recorded: boolean }>(`/api/accounts/${encodeURIComponent(id)}/open`, {
      method: 'POST',
    }),
  getTelemetry: () => request<TelemetrySnapshot>('/api/monitor/telemetry'),
  probeNow: () => request<{ muse_probe: MuseProbeResult }>('/api/monitor/probe', { method: 'POST' }),
  getSettings: () => request<AppSettings>('/api/settings'),
  updateSettings: (settings: AppSettings) =>
    request<AppSettings>('/api/settings', {
      method: 'PUT',
      body: JSON.stringify(settings),
    }),
  workspaceStatus: () => request<{ browser_status: BrowserStatus }>('/api/workspace/status'),
  workspaceDebug: () => request<WorkspaceDebugStatus>('/api/workspace/debug'),
  startWorkspace: (id: string) =>
    request<{ browser_status: BrowserStatus; vnc_url: string }>(`/api/workspace/${encodeURIComponent(id)}/start`, {
      method: 'POST',
    }),
  stopWorkspace: () =>
    request<{ browser_status: BrowserStatus }>('/api/workspace/stop', {
      method: 'POST',
    }),
  workspaceAction: (id: string, action: 'chats' | 'search' | 'settings' | 'sync' | 'reload' | 'home') =>
    request<{ triggered: boolean }>(`/api/workspace/${encodeURIComponent(id)}/action`, {
      method: 'POST',
      body: JSON.stringify({ action }),
    }),
}

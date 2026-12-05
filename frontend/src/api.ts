import type {
  AccountDTO,
  AgentStep,
  AppSettings,
  BrowserStatus,
  ChatMessage,
  ChatThread,
  CombinedPoolSummary,
  MuseProbeResult,
  RouterAPIKey,
  RouterConfig,
  RouterLog,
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

export interface ChatStreamHandlers {
  onUserSaved?: (payload: { message: ChatMessage; thread_title: string }) => void
  onAgentStep?: (step: AgentStep) => void
  onDelta?: (text: string) => void
  onDone?: (message: ChatMessage) => void
  onError?: (errMsg: string) => void
}

export async function sendChatMessageStream(
  threadId: string,
  payload: { content: string; mode: 'chat' | 'agent'; model: string },
  handlers: ChatStreamHandlers,
  signal?: AbortSignal
): Promise<void> {
  const res = await fetch(`/api/chat/threads/${encodeURIComponent(threadId)}/send`, {
    method: 'POST',
    credentials: 'same-origin',
    signal,
    headers: {
      'Accept': 'text/event-stream',
      'Content-Type': 'application/json',
      'X-Requested-With': 'MuseMultiWeb',
    },
    body: JSON.stringify(payload),
  })

  if (!res.ok || !res.body) {
    const errData = await res.json().catch(() => ({}))
    throw new ApiError(errData.error || `Gagal mengirim pesan (HTTP ${res.status})`, res.status)
  }

  const reader = res.body.getReader()
  const decoder = new TextDecoder()
  let buffer = ''

  while (true) {
    const { done, value } = await reader.read()
    if (done) break
    buffer += decoder.decode(value, { stream: true })

    let sepIdx: number
    while ((sepIdx = buffer.indexOf('\n\n')) !== -1) {
      const rawEvent = buffer.slice(0, sepIdx)
      buffer = buffer.slice(sepIdx + 2)

      let eventName = 'message'
      let dataLines: string[] = []
      for (const line of rawEvent.split('\n')) {
        if (line.startsWith('event:')) {
          eventName = line.slice(6).trim()
        } else if (line.startsWith('data:')) {
          dataLines.push(line.slice(5).trim())
        }
      }
      const dataStr = dataLines.join('\n')
      if (!dataStr) continue
      try {
        const parsed = JSON.parse(dataStr)
        if (eventName === 'user_saved') handlers.onUserSaved?.(parsed)
        else if (eventName === 'agent_step') handlers.onAgentStep?.(parsed)
        else if (eventName === 'delta') handlers.onDelta?.(parsed.text || '')
        else if (eventName === 'done') handlers.onDone?.(parsed.message)
        else if (eventName === 'error') handlers.onError?.(parsed.error || 'Terjadi kesalahan')
      } catch {
        // ignore malformed chunk
      }
    }
  }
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
  startWorkspace: (id: string, viewport?: 'desktop' | 'iphone13') =>
    request<{ browser_status: BrowserStatus; vnc_url: string }>(`/api/workspace/${encodeURIComponent(id)}/start`, {
      method: 'POST',
      body: JSON.stringify({ viewport: viewport || '' }),
    }),
  setWorkspaceViewport: (viewport: 'desktop' | 'iphone13') =>
    request<{ browser_status: BrowserStatus }>('/api/workspace/viewport', {
      method: 'POST',
      body: JSON.stringify({ viewport }),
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

  // 9Router API Gateway
  getRouterOverview: () =>
    request<{
      config: RouterConfig
      keys: RouterAPIKey[]
      logs: RouterLog[]
      virtual_models: string[]
    }>('/api/router/overview'),
  updateRouterConfig: (cfg: RouterConfig) =>
    request<{ config: RouterConfig }>('/api/router/config', {
      method: 'PUT',
      body: JSON.stringify(cfg),
    }),
  createRouterKey: (name: string) =>
    request<{ key: RouterAPIKey; plaintext: string }>('/api/router/keys', {
      method: 'POST',
      body: JSON.stringify({ name }),
    }),
  deleteRouterKey: (id: string) =>
    request<{ deleted: boolean }>(`/api/router/keys/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  testRouterPrompt: (model: string, prompt: string) =>
    request<{
      account_id: string
      account_label: string
      failover_count: number
      latency_ms: number
      response: string
    }>('/api/router/test', {
      method: 'POST',
      body: JSON.stringify({ model, prompt }),
    }),

  // Direct Chat & Agent Studio
  listChatThreads: () => request<{ threads: ChatThread[] }>('/api/chat/threads'),
  createChatThread: (payload: { title?: string; mode: 'chat' | 'agent'; model: string }) =>
    request<{ thread: ChatThread }>('/api/chat/threads', {
      method: 'POST',
      body: JSON.stringify(payload),
    }),
  deleteChatThread: (id: string) =>
    request<{ deleted: boolean }>(`/api/chat/threads/${encodeURIComponent(id)}`, {
      method: 'DELETE',
    }),
  listChatMessages: (id: string) =>
    request<{ thread: ChatThread; messages: ChatMessage[] }>(`/api/chat/threads/${encodeURIComponent(id)}/messages`),
}

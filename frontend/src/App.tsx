import { useCallback, useEffect, useState } from 'react'
import { api } from './api'
import { AccountModal } from './components/AccountModal'
import { Layout, type NavTab } from './components/Layout'
import { AccountsPage } from './pages/AccountsPage'
import { ChatAgentPage } from './pages/ChatAgentPage'
import { LoginPage } from './pages/LoginPage'
import { MonitorPage } from './pages/MonitorPage'
import { RouterPage } from './pages/RouterPage'
import { SessionsPage } from './pages/SessionsPage'
import { WorkspacePage } from './pages/WorkspacePage'
import type { AccentId, AccountDTO, AppSettings, BrowserStatus, CombinedPoolSummary, TelemetrySnapshot } from './types'

export function App() {
  const [authChecked, setAuthChecked] = useState(false)
  const [authenticated, setAuthenticated] = useState(false)
  const [username, setUsername] = useState('admin')

  const [activeTab, setActiveTab] = useState<NavTab>('accounts')
  const [accounts, setAccounts] = useState<AccountDTO[]>([])
  const [pool, setPool] = useState<CombinedPoolSummary | null>(null)
  const [browserStatus, setBrowserStatus] = useState<BrowserStatus | null>(null)
  const [telemetry, setTelemetry] = useState<TelemetrySnapshot | null>(null)
  const [settings, setSettings] = useState<AppSettings>({ sync_interval_seconds: 300, background_sync_enabled: true, idle_sleep_minutes: 30 })

  const [loadingAccounts, setLoadingAccounts] = useState(true)
  const [loadingTelemetry, setLoadingTelemetry] = useState(false)
  const [probing, setProbing] = useState(false)
  const [syncingIds, setSyncingIds] = useState<Record<string, boolean>>({})
  const [syncingAll, setSyncingAll] = useState(false)

  const [selectedWorkspaceId, setSelectedWorkspaceId] = useState<string | null>(null)
  const [modalOpen, setModalOpen] = useState(false)
  const [editingAccount, setEditingAccount] = useState<AccountDTO | null>(null)
  const [deleteTarget, setDeleteTarget] = useState<AccountDTO | null>(null)
  const [toast, setToast] = useState<{ type: 'ok' | 'warn'; text: string } | null>(null)

  const showToast = useCallback((text: string, type: 'ok' | 'warn' = 'ok') => {
    setToast({ text, type })
    window.setTimeout(() => setToast(null), 4200)
  }, [])

  const loadAccountsAndSettings = useCallback(async () => {
    setLoadingAccounts(true)
    try {
      const [accRes, setRes] = await Promise.all([api.listAccounts(), api.getSettings()])
      setAccounts(accRes.accounts)
      setPool(accRes.pool_summary)
      if (accRes.browser_status) setBrowserStatus(accRes.browser_status)
      setSettings(setRes)
    } catch {
      showToast('Gagal memuat daftar akun dari server.', 'warn')
    } finally {
      setLoadingAccounts(false)
    }
  }, [showToast])

  const loadTelemetry = useCallback(async () => {
    setLoadingTelemetry(true)
    try {
      const snap = await api.getTelemetry()
      setTelemetry(snap)
    } catch {
      showToast('Gagal memuat telemetri server.', 'warn')
    } finally {
      setLoadingTelemetry(false)
    }
  }, [showToast])

  useEffect(() => {
    api
      .me()
      .then((res) => {
        setAuthenticated(res.authenticated)
        if (res.username) setUsername(res.username)
      })
      .catch(() => setAuthenticated(false))
      .finally(() => setAuthChecked(true))
  }, [])

  useEffect(() => {
    if (authenticated) {
      loadAccountsAndSettings()
    }
  }, [authenticated, loadAccountsAndSettings])

  useEffect(() => {
    if (authenticated && activeTab === 'monitor') {
      loadTelemetry()
    }
  }, [authenticated, activeTab, loadTelemetry])

  const handleLoginSuccess = (user: string) => {
    setUsername(user)
    setAuthenticated(true)
  }

  const handleLogout = async () => {
    await api.logout().catch(() => {})
    setAuthenticated(false)
    setAccounts([])
    setPool(null)
    setTelemetry(null)
  }

  const handleSaveAccount = async (payload: {
    id?: string
    label: string
    accent_id: AccentId
    target_url: string
    raw_cookies: string
    test_on_save: boolean
    open_after_save?: boolean
  }) => {
    if (payload.id) {
      const res = await api.updateAccount(payload.id, {
        label: payload.label,
        accent_id: payload.accent_id,
        target_url: payload.target_url,
        raw_cookies: payload.raw_cookies,
        test_on_save: payload.test_on_save,
      })
      showToast(res.sync_warning ? `Profil diperbarui (${res.sync_warning})` : 'Profil berhasil diperbarui.', res.sync_warning ? 'warn' : 'ok')
      await loadAccountsAndSettings()
      if (payload.open_after_save) {
        setSelectedWorkspaceId(res.account.id)
        setActiveTab('workspace')
      }
    } else {
      const res = await api.createAccount({
        label: payload.label,
        accent_id: payload.accent_id,
        target_url: payload.target_url,
        raw_cookies: payload.raw_cookies,
        test_on_save: payload.test_on_save,
      })
      showToast(res.sync_warning ? `Profil dibuat (${res.sync_warning})` : 'Profil baru berhasil ditambahkan.', res.sync_warning ? 'warn' : 'ok')
      await loadAccountsAndSettings()
      if (payload.open_after_save) {
        setSelectedWorkspaceId(res.account.id)
        setActiveTab('workspace')
      }
    }
  }

  const handleSyncAccount = async (id: string) => {
    setSyncingIds((prev) => ({ ...prev, [id]: true }))
    try {
      const res = await api.syncAccount(id)
      showToast(res.account.sync_error ? res.account.sync_error : `Sinkronisasi ${res.account.label} selesai.`, res.account.sync_error ? 'warn' : 'ok')
      await loadAccountsAndSettings()
    } catch (err) {
      showToast(err instanceof Error ? err.message : 'Gagal sinkronisasi akun.', 'warn')
    } finally {
      setSyncingIds((prev) => ({ ...prev, [id]: false }))
    }
  }

  const handleSyncAll = async () => {
    setSyncingAll(true)
    try {
      const res = await api.syncAll()
      showToast(`Sinkronisasi selesai (${res.synced_count} akun diproses).`)
      await loadAccountsAndSettings()
    } catch {
      showToast('Gagal menjalankan sinkronisasi massal.', 'warn')
    } finally {
      setSyncingAll(false)
    }
  }

  const handleResetSession = async (id: string) => {
    try {
      await api.resetSession(id)
      showToast('Sesi cookie akun telah direset.')
      await loadAccountsAndSettings()
    } catch {
      showToast('Gagal mereset sesi.', 'warn')
    }
  }

  const confirmDelete = async () => {
    if (!deleteTarget) return
    const target = deleteTarget
    setDeleteTarget(null)
    try {
      await api.deleteAccount(target.id)
      if (selectedWorkspaceId === target.id) setSelectedWorkspaceId(null)
      showToast(`Profil ${target.label} dihapus.`)
      await loadAccountsAndSettings()
    } catch {
      showToast('Gagal menghapus akun.', 'warn')
    }
  }

  const handleOpenWorkspace = (id: string) => {
    setSelectedWorkspaceId(id)
    setActiveTab('workspace')
  }

  const handleProbeNow = async () => {
    setProbing(true)
    try {
      await api.probeNow()
      await loadTelemetry()
    } finally {
      setProbing(false)
    }
  }

  if (!authChecked) {
    return (
      <div className="min-h-screen flex items-center justify-center" style={{ backgroundColor: 'var(--canvas-bg)' }}>
        <div className="card-elevated rounded-2xl px-6 py-4 text-sm font-bold">Memuat Muse Multi Web...</div>
      </div>
    )
  }

  if (!authenticated) {
    return <LoginPage onSuccess={handleLoginSuccess} />
  }

  return (
    <Layout
      activeTab={activeTab}
      username={username}
      expiredCount={pool?.expired_accounts ?? 0}
      bestAccountId={pool?.best_account_id}
      onNavigate={setActiveTab}
      onLogout={handleLogout}
    >
      {toast && (
        <div
          role="status"
          className="fixed top-4 right-4 z-50 px-4 py-3 rounded-2xl text-xs font-bold border max-w-sm"
          style={{
            backgroundColor: toast.type === 'warn' ? 'var(--yellow-bg)' : 'var(--teal-bg)',
            color: toast.type === 'warn' ? 'var(--yellow-ink)' : 'var(--teal-ink)',
            borderColor: '#cbd5e1',
            boxShadow: '0 8px 16px -2px rgba(15, 23, 42, 0.25)',
          }}
        >
          {toast.text}
        </div>
      )}

      {activeTab === 'accounts' && (
        <AccountsPage
          accounts={accounts}
          pool={pool}
          loading={loadingAccounts}
          syncingIds={syncingIds}
          syncingAll={syncingAll}
          onAddClick={() => {
            setEditingAccount(null)
            setModalOpen(true)
          }}
          onEditClick={(acc) => {
            setEditingAccount(acc)
            setModalOpen(true)
          }}
          onOpenWorkspace={handleOpenWorkspace}
          onSyncAccount={handleSyncAccount}
          onSyncAll={handleSyncAll}
          onResetSession={handleResetSession}
          onDeleteAccount={(acc) => setDeleteTarget(acc)}
        />
      )}

      {activeTab === 'chat' && <ChatAgentPage accounts={accounts} />}

      {activeTab === 'router' && <RouterPage accounts={accounts} />}

      {activeTab === 'workspace' && (
        <WorkspacePage
          accounts={accounts}
          selectedAccountId={selectedWorkspaceId}
          bestAccountId={pool?.best_account_id || ''}
          browserStatus={browserStatus}
          syncing={Boolean(selectedWorkspaceId && syncingIds[selectedWorkspaceId])}
          onSelectAccount={(id) => setSelectedWorkspaceId(id)}
          onSyncAccount={handleSyncAccount}
          onRefreshAccounts={loadAccountsAndSettings}
          onAddClick={() => {
            setEditingAccount(null)
            setModalOpen(true)
          }}
        />
      )}

      {activeTab === 'monitor' && (
        <MonitorPage
          telemetry={telemetry}
          accounts={accounts}
          loading={loadingTelemetry}
          probing={probing}
          onProbeNow={handleProbeNow}
          onRefresh={loadTelemetry}
        />
      )}

      {activeTab === 'sessions' && (
        <SessionsPage
          accounts={accounts}
          settings={settings}
          syncingIds={syncingIds}
          onOpenWorkspace={handleOpenWorkspace}
          onSyncAccount={handleSyncAccount}
          onResetSession={handleResetSession}
          onSettingsUpdated={(next) => setSettings(next)}
        />
      )}

      <AccountModal
        open={modalOpen}
        editingAccount={editingAccount}
        onClose={() => setModalOpen(false)}
        onSave={handleSaveAccount}
      />

      {deleteTarget && (
        <div className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/55" role="dialog" aria-modal="true">
          <div className="card-elevated rounded-3xl p-6 max-w-sm w-full space-y-4">
            <h2 className="text-lg font-extrabold" style={{ color: 'var(--ink)' }}>
              Hapus Profil {deleteTarget.label}?
            </h2>
            <p className="text-sm" style={{ color: 'var(--text-secondary)' }}>
              Cookie terenkripsi dan riwayat profil ini akan dihapus permanen dari SQLite Vault.
            </p>
            <div className="flex justify-end gap-2.5">
              <button type="button" onClick={() => setDeleteTarget(null)} className="btn-secondary px-4 py-2 text-sm min-h-[38px]">
                Batal
              </button>
              <button
                type="button"
                onClick={confirmDelete}
                className="px-4 py-2 rounded-xl text-sm font-bold cursor-pointer min-h-[38px]"
                style={{ backgroundColor: 'var(--danger)', color: '#ffffff' }}
              >
                Ya, Hapus
              </button>
            </div>
          </div>
        </div>
      )}
    </Layout>
  )
}

export default App

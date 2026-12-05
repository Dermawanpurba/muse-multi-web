import { useEffect, useState } from 'react'
import {
  Activity,
  ExternalLink,
  Home,
  MessageSquare,
  Monitor,
  Moon,
  RefreshCw,
  Search,
  Settings,
  ShieldAlert,
  Zap,
} from 'lucide-react'
import { api } from '../api'
import type { AccountDTO, BrowserStatus, WorkspaceDebugStatus } from '../types'

interface WorkspacePageProps {
  accounts: AccountDTO[]
  selectedAccountId: string | null
  bestAccountId: string
  browserStatus: BrowserStatus | null
  syncing: boolean
  onSelectAccount: (id: string) => void
  onSyncAccount: (id: string) => void
  onRefreshAccounts: () => void
  onAddClick: () => void
}

export function WorkspacePage({
  accounts,
  selectedAccountId,
  bestAccountId,
  browserStatus,
  syncing,
  onSelectAccount,
  onSyncAccount,
  onRefreshAccounts,
  onAddClick,
}: WorkspacePageProps) {
  const [starting, setStarting] = useState(false)
  const [vncUrl, setVncUrl] = useState('')
  const [statusError, setStatusError] = useState('')
  const [sleeping, setSleeping] = useState(false)
  const [reloadNonce, setReloadNonce] = useState(0)
  const [showDiag, setShowDiag] = useState(false)
  const [debugInfo, setDebugInfo] = useState<WorkspaceDebugStatus | null>(null)

  const currentAccount =
    accounts.find((a) => a.id === selectedAccountId) ||
    accounts.find((a) => a.id === bestAccountId) ||
    accounts[0] ||
    null

  const refreshDebug = async () => {
    try {
      const dbg = await api.workspaceDebug()
      setDebugInfo(dbg)
      if (dbg.last_error) {
        setStatusError(dbg.last_error)
      }
    } catch {
      // ignore background debug errors
    }
  }

  useEffect(() => {
    if (!currentAccount) return
    let cancelled = false
    setStarting(true)
    setStatusError('')
    setSleeping(false)

    api
      .startWorkspace(currentAccount.id)
      .then((res) => {
        if (cancelled) return
        setVncUrl(res.vnc_url)
        onRefreshAccounts()
        window.setTimeout(() => {
          if (!cancelled) refreshDebug()
        }, 2500)
      })
      .catch((err) => {
        if (cancelled) return
        setStatusError(err instanceof Error ? err.message : 'Gagal menjalankan browser terisolasi.')
      })
      .finally(() => {
        if (!cancelled) setStarting(false)
      })

    return () => {
      cancelled = true
    }
  }, [currentAccount?.id, reloadNonce])

  const handleSleepBrowser = async () => {
    await api.stopWorkspace().catch(() => {})
    setSleeping(true)
    setVncUrl('')
    onRefreshAccounts()
  }

  const handleQuickAction = async (action: 'chats' | 'search' | 'settings' | 'sync' | 'reload' | 'home') => {
    if (!currentAccount) return
    if (action === 'sync') {
      onSyncAccount(currentAccount.id)
      return
    }
    await api.workspaceAction(currentAccount.id, action).catch(() => {})
    if (action === 'home' || action === 'reload') {
      window.setTimeout(refreshDebug, 1500)
    }
  }

  if (!currentAccount) {
    return (
      <div className="min-h-[80vh] flex items-center justify-center p-6" style={{ backgroundColor: 'var(--obsidian-bg)' }}>
        <div className="card-elevated-dark rounded-3xl p-8 max-w-md text-center space-y-4">
          <h1 className="text-xl font-extrabold text-white">Workspace Belum Siap</h1>
          <p className="text-sm" style={{ color: 'var(--ws-text-secondary)' }}>
            Tambahkan minimal satu profil akun Muse agar dapat login langsung di Chromium terisolasi.
          </p>
          <button
            type="button"
            onClick={onAddClick}
            className="px-5 py-3 rounded-xl font-bold text-sm cursor-pointer min-h-[44px]"
            style={{ backgroundColor: 'var(--mint-primary)', color: 'var(--ink-on-mint)' }}
          >
            Tambah Akun Sekarang
          </button>
        </div>
      </div>
    )
  }

  const frameSrc = vncUrl ? `${vncUrl}&_n=${reloadNonce}` : ''

  return (
    <div className="h-[calc(100vh-4rem)] lg:h-screen flex flex-col" style={{ backgroundColor: 'var(--obsidian-bg)', color: 'var(--ws-text-primary)' }}>
      {/* Obsidian Workspace Top Control Bar + Quick-Bar */}
      <header
        className="px-4 py-2.5 border-b flex flex-wrap items-center justify-between gap-2.5"
        style={{ backgroundColor: 'var(--surface-elevated)', borderColor: 'var(--ws-border)' }}
      >
        <div className="flex items-center gap-2.5 flex-wrap">
          <label htmlFor="ws-account-select" className="sr-only">Pilih Akun Muse</label>
          <select
            id="ws-account-select"
            value={currentAccount.id}
            onChange={(e) => onSelectAccount(e.target.value)}
            className="rounded-xl px-3 py-2 text-xs font-bold border cursor-pointer min-h-[38px]"
            style={{
              backgroundColor: '#0c110e',
              borderColor: 'var(--ws-border)',
              color: 'var(--ws-text-primary)',
            }}
          >
            {accounts.map((acc) => (
              <option key={acc.id} value={acc.id}>
                {acc.label} {acc.session_expired ? '(Expired 401)' : `(Sisa ${acc.remaining_weekly_percent}%)`}
              </option>
            ))}
          </select>

          <span
            className="px-2.5 py-1 rounded-full text-xs font-mono-num font-bold"
            style={
              currentAccount.session_expired
                ? { backgroundColor: '#2A161A', color: '#F4768B' }
                : { backgroundColor: '#132B1E', color: 'var(--mint-primary)' }
            }
          >
            {currentAccount.session_expired
              ? 'Sesi Expired'
              : `Sisa Weekly: ${currentAccount.remaining_weekly_percent}%`}
          </span>

          {bestAccountId && bestAccountId !== currentAccount.id && (
            <button
              type="button"
              onClick={() => onSelectAccount(bestAccountId)}
              className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 cursor-pointer min-h-[36px]"
              style={{ backgroundColor: 'var(--mint-primary)', color: 'var(--ink-on-mint)' }}
            >
              <Zap className="w-3.5 h-3.5" />
              Switch Terbaik
            </button>
          )}
        </div>

        {/* Quick-Bar Actions */}
        <div className="flex items-center gap-1.5 flex-wrap">
          <button
            type="button"
            onClick={() => handleQuickAction('chats')}
            className="px-2.5 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-primary)' }}
          >
            <MessageSquare className="w-3.5 h-3.5" />
            Chats
          </button>
          <button
            type="button"
            onClick={() => handleQuickAction('search')}
            className="px-2.5 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-primary)' }}
          >
            <Search className="w-3.5 h-3.5" />
            Search
          </button>
          <button
            type="button"
            onClick={() => handleQuickAction('settings')}
            className="px-2.5 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-primary)' }}
          >
            <Settings className="w-3.5 h-3.5" />
            Settings
          </button>
          <button
            type="button"
            disabled={syncing}
            onClick={() => handleQuickAction('sync')}
            className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 border cursor-pointer min-h-[36px] disabled:opacity-50"
            style={{ backgroundColor: '#132B1E', borderColor: '#244A35', color: 'var(--mint-primary)' }}
          >
            <RefreshCw className={`w-3.5 h-3.5 ${syncing ? 'animate-spin' : ''}`} />
            Sync Kuota
          </button>
          <button
            type="button"
            onClick={handleSleepBrowser}
            title="Hentikan Chromium sementara untuk menghemat RAM VPS"
            className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: '#F6B531' }}
          >
            <Moon className="w-3.5 h-3.5" />
            Tidurkan
          </button>
          <button
            type="button"
            onClick={() => {
              const next = !showDiag
              setShowDiag(next)
              if (next) refreshDebug()
            }}
            className="px-2.5 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1 border cursor-pointer min-h-[36px]"
            style={{
              backgroundColor: showDiag ? '#1f2d25' : '#1a221d',
              borderColor: 'var(--ws-border)',
              color: showDiag ? 'var(--mint-primary)' : 'var(--ws-text-secondary)',
            }}
          >
            <Activity className="w-3.5 h-3.5" />
            Diagnostik
          </button>
          <button
            type="button"
            onClick={() => setReloadNonce((n) => n + 1)}
            aria-label="Muat ulang workspace"
            title="Muat Ulang Tampilan"
            className="w-9 h-9 rounded-xl flex items-center justify-center border cursor-pointer"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-secondary)' }}
          >
            <RefreshCw className="w-3.5 h-3.5" />
          </button>
        </div>
      </header>

      {/* Live Diagnostics Strip */}
      {showDiag && (
        <div
          className="px-4 py-2.5 text-xs border-b flex flex-wrap items-center justify-between gap-2"
          style={{ backgroundColor: '#0e1411', borderColor: 'var(--ws-border)', color: 'var(--ws-text-secondary)' }}
        >
          <div className="flex flex-wrap items-center gap-3 font-mono-num">
            <span>Xvfb: <strong className="text-white">{debugInfo?.xvfb_running ? 'ON' : 'OFF'}</strong></span>
            <span>x11vnc: <strong className="text-white">{debugInfo?.vnc_running ? 'ON' : 'OFF'}</strong></span>
            <span>Port 5900: <strong className={debugInfo?.vnc_port_open ? 'text-[#7BF1A8]' : 'text-[#F4768B]'}>{debugInfo?.vnc_port_open ? 'OPEN' : 'CLOSED'}</strong></span>
            <span>Chromium: <strong className="text-white">{debugInfo?.chromium_running ? 'ON' : 'OFF'}</strong></span>
            <span>CDP: <strong className="text-white">{debugInfo?.cdp_connected ? 'ON' : 'OFF'}</strong></span>
            {debugInfo?.current_url && (
              <span className="truncate max-w-xs">URL: <strong className="text-white">{debugInfo.current_url}</strong></span>
            )}
            {debugInfo?.last_error && (
              <span className="text-[#F4768B]">Error: {debugInfo.last_error}</span>
            )}
          </div>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => handleQuickAction('home')}
              className="px-2.5 py-1 rounded-lg font-bold inline-flex items-center gap-1 cursor-pointer"
              style={{ backgroundColor: '#1f2923', color: 'var(--mint-primary)' }}
            >
              <Home className="w-3 h-3" />
              Buka muse.ai
            </button>
            <button
              type="button"
              onClick={() => handleQuickAction('reload')}
              className="px-2.5 py-1 rounded-lg font-bold inline-flex items-center gap-1 cursor-pointer"
              style={{ backgroundColor: '#1f2923', color: '#fff' }}
            >
              <RefreshCw className="w-3 h-3" />
              Reload Page
            </button>
          </div>
        </div>
      )}

      {/* Main Live Chromium noVNC Viewport */}
      <div className="flex-1 relative bg-[#060A07] flex items-center justify-center">
        {sleeping ? (
          <div className="card-elevated-dark rounded-3xl p-8 max-w-md text-center space-y-4 m-4">
            <Moon className="w-10 h-10 mx-auto" style={{ color: '#F6B531' }} />
            <h2 className="text-lg font-extrabold text-white">Browser Sedang Tidur (Hemat RAM)</h2>
            <p className="text-sm" style={{ color: 'var(--ws-text-secondary)' }}>
              Sesi login profil <strong>{currentAccount.label}</strong> tetap tersimpan aman di disk. Klik tombol di bawah untuk menyalakannya kembali.
            </p>
            <button
              type="button"
              onClick={() => setReloadNonce((n) => n + 1)}
              className="px-5 py-3 rounded-xl font-bold text-sm cursor-pointer min-h-[44px]"
              style={{ backgroundColor: 'var(--mint-primary)', color: 'var(--ink-on-mint)' }}
            >
              Bangunkan Workspace {currentAccount.label}
            </button>
          </div>
        ) : starting ? (
          <div className="text-center space-y-3 p-6">
            <Monitor className="w-10 h-10 mx-auto animate-pulse" style={{ color: 'var(--mint-primary)' }} />
            <div className="text-base font-bold text-white">
              Menyiapkan Chromium terisolasi untuk {currentAccount.label}...
            </div>
            <p className="text-xs" style={{ color: 'var(--ws-text-secondary)' }}>
              Profil disimpan terpisah dan kuota mingguan otomatis disinkronkan setelah halaman Muse terbuka.
            </p>
          </div>
        ) : statusError || !browserStatus?.vnc_available ? (
          <div className="card-elevated-dark rounded-3xl p-8 max-w-lg text-center space-y-4 m-4">
            <ShieldAlert className="w-10 h-10 mx-auto" style={{ color: '#F4768B' }} />
            <h2 className="text-lg font-extrabold text-white">Remote Chromium Bermasalah / Tidak Tersedia</h2>
            <p className="text-sm leading-relaxed" style={{ color: 'var(--ws-text-secondary)' }}>
              {statusError || 'Mesin ini tidak menjalankan Xvfb + Chromium + noVNC (mode ini aktif otomatis di dalam container Docker Coolify).'}
            </p>
            <div className="flex flex-wrap justify-center gap-2.5">
              <button
                type="button"
                onClick={() => setReloadNonce((n) => n + 1)}
                className="px-4 py-2.5 rounded-xl font-bold text-xs cursor-pointer"
                style={{ backgroundColor: 'var(--mint-primary)', color: 'var(--ink-on-mint)' }}
              >
                Coba Lagi
              </button>
              <a
                href={currentAccount.target_url || 'https://muse.ai'}
                target="_blank"
                rel="noopener noreferrer"
                className="px-4 py-2.5 rounded-xl font-bold text-xs inline-flex items-center gap-1.5 border"
                style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: '#fff' }}
              >
                Buka muse.ai di Tab Baru
                <ExternalLink className="w-3.5 h-3.5" />
              </a>
            </div>
          </div>
        ) : (
          <iframe
            key={frameSrc}
            src={frameSrc}
            title={`Remote Chromium Workspace — ${currentAccount.label}`}
            className="w-full h-full border-0"
          />
        )}
      </div>
    </div>
  )
}

import { useEffect, useState } from 'react'
import { ExternalLink, HelpCircle, KeyRound, RefreshCw, ShieldAlert, Zap } from 'lucide-react'
import type { AccountDTO } from '../types'

interface WorkspacePageProps {
  accounts: AccountDTO[]
  selectedAccountId: string | null
  bestAccountId: string
  syncing: boolean
  onSelectAccount: (id: string) => void
  onSyncAccount: (id: string) => void
  onEditAccount: (account: AccountDTO) => void
  onRecordOpen: (id: string) => void
  onAddClick: () => void
}

export function WorkspacePage({
  accounts,
  selectedAccountId,
  bestAccountId,
  syncing,
  onSelectAccount,
  onSyncAccount,
  onEditAccount,
  onRecordOpen,
  onAddClick,
}: WorkspacePageProps) {
  const [showHelp, setShowHelp] = useState(false)
  const [reloadNonce, setReloadNonce] = useState(0)

  const currentAccount =
    accounts.find((a) => a.id === selectedAccountId) ||
    accounts.find((a) => a.id === bestAccountId) ||
    accounts[0] ||
    null

  useEffect(() => {
    if (currentAccount) {
      onRecordOpen(currentAccount.id)
    }
  }, [currentAccount?.id])

  if (!currentAccount) {
    return (
      <div className="min-h-[80vh] flex items-center justify-center p-6" style={{ backgroundColor: 'var(--obsidian-bg)' }}>
        <div className="card-elevated-dark rounded-3xl p-8 max-w-md text-center space-y-4">
          <h1 className="text-xl font-extrabold text-white">Workspace Belum Siap</h1>
          <p className="text-sm" style={{ color: 'var(--ws-text-secondary)' }}>
            Tambahkan minimal satu profil akun Muse agar dapat membuka workspace terisolasi.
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

  const proxyUrl = `/proxy/${encodeURIComponent(currentAccount.id)}/?_r=${reloadNonce}`

  return (
    <div className="h-[calc(100vh-4rem)] lg:h-screen flex flex-col" style={{ backgroundColor: 'var(--obsidian-bg)', color: 'var(--ws-text-primary)' }}>
      {/* Obsidian Workspace Top Control Bar */}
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
              Switch ke Akun Terbaik
            </button>
          )}
        </div>

        <div className="flex items-center gap-2 flex-wrap">
          <button
            type="button"
            disabled={syncing || !currentAccount.has_cookies}
            onClick={() => onSyncAccount(currentAccount.id)}
            className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 border cursor-pointer min-h-[36px] disabled:opacity-50"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-primary)' }}
          >
            <RefreshCw className={`w-3.5 h-3.5 ${syncing ? 'animate-spin' : ''}`} />
            Sync
          </button>

          <button
            type="button"
            onClick={() => onEditAccount(currentAccount)}
            className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-primary)' }}
          >
            <KeyRound className="w-3.5 h-3.5" />
            Update Cookie
          </button>

          <a
            href={currentAccount.target_url || 'https://muse.ai'}
            target="_blank"
            rel="noopener noreferrer"
            className="px-3 py-1.5 rounded-xl text-xs font-bold flex items-center gap-1.5 border cursor-pointer min-h-[36px]"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--mint-primary)' }}
          >
            Buka Direct muse.ai
            <ExternalLink className="w-3.5 h-3.5" />
          </a>

          <button
            type="button"
            onClick={() => setShowHelp((p) => !p)}
            aria-label="Info mode proxy & fallback"
            className="w-9 h-9 rounded-xl flex items-center justify-center border cursor-pointer"
            style={{ backgroundColor: '#1a221d', borderColor: 'var(--ws-border)', color: 'var(--ws-text-secondary)' }}
          >
            <HelpCircle className="w-4 h-4" />
          </button>
        </div>
      </header>

      {showHelp && (
        <div
          className="px-4 py-2.5 text-xs flex items-center justify-between gap-3 border-b"
          style={{ backgroundColor: '#111613', borderColor: 'var(--ws-border)', color: 'var(--ws-text-secondary)' }}
        >
          <div className="flex items-center gap-2">
            <ShieldAlert className="w-4 h-4 shrink-0" style={{ color: 'var(--mint-primary)' }} />
            <span>
              Workspace ini memakai cookie jar server terisolasi untuk <strong>{currentAccount.label}</strong>. Jika iframe tertahan proteksi Cloudflare/Meta, klik <strong>Buka Direct muse.ai</strong> atau perbarui cookie dari tab browser.
            </span>
          </div>
          <button
            type="button"
            onClick={() => setReloadNonce((n) => n + 1)}
            className="px-2.5 py-1 rounded-lg font-bold shrink-0 cursor-pointer"
            style={{ backgroundColor: '#1f2923', color: '#fff' }}
          >
            Muat Ulang Frame
          </button>
        </div>
      )}

      {/* Isolated Proxy Frame */}
      <div className="flex-1 relative bg-[#060A07]">
        <iframe
          key={proxyUrl}
          src={proxyUrl}
          title={`Workspace Muse — ${currentAccount.label}`}
          className="w-full h-full border-0"
          sandbox="allow-same-origin allow-scripts allow-forms allow-popups allow-downloads"
        />
      </div>
    </div>
  )
}

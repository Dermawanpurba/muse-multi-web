import {
  AlertTriangle,
  ArrowUpRight,
  Bell,
  CheckCircle2,
  Cpu,
  Edit3,
  KeyRound,
  RefreshCw,
  RotateCcw,
  ShieldAlert,
  Trash2,
} from 'lucide-react'
import { ACCENT_PRESETS, type AccountDTO } from '../types'
import { formatBytesId, formatDateId } from '../utils/format'

interface AccountCardProps {
  account: AccountDTO
  isBest: boolean
  syncing: boolean
  onOpenWorkspace: (id: string) => void
  onSync: (id: string) => void
  onEdit: (account: AccountDTO) => void
  onReset: (id: string) => void
  onDelete: (account: AccountDTO) => void
}

export function AccountCard({
  account,
  isBest,
  syncing,
  onOpenWorkspace,
  onSync,
  onEdit,
  onReset,
  onDelete,
}: AccountCardProps) {
  const preset = ACCENT_PRESETS[account.accent_id] || ACCENT_PRESETS.mint
  const weeklyUsed = account.usage_quota?.weekly_used_percent
  const addUsed = account.usage_quota?.additional_used_percent
  const weeklyCritical = (weeklyUsed ?? 0) >= 90

  const isReady = account.has_profile || account.has_cookies

  return (
    <article
      className="card-elevated card-elevated-interactive rounded-3xl overflow-hidden flex flex-col justify-between"
      aria-label={`Profil ${account.label}`}
    >
      {/* Accent Stripe */}
      <div className="h-2 w-full" style={{ backgroundColor: preset.color }} />

      <div className="p-5 flex-1 flex flex-col gap-4">
        {/* Header */}
        <div className="flex items-start justify-between gap-2">
          <div className="min-w-0">
            <div className="flex items-center gap-2 flex-wrap">
              <h3 className="text-base font-extrabold truncate" style={{ color: 'var(--ink)' }}>
                {account.label}
              </h3>
              {isBest && (
                <span
                  className="px-2.5 py-0.5 rounded-full text-[11px] font-bold"
                  style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}
                >
                  Terbaik
                </span>
              )}
            </div>
            <p className="text-xs font-medium mt-0.5 truncate" style={{ color: 'var(--text-muted)' }}>
              {account.detected_name || (isReady ? 'Profil terisolasi siap' : 'Belum login di Workspace')}
            </p>
          </div>

          {account.session_expired ? (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-bold flex items-center gap-1 shrink-0"
              style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}
            >
              <ShieldAlert className="w-3 h-3" />
              Expired 401
            </span>
          ) : account.is_warm ? (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-bold flex items-center gap-1 shrink-0"
              style={{ backgroundColor: '#132B1E', color: '#7BF1A8' }}
            >
              <CheckCircle2 className="w-3 h-3" />
              Warm di RAM
            </span>
          ) : isReady ? (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-bold flex items-center gap-1 shrink-0"
              style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}
            >
              <CheckCircle2 className="w-3 h-3" />
              Aktif
            </span>
          ) : (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-bold shrink-0"
              style={{ backgroundColor: 'var(--yellow-bg)', color: 'var(--yellow-ink)' }}
            >
              Baru
            </span>
          )}
        </div>

        {/* Quota Bars */}
        <div className="space-y-3">
          <div>
            <div className="flex items-center justify-between text-xs mb-1">
              <span className="font-bold" style={{ color: 'var(--text-secondary)' }}>
                Kuota Mingguan {account.usage_quota?.plan_name ? `(${account.usage_quota.plan_name})` : ''}
              </span>
              <span
                className="font-mono-num font-bold"
                style={{ color: weeklyCritical ? 'var(--danger-ink)' : 'var(--ink)' }}
              >
                {weeklyUsed !== null && weeklyUsed !== undefined ? `${weeklyUsed}% terpakai` : 'Belum disinkron'}
              </span>
            </div>
            <div className="h-2.5 rounded-full overflow-hidden" style={{ backgroundColor: 'var(--surface-sand)' }}>
              <div
                className="h-full rounded-full transition-all duration-300"
                style={{
                  width: `${weeklyUsed ?? 0}%`,
                  backgroundColor: weeklyCritical ? 'var(--danger)' : preset.color,
                }}
              />
            </div>
            {account.usage_quota?.weekly_reset_text && (
              <p className="text-[11px] mt-1 font-medium" style={{ color: 'var(--text-muted)' }}>
                Reset: {account.usage_quota.weekly_reset_text} · Sisa <span className="font-mono-num font-bold">{account.remaining_weekly_percent}%</span>
              </p>
            )}
          </div>

          {account.usage_quota && (addUsed !== null && addUsed !== undefined || account.usage_quota.additional_left_text) && (
            <div>
              <div className="flex items-center justify-between text-xs mb-1">
                <span className="font-bold" style={{ color: 'var(--text-secondary)' }}>
                  Additional Tokens {account.usage_quota.additional_permanent ? '(Permanen)' : ''}
                </span>
                <span className="font-mono-num font-bold" style={{ color: 'var(--ink)' }}>
                  {account.usage_quota.additional_left_text || `${addUsed ?? 0}% terpakai`}
                </span>
              </div>
              <div className="h-2 rounded-full overflow-hidden" style={{ backgroundColor: 'var(--surface-sand)' }}>
                <div
                  className="h-full rounded-full"
                  style={{
                    width: `${addUsed ?? 0}%`,
                    backgroundColor: '#4F49C4',
                  }}
                />
              </div>
            </div>
          )}
        </div>

        {/* Status Pills */}
        <div className="flex flex-wrap gap-1.5">
          <span
            className="px-2.5 py-1 rounded-full text-[11px] font-semibold flex items-center gap-1"
            style={{ backgroundColor: 'var(--surface-sand)', color: 'var(--text-secondary)' }}
          >
            <KeyRound className="w-3 h-3" />
            {account.has_profile
              ? `Profil Chromium (${formatBytesId(account.profile_size_bytes)})`
              : account.has_cookies
                ? `${account.cookie_count} Cookie Vault`
                : 'Belum Login'}
          </span>
          {account.vm_state && (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-semibold flex items-center gap-1"
              style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}
            >
              <Cpu className="w-3 h-3" />
              VM: {account.vm_state}
            </span>
          )}
          {(account.unread_count > 0 || account.pending_approvals_count > 0) && (
            <span
              className="px-2.5 py-1 rounded-full text-[11px] font-semibold flex items-center gap-1"
              style={{ backgroundColor: 'var(--orange-bg)', color: 'var(--orange-ink)' }}
            >
              <Bell className="w-3 h-3" />
              {account.unread_count} pesan · {account.pending_approvals_count} approval
            </span>
          )}
        </div>

        {account.sync_error && (
          <div
            className="rounded-xl px-3 py-2 text-xs font-medium flex items-start gap-2"
            style={{ backgroundColor: 'var(--yellow-bg)', color: 'var(--yellow-ink)' }}
          >
            <AlertTriangle className="w-3.5 h-3.5 shrink-0 mt-0.5" />
            <span>{account.sync_error}</span>
          </div>
        )}

        <div className="text-[11px] font-medium pt-1 border-t" style={{ borderColor: '#e2e8f0', color: 'var(--text-muted)' }}>
          Sync terakhir: <span className="font-mono-num">{formatDateId(account.last_synced_at)}</span>
        </div>
      </div>

      {/* Actions */}
      <div className="px-5 pb-5 pt-1 flex items-center gap-2">
        <button
          type="button"
          onClick={() => onOpenWorkspace(account.id)}
          className="btn-primary flex-1 py-2.5 px-3 text-xs flex items-center justify-center gap-1.5 min-h-[40px]"
        >
          Buka Workspace
          <ArrowUpRight className="w-3.5 h-3.5" />
        </button>
        <button
          type="button"
          onClick={() => onSync(account.id)}
          disabled={syncing || !isReady}
          aria-label={`Sinkronkan ${account.label}`}
          title="Sync Kuota & VM"
          className="btn-secondary w-10 h-10 flex items-center justify-center"
        >
          <RefreshCw className={`w-4 h-4 ${syncing ? 'animate-spin' : ''}`} />
        </button>
        <button
          type="button"
          onClick={() => onEdit(account)}
          aria-label={`Edit atau update cookie ${account.label}`}
          title="Edit / Update Cookie"
          className="btn-secondary w-10 h-10 flex items-center justify-center"
        >
          <Edit3 className="w-4 h-4" />
        </button>
        <button
          type="button"
          onClick={() => onReset(account.id)}
          aria-label={`Reset sesi ${account.label}`}
          title="Reset Sesi"
          className="btn-secondary w-10 h-10 flex items-center justify-center"
        >
          <RotateCcw className="w-4 h-4" />
        </button>
        <button
          type="button"
          onClick={() => onDelete(account)}
          aria-label={`Hapus ${account.label}`}
          title="Hapus Akun"
          className="w-10 h-10 rounded-xl flex items-center justify-center cursor-pointer border"
          style={{ backgroundColor: 'var(--pink-bg)', borderColor: '#f5b7c2', color: 'var(--danger-ink)' }}
        >
          <Trash2 className="w-4 h-4" />
        </button>
      </div>
    </article>
  )
}

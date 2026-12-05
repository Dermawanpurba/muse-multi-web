import { useMemo, useState } from 'react'
import { Skeleton } from 'boneyard-js/react'
import { ArrowUpRight, Layers, Plus, RefreshCw, ShieldAlert, Sparkles, Zap } from 'lucide-react'
import { useSkeletonAnimate } from '../bones/registry'
import { AccountCard } from '../components/AccountCard'
import type { AccountDTO, CombinedPoolSummary } from '../types'

interface AccountsPageProps {
  accounts: AccountDTO[]
  pool: CombinedPoolSummary | null
  loading: boolean
  syncingIds: Record<string, boolean>
  syncingAll: boolean
  onAddClick: () => void
  onEditClick: (account: AccountDTO) => void
  onOpenWorkspace: (id: string) => void
  onSyncAccount: (id: string) => void
  onSyncAll: () => void
  onResetSession: (id: string) => void
  onDeleteAccount: (account: AccountDTO) => void
}

type FilterType = 'all' | 'active' | 'expired' | 'new'
type SortType = 'quota' | 'recent' | 'name'

export function AccountsPage({
  accounts,
  pool,
  loading,
  syncingIds,
  syncingAll,
  onAddClick,
  onEditClick,
  onOpenWorkspace,
  onSyncAccount,
  onSyncAll,
  onResetSession,
  onDeleteAccount,
}: AccountsPageProps) {
  const [filter, setFilter] = useState<FilterType>('all')
  const [sortBy, setSortBy] = useState<SortType>('quota')
  const skeletonAnim = useSkeletonAnimate()

  const filtered = useMemo(() => {
    const list = accounts.filter((a) => {
      const ready = a.has_profile || a.has_cookies
      if (filter === 'active') return ready && !a.session_expired
      if (filter === 'expired') return a.session_expired
      if (filter === 'new') return !ready
      return true
    })
    return [...list].sort((a, b) => {
      if (sortBy === 'quota') return b.health_score - a.health_score
      if (sortBy === 'recent') return b.last_opened_at - a.last_opened_at
      return a.label.localeCompare(b.label, 'id')
    })
  }, [accounts, filter, sortBy])

  const combinedCapacityPct =
    pool && pool.max_weekly_capacity_percent > 0
      ? Math.round((pool.total_remaining_weekly_percent / pool.max_weekly_capacity_percent) * 100)
      : 0

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 py-6 space-y-6">
      {/* Page Title */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-2xl sm:text-3xl font-extrabold tracking-tight" style={{ color: 'var(--ink)' }}>
            Pool Akun Muse
          </h1>
          <p className="text-sm font-medium mt-1" style={{ color: 'var(--text-secondary)' }}>
            Gabungkan kapasitas kuota mingguan &amp; pantau kesehatan semua akun Muse dalam satu hub.
          </p>
        </div>
        <div className="flex flex-wrap items-center gap-2.5">
          <button
            type="button"
            onClick={onSyncAll}
            disabled={syncingAll || accounts.length === 0}
            className="btn-secondary px-4 py-2.5 text-sm flex items-center gap-2 min-h-[42px]"
          >
            <RefreshCw className={`w-4 h-4 ${syncingAll ? 'animate-spin' : ''}`} />
            {syncingAll ? 'Menyinkronkan...' : 'Sync Semua'}
          </button>
          <button
            type="button"
            onClick={onAddClick}
            className="btn-primary px-4 py-2.5 text-sm flex items-center gap-2 min-h-[42px]"
          >
            <Plus className="w-4 h-4" />
            Tambah Akun
          </button>
        </div>
      </div>

      {/* Combined Quota Hero Card */}
      <Skeleton name="pool-hero" loading={loading} animate={skeletonAnim}>
        <section className="card-elevated rounded-3xl p-6 sm:p-7">
          <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-center">
            <div className="lg:col-span-8 space-y-4">
              <div className="flex items-center gap-2 flex-wrap">
                <span
                  className="px-3 py-1 rounded-full text-xs font-bold flex items-center gap-1.5"
                  style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}
                >
                  <Sparkles className="w-3.5 h-3.5" />
                  Smart Pool Gabungan
                </span>
                {pool && pool.expired_accounts > 0 && (
                  <span
                    className="px-3 py-1 rounded-full text-xs font-bold flex items-center gap-1.5"
                    style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}
                  >
                    <ShieldAlert className="w-3.5 h-3.5" />
                    {pool.expired_accounts} Sesi Kedaluwarsa (401)
                  </span>
                )}
              </div>

              <div>
                <div className="flex items-baseline gap-3 flex-wrap">
                  <span className="text-4xl font-extrabold font-mono-num tracking-tight" style={{ color: 'var(--ink)' }}>
                    {pool ? `${pool.total_remaining_weekly_percent}%` : '0%'}
                  </span>
                  <span className="text-sm font-semibold" style={{ color: 'var(--text-secondary)' }}>
                    total sisa kapasitas mingguan dari{' '}
                    <span className="font-mono-num font-bold">{pool?.max_weekly_capacity_percent ?? 0}%</span> ({pool?.healthy_accounts ?? 0} akun aktif)
                  </span>
                </div>
                <div className="h-3 rounded-full overflow-hidden mt-3" style={{ backgroundColor: 'var(--surface-sand)' }}>
                  <div
                    className="h-full rounded-full transition-all duration-300"
                    style={{ width: `${combinedCapacityPct}%`, backgroundColor: 'var(--teal)' }}
                  />
                </div>
              </div>

              <div className="grid grid-cols-2 sm:grid-cols-4 gap-3 pt-1">
                <div className="rounded-2xl p-3" style={{ backgroundColor: 'var(--surface-sand)' }}>
                  <div className="text-[11px] font-bold uppercase" style={{ color: 'var(--text-muted)' }}>Total Akun</div>
                  <div className="text-lg font-extrabold font-mono-num mt-0.5">{pool?.total_accounts ?? 0}</div>
                </div>
                <div className="rounded-2xl p-3" style={{ backgroundColor: 'var(--teal-bg)' }}>
                  <div className="text-[11px] font-bold uppercase" style={{ color: 'var(--teal-ink)' }}>Akun Sehat</div>
                  <div className="text-lg font-extrabold font-mono-num mt-0.5" style={{ color: 'var(--teal-ink)' }}>
                    {pool?.healthy_accounts ?? 0}
                  </div>
                </div>
                <div className="rounded-2xl p-3" style={{ backgroundColor: 'var(--lavender-bg)' }}>
                  <div className="text-[11px] font-bold uppercase" style={{ color: 'var(--lavender)' }}>Top-Up Aktif</div>
                  <div className="text-lg font-extrabold font-mono-num mt-0.5" style={{ color: 'var(--lavender)' }}>
                    {pool?.additional_active_count ?? 0}
                  </div>
                </div>
                <div className="rounded-2xl p-3" style={{ backgroundColor: 'var(--yellow-bg)' }}>
                  <div className="text-[11px] font-bold uppercase" style={{ color: 'var(--yellow-ink)' }}>VM Live</div>
                  <div className="text-lg font-extrabold font-mono-num mt-0.5" style={{ color: 'var(--yellow-ink)' }}>
                    {pool?.live_vm_count ?? 0}
                  </div>
                </div>
              </div>
            </div>

            <div className="lg:col-span-4 rounded-2xl p-5 border flex flex-col justify-between gap-4" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
              <div>
                <div className="text-xs font-bold uppercase tracking-wider flex items-center gap-1.5" style={{ color: 'var(--text-secondary)' }}>
                  <Zap className="w-3.5 h-3.5" style={{ color: 'var(--teal)' }} />
                  Rekomendasi Otomatis
                </div>
                {pool?.best_account_id ? (
                  <>
                    <div className="text-lg font-extrabold mt-1 truncate" style={{ color: 'var(--ink)' }}>
                      {pool.best_account_label}
                    </div>
                    <p className="text-xs font-medium mt-0.5" style={{ color: 'var(--text-secondary)' }}>
                      Sisa kuota mingguan <span className="font-mono-num font-bold">{pool.best_account_remaining_percent}%</span>
                    </p>
                  </>
                ) : (
                  <p className="text-xs font-medium mt-1.5" style={{ color: 'var(--text-muted)' }}>
                    Tambahkan minimal 1 akun ber-cookie aktif untuk mengaktifkan Smart Pool.
                  </p>
                )}
              </div>

              <button
                type="button"
                disabled={!pool?.best_account_id}
                onClick={() => pool?.best_account_id && onOpenWorkspace(pool.best_account_id)}
                className="btn-primary w-full py-3 px-4 text-sm flex items-center justify-center gap-2 min-h-[44px]"
              >
                Buka Akun Terbaik
                <ArrowUpRight className="w-4 h-4" />
              </button>
            </div>
          </div>
        </section>
      </Skeleton>

      {/* Filter & Sort Bar */}
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-3">
        <div className="flex flex-wrap gap-2" role="tablist" aria-label="Filter status akun">
          {([
            { id: 'all', label: `Semua (${accounts.length})` },
            { id: 'active', label: `Aktif (${pool?.healthy_accounts ?? 0})` },
            { id: 'expired', label: `Expired (${pool?.expired_accounts ?? 0})` },
            { id: 'new', label: `Baru (${pool?.new_accounts ?? 0})` },
          ] as const).map((tab) => (
            <button
              key={tab.id}
              type="button"
              role="tab"
              aria-selected={filter === tab.id}
              onClick={() => setFilter(tab.id)}
              className="px-3.5 py-2 rounded-full text-xs font-bold cursor-pointer border min-h-[38px]"
              style={
                filter === tab.id
                  ? { backgroundColor: 'var(--ink)', color: '#ffffff', borderColor: 'var(--ink)' }
                  : { backgroundColor: 'var(--surface-white)', color: 'var(--text-secondary)', borderColor: '#cbd5e1' }
              }
            >
              {tab.label}
            </button>
          ))}
        </div>

        <div className="flex items-center gap-2">
          <label htmlFor="sort-accounts" className="text-xs font-bold" style={{ color: 'var(--text-secondary)' }}>
            Urutkan:
          </label>
          <select
            id="sort-accounts"
            value={sortBy}
            onChange={(e) => setSortBy(e.target.value as SortType)}
            className="input-control py-2 px-3 w-auto text-xs font-semibold cursor-pointer"
          >
            <option value="quota">Kuota Tersisa Terbanyak</option>
            <option value="recent">Terakhir Dibuka</option>
            <option value="name">Nama Profil (A–Z)</option>
          </select>
        </div>
      </div>

      {/* Accounts Grid or Empty State */}
      {loading ? (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-5">
          {[1, 2, 3].map((k) => (
            <Skeleton key={k} name="account-card" loading={true} animate={skeletonAnim}>
              <div className="h-56" />
            </Skeleton>
          ))}
        </div>
      ) : filtered.length === 0 ? (
        <section className="card-elevated rounded-3xl p-10 text-center max-w-lg mx-auto">
          <div
            className="w-16 h-16 rounded-2xl mx-auto flex items-center justify-center mb-4"
            style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal)' }}
          >
            <Layers className="w-8 h-8" />
          </div>
          <h2 className="text-lg font-extrabold" style={{ color: 'var(--ink)' }}>
            {accounts.length === 0 ? 'Belum Ada Akun Muse Terhubung' : 'Tidak Ada Akun di Filter Ini'}
          </h2>
          <p className="text-sm font-medium mt-1.5 mb-5" style={{ color: 'var(--text-secondary)' }}>
            {accounts.length === 0
              ? 'Tambahkan akun Muse pertama kamu menggunakan Cookie Header atau JSON Export untuk mulai menggabungkan kuota.'
              : 'Coba ubah filter status di atas untuk melihat profil akun lainnya.'}
          </p>
          {accounts.length === 0 ? (
            <button type="button" onClick={onAddClick} className="btn-primary px-5 py-3 text-sm inline-flex items-center gap-2 min-h-[44px]">
              <Plus className="w-4 h-4" />
              Tambah Akun Pertama
            </button>
          ) : (
            <button type="button" onClick={() => setFilter('all')} className="btn-secondary px-5 py-2.5 text-sm min-h-[40px]">
              Tampilkan Semua Akun
            </button>
          )}
        </section>
      ) : (
        <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-5">
          {filtered.map((acc) => (
            <AccountCard
              key={acc.id}
              account={acc}
              isBest={pool?.best_account_id === acc.id}
              syncing={Boolean(syncingIds[acc.id])}
              onOpenWorkspace={onOpenWorkspace}
              onSync={onSyncAccount}
              onEdit={onEditClick}
              onReset={onResetSession}
              onDelete={onDeleteAccount}
            />
          ))}
        </div>
      )}
    </div>
  )
}

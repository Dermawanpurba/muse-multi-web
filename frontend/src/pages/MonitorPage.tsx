import { Skeleton } from 'boneyard-js/react'
import { Activity, Clock, Cpu, Database, Globe, RefreshCw, Server, ShieldAlert } from 'lucide-react'
import { useSkeletonAnimate } from '../bones/registry'
import type { AccountDTO, TelemetrySnapshot } from '../types'
import { formatBytesId, formatDateId } from '../utils/format'

interface MonitorPageProps {
  telemetry: TelemetrySnapshot | null
  accounts: AccountDTO[]
  loading: boolean
  probing: boolean
  onProbeNow: () => void
  onRefresh: () => void
}

export function MonitorPage({
  telemetry,
  accounts,
  loading,
  probing,
  onProbeNow,
  onRefresh,
}: MonitorPageProps) {
  const skeletonAnim = useSkeletonAnimate()
  const dailyActivity = telemetry?.daily_activity ?? []
  const recentLogs = telemetry?.recent_logs ?? []
  const maxDaily = Math.max(1, ...(dailyActivity.map((d) => d.count)))
  const scheduledAccounts = (accounts || []).filter((a) => a.scheduled_tasks && a.scheduled_tasks.length > 0)

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 py-6 space-y-6">
      <div className="flex flex-col sm:flex-row sm:items-center sm:justify-between gap-4">
        <div>
          <h1 className="text-2xl sm:text-3xl font-extrabold tracking-tight" style={{ color: 'var(--ink)' }}>
            Monitor &amp; Ops
          </h1>
          <p className="text-sm font-medium mt-1" style={{ color: 'var(--text-secondary)' }}>
            Telemetri runtime Go, status VM Muse Ops, latensi upstream, dan log sinkronisasi.
          </p>
        </div>
        <div className="flex items-center gap-2.5">
          <button
            type="button"
            onClick={onProbeNow}
            disabled={probing}
            className="btn-secondary px-4 py-2.5 text-sm flex items-center gap-2 min-h-[42px]"
          >
            <Globe className="w-4 h-4" />
            {probing ? 'Memeriksa...' : 'Probe muse.ai'}
          </button>
          <button
            type="button"
            onClick={onRefresh}
            className="btn-primary px-4 py-2.5 text-sm flex items-center gap-2 min-h-[42px]"
          >
            <RefreshCw className="w-4 h-4" />
            Muat Ulang
          </button>
        </div>
      </div>

      <Skeleton name="monitor-grid" loading={loading && !telemetry} animate={skeletonAnim}>
        {/* MUSE OPS Bento Card */}
        <section className="card-elevated rounded-3xl p-6 space-y-5">
          <div className="flex items-center justify-between flex-wrap gap-2">
            <div className="flex items-center gap-2.5">
              <div className="w-9 h-9 rounded-xl flex items-center justify-center" style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal)' }}>
                <Cpu className="w-5 h-5" />
              </div>
              <div>
                <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>MUSE OPS</h2>
                <p className="text-xs font-medium" style={{ color: 'var(--text-muted)' }}>
                  Ringkasan operasional lintas semua profil
                </p>
              </div>
            </div>
            <div className="text-xs font-semibold flex items-center gap-1.5 px-3 py-1.5 rounded-full" style={{ backgroundColor: 'var(--surface-sand)', color: 'var(--text-secondary)' }}>
              <Clock className="w-3.5 h-3.5" />
              Sync berikutnya:{' '}
              <span className="font-mono-num font-bold">
                {telemetry?.background_sync_enabled ? formatDateId(telemetry.next_sync_at_epoch_ms) : 'Nonaktif'}
              </span>
            </div>
          </div>

          <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
            <div className="rounded-2xl p-4" style={{ backgroundColor: 'var(--teal-bg)' }}>
              <div className="text-xs font-bold uppercase" style={{ color: 'var(--teal-ink)' }}>VM Live</div>
              <div className="text-2xl font-extrabold font-mono-num mt-1" style={{ color: 'var(--teal-ink)' }}>
                {telemetry?.pool_summary?.live_vm_count ?? 0}
              </div>
            </div>
            <div className="rounded-2xl p-4" style={{ backgroundColor: 'var(--surface-sand)' }}>
              <div className="text-xs font-bold uppercase" style={{ color: 'var(--text-secondary)' }}>Akun Aktif</div>
              <div className="text-2xl font-extrabold font-mono-num mt-1">
                {telemetry?.pool_summary?.healthy_accounts ?? 0}
              </div>
            </div>
            <div className="rounded-2xl p-4" style={{ backgroundColor: 'var(--pink-bg)' }}>
              <div className="text-xs font-bold uppercase" style={{ color: 'var(--danger-ink)' }}>Expired 401</div>
              <div className="text-2xl font-extrabold font-mono-num mt-1" style={{ color: 'var(--danger-ink)' }}>
                {telemetry?.pool_summary?.expired_accounts ?? 0}
              </div>
            </div>
            <div className="rounded-2xl p-4" style={{ backgroundColor: 'var(--orange-bg)' }}>
              <div className="text-xs font-bold uppercase" style={{ color: 'var(--orange-ink)' }}>Approvals</div>
              <div className="text-2xl font-extrabold font-mono-num mt-1" style={{ color: 'var(--orange-ink)' }}>
                {telemetry?.pool_summary?.total_pending_approvals ?? 0}
              </div>
            </div>
          </div>

          {scheduledAccounts.length > 0 && (
            <div className="pt-2 border-t space-y-2" style={{ borderColor: '#e2e8f0' }}>
              <div className="text-xs font-bold uppercase" style={{ color: 'var(--text-secondary)' }}>Scheduled Tasks</div>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2.5">
                {scheduledAccounts.map((acc) => (
                  <div key={acc.id} className="rounded-xl p-3 text-xs border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
                    <div className="font-bold mb-1">{acc.label}</div>
                    <ul className="list-disc pl-4 space-y-0.5" style={{ color: 'var(--text-secondary)' }}>
                      {acc.scheduled_tasks.map((task, idx) => (
                        <li key={idx}>{task}</li>
                      ))}
                    </ul>
                  </div>
                ))}
              </div>
            </div>
          )}
        </section>

        {/* Runtime & Probe Telemetry Grid */}
        <div className="grid grid-cols-1 md:grid-cols-3 gap-5">
          <section className="card-elevated rounded-3xl p-5 space-y-3">
            <div className="flex items-center gap-2 text-xs font-bold uppercase" style={{ color: 'var(--text-secondary)' }}>
              <Server className="w-4 h-4" style={{ color: 'var(--teal)' }} />
              Runtime Go &amp; Memori
            </div>
            <div className="text-2xl font-extrabold font-mono-num">
              {telemetry?.go_heap_alloc_mb ?? 0} MB
            </div>
            <p className="text-xs font-medium" style={{ color: 'var(--text-muted)' }}>
              Heap Sys: <span className="font-mono-num font-bold">{telemetry?.go_heap_sys_mb ?? 0} MB</span> · Goroutines:{' '}
              <span className="font-mono-num font-bold">{telemetry?.go_goroutines ?? 0}</span>
            </p>
          </section>

          <section className="card-elevated rounded-3xl p-5 space-y-3">
            <div className="flex items-center gap-2 text-xs font-bold uppercase" style={{ color: 'var(--text-secondary)' }}>
              <Database className="w-4 h-4" style={{ color: '#4F49C4' }} />
              Remote Browser &amp; Profil
            </div>
            <div className="text-2xl font-extrabold font-mono-num">
              {formatBytesId(telemetry?.browser_status?.total_profile_bytes ?? telemetry?.db_size_bytes ?? 0)}
            </div>
            <p className="text-xs font-medium" style={{ color: 'var(--text-muted)' }}>
              {telemetry?.browser_status?.active_account_label
                ? `Aktif di RAM: ${telemetry.browser_status.active_account_label}`
                : telemetry?.browser_status?.vnc_available
                  ? 'Browser tidur (hemat RAM)'
                  : 'Mode dev lokal (tanpa noVNC)'}
              {' · '}
              <span className="font-mono-num font-bold">{telemetry?.encrypted_accounts ?? 0}/{telemetry?.total_accounts ?? 0}</span> profil
            </p>
          </section>

          <section className="card-elevated rounded-3xl p-5 space-y-3">
            <div className="flex items-center gap-2 text-xs font-bold uppercase" style={{ color: 'var(--text-secondary)' }}>
              <Activity className="w-4 h-4" style={{ color: 'var(--teal)' }} />
              Probe https://muse.ai
            </div>
            <div className="flex items-center gap-2.5">
              <span
                className="px-2.5 py-1 rounded-full text-xs font-bold"
                style={
                  telemetry?.muse_probe?.online
                    ? { backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }
                    : { backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }
                }
              >
                {telemetry?.muse_probe?.online ? 'ONLINE' : 'OFFLINE'}
              </span>
              <span className="text-xl font-extrabold font-mono-num">
                {telemetry?.muse_probe?.latency_ms ?? 0} ms
              </span>
            </div>
            <p className="text-xs font-medium" style={{ color: 'var(--text-muted)' }}>
              HTTP <span className="font-mono-num font-bold">{telemetry?.muse_probe?.http_status || '-'}</span> · Dicek:{' '}
              {formatDateId(telemetry?.muse_probe?.checked_at ?? 0)}
            </p>
          </section>
        </div>

        {/* 7-Day Activity Chart */}
        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
            Aktivitas Buka Workspace (7 Hari Terakhir)
          </h2>
          <div className="grid grid-cols-7 gap-3 items-end h-36 pt-4">
            {dailyActivity.map((pt) => {
              const pct = Math.max(8, Math.round((pt.count / maxDaily) * 100))
              return (
                <div key={pt.day_key} className="flex flex-col items-center justify-end h-full gap-1.5">
                  <span className="text-xs font-mono-num font-bold" style={{ color: 'var(--text-secondary)' }}>
                    {pt.count}
                  </span>
                  <div className="w-full max-w-[40px] flex-1 flex items-end">
                    <div
                      className="w-full rounded-t-xl transition-all duration-300"
                      style={{
                        height: `${pt.count === 0 ? 10 : pct}%`,
                        backgroundColor: pt.count > 0 ? 'var(--teal)' : 'var(--surface-sand)',
                      }}
                    />
                  </div>
                  <span className="text-[11px] font-bold" style={{ color: 'var(--text-muted)' }}>
                    {pt.day_label}
                  </span>
                </div>
              )
            })}
          </div>
        </section>

        {/* Sync Logs Table */}
        <section className="table-container rounded-3xl overflow-hidden">
          <div className="px-6 py-4 border-b flex items-center justify-between" style={{ borderColor: '#e2e8f0' }}>
            <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
              Riwayat Sinkronisasi Terbaru
            </h2>
            <span className="text-xs font-mono-num font-semibold" style={{ color: 'var(--text-muted)' }}>
              {recentLogs.length} entri
            </span>
          </div>

          {!telemetry || recentLogs.length === 0 ? (
            <div className="p-8 text-center text-sm font-medium flex flex-col items-center gap-2" style={{ color: 'var(--text-muted)' }}>
              <ShieldAlert className="w-6 h-6" />
              Belum ada riwayat sinkronisasi. Klik Sync pada kartu akun untuk memulai.
            </div>
          ) : (
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-sm">
                <thead>
                  <tr className="border-b text-xs uppercase tracking-wider" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1', color: 'var(--text-secondary)' }}>
                    <th className="py-3 px-4 font-bold">Profil</th>
                    <th className="py-3 px-4 font-bold">Status</th>
                    <th className="py-3 px-4 font-bold">HTTP</th>
                    <th className="py-3 px-4 font-bold">Latensi</th>
                    <th className="py-3 px-4 font-bold">Pesan</th>
                    <th className="py-3 px-4 font-bold">Waktu</th>
                  </tr>
                </thead>
                <tbody>
                  {recentLogs.map((log) => (
                    <tr key={log.id} className="border-b last:border-b-0 hover:bg-[#faf4df]/45" style={{ borderColor: '#e2e8f0' }}>
                      <td className="py-3 px-4 font-bold">{log.account_label}</td>
                      <td className="py-3 px-4">
                        <span
                          className="px-2.5 py-0.5 rounded-full text-[11px] font-bold"
                          style={
                            log.status === 'OK'
                              ? { backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }
                              : log.status === 'EXPIRED'
                                ? { backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }
                                : { backgroundColor: 'var(--yellow-bg)', color: 'var(--yellow-ink)' }
                          }
                        >
                          {log.status}
                        </span>
                      </td>
                      <td className="py-3 px-4 font-mono-num">{log.http_status || '-'}</td>
                      <td className="py-3 px-4 font-mono-num">{log.latency_ms} ms</td>
                      <td className="py-3 px-4 text-xs" style={{ color: 'var(--text-secondary)' }}>{log.message}</td>
                      <td className="py-3 px-4 text-xs font-mono-num whitespace-nowrap" style={{ color: 'var(--text-muted)' }}>
                        {formatDateId(log.created_at)}
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          )}
        </section>
      </Skeleton>
    </div>
  )
}

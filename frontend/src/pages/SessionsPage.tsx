import { useState } from 'react'
import { CheckCircle2, ChevronDown, ChevronUp, KeyRound, Lock, RefreshCw, RotateCcw, ShieldCheck } from 'lucide-react'
import { api } from '../api'
import type { AccountDTO, AppSettings } from '../types'
import { formatDateId } from '../utils/format'

interface SessionsPageProps {
  accounts: AccountDTO[]
  settings: AppSettings
  syncingIds: Record<string, boolean>
  onSyncAccount: (id: string) => void
  onEditAccount: (account: AccountDTO) => void
  onResetSession: (id: string) => void
  onSettingsUpdated: (next: AppSettings) => void
}

export function SessionsPage({
  accounts,
  settings,
  syncingIds,
  onSyncAccount,
  onEditAccount,
  onResetSession,
  onSettingsUpdated,
}: SessionsPageProps) {
  const [intervalSec, setIntervalSec] = useState(settings.sync_interval_seconds)
  const [bgEnabled, setBgEnabled] = useState(settings.background_sync_enabled)
  const [savingSettings, setSavingSettings] = useState(false)
  const [settingsMsg, setSettingsMsg] = useState('')

  const [currentPassword, setCurrentPassword] = useState('')
  const [newPassword, setNewPassword] = useState('')
  const [confirmPassword, setConfirmPassword] = useState('')
  const [pwMsg, setPwMsg] = useState('')
  const [pwError, setPwError] = useState('')
  const [savingPw, setSavingPw] = useState(false)

  const [guideOpen, setGuideOpen] = useState(false)

  const handleSaveSettings = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingSettings(true)
    setSettingsMsg('')
    try {
      const updated = await api.updateSettings({
        sync_interval_seconds: Math.max(60, Math.min(3600, Number(intervalSec) || 300)),
        background_sync_enabled: bgEnabled,
      })
      onSettingsUpdated(updated)
      setIntervalSec(updated.sync_interval_seconds)
      setBgEnabled(updated.background_sync_enabled)
      setSettingsMsg('Pengaturan background sync berhasil disimpan.')
    } catch (err) {
      setSettingsMsg(err instanceof Error ? err.message : 'Gagal menyimpan pengaturan.')
    } finally {
      setSavingSettings(false)
    }
  }

  const handleChangePassword = async (e: React.FormEvent) => {
    e.preventDefault()
    setPwMsg('')
    setPwError('')
    if (newPassword.length < 8) {
      setPwError('Password baru minimal 8 karakter.')
      return
    }
    if (newPassword !== confirmPassword) {
      setPwError('Konfirmasi password tidak cocok.')
      return
    }
    setSavingPw(true)
    try {
      await api.changePassword(currentPassword, newPassword)
      setCurrentPassword('')
      setNewPassword('')
      setConfirmPassword('')
      setPwMsg('Password berhasil diubah dan sesi lama di perangkat lain dicabut.')
    } catch (err) {
      setPwError(err instanceof Error ? err.message : 'Gagal mengubah password.')
    } finally {
      setSavingPw(false)
    }
  }

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 py-6 space-y-6">
      <div>
        <h1 className="text-2xl sm:text-3xl font-extrabold tracking-tight" style={{ color: 'var(--ink)' }}>
          Sesi &amp; Pengaturan Vault
        </h1>
        <p className="text-sm font-medium mt-1" style={{ color: 'var(--text-secondary)' }}>
          Kelola penyimpanan cookie terenkripsi AES-256-GCM, jadwal background sync, dan keamanan akun pemilik.
        </p>
      </div>

      {/* Cookie Vault Table */}
      <section className="table-container rounded-3xl overflow-hidden">
        <div className="px-6 py-4 border-b flex items-center justify-between flex-wrap gap-2" style={{ borderColor: '#e2e8f0' }}>
          <div className="flex items-center gap-2">
            <ShieldCheck className="w-5 h-5" style={{ color: 'var(--teal)' }} />
            <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
              Status Vault Cookie Terenkripsi
            </h2>
          </div>
          <span className="text-xs font-semibold px-3 py-1 rounded-full" style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}>
            Nilai cookie mentah tidak pernah dikirim ke browser
          </span>
        </div>

        {accounts.length === 0 ? (
          <div className="p-8 text-center text-sm font-medium" style={{ color: 'var(--text-muted)' }}>
            Belum ada profil akun tersimpan di Vault.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-sm">
              <thead>
                <tr className="border-b text-xs uppercase tracking-wider" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1', color: 'var(--text-secondary)' }}>
                  <th className="py-3 px-4 font-bold">Profil</th>
                  <th className="py-3 px-4 font-bold">Cookie Vault</th>
                  <th className="py-3 px-4 font-bold">Nama Cookie (Masked)</th>
                  <th className="py-3 px-4 font-bold">Sync Terakhir</th>
                  <th className="py-3 px-4 font-bold text-right">Aksi</th>
                </tr>
              </thead>
              <tbody>
                {accounts.map((acc) => (
                  <tr key={acc.id} className="border-b last:border-b-0 hover:bg-[#faf4df]/45" style={{ borderColor: '#e2e8f0' }}>
                    <td className="py-3 px-4">
                      <div className="font-bold">{acc.label}</div>
                      <div className="text-xs" style={{ color: 'var(--text-muted)' }}>
                        {acc.session_expired ? 'Expired 401' : acc.has_cookies ? 'Aktif' : 'Kosong'}
                      </div>
                    </td>
                    <td className="py-3 px-4 font-mono-num text-xs">
                      {acc.has_cookies ? `${acc.cookie_count} item (AES-256-GCM)` : '0 item'}
                    </td>
                    <td className="py-3 px-4 font-mono-num text-xs max-w-xs truncate" style={{ color: 'var(--text-secondary)' }}>
                      {acc.cookie_names.length > 0 ? acc.cookie_names.join(', ') : '—'}
                    </td>
                    <td className="py-3 px-4 font-mono-num text-xs" style={{ color: 'var(--text-muted)' }}>
                      {formatDateId(acc.last_synced_at)}
                    </td>
                    <td className="py-3 px-4">
                      <div className="flex items-center justify-end gap-1.5">
                        <button
                          type="button"
                          disabled={!acc.has_cookies || Boolean(syncingIds[acc.id])}
                          onClick={() => onSyncAccount(acc.id)}
                          className="btn-secondary px-2.5 py-1.5 text-xs flex items-center gap-1 min-h-[34px]"
                        >
                          <RefreshCw className={`w-3.5 h-3.5 ${syncingIds[acc.id] ? 'animate-spin' : ''}`} />
                          Tes
                        </button>
                        <button
                          type="button"
                          onClick={() => onEditAccount(acc)}
                          className="btn-secondary px-2.5 py-1.5 text-xs flex items-center gap-1 min-h-[34px]"
                        >
                          <KeyRound className="w-3.5 h-3.5" />
                          Update
                        </button>
                        <button
                          type="button"
                          onClick={() => onResetSession(acc.id)}
                          className="btn-secondary px-2.5 py-1.5 text-xs flex items-center gap-1 min-h-[34px]"
                        >
                          <RotateCcw className="w-3.5 h-3.5" />
                          Reset
                        </button>
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>

      {/* Settings & Security Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
            Pengaturan Background Sync
          </h2>
          <form onSubmit={handleSaveSettings} className="space-y-4">
            <label className="flex items-center gap-2.5 text-sm font-semibold cursor-pointer">
              <input
                type="checkbox"
                checked={bgEnabled}
                onChange={(e) => setBgEnabled(e.target.checked)}
                className="w-4 h-4 accent-[#2A7566] cursor-pointer"
              />
              Aktifkan sinkronisasi kuota berkala otomatis
            </label>

            <div>
              <label htmlFor="sync-interval" className="block text-xs font-bold uppercase tracking-wider mb-1.5" style={{ color: 'var(--text-secondary)' }}>
                Interval Sync (detik, 60 – 3600)
              </label>
              <input
                id="sync-interval"
                type="number"
                min={60}
                max={3600}
                value={intervalSec}
                onChange={(e) => setIntervalSec(Number(e.target.value))}
                className="input-control font-mono-num"
              />
              <p className="text-xs mt-1" style={{ color: 'var(--text-muted)' }}>
                Default 300 detik (5 menit) dengan jitter acak dan auto-pause jika akun 401/429.
              </p>
            </div>

            {settingsMsg && (
              <p className="text-xs font-semibold flex items-center gap-1.5" style={{ color: 'var(--teal-ink)' }}>
                <CheckCircle2 className="w-4 h-4" />
                {settingsMsg}
              </p>
            )}

            <button type="submit" disabled={savingSettings} className="btn-primary px-4 py-2.5 text-sm min-h-[42px]">
              {savingSettings ? 'Menyimpan...' : 'Simpan Pengaturan'}
            </button>
          </form>
        </section>

        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <div className="flex items-center gap-2">
            <Lock className="w-4 h-4" style={{ color: 'var(--teal)' }} />
            <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
              Ganti Password Pemilik Hub
            </h2>
          </div>
          <form onSubmit={handleChangePassword} className="space-y-3">
            <div>
              <label htmlFor="pw-curr" className="block text-xs font-bold uppercase mb-1" style={{ color: 'var(--text-secondary)' }}>
                Password Saat Ini
              </label>
              <input
                id="pw-curr"
                type="password"
                required
                value={currentPassword}
                onChange={(e) => setCurrentPassword(e.target.value)}
                className="input-control"
              />
            </div>
            <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
              <div>
                <label htmlFor="pw-new" className="block text-xs font-bold uppercase mb-1" style={{ color: 'var(--text-secondary)' }}>
                  Password Baru
                </label>
                <input
                  id="pw-new"
                  type="password"
                  required
                  minLength={8}
                  value={newPassword}
                  onChange={(e) => setNewPassword(e.target.value)}
                  className="input-control"
                />
              </div>
              <div>
                <label htmlFor="pw-confirm" className="block text-xs font-bold uppercase mb-1" style={{ color: 'var(--text-secondary)' }}>
                  Konfirmasi Password
                </label>
                <input
                  id="pw-confirm"
                  type="password"
                  required
                  minLength={8}
                  value={confirmPassword}
                  onChange={(e) => setConfirmPassword(e.target.value)}
                  className="input-control"
                />
              </div>
            </div>

            {pwError && (
              <p className="text-xs font-semibold" style={{ color: 'var(--danger-ink)' }}>{pwError}</p>
            )}
            {pwMsg && (
              <p className="text-xs font-semibold" style={{ color: 'var(--teal-ink)' }}>{pwMsg}</p>
            )}

            <button type="submit" disabled={savingPw} className="btn-secondary px-4 py-2.5 text-sm min-h-[42px]">
              {savingPw ? 'Memproses...' : 'Perbarui Password'}
            </button>
          </form>
        </section>
      </div>

      {/* Cookie Export Guide */}
      <section className="card-elevated rounded-3xl overflow-hidden">
        <button
          type="button"
          onClick={() => setGuideOpen((o) => !o)}
          className="w-full px-6 py-4 flex items-center justify-between text-left cursor-pointer"
        >
          <span className="text-sm font-extrabold" style={{ color: 'var(--ink)' }}>
            Panduan Singkat: Cara Mengambil Cookie muse.ai dari Browser
          </span>
          {guideOpen ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
        </button>
        {guideOpen && (
          <div className="px-6 pb-5 pt-1 text-sm space-y-2 border-t" style={{ borderColor: '#e2e8f0', color: 'var(--text-secondary)' }}>
            <ol className="list-decimal pl-5 space-y-1.5">
              <li>Buka <code className="font-mono-num">https://muse.ai</code> di browser (gunakan profil browser berbeda untuk tiap akun Muse).</li>
              <li>Login hingga masuk ke dashboard chat Muse.</li>
              <li>
                Untuk <strong>JSON Export</strong>: pakai ekstensi <em>Cookie-Editor</em> → klik <strong>Export → JSON</strong>, lalu tempel di tab <em>JSON Export</em>.
              </li>
              <li>
                Untuk <strong>Cookie Header</strong>: buka DevTools (<code className="font-mono-num">F12</code>) → tab <strong>Network</strong> → klik request ke <code className="font-mono-num">muse.ai</code> → salin nilai header <code className="font-mono-num">cookie:</code>.
              </li>
            </ol>
          </div>
        )}
      </section>
    </div>
  )
}

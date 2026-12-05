import { useEffect, useState } from 'react'
import { Cookie, Globe, KeyRound, Palette, ShieldCheck, X } from 'lucide-react'
import { ACCENT_PRESETS, type AccentId, type AccountDTO } from '../types'

interface AccountModalProps {
  open: boolean
  editingAccount: AccountDTO | null
  onClose: () => void
  onSave: (payload: {
    id?: string
    label: string
    accent_id: AccentId
    target_url: string
    raw_cookies: string
    test_on_save: boolean
    open_after_save?: boolean
  }) => Promise<void>
}

type CookieTab = 'header' | 'json' | 'proxy'

export function AccountModal({ open, editingAccount, onClose, onSave }: AccountModalProps) {
  const [label, setLabel] = useState('')
  const [accentId, setAccentId] = useState<AccentId>('mint')
  const [targetUrl, setTargetUrl] = useState('https://muse.ai')
  const [cookieTab, setCookieTab] = useState<CookieTab>('header')
  const [rawCookies, setRawCookies] = useState('')
  const [testOnSave, setTestOnSave] = useState(true)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    if (editingAccount) {
      setLabel(editingAccount.label)
      setAccentId(editingAccount.accent_id || 'mint')
      setTargetUrl(editingAccount.target_url || 'https://muse.ai')
      setRawCookies('')
      setCookieTab('header')
      setTestOnSave(true)
    } else {
      setLabel('')
      setAccentId('mint')
      setTargetUrl('https://muse.ai')
      setRawCookies('')
      setCookieTab('header')
      setTestOnSave(true)
    }
    setError('')
  }, [open, editingAccount])

  if (!open) return null

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    const trimmedLabel = label.trim()
    if (!trimmedLabel) {
      setError('Nama profil wajib diisi.')
      return
    }
    setSaving(true)
    try {
      await onSave({
        id: editingAccount?.id,
        label: trimmedLabel,
        accent_id: accentId,
        target_url: targetUrl.trim() || 'https://muse.ai',
        raw_cookies: cookieTab === 'proxy' ? '' : rawCookies.trim(),
        test_on_save: cookieTab !== 'proxy' && testOnSave && rawCookies.trim().length > 0,
        open_after_save: cookieTab === 'proxy',
      })
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : 'Gagal menyimpan profil.')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div
      className="fixed inset-0 z-50 flex items-center justify-center p-4 bg-black/55"
      role="dialog"
      aria-modal="true"
      aria-labelledby="account-modal-title"
    >
      <div className="w-full max-w-xl card-elevated rounded-3xl p-6 max-h-[92vh] overflow-y-auto">
        <div className="flex items-center justify-between gap-3 mb-5">
          <div>
            <h2 id="account-modal-title" className="text-xl font-extrabold" style={{ color: 'var(--ink)' }}>
              {editingAccount ? `Perbarui Profil: ${editingAccount.label}` : 'Tambah Akun Muse Baru'}
            </h2>
            <p className="text-xs font-medium mt-0.5" style={{ color: 'var(--text-muted)' }}>
              Cookie dienkripsi AES-256-GCM dan terisolasi penuh di server vault.
            </p>
          </div>
          <button
            type="button"
            onClick={onClose}
            aria-label="Tutup modal"
            className="w-10 h-10 rounded-xl flex items-center justify-center cursor-pointer hover:bg-black/5"
            style={{ color: 'var(--text-secondary)' }}
          >
            <X className="w-5 h-5" />
          </button>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-4">
            <div>
              <label htmlFor="acc-label" className="block text-xs font-bold uppercase tracking-wider mb-1.5" style={{ color: 'var(--text-secondary)' }}>
                Nama Profil
              </label>
              <input
                id="acc-label"
                type="text"
                required
                maxLength={64}
                value={label}
                onChange={(e) => setLabel(e.target.value)}
                className="input-control"
                placeholder="Contoh: Muse Utama"
              />
            </div>

            <div>
              <label htmlFor="acc-url" className="block text-xs font-bold uppercase tracking-wider mb-1.5" style={{ color: 'var(--text-secondary)' }}>
                Target URL
              </label>
              <input
                id="acc-url"
                type="url"
                value={targetUrl}
                onChange={(e) => setTargetUrl(e.target.value)}
                className="input-control font-mono-num text-xs"
                placeholder="https://muse.ai"
              />
            </div>
          </div>

          <div>
            <div className="flex items-center gap-1.5 text-xs font-bold uppercase tracking-wider mb-2" style={{ color: 'var(--text-secondary)' }}>
              <Palette className="w-3.5 h-3.5" />
              Warna Aksen Kartu
            </div>
            <div className="flex flex-wrap gap-2">
              {(Object.keys(ACCENT_PRESETS) as AccentId[]).map((key) => {
                const preset = ACCENT_PRESETS[key]
                const selected = accentId === key
                return (
                  <button
                    key={key}
                    type="button"
                    onClick={() => setAccentId(key)}
                    className="px-3 py-1.5 rounded-full text-xs font-bold flex items-center gap-2 cursor-pointer border min-h-[36px]"
                    style={{
                      backgroundColor: selected ? preset.bg : '#ffffff',
                      borderColor: selected ? preset.color : '#cbd5e1',
                      color: selected ? preset.ink : 'var(--text-secondary)',
                    }}
                  >
                    <span className="w-3 h-3 rounded-full shrink-0" style={{ backgroundColor: preset.color }} />
                    {preset.label}
                  </button>
                )
              })}
            </div>
          </div>

          {/* Multi-Mode Session Input Tabs */}
          <div>
            <div className="text-xs font-bold uppercase tracking-wider mb-2" style={{ color: 'var(--text-secondary)' }}>
              Metode Koneksi Sesi muse.ai
            </div>
            <div className="grid grid-cols-3 gap-1.5 p-1 rounded-xl" style={{ backgroundColor: 'var(--surface-sand)' }}>
              <button
                type="button"
                onClick={() => setCookieTab('header')}
                className="py-2 px-2 rounded-lg text-xs font-bold flex items-center justify-center gap-1.5 cursor-pointer min-h-[38px]"
                style={
                  cookieTab === 'header'
                    ? { backgroundColor: '#ffffff', color: 'var(--ink)', boxShadow: '0 2px 4px rgba(0,0,0,0.08)' }
                    : { color: 'var(--text-secondary)' }
                }
              >
                <KeyRound className="w-3.5 h-3.5" />
                Cookie Header
              </button>
              <button
                type="button"
                onClick={() => setCookieTab('json')}
                className="py-2 px-2 rounded-lg text-xs font-bold flex items-center justify-center gap-1.5 cursor-pointer min-h-[38px]"
                style={
                  cookieTab === 'json'
                    ? { backgroundColor: '#ffffff', color: 'var(--ink)', boxShadow: '0 2px 4px rgba(0,0,0,0.08)' }
                    : { color: 'var(--text-secondary)' }
                }
              >
                <Cookie className="w-3.5 h-3.5" />
                JSON Export
              </button>
              <button
                type="button"
                onClick={() => setCookieTab('proxy')}
                className="py-2 px-2 rounded-lg text-xs font-bold flex items-center justify-center gap-1.5 cursor-pointer min-h-[38px]"
                style={
                  cookieTab === 'proxy'
                    ? { backgroundColor: '#ffffff', color: 'var(--ink)', boxShadow: '0 2px 4px rgba(0,0,0,0.08)' }
                    : { color: 'var(--text-secondary)' }
                }
              >
                <Globe className="w-3.5 h-3.5" />
                Proxy Login
              </button>
            </div>
          </div>

          {cookieTab !== 'proxy' ? (
            <div className="space-y-3">
              <textarea
                rows={4}
                value={rawCookies}
                onChange={(e) => setRawCookies(e.target.value)}
                className="input-control font-mono-num text-xs"
                placeholder={
                  cookieTab === 'header'
                    ? 'Tempel string cookie header: name1=value1; name2=value2\n(Kosongkan jika hanya mengubah nama/aksen)'
                    : 'Tempel array JSON dari Cookie-Editor / EditThisCookie:\n[{"name":"...","value":"...","domain":".muse.ai"}]'
                }
              />
              <label className="flex items-center gap-2.5 text-sm font-medium cursor-pointer select-none">
                <input
                  type="checkbox"
                  checked={testOnSave}
                  onChange={(e) => setTestOnSave(e.target.checked)}
                  className="w-4 h-4 rounded accent-[#2A7566] cursor-pointer"
                />
                <span>Uji koneksi `/api/session` &amp; sinkron kuota saat simpan</span>
              </label>
            </div>
          ) : (
            <div
              className="rounded-2xl p-4 text-xs leading-relaxed border space-y-1.5"
              style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1', color: 'var(--text-secondary)' }}
            >
              <div className="font-bold text-sm flex items-center gap-1.5" style={{ color: 'var(--ink)' }}>
                <ShieldCheck className="w-4 h-4" style={{ color: 'var(--teal)' }} />
                Mode Proxy Login (Opsional / Eksperimental)
              </div>
              <p>
                Profil akan dibuat dan langsung membuka Workspace Proxy ke <code className="font-mono-num">muse.ai</code>. Jika Cloudflare atau Meta memblokir form login via proxy, ambil cookie dari browser normal lalu tempel di tab Cookie Header / JSON Export.
              </p>
            </div>
          )}

          {error && (
            <div role="alert" className="rounded-xl p-3 text-sm font-medium" style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}>
              {error}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-end gap-2.5 pt-2">
            <button type="button" onClick={onClose} className="btn-secondary px-4 py-2.5 text-sm min-h-[40px]">
              Batal
            </button>
            <button type="submit" disabled={saving} className="btn-primary px-5 py-2.5 text-sm min-h-[40px]">
              {saving
                ? 'Menyimpan...'
                : cookieTab === 'proxy'
                  ? 'Buat & Buka Proxy'
                  : rawCookies.trim()
                    ? 'Uji & Simpan'
                    : 'Simpan Profil'}
            </button>
          </div>
        </form>
      </div>
    </div>
  )
}

import { useEffect, useState } from 'react'
import { ChevronDown, ChevronUp, Globe, KeyRound, Palette, Sparkles, X } from 'lucide-react'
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

export function AccountModal({ open, editingAccount, onClose, onSave }: AccountModalProps) {
  const [label, setLabel] = useState('')
  const [accentId, setAccentId] = useState<AccentId>('mint')
  const [targetUrl, setTargetUrl] = useState('https://muse.ai')
  const [showAdvancedCookie, setShowAdvancedCookie] = useState(false)
  const [rawCookies, setRawCookies] = useState('')
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')

  useEffect(() => {
    if (!open) return
    if (editingAccount) {
      setLabel(editingAccount.label)
      setAccentId(editingAccount.accent_id || 'mint')
      setTargetUrl(editingAccount.target_url || 'https://muse.ai')
      setRawCookies('')
      setShowAdvancedCookie(false)
    } else {
      setLabel('')
      setAccentId('mint')
      setTargetUrl('https://muse.ai')
      setRawCookies('')
      setShowAdvancedCookie(false)
    }
    setError('')
  }, [open, editingAccount])

  if (!open) return null

  const submitWithMode = async (openWorkspaceAfter: boolean) => {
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
        raw_cookies: rawCookies.trim(),
        test_on_save: rawCookies.trim().length > 0,
        open_after_save: openWorkspaceAfter,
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
      <div className="w-full max-w-lg card-elevated rounded-3xl p-6 max-h-[92vh] overflow-y-auto">
        <div className="flex items-center justify-between gap-3 mb-5">
          <div>
            <h2 id="account-modal-title" className="text-xl font-extrabold" style={{ color: 'var(--ink)' }}>
              {editingAccount ? `Edit Profil: ${editingAccount.label}` : 'Tambah Akun Muse Baru'}
            </h2>
            <p className="text-xs font-medium mt-0.5" style={{ color: 'var(--text-muted)' }}>
              Setiap profil mendapat browser Chromium terisolasi — login normal tanpa salin cookie.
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

        <form
          onSubmit={(e) => {
            e.preventDefault()
            submitWithMode(!editingAccount)
          }}
          className="space-y-4"
        >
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
                placeholder="Contoh: Muse Akun 1"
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

          {!editingAccount && (
            <div
              className="rounded-2xl p-4 text-xs leading-relaxed border space-y-1.5"
              style={{ backgroundColor: 'var(--teal-bg)', borderColor: '#b7dfd2', color: 'var(--teal-ink)' }}
            >
              <div className="font-bold text-sm flex items-center gap-1.5">
                <Globe className="w-4 h-4" />
                Login Langsung Seperti Android Muse Multi
              </div>
              <p>
                Klik <strong>Buat &amp; Login di Workspace</strong> di bawah untuk membuka browser Chromium khusus profil ini. Login ke <code className="font-mono-num">muse.ai</code> seperti biasa dan kuota mingguan otomatis terbaca.
              </p>
            </div>
          )}

          {/* Optional Legacy Cookie Import */}
          <div className="rounded-2xl border overflow-hidden" style={{ borderColor: '#cbd5e1' }}>
            <button
              type="button"
              onClick={() => setShowAdvancedCookie((p) => !p)}
              className="w-full px-4 py-2.5 flex items-center justify-between text-xs font-bold cursor-pointer"
              style={{ backgroundColor: 'var(--surface-sand)', color: 'var(--text-secondary)' }}
            >
              <span className="flex items-center gap-1.5">
                <KeyRound className="w-3.5 h-3.5" />
                Import Cookie Manual (Opsional / Lanjutan)
              </span>
              {showAdvancedCookie ? <ChevronUp className="w-4 h-4" /> : <ChevronDown className="w-4 h-4" />}
            </button>
            {showAdvancedCookie && (
              <div className="p-3 bg-white space-y-2">
                <textarea
                  rows={3}
                  value={rawCookies}
                  onChange={(e) => setRawCookies(e.target.value)}
                  className="input-control font-mono-num text-xs"
                  placeholder="Opsional: tempel Cookie Header atau JSON Export dari Cookie-Editor"
                />
              </div>
            )}
          </div>

          {error && (
            <div role="alert" className="rounded-xl p-3 text-sm font-medium" style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}>
              {error}
            </div>
          )}

          <div className="flex flex-wrap items-center justify-end gap-2.5 pt-2">
            <button type="button" onClick={onClose} className="btn-secondary px-4 py-2.5 text-sm min-h-[40px]">
              Batal
            </button>
            {editingAccount ? (
              <>
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => submitWithMode(false)}
                  className="btn-secondary px-4 py-2.5 text-sm min-h-[40px]"
                >
                  Simpan Perubahan
                </button>
                <button
                  type="button"
                  disabled={saving}
                  onClick={() => submitWithMode(true)}
                  className="btn-primary px-5 py-2.5 text-sm min-h-[40px] flex items-center gap-1.5"
                >
                  <Sparkles className="w-4 h-4" />
                  Simpan &amp; Buka Workspace
                </button>
              </>
            ) : (
              <button
                type="submit"
                disabled={saving}
                className="btn-primary px-5 py-2.5 text-sm min-h-[42px] flex items-center gap-1.5"
              >
                <Sparkles className="w-4 h-4" />
                {saving ? 'Menyiapkan Profil...' : 'Buat & Login di Workspace'}
              </button>
            )}
          </div>
        </form>
      </div>
    </div>
  )
}

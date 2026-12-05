import { useState } from 'react'
import { Eye, EyeOff, Lock, ShieldAlert, Sparkles, User } from 'lucide-react'
import { api, ApiError } from '../api'

interface LoginPageProps {
  onSuccess: (username: string) => void
}

export function LoginPage({ onSuccess }: LoginPageProps) {
  const [username, setUsername] = useState('admin')
  const [password, setPassword] = useState('')
  const [showPassword, setShowPassword] = useState(false)
  const [loading, setLoading] = useState(false)
  const [error, setError] = useState('')
  const [lockoutSec, setLockoutSec] = useState<number | null>(null)

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault()
    setError('')
    setLockoutSec(null)
    setLoading(true)
    try {
      const res = await api.login(username.trim(), password)
      if (res.authenticated) {
        onSuccess(res.username)
      }
    } catch (err) {
      if (err instanceof ApiError) {
        setError(err.message)
        if (err.status === 429 && err.retryAfterSeconds) {
          setLockoutSec(err.retryAfterSeconds)
        }
      } else {
        setError('Gagal terhubung ke server Muse Multi Web.')
      }
    } finally {
      setLoading(false)
    }
  }

  return (
    <div className="min-h-screen flex items-center justify-center px-4 py-8" style={{ backgroundColor: 'var(--canvas-bg)' }}>
      <div className="w-full max-w-md card-elevated rounded-3xl p-7 sm:p-8">
        <div className="flex items-center gap-3 mb-6">
          <div
            className="w-12 h-12 rounded-2xl flex items-center justify-center shrink-0"
            style={{ backgroundColor: 'var(--teal)', color: '#ffffff' }}
          >
            <Sparkles className="w-6 h-6" />
          </div>
          <div>
            <h1 className="text-2xl font-extrabold tracking-tight" style={{ color: 'var(--ink)' }}>
              Muse Multi Web
            </h1>
            <p className="text-sm font-medium" style={{ color: 'var(--text-muted)' }}>
              Private Multi-Account Pool &amp; Ops Hub
            </p>
          </div>
        </div>

        <form onSubmit={handleSubmit} className="space-y-4">
          <div>
            <label htmlFor="login-username" className="block text-xs font-bold uppercase tracking-wider mb-1.5" style={{ color: 'var(--text-secondary)' }}>
              Username Pemilik
            </label>
            <div className="relative">
              <User className="w-4 h-4 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" style={{ color: 'var(--text-muted)' }} />
              <input
                id="login-username"
                type="text"
                autoComplete="username"
                required
                value={username}
                onChange={(e) => setUsername(e.target.value)}
                className="input-control pl-10"
                placeholder="admin"
              />
            </div>
          </div>

          <div>
            <label htmlFor="login-password" className="block text-xs font-bold uppercase tracking-wider mb-1.5" style={{ color: 'var(--text-secondary)' }}>
              Password
            </label>
            <div className="relative">
              <Lock className="w-4 h-4 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" style={{ color: 'var(--text-muted)' }} />
              <input
                id="login-password"
                type={showPassword ? 'text' : 'password'}
                autoComplete="current-password"
                required
                value={password}
                onChange={(e) => setPassword(e.target.value)}
                className="input-control pl-10 pr-11"
                placeholder="Masukkan master password"
              />
              <button
                type="button"
                aria-label={showPassword ? 'Sembunyikan password' : 'Tampilkan password'}
                onClick={() => setShowPassword((prev) => !prev)}
                className="absolute right-2 top-1/2 -translate-y-1/2 w-9 h-9 rounded-lg flex items-center justify-center cursor-pointer hover:bg-black/5"
                style={{ color: 'var(--text-muted)' }}
              >
                {showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            </div>
          </div>

          {error && (
            <div
              role="alert"
              className="rounded-xl p-3.5 flex items-start gap-2.5 text-sm font-medium border"
              style={{
                backgroundColor: 'var(--pink-bg)',
                borderColor: '#f5b7c2',
                color: 'var(--danger-ink)',
              }}
            >
              <ShieldAlert className="w-4 h-4 shrink-0 mt-0.5" />
              <div>
                <p>{error}</p>
                {lockoutSec !== null && (
                  <p className="text-xs mt-1 font-mono-num">
                    Coba lagi dalam {Math.ceil(lockoutSec / 60)} menit ({lockoutSec} detik).
                  </p>
                )}
              </div>
            </div>
          )}

          <button
            type="submit"
            disabled={loading}
            className="btn-primary w-full py-3 px-4 text-sm min-h-[44px] flex items-center justify-center gap-2"
          >
            {loading ? 'Memverifikasi...' : 'Masuk ke Hub Muse'}
          </button>
        </form>

        <p className="text-xs mt-5 text-center" style={{ color: 'var(--text-muted)' }}>
          Sesi dilindungi cookie HttpOnly, rate limiting, dan vault AES-256-GCM.
        </p>
      </div>
    </div>
  )
}

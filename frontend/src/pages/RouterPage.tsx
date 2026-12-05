import { useCallback, useEffect, useState } from 'react'
import { Check, Copy, KeyRound, Play, Plus, Route, ShieldCheck, Terminal, Trash2 } from 'lucide-react'
import { api } from '../api'
import type { AccountDTO, RouterAPIKey, RouterConfig, RouterLog, RouterStrategy } from '../types'
import { formatDateId } from '../utils/format'

interface RouterPageProps {
  accounts: AccountDTO[]
}

export function RouterPage({ accounts }: RouterPageProps) {
  const [config, setConfig] = useState<RouterConfig>({
    strategy: 'smart_quota',
    auto_failover: true,
    max_failover_attempts: 3,
    prompt_timeout_seconds: 90,
  })
  const [keys, setKeys] = useState<RouterAPIKey[]>([])
  const [logs, setLogs] = useState<RouterLog[]>([])
  const [modelsList, setModelsList] = useState<string[]>([])

  const [newKeyName, setNewKeyName] = useState('')
  const [revealedKey, setRevealedKey] = useState('')
  const [copiedId, setCopiedId] = useState('')
  const [savingCfg, setSavingCfg] = useState(false)
  const [cfgMsg, setCfgMsg] = useState('')

  const [snippetTab, setSnippetTab] = useState<'claude' | 'openai' | 'curl'>('claude')
  const [testModel, setTestModel] = useState('muse-auto')
  const [testPrompt, setTestPrompt] = useState('Balas singkat: Router Muse Multi Web aktif.')
  const [testing, setTesting] = useState(false)
  const [testResult, setTestResult] = useState('')
  const [testError, setTestError] = useState('')

  const baseOrigin = typeof window !== 'undefined' ? window.location.origin : 'https://muse-hub.domain.com'
  const v1Base = `${baseOrigin}/v1`
  const healthyCount = accounts.filter((a) => (a.has_profile || a.has_cookies) && !a.session_expired).length

  const loadOverview = useCallback(async () => {
    try {
      const res = await api.getRouterOverview()
      setConfig(res.config)
      setKeys(res.keys)
      setLogs(res.logs)
      setModelsList(res.virtual_models)
    } catch {
      // ignore initial error
    }
  }, [])

  useEffect(() => {
    loadOverview()
  }, [loadOverview])

  const copyText = (id: string, text: string) => {
    navigator.clipboard?.writeText(text).catch(() => {})
    setCopiedId(id)
    window.setTimeout(() => setCopiedId(''), 1800)
  }

  const handleSaveConfig = async (e: React.FormEvent) => {
    e.preventDefault()
    setSavingCfg(true)
    setCfgMsg('')
    try {
      const res = await api.updateRouterConfig(config)
      setConfig(res.config)
      setCfgMsg('Konfigurasi 9Router & auto-failover disimpan.')
    } catch (err) {
      setCfgMsg(err instanceof Error ? err.message : 'Gagal menyimpan konfigurasi.')
    } finally {
      setSavingCfg(false)
    }
  }

  const handleCreateKey = async (e: React.FormEvent) => {
    e.preventDefault()
    if (!newKeyName.trim()) return
    try {
      const res = await api.createRouterKey(newKeyName.trim())
      setRevealedKey(res.plaintext)
      setNewKeyName('')
      await loadOverview()
    } catch {
      // ignore
    }
  }

  const handleDeleteKey = async (id: string) => {
    await api.deleteRouterKey(id).catch(() => {})
    await loadOverview()
  }

  const handleRunTest = async (e: React.FormEvent) => {
    e.preventDefault()
    setTesting(true)
    setTestResult('')
    setTestError('')
    try {
      const res = await api.testRouterPrompt(testModel, testPrompt)
      setTestResult(
        `Dijawab oleh "${res.account_label}" (${(res.latency_ms / 1000).toFixed(1)}s, failover ${res.failover_count}x):\n\n${res.response}`
      )
      await loadOverview()
    } catch (err) {
      setTestError(err instanceof Error ? err.message : 'Tes routing gagal.')
    } finally {
      setTesting(false)
    }
  }

  const claudeSnippet = `export ANTHROPIC_BASE_URL="${baseOrigin}"
export ANTHROPIC_API_KEY="<TEMPEL_MUSE_SK_KEY_KAMU>"
claude`

  const openaiSnippet = `Base URL : ${v1Base}
API Key  : <TEMPEL_MUSE_SK_KEY_KAMU>
Model    : muse-auto`

  const curlSnippet = `curl -s ${v1Base}/chat/completions \\
  -H "Authorization: Bearer <TEMPEL_MUSE_SK_KEY_KAMU>" \\
  -H "Content-Type: application/json" \\
  -d '{"model":"muse-auto","messages":[{"role":"user","content":"Halo Muse!"}]}'`

  return (
    <div className="max-w-7xl mx-auto px-4 sm:px-6 py-6 space-y-6">
      <div>
        <h1 className="text-2xl sm:text-3xl font-extrabold tracking-tight" style={{ color: 'var(--ink)' }}>
          9Router Gateway (`/v1`)
        </h1>
        <p className="text-sm font-medium mt-1" style={{ color: 'var(--text-secondary)' }}>
          Hubungkan Cursor, Cline, Claude Code, Codex, atau script eksternal ke seluruh pool akun Muse dengan auto-failover.
        </p>
      </div>

      {/* Hero Endpoint Card */}
      <section className="card-elevated rounded-3xl p-5 sm:p-6 flex flex-col lg:flex-row lg:items-center lg:justify-between gap-4">
        <div className="space-y-2">
          <div className="flex flex-wrap items-center gap-2">
            <span className="px-3 py-1 rounded-full text-xs font-bold inline-flex items-center gap-1.5" style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }}>
              <Route className="w-3.5 h-3.5" />
              OpenAI &amp; Anthropic Compatible
            </span>
            <span className="px-3 py-1 rounded-full text-xs font-bold font-mono-num" style={{ backgroundColor: 'var(--surface-sand)', color: 'var(--ink)' }}>
              {healthyCount} Akun Siap di Pool
            </span>
          </div>
          <div className="flex flex-wrap items-center gap-2 pt-1">
            <code className="px-3 py-2 rounded-xl text-xs sm:text-sm font-mono-num font-bold break-all" style={{ backgroundColor: 'var(--surface-sand)' }}>
              {v1Base}
            </code>
            <button
              type="button"
              onClick={() => copyText('endpoint', v1Base)}
              className="btn-secondary px-3 py-2 text-xs flex items-center gap-1.5 min-h-[38px]"
            >
              {copiedId === 'endpoint' ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
              {copiedId === 'endpoint' ? 'Disalin' : 'Salin URL'}
            </button>
          </div>
        </div>

        <div className="flex flex-wrap gap-1.5">
          {modelsList.map((m) => (
            <span key={m} className="px-2.5 py-1 rounded-full text-[11px] font-mono-num font-bold border" style={{ backgroundColor: '#ffffff', borderColor: '#cbd5e1' }}>
              {m}
            </span>
          ))}
        </div>
      </section>

      {/* Config & API Keys Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
            Strategi Routing &amp; Auto-Failover
          </h2>
          <form onSubmit={handleSaveConfig} className="space-y-4">
            <div>
              <label htmlFor="rt-strategy" className="block text-xs font-bold uppercase mb-1.5" style={{ color: 'var(--text-secondary)' }}>
                Strategi Pemilihan Akun (`muse-auto`)
              </label>
              <select
                id="rt-strategy"
                value={config.strategy}
                onChange={(e) => setConfig({ ...config, strategy: e.target.value as RouterStrategy })}
                className="input-control font-semibold"
              >
                <option value="smart_quota">Smart Quota — Pilih sisa kuota mingguan terbanyak</option>
                <option value="round_robin">Round-Robin — Bagi rata bergantian antar akun</option>
                <option value="fill_first">Fill-First — Habiskan kuota 1 akun dulu sebelum pindah</option>
              </select>
            </div>

            <label className="flex items-center gap-2.5 text-sm font-semibold cursor-pointer">
              <input
                type="checkbox"
                checked={config.auto_failover}
                onChange={(e) => setConfig({ ...config, auto_failover: e.target.checked })}
                className="w-4 h-4 accent-[#2A7566] cursor-pointer"
              />
              Aktifkan Auto-Failover otomatis jika akun kena limit / sesi 401
            </label>

            <div className="grid grid-cols-2 gap-3">
              <div>
                <label htmlFor="rt-max-failover" className="block text-xs font-bold uppercase mb-1" style={{ color: 'var(--text-secondary)' }}>
                  Maks Percobaan Failover
                </label>
                <input
                  id="rt-max-failover"
                  type="number"
                  min={1}
                  max={10}
                  value={config.max_failover_attempts}
                  onChange={(e) => setConfig({ ...config, max_failover_attempts: Number(e.target.value) })}
                  className="input-control font-mono-num"
                />
              </div>
              <div>
                <label htmlFor="rt-timeout" className="block text-xs font-bold uppercase mb-1" style={{ color: 'var(--text-secondary)' }}>
                  Timeout Prompt (detik)
                </label>
                <input
                  id="rt-timeout"
                  type="number"
                  min={20}
                  max={300}
                  value={config.prompt_timeout_seconds}
                  onChange={(e) => setConfig({ ...config, prompt_timeout_seconds: Number(e.target.value) })}
                  className="input-control font-mono-num"
                />
              </div>
            </div>

            {cfgMsg && <p className="text-xs font-bold" style={{ color: 'var(--teal-ink)' }}>{cfgMsg}</p>}
            <button type="submit" disabled={savingCfg} className="btn-primary px-4 py-2.5 text-sm min-h-[42px]">
              {savingCfg ? 'Menyimpan...' : 'Simpan Konfigurasi'}
            </button>
          </form>
        </section>

        {/* API Keys */}
        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <div className="flex items-center gap-2">
            <KeyRound className="w-4 h-4" style={{ color: 'var(--teal)' }} />
            <h2 className="text-base font-extrabold" style={{ color: 'var(--ink)' }}>
              API Keys Gateway (`muse_sk_...`)
            </h2>
          </div>

          <form onSubmit={handleCreateKey} className="flex gap-2">
            <input
              type="text"
              required
              maxLength={64}
              value={newKeyName}
              onChange={(e) => setNewKeyName(e.target.value)}
              placeholder="Nama klien (mis. Cursor Laptop / iPhone)"
              className="input-control flex-1"
            />
            <button type="submit" className="btn-primary px-4 py-2.5 text-sm flex items-center gap-1.5 shrink-0 min-h-[42px]">
              <Plus className="w-4 h-4" />
              Buat Key
            </button>
          </form>

          {revealedKey && (
            <div className="rounded-2xl p-4 border space-y-2" style={{ backgroundColor: 'var(--teal-bg)', borderColor: '#b7dfd2' }}>
              <div className="text-xs font-extrabold flex items-center gap-1.5" style={{ color: 'var(--teal-ink)' }}>
                <ShieldCheck className="w-4 h-4" />
                Salin API Key ini sekarang (hanya ditampilkan satu kali):
              </div>
              <div className="flex items-center gap-2">
                <code className="flex-1 text-xs font-mono-num font-bold break-all bg-white px-3 py-2 rounded-xl border">
                  {revealedKey}
                </code>
                <button
                  type="button"
                  onClick={() => copyText('newkey', revealedKey)}
                  className="btn-primary px-3 py-2 text-xs flex items-center gap-1 shrink-0 min-h-[36px]"
                >
                  {copiedId === 'newkey' ? <Check className="w-3.5 h-3.5" /> : <Copy className="w-3.5 h-3.5" />}
                  Salin
                </button>
              </div>
            </div>
          )}

          <div className="space-y-2 max-h-56 overflow-y-auto">
            {keys.length === 0 ? (
              <p className="text-xs text-center py-4" style={{ color: 'var(--text-muted)' }}>
                Belum ada API key. Buat satu key untuk menghubungkan tool coding kamu.
              </p>
            ) : (
              keys.map((k) => (
                <div key={k.id} className="flex items-center justify-between gap-2 p-3 rounded-2xl border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
                  <div className="min-w-0">
                    <div className="text-sm font-bold truncate">{k.name}</div>
                    <div className="text-[11px] font-mono-num" style={{ color: 'var(--text-muted)' }}>
                      {k.key_prefix} · {k.request_count} req
                    </div>
                  </div>
                  <button
                    type="button"
                    onClick={() => handleDeleteKey(k.id)}
                    aria-label={`Hapus key ${k.name}`}
                    className="w-9 h-9 rounded-xl flex items-center justify-center cursor-pointer border"
                    style={{ backgroundColor: 'var(--pink-bg)', borderColor: '#f5b7c2', color: 'var(--danger-ink)' }}
                  >
                    <Trash2 className="w-4 h-4" />
                  </button>
                </div>
              ))
            )}
          </div>
        </section>
      </div>

      {/* Snippets & Live Tester Grid */}
      <div className="grid grid-cols-1 lg:grid-cols-2 gap-6">
        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <div className="flex items-center justify-between flex-wrap gap-2">
            <h2 className="text-base font-extrabold flex items-center gap-2">
              <Terminal className="w-4 h-4" style={{ color: 'var(--teal)' }} />
              Konfigurasi Klien (Ala 9Router)
            </h2>
            <div className="flex gap-1 p-1 rounded-xl" style={{ backgroundColor: 'var(--surface-sand)' }}>
              {([
                { id: 'claude', label: 'Claude Code' },
                { id: 'openai', label: 'Cursor / Cline' },
                { id: 'curl', label: 'cURL' },
              ] as const).map((t) => (
                <button
                  key={t.id}
                  type="button"
                  onClick={() => setSnippetTab(t.id)}
                  className="px-2.5 py-1 rounded-lg text-xs font-bold cursor-pointer"
                  style={snippetTab === t.id ? { backgroundColor: '#ffffff', color: 'var(--ink)' } : { color: 'var(--text-secondary)' }}
                >
                  {t.label}
                </button>
              ))}
            </div>
          </div>

          <div className="relative">
            <pre className="p-4 rounded-2xl text-xs font-mono-num overflow-x-auto bg-[#141816] text-[#F7F7F5] leading-relaxed">
              {snippetTab === 'claude' ? claudeSnippet : snippetTab === 'openai' ? openaiSnippet : curlSnippet}
            </pre>
            <button
              type="button"
              onClick={() =>
                copyText('snip', snippetTab === 'claude' ? claudeSnippet : snippetTab === 'openai' ? openaiSnippet : curlSnippet)
              }
              className="absolute top-2.5 right-2.5 px-2.5 py-1.5 rounded-lg text-[11px] font-bold bg-[#27312B] text-[#7BF1A8] cursor-pointer flex items-center gap-1"
            >
              {copiedId === 'snip' ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
              Salin
            </button>
          </div>
        </section>

        <section className="card-elevated rounded-3xl p-6 space-y-4">
          <h2 className="text-base font-extrabold">Uji Coba Routing Langsung</h2>
          <form onSubmit={handleRunTest} className="space-y-3">
            <select value={testModel} onChange={(e) => setTestModel(e.target.value)} className="input-control text-xs font-bold">
              {(modelsList.length > 0 ? modelsList : ['muse-auto']).map((m) => (
                <option key={m} value={m}>{m}</option>
              ))}
            </select>
            <textarea
              rows={2}
              value={testPrompt}
              onChange={(e) => setTestPrompt(e.target.value)}
              className="input-control text-sm"
            />
            <button type="submit" disabled={testing || healthyCount === 0} className="btn-primary px-4 py-2.5 text-sm flex items-center gap-2 min-h-[42px]">
              <Play className="w-4 h-4" />
              {testing ? 'Menjalankan Prompt...' : 'Jalankan Tes Router'}
            </button>
          </form>
          {testError && <div className="p-3 rounded-xl text-xs font-bold" style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}>{testError}</div>}
          {testResult && <pre className="p-3.5 rounded-2xl text-xs whitespace-pre-wrap font-sans border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>{testResult}</pre>}
        </section>
      </div>

      {/* Router Logs Table */}
      <section className="table-container rounded-3xl overflow-hidden">
        <div className="px-6 py-4 border-b flex items-center justify-between" style={{ borderColor: '#e2e8f0' }}>
          <h2 className="text-base font-extrabold">Log Permintaan Gateway &amp; Failover</h2>
          <span className="text-xs font-mono-num font-semibold" style={{ color: 'var(--text-muted)' }}>{logs.length} entri</span>
        </div>
        {logs.length === 0 ? (
          <div className="p-8 text-center text-sm font-medium" style={{ color: 'var(--text-muted)' }}>
            Belum ada permintaan masuk ke `/v1/*` atau Chat Studio.
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-left border-collapse text-sm">
              <thead>
                <tr className="border-b text-xs uppercase tracking-wider" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1', color: 'var(--text-secondary)' }}>
                  <th className="py-3 px-4 font-bold">Klien / Key</th>
                  <th className="py-3 px-4 font-bold">Protokol</th>
                  <th className="py-3 px-4 font-bold">Akun Muse</th>
                  <th className="py-3 px-4 font-bold">Status</th>
                  <th className="py-3 px-4 font-bold">Latensi</th>
                  <th className="py-3 px-4 font-bold">Waktu</th>
                </tr>
              </thead>
              <tbody>
                {logs.map((l) => (
                  <tr key={l.id} className="border-b last:border-b-0 hover:bg-[#faf4df]/45" style={{ borderColor: '#e2e8f0' }}>
                    <td className="py-3 px-4 font-bold text-xs">{l.api_key_name}</td>
                    <td className="py-3 px-4 font-mono-num text-xs">{l.protocol} · {l.model}</td>
                    <td className="py-3 px-4 text-xs font-semibold">
                      {l.account_label || '-'}
                      {l.failover_count > 0 && (
                        <span className="ml-1.5 px-2 py-0.5 rounded-full text-[10px] font-mono-num" style={{ backgroundColor: 'var(--yellow-bg)', color: 'var(--yellow-ink)' }}>
                          +{l.failover_count} failover
                        </span>
                      )}
                    </td>
                    <td className="py-3 px-4">
                      <span
                        className="px-2.5 py-0.5 rounded-full text-[11px] font-bold"
                        style={l.status === 'OK' ? { backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' } : { backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}
                      >
                        {l.status}
                      </span>
                    </td>
                    <td className="py-3 px-4 font-mono-num text-xs">{l.latency_ms} ms</td>
                    <td className="py-3 px-4 font-mono-num text-xs whitespace-nowrap" style={{ color: 'var(--text-muted)' }}>
                      {formatDateId(l.created_at)}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </section>
    </div>
  )
}

import { useCallback, useEffect, useRef, useState } from 'react'
import {
  Bot,
  Check,
  CheckCircle2,
  Copy,
  History,
  Loader2,
  MessageSquarePlus,
  Send,
  Sparkles,
  Square,
  Trash2,
  X,
  Zap,
} from 'lucide-react'
import { api, sendChatMessageStream } from '../api'
import type { AccountDTO, AgentStep, ChatMessage, ChatThread } from '../types'

interface ChatAgentPageProps {
  accounts: AccountDTO[]
}

export function ChatAgentPage({ accounts }: ChatAgentPageProps) {
  const [threads, setThreads] = useState<ChatThread[]>([])
  const [activeThreadId, setActiveThreadId] = useState<string | null>(null)
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [mode, setMode] = useState<'chat' | 'agent'>('chat')
  const [model, setModel] = useState('muse-auto')
  const [input, setInput] = useState('')

  const [streaming, setStreaming] = useState(false)
  const [streamText, setStreamText] = useState('')
  const [agentSteps, setAgentSteps] = useState<AgentStep[]>([])
  const [errorMsg, setErrorMsg] = useState('')
  const [mobileHistoryOpen, setMobileHistoryOpen] = useState(false)
  const [copiedId, setCopiedId] = useState<number | null>(null)

  const abortRef = useRef<AbortController | null>(null)
  const bottomRef = useRef<HTMLDivElement | null>(null)

  const healthyAccounts = accounts.filter((a) => (a.has_profile || a.has_cookies) && !a.session_expired)

  const loadThreads = useCallback(async () => {
    try {
      const res = await api.listChatThreads()
      setThreads(res.threads)
      if (!activeThreadId && res.threads.length > 0) {
        setActiveThreadId(res.threads[0].id)
        setMode(res.threads[0].mode || 'chat')
        setModel(res.threads[0].model || 'muse-auto')
      }
    } catch {
      // ignore initial error
    }
  }, [activeThreadId])

  const loadMessages = useCallback(async (threadId: string) => {
    try {
      const res = await api.listChatMessages(threadId)
      setMessages(res.messages)
      setMode(res.thread.mode || 'chat')
      setModel(res.thread.model || 'muse-auto')
    } catch {
      setMessages([])
    }
  }, [])

  useEffect(() => {
    loadThreads()
  }, [loadThreads])

  useEffect(() => {
    if (activeThreadId) {
      loadMessages(activeThreadId)
    } else {
      setMessages([])
    }
  }, [activeThreadId, loadMessages])

  useEffect(() => {
    bottomRef.current?.scrollIntoView({ behavior: 'smooth' })
  }, [messages.length, streamText, agentSteps.length])

  const handleNewThread = async (nextMode: 'chat' | 'agent' = mode) => {
    try {
      const res = await api.createChatThread({
        title: nextMode === 'agent' ? 'Agent Task Baru' : 'Percakapan Baru',
        mode: nextMode,
        model,
      })
      setThreads((prev) => [res.thread, ...prev])
      setActiveThreadId(res.thread.id)
      setMessages([])
      setAgentSteps([])
      setStreamText('')
      setErrorMsg('')
      setMobileHistoryOpen(false)
    } catch (err) {
      setErrorMsg(err instanceof Error ? err.message : 'Gagal membuat percakapan.')
    }
  }

  const handleDeleteThread = async (id: string) => {
    await api.deleteChatThread(id).catch(() => {})
    setThreads((prev) => prev.filter((t) => t.id !== id))
    if (activeThreadId === id) {
      setActiveThreadId(null)
      setMessages([])
    }
  }

  const handleSend = async (e?: React.FormEvent) => {
    e?.preventDefault()
    const trimmed = input.trim()
    if (!trimmed || streaming) return

    setErrorMsg('')
    let targetId = activeThreadId
    if (!targetId) {
      try {
        const created = await api.createChatThread({
          title: mode === 'agent' ? 'Agent Task Baru' : 'Percakapan Baru',
          mode,
          model,
        })
        targetId = created.thread.id
        setThreads((prev) => [created.thread, ...prev])
        setActiveThreadId(targetId)
      } catch (err) {
        setErrorMsg(err instanceof Error ? err.message : 'Gagal memulai percakapan.')
        return
      }
    }

    setInput('')
    setStreaming(true)
    setStreamText('')
    setAgentSteps([])

    const ctrl = new AbortController()
    abortRef.current = ctrl

    try {
      await sendChatMessageStream(
        targetId,
        { content: trimmed, mode, model },
        {
          onUserSaved: ({ message, thread_title }) => {
            setMessages((prev) => [...prev, message])
            setThreads((prev) =>
              prev.map((t) => (t.id === targetId ? { ...t, title: thread_title, mode, model } : t))
            )
          },
          onAgentStep: (step) => {
            setAgentSteps((prev) => {
              const idx = prev.findIndex((s) => s.step === step.step)
              if (idx >= 0) {
                const copy = [...prev]
                copy[idx] = step
                return copy
              }
              return [...prev, step]
            })
          },
          onDelta: (text) => {
            setStreamText((prev) => prev + text)
          },
          onDone: (finalMsg) => {
            setMessages((prev) => [...prev, finalMsg])
            setStreamText('')
            setAgentSteps([])
          },
          onError: (msg) => {
            setErrorMsg(msg)
          },
        },
        ctrl.signal
      )
    } catch (err) {
      if ((err as Error).name !== 'AbortError') {
        setErrorMsg(err instanceof Error ? err.message : 'Gagal terhubung ke router Muse.')
      }
    } finally {
      setStreaming(false)
      abortRef.current = null
    }
  }

  const copyMessage = (id: number, text: string) => {
    navigator.clipboard?.writeText(text).catch(() => {})
    setCopiedId(id)
    window.setTimeout(() => setCopiedId(null), 1800)
  }

  return (
    <div className="h-dvh-workspace max-w-7xl mx-auto flex flex-col lg:flex-row lg:px-6 lg:py-4 gap-4">
      {/* Desktop Thread Sidebar / Mobile Drawer */}
      <aside
        className={`${
          mobileHistoryOpen
            ? 'fixed inset-0 z-40 flex flex-col p-4 bg-[#FAF4DF]'
            : 'hidden lg:flex lg:w-64 lg:flex-col'
        } card-elevated lg:rounded-3xl overflow-hidden shrink-0`}
      >
        <div className="p-4 border-b flex items-center justify-between gap-2" style={{ borderColor: '#e2e8f0' }}>
          <span className="text-sm font-extrabold" style={{ color: 'var(--ink)' }}>Riwayat Prompt</span>
          <div className="flex items-center gap-1.5">
            <button
              type="button"
              onClick={() => handleNewThread(mode)}
              className="btn-primary px-2.5 py-1.5 text-xs flex items-center gap-1 min-h-[34px]"
            >
              <MessageSquarePlus className="w-3.5 h-3.5" />
              Baru
            </button>
            {mobileHistoryOpen && (
              <button
                type="button"
                onClick={() => setMobileHistoryOpen(false)}
                aria-label="Tutup riwayat"
                className="w-9 h-9 rounded-xl flex items-center justify-center bg-black/5 cursor-pointer"
              >
                <X className="w-4 h-4" />
              </button>
            )}
          </div>
        </div>

        <div className="flex-1 overflow-y-auto p-2.5 space-y-1.5">
          {threads.length === 0 ? (
            <p className="text-xs text-center py-8 px-3" style={{ color: 'var(--text-muted)' }}>
              Belum ada percakapan. Mulai prompt baru di sebelah kanan.
            </p>
          ) : (
            threads.map((t) => {
              const active = t.id === activeThreadId
              return (
                <div
                  key={t.id}
                  className="group flex items-center justify-between gap-2 px-3 py-2.5 rounded-xl cursor-pointer text-xs font-semibold"
                  style={
                    active
                      ? { backgroundColor: 'var(--teal-bg)', color: 'var(--teal-ink)' }
                      : { color: 'var(--text-secondary)' }
                  }
                  onClick={() => {
                    setActiveThreadId(t.id)
                    setMobileHistoryOpen(false)
                  }}
                >
                  <div className="min-w-0 flex-1">
                    <div className="truncate font-bold">{t.title}</div>
                    <div className="text-[10px] uppercase font-mono-num opacity-75">
                      {t.mode} · {t.model}
                    </div>
                  </div>
                  <button
                    type="button"
                    aria-label="Hapus percakapan"
                    onClick={(ev) => {
                      ev.stopPropagation()
                      handleDeleteThread(t.id)
                    }}
                    className="p-1 rounded-lg opacity-70 hover:opacity-100 cursor-pointer"
                  >
                    <Trash2 className="w-3.5 h-3.5" />
                  </button>
                </div>
              )
            })
          )}
        </div>
      </aside>

      {/* Main Chat & Agent Workspace */}
      <section className="flex-1 flex flex-col card-elevated lg:rounded-3xl overflow-hidden min-h-0">
        {/* Top Controls Bar (iPhone 13 compact) */}
        <header className="px-3 sm:px-5 py-3 border-b flex flex-wrap items-center justify-between gap-2" style={{ borderColor: '#e2e8f0' }}>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setMobileHistoryOpen(true)}
              aria-label="Buka riwayat percakapan"
              className="lg:hidden btn-secondary w-10 h-10 flex items-center justify-center"
            >
              <History className="w-4 h-4" />
            </button>

            <div className="flex rounded-xl p-1 border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
              <button
                type="button"
                onClick={() => setMode('chat')}
                className="px-3 py-1.5 rounded-lg text-xs font-bold flex items-center gap-1.5 cursor-pointer min-h-[34px]"
                style={mode === 'chat' ? { backgroundColor: '#ffffff', color: 'var(--ink)' } : { color: 'var(--text-secondary)' }}
              >
                <Sparkles className="w-3.5 h-3.5" />
                Chat
              </button>
              <button
                type="button"
                onClick={() => setMode('agent')}
                className="px-3 py-1.5 rounded-lg text-xs font-bold flex items-center gap-1.5 cursor-pointer min-h-[34px]"
                style={mode === 'agent' ? { backgroundColor: 'var(--teal)', color: '#ffffff' } : { color: 'var(--text-secondary)' }}
              >
                <Bot className="w-3.5 h-3.5" />
                Agent
              </button>
            </div>
          </div>

          <div className="flex items-center gap-2 flex-1 sm:flex-initial justify-end">
            <select
              aria-label="Pilih target routing Muse"
              value={model}
              onChange={(e) => setModel(e.target.value)}
              className="input-control py-1.5 px-2.5 text-xs font-bold max-w-[190px] sm:max-w-[230px]"
            >
              <option value="muse-auto">muse-auto (Smart Pool)</option>
              <option value="muse-round-robin">muse-round-robin</option>
              <option value="muse-fill-first">muse-fill-first</option>
              {healthyAccounts.map((acc) => (
                <option key={acc.id} value={`muse/${acc.label}`}>
                  muse/{acc.label} ({acc.remaining_weekly_percent}%)
                </option>
              ))}
            </select>
            <button
              type="button"
              onClick={() => handleNewThread(mode)}
              className="lg:hidden btn-secondary w-10 h-10 flex items-center justify-center shrink-0"
              aria-label="Chat baru"
            >
              <MessageSquarePlus className="w-4 h-4" />
            </button>
          </div>
        </header>

        {/* Messages Stream */}
        <div className="flex-1 overflow-y-auto p-4 sm:p-5 space-y-4">
          {healthyAccounts.length === 0 && (
            <div className="rounded-2xl p-3.5 text-xs font-semibold border" style={{ backgroundColor: 'var(--yellow-bg)', borderColor: '#f3d27a', color: 'var(--yellow-ink)' }}>
              Belum ada akun Muse aktif di pool. Pastikan minimal 1 akun sudah login di tab <strong>Workspace / Live</strong> agar prompt dapat dijalankan otomatis.
            </div>
          )}

          {messages.length === 0 && !streaming && (
            <div className="h-full flex flex-col items-center justify-center text-center max-w-md mx-auto py-8 space-y-3">
              <div className="w-14 h-14 rounded-2xl flex items-center justify-center" style={{ backgroundColor: 'var(--teal-bg)', color: 'var(--teal)' }}>
                {mode === 'agent' ? <Bot className="w-7 h-7" /> : <Zap className="w-7 h-7" />}
              </div>
              <h2 className="text-lg font-extrabold" style={{ color: 'var(--ink)' }}>
                {mode === 'agent' ? 'Agent Mode Siap Menjalankan Tugas' : 'Prompting Langsung via Smart Pool'}
              </h2>
              <p className="text-xs sm:text-sm leading-relaxed" style={{ color: 'var(--text-secondary)' }}>
                {mode === 'agent'
                  ? 'Mode Agent memecah tugas menjadi 3 tahap otomatis (Rencana → Eksekusi → Ringkasan Final) dan otomatis failover ke akun Muse lain jika kuota habis.'
                  : 'Kirim prompt langsung dari HP atau desktop tanpa membuka VNC. Sistem otomatis memilih akun Muse dengan kuota terbaik.'}
              </p>
            </div>
          )}

          {messages.map((m) => (
            <div key={m.id} className={`flex ${m.role === 'user' ? 'justify-end' : 'justify-start'}`}>
              <div
                className="max-w-[92%] sm:max-w-[82%] rounded-2xl p-3.5 sm:p-4 text-sm space-y-2 border"
                style={
                  m.role === 'user'
                    ? { backgroundColor: 'var(--teal)', color: '#ffffff', borderColor: 'var(--teal-deep)' }
                    : { backgroundColor: 'var(--surface-sand)', color: 'var(--ink)', borderColor: '#cbd5e1' }
                }
              >
                {m.agent_steps && m.agent_steps.length > 0 && (
                  <div className="space-y-1.5 pb-2 border-b" style={{ borderColor: 'rgba(27,27,31,0.12)' }}>
                    {m.agent_steps.map((st) => (
                      <div key={st.step} className="flex items-center justify-between text-[11px] font-bold gap-2">
                        <span className="flex items-center gap-1.5">
                          <CheckCircle2 className="w-3.5 h-3.5" style={{ color: 'var(--teal)' }} />
                          Step {st.step}: {st.title}
                        </span>
                        <span className="font-mono-num opacity-75">
                          {st.account_label} · {((st.latency_ms || 0) / 1000).toFixed(1)}s
                        </span>
                      </div>
                    ))}
                  </div>
                )}

                <div className="whitespace-pre-wrap leading-relaxed break-words">{m.content}</div>

                {m.role === 'assistant' && (
                  <div className="flex items-center justify-between gap-2 pt-1.5 text-[11px] font-mono-num" style={{ color: 'var(--text-muted)' }}>
                    <span>
                      {m.account_label || 'Muse'} · {(m.latency_ms / 1000).toFixed(1)}s
                      {m.failover_count > 0 ? ` · ${m.failover_count}x failover` : ''}
                    </span>
                    <button
                      type="button"
                      onClick={() => copyMessage(m.id, m.content)}
                      className="inline-flex items-center gap-1 font-sans font-bold px-2 py-1 rounded-lg hover:bg-black/5 cursor-pointer"
                    >
                      {copiedId === m.id ? <Check className="w-3 h-3" /> : <Copy className="w-3 h-3" />}
                      {copiedId === m.id ? 'Disalin' : 'Salin'}
                    </button>
                  </div>
                )}
              </div>
            </div>
          ))}

          {/* Live Streaming / Agent Progress */}
          {streaming && (
            <div className="flex justify-start">
              <div className="max-w-[92%] sm:max-w-[82%] rounded-2xl p-4 text-sm space-y-2.5 border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
                {agentSteps.length > 0 && (
                  <div className="space-y-1.5">
                    {agentSteps.map((st) => (
                      <div key={st.step} className="flex items-center gap-2 text-xs font-bold">
                        {st.status === 'running' ? (
                          <Loader2 className="w-3.5 h-3.5 animate-spin" style={{ color: 'var(--teal)' }} />
                        ) : (
                          <CheckCircle2 className="w-3.5 h-3.5" style={{ color: 'var(--teal)' }} />
                        )}
                        <span>Step {st.step}: {st.title}</span>
                        {st.account_label && <span className="font-mono-num text-[11px] opacity-70">({st.account_label})</span>}
                      </div>
                    ))}
                  </div>
                )}
                <div className="whitespace-pre-wrap leading-relaxed break-words">
                  {streamText || 'Menghubungkan ke Muse via pool router...'}
                </div>
              </div>
            </div>
          )}

          {errorMsg && (
            <div role="alert" className="rounded-xl p-3 text-xs font-bold" style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}>
              {errorMsg}
            </div>
          )}

          <div ref={bottomRef} />
        </div>

        {/* Sticky Composer (16px font on mobile to prevent iPhone 13 zoom) */}
        <form onSubmit={handleSend} className="p-3 sm:p-4 border-t bg-white flex items-end gap-2" style={{ borderColor: '#e2e8f0' }}>
          <textarea
            rows={2}
            value={input}
            onChange={(e) => setInput(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && window.innerWidth >= 768) {
                e.preventDefault()
                handleSend()
              }
            }}
            placeholder={mode === 'agent' ? 'Tulis tugas kompleks untuk Agent Muse...' : 'Tulis prompt ke Muse...'}
            className="input-control flex-1 resize-none py-2.5"
          />
          {streaming ? (
            <button
              type="button"
              onClick={() => abortRef.current?.abort()}
              aria-label="Hentikan streaming"
              className="px-4 h-11 rounded-xl font-bold text-xs flex items-center gap-1.5 cursor-pointer shrink-0"
              style={{ backgroundColor: 'var(--danger)', color: '#ffffff' }}
            >
              <Square className="w-4 h-4" />
              Stop
            </button>
          ) : (
            <button
              type="submit"
              disabled={!input.trim()}
              aria-label="Kirim prompt"
              className="btn-primary px-4 h-11 text-sm flex items-center gap-1.5 shrink-0"
            >
              <Send className="w-4 h-4" />
              <span className="hidden sm:inline">Kirim</span>
            </button>
          )}
        </form>
      </section>
    </div>
  )
}

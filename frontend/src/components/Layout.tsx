import { Activity, Bot, KeyRound, Layers, LogOut, MonitorSmartphone, Route, Sparkles } from 'lucide-react'
import type { ReactNode } from 'react'

export type NavTab = 'accounts' | 'chat' | 'workspace' | 'router' | 'monitor' | 'sessions'

interface LayoutProps {
  activeTab: NavTab
  username: string
  expiredCount: number
  bestAccountId?: string
  onNavigate: (tab: NavTab) => void
  onLogout: () => void
  children: ReactNode
}

const DESKTOP_NAV_ITEMS: { id: NavTab; label: string; icon: typeof Layers }[] = [
  { id: 'accounts', label: 'Akun & Pool', icon: Layers },
  { id: 'chat', label: 'Chat & Agent', icon: Bot },
  { id: 'workspace', label: 'Workspace', icon: MonitorSmartphone },
  { id: 'router', label: '9Router API', icon: Route },
  { id: 'monitor', label: 'Monitor & Ops', icon: Activity },
  { id: 'sessions', label: 'Sesi & Profil', icon: KeyRound },
]

const MOBILE_NAV_ITEMS: { id: NavTab; shortLabel: string; icon: typeof Layers; matches: NavTab[] }[] = [
  { id: 'accounts', shortLabel: 'Akun', icon: Layers, matches: ['accounts'] },
  { id: 'chat', shortLabel: 'Chat', icon: Bot, matches: ['chat'] },
  { id: 'workspace', shortLabel: 'Live', icon: MonitorSmartphone, matches: ['workspace'] },
  { id: 'router', shortLabel: 'Router', icon: Route, matches: ['router'] },
  { id: 'monitor', shortLabel: 'Ops', icon: Activity, matches: ['monitor', 'sessions'] },
]

export function Layout({
  activeTab,
  username,
  expiredCount,
  onNavigate,
  onLogout,
  children,
}: LayoutProps) {
  const isWorkspace = activeTab === 'workspace'
  const isOpsMobileSub = activeTab === 'monitor' || activeTab === 'sessions'

  return (
    <div
      className="min-h-[100dvh] flex flex-col lg:flex-row"
      style={{
        backgroundColor: isWorkspace ? 'var(--obsidian-bg)' : 'var(--canvas-bg)',
        color: isWorkspace ? 'var(--ws-text-primary)' : 'var(--ink)',
      }}
    >
      {/* Desktop Sidebar */}
      <aside
        className="hidden lg:flex lg:w-64 lg:flex-col lg:fixed lg:inset-y-0 border-r z-30"
        style={{
          backgroundColor: isWorkspace ? 'var(--surface-elevated)' : 'var(--surface-white)',
          borderColor: isWorkspace ? 'var(--ws-border)' : '#cbd5e1',
        }}
      >
        <div className="p-5 flex items-center gap-3 border-b" style={{ borderColor: isWorkspace ? 'var(--ws-border)' : '#e2e8f0' }}>
          <div
            className="w-10 h-10 rounded-xl flex items-center justify-center shrink-0"
            style={{
              backgroundColor: isWorkspace ? 'var(--mint-primary)' : 'var(--teal)',
              color: isWorkspace ? 'var(--ink-on-mint)' : '#ffffff',
            }}
          >
            <Sparkles className="w-5 h-5" />
          </div>
          <div className="min-w-0">
            <div className="font-extrabold text-base tracking-tight truncate">Muse Multi</div>
            <div className="text-xs font-medium truncate" style={{ color: isWorkspace ? 'var(--ws-text-secondary)' : 'var(--text-muted)' }}>
              9Router &amp; Agent Hub
            </div>
          </div>
        </div>

        <nav className="flex-1 p-3 space-y-1.5" aria-label="Navigasi utama">
          {DESKTOP_NAV_ITEMS.map((item) => {
            const Icon = item.icon
            const active = activeTab === item.id
            return (
              <button
                key={item.id}
                type="button"
                onClick={() => onNavigate(item.id)}
                className="w-full flex items-center justify-between px-3.5 py-2.5 rounded-xl text-sm font-bold cursor-pointer transition-colors min-h-[42px]"
                style={
                  active
                    ? {
                        backgroundColor: isWorkspace ? 'var(--mint-primary)' : 'var(--teal)',
                        color: isWorkspace ? 'var(--ink-on-mint)' : '#ffffff',
                      }
                    : {
                        backgroundColor: 'transparent',
                        color: isWorkspace ? 'var(--ws-text-secondary)' : 'var(--text-secondary)',
                      }
                }
              >
                <span className="flex items-center gap-2.5">
                  <Icon className="w-4 h-4 shrink-0" />
                  {item.label}
                </span>
                {item.id === 'accounts' && expiredCount > 0 && (
                  <span
                    className="px-2 py-0.5 rounded-full text-[11px] font-mono-num font-bold"
                    style={{ backgroundColor: 'var(--pink-bg)', color: 'var(--danger-ink)' }}
                  >
                    {expiredCount}
                  </span>
                )}
              </button>
            )
          })}
        </nav>

        <div className="p-4 border-t" style={{ borderColor: isWorkspace ? 'var(--ws-border)' : '#e2e8f0' }}>
          <div className="flex items-center justify-between gap-2 mb-1">
            <div className="min-w-0">
              <div className="text-xs font-bold uppercase tracking-wider" style={{ color: isWorkspace ? 'var(--ws-text-secondary)' : 'var(--text-muted)' }}>
                Owner
              </div>
              <div className="text-sm font-bold truncate">{username}</div>
            </div>
            <button
              type="button"
              onClick={onLogout}
              aria-label="Keluar dari hub"
              className="px-3 py-2 rounded-xl text-xs font-bold flex items-center gap-1.5 cursor-pointer border min-h-[36px]"
              style={{
                backgroundColor: isWorkspace ? '#1d2420' : 'var(--surface-sand)',
                borderColor: isWorkspace ? 'var(--ws-border)' : '#cbd5e1',
                color: isWorkspace ? 'var(--ws-text-primary)' : 'var(--ink)',
              }}
            >
              <LogOut className="w-3.5 h-3.5" />
              Keluar
            </button>
          </div>
        </div>
      </aside>

      {/* Mobile Top Header (iPhone 13 Safe-Area Aware) */}
      {!isWorkspace && (
        <header
          className="lg:hidden sticky top-0 z-20 px-4 py-2.5 pt-safe border-b flex items-center justify-between"
          style={{ backgroundColor: 'var(--surface-white)', borderColor: '#cbd5e1' }}
        >
          <div className="flex items-center gap-2.5">
            <div className="w-8 h-8 rounded-lg flex items-center justify-center" style={{ backgroundColor: 'var(--teal)', color: '#fff' }}>
              <Sparkles className="w-4 h-4" />
            </div>
            <span className="font-extrabold text-base tracking-tight">Muse Multi</span>
          </div>

          <div className="flex items-center gap-2">
            {isOpsMobileSub && (
              <div className="flex rounded-xl p-0.5 border" style={{ backgroundColor: 'var(--surface-sand)', borderColor: '#cbd5e1' }}>
                <button
                  type="button"
                  onClick={() => onNavigate('monitor')}
                  className="px-2.5 py-1 rounded-lg text-xs font-bold cursor-pointer"
                  style={activeTab === 'monitor' ? { backgroundColor: '#ffffff', color: 'var(--ink)' } : { color: 'var(--text-muted)' }}
                >
                  Monitor
                </button>
                <button
                  type="button"
                  onClick={() => onNavigate('sessions')}
                  className="px-2.5 py-1 rounded-lg text-xs font-bold cursor-pointer"
                  style={activeTab === 'sessions' ? { backgroundColor: '#ffffff', color: 'var(--ink)' } : { color: 'var(--text-muted)' }}
                >
                  Sesi
                </button>
              </div>
            )}
            <button
              type="button"
              onClick={onLogout}
              aria-label="Keluar"
              className="px-2.5 py-1.5 rounded-lg text-xs font-bold flex items-center gap-1 cursor-pointer min-h-[36px]"
              style={{ backgroundColor: 'var(--surface-sand)', color: 'var(--ink)' }}
            >
              <LogOut className="w-3.5 h-3.5" />
            </button>
          </div>
        </header>
      )}

      {/* Main Content */}
      <main
        className={`flex-1 lg:pl-64 ${isWorkspace ? 'pb-[calc(4.75rem+env(safe-area-inset-bottom))] lg:pb-0' : 'pb-[calc(5.5rem+env(safe-area-inset-bottom))] lg:pb-8'}`}
      >
        {children}
      </main>

      {/* Mobile Floating Bottom Nav Dock (5 tabs optimized for iPhone 13 390px) */}
      <nav
        aria-label="Navigasi mobile"
        className="lg:hidden fixed left-3 right-3 z-30 rounded-2xl p-1 flex items-center justify-around border"
        style={{
          bottom: 'max(0.65rem, env(safe-area-inset-bottom))',
          backgroundColor: isWorkspace ? 'var(--surface-elevated)' : 'var(--surface-white)',
          borderColor: isWorkspace ? 'var(--ws-border)' : '#cbd5e1',
          boxShadow: '0 8px 16px -2px rgba(15, 23, 42, 0.28), 0 4px 6px -2px rgba(15, 23, 42, 0.18)',
        }}
      >
        {MOBILE_NAV_ITEMS.map((item) => {
          const Icon = item.icon
          const active = item.matches.includes(activeTab)
          return (
            <button
              key={item.id}
              type="button"
              onClick={() => onNavigate(item.id)}
              className="flex-1 flex flex-col items-center justify-center gap-0.5 py-1.5 px-1 rounded-xl text-[11px] font-bold cursor-pointer min-h-[46px]"
              style={
                active
                  ? {
                      backgroundColor: isWorkspace ? 'var(--mint-primary)' : 'var(--teal)',
                      color: isWorkspace ? 'var(--ink-on-mint)' : '#ffffff',
                    }
                  : {
                      color: isWorkspace ? 'var(--ws-text-secondary)' : 'var(--text-secondary)',
                    }
              }
            >
              <Icon className="w-4 h-4" />
              <span className="truncate max-w-full">{item.shortLabel}</span>
            </button>
          )
        })}
      </nav>
    </div>
  )
}

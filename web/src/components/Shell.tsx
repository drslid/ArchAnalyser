import { useEffect, useState, type ReactNode } from 'react'
import { BookOpen, Boxes, Cable, FolderKanban, Home, LogOut, Megaphone, Menu as MenuIcon, Moon, Plug, ScrollText, Settings, Star, Sun, SunMoon, UserRound, Users, Languages, Check } from 'lucide-react'
import { get, put, type Project } from '../lib/api'
import { LANGS, useI18n } from '../lib/i18n'
import { Link, useRouter } from '../lib/router'
import { useMe, useSession, useTheme } from '../lib/session'
import { Avatar, cx, IconButton, Menu, MenuItem } from './ui'
import { SEEN_RELEASE } from '../pages/Releases'

/** ArchAnalyser's mark: four linked nodes, an architecture graph in the four Google colours. */
export function Logo({ size = 28 }: { size?: number }) {
  return (
    <svg width={size} height={size} viewBox="0 0 64 64" aria-hidden className="shrink-0">
      <path d="M32 14V34M32 34 13 49M32 34 51 49" stroke="#9aa0a6" strokeWidth="4" strokeLinecap="round" fill="none" />
      <circle cx="32" cy="14" r="10" fill="#4285f4" />
      <circle cx="32" cy="34" r="8" fill="#fbbc04" />
      <circle cx="13" cy="50" r="9" fill="#34a853" />
      <circle cx="51" cy="50" r="9" fill="#ea4335" />
    </svg>
  )
}

export function Wordmark({ className }: { className?: string }) {
  return <span className={cx('text-[22px] leading-none font-normal text-muted', className)}>ArchAnalyser</span>
}

/** Language picker used in the app bar and on the sign-in pages. */
export function LanguageMenu({ compact }: { compact?: boolean }) {
  const { lang, setLang, t } = useI18n()
  const { theme } = useTheme()
  const { me } = useSession()
  const choose = (code: (typeof LANGS)[number]['code']) => {
    setLang(code)
    if (me?.stage === 'ok') {
      const u = me.user
      savePrefs({ name: u.name, lang: code, theme, notifyScans: u.notifyScans })
    }
  }
  return (
    <Menu
      trigger={(_, toggle) =>
        compact ? (
          <IconButton label={t('common.language')} onClick={toggle}>
            <Languages size={20} />
          </IconButton>
        ) : (
          <button type="button" onClick={toggle} className="inline-flex h-9 items-center gap-2 rounded-full px-3 text-sm font-medium text-muted hover:bg-fg/8">
            <Languages size={18} />
            {LANGS.find((l) => l.code === lang)?.name}
          </button>
        )
      }
    >
      {(close) =>
        LANGS.map((l) => (
          <MenuItem
            key={l.code}
            onClick={() => {
              choose(l.code)
              close()
            }}
            icon={l.code === lang ? <Check size={18} /> : <span className="inline-block w-[18px]" />}
          >
            <span lang={l.code}>{l.name}</span>
          </MenuItem>
        ))
      }
    </Menu>
  )
}

function savePrefs(body: Record<string, unknown>) {
  put('/me', body).catch(() => {})
}

function ThemeButton() {
  const { theme, setTheme } = useTheme()
  const { t, lang } = useI18n()
  const { me } = useSession()
  const label = t('common.theme') + ': ' + (theme === 'light' ? t('common.themeLight') : theme === 'dark' ? t('common.themeDark') : t('common.themeSystem'))
  const icon = theme === 'light' ? <Sun size={20} /> : theme === 'dark' ? <Moon size={20} /> : <SunMoon size={20} />
  const choose = (next: '' | 'light' | 'dark') => {
    setTheme(next)
    if (me?.stage === 'ok') {
      const u = me.user
      savePrefs({ name: u.name, lang, theme: next, notifyScans: u.notifyScans })
    }
  }
  const options: ['' | 'light' | 'dark', string, ReactNode][] = [
    ['', t('common.themeSystem'), <SunMoon size={18} key="s" />],
    ['light', t('common.themeLight'), <Sun size={18} key="l" />],
    ['dark', t('common.themeDark'), <Moon size={18} key="d" />],
  ]
  return (
    <Menu
      trigger={(_, toggle) => (
        <IconButton label={label} onClick={toggle}>
          {icon}
        </IconButton>
      )}
    >
      {(close) =>
        options.map(([value, text, ic]) => (
          <MenuItem
            key={value || 'system'}
            icon={ic}
            onClick={() => {
              choose(value)
              close()
            }}
          >
            <span className="flex-1">{text}</span>
            {theme === value && <Check size={18} className="text-primary" />}
          </MenuItem>
        ))
      }
    </Menu>
  )
}

function NavItem({ to, icon, label, active, onNavigate, rail, dot }: { to: string; icon: ReactNode; label: string; active: boolean; onNavigate: () => void; rail?: boolean; dot?: string }) {
  return (
    <Link
      to={to}
      onClick={onNavigate}
      aria-current={active ? 'page' : undefined}
      title={rail ? label : undefined}
      className={cx(
        'flex h-12 items-center gap-3 rounded-full text-sm transition-colors',
        rail ? 'lg:justify-center lg:px-0 px-4' : 'px-4',
        active ? 'bg-primary-c font-medium text-on-primary-c' : 'text-fg hover:bg-fg/8',
      )}
    >
      <span className={cx('relative shrink-0', !active && 'text-muted')}>
        {icon}
        {dot && <span className="absolute -end-0.5 -top-0.5 size-2.5 rounded-full bg-primary ring-2 ring-surface" />}
      </span>
      <span className={cx('truncate', rail && 'lg:sr-only')}>{label}</span>
      {dot && <span className="sr-only">{dot}</span>}
    </Link>
  )
}

function NavGroup({ title, rail, children }: { title?: string; rail: boolean; children: ReactNode }) {
  return (
    <div className="mt-2 first:mt-0">
      {title && (
        <div className={cx('mt-3 mb-1 border-t border-line px-4 pt-4 text-xs font-medium text-muted', rail && 'lg:sr-only')} role="presentation">
          {title}
        </div>
      )}
      {title && rail && <div className="mx-auto my-2 hidden h-px w-8 bg-line lg:block" />}
      <div className="flex flex-col gap-0.5">{children}</div>
    </div>
  )
}

// collapsed state of the desktop menu, remembered separately for the explorer (collapsed by default)
function useRail(full: boolean): [boolean, (v: boolean) => void] {
  const key = full ? 'aa-nav-rail-full' : 'aa-nav-rail'
  const read = () => {
    const v = localStorage.getItem(key)
    return v === null ? full : v === '1'
  }
  const [rail, setRail] = useState(read)
  useEffect(() => setRail(read()), [key])
  return [
    rail,
    (v: boolean) => {
      localStorage.setItem(key, v ? '1' : '0')
      setRail(v)
    },
  ]
}

export function Shell({ children, full }: { children: ReactNode; full?: boolean }) {
  const me = useMe()
  const { logout, meta } = useSession()
  const { t } = useI18n()
  const { path, navigate } = useRouter()
  const [open, setOpen] = useState(false)
  const [rail, setRail] = useRail(!!full)
  const [favorites, setFavorites] = useState<Project[]>([])
  const [seen, setSeen] = useState(() => localStorage.getItem(SEEN_RELEASE))

  useEffect(() => {
    get<Project[]>('/projects')
      .then((ps) => setFavorites(ps.filter((p) => p.favorite)))
      .catch(() => {})
  }, [path])

  useEffect(() => {
    const onSeen = () => setSeen(localStorage.getItem(SEEN_RELEASE))
    // the page may have marked the version seen before this listener existed (child effects run first)
    onSeen()
    window.addEventListener('aa-release-seen', onSeen)
    return () => window.removeEventListener('aa-release-seen', onSeen)
  }, [])

  const role = me.user.role
  const staff = role === 'admin' || role === 'support'
  const unseen = !!meta?.version && seen !== meta.version
  const isActive = (prefix: string) => (prefix === '/' ? path === '/' : path === prefix || path.startsWith(prefix + '/'))
  const close = () => setOpen(false)
  const signOut = async () => {
    close()
    await logout()
    navigate('/login', { replace: true })
  }
  // the drawer (small screens) always shows labels
  const r = rail && !open
  const toggleNav = () => (window.matchMedia('(min-width: 1024px)').matches ? setRail(!rail) : setOpen((o) => !o))

  return (
    <div className="flex min-h-full flex-col">
      <a href="#main" className="sr-only focus:not-sr-only focus:fixed focus:top-2 focus:start-2 focus:z-[60] focus:rounded-full focus:bg-primary focus:px-4 focus:py-2 focus:text-on-primary">
        Skip to content
      </a>
      <header className="sticky top-0 z-40 flex h-16 shrink-0 items-center gap-1 border-b border-line bg-surface px-2 sm:px-4">
        <IconButton label={t('nav.menu')} onClick={toggleNav}>
          <MenuIcon size={22} />
        </IconButton>
        <Link to="/" onClick={close} className="ms-1 flex min-w-0 items-center gap-2.5 rounded-full px-2 py-1">
          <Logo size={32} />
          <Wordmark className="hidden sm:inline" />
        </Link>
        {meta?.orgName && meta.orgName !== 'ArchAnalyser' && <span className="ms-2 hidden max-w-[16rem] truncate border-s border-line ps-4 text-sm text-muted md:inline">{meta.orgName}</span>}
        <div className="ms-auto flex items-center gap-1">
          <LanguageMenu compact />
          <ThemeButton />
          <Menu
            trigger={(_, toggle) => (
              <button type="button" onClick={toggle} aria-label={t('nav.profile')} title={me.user.name || me.user.email} className="ms-1 inline-flex size-10 items-center justify-center rounded-full hover:bg-fg/8">
                <Avatar name={me.user.name} email={me.user.email} size={32} />
              </button>
            )}
          >
            {(done) => (
              <>
                <div className="px-4 pt-2 pb-3 leading-tight">
                  <span className="block max-w-64 truncate text-sm font-medium">{me.user.name || me.user.email}</span>
                  <span className="block max-w-64 truncate text-xs text-muted">{me.user.email}</span>
                  <span className="mt-1 block text-xs text-muted">{t(('role.' + role) as 'role.admin')}</span>
                </div>
                <div className="border-t border-line pt-1.5">
                  <MenuItem
                    icon={<UserRound size={18} />}
                    onClick={() => {
                      done()
                      navigate('/profile')
                    }}
                  >
                    {t('nav.profile')}
                  </MenuItem>
                  <MenuItem
                    icon={<LogOut size={18} className="rtl:rotate-180" />}
                    onClick={() => {
                      done()
                      signOut()
                    }}
                  >
                    {t('nav.signOut')}
                  </MenuItem>
                </div>
              </>
            )}
          </Menu>
        </div>
      </header>
      <div className="flex min-h-0 flex-1">
      {open && <div className="fixed inset-0 top-16 z-30 bg-[var(--scrim)] lg:hidden" onClick={close} />}
      <nav
        data-rail
        aria-label={t('nav.main')}
        className={cx(
          'fixed start-0 top-16 bottom-0 z-40 flex w-72 shrink-0 flex-col overflow-y-auto bg-surface px-3 py-3 transition-[transform,width] lg:sticky lg:top-16 lg:z-0 lg:h-[calc(100dvh-4rem)] lg:self-start lg:translate-x-0 rtl:lg:translate-x-0',
          r ? 'lg:w-[76px]' : 'lg:w-64',
          open ? 'translate-x-0 shadow-e2' : '-translate-x-full rtl:translate-x-full',
        )}
      >
        <NavGroup rail={r}>
          <NavItem rail={r} to="/" icon={<Home size={20} />} label={t('nav.home')} active={isActive('/')} onNavigate={close} />
        </NavGroup>
        <NavGroup rail={r} title={t('nav.mapping')}>
          <NavItem rail={r} to="/spaces" icon={<FolderKanban size={20} />} label={t('nav.spaces')} active={isActive('/spaces')} onNavigate={close} />
          <NavItem rail={r} to="/projects" icon={<Boxes size={20} />} label={t('nav.projects')} active={isActive('/projects')} onNavigate={close} />
        </NavGroup>
        {favorites.length > 0 && !r && (
          <NavGroup rail={r} title={t('nav.favorites')}>
            {favorites.slice(0, 8).map((p) => (
              <NavItem key={p.id} to={'/projects/' + p.id} icon={<Star size={18} />} label={p.name} active={path === '/projects/' + p.id} onNavigate={close} />
            ))}
          </NavGroup>
        )}
        <NavGroup rail={r} title={t('nav.resources')}>
          <NavItem rail={r} to="/connections" icon={<Cable size={20} />} label={t('nav.connections')} active={isActive('/connections')} onNavigate={close} />
          <NavItem rail={r} to="/integrations" icon={<Plug size={20} />} label={t('nav.api')} active={isActive('/integrations')} onNavigate={close} />
        </NavGroup>
        {staff && (
          <NavGroup rail={r} title={t('nav.supervision')}>
            <NavItem rail={r} to="/admin/audit" icon={<ScrollText size={20} />} label={t('nav.audit')} active={isActive('/admin/audit')} onNavigate={close} />
          </NavGroup>
        )}
        {staff && (
          <NavGroup rail={r} title={t('nav.admin')}>
            <NavItem rail={r} to="/admin/users" icon={<Users size={20} />} label={t('nav.users')} active={isActive('/admin/users')} onNavigate={close} />
            {role === 'admin' && <NavItem rail={r} to="/admin/config" icon={<Settings size={20} />} label={t('nav.configuration')} active={isActive('/admin/config')} onNavigate={close} />}
          </NavGroup>
        )}

        <div className="mt-auto flex flex-col gap-0.5 pt-4">
          <NavItem rail={r} to="/help" icon={<BookOpen size={20} />} label={t('nav.help')} active={isActive('/help')} onNavigate={close} />
          <NavItem
            rail={r}
            to="/releases"
            icon={<Megaphone size={20} />}
            label={t('nav.releases')}
            active={isActive('/releases')}
            onNavigate={close}
            dot={unseen ? t('nav.releasesNew') : undefined}
          />
          {meta?.version && <span className={cx('truncate px-4 pt-2 text-xs text-muted tabular-nums', r && 'lg:hidden')}>{t('nav.version', { v: '\u2066' + meta.version + '\u2069' })}</span>}
        </div>
      </nav>

      <div className="flex min-w-0 flex-1 flex-col">
        {full ? (
          <main id="main" className="min-w-0 flex-1">
            {children}
          </main>
        ) : (
          <main id="main" className="min-w-0 flex-1 px-4 pt-6 pb-16 sm:px-6 lg:px-8">
            <div className="mx-auto max-w-6xl">{children}</div>
          </main>
        )}
      </div>
      </div>
    </div>
  )
}

/** Layout of the sign-in, setup and password pages: one centred card on a white page, as on a Google account. */
export function AuthLayout({ children, wide }: { children: ReactNode; wide?: boolean }) {
  return (
    <div className="flex min-h-full flex-col bg-surface-1 sm:items-center sm:justify-center sm:p-6">
      <div className={cx('aa-enter flex w-full flex-1 flex-col bg-surface px-6 py-10 sm:flex-none sm:rounded-[28px] sm:border sm:border-line sm:px-10 sm:py-12', wide ? 'sm:max-w-2xl' : 'sm:max-w-md')}>
        <div className="mb-8 flex items-center gap-3">
          <Logo size={40} />
          <Wordmark className="text-[24px]" />
        </div>
        {children}
      </div>
      <div className={cx('flex justify-end px-4 py-4 sm:w-full', wide ? 'sm:max-w-2xl' : 'sm:max-w-md')}>
        <LanguageMenu />
      </div>
    </div>
  )
}

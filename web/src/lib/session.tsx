import { createContext, useCallback, useContext, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { api, ApiError, get, onUnauthorized, setCSRF, type Me, type Meta } from './api'
import { isLang, useI18n, type TFunc } from './i18n'

// Session, theme and notifications shared by every page.

interface SessionValue {
  me: Me | null
  meta: Meta | null
  ready: boolean
  expired: boolean
  refresh: () => Promise<Me | null>
  logout: () => Promise<void>
}

const SessionContext = createContext<SessionValue>({
  me: null,
  meta: null,
  ready: false,
  expired: false,
  refresh: async () => null,
  logout: async () => {},
})

export function SessionProvider({ children }: { children: ReactNode }) {
  const [me, setMe] = useState<Me | null>(null)
  const [meta, setMeta] = useState<Meta | null>(null)
  const [ready, setReady] = useState(false)
  const [expired, setExpired] = useState(false)
  const { setLang } = useI18n()
  const { setTheme } = useTheme()

  const refresh = useCallback(async () => {
    const metaReq = get<Meta>('/meta')
      .then(setMeta)
      .catch(() => {})
    let m: Me | null = null
    try {
      m = await get<Me>('/auth/me')
      setCSRF(m.csrf || '')
      setMe(m)
      setExpired(false)
      if (m.stage === 'ok') {
        if (isLang(m.user.lang)) setLang(m.user.lang)
        if (m.user.theme === 'light' || m.user.theme === 'dark') setTheme(m.user.theme)
      }
    } catch {
      setCSRF('')
      setMe(null)
    }
    await metaReq
    return m
  }, [setLang, setTheme])

  useEffect(() => {
    refresh().finally(() => setReady(true))
  }, [refresh])

  useEffect(
    () =>
      onUnauthorized(() => {
        setMe((cur) => {
          if (cur) setExpired(true)
          return null
        })
      }),
    [],
  )

  const logout = useCallback(async () => {
    await api('POST', '/auth/logout', {}).catch(() => {})
    setCSRF('')
    setMe(null)
    get<Meta>('/meta').then(setMeta).catch(() => {})
  }, [])

  const value = useMemo(() => ({ me, meta, ready, expired, refresh, logout }), [me, meta, ready, expired, refresh, logout])
  return <SessionContext.Provider value={value}>{children}</SessionContext.Provider>
}

export const useSession = () => useContext(SessionContext)

/** The signed-in user (pages rendered only when signed in). */
export function useMe() {
  const { me } = useSession()
  return me!
}

// Theme: light, dark or follow the system.

type Theme = 'light' | 'dark' | ''

interface ThemeValue {
  theme: Theme
  setTheme: (t: Theme) => void
  dark: boolean
}

const ThemeContext = createContext<ThemeValue>({ theme: '', setTheme: () => {}, dark: false })

export function ThemeProvider({ children }: { children: ReactNode }) {
  const [theme, setThemeState] = useState<Theme>(() => (localStorage.getItem('aa-theme') as Theme) || '')
  const [systemDark, setSystemDark] = useState(() => window.matchMedia('(prefers-color-scheme: dark)').matches)

  useEffect(() => {
    const mq = window.matchMedia('(prefers-color-scheme: dark)')
    const on = () => setSystemDark(mq.matches)
    mq.addEventListener('change', on)
    return () => mq.removeEventListener('change', on)
  }, [])

  const dark = theme === 'dark' || (theme === '' && systemDark)
  useEffect(() => {
    document.documentElement.classList.toggle('dark', dark)
  }, [dark])

  const setTheme = useCallback((t: Theme) => {
    localStorage.setItem('aa-theme', t)
    setThemeState(t)
  }, [])

  const value = useMemo(() => ({ theme, setTheme, dark }), [theme, setTheme, dark])
  return <ThemeContext.Provider value={value}>{children}</ThemeContext.Provider>
}

export const useTheme = () => useContext(ThemeContext)

// Toasts.

interface Toast {
  id: number
  text: string
  kind: 'info' | 'error' | 'success'
}

const ToastContext = createContext<(text: string, kind?: Toast['kind']) => void>(() => {})

export function ToastProvider({ children }: { children: ReactNode }) {
  const [toasts, setToasts] = useState<Toast[]>([])
  const next = useRef(1)
  const push = useCallback((text: string, kind: Toast['kind'] = 'info') => {
    const id = next.current++
    setToasts((ts) => [...ts.filter((t) => t.text !== text), { id, text, kind }].slice(-3))
    window.setTimeout(() => setToasts((ts) => ts.filter((t) => t.id !== id)), kind === 'error' ? 7000 : 4000)
  }, [])
  return (
    <ToastContext.Provider value={push}>
      {children}
      <div className="pointer-events-none fixed inset-x-0 bottom-4 z-[100] flex flex-col items-center gap-2 px-4" role="status" aria-live="polite">
        {toasts.map((t) => (
          <div
            key={t.id}
            className={
              'aa-enter pointer-events-auto max-w-lg rounded-lg px-4 py-3 text-sm shadow-e2 ' +
              (t.kind === 'error' ? 'bg-error-c text-on-error-c' : 'bg-[#303030] text-[#f2f2f2] dark:bg-[#e3e3e3] dark:text-[#1f1f1f]')
            }
          >
            {t.text}
          </div>
        ))}
      </div>
    </ToastContext.Provider>
  )
}

export const useToast = () => useContext(ToastContext)

/** Turns an API error into a translated message. */
export function errorText(t: TFunc, e: unknown): string {
  if (e instanceof ApiError) {
    switch (e.code) {
      case 'network':
        return t('common.network')
      case 'forbidden':
        return t('common.forbidden')
      case 'not_found':
        return t('common.notFound')
      case 'rate_limited':
        return t('common.rateLimited')
      case 'internal':
        return t('common.error')
    }
    return e.message || t('common.error')
  }
  return t('common.error')
}

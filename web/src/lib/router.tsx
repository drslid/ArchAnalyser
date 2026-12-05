import { createContext, useCallback, useContext, useEffect, useMemo, useState, type AnchorHTMLAttributes, type ReactNode } from 'react'

// A small history router: enough for this app, no extra dependency.

interface RouterValue {
  path: string
  search: URLSearchParams
  navigate: (to: string, opts?: { replace?: boolean }) => void
}

const RouterContext = createContext<RouterValue>({ path: '/', search: new URLSearchParams(), navigate: () => {} })

const guards = new Set<() => boolean>()

/** Registers a check run before leaving the page (returns false to stay). */
export function useLeaveGuard(check: () => boolean) {
  useEffect(() => {
    guards.add(check)
    return () => {
      guards.delete(check)
    }
  }, [check])
}

export function Router({ children }: { children: ReactNode }) {
  const [loc, setLoc] = useState(() => ({ path: window.location.pathname, search: window.location.search }))

  useEffect(() => {
    const onPop = () => setLoc({ path: window.location.pathname, search: window.location.search })
    window.addEventListener('popstate', onPop)
    return () => window.removeEventListener('popstate', onPop)
  }, [])

  const navigate = useCallback((to: string, opts?: { replace?: boolean }) => {
    for (const g of guards) if (!g()) return
    const url = new URL(to, window.location.origin)
    if (opts?.replace) window.history.replaceState(null, '', url)
    else window.history.pushState(null, '', url)
    setLoc({ path: url.pathname, search: url.search })
    if (!url.hash) window.scrollTo(0, 0)
  }, [])

  const value = useMemo(() => ({ path: loc.path, search: new URLSearchParams(loc.search), navigate }), [loc, navigate])
  return <RouterContext.Provider value={value}>{children}</RouterContext.Provider>
}

export const useRouter = () => useContext(RouterContext)

/** Matches '/projects/:id' against a path; returns the parameters or null. */
export function match(pattern: string, path: string): Record<string, string> | null {
  const p = pattern.split('/').filter(Boolean)
  const s = path.split('/').filter(Boolean)
  if (p.length !== s.length) return null
  const params: Record<string, string> = {}
  for (let i = 0; i < p.length; i++) {
    if (p[i].startsWith(':')) params[p[i].slice(1)] = decodeURIComponent(s[i])
    else if (p[i] !== s[i]) return null
  }
  return params
}

export function Link({ to, onClick, ...props }: AnchorHTMLAttributes<HTMLAnchorElement> & { to: string }) {
  const { navigate } = useRouter()
  return (
    <a
      href={to}
      onClick={(e) => {
        onClick?.(e)
        if (e.defaultPrevented || e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey || props.target) return
        e.preventDefault()
        navigate(to)
      }}
      {...props}
    />
  )
}

/** Reads a token from the URL fragment (#token=…), which never reaches server logs. */
export function hashParam(name: string): string {
  return new URLSearchParams(window.location.hash.slice(1)).get(name) || ''
}

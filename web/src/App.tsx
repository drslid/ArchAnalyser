import { lazy, Suspense, useEffect } from 'react'
import { useI18n } from './lib/i18n'
import { match, useRouter } from './lib/router'
import { useSession } from './lib/session'
import { Shell } from './components/Shell'
import { Spinner } from './components/ui'
import { LoginPage, SetPasswordPage, SetupPage } from './pages/Auth'
import { DashboardPage } from './pages/Dashboard'
import { SpacesPage } from './pages/Spaces'
import { SpacePage } from './pages/Space'
import { ProjectPage } from './pages/Project'

const ExplorerPage = lazy(() => import('./pages/Explorer').then((m) => ({ default: m.ExplorerPage })))
import { ProfilePage } from './pages/Profile'
import { HelpPage } from './pages/Help'
import { ProjectsPage } from './pages/Projects'
import { IntegrationsPage } from './pages/Integrations'
import { ConnectionsPage } from './pages/Connections'
import { ReleasesPage } from './pages/Releases'
import { ReviewPage } from './pages/Review'
import { UsersPage } from './pages/admin/Users'
import { SettingsPage } from './pages/admin/Settings'
import { AuditPage } from './pages/admin/Audit'

const pages: { path: string; page: () => React.ReactNode; roles?: string[]; full?: boolean }[] = [
  { path: '/', page: () => <DashboardPage /> },
  { path: '/spaces', page: () => <SpacesPage /> },
  { path: '/spaces/:id', page: () => <SpacePage /> },
  { path: '/projects', page: () => <ProjectsPage /> },
  { path: '/projects/:id', page: () => <ProjectPage /> },
  { path: '/projects/:id/review', page: () => <ReviewPage /> },
  { path: '/projects/:id/explore', page: () => (
      <Suspense fallback={<div className="flex h-[calc(100dvh-4rem)] items-center justify-center text-primary"><Spinner size={32} /></div>}>
        <ExplorerPage />
      </Suspense>
    ), full: true },
  { path: '/profile', page: () => <ProfilePage /> },
  { path: '/integrations', page: () => <IntegrationsPage /> },
  { path: '/connections', page: () => <ConnectionsPage /> },
  { path: '/help', page: () => <HelpPage /> },
  { path: '/admin/users', page: () => <UsersPage />, roles: ['admin', 'support'] },
  { path: '/admin/config', page: () => <SettingsPage />, roles: ['admin'] },
  { path: '/admin/settings', page: () => <SettingsPage />, roles: ['admin'] },
  { path: '/releases', page: () => <ReleasesPage /> },
  { path: '/admin/audit', page: () => <AuditPage />, roles: ['admin', 'support'] },
]

export default function App() {
  const { ready, me, meta } = useSession()
  const { path, navigate } = useRouter()
  const { t } = useI18n()

  const publicPage = path === '/setup' || path === '/invite' || path === '/reset'
  const signedIn = me?.stage === 'ok'

  useEffect(() => {
    if (!ready || publicPage) return
    if (meta?.setupRequired && path !== '/setup') {
      navigate('/setup' + window.location.hash, { replace: true })
      return
    }
    if (!signedIn && path !== '/login') navigate('/login' + (path !== '/' ? '?next=' + encodeURIComponent(path + window.location.search) : ''), { replace: true })
    if (signedIn && path === '/login') navigate('/', { replace: true })
  }, [ready, signedIn, path, publicPage, meta, navigate])

  useEffect(() => {
    document.title = 'ArchAnalyser'
  }, [path])

  if (!ready)
    return (
      <div className="flex h-full items-center justify-center text-primary">
        <Spinner size={32} />
      </div>
    )
  if (path === '/setup') return <SetupPage />
  if (path === '/invite') return <SetPasswordPage kind="invite" />
  if (path === '/reset') return <SetPasswordPage kind="reset" />
  if (!signedIn) return <LoginPage />

  const route = pages.find((p) => match(p.path, path))
  const allowed = route && (!route.roles || route.roles.includes(me!.user.role))
  return (
    <Shell full={allowed && route.full}>
      {allowed ? (
        route.page()
      ) : (
        <div className="py-20 text-center">
          <div className="text-6xl font-light text-muted">404</div>
          <p className="mt-2 text-muted">{t('common.notFound')}</p>
        </div>
      )}
    </Shell>
  )
}

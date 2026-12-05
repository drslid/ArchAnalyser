// Every AWS connection the user can see, across spaces: status, last test, projects using it, and
// guided creation (choose the space, fill in the form, set up the role, automatic test).
import { useCallback, useEffect, useMemo, useState } from 'react'
import { Cable, ChevronRight, FolderKanban, Plus, Search } from 'lucide-react'
import { get, type Space } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { useSession } from '../lib/session'
import { Button, cx, Dialog, EmptyState, PageHeader, Skeleton } from '../components/ui'
import { ConnectionList, connectionState, methodIcons, type ConnectionItem } from '../components/connections'

/** Statuses, problems first. */
const statuses = ['conn.status.error', 'conn.status.partial', 'conn.status.pending', 'conn.status.unknown', 'conn.status.ok'] as const

const chipClass = (active: boolean) =>
  cx(
    'inline-flex h-8 items-center gap-1.5 rounded-lg border px-3 text-xs font-medium whitespace-nowrap transition-colors',
    active ? 'border-transparent bg-secondary-c text-on-secondary-c' : 'border-line text-muted hover:bg-fg/5',
  )

export function ConnectionsPage() {
  const { t } = useI18n()
  const f = useFormat()
  const { me } = useSession()
  const [items, setItems] = useState<ConnectionItem[] | null>(null)
  const [spaces, setSpaces] = useState<Space[]>([])
  const [filter, setFilter] = useState('')
  const [status, setStatus] = useState('')
  const [picking, setPicking] = useState(false)
  const [createIn, setCreateIn] = useState<string | null>(null)

  const load = useCallback(() => {
    get<ConnectionItem[]>('/connections')
      .then(setItems)
      .catch(() => setItems([]))
  }, [])
  useEffect(() => {
    load()
    get<Space[]>('/spaces')
      .then(setSpaces)
      .catch(() => {})
  }, [load])

  const writable = spaces.filter((s) => s.canWrite)
  const counts = useMemo(() => {
    const m: Record<string, number> = {}
    for (const c of items || []) {
      const l = connectionState(c).label
      m[l] = (m[l] || 0) + 1
    }
    return m
  }, [items])
  const shown = useMemo(() => {
    const q = filter.trim().toLowerCase()
    const rank = (c: ConnectionItem) => statuses.indexOf(connectionState(c).label as (typeof statuses)[number])
    return (items || [])
      .filter((c) => !status || connectionState(c).label === status)
      .filter((c) => !q || [c.name, c.accountId, c.spaceName || '', ...(c.projects || []).map((p) => p.name)].some((s) => s.toLowerCase().includes(q)))
      .sort((a, b) => rank(a) - rank(b) || (a.spaceName || '').localeCompare(b.spaceName || '') || a.name.localeCompare(b.name))
  }, [items, filter, status])

  const create = () => (writable.length === 1 ? setCreateIn(writable[0].id) : setPicking(true))
  const methods = (['role', 'keys', 'profile', 'server'] as const).filter(
    (m) => (m !== 'profile' || me?.features?.profiles) && (m !== 'server' || me?.features?.serverIdentity),
  )

  return (
    <div className="aa-enter flex flex-col gap-6">
      <PageHeader
        title={t('nav.connections')}
        subtitle={t('connections.subtitle')}
        actions={
          writable.length > 0 && (
            <Button icon={<Plus size={18} />} onClick={create}>
              {t('conn.new')}
            </Button>
          )
        }
      />

      {items && (
        <details open={items.length === 0} className="group rounded-3xl bg-surface-1 px-5 py-4">
          <summary className="cursor-pointer text-sm font-medium">{t('connections.howTitle')}</summary>
          <ul className="mt-4 grid gap-4 sm:grid-cols-2">
            {methods.map((m) => {
              const Icon = methodIcons[m]
              return (
                <li key={m} className="flex gap-3">
                  <Icon size={20} className="mt-0.5 shrink-0 text-primary" />
                  <div className="min-w-0">
                    <p className="text-sm font-medium">{t(('conn.m.' + m) as 'conn.m.role')}</p>
                    <p className="mt-0.5 text-xs leading-relaxed text-muted">{t(('conn.m.' + m + '.d') as 'conn.m.role.d')}</p>
                  </div>
                </li>
              )
            })}
          </ul>
          <p className="mt-4 text-xs leading-relaxed text-muted">{t('connections.howNote')}</p>
        </details>
      )}

      {items && items.length > 0 && (
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex h-10 w-full max-w-sm items-center gap-2 rounded-full bg-surface-1 px-4 text-sm focus-within:ring-2 focus-within:ring-primary/40">
            <Search size={18} className="shrink-0 text-muted" />
            <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('connections.filter')} aria-label={t('connections.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
          </label>
          <div role="group" aria-label={t('connections.byStatus')} className="flex flex-wrap gap-2">
            <button type="button" aria-pressed={!status} onClick={() => setStatus('')} className={chipClass(!status)}>
              {t('connections.all')} <span className="tabular-nums">{f.number(items.length)}</span>
            </button>
            {statuses
              .filter((s) => counts[s])
              .map((s) => (
                <button key={s} type="button" aria-pressed={status === s} onClick={() => setStatus(status === s ? '' : s)} className={chipClass(status === s)}>
                  {t(s)} <span className="tabular-nums">{f.number(counts[s])}</span>
                </button>
              ))}
          </div>
        </div>
      )}

      {!items && <Skeleton className="h-48" />}
      {items && items.length === 0 && (
        <EmptyState
          icon={<Cable size={28} />}
          title={t('conn.empty')}
          text={writable.length ? t('onboard.s2d') : t('connections.noSpace')}
          action={
            writable.length > 0 ? (
              <Button icon={<Plus size={18} />} onClick={create}>
                {t('conn.new')}
              </Button>
            ) : (
              <Link to="/spaces" className="inline-flex h-10 items-center rounded-full bg-primary px-6 text-sm font-medium text-on-primary">
                {t('nav.spaces')}
              </Link>
            )
          }
        />
      )}
      {items && items.length > 0 && shown.length === 0 && <p className="py-10 text-center text-sm text-muted">{t('connections.noMatch')}</p>}
      {/* Mounted even when empty or filtered out: it holds the creation and test dialogs. */}
      {items && <ConnectionList items={shown} showSpace createIn={createIn} onCreateDone={() => setCreateIn(null)} onChanged={load} />}

      <Dialog
        open={picking}
        onClose={() => setPicking(false)}
        title={t('connections.pickSpace')}
        actions={
          <Button variant="text" onClick={() => setPicking(false)}>
            {t('common.cancel')}
          </Button>
        }
      >
        <p className="mb-4 text-sm leading-relaxed text-muted">{t('connections.pickSpaceHint')}</p>
        <ul className="flex flex-col gap-2 pb-2">
          {writable.map((s) => (
            <li key={s.id}>
              <button
                type="button"
                onClick={() => {
                  setPicking(false)
                  setCreateIn(s.id)
                }}
                className="flex w-full items-center gap-3 rounded-2xl border border-line px-4 py-3 text-start transition-colors hover:bg-fg/4 focus-visible:ring-2 focus-visible:ring-primary/40 focus-visible:outline-none"
              >
                <FolderKanban size={20} className="shrink-0 text-muted" />
                <span className="min-w-0 flex-1">
                  <span className="block text-sm font-medium">{s.name}</span>
                  {s.description && <span className="block truncate text-xs text-muted">{s.description}</span>}
                </span>
                <ChevronRight size={18} className="shrink-0 text-muted rtl:rotate-180" />
              </button>
            </li>
          ))}
        </ul>
      </Dialog>
    </div>
  )
}

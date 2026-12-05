import { useCallback, useEffect, useState } from 'react'
import { Download, ScrollText, Search, X } from 'lucide-react'
import { get, type AuditEntry, type Role } from '../../lib/api'
import { useFormat, useI18n } from '../../lib/i18n'
import { Badge, Button, Card, EmptyState, PageHeader, Pagination, Skeleton, type Tone } from '../../components/ui'

const CATEGORIES = ['auth', 'user', 'space', 'connection', 'organization', 'project', 'scan', 'schedule', 'export', 'share', 'ai', 'mail', 'settings', 'audit'] as const
const ROLES: Role[] = ['admin', 'architect', 'reader', 'support']
const PAGE = 50

type Filters = { q: string; type: string; action: string; user: string; role: string; from: string; to: string }
const noFilters: Filters = { q: '', type: '', action: '', user: '', role: '', from: '', to: '' }
type Facets = { actions: string[]; users: { id: string; email: string; name: string }[] }

function actionTone(action: string): Tone {
  if (/failed|locked|denied|deleted|revoked|purged|disabled|cancelled/.test(action)) return 'error'
  if (/created|invited|login|enabled|imported|started|confirmed|finished/.test(action)) return 'success'
  if (/updated|saved|reset|changed|tested|exported|sent/.test(action)) return 'warning'
  return 'neutral'
}

export function AuditPage() {
  const { t } = useI18n()
  const f = useFormat()
  const [filters, setFilters] = useState<Filters>(noFilters)
  const [page, setPage] = useState(0)
  const [entries, setEntries] = useState<AuditEntry[] | null>(null)
  const [total, setTotal] = useState(0)
  const [facets, setFacets] = useState<Facets | null>(null)

  const params = useCallback(
    (paged: boolean) => {
      const p = new URLSearchParams()
      if (filters.q) p.set('q', filters.q)
      const action = filters.action || (filters.type ? filters.type + '.' : '')
      if (action) p.set('action', action)
      if (filters.user) p.set('user', filters.user)
      if (filters.role) p.set('role', filters.role)
      if (filters.from) p.set('from', new Date(filters.from).toISOString().slice(0, 19) + 'Z')
      if (filters.to) p.set('to', new Date(filters.to + 'T23:59:59').toISOString().slice(0, 19) + 'Z')
      if (paged) {
        p.set('limit', String(PAGE))
        p.set('offset', String(page * PAGE))
      }
      return p
    },
    [filters, page],
  )

  useEffect(() => {
    const h = window.setTimeout(() => {
      const p = params(true)
      if (!facets) p.set('facets', '1')
      get<{ entries: AuditEntry[]; total: number; facets?: Facets }>('/admin/audit?' + p)
        .then((r) => {
          setEntries(r.entries)
          setTotal(r.total)
          if (r.facets) setFacets(r.facets)
        })
        .catch(() => setEntries([]))
    }, 250)
    return () => window.clearTimeout(h)
  }, [params]) // eslint-disable-line react-hooks/exhaustive-deps

  const set = (k: keyof Filters, v: string) => {
    setFilters((x) => ({ ...x, [k]: v, ...(k === 'type' ? { action: '' } : {}) }))
    setPage(0)
  }
  const filtering = Object.values(filters).some(Boolean)

  const csv = () => {
    window.location.href = '/api/admin/audit.csv?' + params(false)
  }
  const sel = 'h-9 min-w-0 rounded-lg border border-line bg-surface px-2 text-sm'

  return (
    <div className="aa-enter">
      <PageHeader
        title={t('audit.title')}
        subtitle={entries ? t('audit.count', { n: f.number(total) }) : undefined}
        actions={
          <Button variant="outlined" icon={<Download size={18} />} onClick={csv}>
            {t('audit.export')}
          </Button>
        }
      />
      <Card className="overflow-hidden">
        <div className="flex flex-wrap items-center gap-2 border-b border-line/70 bg-surface-1 p-3">
          <label className="flex h-9 min-w-56 flex-1 items-center gap-2 rounded-lg border border-line bg-surface px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40">
            <Search size={16} className="shrink-0 text-muted" />
            <input value={filters.q} onChange={(e) => set('q', e.target.value)} placeholder={t('audit.search')} aria-label={t('common.search')} className="min-w-0 flex-1 bg-transparent outline-none" />
          </label>
          <select className={sel} value={filters.type} onChange={(e) => set('type', e.target.value)} aria-label={t('audit.target')}>
            <option value="">{t('audit.allTypes')}</option>
            {CATEGORIES.map((c) => (
              <option key={c} value={c}>
                {t(('audit.cat.' + c) as 'audit.cat.auth')}
              </option>
            ))}
          </select>
          <select className={sel} value={filters.action} onChange={(e) => set('action', e.target.value)} aria-label={t('audit.action')}>
            <option value="">{t('audit.allActions')}</option>
            {(facets?.actions || [])
              .filter((a) => !filters.type || a.startsWith(filters.type + '.'))
              .map((a) => (
                <option key={a} value={a}>
                  {a}
                </option>
              ))}
          </select>
          <select className={sel} value={filters.user} onChange={(e) => set('user', e.target.value)} aria-label={t('audit.user')}>
            <option value="">{t('audit.allUsers')}</option>
            {(facets?.users || []).map((u) => (
              <option key={u.id} value={u.id}>
                {u.name ? u.name + ' · ' + u.email : u.email}
              </option>
            ))}
          </select>
          <select className={sel} value={filters.role} onChange={(e) => set('role', e.target.value)} aria-label={t('common.role')}>
            <option value="">{t('audit.allRoles')}</option>
            {ROLES.map((r) => (
              <option key={r} value={r}>
                {t(('role.' + r) as 'role.admin')}
              </option>
            ))}
          </select>
          <input type="date" className={sel} value={filters.from} onChange={(e) => set('from', e.target.value)} aria-label={t('audit.from')} title={t('audit.from')} />
          <input type="date" className={sel} value={filters.to} onChange={(e) => set('to', e.target.value)} aria-label={t('audit.to')} title={t('audit.to')} />
          {filtering && (
            <button
              type="button"
              onClick={() => (setFilters(noFilters), setPage(0))}
              className="inline-flex h-9 items-center gap-1 rounded-full px-3 text-sm font-medium text-primary hover:bg-primary/8"
            >
              <X size={16} /> {t('common.reset')}
            </button>
          )}
        </div>
        {!entries ? (
          <div className="p-4">
            <Skeleton className="h-80" />
          </div>
        ) : entries.length === 0 ? (
          <EmptyState icon={<ScrollText size={28} />} title={t('audit.empty')} text={filtering ? t('audit.emptyFiltered') : undefined} />
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1000px] text-sm">
              <thead>
                <tr className="border-b border-line/70 text-xs text-muted">
                  <th className="px-4 py-3 text-start font-medium">{t('audit.date')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('audit.action')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('audit.user')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('common.role')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('audit.target')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('audit.detail')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('audit.ip')}</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/60">
                {entries.map((e) => (
                  <tr key={e.id} className="align-top hover:bg-fg/3">
                    <td className="px-4 py-2.5 whitespace-nowrap text-muted">{f.dateTime(e.at)}</td>
                    <td className="px-3 py-2.5">
                      <Badge tone={actionTone(e.action)} className="font-mono">
                        <span dir="ltr">{e.action}</span>
                      </Badge>
                    </td>
                    <td className="max-w-56 px-3 py-2.5">
                      {e.email ? (
                        <>
                          <div className="truncate">{e.name || e.email}</div>
                          {e.name && <div className="truncate text-xs text-muted">{e.email}</div>}
                        </>
                      ) : (
                        <span className="text-muted">{t('audit.system')}</span>
                      )}
                    </td>
                    <td className="px-3 py-2.5 whitespace-nowrap">{e.role ? t(('role.' + e.role) as 'role.admin') : <span className="text-muted">—</span>}</td>
                    <td className="max-w-56 truncate px-3 py-2.5" title={e.target}>
                      {e.target}
                    </td>
                    <td className="max-w-80 px-3 py-2.5 text-muted">
                      <div className="line-clamp-2 [overflow-wrap:anywhere]" title={e.detail}>
                        {e.detail}
                      </div>
                    </td>
                    <td className="px-3 py-2.5 font-mono text-xs text-muted" dir="ltr">
                      {e.ip}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
        <Pagination page={page} total={total} size={PAGE} onChange={setPage} />
      </Card>
    </div>
  )
}

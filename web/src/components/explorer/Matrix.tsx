import { useEffect, useMemo, useState } from 'react'
import { Globe, ListTree, Network, Search, ShieldCheck } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, type Matrix, type MatrixAxis } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { cx, EmptyState, Skeleton } from '../ui'

function short(p: string) {
  return p.startsWith('tcp/') ? p.slice(4) : p
}

function KindIcon({ kind }: { kind: MatrixAxis['kind'] }) {
  const cls = 'shrink-0'
  switch (kind) {
    case 'internet':
      return <Globe size={14} className={cx(cls, 'text-error')} />
    case 'cidr':
      return <Network size={14} className={cx(cls, 'text-muted')} />
    case 'prefix-list':
      return <ListTree size={14} className={cx(cls, 'text-muted')} />
  }
  return <ShieldCheck size={14} className={cx(cls, 'text-[#dd344c]')} />
}

/** Inbound security group matrix: rows may connect to columns on the ports shown. */
export function SGMatrix({ scanId, scope, onOpen }: { scanId: string; scope: Scope; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const [m, setM] = useState<Matrix | null>(null)
  const [failed, setFailed] = useState(false)
  const [filter, setFilter] = useState('')
  const [hover, setHover] = useState<[number, number] | null>(null)
  const query = scopeParams(scope).toString()

  useEffect(() => {
    let live = true
    setM(null)
    setFailed(false)
    get<Matrix>(`/scans/${scanId}/sg-matrix?${query}`)
      .then((r) => live && setM(r))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  const view = useMemo(() => {
    if (!m) return null
    const q = filter.trim().toLowerCase()
    const match = (a: MatrixAxis) => !q || a.name.toLowerCase().includes(q) || (a.sub || '').toLowerCase().includes(q)
    const cells = new Map<string, string[]>()
    for (const c of m.cells) cells.set(c.s + ':' + c.t, c.ports)
    // a filter keeps the rows and columns that match, with what they are connected to
    const rows = new Set<number>()
    const cols = new Set<number>()
    m.sources.forEach((s, i) => match(s) && rows.add(i))
    m.targets.forEach((tg, i) => match(tg) && cols.add(i))
    if (q) {
      for (const c of m.cells) {
        if (rows.has(c.s)) cols.add(c.t)
        if (cols.has(c.t) && match(m.targets[c.t])) rows.add(c.s)
      }
    }
    return {
      rows: [...rows].sort((a, b) => a - b),
      cols: [...cols].sort((a, b) => a - b),
      cells,
    }
  }, [m, filter])

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-line/70 px-4 py-2.5">
        <div className="min-w-0">
          <h2 className="text-base font-medium">{t('matrix.title')}</h2>
          <p className="text-xs text-muted">{t('matrix.help')}</p>
        </div>
        <label className="ms-auto flex h-9 w-full max-w-xs items-center gap-2 rounded-full bg-surface-1 px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40 sm:w-72">
          <Search size={16} className="shrink-0 text-muted" />
          <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('tables.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
        </label>
      </div>
      <div className="min-h-0 flex-1 overflow-auto" onMouseLeave={() => setHover(null)}>
        {!m && !failed && (
          <div className="space-y-2 p-4">
            <Skeleton className="h-40" />
            <Skeleton className="h-64" />
          </div>
        )}
        {failed && <EmptyState icon={<ShieldCheck size={28} />} title={t('common.error')} />}
        {m && view && (m.targets.length === 0 || view.cols.length === 0) && <EmptyState icon={<ShieldCheck size={28} />} title={t('matrix.empty')} />}
        {m && view && view.cols.length > 0 && (
          <table className="border-separate border-spacing-0 text-xs">
            <thead>
              <tr>
                <th className="sticky start-0 top-0 z-30 min-w-64 border-e border-b border-line/70 bg-surface px-3 py-2 text-start align-bottom text-xs font-medium text-muted">
                  {t('matrix.sources')}
                </th>
                {view.cols.map((ti) => {
                  const tg = m.targets[ti]
                  return (
                    <th key={ti} className={cx('sticky top-0 z-20 h-48 min-w-11 border-b border-line/70 bg-surface px-1 pb-2 align-bottom font-normal', hover?.[1] === ti && 'bg-primary-c')}>
                      <button
                        type="button"
                        onClick={() => onOpen(tg.id!)}
                        className="mx-auto block max-h-44 truncate text-start font-medium hover:text-primary [writing-mode:vertical-rl] rotate-180"
                        data-renderlint-ignore="text-clipped fragile-layout"
                        data-renderlint-reason="a column heading written vertically and cut with an ellipsis; the full name is in the title"
                        title={`${tg.name} (${tg.sub}) · ${t('matrix.members', { n: tg.members || 0 })}`}
                        dir="auto"
                      >
                        {tg.name}
                      </button>
                    </th>
                  )
                })}
              </tr>
            </thead>
            <tbody>
              {view.rows.map((si) => {
                const s = m.sources[si]
                return (
                  <tr key={si}>
                    <th className={cx('sticky start-0 z-10 max-w-72 border-e border-b border-line/40 bg-surface px-3 py-1.5 text-start font-normal', hover?.[0] === si && 'bg-primary-c')}>
                      <div className="flex items-center gap-2">
                        <KindIcon kind={s.kind} />
                        {s.id ? (
                          <button type="button" onClick={() => onOpen(s.id!)} className="min-w-0 truncate text-start font-medium hover:text-primary" title={s.sub} dir="auto">
                            {s.name}
                          </button>
                        ) : (
                          <span className="min-w-0 truncate font-mono" dir="ltr" title={t(('matrix.kind.' + s.kind) as 'matrix.kind.sg')}>
                            {s.name}
                          </span>
                        )}
                      </div>
                    </th>
                    {view.cols.map((ti) => {
                      const ports = view.cells.get(si + ':' + ti)
                      return (
                        <td
                          key={ti}
                          onMouseEnter={() => setHover([si, ti])}
                          className={cx(
                            'border-e border-b border-line/40 px-1 py-1 text-center align-middle font-mono leading-tight whitespace-nowrap',
                            ports && (s.kind === 'internet' ? 'bg-error-c text-on-error-c' : 'bg-primary-c/70 text-on-primary-c'),
                            !ports && (hover?.[0] === si || hover?.[1] === ti) && 'bg-fg/4',
                          )}
                          title={ports ? `${s.name} → ${m.targets[ti].name}: ${ports.join(', ')}` : undefined}
                        >
                          {ports?.map((p) => (
                            <div key={p}>{p === 'all' ? t('matrix.all') : short(p)}</div>
                          ))}
                        </td>
                      )
                    })}
                  </tr>
                )
              })}
            </tbody>
          </table>
        )}
      </div>
    </div>
  )
}

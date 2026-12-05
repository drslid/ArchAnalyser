import { useEffect, useMemo, useState } from 'react'
import { ArrowDown, ArrowUp, FileSpreadsheet, Search, TableProperties } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, TABLES, type Column, type Table, type TableName } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Badge, cx, EmptyState, Skeleton, type Tone } from '../ui'
import { sevLabel } from './Detail'

const sevTone: Record<string, Tone> = { high: 'error', medium: 'warning', low: 'neutral', info: 'primary' }
const PAGE = 300

/** Tables of a scan (services, rules, groups, roles, flows…), filtered by scope. */
export function Tables({ scanId, scope, name, onName, onOpen }: { scanId: string; scope: Scope; name: TableName; onName: (n: TableName) => void; onOpen: (id: string) => void }) {
  const { t, lang } = useI18n()
  const f = useFormat()
  const [table, setTable] = useState<Table | null>(null)
  const [failed, setFailed] = useState(false)
  const [filter, setFilter] = useState('')
  const [sort, setSort] = useState<{ key: string; desc: boolean } | null>(null)
  const [limit, setLimit] = useState(PAGE)

  const query = scopeParams(scope).toString()
  useEffect(() => {
    let live = true
    setTable(null)
    setFailed(false)
    setSort(null)
    setLimit(PAGE)
    get<Table>(`/scans/${scanId}/tables/${name}?${query}&lang=${lang}`)
      .then((r) => live && setTable(r))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, name, query, lang])

  const rows = useMemo(() => {
    if (!table) return []
    const q = filter.trim().toLowerCase()
    let rs = q ? table.rows.filter((r) => table.columns.some((c) => (r[c.key] || '').toLowerCase().includes(q))) : table.rows
    if (sort) {
      const col = table.columns.find((c) => c.key === sort.key)
      const num = col?.kind === 'number'
      rs = [...rs].sort((a, b) => {
        const x = a[sort.key] || ''
        const y = b[sort.key] || ''
        const r = num ? (parseFloat(x) || 0) - (parseFloat(y) || 0) : x.localeCompare(y, undefined, { numeric: true })
        return sort.desc ? -r : r
      })
    }
    return rs
  }, [table, filter, sort])

  return (
    <div className="flex h-full min-h-0">
      <nav className="hidden w-56 shrink-0 overflow-y-auto border-e border-line/70 p-2 md:block" aria-label={t('explorer.tab.tables')}>
        {TABLES.map((n) => (
          <button
            key={n}
            type="button"
            onClick={() => onName(n)}
            aria-current={n === name ? 'page' : undefined}
            className={cx('block w-full truncate rounded-full px-4 py-2 text-start text-sm', n === name ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
          >
            {t(('explorer.table.' + n) as 'explorer.table.services')}
          </button>
        ))}
      </nav>
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex flex-wrap items-center gap-3 border-b border-line/70 px-4 py-2.5">
          <select
            value={name}
            onChange={(e) => onName(e.target.value as TableName)}
            className="h-9 rounded-full border border-line bg-surface px-3 text-sm md:hidden"
            aria-label={t('explorer.tab.tables')}
          >
            {TABLES.map((n) => (
              <option key={n} value={n}>
                {t(('explorer.table.' + n) as 'explorer.table.services')}
              </option>
            ))}
          </select>
          <h2 className="hidden text-base font-medium md:block">{table?.title || t(('explorer.table.' + name) as 'explorer.table.services')}</h2>
          {table && <span className="text-sm text-muted tabular-nums">{t('tables.rows', { n: f.number(rows.length) })}</span>}
          {table && table.rows.length > 0 && (
            <a
              href={`/api/scans/${scanId}/tables/${name}?${query}&lang=${lang}&format=csv`}
              download
              className="inline-flex h-9 items-center gap-2 rounded-full border border-line px-3 text-sm font-medium hover:bg-fg/5"
            >
              <FileSpreadsheet size={16} className="text-muted" />
              {t('tables.csv')}
            </a>
          )}
          <label className="ms-auto flex h-9 w-full max-w-xs items-center gap-2 rounded-full bg-surface-1 px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40 sm:w-72">
            <Search size={16} className="shrink-0 text-muted" />
            <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('tables.filter')} aria-label={t('tables.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
          </label>
        </div>
        <div className="min-h-0 flex-1 overflow-auto">
          {!table && !failed && (
            <div className="space-y-2 p-4">
              {[0, 1, 2, 3, 4].map((i) => (
                <Skeleton key={i} className="h-9" />
              ))}
            </div>
          )}
          {failed && <EmptyState icon={<TableProperties size={28} />} title={t('common.error')} />}
          {table && rows.length === 0 && <EmptyState icon={<TableProperties size={28} />} title={t('tables.empty')} />}
          {table && rows.length > 0 && (
            <table className="w-full min-w-max border-separate border-spacing-0 text-xs">
              <thead className="sticky top-0 z-10 bg-surface">
                <tr>
                  {table.columns.map((c) => (
                    <th key={c.key} className="border-b border-line/70 px-3 py-2 text-start font-medium text-muted">
                      <button
                        type="button"
                        className="inline-flex items-center gap-1 hover:text-fg"
                        onClick={() => setSort((s) => (s?.key === c.key ? (s.desc ? null : { key: c.key, desc: true }) : { key: c.key, desc: false }))}
                      >
                        {c.label}
                        {sort?.key === c.key && (sort.desc ? <ArrowDown size={12} /> : <ArrowUp size={12} />)}
                      </button>
                    </th>
                  ))}
                </tr>
              </thead>
              <tbody>
                {rows.slice(0, limit).map((r, i) => (
                  <tr key={i} className="align-top hover:bg-fg/3">
                    {table.columns.map((c) => (
                      <td key={c.key} className={cx('max-w-md border-b border-line/40 px-3 py-2', c.kind === 'number' && 'text-end tabular-nums')}>
                        <Cell col={c} value={r[c.key] || ''} onOpen={r._id ? () => onOpen(r._id) : undefined} t={t} />
                      </td>
                    ))}
                  </tr>
                ))}
              </tbody>
            </table>
          )}
          {table && rows.length > limit && (
            <div className="p-4 text-center">
              <button type="button" onClick={() => setLimit((l) => l + PAGE)} className="rounded-full px-4 py-2 text-sm font-medium text-primary hover:bg-primary/8">
                {t('detail.more', { n: f.number(rows.length - limit) })}
              </button>
            </div>
          )}
        </div>
      </div>
    </div>
  )
}

function Cell({ col, value, onOpen, t }: { col: Column; value: string; onOpen?: () => void; t: ReturnType<typeof useI18n>['t'] }) {
  if (!value) return <span className="text-muted">–</span>
  switch (col.kind) {
    case 'ref':
      return onOpen ? (
        <button type="button" onClick={onOpen} className="text-start font-medium break-all text-primary hover:underline" dir="auto">
          {value}
        </button>
      ) : (
        <span className="break-all">{value}</span>
      )
    case 'code':
      return (
        <code className="font-mono text-[11px] break-all whitespace-pre-wrap" dir="ltr">
          {value}
        </code>
      )
    case 'severity':
      return <Badge tone={sevTone[value] || 'neutral'}>{sevLabel(t, value)}</Badge>
    case 'list': {
      const items = value.split('\n')
      return (
        <ul className="space-y-0.5">
          {items.map((x, i) => (
            <li key={i} className="break-all" dir="auto">
              {x}
            </li>
          ))}
        </ul>
      )
    }
  }
  return (
    <span className="break-words" dir="auto">
      {value}
    </span>
  )
}

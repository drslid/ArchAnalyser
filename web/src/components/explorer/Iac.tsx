import { useEffect, useMemo, useState } from 'react'
import { ChevronDown, ChevronUp, FileCode2, FileSpreadsheet } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, type Iac as Report, type IacGroup, type IacRow, type IacSource } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Alert, Card, cx, EmptyState, Skeleton } from '../ui'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

const PAGE = 50
const GROUPS = 8

function Bar({ value, muted }: { value: number; muted?: boolean }) {
  return (
    <div className="h-1.5 overflow-hidden rounded-full bg-surface-2" aria-hidden>
      <div className={cx('h-full rounded-full', muted ? 'bg-muted' : 'bg-primary')} style={{ width: `${Math.min(100, Math.max(0, value))}%` }} />
    </div>
  )
}

/** Resources of a scope that carry evidence of an infrastructure-as-code tool in their tags, and the ones that carry none. */
export function Iac({ scanId, scope, onOpen }: { scanId: string; scope: Scope; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const [data, setData] = useState<Report | null>(null)
  const [failed, setFailed] = useState(false)
  const [source, setSource] = useState<IacSource | ''>('')
  const [open, setOpen] = useState<Set<string>>(new Set())
  const [more, setMore] = useState<Set<string>>(new Set())
  const [allGroups, setAllGroups] = useState<Set<string>>(new Set())
  const query = scopeParams(scope).toString()

  useEffect(() => {
    let live = true
    setData(null)
    setFailed(false)
    setSource('')
    setOpen(new Set())
    setMore(new Set())
    get<Report>(`/scans/${scanId}/iac?${query}`)
      .then((x) => live && setData(x))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  const r = data?.iac
  const current: IacSource | '' = useMemo(() => {
    if (!r) return ''
    if (source && r.sources.some((s) => s.source === source && s.count > 0)) return source
    return r.sources.find((s) => s.source === 'none' && s.count > 0)?.source || r.sources.find((s) => s.count > 0)?.source || ''
  }, [r, source])
  const groups = useMemo(() => {
    const m = new Map<string, IacRow[]>()
    for (const x of r?.resources || []) {
      if (x.source !== current) continue
      m.set(x.type, [...(m.get(x.type) || []), x])
    }
    return [...m.entries()].sort((a, b) => b[1].length - a[1].length || a[0].localeCompare(b[0]))
  }, [r, current])

  if (failed) return <EmptyState icon={<FileCode2 size={28} />} title={t('common.error')} />
  if (!data || !r)
    return (
      <div className="mx-auto max-w-5xl space-y-3 px-4 py-5 sm:px-6">
        <Skeleton className="h-16" />
        <Skeleton className="h-64" />
      </div>
    )

  const label = (s: IacSource) => t(`iac.src.${s}` as 'iac.src.none')
  const toggle = (set: Set<string>, key: string, apply: (s: Set<string>) => void) => {
    const n = new Set(set)
    if (!n.delete(key)) n.add(key)
    apply(n)
  }
  const evaluated = r.total + r.unknown

  const breakdown = (id: string, title: string, rows: IacGroup[], empty: string) => {
    const shown = allGroups.has(id) ? rows : rows.slice(0, GROUPS)
    return (
      <Card className="p-4 sm:p-5">
        <h3 className="text-base font-medium">{title}</h3>
        <ul className="mt-3 space-y-3">
          {shown.map((g) => (
            <li key={g.key || '-'}>
              <div className="flex items-baseline gap-3 text-sm">
                <span className="min-w-0 flex-1 break-words">{g.key || empty}</span>
                {g.total > 0 ? (
                  <span className="shrink-0 text-xs text-muted tabular-nums">
                    {f.number(g.iac)} / {f.number(g.total)} · {f.percent(g.percent / 100)}
                  </span>
                ) : (
                  <span className="shrink-0 text-xs text-muted">{t('iac.src.unknown')}</span>
                )}
              </div>
              <div className="mt-1">
                <Bar value={g.percent} />
              </div>
            </li>
          ))}
        </ul>
        {rows.length > GROUPS && (
          <button type="button" onClick={() => toggle(allGroups, id, setAllGroups)} className="mt-2 inline-flex min-h-8 items-center rounded-full px-3 text-sm font-medium text-primary hover:bg-primary/8">
            {allGroups.has(id) ? t('advice.fewerTypes') : t('detail.more', { n: f.number(rows.length - GROUPS) })}
          </button>
        )}
      </Card>
    )
  }

  return (
    <div className="mx-auto max-w-5xl space-y-4 px-4 py-5 sm:px-6">
      <Alert tone="primary">{t('iac.intro')}</Alert>
      {r.unknown > 0 && <Alert tone="warning">{t('iac.unknownNote', { n: f.number(r.unknown) })}</Alert>}
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted">
        <span>{t('iac.scanned', { date: f.dateTime(data.scannedAt) })}</span>
        <a href={`/api/scans/${scanId}/iac?${query}&format=csv`} download className="ms-auto inline-flex h-9 items-center gap-2 rounded-full border border-line px-3 text-sm font-medium text-fg hover:bg-fg/5">
          <FileSpreadsheet size={16} className="text-muted" />
          {t('tables.csv')}
        </a>
      </div>

      {evaluated === 0 ? (
        <Card>
          <EmptyState icon={<FileCode2 size={28} />} title={t('iac.empty')} text={t('iac.emptyText')} />
        </Card>
      ) : (
        <>
          <Card className="p-4 sm:p-5">
            <h2 className="text-base font-medium">{t('iac.summary', { n: f.number(r.total) })}</h2>
            <ul className="mt-3 space-y-1">
              {r.sources
                .filter((s) => s.count > 0)
                .map((s) => (
                  <li key={s.source}>
                    <button
                      type="button"
                      aria-pressed={s.source === current}
                      onClick={() => setSource(s.source)}
                      className={cx('block w-full rounded-lg px-3 py-2 text-start', s.source === current ? 'bg-secondary-c text-on-secondary-c' : 'hover:bg-fg/5')}
                      data-renderlint-ignore="button-text-wrap"
                      data-renderlint-reason="a list row: name, count and share on one row, the name wraps"
                    >
                      <span className="flex items-baseline gap-3 text-sm">
                        <span className={cx('min-w-0 flex-1 break-words', s.source === current && 'font-medium')}>{label(s.source)}</span>
                        <span className="shrink-0 tabular-nums">{f.number(s.count)}</span>
                        {s.source !== 'unknown' && <span className="w-12 shrink-0 text-end text-xs tabular-nums">{f.percent(s.percent / 100)}</span>}
                      </span>
                      {s.source !== 'unknown' && (
                        <span className="mt-1 block">
                          <Bar value={s.percent} muted={s.source === 'none' || s.source === 'declared-manual'} />
                        </span>
                      )}
                    </button>
                  </li>
                ))}
            </ul>
          </Card>

          <div className="grid gap-4 md:grid-cols-2">
            {r.programs.length > 0 && breakdown('programs', t('iac.byProgram'), r.programs, t('iac.noProgram'))}
            {r.envs.length > 0 && breakdown('envs', t('iac.byEnv'), r.envs, t('iac.noEnv'))}
          </div>

          {current && (
            <Card>
              <div className="border-b border-line px-4 py-3">
                <h2 className="text-base font-medium">
                  {label(current)} <span className="text-sm font-normal text-muted tabular-nums">· {f.number(groups.reduce((n, g) => n + g[1].length, 0))}</span>
                </h2>
                {current === 'none' && <p className="mt-1 text-sm text-muted">{t('iac.noneHelp')}</p>}
                {current === 'unknown' && <p className="mt-1 text-sm text-muted">{t('iac.unknownHelp')}</p>}
                {current === 'declared-manual' && <p className="mt-1 text-sm text-muted">{t('iac.manualHelp')}</p>}
              </div>
              <ul className="divide-y divide-line/70">
                {groups.map(([type, rows]) => {
                  const key = current + type
                  const isOpen = open.has(key)
                  const shown = more.has(key) ? rows : rows.slice(0, PAGE)
                  return (
                    <li key={key}>
                      <button type="button" aria-expanded={isOpen} onClick={() => toggle(open, key, setOpen)} className="flex min-h-12 w-full items-center gap-3 px-4 py-2 text-start hover:bg-fg/5">
                        <TypeIcon type={type} size={20} />
                        <span className="min-w-0 flex-1 truncate text-sm font-medium" title={typeName(type)}>
                          {typeName(type)}
                        </span>
                        <span className="shrink-0 text-sm text-muted tabular-nums">{f.number(rows.length)}</span>
                        {isOpen ? <ChevronUp size={16} className="shrink-0 text-muted" /> : <ChevronDown size={16} className="shrink-0 text-muted" />}
                      </button>
                      {isOpen && (
                        <ul className="divide-y divide-line/50 bg-surface-1 px-4">
                          {shown.map((x) => (
                            <li key={x.id} className="py-2">
                              <button type="button" onClick={() => onOpen(x.id)} className="inline-flex min-h-6 max-w-full items-center text-start text-sm font-medium hover:underline">
                                <span className="break-all">{x.name}</span>
                              </button>
                              <div className="flex flex-wrap items-center gap-x-3 gap-y-0.5 text-xs text-muted">
                                {x.program && <span>{x.program}</span>}
                                {x.env && <span>{x.env}</span>}
                                {x.region && (
                                  <span dir="ltr" className="font-mono">
                                    {x.region}
                                  </span>
                                )}
                                {x.stack && (
                                  <span className="min-w-0 break-all">
                                    {t('iac.stack')} <span dir="ltr" className="font-mono">{x.stack}</span>
                                  </span>
                                )}
                                {x.marker && (
                                  <span dir="ltr" className="min-w-0 break-all font-mono">
                                    {x.marker}
                                  </span>
                                )}
                              </div>
                            </li>
                          ))}
                          {rows.length > shown.length && (
                            <li className="py-2">
                              <button type="button" onClick={() => toggle(more, key, setMore)} className="inline-flex min-h-8 items-center rounded-full px-3 text-sm font-medium text-primary hover:bg-primary/8">
                                {t('detail.more', { n: f.number(rows.length - shown.length) })}
                              </button>
                            </li>
                          )}
                        </ul>
                      )}
                    </li>
                  )
                })}
              </ul>
            </Card>
          )}
        </>
      )}
    </div>
  )
}

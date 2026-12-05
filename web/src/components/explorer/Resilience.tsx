import { useEffect, useMemo, useState } from 'react'
import { Activity, FileSpreadsheet } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, type Resilience as Report, type ResilienceRow, type ResilienceVerdict } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Alert, Badge, Card, cx, EmptyState, Skeleton, type Tone } from '../ui'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

const PAGE = 50
const FLOWS = 10
const verdictTone: Record<ResilienceVerdict, Tone> = { spof: 'error', redundant: 'success', nodata: 'neutral' }
const verdictInk: Record<ResilienceVerdict, string> = { spof: 'text-on-error-c', redundant: 'text-on-success-c', nodata: 'text-fg' }
const verdicts: ResilienceVerdict[] = ['spof', 'nodata', 'redundant']

/** Redundancy of the components of a scope and the recovery indicators the scan holds; it never states an RTO or an RPO. */
export function Resilience({ scanId, scope, onOpen }: { scanId: string; scope: Scope; onOpen: (id: string) => void }) {
  const { t, locale } = useI18n()
  const f = useFormat()
  const [data, setData] = useState<Report | null>(null)
  const [failed, setFailed] = useState(false)
  const [filter, setFilter] = useState<ResilienceVerdict | null | undefined>(undefined)
  const [shown, setShown] = useState(PAGE)
  const [allFlows, setAllFlows] = useState(false)
  const query = scopeParams(scope).toString()
  const days = useMemo(() => new Intl.NumberFormat(locale, { style: 'unit', unit: 'day', unitDisplay: 'long' }), [locale])

  useEffect(() => {
    let live = true
    setData(null)
    setFailed(false)
    setFilter(undefined)
    setShown(PAGE)
    setAllFlows(false)
    get<Report>(`/scans/${scanId}/resilience?${query}`)
      .then((x) => live && setData(x))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  const r = data?.resilience
  const byId = useMemo(() => new Map((r?.components || []).map((c) => [c.id, c])), [r])

  if (failed) return <EmptyState icon={<Activity size={28} />} title={t('common.error')} />
  if (!data || !r)
    return (
      <div className="mx-auto max-w-5xl space-y-3 px-4 py-5 sm:px-6">
        <Skeleton className="h-16" />
        <Skeleton className="h-64" />
      </div>
    )

  const active = filter === undefined ? (r.spof > 0 ? 'spof' : null) : filter
  const count: Record<ResilienceVerdict, number> = { spof: r.spof, nodata: r.nodata, redundant: r.redundant }
  const rows = r.components.filter((c) => !active || c.verdict === active)
  const reason = (c: ResilienceRow) => {
    const key = `resilience.reason.${c.code}` as 'resilience.reason.no-az'
    const s = t(key, { n: f.number(c.n || 0) })
    return s === key ? c.reason : s
  }
  const flows = allFlows ? r.flows : r.flows.slice(0, FLOWS)

  return (
    <div className="mx-auto max-w-5xl space-y-4 px-4 py-5 sm:px-6">
      <Alert tone="primary">{t('resilience.intro')}</Alert>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2 text-sm text-muted">
        <span>{t('resilience.scanned', { date: f.dateTime(data.scannedAt) })}</span>
        <a href={`/api/scans/${scanId}/resilience?${query}&format=csv`} download className="ms-auto inline-flex h-9 items-center gap-2 rounded-full border border-line px-3 text-sm font-medium text-fg hover:bg-fg/5">
          <FileSpreadsheet size={16} className="text-muted" />
          {t('tables.csv')}
        </a>
      </div>

      {r.components.length === 0 ? (
        <Card>
          <EmptyState icon={<Activity size={28} />} title={t('resilience.empty')} text={t('resilience.emptyText')} />
        </Card>
      ) : (
        <>
          <div className="grid grid-cols-1 gap-3 sm:grid-cols-3">
            {verdicts.map((v) => (
              <button
                key={v}
                type="button"
                aria-pressed={active === v}
                onClick={() => setFilter(active === v ? null : v)}
                className={cx('rounded-xl border p-4 text-start', active === v ? 'border-primary bg-secondary-c' : 'border-line bg-surface hover:bg-fg/5')}
                data-renderlint-ignore="button-text-wrap"
                data-renderlint-reason="a filter tile: the figure above its label"
              >
                <span className={cx('block text-2xl font-medium tabular-nums', verdictInk[v])}>{f.number(count[v])}</span>
                <span className="block text-sm text-muted">{t(`resilience.verdict.${v}` as 'resilience.verdict.spof')}</span>
              </button>
            ))}
          </div>

          {r.groups.length > 0 && (
            <Card className="p-4 sm:p-5">
              <h2 className="text-base font-medium">{t('resilience.byGroup')}</h2>
              <ul className="mt-3 space-y-3">
                {r.groups.map((g) => {
                  const judged = g.redundant + g.spof
                  return (
                    <li key={g.program + '|' + g.env}>
                      <div className="flex flex-wrap items-baseline gap-x-3 gap-y-0.5 text-sm">
                        <span className="min-w-0 flex-1 break-words">{[g.program || t('iac.noProgram'), g.env].filter(Boolean).join(' · ')}</span>
                        <span className="text-xs text-muted tabular-nums">
                          {t('resilience.groupCounts', { n: f.number(g.components), spof: f.number(g.spof) })}
                          {judged > 0 && ` · ${t('resilience.groupPercent', { p: f.percent(g.percent / 100) })}`}
                        </span>
                      </div>
                      {judged > 0 && (
                        <div className="mt-1 h-1.5 overflow-hidden rounded-full bg-surface-2" aria-hidden>
                          <div className="h-full rounded-full bg-success" style={{ width: `${g.percent}%` }} />
                        </div>
                      )}
                    </li>
                  )
                })}
              </ul>
            </Card>
          )}

          <Card>
            <ul className="divide-y divide-line/70">
              {rows.slice(0, shown).map((c) => (
                <li key={c.id} className="px-4 py-3">
                  <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
                    <Badge tone={verdictTone[c.verdict]}>{t(`resilience.verdict.${c.verdict}` as 'resilience.verdict.spof')}</Badge>
                    <TypeIcon type={c.type} size={20} />
                    <button type="button" onClick={() => onOpen(c.id)} className="inline-flex min-h-6 max-w-full min-w-0 items-center text-start text-sm font-medium hover:underline">
                      <span className="break-all">{c.name}</span>
                    </button>
                    <span className="text-xs text-muted">{typeName(c.type)}</span>
                  </div>
                  <p className="mt-1 text-sm">{reason(c)}</p>
                  <div className="mt-1 flex flex-wrap items-center gap-x-4 gap-y-1 text-xs text-muted">
                    <span className="min-w-0">
                      {c.azs.length > 0 ? (
                        <>
                          {t('resilience.zones', { n: f.number(c.azs.length) })}{' '}
                          <span dir="ltr" className="font-mono">
                            {c.azs.join(', ')}
                          </span>
                          {c.azBasis === 'subnets' && ` (${t('resilience.basis.subnets')})`}
                        </>
                      ) : (
                        t('resilience.zonesNone')
                      )}
                    </span>
                    {c.backupDays !== undefined && (c.backupDays === 0 ? <span className="font-medium text-on-error-c">{t('resilience.noBackup')}</span> : <span className="tabular-nums">{t('resilience.backup', { n: days.format(c.backupDays) })}</span>)}
                    {c.multiAz !== undefined && <span>{t(c.multiAz ? 'resilience.multiAz.yes' : 'resilience.multiAz.no')}</span>}
                    {c.members !== undefined && <span className="tabular-nums">{t('resilience.members', { n: f.number(c.members) })}</span>}
                    {c.program && <span>{c.program}</span>}
                    {c.env && <span>{c.env}</span>}
                    {c.region && (
                      <span dir="ltr" className="font-mono">
                        {c.region}
                      </span>
                    )}
                  </div>
                </li>
              ))}
            </ul>
            {rows.length > shown && (
              <div className="border-t border-line/70 p-2 text-center">
                <button type="button" onClick={() => setShown((n) => n + PAGE)} className="inline-flex min-h-9 items-center rounded-full px-4 text-sm font-medium text-primary hover:bg-primary/8">
                  {t('detail.more', { n: f.number(rows.length - shown) })}
                </button>
              </div>
            )}
          </Card>

          {r.flows.length > 0 && (
            <Card className="p-4 sm:p-5">
              <h2 className="text-base font-medium">{t('resilience.flows')}</h2>
              <p className="mt-1 text-sm text-muted tabular-nums">{t('resilience.flowsHelp', { n: f.number(r.flows.length), total: f.number(r.flowsAssessed) })}</p>
              <ul className="mt-3 divide-y divide-line/70">
                {flows.map((fl) => (
                  <li key={fl.entry} className="py-2">
                    <button type="button" onClick={() => onOpen(fl.entry)} className="inline-flex min-h-6 max-w-full items-center text-start text-sm font-medium hover:underline">
                      <span className="break-all">{fl.entryName || fl.entry}</span>
                    </button>
                    <span className="ms-2 text-xs text-muted">{[fl.program, fl.env].filter(Boolean).join(' · ')}</span>
                    <div className="mt-0.5 flex flex-wrap gap-x-3 gap-y-0.5 text-xs">
                      {fl.spofs.map((id) => (
                        <button key={id} type="button" onClick={() => onOpen(id)} className="inline-flex min-h-6 max-w-full items-center gap-1 text-on-error-c hover:underline">
                          <span className="break-all">{byId.get(id)?.name || id}</span>
                          <span className="text-muted">{typeName(byId.get(id)?.type || '')}</span>
                        </button>
                      ))}
                    </div>
                  </li>
                ))}
              </ul>
              {r.flows.length > FLOWS && (
                <button type="button" onClick={() => setAllFlows((v) => !v)} className="mt-2 inline-flex min-h-8 items-center rounded-full px-3 text-sm font-medium text-primary hover:bg-primary/8">
                  {allFlows ? t('advice.fewerTypes') : t('detail.more', { n: f.number(r.flows.length - FLOWS) })}
                </button>
              )}
            </Card>
          )}
        </>
      )}
    </div>
  )
}

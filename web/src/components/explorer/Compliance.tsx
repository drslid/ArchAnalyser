import { useEffect, useState } from 'react'
import { ChevronDown, ChevronUp, FileSpreadsheet, Scale } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, type Compliance as Report, type ComplianceControl } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Alert, Badge, Card, cx, EmptyState, Skeleton, type Tone } from '../ui'
import { sevLabel } from './Detail'

const statusTone: Record<ComplianceControl['status'], Tone> = { failed: 'error', passed: 'success', not_applicable: 'neutral' }
const sevTone: Record<string, Tone> = { high: 'error', medium: 'warning', low: 'neutral', info: 'primary' }

/** Controls of CIS, ISO 27001 and DORA that the scan can check for a scope, with the findings as evidence. */
export function Compliance({ scanId, scope, onOpen }: { scanId: string; scope: Scope; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const [r, setR] = useState<Report | null>(null)
  const [failed, setFailed] = useState(false)
  const [fw, setFw] = useState('')
  const [open, setOpen] = useState<Set<string>>(new Set())
  const query = scopeParams(scope).toString()

  useEffect(() => {
    let live = true
    setR(null)
    setFailed(false)
    setOpen(new Set())
    get<Report>(`/scans/${scanId}/compliance?${query}`)
      .then((x) => live && setR(x))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  if (failed) return <EmptyState icon={<Scale size={28} />} title={t('common.error')} />
  if (!r)
    return (
      <div className="mx-auto max-w-5xl space-y-3 px-4 py-5 sm:px-6">
        <Skeleton className="h-10 w-80" />
        <Skeleton className="h-64" />
      </div>
    )
  const current = r.frameworks.find((x) => x.id === fw) || r.frameworks[0]
  const label = (c: ComplianceControl['status']) => t(c === 'not_applicable' ? 'compliance.na' : c === 'failed' ? 'compliance.failed' : 'compliance.passed')
  const toggle = (id: string) =>
    setOpen((s) => {
      const n = new Set(s)
      if (!n.delete(id)) n.add(id)
      return n
    })

  return (
    <div className="mx-auto max-w-5xl space-y-4 px-4 py-5 sm:px-6">
      <Alert tone="primary">{t('compliance.intro')}</Alert>
      <div className="flex flex-wrap items-center gap-2">
        <div role="tablist" className="flex max-w-full overflow-x-auto rounded-full border border-line text-sm">
          {r.frameworks.map((x) => (
            <button
              key={x.id}
              type="button"
              role="tab"
              aria-selected={x.id === current.id}
              onClick={() => {
                setFw(x.id)
                setOpen(new Set())
              }}
              className={cx('h-9 px-4 not-first:border-s border-line', x.id === current.id ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
            >
              {x.id === 'cis' ? 'CIS AWS' : x.id === 'iso27001' ? 'ISO 27001' : 'DORA'}
              {x.failed > 0 && <span className="ms-2 text-xs tabular-nums text-on-error-c">{x.failed}</span>}
            </button>
          ))}
        </div>
        <a
          href={`/api/scans/${scanId}/compliance?${query}&format=csv`}
          download
          className="ms-auto inline-flex h-9 items-center gap-2 rounded-full border border-line px-3 text-sm font-medium hover:bg-fg/5"
        >
          <FileSpreadsheet size={16} className="text-muted" />
          {t('tables.csv')}
        </a>
      </div>
      <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm text-muted">
        <h2 className="text-base font-medium text-fg">
          {current.name} · {current.version}
        </h2>
        <span className="tabular-nums">
          {t('compliance.failed')} {f.number(current.failed)} · {t('compliance.passed')} {f.number(current.passed)} · {t('compliance.na')} {f.number(current.notApplicable)}
        </span>
        <span>{t('compliance.scanned', { date: f.dateTime(r.scannedAt) })}</span>
      </div>
      <Card className="divide-y divide-line/70">
        {current.controls.map((c) => {
          const key = current.id + c.id
          const expandable = c.findings.length > 0
          return (
            <div key={key}>
              <button type="button" disabled={!expandable} aria-expanded={expandable ? open.has(key) : undefined} onClick={() => toggle(key)} className="flex w-full items-start gap-3 px-4 py-3 text-start enabled:hover:bg-fg/5">
                <span className="w-24 shrink-0 pt-0.5 font-mono text-xs text-muted">{c.id}</span>
                <span className="min-w-0 flex-1 text-sm">
                  {c.title}
                  <span className="mt-0.5 block text-xs text-muted tabular-nums">{t('compliance.resources', { n: f.number(c.resources) })}</span>
                </span>
                <Badge tone={statusTone[c.status]}>{label(c.status)}</Badge>
                {expandable && (open.has(key) ? <ChevronUp size={16} className="mt-1 shrink-0 text-muted" /> : <ChevronDown size={16} className="mt-1 shrink-0 text-muted" />)}
              </button>
              {expandable && open.has(key) && (
                <ul className="space-y-1 bg-surface-1 px-4 py-3 ps-[7.75rem]">
                  {c.findings.map((x, i) => (
                    <li key={i} className="flex items-start gap-2 text-sm">
                      <Badge tone={sevTone[x.severity] || 'neutral'}>{sevLabel(t, x.severity)}</Badge>
                      <button type="button" onClick={() => onOpen(x.resource)} className="min-w-0 text-start hover:underline">
                        <span className="break-all font-medium">{x.resource.slice(x.resource.lastIndexOf('/') + 1)}</span>
                        <span className="block text-muted">{x.detail}</span>
                      </button>
                    </li>
                  ))}
                </ul>
              )}
            </div>
          )
        })}
      </Card>
    </div>
  )
}

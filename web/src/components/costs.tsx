import { Fragment, useEffect, useState } from 'react'
import { ChevronRight, Wallet } from 'lucide-react'
import { ApiError, get, post, type Project } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { errorText } from '../lib/session'
import { Alert, Button, Card, cx } from './ui'

interface CostLine {
  name: string
  total: number
  months: number[]
  services?: CostLine[]
}

interface CostReport {
  tagKey?: string
  currency: string
  months: string[]
  estimated: boolean
  truncated: boolean
  total: number
  programs: CostLine[]
  requests: number
  fetchedAt: string
}

interface CostView {
  enabled: boolean
  connectionName: string
  report: CostReport | null
}

/** Monthly cost of the project's account by program and AWS service (opt-in per connection). */
export function CostCard({ project, canWrite }: { project: Project; canWrite: boolean }) {
  const { t, locale } = useI18n()
  const f = useFormat()
  const [view, setView] = useState<CostView | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [open, setOpen] = useState<string | null>(null)

  useEffect(() => {
    get<CostView>(`/projects/${project.id}/costs`)
      .then(setView)
      .catch(() => setView(null))
  }, [project.id])

  if (!view) return null
  const rep = view.report?.programs ? view.report : null

  const refresh = async () => {
    setBusy(true)
    setError('')
    try {
      setView(await post<CostView>(`/projects/${project.id}/costs`))
    } catch (e) {
      const code = e instanceof ApiError ? e.code : ''
      setError(code === 'costs_denied' ? t('costs.denied') : code === 'costs_unavailable' ? t('costs.unavailable') : errorText(t, e))
    } finally {
      setBusy(false)
    }
  }

  const money = (n: number) => new Intl.NumberFormat(locale, { style: 'currency', currency: rep?.currency || 'USD', maximumFractionDigits: n >= 100 ? 0 : 2 }).format(n)
  const month = (m: string) => new Intl.DateTimeFormat(locale, { month: 'short', year: 'numeric', timeZone: 'UTC' }).format(new Date(m + '-01T00:00:00Z'))
  const today = rep && rep.fetchedAt.slice(0, 10) === new Date().toISOString().slice(0, 10)
  const name = (l: CostLine) => l.name || t('costs.untagged', { key: rep?.tagKey || '' })

  return (
    <Card className="mt-4 p-5">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-secondary-c text-on-secondary-c">
          <Wallet size={20} />
        </div>
        <div className="min-w-0 flex-1 basis-64">
          <div className="font-medium">{t('costs.title')}</div>
          <p className="mt-0.5 text-sm text-muted">
            {!view.enabled
              ? t('costs.disabled', { name: view.connectionName })
              : rep
                ? t('costs.fetched', { date: f.dateTime(rep.fetchedAt), n: f.number(rep.requests) })
                : t('costs.empty')}
          </p>
        </div>
        {canWrite && view.enabled && (
          <Button variant="tonal" onClick={refresh} loading={busy} disabled={!!today} title={today ? t('costs.today') : undefined}>
            {rep ? t('costs.refresh') : t('costs.load')}
          </Button>
        )}
      </div>
      {error && (
        <div className="mt-4">
          <Alert tone="error">{error}</Alert>
        </div>
      )}
      {rep && (
        <div className="mt-4 overflow-x-auto">
          <table className="w-full min-w-[36rem] text-sm tabular-nums">
            <thead>
              <tr className="border-b border-line text-xs text-muted">
                <th className="py-2 pe-3 text-start font-medium">{rep.tagKey ? t('costs.program') : t('costs.service')}</th>
                {rep.months.map((m, i) => (
                  <th key={m} className="px-3 py-2 text-end font-medium whitespace-nowrap">
                    {month(m)}
                    {rep.estimated && i === rep.months.length - 1 ? ' *' : ''}
                  </th>
                ))}
                <th className="ps-3 py-2 text-end font-medium">{t('costs.total')}</th>
              </tr>
            </thead>
            <tbody>
              {rep.programs.map((p) => {
                const lines = rep.tagKey ? [p] : p.services || []
                return lines.map((l) => (
                  <Fragment key={l.name}>
                    <tr className="border-b border-line/60">
                      <td className="py-1.5 pe-3">
                        {rep.tagKey && l.services ? (
                          <button
                            type="button"
                            onClick={() => setOpen(open === l.name ? null : l.name)}
                            aria-expanded={open === l.name}
                            className={cx('flex items-center gap-1 text-start hover:text-primary', !l.name && 'text-muted')}
                          >
                            <ChevronRight size={16} className={cx('shrink-0 transition-transform rtl:-scale-x-100', open === l.name && 'rotate-90')} />
                            <span dir="auto">{name(l)}</span>
                          </button>
                        ) : (
                          <span dir="auto">{name(l)}</span>
                        )}
                      </td>
                      {l.months.map((v, i) => (
                        <td key={i} className="px-3 py-1.5 text-end whitespace-nowrap">
                          {v ? money(v) : '–'}
                        </td>
                      ))}
                      <td className="ps-3 py-1.5 text-end font-medium whitespace-nowrap">{money(l.total)}</td>
                    </tr>
                    {open === l.name &&
                      rep.tagKey &&
                      (l.services || []).map((s) => (
                        <tr key={s.name} className="text-xs text-muted">
                          <td className="py-1 ps-7 pe-3" dir="auto">
                            {s.name}
                          </td>
                          {s.months.map((v, i) => (
                            <td key={i} className="px-3 py-1 text-end whitespace-nowrap">
                              {v ? money(v) : '–'}
                            </td>
                          ))}
                          <td className="ps-3 py-1 text-end whitespace-nowrap">{money(s.total)}</td>
                        </tr>
                      ))}
                  </Fragment>
                ))
              })}
            </tbody>
            <tfoot>
              <tr className="font-medium">
                <td className="pt-2 pe-3">{t('costs.total')}</td>
                {rep.months.map((m, i) => (
                  <td key={m} className="px-3 pt-2 text-end whitespace-nowrap">
                    {money(rep.programs.reduce((sum, p) => sum + p.months[i], 0))}
                  </td>
                ))}
                <td className="ps-3 pt-2 text-end whitespace-nowrap">{money(rep.total)}</td>
              </tr>
            </tfoot>
          </table>
          <p className="mt-3 text-xs leading-relaxed text-muted">
            {[
              rep.estimated ? '* ' + t('costs.estimated') : '',
              rep.tagKey ? t('costs.tagHint', { key: rep.tagKey }) : t('costs.noTag'),
              rep.truncated ? t('costs.truncated') : '',
            ]
              .filter(Boolean)
              .join(' ')}
          </p>
        </div>
      )}
    </Card>
  )
}

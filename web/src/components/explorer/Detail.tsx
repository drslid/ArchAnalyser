import { useEffect, useState } from 'react'
import { ArrowLeft, ArrowRight, Copy, Crosshair, ExternalLink, X } from 'lucide-react'
import { get } from '../../lib/api'
import type { Adr, Detail as DetailData, Hop, Relation } from '../../lib/explorer'
import { useI18n, type TFunc } from '../../lib/i18n'
import { useToast } from '../../lib/session'
import { Badge, cx, IconButton, Skeleton, type Tone } from '../ui'
import { typeName } from './icons'
import { adrRef, statusTone } from './Decisions'
import { NetworkPath } from './NetworkPath'
import { TypeIcon } from './TypeIcon'

const sevTone: Record<string, Tone> = { high: 'error', medium: 'warning', low: 'neutral', info: 'primary' }

export function sevLabel(t: TFunc, sev: string): string {
  switch (sev) {
    case 'high':
      return t('scan.sevHigh')
    case 'medium':
      return t('scan.sevMedium')
    case 'low':
      return t('scan.sevLow')
  }
  return t('detail.sevInfo')
}

export function humanize(id: string): string {
  const s = id.replace(/[-_]/g, ' ')
  return s.charAt(0).toUpperCase() + s.slice(1)
}

/** Side panel with everything known about one resource. */
export function DetailPanel({
  scanId,
  projectId,
  id,
  onClose,
  onOpen,
  onFocus,
  onDecision,
}: {
  scanId: string
  projectId: string
  id: string
  onClose: () => void
  onOpen: (id: string) => void
  onFocus: (id: string) => void
  /** opens a decision in the architecture tab */
  onDecision: (adrId: string) => void
}) {
  const { t } = useI18n()
  const toast = useToast()
  const [d, setD] = useState<DetailData | null>(null)
  const [failed, setFailed] = useState(false)
  const [decisions, setDecisions] = useState<Adr[]>([])

  // decisions belong to the project, not to the scan: the same ones show for every scan
  useEffect(() => {
    let live = true
    setDecisions([])
    get<{ adrs: Adr[] }>(`/projects/${projectId}/adrs?resource=${encodeURIComponent(id)}`)
      .then((r) => live && setDecisions(r.adrs))
      .catch(() => {})
    return () => {
      live = false
    }
  }, [projectId, id])

  useEffect(() => {
    let live = true
    setD(null)
    setFailed(false)
    get<DetailData>('/scans/' + scanId + '/node?node=' + encodeURIComponent(id))
      .then((r) => live && setD(r))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, id])

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast(t('common.copied'))
    } catch {
      /* clipboard refused: nothing to do */
    }
  }

  const name = (rid: string) => d?.names[rid] || rid

  return (
    <aside className="flex h-full w-full flex-col bg-surface" aria-label={t('detail.title')}>
      <div className="flex items-start gap-3 border-b border-line/70 p-4">
        {d ? <TypeIcon type={d.type} sub={String(d.node.props?.lbType || '')} size={40} /> : <Skeleton className="size-10" />}
        <div className="min-w-0 flex-1">
          <div className="text-[15px] leading-snug font-medium break-words" dir="auto">
            {d?.node.name || (failed ? t('common.notFound') : '…')}
          </div>
          <div className="mt-0.5 text-xs text-muted">{d ? typeName(d.type) : ''}</div>
        </div>
        <IconButton label={t('common.close')} onClick={onClose}>
          <X size={20} />
        </IconButton>
      </div>
      {!d && !failed && (
        <div className="space-y-3 p-4">
          <Skeleton className="h-8" />
          <Skeleton className="h-24" />
          <Skeleton className="h-40" />
        </div>
      )}
      {d && (
        <div className="min-h-0 flex-1 overflow-y-auto">
          <div className="flex flex-wrap gap-2 px-4 pt-3">
            <button type="button" onClick={() => onFocus(id)} className="inline-flex h-8 items-center gap-1.5 rounded-full bg-secondary-c px-3 text-xs font-medium text-on-secondary-c hover:brightness-95">
              <Crosshair size={15} /> {t('explorer.focus')}
            </button>
            {d.console && (
              <a
                href={d.console}
                target="_blank"
                rel="noopener noreferrer"
                className="inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium text-primary ring-1 ring-line hover:bg-primary/8"
              >
                <ExternalLink size={15} /> {t('detail.console')}
              </a>
            )}
            <button type="button" onClick={() => copy(d.node.id)} className="inline-flex h-8 items-center gap-1.5 rounded-full px-3 text-xs font-medium text-muted ring-1 ring-line hover:bg-fg/5">
              <Copy size={15} /> {t('detail.copyId')}
            </button>
          </div>

          <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 px-4 pt-4 text-xs">
            {d.node.program && <Row label={t('detail.program')} value={d.node.program + (d.node.env ? ' · ' + d.node.env : '')} />}
            {d.node.region && <Row label={t('detail.region')} value={d.node.region} />}
            {d.node.account && <Row label={t('detail.account')} value={d.node.account} mono />}
            {d.vpc && <Row label="VPC" value={name(d.vpc)} />}
            <Row label={t('detail.id')} value={d.node.id} mono />
          </dl>
          {d.node.props?.stub === true && <p className="mx-4 mt-3 rounded-lg bg-surface-1 px-3 py-2 text-xs text-muted">{t('explorer.stub')}</p>}

          {d.findings.length > 0 && (
            <Section title={t('detail.findings')} count={d.findings.length}>
              <ul className="space-y-2">
                {d.findings.map((f, i) => (
                  <li key={i} className="rounded-lg bg-surface-1 px-3 py-2">
                    <div className="flex items-center gap-2">
                      <Badge tone={sevTone[f.severity] || 'neutral'}>{sevLabel(t, f.severity)}</Badge>
                      <span className="text-xs font-medium">{humanize(f.check)}</span>
                    </div>
                    <p className="mt-1 text-xs break-words text-muted" dir="ltr">
                      {f.detail}
                    </p>
                  </li>
                ))}
              </ul>
            </Section>
          )}

          {decisions.length > 0 && (
            <Section title={t('adr.detail.title')} count={decisions.length}>
              <ul className="-mx-2">
                {decisions.map((a) => (
                  <li key={a.id}>
                    <button
                      type="button"
                      onClick={() => onDecision(a.id)}
                      aria-label={t('adr.detail.open', { ref: adrRef(a.number) })}
                      className="flex min-h-8 w-full items-start gap-2 rounded-lg px-2 py-1.5 text-start hover:bg-fg/5"
                    >
                      <span className="mt-px shrink-0 font-mono text-[11px] leading-5 text-muted tabular-nums" dir="ltr">
                        {String(a.number).padStart(4, '0')}
                      </span>
                      <span className="min-w-0 flex-1 text-xs leading-5 [overflow-wrap:anywhere]" dir="auto">
                        {a.title}
                      </span>
                      <Badge tone={statusTone[a.status]}>{t(`adr.status.${a.status}`)}</Badge>
                    </button>
                  </li>
                ))}
              </ul>
            </Section>
          )}

          <Relations rels={d.relations} onOpen={onOpen} />

          {d.inbound && d.inbound.length > 0 && (
            <Section title={t('detail.inbound')} count={d.inbound.length}>
              <ul className="-mx-2">
                {d.inbound.slice(0, 60).map((r, i) => (
                  <li key={i}>
                    <button
                      type="button"
                      onClick={() => r.fromType === 'ec2:security-group' && onOpen(r.from)}
                      className={cx('flex w-full items-start gap-2 rounded-lg px-2 py-1.5 text-start', r.fromType === 'ec2:security-group' ? 'hover:bg-fg/5' : 'cursor-default')}
                    >
                      <span
                        className={cx(
                          'mt-px shrink-0 rounded px-1.5 font-mono text-[11px] leading-5',
                          r.fromType === 'net:internet' ? 'bg-error-c text-on-error-c' : 'bg-surface-2 text-fg',
                        )}
                        dir="ltr"
                      >
                        {r.ports || t('matrix.all')}
                      </span>
                      <span className="min-w-0 flex-1 text-xs leading-5">
                        <span className={cx('break-words', r.fromType === 'net:internet' && 'font-medium text-error')} dir="auto">
                          {r.fromType === 'net:internet' ? t('detail.fromInternet') : r.fromName}
                        </span>
                        <span className="block truncate text-[11px] text-muted" dir="auto" title={r.groupName}>
                          {t('detail.byGroup', { name: r.groupName })}
                        </span>
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
            </Section>
          )}

          {d.relations.some((r) => r.kind === 'in-subnet' && r.direction === 'out') && <NetworkPath key={id} scanId={scanId} from={id} onOpen={onOpen} />}

          {d.flows.length > 0 && (
            <Section title={t('detail.flows')} count={d.flows.length}>
              <ul className="space-y-2">
                {d.flows.slice(0, 12).map((f, i) => {
                  const steps = [{ node: f.entry } as Hop, ...f.hops.filter((h) => h.node !== f.entry)]
                  return (
                    <li key={i} className="rounded-lg bg-surface-1 px-3 py-2.5 text-xs">
                      <ol>
                        {steps.map((h, j) => (
                          <li key={j} className="relative flex gap-2.5 pb-1.5 last:pb-0">
                            {j < steps.length - 1 && <span className="absolute start-[4.5px] top-3 bottom-0 w-px bg-line" aria-hidden />}
                            <span className={cx('mt-1 size-2.5 shrink-0 rounded-full border-2', h.node === id ? 'border-primary bg-primary' : 'border-outline bg-surface')} aria-hidden />
                            <span className="min-w-0 flex-1">
                              <button
                                type="button"
                                onClick={() => onOpen(h.node)}
                                className={cx('text-start [overflow-wrap:anywhere] hover:underline', h.node === id && 'font-medium text-primary')}
                                dir="ltr"
                              >
                                {name(h.node)}
                              </button>
                              {h.label && h.label !== 'default' && (
                                <span className="block font-mono text-[10px] text-muted [overflow-wrap:anywhere]" dir="ltr">
                                  {h.label}
                                </span>
                              )}
                            </span>
                          </li>
                        ))}
                      </ol>
                      {f.deps && f.deps.length > 0 && (
                        <div className="mt-2 border-t border-line/60 pt-2">
                          <div className="mb-1 text-[11px] text-muted">{t('detail.dependsOn')}</div>
                          <div className="flex flex-wrap gap-1">
                            {f.deps.map((h, j) => (
                              <button
                                key={j}
                                type="button"
                                onClick={() => onOpen(h.node)}
                                className="max-w-full rounded-md bg-surface px-1.5 py-0.5 text-start text-[11px] ring-1 ring-line/70 [overflow-wrap:anywhere] hover:ring-primary"
                                dir="ltr"
                              >
                                {name(h.node)}
                              </button>
                            ))}
                          </div>
                        </div>
                      )}
                    </li>
                  )
                })}
              </ul>
            </Section>
          )}

          {d.node.tags && Object.keys(d.node.tags).length > 0 && (
            <Section title={t('detail.tags')} count={Object.keys(d.node.tags).length}>
              <div className="flex flex-wrap gap-1">
                {Object.entries(d.node.tags)
                  .sort(([a], [b]) => a.localeCompare(b))
                  .map(([k, v]) => (
                    <span key={k} className="max-w-full rounded-md bg-surface-2 px-2 py-0.5 font-mono text-[11px] break-all" dir="ltr">
                      {k}
                      {v ? '=' + v : ''}
                    </span>
                  ))}
              </div>
            </Section>
          )}

          {d.node.props && <Props props={d.node.props} />}
          <div className="h-6" />
        </div>
      )}
    </aside>
  )
}

function Row({ label, value, mono }: { label: string; value: string; mono?: boolean }) {
  return (
    <>
      <dt className="text-muted">{label}</dt>
      <dd className={cx('min-w-0 break-all', mono && 'font-mono text-[11px]')} dir={mono ? 'ltr' : 'auto'}>
        {value}
      </dd>
    </>
  )
}

function Section({ title, count, children }: { title: string; count?: number; children: React.ReactNode }) {
  return (
    <section className="px-4 pt-5">
      <h3 className="mb-2 flex items-center gap-2 text-xs font-medium text-muted">
        {title}
        {count !== undefined && <span className="rounded-full bg-surface-2 px-1.5 tabular-nums">{count}</span>}
      </h3>
      {children}
    </section>
  )
}

function Relations({ rels, onOpen }: { rels: Relation[]; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const [open, setOpen] = useState<Record<string, boolean>>({})
  if (!rels.length) return null
  const order = ['traffic', 'access', 'event', 'network', 'config', 'structure']
  // one block per kind of link and direction, the most telling first
  const groups = new Map<string, Relation[]>()
  for (const r of [...rels].sort((a, b) => order.indexOf(a.class) - order.indexOf(b.class) || a.direction.localeCompare(b.direction) || a.name.localeCompare(b.name))) {
    const k = r.direction + ':' + r.kind
    groups.set(k, [...(groups.get(k) || []), r])
  }
  return (
    <Section title={t('detail.relations')} count={rels.length}>
      <div className="space-y-3">
        {[...groups].map(([k, list]) => {
          const [direction, kind] = [k.slice(0, k.indexOf(':')), k.slice(k.indexOf(':') + 1)]
          const shown = open[k] ? list : list.slice(0, 8)
          const label = t(('rel.' + kind) as 'rel.contains')
          return (
            <div key={k}>
              <div className="flex items-center gap-1.5 text-[11px] font-medium text-muted">
                {direction === 'out' ? <ArrowRight size={13} className="shrink-0 rtl:rotate-180" /> : <ArrowLeft size={13} className="shrink-0 rtl:rotate-180" />}
                <span className="truncate">{label.startsWith('rel.') ? kind : label}</span>
                <span className="rounded-full bg-surface-2 px-1.5 tabular-nums">{list.length}</span>
              </div>
              <ul className="-mx-2 mt-0.5">
                {shown.map((r, i) => (
                  <li key={i}>
                    <button type="button" onClick={() => onOpen(r.id)} className="flex w-full items-center gap-2 rounded-lg px-2 py-1 text-start hover:bg-fg/5">
                      {r.type ? <TypeIcon type={r.type} size={18} /> : <span className="size-[18px] shrink-0" />}
                      <span className="min-w-0 flex-1">
                        <span className="block truncate text-xs" dir="auto" title={r.name}>
                          {r.name}
                        </span>
                        {r.label && (
                          <span className="block truncate font-mono text-[10px] text-muted" dir="ltr" title={r.label}>
                            {r.label}
                          </span>
                        )}
                      </span>
                    </button>
                  </li>
                ))}
              </ul>
              {list.length > shown.length && (
                <button type="button" onClick={() => setOpen((o) => ({ ...o, [k]: true }))} className="text-xs font-medium text-primary hover:underline">
                  {t('detail.more', { n: list.length - shown.length })}
                </button>
              )}
            </div>
          )
        })}
      </div>
    </Section>
  )
}

function Props({ props }: { props: Record<string, unknown> }) {
  const { t } = useI18n()
  const entries = Object.entries(props).filter(([k, v]) => k !== 'stub' && v !== null && v !== '' && !(Array.isArray(v) && v.length === 0))
  if (!entries.length) return null
  entries.sort(([a], [b]) => a.localeCompare(b))
  return (
    <Section title={t('detail.properties')} count={entries.length}>
      <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-4 gap-y-1.5 text-xs">
        {entries.map(([k, v]) => (
          <PropRow key={k} name={k} value={v} />
        ))}
      </dl>
    </Section>
  )
}

function PropRow({ name, value }: { name: string; value: unknown }) {
  const scalar = (v: unknown) => typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean'
  let content: React.ReactNode
  if (scalar(value)) content = String(value)
  else if (Array.isArray(value) && value.every(scalar)) content = value.slice(0, 40).join(', ') + (value.length > 40 ? ` … (+${value.length - 40})` : '')
  else {
    const json = JSON.stringify(value, null, 2)
    content = (
      <details>
        <summary className="cursor-pointer text-muted">{Array.isArray(value) ? `[${value.length}]` : '{…}'}</summary>
        <pre className="mt-1 max-h-64 overflow-auto rounded-md bg-surface-1 p-2 text-[10px] leading-snug">{json.length > 20000 ? json.slice(0, 20000) + '\n…' : json}</pre>
      </details>
    )
  }
  return (
    <>
      <dt className="font-mono text-[11px] text-muted" dir="ltr">
        {name}
      </dt>
      <dd className="min-w-0 font-mono text-[11px] break-all" dir="ltr">
        {content}
      </dd>
    </>
  )
}

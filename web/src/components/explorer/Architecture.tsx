import { useEffect, useMemo, useState } from 'react'
import { ArrowRight, Blocks, Check, Copy, Download, List, Workflow } from 'lucide-react'
import { get, type Scope } from '../../lib/api'
import { scopeParams, type C4, type C4Element, type C4Model } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { useToast } from '../../lib/session'
import { Alert, Button, Card, cx, EmptyState, Skeleton } from '../ui'
import { C4Graph } from './C4Graph'
import { ElementFacts, ElementIcon, elementName, elementTech, relationText, shortId } from './c4text'
import { Decisions } from './Decisions'

export type ArchSection = 'c4' | 'decisions'

interface Props {
  scanId: string
  projectId: string
  scope: Scope
  canWrite: boolean
  section: ArchSection
  onSection: (s: ArchSection) => void
  level: 1 | 2
  onLevel: (l: 1 | 2) => void
  /** decision to show, from a resource panel or a link */
  adrId: string | null
  onAdr: (id: string | null) => void
  onOpen: (id: string) => void
}

const segment = (on: boolean) => cx('flex min-h-10 items-center gap-1.5 border-line px-4 not-first:border-s', on ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')

/** Architecture tab: C4 views generated from the scan, and the decisions people wrote about the project. */
export function Architecture(p: Props) {
  const { t } = useI18n()
  return (
    <div className="mx-auto max-w-[1400px] space-y-4 px-4 py-5 sm:px-6">
      <div role="radiogroup" aria-label={t('arch.sections')} className="flex w-fit max-w-full overflow-hidden rounded-full border border-line text-sm">
        {(['c4', 'decisions'] as const).map((s) => (
          <button key={s} type="button" role="radio" aria-checked={p.section === s} onClick={() => p.onSection(s)} className={segment(p.section === s)}>
            {p.section === s && <Check size={14} />}
            {t(s === 'c4' ? 'arch.section.c4' : 'arch.section.decisions')}
          </button>
        ))}
      </div>
      {p.section === 'c4' ? (
        <C4View scanId={p.scanId} scope={p.scope} level={p.level} onLevel={p.onLevel} onOpen={p.onOpen} />
      ) : (
        <Decisions projectId={p.projectId} scanId={p.scanId} canWrite={p.canWrite} focus={p.adrId} onFocus={p.onAdr} onOpen={p.onOpen} />
      )}
    </div>
  )
}

function C4View({ scanId, scope, level, onLevel, onOpen }: { scanId: string; scope: Scope; level: 1 | 2; onLevel: (l: 1 | 2) => void; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [data, setData] = useState<C4 | null>(null)
  const [failed, setFailed] = useState(false)
  const [view, setView] = useState<'diagram' | 'list'>(() => (window.matchMedia('(min-width: 768px)').matches ? 'diagram' : 'list'))
  const [selected, setSelected] = useState<string | null>(null)
  const query = scopeParams(scope).toString() + '&level=' + level

  useEffect(() => {
    let live = true
    setData(null)
    setFailed(false)
    setSelected(null)
    get<C4>(`/scans/${scanId}/c4?${query}`)
      .then((x) => live && setData(x))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  const mermaid = async () => {
    const res = await fetch(`/api/scans/${scanId}/c4?${query}&format=mermaid`, { credentials: 'same-origin' })
    if (!res.ok) throw new Error(String(res.status))
    return res.text()
  }
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(await mermaid())
      toast(t('arch.c4.copied'), 'success')
    } catch {
      toast(t('common.error'), 'error')
    }
  }
  const download = async () => {
    try {
      const url = URL.createObjectURL(new Blob([await mermaid()], { type: 'text/plain;charset=utf-8' }))
      const a = document.createElement('a')
      a.href = url
      a.download = `c4-level-${level}-${(data?.c4.system || 'scope').toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '') || 'scope'}.mmd`
      a.click()
      URL.revokeObjectURL(url)
    } catch {
      toast(t('common.error'), 'error')
    }
  }

  const model = data?.c4
  const byId = useMemo(() => new Map((model?.elements || []).map((e) => [e.id, e])), [model])
  const current = selected ? byId.get(selected) : undefined

  return (
    <div className="space-y-4">
      <Alert tone="primary">{t('arch.c4.intro')}</Alert>
      <div className="flex flex-wrap items-center gap-x-3 gap-y-2">
        <div role="radiogroup" aria-label={t('arch.c4.level')} className="flex max-w-full overflow-hidden rounded-full border border-line text-sm">
          {([1, 2] as const).map((l) => (
            <button key={l} type="button" role="radio" aria-checked={level === l} onClick={() => onLevel(l)} className={segment(level === l)}>
              {level === l && <Check size={14} />}
              <span className="tabular-nums">{l}</span>
              <span className="hidden sm:inline">{t(`arch.c4.level.${l}`)}</span>
            </button>
          ))}
          <button type="button" role="radio" aria-checked={false} aria-disabled disabled title={t('arch.c4.level3')} className="flex min-h-10 cursor-not-allowed items-center gap-1.5 border-s border-line px-4 text-muted">
            <span className="tabular-nums">3</span>
            <span className="hidden sm:inline">{t('arch.c4.level.3')}</span>
          </button>
        </div>
        <div role="radiogroup" aria-label={t('arch.c4.display')} className="flex overflow-hidden rounded-full border border-line text-sm">
          {(['diagram', 'list'] as const).map((v) => (
            <button key={v} type="button" role="radio" aria-checked={view === v} onClick={() => setView(v)} className={segment(view === v)}>
              {v === 'diagram' ? <Workflow size={15} /> : <List size={15} />}
              {t(v === 'diagram' ? 'arch.c4.diagram' : 'arch.c4.list')}
            </button>
          ))}
        </div>
        <div className="ms-auto flex flex-wrap gap-2">
          <Button variant="outlined" size="sm" icon={<Copy size={16} />} onClick={copy} disabled={!model}>
            {t('arch.c4.copy')}
          </Button>
          <Button variant="outlined" size="sm" icon={<Download size={16} />} onClick={download} disabled={!model}>
            {t('arch.c4.download')}
          </Button>
        </div>
      </div>
      <p className="text-xs text-muted">{t('arch.c4.level3')}</p>

      {failed && <EmptyState icon={<Blocks size={28} />} title={t('common.error')} />}
      {!failed && !model && (
        <div className="space-y-3">
          <Skeleton className="h-6 w-2/3" />
          <Skeleton className="h-80" />
        </div>
      )}
      {model && (
        <>
          <p className="text-sm text-muted tabular-nums">{t('arch.c4.coverage', { shown: f.number(model.shown), total: f.number(model.resources) })}</p>
          {model.elements.length === 0 || (model.elements.length === 1 && model.elements[0].kind === 'system' && !model.elements[0].count) ? (
            <Card>
              <EmptyState icon={<Blocks size={28} />} title={t('arch.c4.empty')} text={t('arch.c4.emptyText')} />
            </Card>
          ) : view === 'diagram' ? (
            <div className="space-y-4">
              <Card
                className="h-[min(78vh,760px)] min-h-96 overflow-hidden"
                data-renderlint-ignore="text-overlap text-clipped fragile-layout"
                data-renderlint-reason="a relation label sits on its line in a free-form diagram and may touch an element title; the list view has the same content"
              >
                <C4Graph key={scanId + '|' + query} model={model} selected={selected} onSelect={(id) => setSelected((s) => (s === id ? null : id))} />
              </Card>
              <Card className="p-4">
                {current ? (
                  <>
                    <ElementHead el={current} />
                    <ElementDetails el={current} model={model} byId={byId} onOpen={onOpen} onSelect={setSelected} wide />
                  </>
                ) : (
                  <p className="text-sm text-muted">{t('arch.c4.select')}</p>
                )}
              </Card>
            </div>
          ) : (
            <C4List model={model} byId={byId} onOpen={onOpen} />
          )}
        </>
      )}
    </div>
  )
}

function ElementHead({ el }: { el: C4Element }) {
  const { t } = useI18n()
  return (
    <div>
      <div className="flex items-start gap-2">
        <ElementIcon el={el} />
        <div className="min-w-0 flex-1 text-sm leading-5 font-medium [overflow-wrap:anywhere]" dir="auto">
          {elementName(el, t)}
        </div>
        {el.kind === 'container' && el.count > 1 && <span className="shrink-0 rounded-md bg-surface-2 px-1.5 text-xs leading-5 text-muted tabular-nums">×{el.count}</span>}
      </div>
      <div className="mt-1 text-xs text-muted" dir="auto">
        {elementTech(el, t)}
      </div>
      <div className="mt-0.5 text-xs text-muted">
        <ElementFacts el={el} />
      </div>
    </div>
  )
}

/** Relations of an element and the resources behind it; a resource opens the resource panel. */
function ElementDetails({ el, model, byId, onOpen, onSelect, wide }: { el: C4Element; model: C4Model; byId: Map<string, C4Element>; onOpen: (id: string) => void; onSelect?: (id: string) => void; wide?: boolean }) {
  const { t } = useI18n()
  const f = useFormat()
  const out = model.relations.filter((r) => r.from === el.id)
  const inn = model.relations.filter((r) => r.to === el.id)
  const other = (id: string) => {
    const e = byId.get(id)
    return e ? elementName(e, t) : id
  }
  const relations = (title: string, list: typeof out, end: 'to' | 'from') =>
    list.length > 0 && (
      <section className="mt-4">
        <h4 className="mb-1 text-xs font-medium text-muted">{title}</h4>
        <ul className="space-y-1">
          {list.map((r) => (
            <li key={r.from + r.to + r.kind} className="flex items-start gap-1.5 text-xs">
              <ArrowRight size={14} className={cx('mt-0.5 shrink-0 text-muted rtl:rotate-180', end === 'from' && 'rotate-180 rtl:rotate-0')} aria-hidden />
              <span className="min-w-0 flex-1">
                {onSelect ? (
                  <button type="button" onClick={() => onSelect(r[end])} className="inline-flex min-h-6 max-w-full items-center text-start font-medium [overflow-wrap:anywhere] hover:underline" dir="auto">
                    {other(r[end])}
                  </button>
                ) : (
                  <span className="font-medium [overflow-wrap:anywhere]" dir="auto">
                    {other(r[end])}
                  </span>
                )}
                <span className="block text-muted" dir="auto">
                  {relationText(r, t)}
                </span>
              </span>
            </li>
          ))}
        </ul>
      </section>
    )
  return (
    <div className={cx(wide && 'grid gap-x-8 md:grid-cols-2 lg:grid-cols-3')}>
      {relations(t('arch.relations.out'), out, 'to')}
      {relations(t('arch.relations.in'), inn, 'from')}
      {el.resources.length > 0 && (
        <section className="mt-4">
          <h4 className="mb-1 text-xs font-medium text-muted">
            {t('arch.resources')} <span className="tabular-nums">({f.number(el.count)})</span>
          </h4>
          <ul>
            {el.resources.map((id) => (
              <li key={id}>
                <button type="button" onClick={() => onOpen(id)} title={id} className="inline-flex min-h-6 max-w-full items-center text-start font-mono text-xs [overflow-wrap:anywhere] hover:underline" dir="ltr">
                  {shortId(id)}
                </button>
              </li>
            ))}
          </ul>
          {!!el.more && <p className="mt-1 text-xs text-muted tabular-nums">{t('arch.resources.more', { n: f.number(el.more) })}</p>}
        </section>
      )}
    </div>
  )
}

/** The same elements as a list: the view of narrow screens, and a text alternative to the diagram. */
function C4List({ model, byId, onOpen }: { model: C4Model; byId: Map<string, C4Element>; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const groups = new Map<string, C4Element[]>()
  for (const el of model.elements) {
    const key = el.kind === 'container' ? el.role : el.kind === 'service' ? 'aws' : el.kind
    groups.set(key, [...(groups.get(key) || []), el])
  }
  return (
    <div className="space-y-5">
      {[...groups].map(([key, list]) => (
        <section key={key}>
          <h3 className="mb-2 text-sm font-medium">{t(`arch.role.${key}` as 'arch.role.entry')}</h3>
          <ul className="grid grid-cols-1 gap-3 md:grid-cols-2 xl:grid-cols-3">
            {list.map((el) => (
              <li key={el.id} className={cx('min-w-0 rounded-xl border bg-surface p-3', el.kind === 'external' || el.kind === 'service' ? 'border-dashed border-outline' : 'border-line')}>
                <ElementHead el={el} />
                <details className="group mt-2">
                  <summary className="inline-flex min-h-8 cursor-pointer items-center rounded-full px-1 text-sm font-medium text-primary hover:underline">{t('arch.details')}</summary>
                  <ElementDetails el={el} model={model} byId={byId} onOpen={onOpen} />
                </details>
              </li>
            ))}
          </ul>
        </section>
      ))}
    </div>
  )
}

import { useEffect, useMemo, useState } from 'react'
import { ArrowRight, CircleCheck, GitCompareArrows, Minus, PencilLine, Plus, Search, ShieldX } from 'lucide-react'
import { get, type Scan, type Scope } from '../../lib/api'
import { isLifecycleEnv, scopeParams, sortEnvs, type Diff, type DiffItem, type Finding, type Outline } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Badge, cx, EmptyState, Skeleton, type Tone } from '../ui'
import { humanize, sevLabel } from './Detail'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

type Mode = 'scans' | 'envs'

const sevTone: Record<string, Tone> = { high: 'error', medium: 'warning', low: 'neutral', info: 'primary' }

/** Differences since an earlier scan of the project, or between two environments of a program. */
export function Compare({
  scanId,
  scans,
  scope,
  scopeText,
  outline,
  onOpen,
}: {
  scanId: string
  scans: Scan[]
  scope: Scope
  scopeText: string
  outline: Outline | null
  onOpen: (id: string) => void
}) {
  const { t } = useI18n()
  const f = useFormat()
  const earlier = useMemo(() => scans.slice(scans.findIndex((s) => s.id === scanId) + 1), [scans, scanId])
  const programs = useMemo(() => (outline?.programs || []).filter((p) => Object.keys(p.envs).length >= 2), [outline])
  const [mode, setMode] = useState<Mode>(earlier.length ? 'scans' : 'envs')
  const [other, setOther] = useState('')
  const [program, setProgram] = useState('')
  const [envA, setEnvA] = useState('')
  const [envB, setEnvB] = useState('')
  const [d, setD] = useState<Diff | null>(null)
  const [failed, setFailed] = useState('')
  const [filter, setFilter] = useState('')

  // defaults: the previous scan; the program of the scope, else the largest one with two lifecycle environments;
  // its first lifecycle environment against PROD (or the last one)
  const withId = earlier.some((s) => s.id === other) ? other : earlier[0]?.id || ''
  const order = outline?.envOrder
  const isLife = (e: string) => isLifecycleEnv(e, order)
  const lifecycle = (p: (typeof programs)[number]) => Object.keys(p.envs).filter(isLife).length >= 2
  const largest = (list: typeof programs) => list.reduce<(typeof programs)[number] | undefined>((m, p) => (!m || p.resources > m.resources ? p : m), undefined)
  const prog = programs.find((p) => p.name === (program || (scope.kind === 'program' ? scope.program : ''))) || largest(programs.filter(lifecycle)) || largest(programs)
  const envs = prog ? sortEnvs(Object.keys(prog.envs), order) : []
  const ranked = envs.filter(isLife).length >= 2 ? envs.filter(isLife) : envs
  const b = envs.includes(envB) ? envB : ranked.find((e) => /^(prod|prd)$/i.test(e)) || ranked[ranked.length - 1] || ''
  const a = envs.includes(envA) && envA !== b ? envA : ranked.find((e) => e !== b) || ''
  const query = scopeParams(scope).toString()

  const url = mode === 'scans' ? (withId ? `/scans/${scanId}/diff?with=${withId}&${query}` : '') : prog && a && b ? `/scans/${scanId}/envdiff?` + new URLSearchParams({ program: prog.name, a, b }).toString() : ''

  useEffect(() => {
    if (!url) return
    let live = true
    setD(null)
    setFailed('')
    get<Diff>(url)
      .then((r) => live && setD(r))
      .catch((err) => live && setFailed(err instanceof Error ? err.message : t('common.error')))
    return () => {
      live = false
    }
  }, [url, t])

  const q = filter.trim().toLowerCase()
  const keep = (it: DiffItem) => !q || it.name.toLowerCase().includes(q) || (it.nameB || '').toLowerCase().includes(q) || it.type.includes(q) || typeName(it.type).toLowerCase().includes(q)
  const keepFinding = (fd: Finding) => !q || fd.check.includes(q) || (d?.names[fd.resource] || fd.resource).toLowerCase().includes(q) || fd.detail.toLowerCase().includes(q)
  const sideA = mode === 'scans' ? (d ? f.dateTime(earlier.find((s) => s.id === withId)?.createdAt || '') : '') : a
  const sideB = mode === 'scans' ? t('compare.thisScan') : b
  const empty = d && !d.added.length && !d.removed.length && !d.changed.length && !d.newFindings.length && !d.resolvedFindings.length

  const select = 'h-9 min-w-0 rounded-lg border border-line bg-surface px-2 text-sm'

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-3 border-b border-line/70 px-4 py-2.5">
        <div role="radiogroup" aria-label={t('compare.title')} className="flex h-9 shrink-0 overflow-hidden rounded-lg border border-line text-sm">
          {(['scans', 'envs'] as const).map((m) => (
            <button
              key={m}
              type="button"
              role="radio"
              aria-checked={mode === m}
              onClick={() => setMode(m)}
              className={cx('border-line px-3 not-first:border-s', mode === m ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
            >
              {t(m === 'scans' ? 'compare.scans' : 'compare.envs')}
            </button>
          ))}
        </div>
        {mode === 'scans' && earlier.length > 0 && (
          <label className="flex min-w-0 items-center gap-2 text-sm text-muted">
            {t('compare.with')}
            <select value={withId} onChange={(e) => setOther(e.target.value)} className={select}>
              {earlier.slice(0, 50).map((s) => (
                <option key={s.id} value={s.id}>
                  {f.dateTime(s.createdAt)}
                </option>
              ))}
            </select>
          </label>
        )}
        {mode === 'scans' && scope.kind !== 'all' && <span className="truncate text-xs text-muted">{t('compare.inScope', { scope: scopeText })}</span>}
        {mode === 'envs' && prog && (
          <div className="flex min-w-0 flex-wrap items-center gap-2 text-sm text-muted">
            <select value={prog.name} onChange={(e) => setProgram(e.target.value)} className={cx(select, 'max-w-56')} aria-label={t('compare.program')}>
              {programs.map((p) => (
                <option key={p.name} value={p.name}>
                  {p.name}
                </option>
              ))}
            </select>
            <select value={a} onChange={(e) => setEnvA(e.target.value)} className={select} aria-label={t('compare.envA')}>
              {envs.map((e) => (
                <option key={e} value={e} disabled={e === b}>
                  {e}
                </option>
              ))}
            </select>
            <ArrowRight size={16} className="rtl:rotate-180" />
            <select value={b} onChange={(e) => setEnvB(e.target.value)} className={select} aria-label={t('compare.envB')}>
              {envs.map((e) => (
                <option key={e} value={e} disabled={e === a}>
                  {e}
                </option>
              ))}
            </select>
          </div>
        )}
        <label className="ms-auto flex h-9 w-full max-w-xs items-center gap-2 rounded-full bg-surface-1 px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40 sm:w-64">
          <Search size={16} className="shrink-0 text-muted" />
          <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('tables.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
        </label>
      </div>

      <div className="min-h-0 flex-1 overflow-y-auto">
        {mode === 'scans' && !earlier.length && <EmptyState icon={<GitCompareArrows size={28} />} title={t('compare.noEarlier')} />}
        {mode === 'envs' && !programs.length && <EmptyState icon={<GitCompareArrows size={28} />} title={t('compare.noEnvs')} />}
        {url && !d && !failed && (
          <div className="space-y-3 p-4">
            <Skeleton className="h-20" />
            <Skeleton className="h-64" />
          </div>
        )}
        {url && failed && <EmptyState icon={<GitCompareArrows size={28} />} title={t('common.error')} text={failed} />}
        {url && d && (
          <div className="mx-auto max-w-5xl px-4 pt-4 pb-10">
            <div className="grid grid-cols-2 gap-3 sm:grid-cols-4">
              <Stat icon={<Plus size={16} />} tone="success" n={d.added.length} label={mode === 'scans' ? t('compare.added') : t('compare.onlyIn', { env: b })} />
              <Stat icon={<Minus size={16} />} tone="error" n={d.removed.length} label={mode === 'scans' ? t('compare.removed') : t('compare.onlyIn', { env: a })} />
              <Stat icon={<PencilLine size={16} />} tone="warning" n={d.changed.length} label={mode === 'scans' ? t('compare.changed') : t('compare.differs')} />
              <Stat n={d.same} label={mode === 'scans' ? t('compare.same') : t('compare.identical')} />
            </div>
            {d.truncated && <p className="mt-3 text-xs text-muted">{t('compare.truncated')}</p>}
            {empty && <p className="mt-8 text-center text-sm text-muted">{t('compare.nothing')}</p>}

            <Group title={mode === 'scans' ? t('compare.added') : t('compare.onlyIn', { env: b })} items={d.added.filter(keep)} tone="success" render={(it) => <ItemRow it={it} names={d.names} onOpen={onOpen} open={it.b} />} />
            <Group
              title={mode === 'scans' ? t('compare.removed') : t('compare.onlyIn', { env: a })}
              items={d.removed.filter(keep)}
              tone="error"
              render={(it) => <ItemRow it={it} names={d.names} onOpen={onOpen} open={mode === 'envs' ? it.a : undefined} hint={mode === 'scans' ? t('compare.removedHint') : undefined} />}
            />
            <Group
              title={mode === 'scans' ? t('compare.changed') : t('compare.differs')}
              items={d.changed.filter(keep)}
              tone="warning"
              render={(it) => <ItemRow it={it} names={d.names} onOpen={onOpen} open={it.b} openA={mode === 'envs' ? it.a : undefined} sideA={sideA} sideB={sideB} />}
            />
            {mode === 'scans' && (
              <>
                <FindingGroup title={t('compare.newFindings')} icon={<ShieldX size={16} className="text-error" />} findings={d.newFindings.filter(keepFinding)} names={d.names} onOpen={onOpen} />
                <FindingGroup title={t('compare.resolvedFindings')} icon={<CircleCheck size={16} className="text-success" />} findings={d.resolvedFindings.filter(keepFinding)} names={d.names} />
              </>
            )}
          </div>
        )}
      </div>
    </div>
  )
}

function Stat({ icon, tone, n, label }: { icon?: React.ReactNode; tone?: 'success' | 'error' | 'warning'; n: number; label: string }) {
  const f = useFormat()
  const color = tone === 'success' ? 'text-success' : tone === 'error' ? 'text-error' : tone === 'warning' ? 'text-warning' : 'text-muted'
  return (
    <div className="rounded-2xl bg-surface-1 px-4 py-3">
      <div className={cx('flex items-center gap-1.5 text-2xl font-normal tabular-nums', color)}>
        {icon}
        {f.number(n)}
      </div>
      <div className="mt-0.5 truncate text-xs text-muted" title={label}>
        {label}
      </div>
    </div>
  )
}

function Group({ title, items, tone, render }: { title: string; items: DiffItem[]; tone: 'success' | 'error' | 'warning'; render: (it: DiffItem) => React.ReactNode }) {
  if (!items.length) return null
  const bar = tone === 'success' ? 'bg-success' : tone === 'error' ? 'bg-error' : 'bg-warning'
  return (
    <section className="mt-6">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium">
        <span className={cx('inline-block h-4 w-1 rounded-full', bar)} />
        {title}
        <span className="rounded-full bg-surface-2 px-1.5 text-xs tabular-nums text-muted">{items.length}</span>
      </h3>
      <ul className="divide-y divide-line/50 rounded-2xl border border-line/70">
        {items.map((it, i) => (
          <li key={it.type + it.name + i}>{render(it)}</li>
        ))}
      </ul>
    </section>
  )
}

function Name({ id, name, onOpen, hint }: { id?: string; name: string; onOpen: (id: string) => void; hint?: string }) {
  if (!id)
    return (
      <span className="min-w-0 truncate text-sm" dir="auto" title={hint}>
        {name}
      </span>
    )
  return (
    <button type="button" onClick={() => onOpen(id)} className="min-w-0 truncate text-start text-sm font-medium hover:text-primary hover:underline" dir="auto">
      {name}
    </button>
  )
}

function ItemRow({
  it,
  names,
  onOpen,
  open,
  openA,
  hint,
  sideA,
  sideB,
}: {
  it: DiffItem
  names: Record<string, string>
  onOpen: (id: string) => void
  open?: string
  openA?: string
  hint?: string
  sideA?: string
  sideB?: string
}) {
  const { t } = useI18n()
  const twoNames = openA && it.nameB && it.nameB !== it.name
  // links read "+ kind id" between scans, "+ kind type name" between environments
  const link = (l: string) => {
    const rest = l.slice(2)
    const kind = rest.slice(0, rest.indexOf(' '))
    const target = rest.slice(kind.length + 1)
    if (names[target] || !/^[\w-]+:[\w-]+ /.test(target)) return { kind, name: names[target] || target }
    const sp = target.indexOf(' ')
    return { kind, type: target.slice(0, sp), name: target.slice(sp + 1) }
  }
  return (
    <div className="px-3 py-2.5">
      <div className="flex min-w-0 items-center gap-2.5">
        <TypeIcon type={it.type} size={22} />
        {twoNames ? (
          <span className="flex min-w-0 items-center gap-1.5">
            <Name id={openA} name={it.name} onOpen={onOpen} />
            <ArrowRight size={13} className="shrink-0 text-muted rtl:rotate-180" />
            <Name id={open} name={it.nameB!} onOpen={onOpen} />
          </span>
        ) : (
          <Name id={open || openA} name={it.nameB || it.name} onOpen={onOpen} hint={hint} />
        )}
        <span className="ms-auto shrink-0 text-xs text-muted">{typeName(it.type)}</span>
      </div>
      {it.changes && it.changes.length > 0 && (
        <table className="mt-2 w-full table-fixed text-xs">
          <thead className="sr-only">
            <tr>
              <th>{t('compare.key')}</th>
              <th>{sideA}</th>
              <th>{sideB}</th>
            </tr>
          </thead>
          <tbody>
            {it.changes.slice(0, 30).map((c) => (
              <tr key={c.key} className="align-top">
                <td className="w-1/4 truncate py-0.5 pe-2 font-mono text-[11px] text-muted" dir="ltr" title={c.key}>
                  {c.key}
                </td>
                <td className="py-0.5 pe-2 font-mono text-[11px] break-all text-error" dir="ltr" title={sideA}>
                  {c.a || '—'}
                </td>
                <td className="py-0.5 font-mono text-[11px] break-all text-success" dir="ltr" title={sideB}>
                  {c.b || '—'}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      {it.changes && it.changes.length > 30 && <p className="mt-1 text-xs text-muted">{t('detail.more', { n: it.changes.length - 30 })}</p>}
      {it.links && it.links.length > 0 && (
        <ul className="mt-2 flex flex-col gap-0.5">
          {it.links.slice(0, 20).map((l) => {
            const plus = l.startsWith('+')
            const { kind, type, name } = link(l)
            return (
              <li key={l} className={cx('flex min-w-0 items-center gap-1.5 text-xs', plus ? 'text-success' : 'text-error')} title={plus ? sideB : sideA}>
                {plus ? <Plus size={12} className="shrink-0" /> : <Minus size={12} className="shrink-0" />}
                <span className="shrink-0">{t(('rel.' + kind) as 'rel.contains') === 'rel.' + kind ? kind : t(('rel.' + kind) as 'rel.contains')}</span>
                {type && <TypeIcon type={type} size={14} />}
                <span className="min-w-0 truncate text-fg" dir="auto" title={name}>
                  {name}
                </span>
              </li>
            )
          })}
        </ul>
      )}
    </div>
  )
}

function FindingGroup({ title, icon, findings, names, onOpen }: { title: string; icon: React.ReactNode; findings: Finding[]; names: Record<string, string>; onOpen?: (id: string) => void }) {
  const { t } = useI18n()
  if (!findings.length) return null
  return (
    <section className="mt-6">
      <h3 className="mb-2 flex items-center gap-2 text-sm font-medium">
        {icon}
        {title}
        <span className="rounded-full bg-surface-2 px-1.5 text-xs tabular-nums text-muted">{findings.length}</span>
      </h3>
      <ul className="space-y-2">
        {findings.map((fd, i) => (
          <li key={fd.check + fd.resource + i} className="rounded-xl bg-surface-1 px-3 py-2">
            <div className="flex min-w-0 flex-wrap items-center gap-2">
              <Badge tone={sevTone[fd.severity] || 'neutral'}>{sevLabel(t, fd.severity)}</Badge>
              <span className="text-xs font-medium">{humanize(fd.check)}</span>
              {onOpen ? (
                <button type="button" onClick={() => onOpen(fd.resource)} className="min-w-0 truncate text-xs text-primary hover:underline" dir="auto">
                  {names[fd.resource] || fd.resource}
                </button>
              ) : (
                <span className="min-w-0 truncate text-xs text-muted" dir="auto">
                  {names[fd.resource] || fd.resource}
                </span>
              )}
            </div>
            <p className="mt-1 text-xs break-words text-muted" dir="ltr">
              {fd.detail}
            </p>
          </li>
        ))}
      </ul>
    </section>
  )
}

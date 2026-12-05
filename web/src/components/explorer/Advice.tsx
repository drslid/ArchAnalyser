import { useEffect, useMemo, useState } from 'react'
import { ChevronDown, ChevronUp, FileSpreadsheet, Lightbulb, ListChecks, Plus, Search, SpellCheck, SquareTerminal, Tags } from 'lucide-react'
import { get, postFile, type Scope } from '../../lib/api'
import { scopeParams, type NamingIssue, type Recommendations } from '../../lib/explorer'
import { useFormat, useI18n, type TFunc } from '../../lib/i18n'
import { Link } from '../../lib/router'
import { Alert, Badge, Button, Card, CopyField, cx, EmptyState, Skeleton, Spinner, type Tone } from '../ui'
import { humanize, sevLabel } from './Detail'
import { save } from './ExportMenu'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

const FIRST = 10
const PAGE = 50
const sevTone: Record<string, Tone> = { high: 'error', medium: 'warning', low: 'neutral', info: 'primary' }

/** Title and remediation of a finding check (the check ID when it has no translation). */
function checkText(t: TFunc, check: string): { title: string; fix: string } {
  const title = t(('advice.check.' + check) as 'advice.check.no-waf')
  const fix = t(('advice.fix.' + check) as 'advice.fix.no-waf')
  return { title: title.startsWith('advice.') ? humanize(check) : title, fix: fix.startsWith('advice.') ? '' : fix }
}

const toggled = (set: Set<string>, id: string) => {
  const next = new Set(set)
  if (next.has(id)) next.delete(id)
  else next.add(id)
  return next
}

/** Recommendations for a scope: tags to add (CSV, AWS CLI script), findings to fix, naming, tag coverage. */
export function Advice({ scanId, scope, reviewHref, onOpen, onFindings }: { scanId: string; scope: Scope; reviewHref: string; onOpen: (id: string) => void; onFindings: () => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const [r, setR] = useState<Recommendations | null>(null)
  const [failed, setFailed] = useState(false)
  const [filter, setFilter] = useState('')
  const [limit, setLimit] = useState(FIRST)
  const [script, setScript] = useState<string | null>(null)
  const [showScript, setShowScript] = useState(false)
  const [allTypes, setAllTypes] = useState(false)
  // resources and tag keys left out of the CSV file and the script
  const [off, setOff] = useState<Set<string>>(new Set())
  const [offKeys, setOffKeys] = useState<Set<string>>(new Set())
  const [busy, setBusy] = useState<'' | 'sh' | 'csv'>('')
  const [exportFailed, setExportFailed] = useState(false)
  const query = scopeParams(scope).toString()
  const tagsPath = `/scans/${scanId}/recommendations/tags?${query}`

  useEffect(() => {
    let live = true
    setR(null)
    setFailed(false)
    setScript(null)
    setShowScript(false)
    setLimit(FIRST)
    setOff(new Set())
    setOffKeys(new Set())
    get<Recommendations>(`/scans/${scanId}/recommendations?${query}`)
      .then((x) => live && setR(x))
      .catch(() => live && setFailed(true))
    return () => {
      live = false
    }
  }, [scanId, query])

  const keyCounts = useMemo(() => {
    const m = new Map<string, number>()
    for (const s of r?.suggestions || []) for (const k of Object.keys(s.tags)) m.set(k, (m.get(k) || 0) + 1)
    return [...m].sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
  }, [r])
  const picked = useMemo(() => (r?.suggestions || []).filter((s) => !off.has(s.id) && Object.keys(s.tags).some((k) => !offKeys.has(k))), [r, off, offKeys])
  const pickedTags = picked.reduce((n, s) => n + Object.keys(s.tags).filter((k) => !offKeys.has(k)).length, 0)
  // nothing left out: the server takes every suggestion of the scope
  const selection = (format: 'sh' | 'csv') => ({
    format,
    ...(off.size ? { ids: picked.map((s) => s.id) } : {}),
    ...(offKeys.size ? { keys: keyCounts.map(([k]) => k).filter((k) => !offKeys.has(k)) } : {}),
  })

  useEffect(() => {
    if (!showScript || !picked.length) return
    let live = true
    setScript(null)
    const timer = window.setTimeout(() => {
      postFile(tagsPath, selection('sh'))
        .then(({ blob }) => blob.text())
        .then((x) => live && setScript(x))
        .catch(() => live && setScript(''))
    }, 250)
    return () => {
      live = false
      window.clearTimeout(timer)
    }
  }, [showScript, picked, tagsPath]) // eslint-disable-line react-hooks/exhaustive-deps

  const exportTags = async (format: 'sh' | 'csv') => {
    setBusy(format)
    setExportFailed(false)
    try {
      const { blob, name } = await postFile(tagsPath, selection(format))
      save(blob, name)
    } catch {
      setExportFailed(true)
    } finally {
      setBusy('')
    }
  }

  const rows = useMemo(() => {
    if (!r) return []
    const q = filter.trim().toLowerCase()
    if (!q) return r.suggestions
    return r.suggestions.filter((s) => s.name.toLowerCase().includes(q) || s.type.includes(q) || typeName(s.type).toLowerCase().includes(q) || Object.values(s.tags).some((v) => v.toLowerCase().includes(q)))
  }, [r, filter])

  if (failed) return <EmptyState icon={<Lightbulb size={28} />} title={t('common.error')} />
  if (!r)
    return (
      <div className="mx-auto max-w-6xl space-y-4 px-4 py-5 sm:px-6">
        <Skeleton className="h-16" />
        <div className="grid gap-4 sm:grid-cols-3">
          <Skeleton className="h-28" />
          <Skeleton className="h-28" />
          <Skeleton className="h-28" />
        </div>
        <Skeleton className="h-80" />
      </div>
    )

  const known = r.total - r.unknown
  const pct = (n: number, d: number) => (d ? f.percent(n / d) : '–')
  const spelling = r.naming.filter((n) => n.kind === 'spelling' || n.kind === 'tag-key')
  const conflicts = r.naming.filter((n) => n.kind === 'conflict')
  const types = allTypes ? r.coverage : r.coverage.slice(0, 8)
  const findings = r.findings.reduce((n, g) => n + g.count, 0)
  const rowsOn = rows.filter((s) => !off.has(s.id)).length
  const allOn = rows.length > 0 && rowsOn === rows.length
  const toggleAll = () =>
    setOff((cur) => {
      const next = new Set(cur)
      for (const s of rows) {
        if (allOn) next.add(s.id)
        else next.delete(s.id)
      }
      return next
    })

  if (r.total === 0 && r.findings.length === 0) return <EmptyState icon={<Lightbulb size={28} />} title={t('advice.empty')} text={t('advice.emptyText')} />

  return (
    <div className="h-full overflow-y-auto">
      <div className="mx-auto max-w-6xl space-y-5 px-4 py-5 sm:px-6">
        <div className="min-w-0 max-w-3xl">
          <h2 className="text-xl font-normal">{t('advice.title')}</h2>
          <p className="mt-1 text-sm leading-relaxed text-muted">{t('advice.help')}</p>
        </div>

        {!r.tagsRead && <Alert tone="warning" title={t('advice.notReadTitle')}>{t('advice.notRead')}</Alert>}
        {r.tagsRead && r.unknown > 0 && <Alert tone="primary">{t('advice.unknown', { n: f.number(r.unknown) })}</Alert>}

        <div className="grid gap-4 sm:grid-cols-3">
          <Stat label={t('advice.kpi.program')} value={pct(r.withProgram, known)} sub={t('advice.kpi.of', { n: f.number(r.withProgram), total: f.number(known), key: r.programKey })} ratio={known ? r.withProgram / known : 0} />
          {r.envKey ? (
            <Stat label={t('advice.kpi.env')} value={pct(r.withEnv, known)} sub={t('advice.kpi.of', { n: f.number(r.withEnv), total: f.number(known), key: r.envKey })} ratio={known ? r.withEnv / known : 0} />
          ) : (
            <Stat label={t('advice.kpi.env')} value="–" sub={t('advice.kpi.noEnvs')} />
          )}
          <Stat label={t('advice.kpi.todo')} value={f.number(r.suggestions.length)} sub={r.unclassified ? t('advice.kpi.unclassified', { n: f.number(r.unclassified) }) : t('advice.kpi.todoHint')}>
            {r.unclassified > 0 && (
              <Link to={reviewHref} className="mt-2 inline-block text-xs font-medium text-primary hover:underline">
                {t('review.open')}
              </Link>
            )}
          </Stat>
        </div>

        <Card className="p-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0 max-w-2xl">
              <h3 className="flex items-center gap-2 text-base font-medium">
                <Tags size={18} className="text-primary" />
                {t('advice.tags')}
                <span className="rounded-full bg-surface-2 px-2 py-0.5 text-xs font-normal text-muted tabular-nums">{f.number(r.suggestions.length)}</span>
              </h3>
              <p className="mt-1 text-sm leading-relaxed text-muted">{t('advice.tagsHelp')}</p>
            </div>
            {r.suggestions.length > 0 && (
              <label className="flex h-9 w-full min-w-0 items-center gap-2 rounded-full bg-surface-1 px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40 sm:w-56">
                <Search size={16} className="shrink-0 text-muted" />
                <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('tables.filter')} aria-label={t('tables.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
              </label>
            )}
          </div>

          {r.suggestions.length === 0 ? (
            <p className="mt-4 rounded-2xl bg-success-c px-4 py-3 text-sm text-on-success-c">{t(r.tagsRead ? 'advice.tagsNone' : 'advice.tagsNoneOld')}</p>
          ) : (
            <>
              <div className="mt-4 flex flex-wrap items-center gap-x-5 gap-y-2 border-b border-line/60 pb-3 text-sm">
                <label className="flex cursor-pointer items-center gap-2.5 font-medium">
                  <input
                    type="checkbox"
                    checked={allOn}
                    ref={(el) => {
                      if (el) el.indeterminate = rowsOn > 0 && !allOn
                    }}
                    onChange={toggleAll}
                    className="size-4 accent-[var(--primary)]"
                  />
                  {t('advice.selectAll')}
                </label>
                {keyCounts.length > 1 && (
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="text-muted">{t('advice.keys')}</span>
                    {keyCounts.map(([k, n]) => (
                      <label key={k} className="inline-flex h-8 cursor-pointer items-center gap-2 rounded-full border border-line px-3 text-xs hover:bg-fg/5" dir="ltr">
                        <input type="checkbox" checked={!offKeys.has(k)} onChange={() => setOffKeys((cur) => toggled(cur, k))} className="size-3.5 accent-[var(--primary)]" />
                        <span className="font-mono">{k}</span>
                        <span className="text-muted tabular-nums">{f.number(n)}</span>
                      </label>
                    ))}
                  </div>
                )}
              </div>
              <ul className="divide-y divide-line/60">
                {rows.slice(0, limit).map((s) => (
                  <li key={s.id} className={cx('flex flex-wrap items-center gap-x-3 gap-y-1.5 py-2.5', off.has(s.id) && 'opacity-60')}>
                    <input type="checkbox" checked={!off.has(s.id)} onChange={() => setOff((cur) => toggled(cur, s.id))} aria-label={t('advice.include', { name: s.name })} className="size-4 shrink-0 accent-[var(--primary)]" />
                    <TypeIcon type={s.type} size={28} />
                    <div className="min-w-0 flex-1 basis-48">
                      <button type="button" onClick={() => onOpen(s.id)} className="block max-w-full truncate text-start text-sm font-medium hover:text-primary" dir="auto" title={s.id}>
                        {s.name}
                      </button>
                      <div className="truncate text-xs text-muted">
                        {typeName(s.type)} · <span dir="ltr">{s.region}</span>
                      </div>
                    </div>
                    <div className="flex flex-wrap gap-1.5 ps-17 sm:ps-0">
                      {Object.keys(s.tags)
                        .sort()
                        .map((k) => (
                          <TagChip key={k} k={k} v={s.tags[k]} off={offKeys.has(k)} />
                        ))}
                    </div>
                  </li>
                ))}
                {rows.length === 0 && <li className="py-6 text-center text-sm text-muted">{t('advice.noMatch')}</li>}
              </ul>
              {rows.length > limit && (
                <div className="pt-3 text-center">
                  <button type="button" onClick={() => setLimit((l) => l + PAGE)} className="rounded-full px-4 py-2 text-sm font-medium text-primary hover:bg-primary/8">
                    {t('detail.more', { n: f.number(rows.length - limit) })}
                  </button>
                </div>
              )}
              <div className="mt-3 flex flex-wrap items-center justify-between gap-3 border-t border-line/60 pt-3">
                <span className="text-sm text-muted tabular-nums">{t('advice.selected', { n: f.number(picked.length), total: f.number(r.suggestions.length), tags: f.number(pickedTags) })}</span>
                <div className="flex flex-wrap gap-2">
                  <Button variant="text" size="sm" icon={showScript ? <ChevronUp size={16} /> : <ChevronDown size={16} />} onClick={() => setShowScript((v) => !v)} aria-expanded={showScript}>
                    {t(showScript ? 'advice.hideScript' : 'advice.showScript')}
                  </Button>
                  <Button variant="outlined" size="sm" icon={<FileSpreadsheet size={16} />} loading={busy === 'csv'} disabled={!picked.length} onClick={() => exportTags('csv')}>
                    {t('advice.csv')}
                  </Button>
                  <Button size="sm" icon={<SquareTerminal size={16} />} loading={busy === 'sh'} disabled={!picked.length} onClick={() => exportTags('sh')}>
                    {t('advice.script')}
                  </Button>
                </div>
              </div>
              {exportFailed && (
                <div className="mt-3">
                  <Alert tone="error">{t('common.error')}</Alert>
                </div>
              )}
              {showScript && (
                <div className="mt-3 space-y-2">
                  <p className="max-w-3xl text-xs leading-relaxed text-muted">{t('advice.scriptHelp')}</p>
                  {!picked.length ? (
                    <Alert tone="warning">{t('advice.noneSelected')}</Alert>
                  ) : script === null ? (
                    <div className="flex h-20 items-center justify-center text-primary">
                      <Spinner size={20} />
                    </div>
                  ) : script ? (
                    <CopyField value={script} multiline />
                  ) : (
                    <Alert tone="error">{t('common.error')}</Alert>
                  )}
                </div>
              )}
            </>
          )}
        </Card>

        <Card className="p-5">
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div className="min-w-0 max-w-2xl">
              <h3 className="flex items-center gap-2 text-base font-medium">
                <ListChecks size={18} className="text-primary" />
                {t('advice.findings')}
                <span className="rounded-full bg-surface-2 px-2 py-0.5 text-xs font-normal text-muted tabular-nums">{f.number(findings)}</span>
              </h3>
              <p className="mt-1 text-sm leading-relaxed text-muted">{t('advice.findingsHelp')}</p>
            </div>
            {findings > 0 && (
              <button type="button" onClick={onFindings} className="inline-flex h-9 items-center rounded-full px-3 text-sm font-medium text-primary hover:bg-primary/8">
                {t('advice.allFindings')}
              </button>
            )}
          </div>
          {r.findings.length === 0 ? (
            <p className="mt-4 rounded-2xl bg-success-c px-4 py-3 text-sm text-on-success-c">{t('advice.findingsNone')}</p>
          ) : (
            <ul className="mt-2 divide-y divide-line/60">
              {r.findings.map((g) => {
                const { title, fix } = checkText(t, g.check)
                return (
                  <li key={g.check} className="py-3.5">
                    <div className="flex flex-wrap items-center gap-2">
                      <Badge tone={sevTone[g.severity] || 'neutral'}>{sevLabel(t, g.severity)}</Badge>
                      <span className="text-sm font-medium">{title}</span>
                      <span className="text-xs text-muted tabular-nums">{t('advice.resources', { n: f.number(g.count) })}</span>
                    </div>
                    {fix && <p className="mt-1.5 max-w-3xl text-sm leading-relaxed text-muted">{fix}</p>}
                    <div className="mt-2 flex flex-wrap gap-1.5">
                      {g.resources.map((x) => (
                        <button
                          key={x.id}
                          type="button"
                          onClick={() => onOpen(x.id)}
                          title={x.detail || x.id}
                          dir="auto"
                          className="inline-flex h-7 max-w-64 items-center truncate rounded-lg border border-line px-2.5 text-xs hover:border-primary hover:text-primary"
                        >
                          <span className="truncate">{x.name}</span>
                        </button>
                      ))}
                      {g.count > g.resources.length && (
                        <button type="button" onClick={onFindings} className="inline-flex h-7 items-center rounded-lg px-2 text-xs font-medium text-primary hover:bg-primary/8">
                          {t('advice.andMore', { n: f.number(g.count - g.resources.length) })}
                        </button>
                      )}
                    </div>
                  </li>
                )
              })}
            </ul>
          )}
        </Card>

        <div className="grid grid-cols-[minmax(0,1fr)] gap-5 lg:grid-cols-2">
          <Card className="p-5">
            <h3 className="flex items-center gap-2 text-base font-medium">
              <SpellCheck size={18} className="text-primary" />
              {t('advice.naming')}
            </h3>
            <p className="mt-1 text-sm leading-relaxed text-muted">{t('advice.namingHelp')}</p>
            {spelling.length + conflicts.length === 0 ? (
              <p className="mt-4 rounded-2xl bg-success-c px-4 py-3 text-sm text-on-success-c">{t('advice.namingNone')}</p>
            ) : (
              <>
                {spelling.some((n) => n.kind === 'tag-key') && <p className="mt-3 rounded-xl bg-surface-1 px-3 py-2 text-xs leading-relaxed text-muted">{t('advice.keySpellingFix')}</p>}
                <ul className="mt-2 divide-y divide-line/60">
                  {spelling.map((n) => (
                    <Spelling key={n.kind + ':' + (n.key || n.env)} issue={n} />
                  ))}
                  {conflicts.slice(0, 20).map((n) => (
                    <li key={n.id} className="flex flex-wrap items-center gap-x-2 gap-y-1 py-2.5 text-sm">
                      <button type="button" onClick={() => onOpen(n.id!)} className="max-w-full truncate text-start font-medium hover:text-primary" dir="auto">
                        {n.name}
                      </button>
                      <span className="text-muted">{t('advice.conflict', { tag: n.tagEnv || '', name: n.nameEnv || '' })}</span>
                    </li>
                  ))}
                  {conflicts.length > 20 && <li className="py-2.5 text-xs text-muted">{t('advice.andMore', { n: f.number(conflicts.length - 20) })}</li>}
                </ul>
              </>
            )}
          </Card>

          <Card className="p-5">
            <h3 className="text-base font-medium">{t('advice.coverage')}</h3>
            <p className="mt-1 text-sm leading-relaxed text-muted">{t('advice.coverageHelp', { program: r.programKey, env: r.envKey || '–' })}</p>
            <table className="mt-3 w-full table-fixed text-sm">
              <thead>
                <tr className="text-xs text-muted">
                  <th className="py-1.5 text-start font-medium">{t('advice.col.type')}</th>
                  <th className="w-[30%] truncate px-2 py-1.5 text-start font-medium">{r.programKey}</th>
                  {r.envKey && <th className="w-[30%] truncate py-1.5 text-start font-medium">{r.envKey}</th>}
                </tr>
              </thead>
              <tbody>
                {types.map((c) => (
                  <tr key={c.type} className="border-t border-line/60">
                    <td className="py-2 pe-2">
                      <div className="flex min-w-0 items-center gap-2">
                        <span className="shrink-0">
                          <TypeIcon type={c.type} size={20} />
                        </span>
                        <span className="truncate" title={typeName(c.type)}>
                          {typeName(c.type)}
                        </span>
                        <span className="shrink-0 text-xs text-muted tabular-nums">{f.number(c.total)}</span>
                      </div>
                    </td>
                    <td className="px-2 py-2">{c.known ? <Bar n={c.program} total={c.known} /> : <span className="text-xs text-muted">{t('advice.notReadShort')}</span>}</td>
                    {r.envKey && <td className="py-2">{c.known ? <Bar n={c.env} total={c.known} /> : <span className="text-xs text-muted">{t('advice.notReadShort')}</span>}</td>}
                  </tr>
                ))}
              </tbody>
            </table>
            {r.coverage.length > 8 && (
              <div className="pt-2 text-center">
                <button type="button" onClick={() => setAllTypes((v) => !v)} className="rounded-full px-4 py-2 text-sm font-medium text-primary hover:bg-primary/8">
                  {allTypes ? t('advice.fewerTypes') : t('detail.more', { n: f.number(r.coverage.length - 8) })}
                </button>
              </div>
            )}
          </Card>
        </div>
      </div>
    </div>
  )
}

function TagChip({ k, v, off }: { k: string; v: string; off?: boolean }) {
  return (
    <span
      className={cx('inline-flex h-6 max-w-full min-w-0 items-center gap-1 rounded-full border ps-1.5 pe-2.5 font-mono text-xs', off ? 'border-line text-muted line-through' : 'border-primary/40 bg-primary/6')}
      dir="ltr"
      title={`${k}=${v}`}
    >
      <Plus size={12} className={cx('shrink-0', off ? 'text-muted' : 'text-primary')} />
      <span className="min-w-0 shrink truncate text-muted">{k}</span>
      <span className="text-muted">=</span>
      <span className="min-w-0 truncate font-medium">{v}</span>
    </span>
  )
}

function Spelling({ issue }: { issue: NamingIssue }) {
  const { t } = useI18n()
  const f = useFormat()
  const words = Object.entries(issue.words || {}).sort((a, b) => b[1] - a[1] || a[0].localeCompare(b[0]))
  const key = issue.kind === 'tag-key'
  return (
    <li className="py-2.5 text-sm">
      <div className="font-medium">{key ? t('advice.keySpelling', { key: issue.key || '', n: words.length }) : t('advice.spelling', { env: issue.env || '', n: words.length })}</div>
      <div className="mt-1.5 flex flex-wrap gap-1.5">
        {words.map(([w, n], i) => (
          <span key={w} className={cx('inline-flex h-6 items-center gap-1 rounded-full px-2.5 font-mono text-xs', i === 0 ? 'bg-secondary-c text-on-secondary-c' : 'bg-warning-c text-on-warning-c')} dir="ltr">
            {w}
            <span>×{f.number(n)}</span>
          </span>
        ))}
      </div>
      <p className="mt-1.5 text-xs leading-relaxed text-muted">
        {t(key ? 'advice.keyUse' : 'advice.spellingFix', { word: words[0]?.[0] || '' })}
        {issue.examples?.length ? ' ' + t('advice.examples', { list: issue.examples.join(', ') }) : ''}
      </p>
    </li>
  )
}

function Bar({ n, total }: { n: number; total: number }) {
  const f = useFormat()
  const ratio = total ? n / total : 0
  return (
    <div className="flex items-center gap-2" title={`${n} / ${total}`}>
      <div className="h-1.5 min-w-6 flex-1 overflow-hidden rounded-full bg-surface-2">
        <div className={cx('h-full rounded-full', ratio >= 0.9 ? 'bg-success' : ratio >= 0.5 ? 'bg-primary' : 'bg-warning')} style={{ width: Math.round(ratio * 100) + '%' }} />
      </div>
      <span className="w-9 shrink-0 text-end text-xs text-muted tabular-nums">{f.percent(ratio)}</span>
    </div>
  )
}

function Stat({ label, value, sub, ratio, children }: { label: string; value: string; sub: string; ratio?: number; children?: React.ReactNode }) {
  return (
    <Card className="p-5">
      <div className="text-xs font-medium text-muted">{label}</div>
      <div className="mt-1 flex flex-wrap items-baseline gap-x-2">
        <span className="text-2xl font-medium tabular-nums">{value}</span>
        <span className="text-xs text-muted tabular-nums">{sub}</span>
      </div>
      {ratio !== undefined && (
        <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-surface-2">
          <div className="h-full rounded-full bg-primary transition-[width] duration-500" style={{ width: Math.round(ratio * 100) + '%' }} />
        </div>
      )}
      {children}
    </Card>
  )
}

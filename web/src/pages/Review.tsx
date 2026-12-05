import { useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import { ArrowDown, ArrowRight, ArrowUp, Check, EyeOff, Lightbulb, ListChecks, Network, Pencil, Plus, RotateCcw, Trash2, X } from 'lucide-react'
import { get, post, put, type Project, type Scan, type Space } from '../lib/api'
import { sortEnvs } from '../lib/explorer'
import { useFormat, useI18n } from '../lib/i18n'
import { Link, match, useRouter } from '../lib/router'
import { errorText, useToast } from '../lib/session'
import { Alert, Badge, Button, Card, cx, EmptyState, IconButton, PageHeader, Section, Select, Skeleton, Spinner } from '../components/ui'

interface EnvDef {
  name: string
  aliases?: string[]
}

interface Rule {
  match: string
  program?: string
  env?: string
  /** only completes what the detection left empty */
  fill?: boolean
}

/** Naming conventions of a space (see internal/analyze/conventions.go). */
interface Conventions {
  envs?: EnvDef[]
  noEnvs?: boolean
  envTags?: string[]
  programTags?: string[]
  ignore?: string[]
  renames?: Record<string, string>
  rules?: Rule[]
}

interface ConventionsData {
  conventions: Conventions
  custom: boolean
  defaults: { envs: EnvDef[]; envTags: string[]; programTags: string[] }
  canWrite: boolean
}

interface ProgramStat {
  name: string
  resources: number
  tagged: number
  envs: Record<string, number>
  examples: string[]
}

interface Review {
  total: number
  classified: number
  withEnv: number
  programs: ProgramStat[]
  envs: { name: string; resources: number; tagged: number; words: Record<string, number> }[]
  envCandidates: { word: string; count: number; like: string; examples: string[] }[]
  unclassified: { word: string; count: number; examples: string[] }[]
  tags: { key: string; count: number; values: number; samples: string[]; role?: string; envLike: boolean; auto?: boolean }[]
  guessedEnv?: string
  guessedFrom?: string
  platform: string[]
  ruleHits: number[]
}

interface ReviewData {
  review: Review
  envOrder: string[]
  env: string
}

interface ProjectData {
  project: Project
  space: Space
  scans: Scan[]
}

const ready = (r: Rule) => !!r.match.trim() && !!((r.program || '').trim() || (r.env || '').trim())

/** The conventions as sent to the server: incomplete rules and unnamed environments are left out. */
const sendable = (c: Conventions): Conventions => ({ ...c, envs: c.envs?.filter((e) => e.name.trim()), rules: (c.rules || []).filter(ready) })

const fieldClass =
  'h-10 min-w-0 rounded-xl border border-outline/50 bg-transparent px-3 text-sm outline-none transition-colors hover:border-fg focus:border-primary focus:ring-1 focus:ring-primary disabled:opacity-60 disabled:hover:border-outline/50'

const chipClass = (active: boolean) =>
  cx(
    'inline-flex h-8 items-center gap-1 rounded-lg border px-3 text-xs font-medium whitespace-nowrap transition-colors disabled:cursor-default disabled:opacity-60',
    active ? 'border-transparent bg-secondary-c text-on-secondary-c' : 'border-line text-muted hover:bg-fg/5',
  )

/** Classification review: how the last scan is grouped into applications and environments, and the conventions that drive it. */
export function ReviewPage() {
  const { path } = useRouter()
  const id = match('/projects/:id/review', path)!.id
  const { t, lang } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [data, setData] = useState<ProjectData | null>(null)
  const [conv, setConv] = useState<ConventionsData | null>(null)
  const [missing, setMissing] = useState(false)
  const [draft, setDraft] = useState<Conventions>({})
  const [env, setEnv] = useState('')
  const [saved, setSaved] = useState({ conv: '', env: '' })
  const [review, setReview] = useState<ReviewData | null>(null)
  const [failure, setFailure] = useState<unknown>(null)
  const [busy, setBusy] = useState(false)
  const [saving, setSaving] = useState(false)
  const [dismissed, setDismissed] = useState<string[]>([])
  const [allPrograms, setAllPrograms] = useState(false)
  const [allGroups, setAllGroups] = useState(false)
  const [filter, setFilter] = useState('')
  const seq = useRef(0)
  const programList = useId()

  useEffect(() => {
    let live = true
    ;(async () => {
      try {
        const d = await get<ProjectData>('/projects/' + id)
        const c = await get<ConventionsData>('/spaces/' + d.project.spaceId + '/conventions')
        if (!live) return
        setData(d)
        setConv(c)
        setDraft(c.conventions)
        setEnv(d.project.env || '')
        setSaved({ conv: JSON.stringify(sendable(c.conventions)), env: d.project.env || '' })
      } catch {
        if (live) setMissing(true)
      }
    })()
    return () => {
      live = false
    }
  }, [id])

  const scan = data?.scans.find((s) => s.status === 'done')
  const body = useMemo(() => JSON.stringify({ conventions: sendable(draft), env }), [draft, env])

  // live preview of the draft (nothing is stored)
  useEffect(() => {
    if (!scan || !conv) return
    const n = ++seq.current
    setBusy(true)
    const timer = window.setTimeout(
      async () => {
        try {
          const r = await post<ReviewData>('/scans/' + scan.id + '/review', JSON.parse(body))
          if (n === seq.current) {
            setReview(r)
            setFailure(null)
          }
        } catch (err) {
          if (n === seq.current) setFailure(err)
        } finally {
          if (n === seq.current) setBusy(false)
        }
      },
      seq.current === 1 ? 0 : 450,
    )
    return () => window.clearTimeout(timer)
  }, [scan?.id, conv, body]) // eslint-disable-line react-hooks/exhaustive-deps

  if (missing) return <EmptyState icon={<ListChecks size={28} />} title={t('common.notFound')} />
  if (!data || !conv) return <Skeleton className="mt-4 h-48" />
  const { project, space } = data
  const canWrite = conv.canWrite
  const defaults = conv.defaults
  const dirty = JSON.stringify(sendable(draft)) !== saved.conv || env !== saved.env
  const rv = review?.review
  const envList = draft.envs?.length ? draft.envs : defaults.envs
  const order = review?.envOrder || envList.map((e) => e.name)
  const pct = (n: number, total: number) => new Intl.NumberFormat(lang, { style: 'percent', maximumFractionDigits: 0 }).format(total ? n / total : 0)
  const set = (patch: Partial<Conventions>) => setDraft((d) => ({ ...d, ...patch }))

  const header = (
    <PageHeader
      eyebrow={
        <>
          <Link to={'/spaces/' + space.id} className="hover:underline">
            {space.name}
          </Link>
          <span className="mx-1.5">/</span>
          <Link to={'/projects/' + project.id} className="hover:underline">
            {project.name}
          </Link>
        </>
      }
      title={t('review.title')}
      subtitle={scan ? t('review.subtitle', { date: f.dateTime(scan.createdAt), space: space.name }) : undefined}
      actions={
        scan && (
          <Link
            to={'/projects/' + project.id + '/explore'}
            className="inline-flex h-10 shrink-0 items-center gap-2 rounded-full bg-secondary-c ps-4 pe-6 text-sm font-medium text-on-secondary-c hover:shadow-e1"
          >
            <Network size={18} />
            {t('explorer.open')}
          </Link>
        )
      }
    />
  )
  if (!scan) {
    return (
      <div className="aa-enter">
        {header}
        <Card>
          <EmptyState icon={<ListChecks size={28} />} title={t('review.noScan')} />
        </Card>
      </div>
    )
  }

  // environments
  const setEnvs = (list: EnvDef[]) => set({ envs: list })
  const updateEnv = (i: number, e: EnvDef) => setEnvs(envList.map((x, j) => (j === i ? e : x)))
  const moveEnv = (i: number, by: number) => {
    const list = [...envList]
    const [e] = list.splice(i, 1)
    list.splice(i + by, 0, e)
    setEnvs(list)
  }
  const known = new Set(envList.flatMap((e) => [e.name.toLowerCase(), ...(e.aliases || []).map((a) => a.toLowerCase())]))
  const candidates = (rv?.envCandidates || []).filter((c) => !dismissed.includes(c.word) && !known.has(c.word.toLowerCase()))
  const otherEnvs = (rv?.envs || []).filter((e) => !envList.some((x) => x.name.toLowerCase() === e.name.toLowerCase()))
  const aliasOf = (envName: string, word: string) => setEnvs(envList.map((e) => (e.name === envName ? { ...e, aliases: [...(e.aliases || []), word] } : e)))
  const newEnv = (word: string, before: string) => {
    const list = [...envList]
    const i = list.findIndex((e) => e.name === before)
    list.splice(i < 0 ? list.length : i, 0, { name: word.toUpperCase(), aliases: [word.toLowerCase()] })
    setEnvs(list)
  }

  // applications
  const renames = draft.renames || {}
  const renameProgram = (current: string, to: string) => {
    const next = { ...renames }
    const sources = Object.keys(next).filter((k) => next[k] === current)
    if (sources.length) {
      for (const k of sources) {
        if (to.toLowerCase() === k) delete next[k]
        else next[k] = to
      }
    } else {
      next[current.toLowerCase()] = to
    }
    set({ renames: next })
  }
  const removeRename = (from: string) => {
    const next = { ...renames }
    delete next[from]
    set({ renames: next })
  }
  const programs = (rv?.programs || []).filter((p) => !filter.trim() || p.name.toLowerCase().includes(filter.trim().toLowerCase()))
  const shownPrograms = allPrograms || filter.trim() ? programs : programs.slice(0, 10)

  // rules
  const rules = draft.rules || []
  const setRules = (list: Rule[]) => set({ rules: list })
  const hits: (number | undefined)[] = []
  let k = 0
  for (const r of rules) hits.push(ready(r) ? rv?.ruleHits?.[k++] : undefined)

  // tags
  const effective = (field: 'programTags' | 'envTags') => (draft[field]?.length ? draft[field]! : defaults[field])
  const hasKey = (field: 'programTags' | 'envTags', key: string) => effective(field).some((x) => x.toLowerCase() === key.toLowerCase())
  const toggleKey = (field: 'programTags' | 'envTags', key: string) => {
    const list = effective(field)
    const next = hasKey(field, key) ? list.filter((x) => x.toLowerCase() !== key.toLowerCase()) : [key, ...list]
    if (field === 'programTags') set({ programTags: next })
    else set({ envTags: next })
  }

  const save = async () => {
    setSaving(true)
    try {
      const r = await put<{ conventions: Conventions }>('/spaces/' + project.spaceId + '/conventions', sendable(draft))
      if (env !== saved.env) {
        await put('/projects/' + project.id, { name: project.name, description: project.description, tags: project.tags, connectionId: project.connectionId, scope: project.scope, env })
        setData({ ...data, project: { ...project, env } })
      }
      setDraft(r.conventions)
      setSaved({ conv: JSON.stringify(sendable(r.conventions)), env })
      toast(t('review.saved'), 'success')
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="aa-enter pb-4">
      {header}
      {!canWrite && (
        <div className="mb-4">
          <Alert tone="neutral">{t('review.readOnly')}</Alert>
        </div>
      )}

      <div className="grid gap-4 sm:grid-cols-3">
        <Kpi label={t('review.kpi.programs')} value={rv ? pct(rv.classified, rv.total) : ''} sub={rv ? t('review.kpi.of', { n: f.number(rv.classified), total: f.number(rv.total) }) : ''} ratio={rv && rv.total ? rv.classified / rv.total : 0} />
        <Kpi
          label={t('review.kpi.envs')}
          value={rv ? pct(rv.withEnv, rv.total) : ''}
          sub={rv ? t('review.kpi.of', { n: f.number(rv.withEnv), total: f.number(rv.total) }) : ''}
          ratio={rv && rv.total ? rv.withEnv / rv.total : 0}
        />
        <Kpi label={t('review.kpi.count')} value={rv ? f.number(rv.programs.length) + ' · ' + f.number(rv.envs.length) : ''} sub={t('review.kpi.countHint')} />
      </div>
      <div className="flex h-8 items-center gap-2 text-xs text-muted" aria-live="polite">
        {busy && (
          <>
            <Spinner size={14} />
            {t('review.preview')}
          </>
        )}
      </div>
      {failure != null && (
        <div className="mb-4">
          <Alert tone="error">{errorText(t, failure)}</Alert>
        </div>
      )}

      <div className="flex flex-col gap-4">
        <Section title={t('review.envs')} description={t('review.envs.desc')}>
          <div role="radiogroup" aria-label={t('review.envs')} className="grid gap-3 md:grid-cols-2">
            <RadioCard checked={!draft.noEnvs} disabled={!canWrite} onClick={() => set({ noEnvs: undefined })} title={t('review.envs.inNames')} hint={t('review.envs.inNamesHint')} />
            <RadioCard checked={!!draft.noEnvs} disabled={!canWrite} onClick={() => set({ noEnvs: true })} title={t('review.envs.none')} hint={t('review.envs.noneHint')} />
          </div>
          <div className="mt-5 max-w-sm">
            <Select label={t('review.envs.account')} hint={t('review.envs.accountHint')} value={env} onChange={(e) => setEnv(e.target.value)} disabled={!canWrite}>
              <option value="">{t('review.envs.accountNone')}</option>
              {envList.map((e) => (
                <option key={e.name} value={e.name}>
                  {e.name}
                </option>
              ))}
              {env && !envList.some((e) => e.name === env) && <option value={env}>{env}</option>}
            </Select>
            {!env && rv?.guessedEnv && <p className="mt-2 text-sm leading-relaxed text-primary">{t('review.envs.guessed', { env: rv.guessedEnv, from: rv.guessedFrom || '' })}</p>}
          </div>

          {!draft.noEnvs && (
            <>
              <div className="mt-7 hidden items-center gap-3 px-1 pb-2 text-xs font-medium text-muted sm:flex">
                <span className="w-16" />
                <span className="w-36">{t('review.envs.name')}</span>
                <span className="flex-1">{t('review.envs.words')}</span>
                <span className="w-36">{t('review.envs.found')}</span>
                <span className="w-10" />
              </div>
              <ul className="mt-4 divide-y divide-line/60 border-y border-line/60 sm:mt-0">
                {envList.map((e, i) => {
                  const found = rv?.envs.find((x) => x.name.toLowerCase() === e.name.toLowerCase())
                  return (
                    <li key={i} className="grid grid-cols-[auto_minmax(0,1fr)_auto] items-center gap-x-3 gap-y-2 py-2.5 sm:flex">
                      <div className="order-1 flex w-16 shrink-0 sm:order-none">
                        <MiniButton label={t('review.envs.up')} disabled={!canWrite || i === 0} onClick={() => moveEnv(i, -1)}>
                          <ArrowUp size={16} />
                        </MiniButton>
                        <MiniButton label={t('review.envs.down')} disabled={!canWrite || i === envList.length - 1} onClick={() => moveEnv(i, 1)}>
                          <ArrowDown size={16} />
                        </MiniButton>
                      </div>
                      <input
                        value={e.name}
                        onChange={(ev) => updateEnv(i, { ...e, name: ev.target.value.toUpperCase() })}
                        disabled={!canWrite}
                        aria-label={t('review.envs.name')}
                        maxLength={30}
                        className={cx(fieldClass, 'order-2 w-full font-medium sm:order-none sm:w-36')}
                      />
                      <div className="order-4 col-span-3 min-w-0 sm:order-none sm:flex-1">
                        <ChipInput values={e.aliases || []} onChange={(aliases) => updateEnv(i, { ...e, aliases })} placeholder={t('review.envs.addWord')} disabled={!canWrite} label={t('review.envs.words') + ' ' + e.name} />
                      </div>
                      <div className={cx('order-5 col-span-3 min-w-0 text-xs text-muted sm:order-none sm:w-36', !found && 'hidden sm:block')}>
                        {found ? (
                          <>
                            <span className="font-medium text-fg tabular-nums">{t('review.resources', { n: f.number(found.resources) })}</span>
                            {Object.keys(found.words).length > 0 && (
                              <span className="ms-2 inline-block max-w-full truncate align-bottom font-mono sm:ms-0 sm:block" dir="ltr" title={Object.keys(found.words).join(', ')}>
                                {Object.keys(found.words).join(', ')}
                              </span>
                            )}
                          </>
                        ) : (
                          '—'
                        )}
                      </div>
                      {canWrite ? (
                        <IconButton label={t('common.remove') + ' ' + e.name} onClick={() => setEnvs(envList.filter((_, j) => j !== i))} className="order-3 sm:order-none">
                          <Trash2 size={16} />
                        </IconButton>
                      ) : (
                        <span className="order-3 w-10 sm:order-none" />
                      )}
                    </li>
                  )
                })}
              </ul>
              {canWrite && (
                <div className="mt-3 flex flex-wrap gap-2">
                  <Button variant="text" size="sm" icon={<Plus size={16} />} onClick={() => setEnvs([...envList, { name: '', aliases: [] }])}>
                    {t('review.envs.add')}
                  </Button>
                  {!!draft.envs?.length && (
                    <Button variant="text" size="sm" icon={<RotateCcw size={16} />} onClick={() => set({ envs: undefined })}>
                      {t('review.envs.default')}
                    </Button>
                  )}
                </div>
              )}
              {otherEnvs.length > 0 && (
                <div className="mt-3 flex flex-wrap items-center gap-1.5 text-xs text-muted">
                  {t('review.envs.other')}
                  {otherEnvs.map((e) => (
                    <button key={e.name} type="button" disabled={!canWrite} onClick={() => setEnvs([...envList, { name: e.name, aliases: [] }])} className={chipClass(false)}>
                      {canWrite && <Plus size={14} />}
                      {e.name}
                      <span className="tabular-nums">{f.number(e.resources)}</span>
                    </button>
                  ))}
                </div>
              )}
              {canWrite && candidates.length > 0 && (
                <div className="mt-6 rounded-2xl border border-primary/25 bg-primary/5 p-4">
                  <div className="flex items-center gap-2 text-sm font-medium">
                    <Lightbulb size={18} className="text-primary" />
                    {t('review.cands')}
                  </div>
                  <ul className="mt-1 divide-y divide-line/50">
                    {candidates.map((c) => (
                      <li key={c.word} className="flex flex-wrap items-center gap-x-4 gap-y-2 py-2.5">
                        <div className="min-w-0 flex-1 basis-64 text-sm">
                          {t('review.cands.text', { word: c.word, env: c.like, n: f.number(c.count) })}
                          <div className="truncate font-mono text-xs text-muted" dir="ltr" title={c.examples.join('\n')}>
                            {c.examples.join(' · ')}
                          </div>
                        </div>
                        <div className="flex flex-wrap gap-1">
                          <Button size="sm" variant="tonal" onClick={() => aliasOf(c.like, c.word)}>
                            {t('review.cands.alias', { env: c.like })}
                          </Button>
                          <Button size="sm" variant="text" onClick={() => newEnv(c.word, c.like)}>
                            {t('review.cands.new')}
                          </Button>
                          <Button size="sm" variant="text" onClick={() => setDismissed([...dismissed, c.word])}>
                            {t('review.cands.dismiss')}
                          </Button>
                        </div>
                      </li>
                    ))}
                  </ul>
                </div>
              )}
            </>
          )}
        </Section>

        <Section
          title={t('review.programs') + (rv ? ' (' + f.number(rv.programs.length) + ')' : '')}
          description={t('review.programs.desc')}
          actions={
            <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('review.programs.filter')} aria-label={t('review.programs.filter')} className={cx(fieldClass, 'w-full sm:w-56')} />
          }
        >
          <datalist id={programList}>
            {(rv?.programs || []).map((p) => (
              <option key={p.name} value={p.name} />
            ))}
          </datalist>
          <ul className="divide-y divide-line/60 border-y border-line/60">
            {shownPrograms.map((p) => (
              <ProgramRow key={p.name} p={p} order={order} canWrite={canWrite} listId={programList} tagged={pct(p.tagged, p.resources)} onRename={(to) => renameProgram(p.name, to)} />
            ))}
          </ul>
          {!filter.trim() && programs.length > 10 && (
            <Button variant="text" size="sm" className="mt-2" onClick={() => setAllPrograms(!allPrograms)}>
              {allPrograms ? t('review.showLess') : t('review.showAll', { n: f.number(programs.length) })}
            </Button>
          )}
          {Object.keys(renames).length > 0 && (
            <div className="mt-4 flex flex-wrap items-center gap-1.5">
              <span className="me-1 text-[13px] font-medium text-muted">{t('review.programs.renames')}</span>
              {Object.entries(renames).map(([from, to]) => (
                <span key={from} className="inline-flex h-7 items-center gap-1 rounded-lg bg-surface-2 ps-2.5 pe-1 text-[13px]">
                  <span dir="ltr">{from}</span>
                  <ArrowRight size={12} className="text-muted rtl:rotate-180" />
                  <span dir="ltr" className={to ? '' : 'text-muted italic'}>
                    {to || t('review.programs.hidden')}
                  </span>
                  {canWrite && (
                    <button type="button" onClick={() => removeRename(from)} aria-label={t('common.remove') + ' ' + from} className="flex size-5 items-center justify-center rounded-full text-muted hover:bg-fg/10">
                      <X size={12} />
                    </button>
                  )}
                </span>
              ))}
            </div>
          )}
          <div className="mt-6">
            <div className="mb-1.5 text-[13px] font-medium text-muted">{t('review.ignore')}</div>
            <ChipInput values={draft.ignore || []} onChange={(ignore) => set({ ignore })} placeholder={t('review.envs.addWord')} disabled={!canWrite} label={t('review.ignore')} />
            <p className="mt-1.5 text-xs leading-relaxed text-muted">{t('review.ignoreHint', { words: rv?.platform.length ? rv.platform.join(', ') : '—' })}</p>
          </div>
        </Section>

        <Section title={t('review.unclassified') + (rv ? ' (' + f.number(rv.total - rv.classified) + ')' : '')} description={t('review.unclassified.desc')}>
          {rv && rv.unclassified.length === 0 ? (
            <p className="text-sm text-muted">{t('review.unclassified.none')}</p>
          ) : (
            <>
              <ul className="divide-y divide-line/60 border-y border-line/60">
                {(rv?.unclassified || []).slice(0, allGroups ? 30 : 8).map((g) => (
                  <li key={g.word} className="flex flex-wrap items-center gap-x-4 gap-y-2 py-2.5">
                    <div className="min-w-0 flex-1 basis-64">
                      <div className="flex items-baseline gap-2">
                        <span className="font-mono text-sm font-medium" dir="ltr">
                          {g.word}
                        </span>
                        <span className="text-xs text-muted tabular-nums">{t('review.resources', { n: f.number(g.count) })}</span>
                      </div>
                      <div className="truncate font-mono text-xs text-muted" dir="ltr" title={g.examples.join('\n')}>
                        {g.examples.join(' · ')}
                      </div>
                    </div>
                    {canWrite && (
                      <Button size="sm" variant="tonal" icon={<Plus size={16} />} onClick={() => setRules([...rules, { match: g.word, program: g.word, fill: true }])}>
                        {t('review.unclassified.rule')}
                      </Button>
                    )}
                  </li>
                ))}
              </ul>
              {(rv?.unclassified.length || 0) > 8 && (
                <Button variant="text" size="sm" className="mt-2" onClick={() => setAllGroups(!allGroups)}>
                  {allGroups ? t('review.showLess') : t('review.showAll', { n: f.number(rv!.unclassified.length) })}
                </Button>
              )}
            </>
          )}
        </Section>

        <Section title={t('review.rules')} description={t('review.rules.desc')}>
          {rules.length > 0 && (
            <>
              <div className="hidden items-center gap-2 px-1 pb-2 text-xs font-medium text-muted sm:flex">
                <span className="flex-[1.4]">{t('review.rules.match')}</span>
                <span className="flex-1">{t('review.rules.program')}</span>
                <span className="w-36">{t('review.rules.env')}</span>
                <span className="w-40" />
                <span className="w-28 text-end">{t('review.rules.hits')}</span>
                <span className="w-10" />
              </div>
              <ul className="divide-y divide-line/60 border-y border-line/60">
                {rules.map((r, i) => {
                  const upd = (patch: Partial<Rule>) => setRules(rules.map((x, j) => (j === i ? { ...x, ...patch } : x)))
                  return (
                    <li key={i} className="flex flex-wrap items-center gap-2 py-2">
                      <input value={r.match} onChange={(e) => upd({ match: e.target.value })} disabled={!canWrite} placeholder="app-*-api" aria-label={t('review.rules.match')} maxLength={120} dir="ltr" className={cx(fieldClass, 'basis-full font-mono sm:flex-[1.4] sm:basis-0')} />
                      <input value={r.program || ''} onChange={(e) => upd({ program: e.target.value })} disabled={!canWrite} list={programList} placeholder={t('review.rules.program')} aria-label={t('review.rules.program')} maxLength={100} className={cx(fieldClass, 'flex-1 basis-32')} />
                      <select value={r.env || ''} onChange={(e) => upd({ env: e.target.value })} disabled={!canWrite} aria-label={t('review.rules.env')} className={cx(fieldClass, 'w-36 bg-surface')}>
                        <option value="">{t('review.rules.detected')}</option>
                        {envList.map((e) => (
                          <option key={e.name} value={e.name}>
                            {e.name}
                          </option>
                        ))}
                      </select>
                      <button type="button" disabled={!canWrite} aria-pressed={!!r.fill} title={t('review.rules.fillHint')} onClick={() => upd({ fill: r.fill ? undefined : true })} className={cx(chipClass(!!r.fill), 'h-10 w-40 justify-center')}>
                        {r.fill && <Check size={14} />}
                        {t('review.rules.fill')}
                      </button>
                      <span className="w-28 text-end text-xs text-muted tabular-nums">{hits[i] !== undefined ? t('review.resources', { n: f.number(hits[i]!) }) : '—'}</span>
                      {canWrite ? (
                        <IconButton label={t('common.remove')} onClick={() => setRules(rules.filter((_, j) => j !== i))}>
                          <Trash2 size={16} />
                        </IconButton>
                      ) : (
                        <span className="w-10" />
                      )}
                    </li>
                  )
                })}
              </ul>
              {rules.some((r) => !ready(r)) && <p className="mt-2 text-xs text-muted">{t('review.rules.incomplete')}</p>}
            </>
          )}
          {canWrite && (
            <Button variant="text" size="sm" icon={<Plus size={16} />} className="mt-2" onClick={() => setRules([...rules, { match: '' }])}>
              {t('review.rules.add')}
            </Button>
          )}
        </Section>

        <Section title={t('review.tags')} description={t('review.tags.desc')}>
          <div className="grid gap-5 md:grid-cols-2">
            <TagKeys label={t('review.tags.program')} values={effective('programTags')} builtin={!draft.programTags?.length} disabled={!canWrite} onChange={(v) => set({ programTags: v })} onReset={() => set({ programTags: undefined })} />
            {!draft.noEnvs && <TagKeys label={t('review.tags.env')} values={effective('envTags')} builtin={!draft.envTags?.length} disabled={!canWrite} onChange={(v) => set({ envTags: v })} onReset={() => set({ envTags: undefined })} />}
          </div>
          {rv && rv.tags.length > 0 && (
            <>
              <h3 className="mt-7 mb-2 text-sm font-medium">{t('review.tags.found')}</h3>
              <ul className="divide-y divide-line/60 border-y border-line/60">
                {rv.tags.slice(0, 15).map((tg) => (
                  <li key={tg.key} className="flex flex-wrap items-center gap-x-4 gap-y-2 py-2.5">
                    <div className="min-w-0 flex-1 basis-64">
                      <div className="flex flex-wrap items-baseline gap-x-2">
                        <span className="font-mono text-sm font-medium" dir="ltr">
                          {tg.key}
                        </span>
                        <span className="text-xs text-muted tabular-nums">{t('review.tags.coverage', { n: pct(tg.count, rv.total) })}</span>
                        {tg.auto ? <span className="text-xs text-primary">{t('review.tags.auto')}</span> : tg.envLike && <span className="text-xs text-primary">{t('review.tags.envLike')}</span>}
                      </div>
                      <div className="truncate font-mono text-xs text-muted" dir="ltr" title={tg.samples.join('\n')}>
                        {tg.samples.join(' · ')}
                        {tg.values > tg.samples.length ? ' …' : ''}
                      </div>
                    </div>
                    <div className="flex gap-1">
                      <button type="button" disabled={!canWrite} aria-pressed={hasKey('programTags', tg.key)} onClick={() => toggleKey('programTags', tg.key)} className={chipClass(hasKey('programTags', tg.key))}>
                        {hasKey('programTags', tg.key) && <Check size={14} />}
                        {t('review.tags.useProgram')}
                      </button>
                      {!draft.noEnvs && (
                        <button type="button" disabled={!canWrite} aria-pressed={hasKey('envTags', tg.key)} onClick={() => toggleKey('envTags', tg.key)} className={chipClass(hasKey('envTags', tg.key))}>
                          {hasKey('envTags', tg.key) && <Check size={14} />}
                          {t('review.tags.useEnv')}
                        </button>
                      )}
                    </div>
                  </li>
                ))}
              </ul>
            </>
          )}
        </Section>
      </div>

      {canWrite && dirty && (
        <div className="aa-enter sticky bottom-4 z-30 mt-6 flex flex-wrap items-center gap-x-4 gap-y-2 rounded-2xl bg-[#303030] px-5 py-3 text-sm text-[#f2f2f2] shadow-e2 dark:bg-[#e3e3e3] dark:text-[#1f1f1f]">
          <span className="min-w-0 flex-1">{t('review.unsaved')}</span>
          <div className="flex gap-2">
            <button
              type="button"
              className="h-10 rounded-full px-5 text-sm font-medium hover:bg-white/10 dark:hover:bg-black/10"
              onClick={() => {
                setDraft(JSON.parse(saved.conv) as Conventions)
                setEnv(saved.env)
              }}
            >
              {t('common.cancel')}
            </button>
            <Button onClick={save} loading={saving}>
              {t('common.save')}
            </Button>
          </div>
        </div>
      )}
    </div>
  )
}

function Kpi({ label, value, sub, ratio }: { label: string; value: string; sub: string; ratio?: number }) {
  return (
    <Card className="p-5">
      <div className="text-xs font-medium text-muted">{label}</div>
      <div className="mt-1 flex flex-wrap items-baseline gap-x-2">
        <span className="text-2xl font-medium tabular-nums">{value || '…'}</span>
        <span className="text-xs text-muted tabular-nums">{sub}</span>
      </div>
      {ratio !== undefined && (
        <div className="mt-3 h-1.5 overflow-hidden rounded-full bg-surface-2">
          <div className="h-full rounded-full bg-primary transition-[width] duration-500" style={{ width: Math.round(ratio * 100) + '%' }} />
        </div>
      )}
    </Card>
  )
}

function RadioCard({ checked, onClick, title, hint, disabled }: { checked: boolean; onClick: () => void; title: string; hint: string; disabled?: boolean }) {
  return (
    <button
      type="button"
      role="radio"
      aria-checked={checked}
      disabled={disabled}
      onClick={onClick}
      className={cx('flex items-start gap-3 rounded-2xl border p-4 text-start transition-colors disabled:cursor-default', checked ? 'border-primary bg-primary/6' : 'border-line hover:bg-fg/4 disabled:hover:bg-transparent')}
    >
      <span className={cx('mt-0.5 flex size-5 shrink-0 items-center justify-center rounded-full border-2', checked ? 'border-primary' : 'border-outline')}>{checked && <span className="size-2.5 rounded-full bg-primary" />}</span>
      <span className="min-w-0">
        <span className="block text-sm font-medium">{title}</span>
        <span className="mt-0.5 block text-xs leading-relaxed text-muted">{hint}</span>
      </span>
    </button>
  )
}

function MiniButton({ label, onClick, disabled, children }: { label: string; onClick: () => void; disabled?: boolean; children: ReactNode }) {
  return (
    <button type="button" aria-label={label} title={label} disabled={disabled} onClick={onClick} className="inline-flex size-8 items-center justify-center rounded-full text-muted hover:bg-fg/8 disabled:opacity-30 disabled:hover:bg-transparent">
      {children}
    </button>
  )
}

/** Words or tag keys as removable chips, with a field to add more (Enter or comma). */
function ChipInput({ values, onChange, placeholder, disabled, label, keys }: { values: string[]; onChange: (v: string[]) => void; placeholder: string; disabled?: boolean; label: string; keys?: boolean }) {
  const { t } = useI18n()
  const [text, setText] = useState('')
  const add = (raw: string) => {
    const next = [...values]
    for (const part of raw.split(keys ? /,/ : /[,\s]+/)) {
      const v = part.trim()
      if (v && !next.some((x) => x.toLowerCase() === v.toLowerCase())) next.push(v)
    }
    if (next.length !== values.length) onChange(next)
    setText('')
  }
  return (
    <div className={cx('flex min-h-10 flex-wrap items-center gap-1.5 rounded-xl border border-outline/50 px-1.5 py-1 transition-colors focus-within:border-primary focus-within:ring-1 focus-within:ring-primary', disabled && 'opacity-70')}>
      {values.map((v) => (
        <span key={v} className="inline-flex h-7 max-w-full items-center gap-1 rounded-lg bg-surface-2 ps-2.5 pe-1 text-[13px]">
          <span className="truncate" dir="ltr">
            {v}
          </span>
          {!disabled && (
            <button type="button" onClick={() => onChange(values.filter((x) => x !== v))} aria-label={t('common.remove') + ' ' + v} className="flex size-5 shrink-0 items-center justify-center rounded-full text-muted hover:bg-fg/10">
              <X size={12} />
            </button>
          )}
        </span>
      ))}
      {!disabled && (
        <input
          value={text}
          onChange={(e) => setText(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'Enter' || e.key === ',') {
              e.preventDefault()
              add(text)
            } else if (e.key === 'Backspace' && !text && values.length) {
              onChange(values.slice(0, -1))
            }
          }}
          onBlur={() => text.trim() && add(text)}
          placeholder={placeholder}
          aria-label={label}
          className="h-7 min-w-0 flex-1 basis-28 bg-transparent px-1.5 text-[13px] outline-none placeholder:text-muted"
        />
      )}
    </div>
  )
}

function TagKeys({ label, values, builtin, disabled, onChange, onReset }: { label: string; values: string[]; builtin: boolean; disabled?: boolean; onChange: (v: string[]) => void; onReset: () => void }) {
  const { t } = useI18n()
  return (
    <div>
      <div className="mb-1.5 flex items-center gap-2 text-[13px] font-medium text-muted">
        {label}
        {builtin ? (
          <Badge>{t('review.tags.builtin')}</Badge>
        ) : (
          !disabled && (
            <button type="button" onClick={onReset} className="text-xs font-medium text-primary hover:underline">
              {t('review.tags.reset')}
            </button>
          )
        )}
      </div>
      <ChipInput keys values={values} onChange={onChange} placeholder={t('review.tags.addKey')} disabled={disabled} label={label} />
    </div>
  )
}

function ProgramRow({ p, order, canWrite, listId, tagged, onRename }: { p: ProgramStat; order: string[]; canWrite: boolean; listId: string; tagged: string; onRename: (to: string) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const [editing, setEditing] = useState(false)
  const [value, setValue] = useState(p.name)
  return (
    <li className="flex flex-wrap items-center gap-x-4 gap-y-1.5 py-2.5">
      <div className="min-w-0 flex-1 basis-60">
        {editing ? (
          <form
            className="flex items-center gap-1"
            onSubmit={(e) => {
              e.preventDefault()
              const to = value.trim()
              setEditing(false)
              if (to && to !== p.name) onRename(to)
            }}
          >
            <input autoFocus value={value} onChange={(e) => setValue(e.target.value)} list={listId} maxLength={100} aria-label={t('review.programs.rename')} className={cx(fieldClass, 'w-full max-w-xs')} />
            <IconButton label={t('common.save')} type="submit">
              <Check size={18} />
            </IconButton>
            <IconButton
              label={t('common.cancel')}
              onClick={() => {
                setEditing(false)
                setValue(p.name)
              }}
            >
              <X size={18} />
            </IconButton>
          </form>
        ) : (
          <div className="flex flex-wrap items-baseline gap-x-2">
            <span className="font-medium break-all">{p.name}</span>
            <span className="text-xs text-muted tabular-nums">{t('review.resources', { n: f.number(p.resources) })}</span>
          </div>
        )}
        <div className="mt-0.5 truncate font-mono text-xs text-muted" dir="ltr" title={p.examples.join('\n')}>
          {p.examples.join(' · ')}
        </div>
      </div>
      <div className="flex flex-wrap gap-1">
        {sortEnvs(Object.keys(p.envs), order).map((e) => (
          <Badge key={e}>
            {e}
            <span className="tabular-nums">{f.number(p.envs[e])}</span>
          </Badge>
        ))}
      </div>
      <span className="text-xs whitespace-nowrap text-muted tabular-nums sm:w-28 sm:text-end">{t('review.programs.tagged', { n: tagged })}</span>
      {canWrite && (
        <div className="ms-auto flex sm:ms-0">
          <IconButton label={t('review.programs.rename')} onClick={() => setEditing(true)} disabled={editing}>
            <Pencil size={16} />
          </IconButton>
          <IconButton label={t('review.programs.hide')} onClick={() => onRename('')}>
            <EyeOff size={16} />
          </IconButton>
        </div>
      )}
    </li>
  )
}

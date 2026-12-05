import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import { Activity, ArrowLeft, Blocks, Check, ChevronDown, Columns3, Crosshair, FileCode2, GitCompareArrows, History, Layers, Lightbulb, Network, Radar, Scale, ShieldCheck, Sparkles, Table2, Workflow, X } from 'lucide-react'
import { ApiError, get, put, type Connection, type Project, type Scan, type Scope, type Space } from '../lib/api'
import { scopeFromSearch, scopeLabel, scopeParams, sameScope, TABLES, viewKey, type Outline, type SavedLayout, type TableName, type View } from '../lib/explorer'
import { useFormat, useI18n } from '../lib/i18n'
import { Link, match, useLeaveGuard, useRouter } from '../lib/router'
import { errorText, useMe, useToast } from '../lib/session'
import { Button, cx, EmptyState, Menu, MenuItem, Spinner } from '../components/ui'
import { Advice } from '../components/explorer/Advice'
import { Compliance } from '../components/explorer/Compliance'
import { Iac } from '../components/explorer/Iac'
import { Resilience } from '../components/explorer/Resilience'
import { Architecture, type ArchSection } from '../components/explorer/Architecture'
import { AssistantPanel } from '../components/explorer/Assistant'
import { Compare } from '../components/explorer/Compare'
import { Diagram, type DiagramHandle } from '../components/explorer/Diagram'
import { DetailPanel } from '../components/explorer/Detail'
import { ExportMenu } from '../components/explorer/ExportMenu'
import { layout, type LayoutMode, type Placement } from '../components/explorer/layout'
import { SGMatrix } from '../components/explorer/Matrix'
import { ScopePicker } from '../components/explorer/ScopePicker'
import { SearchBox } from '../components/explorer/SearchBox'
import { Tables } from '../components/explorer/Tables'

interface ProjectData {
  project: Project
  space: Space
  connection: Connection | null
  scans: Scan[]
  canWrite: boolean
}

type Tab = 'diagram' | 'tables' | 'matrix' | 'compare' | 'advice' | 'compliance' | 'iac' | 'resilience' | 'architecture'

interface Drawn {
  id: string
  view: View
  placement: Placement
  saved: SavedLayout
}

export function ExplorerPage() {
  const { path, search, navigate } = useRouter()
  const id = match('/projects/:id/explore', path)!.id
  const { t } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const me = useMe()
  const [asking, setAsking] = useState(false)
  const [data, setData] = useState<ProjectData | null>(null)
  const [missing, setMissing] = useState(false)
  const [outline, setOutline] = useState<Outline | null>(null)
  const [drawn, setDrawn] = useState<Drawn | null>(null)
  const [phase, setPhase] = useState<'loading' | 'layout' | 'ready' | 'failed'>('loading')
  const [picking, setPicking] = useState(false)
  const [dirty, setDirty] = useState(false)
  const diagram = useRef<DiagramHandle>(null)
  // stable stand-in for the diagram, which is remounted for every view
  const diagramProxy = useMemo<DiagramHandle>(
    () => ({
      focus: (rid) => diagram.current?.focus(rid),
      capture: () => (diagram.current ? diagram.current.capture() : Promise.reject(new Error('no diagram'))),
      drawio: (title) => diagram.current?.drawio(title) ?? '',
    }),
    [],
  )

  useEffect(() => {
    get<ProjectData>('/projects/' + id)
      .then(setData)
      .catch(() => setMissing(true))
  }, [id])

  const done = useMemo(() => (data?.scans || []).filter((s) => s.status === 'done'), [data])
  const scan = done.find((s) => s.id === search.get('scan')) || done[0]
  const scanId = scan?.id || ''
  const scope: Scope = scopeFromSearch(search) || data?.project.scope || { kind: 'all' }
  const level = Math.min(3, Math.max(1, Number(search.get('level')) || 1))
  const focus = search.get('focus') || ''
  const depth = Math.min(3, Math.max(1, Number(search.get('depth')) || 1))
  const tab = (['diagram', 'tables', 'matrix', 'compare', 'advice', 'compliance', 'iac', 'resilience', 'architecture'].includes(search.get('tab') || '') ? search.get('tab') : 'diagram') as Tab
  // architecture tab: C4 level (c4), section (arch=decisions) and the decision on show (adr)
  const c4Level = search.get('c4') === '2' ? 2 : 1
  const archSection: ArchSection = search.get('arch') === 'decisions' ? 'decisions' : 'c4'
  const adrId = search.get('adr')
  const table = (TABLES as readonly string[]).includes(search.get('table') || '') ? (search.get('table') as TableName) : 'services'
  const node = search.get('node')
  const mode: LayoutMode = search.get('layout') === 'tiers' ? 'tiers' : 'flow'
  const key = viewKey(level, scope, focus ? focus + '|' + depth : undefined, mode)

  const setParams = useCallback(
    (changes: Record<string, string | null>, scopeChange?: Scope) => {
      const q = new URLSearchParams(window.location.search)
      if (scopeChange) {
        for (const k of ['kind', 'program', 'env', 'entry', 'vpc', 'tagKey', 'tagValue', 'keywords']) q.delete(k)
        scopeParams(scopeChange).forEach((v, k) => q.set(k, v))
      }
      for (const [k, v] of Object.entries(changes)) {
        if (v === null || v === '') q.delete(k)
        else q.set(k, v)
      }
      navigate(window.location.pathname + '?' + q.toString(), { replace: true })
    },
    [navigate],
  )

  // unsaved layout: confirm before drawing something else or leaving
  const dirtyRef = useRef(false)
  dirtyRef.current = dirty
  const guard = useCallback(() => !dirtyRef.current || window.confirm(t('explorer.leave')), [t])
  useLeaveGuard(guard)

  // the tab bar scrolls on narrow screens: keep the selected tab in view
  const tabBar = useRef<HTMLDivElement>(null)
  useEffect(() => {
    tabBar.current?.querySelector('[aria-selected="true"]')?.scrollIntoView({ inline: 'nearest', block: 'nearest' })
  }, [tab])

  useEffect(() => {
    if (!scanId) return
    let live = true
    setOutline(null)
    get<Outline>(`/scans/${scanId}/outline`)
      .then((o) => live && setOutline(o))
      .catch(() => {})
    return () => {
      live = false
    }
  }, [scanId])

  const viewQuery = useMemo(() => {
    const q = scopeParams(scope)
    q.set('level', String(level))
    if (focus) {
      q.set('focus', focus)
      q.set('depth', String(depth))
    }
    return q.toString()
  }, [scope, level, focus, depth])

  useEffect(() => {
    if (!scanId) return
    let live = true
    setPhase('loading')
    Promise.all([get<View>(`/scans/${scanId}/view?${viewQuery}`), get<SavedLayout>(`/projects/${id}/layout?key=${encodeURIComponent(key)}`).catch(() => ({}) as SavedLayout)])
      .then(async ([v, saved]) => {
        if (!live) return
        setPhase('layout')
        const placement = await layout(v, mode)
        if (!live) return
        setDrawn({ id: scanId + '|' + key + '|' + Date.now(), view: v, placement, saved })
        setDirty(false)
        setPhase('ready')
      })
      .catch(() => live && setPhase('failed'))
    return () => {
      live = false
    }
  }, [scanId, viewQuery, key, id, mode])

  const open = (rid: string) => {
    if (tab === 'diagram' && drawn?.view.nodes.some((n) => n.id === rid)) diagram.current?.focus(rid)
    setParams({ node: rid })
  }

  const onSave = async (l: SavedLayout) => {
    try {
      await put(`/projects/${id}/layout?key=${encodeURIComponent(key)}`, l)
      toast(t('explorer.saved'), 'success')
      setDirty(false)
      return true
    } catch (err) {
      toast(errorText(t, err), 'error')
      return false
    }
  }

  const makeDefault = async () => {
    if (!data) return
    const p = data.project
    try {
      const updated = await put<Project>('/projects/' + p.id, { name: p.name, description: p.description, tags: p.tags, connectionId: p.connectionId, scope })
      setData({ ...data, project: { ...p, ...updated, scope } })
      toast(t('explorer.scope.defaultSaved'), 'success')
    } catch (err) {
      toast(err instanceof ApiError ? errorText(t, err) : t('common.error'), 'error')
    }
  }

  if (missing) return <EmptyState icon={<Network size={28} />} title={t('common.notFound')} />
  if (!data)
    return (
      <div className="flex h-[calc(100dvh-4rem)] items-center justify-center text-primary">
        <Spinner size={32} />
      </div>
    )
  const { project, space, canWrite } = data

  if (!scan)
    return (
      <div className="px-4 py-10">
        <EmptyState
          icon={<Radar size={28} />}
          title={t('explorer.noScanTitle')}
          text={t('explorer.noScan')}
          action={
            <Link to={'/projects/' + project.id} className="inline-flex h-10 items-center rounded-md bg-primary px-6 text-sm font-medium text-on-primary">
              {project.name}
            </Link>
          }
        />
      </div>
    )

  const tabs: { value: Tab; label: string; icon: React.ReactNode }[] = [
    { value: 'diagram', label: t('explorer.tab.diagram'), icon: <Network size={16} /> },
    { value: 'tables', label: t('explorer.tab.tables'), icon: <Table2 size={16} /> },
    { value: 'matrix', label: t('explorer.tab.matrix'), icon: <ShieldCheck size={16} /> },
    { value: 'compare', label: t('explorer.tab.compare'), icon: <GitCompareArrows size={16} /> },
    { value: 'advice', label: t('explorer.tab.advice'), icon: <Lightbulb size={16} /> },
    { value: 'compliance', label: t('explorer.tab.compliance'), icon: <Scale size={16} /> },
    { value: 'iac', label: t('explorer.tab.iac'), icon: <FileCode2 size={16} /> },
    { value: 'resilience', label: t('explorer.tab.resilience'), icon: <Activity size={16} /> },
    { value: 'architecture', label: t('explorer.tab.architecture'), icon: <Blocks size={16} /> },
  ]
  const ai = !!me.features?.ai
  const focusName = focus && (drawn?.view.nodes.find((n) => n.id === focus)?.name || focus.slice(focus.lastIndexOf('/') + 1))
  const isDefault = sameScope(scope, project.scope || { kind: 'all' })
  const diagramReady = tab === 'diagram' && phase === 'ready' && !!drawn && drawn.view.nodes.length > 0

  return (
    <div className="flex h-[calc(100dvh-4rem)] flex-col">
      <header className="flex flex-wrap items-center gap-x-3 gap-y-2 border-b border-line/70 px-3 py-2 sm:px-4">
        <Link to={'/projects/' + project.id} className="inline-flex size-10 shrink-0 items-center justify-center rounded-full text-muted hover:bg-fg/8" aria-label={project.name} title={project.name}>
          <ArrowLeft size={20} className="rtl:rotate-180" />
        </Link>
        <div className="min-w-0 me-1">
          <div className="truncate text-xs text-muted">
            <Link to={'/spaces/' + space.id} className="inline-block py-1 hover:underline">
              {space.name}
            </Link>
            {' / '}
            <Link to={'/projects/' + project.id} className="inline-block py-1 hover:underline">
              {project.name}
            </Link>
          </div>
          <div className="flex items-center gap-1">
            <h1 className="text-lg leading-6 font-normal">{t('explorer.title')}</h1>
            <Menu
              align="start"
              trigger={(_, toggle) => (
                <button type="button" onClick={toggle} className="inline-flex h-7 items-center gap-1 rounded-full px-2 text-xs text-muted hover:bg-fg/8" title={t('explorer.scanPick')}>
                  <History size={14} />
                  {f.dateTime(scan.createdAt)}
                  <ChevronDown size={14} />
                </button>
              )}
            >
              {(close) =>
                done.slice(0, 20).map((s) => (
                  <MenuItem
                    key={s.id}
                    icon={s.id === scan.id ? <Check size={18} /> : <span className="inline-block w-[18px]" />}
                    onClick={() => {
                      close()
                      setParams({ scan: s.id === done[0].id ? null : s.id, node: null })
                    }}
                  >
                    <span className="tabular-nums">{f.dateTime(s.createdAt)}</span>
                    <span className="ms-2 text-xs text-muted">{t('explorer.scope.resources', { n: f.number(s.summary.resources || 0) })}</span>
                  </MenuItem>
                ))
              }
            </Menu>
          </div>
        </div>

        <div className="flex min-w-0 items-center gap-1">
          <button
            type="button"
            onClick={() => setPicking(true)}
            className="inline-flex h-10 max-w-72 min-w-0 items-center gap-2 rounded-full border border-line px-4 text-sm hover:bg-fg/5"
            title={t('explorer.scope')}
          >
            <Layers size={16} className="shrink-0 text-muted" />
            <span className="truncate">{scopeLabel(t, scope, outline)}</span>
            <ChevronDown size={16} className="shrink-0 text-muted" />
          </button>
          {canWrite && !isDefault && (
            <Button variant="text" size="sm" onClick={makeDefault}>
              {t('explorer.scope.makeDefault')}
            </Button>
          )}
        </div>

        {tab === 'diagram' && (
          <div role="radiogroup" aria-label={t('explorer.level')} className="flex h-10 shrink-0 overflow-hidden rounded-full border border-line text-sm">
            {[1, 2, 3].map((l) => (
              <button
                key={l}
                type="button"
                role="radio"
                aria-checked={level === l}
                onClick={() => setParams({ level: l === 1 ? null : String(l) })}
                className={cx('flex items-center gap-1.5 border-line px-3 not-first:border-s', level === l ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
                title={t(('explorer.level.' + l) as 'explorer.level.1')}
              >
                {level === l && <Check size={14} />}
                <span className="hidden xl:inline">{t(('explorer.level.' + l) as 'explorer.level.1')}</span>
                <span className="xl:hidden">{l}</span>
              </button>
            ))}
          </div>
        )}

        {tab === 'diagram' && (
          <div role="radiogroup" aria-label={t('explorer.layout')} className="flex h-10 shrink-0 overflow-hidden rounded-full border border-line text-sm">
            {(['flow', 'tiers'] as const).map((m) => (
              <button
                key={m}
                type="button"
                role="radio"
                aria-checked={mode === m}
                onClick={() => setParams({ layout: m === 'flow' ? null : m })}
                className={cx('flex items-center gap-1.5 border-line px-3 not-first:border-s', mode === m ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
                title={t(m === 'flow' ? 'explorer.layout.flowHint' : 'explorer.layout.tiersHint')}
              >
                {m === 'flow' ? <Workflow size={15} /> : <Columns3 size={15} />}
                <span className="hidden 2xl:inline">{t(m === 'flow' ? 'explorer.layout.flow' : 'explorer.layout.tiers')}</span>
              </button>
            ))}
          </div>
        )}

        {focus && tab === 'diagram' && (
          <div className="flex h-10 min-w-0 items-center gap-1 rounded-full bg-primary-c ps-4 pe-2 text-sm text-on-primary-c">
            <Crosshair size={15} className="shrink-0" />
            <span className="max-w-48 truncate">{t('explorer.focusOn', { name: focusName })}</span>
            <select
              value={depth}
              onChange={(e) => setParams({ depth: e.target.value === '1' ? null : e.target.value })}
              className="ms-1 h-7 rounded-md bg-transparent px-1 text-xs"
              aria-label={t('explorer.depth')}
            >
              {[1, 2, 3].map((d) => (
                <option key={d} value={d}>
                  {t('explorer.depthN', { n: d })}
                </option>
              ))}
            </select>
            <button type="button" onClick={() => setParams({ focus: null, depth: null })} className="rounded-full p-1 hover:bg-fg/10" aria-label={t('explorer.focus.exit')} title={t('explorer.focus.exit')}>
              <X size={15} />
            </button>
          </div>
        )}

        {tab === 'diagram' && drawn && (
          <div className="w-full sm:w-64 lg:w-72">
            <SearchBox
              scanId={scanId}
              nodes={drawn.view.nodes}
              onPick={(rid, inView) => {
                if (inView) {
                  diagram.current?.focus(rid)
                  setParams({ node: rid })
                } else setParams({ focus: rid, depth: null, node: rid })
              }}
              onKeywords={(words) => setParams({ focus: null, depth: null, node: null }, { kind: 'keyword', keywords: words })}
            />
          </div>
        )}

        <div className="ms-auto flex max-w-full min-w-0 items-center gap-2">
          {ai && (
            <button
              type="button"
              onClick={() => setAsking((v) => !v)}
              aria-pressed={asking}
              className={cx('inline-flex h-10 shrink-0 items-center gap-1.5 rounded-full border px-4 text-sm', asking ? 'border-transparent bg-primary-c font-medium text-on-primary-c' : 'border-line hover:bg-fg/5')}
              title={t('assistant.open')}
            >
              <Sparkles size={16} />
              <span className="hidden xl:inline">{t('assistant.open')}</span>
            </button>
          )}
          <ExportMenu
            projectId={project.id}
            projectName={project.name}
            scanId={scanId}
            scanDate={scan.createdAt}
            scope={scope}
            scopeLabel={scope.kind === 'all' ? '' : scopeLabel(t, scope, outline)}
            level={level}
            canWrite={canWrite}
            diagram={diagramReady ? diagramProxy : null}
          />
        </div>
        <div ref={tabBar} role="tablist" className="order-last -mx-3 -mb-2 flex basis-full overflow-x-auto border-t border-line/70 px-1 text-sm [scrollbar-width:none] sm:-mx-4 sm:px-3 [&::-webkit-scrollbar]:hidden">
          {tabs.map((tb) => (
            <button
              key={tb.value}
              type="button"
              role="tab"
              aria-selected={tab === tb.value}
              onClick={() => setParams({ tab: tb.value === 'diagram' ? null : tb.value })}
              className={cx('relative flex h-11 shrink-0 items-center gap-2 px-3 whitespace-nowrap hover:bg-fg/5 sm:px-4', tab === tb.value ? 'font-medium text-primary' : 'text-muted')}
            >
              {tb.icon}
              {tb.label}
              {tab === tb.value && <span className="absolute inset-x-2 bottom-0 h-[3px] rounded-t-full bg-primary" />}
            </button>
          ))}
        </div>
      </header>

      <div className="relative flex min-h-0 flex-1">
        <div className="relative min-w-0 flex-1" hidden={tab !== 'diagram'}>
          {drawn && drawn.view.nodes.length > 0 && (
            <DiagramHost key={drawn.id} drawn={drawn} handle={diagram} selected={node} onSelect={(rid) => setParams({ node: rid })} canWrite={canWrite} onSave={onSave} onDirty={setDirty} />
          )}
          {phase === 'ready' && drawn && drawn.view.nodes.length === 0 && <EmptyState icon={<Network size={28} />} title={t('explorer.empty')} text={t('explorer.emptyText')} />}
          {phase === 'failed' && <EmptyState icon={<Network size={28} />} title={t('explorer.layoutFailed')} />}
          {(phase === 'loading' || phase === 'layout') && (
            <div className="absolute inset-0 z-10 flex items-center justify-center bg-bg/60">
              <div className="flex items-center gap-3 rounded-lg bg-surface px-5 py-3 text-sm shadow-e2">
                <Spinner size={20} />
                {phase === 'layout' ? t('explorer.layouting') : t('common.loading')}
              </div>
            </div>
          )}
        </div>
        {tab === 'tables' && (
          <div className="min-w-0 flex-1">
            <Tables scanId={scanId} scope={scope} name={table} onName={(n) => setParams({ table: n === 'services' ? null : n })} onOpen={open} />
          </div>
        )}
        {tab === 'matrix' && (
          <div className="min-w-0 flex-1">
            <SGMatrix scanId={scanId} scope={scope} onOpen={open} />
          </div>
        )}
        {tab === 'compare' && (
          <div className="min-w-0 flex-1">
            <Compare scanId={scanId} scans={done} scope={scope} scopeText={scopeLabel(t, scope, outline)} outline={outline} onOpen={open} />
          </div>
        )}
        {tab === 'advice' && (
          <div className="min-w-0 flex-1">
            <Advice scanId={scanId} scope={scope} reviewHref={'/projects/' + id + '/review'} onOpen={open} onFindings={() => setParams({ tab: 'tables', table: 'findings' })} />
          </div>
        )}
        {tab === 'compliance' && (
          <div className="min-w-0 flex-1 overflow-y-auto">
            <Compliance scanId={scanId} scope={scope} onOpen={open} />
          </div>
        )}
        {tab === 'iac' && (
          <div className="min-w-0 flex-1 overflow-y-auto">
            <Iac scanId={scanId} scope={scope} onOpen={open} />
          </div>
        )}
        {tab === 'resilience' && (
          <div className="min-w-0 flex-1 overflow-y-auto">
            <Resilience scanId={scanId} scope={scope} onOpen={open} />
          </div>
        )}
        {tab === 'architecture' && (
          <div className="min-w-0 flex-1 overflow-y-auto">
            <Architecture
              scanId={scanId}
              projectId={project.id}
              scope={scope}
              canWrite={canWrite}
              section={archSection}
              onSection={(s) => setParams({ arch: s === 'decisions' ? 'decisions' : null, adr: null })}
              level={c4Level}
              onLevel={(l) => setParams({ c4: l === 1 ? null : String(l) })}
              adrId={adrId}
              onAdr={(a) => setParams({ adr: a })}
              onOpen={open}
            />
          </div>
        )}
        {node && (
          <div className={cx('absolute inset-y-0 end-0 z-30 w-full border-s border-line/70 shadow-e2 sm:w-[420px]', asking && 'lg:end-[440px]')}>
            <DetailPanel
              scanId={scanId}
              projectId={project.id}
              id={node}
              onClose={() => setParams({ node: null })}
              onOpen={open}
              onFocus={(rid) => setParams({ focus: rid, depth: null, tab: null, node: rid })}
              onDecision={(aid) => setParams({ tab: 'architecture', arch: 'decisions', adr: aid, node: null })}
            />
          </div>
        )}
        {ai && (
          <div className="absolute inset-y-0 end-0 z-40 w-full border-s border-line/70 shadow-e2 sm:w-[440px]" hidden={!asking}>
            <AssistantPanel key={scanId} scanId={scanId} scope={scope} scopeText={scopeLabel(t, scope, outline)} projectName={project.name} provider={me.features?.aiProvider || ''} onClose={() => setAsking(false)} />
          </div>
        )}
      </div>

      {outline && <ScopePicker open={picking} onClose={() => setPicking(false)} outline={outline} current={scope} onPick={(s) => setParams({ focus: null, depth: null, node: null }, s)} reviewHref={'/projects/' + id + '/review'} />}
    </div>
  )
}

function DiagramHost({
  drawn,
  handle,
  selected,
  onSelect,
  canWrite,
  onSave,
  onDirty,
}: {
  drawn: Drawn
  handle: React.Ref<DiagramHandle>
  selected: string | null
  onSelect: (id: string | null) => void
  canWrite: boolean
  onSave: (l: SavedLayout) => Promise<boolean>
  onDirty: (d: boolean) => void
}) {
  return (
    <div className="absolute inset-0">
      <Diagram ref={handle} view={drawn.view} placement={drawn.placement} saved={drawn.saved} selected={selected} onSelect={onSelect} canWrite={canWrite} onSave={onSave} onDirty={onDirty} />
    </div>
  )
}

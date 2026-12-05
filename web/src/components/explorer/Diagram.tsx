import '@xyflow/react/dist/style.css'
import { createContext, memo, useCallback, useContext, useEffect, useImperativeHandle, useMemo, useRef, useState, type Ref } from 'react'
import { toPng } from 'html-to-image'
import {
  applyNodeChanges,
  Background,
  BackgroundVariant,
  BaseEdge,
  ControlButton,
  Controls,
  EdgeLabelRenderer,
  getSmoothStepPath,
  Handle,
  MarkerType,
  MiniMap,
  NodeResizer,
  Panel,
  Position,
  ReactFlow,
  ReactFlowProvider,
  useInternalNode,
  useNodesState,
  useReactFlow,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeChange,
  type NodeProps,
} from '@xyflow/react'
import { ChevronDown, RotateCcw, Save, StickyNote, X } from 'lucide-react'
import { EDGE_CLASSES, type EdgeClass, type GroupType, type Note, type SavedLayout, type VEdge, type VGroup, type View, type VNode } from '../../lib/explorer'
import { useI18n, type TFunc } from '../../lib/i18n'
import { useTheme } from '../../lib/session'
import { Button, cx } from '../ui'
import { groupIcons, typeName } from './icons'
import { GROUP_PAD, GROUP_TOP, labelPoint, isSmall, NODE_H, NODE_W, roundedPath, SMALL_H, SMALL_W, type Placement } from './layout'
import { toDrawio, type DrawNode } from './drawio'
import { TypeIcon } from './TypeIcon'

type ResourceNode = Node<{ node: VNode }, 'resource'>
type GroupNode = Node<{ group: VGroup }, 'awsGroup'>
type NoteNode = Node<{ text: string }, 'note'>
type AnyNode = ResourceNode | GroupNode | NoteNode
type XY = { x: number; y: number }
type FlowEdge = Edge<{ e: VEdge; color: string; route?: XY[]; srcAbs?: XY; tgtAbs?: XY; dim: boolean; hot: boolean; label: boolean; animate: boolean }, 'flow'>

const edgePalette: Record<'light' | 'dark', Record<EdgeClass, string>> = {
  light: { traffic: '#1967d2', network: '#e37400', access: '#9334e6', event: '#d01884', config: '#80868b', structure: '#a8adb3' },
  dark: { traffic: '#8ab4f8', network: '#fcad70', access: '#d7aefb', event: '#ff8bcb', config: '#9aa0a6', structure: '#6f7378' },
}

export interface DiagramHandle {
  focus: (id: string) => void
  /** PNG (data URL) of the whole diagram, in the light theme */
  capture: () => Promise<string>
  /** draw.io file of the diagram as arranged */
  drawio: (title: string) => string
}

interface Props {
  view: View
  placement: Placement
  saved: SavedLayout
  selected: string | null
  onSelect: (id: string | null) => void
  canWrite: boolean
  onSave: (layout: SavedLayout) => Promise<boolean>
  onDirty?: (dirty: boolean) => void
  ref?: Ref<DiagramHandle>
}

interface Prefs {
  hidden: EdgeClass[]
  animate: boolean
  labels: boolean
  legend: boolean
}

const PREFS = 'aa-explorer'
// positions saved for an older drawing (other containers) no longer fit; notes still do
const LAYOUT_VERSION = 2

function loadPrefs(): Prefs {
  const d: Prefs = { hidden: ['structure'], animate: true, labels: false, legend: window.innerWidth >= 768 }
  try {
    return { ...d, ...JSON.parse(localStorage.getItem(PREFS) || '{}') }
  } catch {
    return d
  }
}

// Shared with the node components without rebuilding the nodes.
const Ctx = createContext<{ selected: string | null; near: Set<string> | null; canWrite: boolean; onNote: (id: string, text: string | null) => void; t: TFunc }>({
  selected: null,
  near: null,
  canWrite: false,
  onNote: () => {},
  t: (k) => k,
})

export const dash: Record<EdgeClass, string | undefined> = { traffic: undefined, network: '6 4', access: '2 4', event: '8 3 2 3', config: '1 4', structure: '1 3' }

// color is the frame (AWS's official colour); text is the title, darkened or lightened to stay readable
const groupStyle: Record<GroupType, { color: string; text: string; fill: string; dashed?: boolean }> = {
  region: { color: '#00a4a6', text: 'var(--group-region)', fill: 'transparent', dashed: true },
  vpc: { color: '#8c4fff', text: 'var(--group-vpc)', fill: 'transparent' },
  'subnet-public': { color: '#7aa116', text: 'var(--group-subnet-public)', fill: 'rgb(122 161 22 / 0.07)' },
  'subnet-private': { color: '#00a4a6', text: 'var(--group-region)', fill: 'rgb(0 164 166 / 0.07)' },
  edge: { color: 'var(--outline)', text: 'var(--on-surface-variant)', fill: 'transparent' },
  global: { color: 'var(--outline)', text: 'var(--on-surface-variant)', fill: 'transparent' },
  external: { color: 'var(--outline)', text: 'var(--on-surface-variant)', fill: 'transparent', dashed: true },
  account: { color: '#e7157b', text: 'var(--group-account)', fill: 'transparent', dashed: true },
}

export function groupLabel(t: TFunc, g: VGroup): string {
  switch (g.type) {
    case 'external':
      return t('explorer.group.external')
    case 'edge':
      return t('explorer.group.edge')
    case 'global':
      return t('explorer.group.global')
    case 'account':
      return t('explorer.group.account', { id: g.name })
    case 'subnet-public':
      return t('explorer.group.public')
    case 'subnet-private':
      return t('explorer.group.private')
  }
  return g.name
}

function buildNodes(view: View, p: Placement, saved: SavedLayout): AnyNode[] {
  const byId = new Map(view.groups.map((g) => [g.id, g]))
  const depth = (g: VGroup) => {
    let d = 0
    for (let cur = g.parent; cur && byId.has(cur) && d < 8; cur = byId.get(cur)!.parent) d++
    return d
  }
  const pos = saved.v === LAYOUT_VERSION ? saved.positions || {} : {}
  const out: AnyNode[] = []
  for (const g of [...view.groups].sort((a, b) => depth(a) - depth(b))) {
    const b = p.boxes[g.id]
    if (!b) continue
    const s = pos[g.id]
    out.push({
      id: g.id,
      type: 'awsGroup',
      position: { x: s?.x ?? b.x, y: s?.y ?? b.y },
      width: s?.w ?? b.w,
      height: s?.h ?? b.h,
      parentId: g.parent && byId.has(g.parent) ? g.parent : undefined,
      data: { group: g },
      dragHandle: '.aa-group-handle',
      // a drag on the body of a container pans the diagram; only its title moves it
      style: { pointerEvents: 'none' },
      selectable: false,
      focusable: false,
    })
  }
  for (const n of view.nodes) {
    const b = p.boxes[n.id]
    if (!b) continue
    const s = pos[n.id]
    out.push({
      id: n.id,
      type: 'resource',
      position: { x: s?.x ?? b.x, y: s?.y ?? b.y },
      parentId: n.parent && byId.has(n.parent) ? n.parent : undefined,
      data: { node: n },
    })
  }
  for (const note of saved.notes || []) out.push(noteNode(note))
  return out
}

/** The containers of moved blocks hug their content again, growing or shrinking, inner ones first. */
function fitGroups(ns: AnyNode[], moved: string[]): AnyNode[] {
  const byId = new Map(ns.map((n) => [n.id, n]))
  const ancestors = (id: string) => {
    const out: string[] = []
    for (let p = byId.get(id)?.parentId; p && out.length < 8; p = byId.get(p)?.parentId) out.push(p)
    return out
  }
  const groups = [...new Set(moved.flatMap(ancestors))].sort((a, b) => ancestors(b).length - ancestors(a).length)
  if (!groups.length) return ns
  const kids = new Map<string, string[]>()
  for (const n of ns) if (n.parentId) kids.set(n.parentId, [...(kids.get(n.parentId) || []), n.id])
  for (const g of groups) {
    const box = byId.get(g)
    const list = kids.get(g) || []
    if (!box || !list.length) continue
    let x0 = Infinity
    let y0 = Infinity
    let x1 = -Infinity
    let y1 = -Infinity
    for (const id of list) {
      const k = byId.get(id)!
      const small = k.type === 'resource' && isSmall((k as ResourceNode).data.node.type)
      x0 = Math.min(x0, k.position.x)
      y0 = Math.min(y0, k.position.y)
      x1 = Math.max(x1, k.position.x + (k.width ?? k.measured?.width ?? (small ? SMALL_W : NODE_W)))
      y1 = Math.max(y1, k.position.y + (k.height ?? k.measured?.height ?? (small ? SMALL_H : NODE_H)))
    }
    const dx = x0 - GROUP_PAD
    const dy = y0 - GROUP_TOP
    const width = x1 - x0 + 2 * GROUP_PAD
    const height = y1 - y0 + GROUP_TOP + GROUP_PAD
    if (Math.abs(dx) < 0.5 && Math.abs(dy) < 0.5 && Math.abs(width - (box.width ?? 0)) < 0.5 && Math.abs(height - (box.height ?? 0)) < 0.5) continue
    byId.set(g, { ...box, position: { x: box.position.x + dx, y: box.position.y + dy }, width, height } as AnyNode)
    // the blocks keep their place on screen while the container moves its corner
    for (const id of list) {
      const k = byId.get(id)!
      byId.set(id, { ...k, position: { x: k.position.x - dx, y: k.position.y - dy } } as AnyNode)
    }
  }
  return ns.map((n) => byId.get(n.id)!)
}

function noteNode(n: Note): NoteNode {
  return { id: n.id, type: 'note', position: { x: n.x, y: n.y }, width: n.w, height: n.h, data: { text: n.text }, zIndex: 20 }
}

function round(v: number) {
  return Math.round(v * 10) / 10
}

export function Diagram(props: Props) {
  return (
    <ReactFlowProvider>
      <Canvas {...props} />
    </ReactFlowProvider>
  )
}

function Canvas({ view, placement, saved, selected: wanted, onSelect, canWrite, onSave, onDirty, ref }: Props) {
  const { t } = useI18n()
  const { dark } = useTheme()
  const rf = useReactFlow<AnyNode, FlowEdge>()
  const [prefs, setPrefsState] = useState(loadPrefs)
  // the parent remounts the diagram for every view: the first build is the only one
  const initial = useMemo(() => buildNodes(view, placement, saved), []) // eslint-disable-line react-hooks/exhaustive-deps
  const [nodes, setNodes] = useNodesState<AnyNode>(initial)
  const onNodesChange = useCallback(
    (changes: NodeChange<AnyNode>[]) => {
      const moved = changes.flatMap((c) => (c.type === 'position' ? [c.id] : []))
      setNodes((ns) => fitGroups(applyNodeChanges(changes, ns), moved))
    },
    [setNodes],
  )
  const [dirty, setDirty] = useState(false)
  const [saving, setSaving] = useState(false)
  const [all, setAll] = useState(false)
  // large diagrams: an animated edge repaints the whole diagram at every frame, so only the path
  // of the selected block moves unless animation is asked for this view
  const big = view.edges.length > 150 || view.nodes.length > 200
  const [animateHere, setAnimateHere] = useState<boolean | null>(null)
  const animate = animateHere ?? (prefs.animate && !big)
  const wrapper = useRef<HTMLDivElement>(null)
  const selected = wanted && view.nodes.some((n) => n.id === wanted) ? wanted : null

  useEffect(() => {
    onDirty?.(dirty)
  }, [dirty, onDirty])

  // a resource given in the link: show it once the first frame is drawn
  useEffect(() => {
    if (!selected) return
    const timer = window.setTimeout(() => rf.fitView({ nodes: [{ id: selected }], duration: 0, maxZoom: 1, minZoom: 0.5, padding: 0.6 }), 120)
    return () => window.clearTimeout(timer)
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const setPrefs = (p: Partial<Prefs>) =>
    setPrefsState((cur) => {
      const next = { ...cur, ...p }
      localStorage.setItem(PREFS, JSON.stringify(next))
      return next
    })

  useImperativeHandle(ref, () => ({
    focus: (id: string) => {
      onSelect(id)
      rf.fitView({ nodes: [{ id }], duration: 450, maxZoom: 1.1, minZoom: 0.5, padding: 0.5 })
    },
    capture: async () => {
      // every element must be in the DOM, and the picture is for documents: light theme
      setAll(true)
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)))
      const root = document.documentElement
      const dark = root.classList.contains('dark')
      root.classList.remove('dark')
      try {
        const nodes = rf.getNodes()
        // the instance method resolves nested boxes to absolute positions
        const b = rf.getNodesBounds(nodes)
        const pad = 32
        const scale = Math.min(2, 6000 / Math.max(b.width + pad * 2, 1), 6000 / Math.max(b.height + pad * 2, 1))
        const width = Math.round((b.width + pad * 2) * scale)
        const height = Math.round((b.height + pad * 2) * scale)
        const el = wrapper.current?.querySelector<HTMLElement>('.react-flow__viewport')
        if (!el) throw new Error('no diagram')
        return await toPng(el, {
          backgroundColor: '#ffffff',
          width,
          height,
          pixelRatio: 1,
          style: { width: width + 'px', height: height + 'px', transform: `translate(${(pad - b.x) * scale}px, ${(pad - b.y) * scale}px) scale(${scale})` },
        })
      } finally {
        if (dark) root.classList.add('dark')
        setAll(false)
      }
    },
    drawio: (title: string) => {
      const items: DrawNode[] = rf.getNodes().map((n) => {
        const base = { id: n.id, parent: n.parentId, x: n.position.x, y: n.position.y, w: n.width ?? n.measured?.width ?? NODE_W, h: n.height ?? n.measured?.height ?? NODE_H }
        if (n.type === 'awsGroup') return { ...base, kind: 'group', group: (n as GroupNode).data.group, groupLabel: groupLabel(t, (n as GroupNode).data.group) }
        if (n.type === 'note') return { ...base, kind: 'note', text: (n as NoteNode).data.text }
        return { ...base, kind: 'resource', node: (n as ResourceNode).data.node }
      })
      return toDrawio(title, items, view.edges.filter((e) => !prefs.hidden.includes(e.class)), typeName)
    },
  }))

  const counts = useMemo(() => {
    const c: Partial<Record<EdgeClass, number>> = {}
    for (const e of view.edges) c[e.class] = (c[e.class] || 0) + 1
    return c
  }, [view])

  // the whole path of the selected block: upstream to the entry points and the Internet, and
  // downstream to what it serves, along traffic and events; one step of the other links
  const path = useMemo(() => {
    if (!selected) return null
    const outs = new Map<string, VEdge[]>()
    const ins = new Map<string, VEdge[]>()
    for (const e of view.edges) {
      if (prefs.hidden.includes(e.class) || e.source === e.target) continue
      outs.set(e.source, [...(outs.get(e.source) || []), e])
      ins.set(e.target, [...(ins.get(e.target) || []), e])
    }
    const flowing = (e: VEdge) => e.class === 'traffic' || e.class === 'event'
    // an edge into a container (Internet -> entry points) reaches every block inside it
    const parents = new Map<string, string[]>()
    const groupParent = new Map(view.groups.map((g) => [g.id, g.parent]))
    for (const n of view.nodes) {
      const chain: string[] = []
      for (let p = n.parent; p && chain.length < 6; p = groupParent.get(p)) chain.push(p)
      parents.set(n.id, chain)
    }
    const nodes = new Set([selected])
    const edges = new Set<string>()
    const walk = (next: (id: string) => VEdge[], end: (e: VEdge) => string, allAt: (id: string) => boolean) => {
      const todo = [selected]
      const seen = new Set(todo)
      while (todo.length) {
        const cur = todo.pop()!
        for (const e of next(cur)) {
          if (!flowing(e) && !allAt(cur)) continue
          edges.add(e.id)
          nodes.add(end(e))
          if (flowing(e) && !seen.has(end(e))) {
            seen.add(end(e))
            todo.push(end(e))
          }
        }
      }
    }
    walk((id) => outs.get(id) || [], (e) => e.target, () => true)
    walk((id) => [...(ins.get(id) || []), ...(parents.get(id) || []).flatMap((p) => ins.get(p) || [])], (e) => e.source, (id) => id === selected)
    return { nodes, edges }
  }, [selected, view, prefs.hidden])
  const near = path?.nodes ?? null

  const edges = useMemo<FlowEdge[]>(
    () =>
      view.edges
        .filter((e) => !prefs.hidden.includes(e.class) && e.source !== e.target)
        .map((e) => {
          const hot = !!path?.edges.has(e.id)
          // concrete colours: image exports cannot resolve CSS variables inside SVG
          const color = edgePalette[dark && !all ? 'dark' : 'light'][e.class]
          return {
            id: e.id,
            source: e.source,
            target: e.target,
            type: 'flow',
            selectable: false,
            focusable: false,
            zIndex: hot ? 8 : 4,
            markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
            data: {
              e,
              color,
              route: placement.routes[e.id],
              srcAbs: placement.abs[e.source],
              tgtAbs: placement.abs[e.target],
              dim: !!selected && !hot,
              hot,
              // ports always tell something: open to the Internet, allowed between services
              label: prefs.labels || hot || ((e.class === 'network' || e.kind === 'entry') && !!e.label),
              animate: !all && (animate || (hot && big && prefs.animate && animateHere !== false)),
            },
          }
        }),
    [view, placement, prefs, selected, path, dark, all, animate, animateHere, big],
  )

  const onNote = useCallback(
    (id: string, text: string | null) => {
      setNodes((ns) => (text === null ? ns.filter((n) => n.id !== id) : ns.map((n) => (n.id === id ? ({ ...n, data: { text } } as NoteNode) : n))))
      setDirty(true)
    },
    [setNodes],
  )

  const addNote = () => {
    const { x, y, zoom } = rf.getViewport()
    const el = document.querySelector('.react-flow')
    const w = el?.clientWidth || 800
    const h = el?.clientHeight || 600
    const id = 'note-' + Math.random().toString(36).slice(2, 10)
    setNodes((ns) => [...ns, noteNode({ id, x: (w / 2 - x) / zoom - 110, y: (h / 2 - y) / zoom - 50, w: 220, h: 110, text: '' })])
    setDirty(true)
  }

  const reset = () => {
    const notes = rf.getNodes().filter((n) => n.type === 'note')
    setNodes([...buildNodes(view, placement, {}), ...(notes as AnyNode[])])
    setDirty(true)
    window.setTimeout(() => rf.fitView({ padding: 0.08, duration: 300 }), 50)
  }

  const save = async () => {
    const positions: NonNullable<SavedLayout['positions']> = {}
    const notes: Note[] = []
    for (const n of rf.getNodes()) {
      if (n.type === 'note') {
        notes.push({ id: n.id, x: round(n.position.x), y: round(n.position.y), w: round(n.width ?? n.measured?.width ?? 220), h: round(n.height ?? n.measured?.height ?? 110), text: (n as NoteNode).data.text.slice(0, 4000) })
        continue
      }
      const b = placement.boxes[n.id]
      if (!b) continue
      const moved = Math.abs(n.position.x - b.x) > 1 || Math.abs(n.position.y - b.y) > 1
      const w = n.width ?? b.w
      const h = n.height ?? b.h
      const resized = n.type === 'awsGroup' && (Math.abs(w - b.w) > 1 || Math.abs(h - b.h) > 1)
      if (moved || resized) positions[n.id] = { x: round(n.position.x), y: round(n.position.y), ...(resized ? { w: round(w), h: round(h) } : {}) }
    }
    setSaving(true)
    const ok = await onSave({ v: LAYOUT_VERSION, positions, notes })
    setSaving(false)
    if (ok) setDirty(false)
  }

  const ctx = useMemo(() => ({ selected, near, canWrite, onNote, t }), [selected, near, canWrite, onNote, t])

  return (
    <Ctx.Provider value={ctx}>
      <div ref={wrapper} className="h-full w-full">
      <ReactFlow
        dir="ltr"
        nodes={nodes}
        edges={edges}
        onNodesChange={onNodesChange}
        nodeTypes={nodeTypes}
        edgeTypes={edgeTypes}
        onNodeClick={(_, n) => {
          if (n.type === 'resource') onSelect(n.id)
        }}
        onPaneClick={() => onSelect(null)}
        onNodeDragStop={() => setDirty(true)}
        // animations wait while the view moves: the browser only has to move the picture
        onMoveStart={() => wrapper.current?.classList.add('aa-moving')}
        onMove={(_, vp) => {
          wrapper.current?.style.setProperty('--zoom', String(vp.zoom))
          wrapper.current?.toggleAttribute('data-far', vp.zoom < 0.35)
        }}
        onMoveEnd={() => wrapper.current?.classList.remove('aa-moving')}
        snapToGrid
        snapGrid={[8, 8]}
        fitView
        fitViewOptions={{ padding: 0.08 }}
        minZoom={0.04}
        maxZoom={2.5}
        colorMode={dark ? 'dark' : 'light'}
        nodesConnectable={false}
        edgesFocusable={false}
        edgesReconnectable={false}
        deleteKeyCode={null}
        onlyRenderVisibleElements={!all && nodes.length > 1500}
        attributionPosition="bottom-center"
      >
        <Background variant={BackgroundVariant.Lines} gap={32} lineWidth={1} />
        <Controls position="bottom-left" showInteractive={false}>
          <ControlButton onClick={addNote} title={t('explorer.addNote')} aria-label={t('explorer.addNote')}>
            <StickyNote />
          </ControlButton>
          <ControlButton onClick={reset} title={t('explorer.relayout')} aria-label={t('explorer.relayout')}>
            <RotateCcw />
          </ControlButton>
        </Controls>
        <MiniMap
          position="bottom-right"
          pannable
          zoomable
          className="hidden! md:block!"
          nodeColor={(n) => (n.type === 'resource' ? `var(--cat-${(n as ResourceNode).data.node.category})` : n.type === 'note' ? '#f5d76e' : 'transparent')}
          nodeStrokeColor={(n) => (n.type === 'awsGroup' ? groupStyle[(n as GroupNode).data.group.type].color : 'transparent')}
          nodeStrokeWidth={3}
        />
        <Panel position="top-left">
          <Legend
            counts={counts}
            prefs={prefs}
            setPrefs={setPrefs}
            animate={animate}
            limited={big && animateHere === null && prefs.animate}
            onAnimate={() => (big ? setAnimateHere(!animate) : setPrefs({ animate: !prefs.animate }))}
          />
        </Panel>
        {(dirty || view.truncated) && (
          <Panel position="top-right" className="flex max-w-sm flex-col items-end gap-2">
            {view.truncated && (
              <div className="rounded-lg bg-warning-c px-4 py-2 text-xs text-on-warning-c shadow-e1">{t('explorer.truncated', { shown: view.nodes.length, total: view.total })}</div>
            )}
            {dirty &&
              (canWrite ? (
                <div className="flex items-center gap-2 rounded-lg bg-surface py-1 ps-4 pe-1 text-sm shadow-e1 ring-1 ring-line/60">
                  <span className="text-muted">{t('explorer.unsaved')}</span>
                  <Button size="sm" icon={<Save size={16} />} loading={saving} onClick={save}>
                    {t('explorer.save')}
                  </Button>
                </div>
              ) : (
                <div className="rounded-lg bg-surface px-4 py-2 text-xs text-muted shadow-e1 ring-1 ring-line/60">{t('explorer.readOnly')}</div>
              ))}
          </Panel>
        )}
      </ReactFlow>
      </div>
    </Ctx.Provider>
  )
}

function Legend({
  counts,
  prefs,
  setPrefs,
  animate,
  limited,
  onAnimate,
}: {
  counts: Partial<Record<EdgeClass, number>>
  prefs: Prefs
  setPrefs: (p: Partial<Prefs>) => void
  animate: boolean
  limited: boolean
  onAnimate: () => void
}) {
  const { t } = useI18n()
  const toggle = (c: EdgeClass) => setPrefs({ hidden: prefs.hidden.includes(c) ? prefs.hidden.filter((x) => x !== c) : [...prefs.hidden, c] })
  return (
    <div className="w-64 rounded-lg bg-surface p-1.5 text-xs shadow-e1 ring-1 ring-line/60">
      <button
        type="button"
        onClick={() => setPrefs({ legend: !prefs.legend })}
        aria-expanded={prefs.legend}
        className="flex w-full items-center justify-between rounded-md px-2.5 py-1.5 text-start font-medium hover:bg-fg/5"
      >
        {t('explorer.legend')}
        <ChevronDown size={16} className={cx('text-muted transition-transform', !prefs.legend && '-rotate-90')} />
      </button>
      {prefs.legend && (
        <div className="mt-0.5 flex flex-col">
          {EDGE_CLASSES.filter((c) => counts[c]).map((c) => (
            <label key={c} className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1 hover:bg-fg/5">
              <input type="checkbox" checked={!prefs.hidden.includes(c)} onChange={() => toggle(c)} className="size-3.5 accent-[var(--primary)]" />
              <svg width="26" height="8" aria-hidden className="shrink-0">
                <line x1="1" y1="4" x2="25" y2="4" style={{ stroke: `var(--edge-${c})`, strokeWidth: 2.2, strokeDasharray: dash[c], strokeLinecap: 'round' }} />
              </svg>
              <span className="min-w-0 flex-1 break-words">{t(('explorer.edge.' + c) as 'explorer.edge.traffic')}</span>
              <span className="text-muted tabular-nums">{counts[c]}</span>
            </label>
          ))}
          <div className="mx-2 my-1 border-t border-line/60" />
          <label className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1 hover:bg-fg/5">
            <input type="checkbox" checked={animate} onChange={onAnimate} className="size-3.5 accent-[var(--primary)]" />
            {t('explorer.animate')}
          </label>
          {limited && <p className="px-2.5 pb-1 text-[11px] leading-snug text-muted">{t('explorer.animateBig')}</p>}
          <label className="flex cursor-pointer items-center gap-2 rounded-lg px-2.5 py-1 hover:bg-fg/5">
            <input type="checkbox" checked={prefs.labels} onChange={() => setPrefs({ labels: !prefs.labels })} className="size-3.5 accent-[var(--primary)]" />
            {t('explorer.labels')}
          </label>
        </div>
      )}
    </div>
  )
}

const handleClass = 'size-1! min-h-0! min-w-0! border-0! bg-transparent!'

const Resource = memo(function Resource({ id, data }: NodeProps<ResourceNode>) {
  const { selected, near, t } = useContext(Ctx)
  const n = data.node
  const small = isSmall(n.type)
  const findings = (n.findings?.high || 0) + (n.findings?.medium || 0)
  const badgeTone: Record<string, string> = {
    public: 'bg-warning-c text-on-warning-c',
    waf: 'bg-success-c text-on-success-c',
    unhealthy: 'bg-error-c text-on-error-c',
    'multi-az': 'bg-secondary-c text-on-secondary-c',
  }
  return (
    <div
      className={cx(
        'relative flex items-center rounded-md border bg-surface shadow-e1 transition-[opacity,box-shadow] duration-150',
        small ? 'h-11 w-[196px] gap-2 px-2' : 'h-16 w-[232px] gap-2.5 px-2.5',
        selected === id ? 'border-primary ring-2 ring-primary/50' : 'border-line',
        n.stub && 'border-dashed',
        near && !near.has(id) && 'opacity-30',
      )}
      title={n.stub ? t('explorer.stub') : undefined}
    >
      <Handle type="target" position={Position.Left} isConnectable={false} className={handleClass} />
      <TypeIcon type={n.type} sub={n.sub} size={small ? 26 : 36} />
      <div className="min-w-0 flex-1">
        <div className={cx('truncate leading-tight font-medium', small ? 'text-[12px]' : 'text-[13px]')} dir="auto">
          {n.name}
        </div>
        <div className="mt-0.5 truncate text-[11px] leading-tight text-muted">{[typeName(n.type), n.sub].filter(Boolean).join(' · ')}</div>
        {!small && (n.badges?.length || n.env) && (
          <div className="mt-1 flex gap-1 overflow-hidden">
            {n.env && <span className="rounded bg-surface-2 px-1 text-[10px] leading-4 text-muted">{n.env}</span>}
            {n.badges?.map((b) => (
              <span key={b} className={cx('rounded px-1 text-[10px] leading-4 whitespace-nowrap', badgeTone[b] || 'bg-surface-2 text-muted')}>
                {t(('explorer.badge.' + b) as 'explorer.badge.public')}
              </span>
            ))}
          </div>
        )}
      </div>
      {findings > 0 && (
        <span
          className={cx('absolute -end-2 -top-2 min-w-5 rounded-full px-1.5 text-center text-[11px] leading-5 font-medium', n.findings?.high ? 'bg-error text-surface' : 'bg-warning text-surface')}
          title={t('explorer.findingsCount', { n: findings })}
        >
          {findings}
        </span>
      )}
      <Handle type="source" position={Position.Right} isConnectable={false} className={handleClass} />
    </div>
  )
})

const Group = memo(function Group({ data }: NodeProps<GroupNode>) {
  const { t } = useContext(Ctx)
  const g = data.group
  const s = groupStyle[g.type] || groupStyle.global
  return (
    <div className="h-full w-full rounded-sm" style={{ border: `1.5px ${s.dashed ? 'dashed' : 'solid'} ${s.color}`, background: s.fill }}>
      <Handle type="target" position={Position.Left} isConnectable={false} className={handleClass} />
      <div className="aa-group-handle pointer-events-auto flex max-w-full cursor-grab items-center gap-2 pe-3 active:cursor-grabbing">
        {groupIcons[g.type] && <img src={groupIcons[g.type]} alt="" draggable={false} className="size-7 shrink-0" />}
        <span className="truncate text-[13px] font-medium" style={{ color: s.text }} dir="auto">
          {groupLabel(t, g)}
        </span>
        {g.sub && <span className="shrink-0 font-mono text-[11px] text-muted">{g.sub}</span>}
      </div>
    </div>
  )
})

const NoteBox = memo(function NoteBox({ id, data, selected }: NodeProps<NoteNode>) {
  const { onNote, t } = useContext(Ctx)
  const [editing, setEditing] = useState(!data.text)
  return (
    <div className="group relative h-full w-full rounded-lg bg-[#fff4c2] p-2.5 text-[13px] text-[#3d3500] shadow-e1 ring-1 ring-[#e8d77a]" onDoubleClick={() => setEditing(true)}>
      <NodeResizer isVisible={selected} minWidth={140} minHeight={56} color="#c9a400" />
      {editing ? (
        <textarea
          autoFocus
          defaultValue={data.text}
          placeholder={t('explorer.notePlaceholder')}
          maxLength={4000}
          className="nodrag nowheel h-full w-full resize-none bg-transparent outline-none placeholder:text-[#8a7a30]"
          onBlur={(e) => {
            setEditing(false)
            if (e.target.value !== data.text) onNote(id, e.target.value)
          }}
        />
      ) : (
        <div className="nowheel h-full overflow-auto break-words whitespace-pre-wrap" dir="auto">
          {data.text}
        </div>
      )}
      <button
        type="button"
        onClick={() => onNote(id, null)}
        className="nodrag absolute -end-2 -top-2 hidden size-6 items-center justify-center rounded-full bg-surface text-muted shadow-e1 ring-1 ring-line group-hover:flex"
        aria-label={t('explorer.deleteNote')}
        title={t('explorer.deleteNote')}
      >
        <X size={14} />
      </button>
    </div>
  )
})

function near(a: XY | undefined, b: XY | undefined) {
  return !!a && !!b && Math.abs(a.x - b.x) < 0.5 && Math.abs(a.y - b.y) < 0.5
}

const Flow = memo(function Flow({ id, source, target, sourceX, sourceY, targetX, targetY, data, markerEnd }: EdgeProps<FlowEdge>) {
  const s = useInternalNode(source)
  const tn = useInternalNode(target)
  const { t } = useContext(Ctx)
  if (!data) return null
  const fresh = data.route && near(s?.internals.positionAbsolute, data.srcAbs) && near(tn?.internals.positionAbsolute, data.tgtAbs)
  let path: string
  let lx: number
  let ly: number
  if (fresh && data.route) {
    path = roundedPath(data.route)
    ;({ x: lx, y: ly } = labelPoint(data.route))
  } else {
    ;[path, lx, ly] = getSmoothStepPath({ sourceX, sourceY, sourcePosition: Position.Right, targetX, targetY, targetPosition: Position.Left, borderRadius: 10, offset: 22 })
  }
  const e = data.e
  const base = e.class === 'traffic' ? Math.min(1.6 + Math.log2(e.count + 1) * 0.6, 3.4) : 1.3
  const width = base + (data.hot ? 0.8 : 0)
  const opacity = data.dim ? 0.12 : e.class === 'traffic' || data.hot ? 1 : 0.7
  return (
    <>
      <BaseEdge
        id={id}
        path={path}
        markerEnd={markerEnd}
        interactionWidth={12}
        className={cx('aa-edge', data.animate && e.class === 'traffic' && 'aa-flow')}
        style={{ stroke: data.color, strokeWidth: width, strokeDasharray: e.class === 'traffic' ? undefined : dash[e.class], opacity }}
      />
      {data.label && (e.label || e.via?.length) && !data.dim && (
        <EdgeLabelRenderer>
          <div
            className="nodrag nopan pointer-events-none absolute max-w-56 truncate rounded-md bg-surface px-1.5 py-0.5 text-[10px] font-medium text-fg ring-1 ring-outline/40"
            data-renderlint-ignore="text-overlap fragile-layout contrast"
            data-renderlint-reason="a link label sits on its line in a free-form diagram and may touch a zone title"
            style={{ transform: `translate(-50%, -50%) translate(${lx}px, ${ly}px)` }}
            dir="ltr"
          >
            {e.class === 'network' || e.kind === 'entry' ? shortPorts(e.label || '') || t('explorer.via', { n: e.via?.length || 0 }) : e.label || t('explorer.via', { n: e.via?.length || 0 })}
          </div>
        </EdgeLabelRenderer>
      )}
    </>
  )
})

/** "tcp/443 | tcp/80 | udp/53" -> "443, 80, udp/53" (at most three ports). */
function shortPorts(label: string): string {
  const ports = [...new Set(label.split(/\s*[|,]\s*/).filter(Boolean).map((p) => p.replace(/^tcp\//, '')))]
  return ports.slice(0, 3).join(', ') + (ports.length > 3 ? ` +${ports.length - 3}` : '')
}

const nodeTypes = { resource: Resource, awsGroup: Group, note: NoteBox }
const edgeTypes = { flow: Flow }

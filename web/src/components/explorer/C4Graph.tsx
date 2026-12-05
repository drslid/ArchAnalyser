import '@xyflow/react/dist/style.css'
import { createContext, memo, useContext, useMemo } from 'react'
import { Background, BackgroundVariant, Controls, Handle, MarkerType, Position, ReactFlow, type Edge, type Node, type NodeProps } from '@xyflow/react'
import type { C4Element, C4Model } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { useTheme } from '../../lib/session'
import { cx } from '../ui'
import { ElementFacts, ElementIcon, elementName, elementTech, relationText } from './c4text'

const W = 224
const H = 104
const GAP_X = 104
const GAP_Y = 16

type C4NodeData = { el: C4Element }
type C4FlowNode = Node<C4NodeData, 'c4'>

interface Ctx {
  selected: string | null
  onSelect: (id: string) => void
}
const SelectionContext = createContext<Ctx>({ selected: null, onSelect: () => {} })

/** Column of an element: people and entry points, then compute, then data and messaging, then what is outside. */
function column(el: C4Element, level: number): number {
  if (el.kind === 'person') return 0
  if (level === 1) return el.kind === 'system' ? 1 : 2
  switch (el.role) {
    case 'entry':
      return 1
    case 'compute':
      return 2
    case 'data':
    case 'messaging':
    case 'identity':
      return 3
  }
  return 4
}

/** Deterministic columnar layout: the elements keep the order of the model, each column is centred on the tallest one. */
export function layoutC4(model: C4Model): Map<string, { x: number; y: number }> {
  const cols = new Map<number, C4Element[]>()
  for (const el of model.elements) {
    const c = column(el, model.level)
    cols.set(c, [...(cols.get(c) || []), el])
  }
  const order = [...cols.keys()].sort((a, b) => a - b)
  const tallest = Math.max(0, ...[...cols.values()].map((l) => l.length))
  const height = tallest * H + Math.max(0, tallest - 1) * GAP_Y
  const out = new Map<string, { x: number; y: number }>()
  order.forEach((c, i) => {
    const list = cols.get(c)!
    const colHeight = list.length * H + (list.length - 1) * GAP_Y
    list.forEach((el, j) => out.set(el.id, { x: i * (W + GAP_X), y: (height - colHeight) / 2 + j * (H + GAP_Y) }))
  })
  return out
}

const C4Box = memo(function C4Box({ data }: NodeProps<C4FlowNode>) {
  const { t } = useI18n()
  const { selected, onSelect } = useContext(SelectionContext)
  const el = data.el
  const active = selected === el.id
  return (
    <>
      <Handle type="target" position={Position.Left} isConnectable={false} className="!size-1 !min-h-0 !min-w-0 !border-0 !bg-transparent" />
      <button
        type="button"
        onClick={() => onSelect(el.id)}
        aria-pressed={active}
        style={{ width: W, height: H }}
        className={cx(
          'nodrag nopan pointer-events-auto flex flex-col gap-1 overflow-hidden rounded-xl border bg-surface p-3 text-start',
          el.kind === 'external' || el.kind === 'service' ? 'border-dashed border-outline' : 'border-line',
          active && 'border-primary ring-2 ring-primary',
        )}
      >
        <span className="flex items-start gap-2">
          <ElementIcon el={el} />
          <span className="min-w-0 flex-1 text-sm leading-5 font-medium [overflow-wrap:anywhere]" dir="auto" title={elementName(el, t)}>
            <span className="line-clamp-2">{elementName(el, t)}</span>
          </span>
          {el.kind === 'container' && el.count > 1 && <span className="shrink-0 rounded-md bg-surface-2 px-1.5 text-xs leading-5 text-muted tabular-nums">×{el.count}</span>}
        </span>
        <span className="truncate text-xs text-muted" dir="auto">
          {elementTech(el, t)}
        </span>
        <span className="line-clamp-1 text-xs leading-4 text-muted" dir="auto">
          <ElementFacts el={el} />
        </span>
      </button>
      <Handle type="source" position={Position.Right} isConnectable={false} className="!size-1 !min-h-0 !min-w-0 !border-0 !bg-transparent" />
    </>
  )
})

const nodeTypes = { c4: C4Box }

/** The C4 elements and their relations, drawn in columns; click an element to select it. */
export function C4Graph({ model, selected, onSelect }: { model: C4Model; selected: string | null; onSelect: (id: string) => void }) {
  const { t } = useI18n()
  const { dark } = useTheme()
  const pos = useMemo(() => layoutC4(model), [model])
  const nodes = useMemo<C4FlowNode[]>(
    () => model.elements.map((el) => ({ id: el.id, type: 'c4', position: pos.get(el.id) || { x: 0, y: 0 }, data: { el }, draggable: false, selectable: false, width: W, height: H })),
    [model, pos],
  )
  const edges = useMemo<Edge[]>(() => {
    const ink = dark ? '#9aa0a6' : '#80868b'
    const hot = dark ? '#8ab4f8' : '#1967d2'
    const byPair = new Map<string, typeof model.relations>()
    for (const r of model.relations) byPair.set(r.from + '\n' + r.to, [...(byPair.get(r.from + '\n' + r.to) || []), r])
    return [...byPair.values()].map((list) => {
      const { from, to } = list[0]
      const isHot = selected !== null && (from === selected || to === selected)
      const color = isHot ? hot : ink
      return {
        id: from + '→' + to,
        source: from,
        target: to,
        type: 'smoothstep',
        label: list.map((r) => relationText(r, t)).join(' · '),
        labelStyle: { fontSize: 11, fill: dark ? '#e8eaed' : '#202124' },
        labelBgStyle: { fill: dark ? '#292a2d' : '#ffffff', stroke: dark ? '#4a4e51' : '#dadce0' },
        labelBgPadding: [6, 3] as [number, number],
        labelBgBorderRadius: 6,
        markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
        style: { stroke: color, strokeWidth: isHot ? 2 : 1.4, opacity: selected !== null && !isHot ? 0.3 : 1 },
        zIndex: isHot ? 1 : 0,
        focusable: false,
      }
    })
  }, [model, selected, dark, t])

  const ctx = useMemo(() => ({ selected, onSelect }), [selected, onSelect])
  return (
    <SelectionContext.Provider value={ctx}>
      <ReactFlow
        dir="ltr"
        aria-label={t('arch.c4.diagramLabel')}
        nodes={nodes}
        edges={edges}
        nodeTypes={nodeTypes}
        nodesDraggable={false}
        nodesConnectable={false}
        elementsSelectable={false}
        edgesFocusable={false}
        fitView
        fitViewOptions={{ padding: 0.08, minZoom: 0.45 }}
        minZoom={0.2}
        maxZoom={1.6}
        colorMode={dark ? 'dark' : 'light'}
        attributionPosition="bottom-center"
      >
        <Background variant={BackgroundVariant.Dots} gap={24} />
        <Controls position="bottom-left" showInteractive={false} />
      </ReactFlow>
    </SelectionContext.Provider>
  )
}

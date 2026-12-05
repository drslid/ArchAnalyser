import '@xyflow/react/dist/style.css'
import { memo, useMemo } from 'react'
import {
  Background,
  BackgroundVariant,
  BaseEdge,
  Controls,
  EdgeLabelRenderer,
  Handle,
  MarkerType,
  Position,
  ReactFlow,
  type Edge,
  type EdgeProps,
  type Node,
  type NodeProps,
} from '@xyflow/react'
import { accountTitle, CARD_H, CARD_W, circleLayout, leaveCard, type AccountLink, type AccountNode } from '../lib/accounts'
import { useFormat, useI18n } from '../lib/i18n'
import { useTheme } from '../lib/session'
import { Badge, cx } from './ui'
import { FindingBadges } from './project'

type CardNode = Node<{ account: AccountNode; selected: boolean; dim: boolean }, 'account'>
type LinkEdge = Edge<{ link: AccountLink; from: { x: number; y: number }; to: { x: number; y: number }; hot: boolean; dim: boolean; color: string }, 'link'>

const palette = {
  light: { line: '#80868b', hot: '#1967d2' },
  dark: { line: '#9aa0a6', hot: '#8ab4f8' },
}

const AccountCard = memo(function AccountCard({ data }: NodeProps<CardNode>) {
  const { t } = useI18n()
  const f = useFormat()
  const a = data.account
  return (
    <div
      className={cx(
        'overflow-hidden rounded-xl border px-3 py-2.5 text-start transition-opacity',
        data.selected ? 'border-2 border-primary bg-primary-c' : a.inSpace ? 'border-line bg-surface' : 'border-dashed border-outline bg-surface-1',
        data.dim && 'opacity-45',
      )}
      style={{ width: CARD_W, height: CARD_H }}
    >
      <Handle type="target" position={Position.Top} isConnectable={false} className="!pointer-events-none !opacity-0" />
      <Handle type="source" position={Position.Bottom} isConnectable={false} className="!pointer-events-none !opacity-0" />
      <div className={cx('truncate text-sm font-medium', !a.name && 'font-mono')} dir={a.name ? undefined : 'ltr'}>
        {accountTitle(a)}
      </div>
      <div className="h-4 truncate font-mono text-xs leading-4 text-muted" dir="ltr">
        {a.name ? a.id : ''}
      </div>
      <div className="mt-1 truncate text-xs text-muted">{a.projects.length ? a.projects.map((p) => p.name).join(', ') : t('accounts.outside')}</div>
      <div className="mt-1 flex gap-3 text-xs text-muted tabular-nums">
        {a.scanned ? (
          <>
            <span>{t('accounts.resourcesN', { n: f.number(a.resources) })}</span>
            <span>{t('accounts.regionsN', { n: f.number(a.regions.length) })}</span>
          </>
        ) : (
          <span>{a.inSpace ? t('accounts.notScanned') : t('accounts.noScan')}</span>
        )}
      </div>
      <div className="mt-1.5 flex h-6 items-center overflow-hidden" data-renderlint-ignore="fragile-layout" data-renderlint-reason="the card has a fixed size so that the circle layout is stable; badges hold three short counts">
        {a.scanned && (a.findings.high || a.findings.medium || a.findings.low) ? <FindingBadges findings={a.findings} /> : a.scanned ? <Badge tone="neutral">{t('accounts.none')}</Badge> : null}
      </div>
    </div>
  )
})

const LinkLine = memo(function LinkLine({ id, data, markerEnd }: EdgeProps<LinkEdge>) {
  if (!data) return null
  // the line leaves each card at its border and bends to one side, so that A to B and B to A do not overlap
  const dx = data.to.x - data.from.x
  const dy = data.to.y - data.from.y
  const len = Math.hypot(dx, dy) || 1
  const bend = Math.min(60, Math.max(24, len * 0.1))
  const mid = { x: (data.from.x + data.to.x) / 2 - (dy / len) * bend, y: (data.from.y + data.to.y) / 2 + (dx / len) * bend }
  const a = leaveCard(data.from, mid)
  const b = leaveCard(data.to, mid)
  const path = `M ${a.x} ${a.y} Q ${mid.x} ${mid.y} ${b.x} ${b.y}`
  const lx = 0.25 * a.x + 0.5 * mid.x + 0.25 * b.x
  const ly = 0.25 * a.y + 0.5 * mid.y + 0.25 * b.y
  const width = Math.min(1.5 + Math.log2(data.link.count + 1) * 0.8, 6)
  return (
    <>
      <BaseEdge id={id} path={path} markerEnd={markerEnd} interactionWidth={0} style={{ stroke: data.color, strokeWidth: width, opacity: data.dim ? 0.2 : 1 }} />
      {!data.dim && (
        <EdgeLabelRenderer>
          <div
            className={cx(
              'pointer-events-none absolute rounded-md px-1.5 py-0.5 text-xs font-medium tabular-nums ring-1',
              data.hot ? 'bg-primary-c text-on-primary-c ring-primary' : 'bg-surface text-fg ring-outline/40',
            )}
            data-renderlint-ignore="text-overlap fragile-layout"
            data-renderlint-reason="the count of a link sits on its line in a free-form diagram"
            style={{ transform: `translate(-50%, -50%) translate(${lx}px, ${ly}px)` }}
            dir="ltr"
          >
            {data.link.count}
          </div>
        </EdgeLabelRenderer>
      )}
    </>
  )
})

const nodeTypes = { account: AccountCard }
const edgeTypes = { link: LinkLine }

/** The accounts as cards on a circle, with a line per link labelled with its number of relations. */
export default function AccountsDiagram({ accounts, links, selected, onSelect }: { accounts: AccountNode[]; links: AccountLink[]; selected: string | null; onSelect: (id: string | null) => void }) {
  const { dark } = useTheme()
  const colors = palette[dark ? 'dark' : 'light']
  const positions = useMemo(() => circleLayout(accounts.map((a) => a.id)), [accounts])
  const nodes = useMemo(() => {
    const near = new Set<string>(selected ? [selected] : [])
    for (const l of links) if (l.from === selected || l.to === selected) near.add(l.from).add(l.to)
    return accounts.map<CardNode>((a) => ({
      id: a.id,
      type: 'account',
      position: positions[a.id],
      draggable: false,
      data: { account: a, selected: a.id === selected, dim: !!selected && !near.has(a.id) },
    }))
  }, [accounts, links, positions, selected])
  const edges = useMemo(() => {
    const center = (id: string) => ({ x: positions[id].x + CARD_W / 2, y: positions[id].y + CARD_H / 2 })
    return links.map<LinkEdge>((l) => {
      const hot = l.from === selected || l.to === selected
      const color = hot ? colors.hot : colors.line
      return {
        id: l.from + '>' + l.to,
        source: l.from,
        target: l.to,
        type: 'link',
        selectable: false,
        focusable: false,
        markerEnd: { type: MarkerType.ArrowClosed, color, width: 16, height: 16 },
        data: { link: l, from: center(l.from), to: center(l.to), hot, dim: !!selected && !hot, color },
      }
    })
  }, [links, positions, selected, colors])

  return (
    <ReactFlow
      dir="ltr"
      nodes={nodes}
      edges={edges}
      nodeTypes={nodeTypes}
      edgeTypes={edgeTypes}
      onNodeClick={(_, n) => onSelect(n.id === selected ? null : n.id)}
      onPaneClick={() => onSelect(null)}
      fitView
      fitViewOptions={{ padding: 0.25, maxZoom: 1 }}
      minZoom={0.1}
      maxZoom={2}
      colorMode={dark ? 'dark' : 'light'}
      nodesConnectable={false}
      nodesDraggable={false}
      edgesFocusable={false}
      deleteKeyCode={null}
      attributionPosition="bottom-center"
    >
      <Background variant={BackgroundVariant.Lines} gap={32} lineWidth={1} />
      <Controls position="bottom-left" showInteractive={false} />
    </ReactFlow>
  )
}

// Automatic layout of a view with ELK (layered, left to right, nested containers), run in a web worker.
import ELK, { type ElkExtendedEdge, type ElkNode, type ElkPoint } from 'elkjs/lib/elk-api'
import workerUrl from 'elkjs/lib/elk-worker.min.js?url'
import type { View, VNode } from '../../lib/explorer'

export const NODE_W = 232
export const NODE_H = 64
/** security groups and roles: small blocks next to what uses them */
export const SMALL_W = 196
export const SMALL_H = 44
const SMALL = new Set(['ec2:security-group', 'iam:role'])
export const isSmall = (type: string) => SMALL.has(type)
const sizeOf = (type: string) => (SMALL.has(type) ? { width: SMALL_W, height: SMALL_H } : { width: NODE_W, height: NODE_H })
export const GROUP_TOP = 44
export const GROUP_PAD = 18

export interface Box {
  x: number
  y: number
  w: number
  h: number
}

export interface Placement {
  /** position relative to the container (as React Flow expects) and size */
  boxes: Record<string, Box>
  /** absolute position of every box */
  abs: Record<string, { x: number; y: number }>
  /** orthogonal route of each edge, in absolute coordinates */
  routes: Record<string, ElkPoint[]>
}

let engine: InstanceType<typeof ELK> | null = null

function elk() {
  if (!engine) engine = new ELK({ workerUrl })
  return engine
}

const rootOptions: Record<string, string> = {
  'elk.algorithm': 'layered',
  'elk.direction': 'RIGHT',
  'elk.edgeRouting': 'ORTHOGONAL',
  'elk.layered.spacing.nodeNodeBetweenLayers': '96',
  'elk.layered.spacing.edgeNodeBetweenLayers': '28',
  'elk.layered.spacing.edgeEdgeBetweenLayers': '12',
  'elk.spacing.nodeNode': '30',
  'elk.spacing.edgeNode': '20',
  'elk.spacing.edgeEdge': '12',
  'elk.spacing.componentComponent': '72',
  'elk.layered.nodePlacement.strategy': 'BRANDES_KOEPF',
  'elk.layered.considerModelOrder.strategy': 'NODES_AND_EDGES',
  // unrelated parts in model order: the flows first, the block of unlinked resources last
  'elk.layered.considerModelOrder.components': 'MODEL_ORDER',
  'elk.layered.mergeEdges': 'false',
  'elk.aspectRatio': '1.8',
  'elk.padding': '[top=24,left=24,bottom=24,right=24]',
  'elk.json.edgeCoords': 'ROOT',
}

const groupOptions: Record<string, string> = {
  'elk.padding': `[top=${GROUP_TOP},left=${GROUP_PAD},bottom=${GROUP_PAD},right=${GROUP_PAD}]`,
  'elk.spacing.nodeNode': '26',
}

// containers on the left of the drawing first: Internet, edge, regions, other accounts, global services
const groupOrder: Record<string, number> = { external: 0, edge: 1, region: 2, vpc: 3, 'subnet-public': 4, 'subnet-private': 5, account: 6, global: 7 }
// columns of the drawing, in both layouts: Internet | DNS names, CloudFront and APIs | regions | other accounts | global
const rootColumn: Record<string, number> = { external: 0, edge: 1, region: 2, account: 3, global: 4 }

/** flow: left to right along the traffic; tiers: one column band per kind of component. */
export type LayoutMode = 'flow' | 'tiers'

/** Column of a resource type in the "by type" layout, from the Internet to the data. */
export function tierOf(type: string): number {
  const p = type.slice(0, type.indexOf(':'))
  if (type === 'net:internet' || type === 'net:cidr' || type === 'net:ip' || type === 'ec2:prefix-list') return 0
  if (type === 'net:host' || p === 'route53') return 1
  if (p === 'cloudfront' || p === 'apigateway' || p === 'execute-api' || p === 'globalaccelerator' || type === 'wafv2:web-acl') return 2
  if (p === 'elbv2' || p === 'elb') return 3
  if (p === 'ecs' || p === 'lambda' || p === 'eks' || p === 'autoscaling' || p === 'apprunner' || p === 'ecr' || p === 'batch' || type === 'ec2:instance') return 4
  if (p === 'sqs' || p === 'sns' || p === 'events' || p === 'kinesis') return 5
  if (p === 'rds' || p === 'dynamodb' || p === 's3' || p === 'elasticache' || p === 'efs' || p === 'opensearch') return 6
  if (type === 'aws:service') return 8
  return 7
}

const LOAD_BALANCERS = new Set(['elbv2:load-balancer', 'elb:load-balancer'])

// invisible block that packs the resources without links of one container
const LONELY = '__lonely:'
const lonelyOptions: Record<string, string> = {
  'elk.algorithm': 'rectpacking',
  'elk.aspectRatio': '2.4',
  'elk.spacing.nodeNode': '20',
  'elk.padding': '[top=0,left=0,bottom=0,right=0]',
}

export async function layout(view: View, mode: LayoutMode = 'flow'): Promise<Placement> {
  try {
    return await compute(view, mode, true)
  } catch {
    return compute(view, mode, false) // a constraint ELK refused: the plain flow still draws
  }
}

async function compute(view: View, mode: LayoutMode, constrained: boolean): Promise<Placement> {
  const tiers = mode === 'tiers'
  const groupType = new Map(view.groups.map((g) => [g.id, g.type]))
  const groupIds = new Set(view.groups.map((g) => g.id))
  const parentOf = new Map<string, string>()
  for (const x of [...view.groups, ...view.nodes]) parentOf.set(x.id, x.parent && groupIds.has(x.parent) ? x.parent : '')
  const within = (id: string, container: string) => {
    for (let p = parentOf.get(id), i = 0; p && i < 8; p = parentOf.get(p), i++) if (p === container) return true
    return false
  }
  // ELK refuses a first-layer block fed from its own container, or a last-layer one feeding it
  const fedInside = new Set<string>()
  const feedsInside = new Set<string>()
  for (const e of view.edges) {
    const tc = parentOf.get(e.target)
    if (tc && within(e.source, tc)) fedInside.add(e.target)
    const sc = parentOf.get(e.source)
    if (sc && within(e.target, sc)) feedsInside.add(e.source)
  }
  // ELK honours partitions on the root only (columns Internet | entry points | regions | accounts |
  // global); inside containers, layer constraints put DNS names and load balancers first and,
  // "by type", data stores, security groups and roles last
  const place = (type: string, parent: string, id = ''): Record<string, string> => {
    if (!parent) return { 'elk.partitioning.partition': '4' }
    if (!constrained) return {}
    const edge = groupType.get(parent) === 'edge'
    let constraint = ''
    if ((edge ? tierOf(type) === 1 : LOAD_BALANCERS.has(type)) && !fedInside.has(id)) constraint = 'FIRST'
    else if (tiers && (edge ? type === 'cloudfront:function' || type === 'wafv2:web-acl' : tierOf(type) === 6 || SMALL.has(type)) && !feedsInside.has(id)) constraint = 'LAST'
    return constraint ? { 'elk.layered.layering.layerConstraint': constraint } : {}
  }
  const known = new Set<string>()
  const children = new Map<string, ElkNode[]>()
  const push = (parent: string, n: ElkNode) => {
    const list = children.get(parent) || []
    list.push(n)
    children.set(parent, list)
  }
  const groups = [...view.groups].sort((a, b) => (groupOrder[a.type] ?? 9) - (groupOrder[b.type] ?? 9) || a.name.localeCompare(b.name))
  for (const g of groups) {
    known.add(g.id)
    const parent = g.parent && groupIds.has(g.parent) ? g.parent : ''
    const opts = parent ? groupOptions : { ...groupOptions, 'elk.partitioning.partition': String(rootColumn[g.type] ?? 4) }
    push(parent, { id: g.id, layoutOptions: opts })
  }
  const linked = new Set<string>()
  for (const e of view.edges) {
    if (e.source === e.target) continue
    linked.add(e.source)
    linked.add(e.target)
  }
  const nodes = tiers ? [...view.nodes].sort((a, b) => tierOf(a.type) - tierOf(b.type)) : view.nodes
  const lonely = new Map<string, VNode[]>()
  for (const n of nodes) {
    known.add(n.id)
    const parent = n.parent && groupIds.has(n.parent) ? n.parent : ''
    if (!linked.has(n.id)) lonely.set(parent, [...(lonely.get(parent) || []), n])
    else push(parent, { id: n.id, ...sizeOf(n.type), layoutOptions: place(n.type, parent, n.id) })
  }
  for (const [parent, list] of lonely) {
    if (list.length < 4) {
      for (const n of list) push(parent, { id: n.id, ...sizeOf(n.type), layoutOptions: place(n.type, parent, n.id) })
      continue
    }
    const kids = list.map((n) => ({ id: n.id, ...sizeOf(n.type) }))
    const shared = JSON.stringify(place(list[0].type, parent))
    const opts = list.every((n) => JSON.stringify(place(n.type, parent)) === shared) ? place(list[0].type, parent) : parent ? {} : place('', '')
    push(parent, { id: LONELY + parent, layoutOptions: { ...lonelyOptions, ...opts }, children: kids })
  }
  const build = (id: string): ElkNode[] =>
    (children.get(id) || []).map((n) => {
      if (n.id.startsWith(LONELY)) return n
      const kids = build(n.id)
      return kids.length ? { ...n, children: kids } : groupIds.has(n.id) ? { ...n, width: NODE_W, height: NODE_H } : n
    })

  // traffic and events set the direction; access, network and configuration links never reverse it
  const edges: ElkExtendedEdge[] = view.edges
    .filter((e) => e.source !== e.target && known.has(e.source) && known.has(e.target))
    .map((e) => ({
      id: e.id,
      sources: [e.source],
      targets: [e.target],
      layoutOptions: { 'elk.layered.priority.direction': e.class === 'traffic' || e.class === 'event' ? '10' : '0' },
    }))

  // one global pass keeps the left-to-right flow coherent across containers; without containers,
  // the default handling packs the unrelated parts side by side instead of one tall column
  const options: Record<string, string> = groups.length ? { ...rootOptions, 'elk.hierarchyHandling': 'INCLUDE_CHILDREN' } : { ...rootOptions }
  options['elk.partitioning.activate'] = 'true'
  const root: ElkNode = { id: '__root', layoutOptions: options, children: build(''), edges }
  const out = await elk().layout(root)

  const p: Placement = { boxes: {}, abs: {}, routes: {} }
  // (rx, ry): offset of an invisible block within the drawn container
  const walk = (n: ElkNode, ox: number, oy: number, rx = 0, ry = 0) => {
    for (const c of n.children || []) {
      const x = c.x || 0
      const y = c.y || 0
      if (c.id.startsWith(LONELY)) {
        walk(c, ox + x, oy + y, rx + x, ry + y)
        continue
      }
      p.boxes[c.id] = { x: rx + x, y: ry + y, w: c.width || NODE_W, h: c.height || NODE_H }
      p.abs[c.id] = { x: ox + x, y: oy + y }
      walk(c, ox + x, oy + y)
    }
    for (const e of (n.edges || []) as ElkExtendedEdge[]) {
      const pts: ElkPoint[] = []
      for (const s of e.sections || []) {
        if (!pts.length) pts.push(s.startPoint)
        pts.push(...(s.bendPoints || []), s.endPoint)
      }
      if (pts.length >= 2) p.routes[e.id] = pts
    }
  }
  walk(out, 0, 0)
  alignColumns(out, p)
  return p
}

/** Every column of the drawing starts at the same height, as when the whole account is drawn:
 * ELK centres a small scope's containers on the flows between them. */
function alignColumns(out: ElkNode, p: Placement) {
  const cols: { x0: number; x1: number; y: number; members: ElkNode[] }[] = []
  for (const c of [...(out.children || [])].sort((a, b) => (a.x || 0) - (b.x || 0))) {
    const x0 = c.x || 0
    const x1 = x0 + (c.width || 0)
    const last = cols[cols.length - 1]
    if (last && x0 < last.x1) {
      last.x1 = Math.max(last.x1, x1)
      last.y = Math.min(last.y, c.y || 0)
      last.members.push(c)
    } else cols.push({ x0, x1, y: c.y || 0, members: [c] })
  }
  if (cols.length < 2) return
  const top = Math.min(...cols.map((c) => c.y))
  const dyOf = (c: { y: number }) => (c.y - top >= 1 ? c.y - top : 0)
  if (!cols.some(dyOf)) return
  const inside = (n: ElkNode): string[] => (n.children || []).flatMap((k) => [...(k.id.startsWith(LONELY) ? [] : [k.id]), ...inside(k)])
  for (const col of cols) {
    const dy = dyOf(col)
    if (!dy) continue
    for (const m of col.members) {
      const lonely = m.id.startsWith(LONELY)
      for (const id of lonely ? inside(m) : [m.id, ...inside(m)]) {
        p.abs[id] = { x: p.abs[id].x, y: p.abs[id].y - dy }
        // boxes are relative to their container: only the blocks placed on the root move
        if (lonely || id === m.id) p.boxes[id] = { ...p.boxes[id], y: p.boxes[id].y - dy }
      }
    }
  }
  const colOf = (q: ElkPoint) => cols.findIndex((c) => q.x >= c.x0 - 1 && q.x <= c.x1 + 1)
  const gap = (k: number) => (cols[k].x1 + cols[k + 1].x0) / 2
  for (const [id, pts] of Object.entries(p.routes)) {
    const a = colOf(pts[0])
    const b = colOf(pts[pts.length - 1])
    const sa = a < 0 ? 0 : dyOf(cols[a])
    const sb = b < 0 ? 0 : dyOf(cols[b])
    if (a >= 0 && sa === sb) {
      p.routes[id] = pts.map((q) => ({ x: q.x, y: q.y - sa }))
      continue
    }
    // between columns that moved apart, keep ELK's route inside both ends and redraw the middle:
    // a step in the gap between neighbours, or a lane above the drawing over the columns between
    const head = pts.findIndex((q) => colOf(q) !== a)
    const tail = pts.length - 1 - [...pts].reverse().findIndex((q) => colOf(q) !== b)
    if (a < 0 || b <= a || head < 1 || tail > pts.length - 2 || head > tail + 1) {
      delete p.routes[id] // drawn as a simple step
      continue
    }
    const y1 = pts[head - 1].y - sa
    const y2 = pts[tail + 1].y - sb
    const g1 = gap(a)
    const g2 = gap(b - 1)
    const lane = top - 12
    const middle = b === a + 1 ? [{ x: g1, y: y1 }, { x: g1, y: y2 }] : [{ x: g1, y: y1 }, { x: g1, y: lane }, { x: g2, y: lane }, { x: g2, y: y2 }]
    p.routes[id] = [...pts.slice(0, head).map((q) => ({ x: q.x, y: q.y - sa })), ...middle, ...pts.slice(tail + 1).map((q) => ({ x: q.x, y: q.y - sb }))]
  }
}

/** SVG path through orthogonal points with rounded corners. */
export function roundedPath(pts: ElkPoint[], radius = 10): string {
  if (pts.length < 2) return ''
  let d = `M ${pts[0].x} ${pts[0].y}`
  for (let i = 1; i < pts.length - 1; i++) {
    const a = pts[i - 1]
    const b = pts[i]
    const c = pts[i + 1]
    const r = Math.min(radius, dist(a, b) / 2, dist(b, c) / 2)
    const p1 = toward(b, a, r)
    const p2 = toward(b, c, r)
    d += ` L ${p1.x} ${p1.y} Q ${b.x} ${b.y} ${p2.x} ${p2.y}`
  }
  const last = pts[pts.length - 1]
  return d + ` L ${last.x} ${last.y}`
}

/** Middle of the longest segment: where an edge label reads best. */
export function labelPoint(pts: ElkPoint[]): ElkPoint {
  let best = 0
  let at = { x: pts[0].x, y: pts[0].y }
  for (let i = 1; i < pts.length; i++) {
    const l = dist(pts[i - 1], pts[i])
    if (l > best) {
      best = l
      at = { x: (pts[i - 1].x + pts[i].x) / 2, y: (pts[i - 1].y + pts[i].y) / 2 }
    }
  }
  return at
}

function dist(a: ElkPoint, b: ElkPoint) {
  return Math.hypot(a.x - b.x, a.y - b.y)
}

function toward(from: ElkPoint, to: ElkPoint, r: number): ElkPoint {
  const l = dist(from, to) || 1
  return { x: from.x + ((to.x - from.x) * r) / l, y: from.y + ((to.y - from.y) * r) / l }
}

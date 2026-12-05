// Cross-account picture of a space (GET /api/spaces/{id}/accounts-map).

export const RELATION_KINDS = ['traffic', 'access', 'event', 'config'] as const
export type RelationKind = (typeof RELATION_KINDS)[number]

export interface AccountProject {
  id: string
  name: string
  env?: string
  scanned: boolean
}

export interface AccountNode {
  id: string
  name?: string
  alias?: string
  /** a project of the space reaches the account; otherwise other accounts only refer to it */
  inSpace: boolean
  scanned: boolean
  projects: AccountProject[]
  resources: number
  findings: { high: number; medium: number; low: number; info: number }
  regions: string[]
  lastScan?: string
  linksOut: number
  linksIn: number
}

export interface LinkExample {
  source: string
  sourceName: string
  target: string
  targetName: string
  kind: string
  category: RelationKind
  label?: string
}

export interface AccountLink {
  from: string
  to: string
  count: number
  kinds: Partial<Record<RelationKind, number>>
  examples: LinkExample[]
}

export interface AccountsMap {
  space: { id: string; name: string }
  accounts: AccountNode[]
  links: AccountLink[]
  unscanned: AccountProject[]
}

/** What an account is called: its alias or the name of its project, else its identifier. */
export const accountTitle = (a: Pick<AccountNode, 'id' | 'name'>) => a.name || a.id

export interface Point {
  x: number
  y: number
}

export const CARD_W = 248
export const CARD_H = 148
const GAP = 40

/**
 * Deterministic layout: the accounts stand on a circle, in the order of the list (accounts of the
 * space first), so that no link crosses a card it does not touch. A single account sits alone.
 */
export function circleLayout(ids: string[]): Record<string, Point> {
  const out: Record<string, Point> = {}
  if (ids.length === 1) return { [ids[0]]: { x: 0, y: 0 } }
  // the cards of neighbours must not touch: the chord between two of them is wider than a card
  const radius = Math.max(220, (ids.length * (CARD_W + GAP)) / (2 * Math.PI))
  ids.forEach((id, i) => {
    const a = -Math.PI / 2 + (2 * Math.PI * i) / ids.length
    out[id] = { x: Math.round(radius * 1.35 * Math.cos(a)), y: Math.round(radius * Math.sin(a)) }
  })
  return out
}

/** Where the line from the centre of a card towards a point leaves the card. */
export function leaveCard(center: Point, toward: Point): Point {
  const dx = toward.x - center.x
  const dy = toward.y - center.y
  if (!dx && !dy) return center
  const k = Math.min(dx ? CARD_W / 2 / Math.abs(dx) : Infinity, dy ? CARD_H / 2 / Math.abs(dy) : Infinity)
  return { x: center.x + dx * k, y: center.y + dy * k }
}

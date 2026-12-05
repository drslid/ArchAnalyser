// Types and helpers of the explorer (diagram, tables, security group matrix).
import type { Scope } from './api'
import type { TFunc } from './i18n'

export type EdgeClass = 'traffic' | 'network' | 'access' | 'event' | 'config' | 'structure'
export const EDGE_CLASSES: EdgeClass[] = ['traffic', 'network', 'access', 'event', 'config', 'structure']

export type GroupType = 'region' | 'vpc' | 'subnet-public' | 'subnet-private' | 'edge' | 'external' | 'global' | 'account'

export interface VNode {
  id: string
  type: string
  category: string
  name: string
  sub?: string
  parent?: string
  region?: string
  account?: string
  program?: string
  env?: string
  badges?: string[]
  findings?: Record<string, number>
  stub?: boolean
}

export interface VGroup {
  id: string
  type: GroupType
  name: string
  sub?: string
  parent?: string
}

export interface VEdge {
  id: string
  source: string
  target: string
  class: EdgeClass
  kind: string
  label?: string
  via?: string[]
  count: number
}

export interface View {
  level: number
  nodes: VNode[]
  groups: VGroup[]
  edges: VEdge[]
  total: number
  truncated: boolean
}

export interface ProgramInfo {
  name: string
  envs: Record<string, number>
  resources: number
  flows: number
}

export interface EntryInfo {
  id: string
  name: string
  type: string
  program?: string
  env?: string
  flows: number
}

export interface VPCInfo {
  id: string
  name: string
  cidr: string
  region: string
  resources: number
}

export interface TagInfo {
  key: string
  count: number
  values: Record<string, number>
}

export interface Outline {
  account: { id: string; caller: string; alias?: string; regions: string[] }
  programs: ProgramInfo[]
  entries: EntryInfo[]
  vpcs: VPCInfo[]
  tags: TagInfo[]
  envs: string[]
  /** environments of the space conventions, in lifecycle order */
  envOrder?: string[]
  types: Record<string, number>
  findings: Record<string, number>
  denied: number
  startedAt: string
}

export interface GraphNode {
  id: string
  type: string
  name: string
  account?: string
  region?: string
  tags?: Record<string, string>
  props?: Record<string, unknown>
  program?: string
  env?: string
}

export interface Relation {
  kind: string
  class: EdgeClass
  direction: 'in' | 'out'
  label?: string
  id: string
  name: string
  type: string
}

export interface Hop {
  node: string
  via?: string
  label?: string
}

export interface Flow {
  entry: string
  program?: string
  env?: string
  hops: Hop[]
  deps?: Hop[]
}

export interface Finding {
  check: string
  severity: string
  resource: string
  detail: string
  related?: string[]
}

/** A rule of one of the security groups of a resource: who may connect, on which ports. */
export interface Inbound {
  from: string
  fromName: string
  fromType: string
  ports: string
  group: string
  groupName: string
}

export interface Detail {
  node: GraphNode
  type: string
  category: string
  relations: Relation[]
  inbound?: Inbound[]
  findings: Finding[]
  flows: Flow[]
  vpc?: string
  console?: string
  names: Record<string, string>
}

export interface Column {
  key: string
  label: string
  kind?: 'text' | 'number' | 'code' | 'ref' | 'severity' | 'list'
}

export interface Table {
  name: string
  title: string
  columns: Column[]
  rows: Record<string, string>[]
}

export const TABLES = ['services', 'lb-rules', 'target-groups', 'sg-rules', 'flow-matrix', 'iam-roles', 'flows', 'resources', 'findings', 'permissions'] as const
export type TableName = (typeof TABLES)[number]

export interface Hit {
  id: string
  name: string
  type: string
  category: string
  program?: string
  env?: string
}

export interface MatrixAxis {
  id?: string
  name: string
  kind: 'sg' | 'cidr' | 'internet' | 'prefix-list'
  sub?: string
  members?: number
}

export interface Matrix {
  sources: MatrixAxis[]
  targets: MatrixAxis[]
  cells: { s: number; t: number; ports: string[] }[]
}

export interface DiffChange {
  key: string
  a: string
  b: string
}

/** A resource on one side only, or on both with differences (a: ID on side A, b: on side B). */
export interface DiffItem {
  type: string
  name: string
  a?: string
  b?: string
  nameB?: string
  changes?: DiffChange[]
  links?: string[]
}

export interface Diff {
  kind: 'scans' | 'envs'
  a: string
  b: string
  added: DiffItem[]
  removed: DiffItem[]
  changed: DiffItem[]
  same: number
  newFindings: Finding[]
  resolvedFindings: Finding[]
  names: Record<string, string>
  truncated: boolean
}

/** A resource and the tags to add to it (region: where the tagging call goes). */
export interface TagSuggestion {
  id: string
  type: string
  name: string
  region: string
  tags: Record<string, string>
}

export interface NamingIssue {
  kind: 'spelling' | 'tag-key' | 'conflict'
  env?: string
  key?: string
  words?: Record<string, number>
  id?: string
  name?: string
  tagEnv?: string
  nameEnv?: string
  examples?: string[]
}

export interface Recommendations {
  tagsRead: boolean
  programKey: string
  envKey: string
  total: number
  unknown: number
  withProgram: number
  withEnv: number
  unclassified: number
  coverage: { type: string; total: number; known: number; program: number; env: number }[]
  suggestions: TagSuggestion[]
  naming: NamingIssue[]
  findings: { check: string; severity: string; count: number; resources: { id: string; name: string; detail?: string }[] }[]
}

const envRank = ['dev', 'sandbox', 'int', 'test', 'qa', 'rec', 'uat', 'qua', 'stg', 'staging', 'preprod', 'pprod', 'perf', 'prod', 'prd']

/** Sorts environments in lifecycle order (DEV, INT, REC, PREPROD, PROD, or the order of the conventions), unknown ones last. */
export function sortEnvs(envs: string[], order?: string[]): string[] {
  const ranks = order?.length ? order.map((e) => e.toLowerCase()) : envRank
  const rank = (e: string) => {
    const i = ranks.indexOf(e.toLowerCase())
    return i < 0 ? ranks.length : i
  }
  return [...envs].sort((a, b) => rank(a) - rank(b) || a.localeCompare(b))
}

/** Tells a lifecycle environment (INT, PROD…) from a grouping such as SHARED. */
export function isLifecycleEnv(env: string, order?: string[]): boolean {
  return (order?.length ? order.map((e) => e.toLowerCase()) : envRank).includes(env.toLowerCase())
}

export interface Note {
  id: string
  x: number
  y: number
  w: number
  h: number
  text: string
}

/** Saved arrangement of a diagram: moved boxes (relative to their container) and notes. */
export interface SavedLayout {
  v?: number
  positions?: Record<string, { x: number; y: number; w?: number; h?: number }>
  notes?: Note[]
}

/** Short label of a scope, for buttons and titles. */
export function scopeLabel(t: TFunc, s: Scope, outline?: Outline | null): string {
  switch (s.kind) {
    case 'program':
      return s.program + (s.env ? ' · ' + s.env : '')
    case 'entry':
      return outline?.entries.find((e) => e.id === s.entry)?.name || (s.entry || '').replace(/^host:/, '')
    case 'vpc': {
      const ids = (s.vpc || '').split(',').filter(Boolean)
      const names = ids.map((id) => outline?.vpcs.find((x) => x.id === id)?.name || id.slice(id.lastIndexOf('/') + 1))
      return 'VPC ' + names.slice(0, 2).join(', ') + (names.length > 2 ? ` +${names.length - 2}` : '')
    }
    case 'tag':
      return s.tagKey + (s.tagValue ? '=' + s.tagValue : '')
    case 'keyword':
      return '« ' + (s.keywords || '').trim() + ' »'
  }
  return t('projects.scopeAll')
}

/** Query string of a scope, as understood by the view, table and matrix endpoints. */
export function scopeParams(s: Scope): URLSearchParams {
  const q = new URLSearchParams()
  q.set('kind', s.kind || 'all')
  if (s.kind === 'program') {
    q.set('program', s.program || '')
    if (s.env) q.set('env', s.env)
  }
  if (s.kind === 'entry') q.set('entry', s.entry || '')
  if (s.kind === 'vpc') q.set('vpc', s.vpc || '')
  if (s.kind === 'tag') {
    q.set('tagKey', s.tagKey || '')
    if (s.tagValue) q.set('tagValue', s.tagValue)
  }
  if (s.kind === 'keyword') q.set('keywords', (s.keywords || '').trim())
  return q
}

/** Reads a scope from the page URL, or returns null when none is given. */
export function scopeFromSearch(q: URLSearchParams): Scope | null {
  const kind = q.get('kind') as Scope['kind'] | null
  switch (kind) {
    case 'all':
      return { kind }
    case 'program':
      return q.get('program') ? { kind, program: q.get('program')!, env: q.get('env') || undefined } : null
    case 'entry':
      return q.get('entry') ? { kind, entry: q.get('entry')! } : null
    case 'vpc':
      return q.get('vpc') ? { kind, vpc: q.get('vpc')! } : null
    case 'tag':
      return q.get('tagKey') ? { kind, tagKey: q.get('tagKey')!, tagValue: q.get('tagValue') || undefined } : null
    case 'keyword':
      return q.get('keywords')?.trim() ? { kind, keywords: q.get('keywords')!.trim() } : null
  }
  return null
}

export function sameScope(a: Scope, b: Scope): boolean {
  return scopeParams(a).toString() === scopeParams(b).toString()
}

/** Key under which the layout of a diagram is saved (stable across scans). */
export function viewKey(level: number, scope: Scope, focus?: string, mode?: string): string {
  const parts = ['l' + level, scope.kind, scope.program, scope.env, scope.entry, scope.vpc, scope.tagKey, scope.tagValue, scope.keywords].filter(Boolean) as string[]
  if (focus) parts.push('focus', focus)
  if (mode && mode !== 'flow') parts.push(mode)
  return parts
    .join('|')
    .replace(/[^\w.:=|,@/+-]/g, '_')
    .slice(0, 300)
}

export interface ComplianceFinding {
  check: string
  severity: string
  resource: string
  detail: string
}

export interface ComplianceControl {
  id: string
  title: string
  status: 'failed' | 'passed' | 'not_applicable'
  resources: number
  findings: ComplianceFinding[]
}

export interface ComplianceFramework {
  id: string
  name: string
  version: string
  controls: ComplianceControl[]
  failed: number
  passed: number
  notApplicable: number
}

export interface Compliance {
  scannedAt: string
  frameworks: ComplianceFramework[]
}

export type IacSource = 'cloudformation' | 'cdk' | 'terraform' | 'pulumi' | 'serverless' | 'other' | 'declared-manual' | 'none' | 'unknown'

export interface IacRow {
  id: string
  type: string
  name: string
  region?: string
  program?: string
  env?: string
  source: IacSource
  stack?: string
  marker?: string
}

export interface IacCount {
  source: IacSource
  count: number
  percent: number
}

export interface IacGroup {
  key: string
  total: number
  iac: number
  manual: number
  none: number
  unknown: number
  percent: number
}

export interface IacReport {
  tagsRead: boolean
  total: number
  unknown: number
  sources: IacCount[]
  programs: IacGroup[]
  envs: IacGroup[]
  resources: IacRow[]
}

export interface Iac {
  scannedAt: string
  iac: IacReport
}

export type ResilienceVerdict = 'redundant' | 'spof' | 'nodata'

export interface ResilienceRow {
  id: string
  type: string
  name: string
  region?: string
  program?: string
  env?: string
  azs: string[]
  azBasis?: 'placement' | 'subnets'
  verdict: ResilienceVerdict
  code: string
  n?: number
  reason: string
  backupDays?: number
  multiAz?: boolean
  members?: number
}

export interface ResilienceGroup {
  program: string
  env: string
  components: number
  redundant: number
  spof: number
  nodata: number
  percent: number
}

export interface ResilienceFlow {
  entry: string
  entryName: string
  program?: string
  env?: string
  spofs: string[]
}

export interface ResilienceReport {
  components: ResilienceRow[]
  groups: ResilienceGroup[]
  redundant: number
  spof: number
  nodata: number
  flowsAssessed: number
  flows: ResilienceFlow[]
}

export interface Resilience {
  scannedAt: string
  resilience: ResilienceReport
}

export type C4Kind = 'person' | 'system' | 'container' | 'external' | 'service'
export type C4RelKind = 'traffic' | 'network' | 'access' | 'event' | 'secret' | 'encryption'

export interface C4Element {
  id: string
  kind: C4Kind
  /** person, system, entry, compute, data, messaging, identity, external or aws */
  role: string
  name: string
  technology?: string
  /** English description made of counts, regions and zones (the interface writes its own) */
  description: string
  count: number
  resources: string[]
  more?: number
  types?: string[]
  regions?: string[]
  azs?: number
  /** system: resources by role */
  counts?: Record<string, number>
}

export interface C4Relation {
  from: string
  to: string
  kind: C4RelKind
  label?: string
  count: number
}

export interface C4Model {
  level: 1 | 2
  system: string
  elements: C4Element[]
  relations: C4Relation[]
  resources: number
  shown: number
}

export interface C4 {
  scannedAt: string
  c4: C4Model
}

export const ADR_STATUSES = ['proposed', 'accepted', 'rejected', 'deprecated', 'superseded'] as const
export type AdrStatus = (typeof ADR_STATUSES)[number]

/** Architecture decision record: written by people, linked to resources, kept with the project. */
export interface Adr {
  id: string
  projectId: string
  number: number
  title: string
  status: AdrStatus
  /** YYYY-MM-DD, empty when unknown */
  decidedOn: string
  context: string
  decision: string
  consequences: string
  supersededBy: string
  resourceIds: string[]
  createdBy: string
  createdByName: string
  createdAt: string
  updatedAt: string
}

export type AdrInput = Pick<Adr, 'title' | 'status' | 'decidedOn' | 'context' | 'decision' | 'consequences' | 'supersededBy' | 'resourceIds'>

export const ADR_LIMITS = { title: 200, text: 20000, resources: 50, resource: 2048 } as const

// Thin JSON client for the ArchAnalyser API (session cookie + CSRF header).

let csrf = ''

export function setCSRF(token: string) {
  csrf = token
}

export class ApiError extends Error {
  status: number
  code: string
  data: Record<string, unknown>
  constructor(status: number, code: string, message: string, data: Record<string, unknown> = {}) {
    super(message)
    this.status = status
    this.code = code
    this.data = data
  }
}

type Listener = () => void
const unauthorized = new Set<Listener>()

/** Registers a callback fired when the session expires. */
export function onUnauthorized(fn: Listener) {
  unauthorized.add(fn)
  return () => {
    unauthorized.delete(fn)
  }
}

export async function api<T = unknown>(method: string, path: string, body?: unknown): Promise<T> {
  const headers: Record<string, string> = { Accept: 'application/json' }
  if (body !== undefined) headers['Content-Type'] = 'application/json'
  if (method !== 'GET' && csrf) headers['X-CSRF-Token'] = csrf
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method,
      headers,
      body: body !== undefined ? JSON.stringify(body) : undefined,
      credentials: 'same-origin',
    })
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  const data = (await res.json().catch(() => ({}))) as Record<string, unknown>
  if (!res.ok) {
    const code = String(data.code || 'error')
    if (res.status === 401 && !path.startsWith('/auth/') && !path.startsWith('/setup')) unauthorized.forEach((fn) => fn())
    throw new ApiError(res.status, code, String(data.error || res.statusText), data)
  }
  return data as T
}

export const get = <T,>(path: string) => api<T>('GET', path)
export const post = <T,>(path: string, body?: unknown) => api<T>('POST', path, body ?? {})
export const put = <T,>(path: string, body?: unknown) => api<T>('PUT', path, body ?? {})
export const del = <T,>(path: string) => api<T>('DELETE', path)

/** POST returning the raw response (files); errors are thrown as ApiError. */
export async function postFile(path: string, body: unknown): Promise<{ blob: Blob; name: string }> {
  let res: Response
  try {
    res = await fetch('/api' + path, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json', 'X-CSRF-Token': csrf },
      body: JSON.stringify(body),
      credentials: 'same-origin',
    })
  } catch {
    throw new ApiError(0, 'network', 'network error')
  }
  if (!res.ok) {
    const data = (await res.json().catch(() => ({}))) as Record<string, unknown>
    throw new ApiError(res.status, String(data.code || 'error'), String(data.error || res.statusText), data)
  }
  const m = /filename="([^"]+)"/.exec(res.headers.get('Content-Disposition') || '')
  return { blob: await res.blob(), name: m ? m[1] : 'download' }
}

// Types shared by the pages.

export type Role = 'admin' | 'architect' | 'reader' | 'support'

export interface User {
  id: string
  email: string
  name: string
  role: Role
  mfa: boolean
  lang: string
  theme: string
  disabled: boolean
  notifyScans: boolean
  createdAt: string
  lastLogin: string
  pending: boolean
  /** last use of the interface, the REST API and the MCP server */
  lastWeb?: string
  lastApi?: string
  lastMcp?: string
  /** spaces the user is a member of (administration list) */
  spaces?: { id: string; name: string }[]
}

export interface Features {
  mail: boolean
  ai: boolean
  aiProvider?: string
  shares: boolean
  profiles: boolean
  serverIdentity: boolean
  mfaRequired: boolean
}

export interface Me {
  stage: 'ok' | 'mfa' | 'mfa-setup'
  user: User
  csrf: string
  features?: Features
}

export interface Meta {
  version: string
  setupRequired: boolean
  languages: string[]
  orgName: string
  defaultLang: string
  mailEnabled: boolean
  passwordMinLength: number
}

export interface Space {
  id: string
  name: string
  description: string
  createdBy: string
  createdAt: string
  projects: number
  members: number
  canWrite?: boolean
}

export interface Connection {
  id: string
  spaceId: string
  name: string
  method: 'role' | 'keys' | 'profile' | 'server'
  accountId: string
  roleArn: string
  externalId: string
  profile: string
  accessKeyId: string
  hasSecret: boolean
  regions: string
  createdAt: string
  lastCheck: string
  lastStatus: string
  /** outcome of the last test: identity used, refused read actions, error */
  lastTest?: { caller?: string; denied?: number; error?: string }
  /** organization connection this member account was imported from */
  parentId?: string
  /** costs read from Cost Explorer (paid requests) */
  costs?: boolean
}

export interface Scope {
  kind: 'all' | 'program' | 'entry' | 'vpc' | 'tag' | 'keyword'
  program?: string
  env?: string
  entry?: string
  /** one or several VPC IDs, comma-separated */
  vpc?: string
  tagKey?: string
  tagValue?: string
  /** words separated by spaces: the resources containing any of them */
  keywords?: string
}

export interface Summary {
  account: string
  alias?: string
  regions: string[]
  resources: number
  links: number
  flows: number
  findings: Record<string, number>
  denied: number
  errors: number
  programs: string[]
  envs: string[]
  seconds: number
}

export interface Progress {
  phase?: string
  done?: number
  total?: number
  current?: string
  resources?: number
}

export interface Scan {
  id: string
  projectId: string
  connectionId: string
  status: 'queued' | 'running' | 'done' | 'failed'
  progress: Progress
  startedBy: string
  createdAt: string
  startedAt: string
  finishedAt: string
  error: string
  summary: Partial<Summary>
}

export interface Project {
  id: string
  spaceId: string
  connectionId: string
  name: string
  description: string
  tags: string[]
  scope: Scope
  /** environment of the whole AWS account, for resources without one */
  env?: string
  createdBy: string
  createdAt: string
  favorite: boolean
  lastScan?: Scan
}

export interface ApiKey {
  id: string
  name: string
  prefix: string
  createdAt: string
  lastUsed: string
  expiresAt: string
}

export interface AuditEntry {
  id: number
  at: string
  userId: string
  email: string
  action: string
  target: string
  detail: string
  ip: string
  name?: string
  role?: Role
}

// AWS connections: list with actions, creation and setup dialogs, test results (space page and
// connections page).
import { useEffect, useState, type FormEvent } from 'react'
import { Building2, CheckCircle2, CircleAlert, Download, FileCode2, KeyRound, MoreVertical, Pencil, ServerCog, ShieldCheck, Trash2, Wrench, XCircle } from 'lucide-react'
import { ApiError, del, get, post, put, type Connection } from '../lib/api'
import { useFormat, useI18n, type TFunc } from '../lib/i18n'
import { Link } from '../lib/router'
import { errorText, useSession, useToast } from '../lib/session'
import { Alert, Badge, Button, Card, Confirm, CopyField, cx, Dialog, IconButton, Menu, MenuItem, Spinner, Switch, TextField, type Tone } from './ui'
import { OrganizationDialog } from './organization'

export function connectionState(c: Connection): { label: string; tone: Tone } {
  if (c.method === 'role' && !c.roleArn) return { label: 'conn.status.pending', tone: 'warning' }
  switch (c.lastStatus) {
    case 'ok':
      return { label: 'conn.status.ok', tone: 'success' }
    case 'partial':
      return { label: 'conn.status.partial', tone: 'warning' }
    case 'error':
      return { label: 'conn.status.error', tone: 'error' }
  }
  return { label: 'conn.status.unknown', tone: 'neutral' }
}

export const methodIcons = { role: ShieldCheck, keys: KeyRound, profile: FileCode2, server: ServerCog }

export interface TestResult {
  account: string
  caller: string
  region: string
  error?: string
  denied: number
  probes: { action: string; ok: boolean; denied: boolean; error?: string; feature: string; text: string }[]
}

/** A connection with, on the connections page, its space and the projects that use it. */
export interface ConnectionItem extends Connection {
  spaceName?: string
  canWrite?: boolean
  projects?: { id: string; name: string }[]
}

const testable = (c: Connection) => c.method !== 'role' || !!c.roleArn

function ConnectionRow({
  c,
  write,
  showSpace,
  testing,
  parentName,
  onSetup,
  onTest,
  onEdit,
  onDelete,
  onOrganization,
}: {
  c: ConnectionItem
  write: boolean
  showSpace?: boolean
  testing: boolean
  parentName?: string
  onSetup: (c: Connection) => void
  onTest: (c: Connection) => void
  onEdit: (c: Connection) => void
  onDelete: (c: Connection) => void
  onOrganization: (c: Connection) => void
}) {
  const { t } = useI18n()
  const f = useFormat()
  const Icon = methodIcons[c.method]
  const st = connectionState(c)
  return (
    <li className="flex flex-wrap items-start gap-x-4 gap-y-3 px-5 py-4">
      <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-surface-2 text-muted">
        <Icon size={20} />
      </div>
      <div className="min-w-0 flex-1 basis-64">
        <div className="flex flex-wrap items-center gap-2">
          <span className="font-medium">{c.name}</span>
          <Badge tone={st.tone}>{t(st.label as 'conn.status.ok')}</Badge>
          {showSpace && c.spaceName && (
            <Link to={'/spaces/' + c.spaceId + '?tab=connections'} className="rounded-full bg-surface-2 px-2.5 py-0.5 text-xs text-muted hover:text-fg">
              {c.spaceName}
            </Link>
          )}
        </div>
        <div className="mt-0.5 flex flex-wrap gap-x-3 text-xs text-muted">
          <span>{t(('conn.m.' + c.method) as 'conn.m.role')}</span>
          {c.accountId && (
            <span>
              {t('conn.account')} <span className="font-mono">{c.accountId}</span>
            </span>
          )}
          <span>{c.regions === 'all' ? t('conn.regions') + ': all' : c.regions}</span>
          {c.parentId && <span>{t('org.via', { name: parentName || t('org.title') })}</span>}
          {c.lastCheck && <span>{t('conn.lastCheck', { date: f.relative(c.lastCheck) })}</span>}
        </div>
        {c.lastTest?.error && <p className="mt-1 line-clamp-2 text-xs text-error [overflow-wrap:anywhere]">{c.lastTest.error}</p>}
        {!c.lastTest?.error && c.lastTest?.caller && (
          <p className="mt-1 truncate text-xs text-muted" title={c.lastTest.caller}>
            {t('connections.caller')}{' '}
            <span className="font-mono" dir="ltr">
              {c.lastTest.caller}
            </span>
          </p>
        )}
        {!!c.lastTest?.denied && <p className="mt-0.5 text-xs text-warning">{t('connections.denied', { n: c.lastTest.denied })}</p>}
        {c.projects && (
          <div className="mt-1.5 flex flex-wrap items-center gap-1.5 text-xs">
            <span className="text-muted">{t('connections.usedBy')}</span>
            {c.projects.length === 0 && <span className="text-muted italic">{t('connections.unused')}</span>}
            {c.projects.map((p) => (
              <Link key={p.id} to={'/projects/' + p.id} className="rounded-md bg-surface-1 px-2 py-0.5 hover:text-primary">
                {p.name}
              </Link>
            ))}
          </div>
        )}
      </div>
      {write && (
        <div className="flex items-center gap-1">
          {c.method === 'role' && (
            <Button variant={c.roleArn ? 'text' : 'tonal'} size="sm" icon={<Wrench size={16} />} onClick={() => onSetup(c)}>
              {t('conn.setup')}
            </Button>
          )}
          <Button variant="outlined" size="sm" loading={testing} disabled={!testable(c)} onClick={() => onTest(c)}>
            {testing ? t('conn.testing') : t('conn.test')}
          </Button>
          <Menu
            trigger={(_, toggle) => (
              <IconButton label={t('common.more')} onClick={toggle}>
                <MoreVertical size={20} />
              </IconButton>
            )}
          >
            {(close) => (
              <>
                <MenuItem
                  icon={<Pencil size={18} />}
                  onClick={() => {
                    close()
                    onEdit(c)
                  }}
                >
                  {t('common.edit')}
                </MenuItem>
                {testable(c) && (
                  <MenuItem
                    icon={<Building2 size={18} />}
                    onClick={() => {
                      close()
                      onOrganization(c)
                    }}
                  >
                    {t('org.title')}
                  </MenuItem>
                )}
                <MenuItem
                  danger
                  icon={<Trash2 size={18} />}
                  onClick={() => {
                    close()
                    onDelete(c)
                  }}
                >
                  {t('common.delete')}
                </MenuItem>
              </>
            )}
          </Menu>
        </div>
      )}
    </li>
  )
}

/**
 * Connections with their status, last test and actions. Creating one in `createIn` (a space ID)
 * opens the form; a new role goes on to its setup, and every saved connection is tested.
 */
export function ConnectionList({
  items,
  canWrite,
  showSpace,
  createIn,
  onCreateDone,
  onChanged,
}: {
  items: ConnectionItem[]
  canWrite?: boolean
  showSpace?: boolean
  createIn?: string | null
  onCreateDone?: () => void
  onChanged: () => void
}) {
  const { t } = useI18n()
  const toast = useToast()
  const [editing, setEditing] = useState<Connection | null>(null)
  const [setup, setSetup] = useState<Connection | null>(null)
  const [deleting, setDeleting] = useState<Connection | null>(null)
  const [testing, setTesting] = useState('')
  const [result, setResult] = useState<{ conn: Connection; res: TestResult } | null>(null)
  const [org, setOrg] = useState<Connection | null>(null)
  const names = Object.fromEntries(items.map((c) => [c.id, c.name]))

  const test = async (c: Connection) => {
    setTesting(c.id)
    try {
      const res = await post<TestResult>('/connections/' + c.id + '/test')
      setResult({ conn: c, res })
      onChanged()
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setTesting('')
    }
  }

  const saved = (c: Connection, created: boolean) => {
    onChanged()
    if (created && c.method === 'role' && !c.roleArn) setSetup(c)
    else if (testable(c)) test(c)
  }

  return (
    <>
      {items.length > 0 && (
        <Card className="overflow-hidden">
          <ul className="divide-y divide-line/70">
            {items.map((c) => (
              <ConnectionRow
                key={c.id}
                c={c}
                write={c.canWrite ?? !!canWrite}
                showSpace={showSpace}
                testing={testing === c.id}
                parentName={c.parentId ? names[c.parentId] : undefined}
                onSetup={setSetup}
                onTest={test}
                onEdit={setEditing}
                onDelete={setDeleting}
                onOrganization={setOrg}
              />
            ))}
          </ul>
        </Card>
      )}
      {org && <OrganizationDialog conn={org} onClose={() => setOrg(null)} onChanged={onChanged} />}
      <ConnectionDialog
        open={editing !== null || !!createIn}
        spaceId={editing?.spaceId || createIn || ''}
        conn={editing || undefined}
        onClose={() => {
          setEditing(null)
          onCreateDone?.()
        }}
        onSaved={saved}
      />
      {setup && <RoleSetupDialog conn={setup} onClose={() => setSetup(null)} onEdit={() => (setEditing(setup), setSetup(null))} />}
      {result && <TestDialog conn={result.conn} res={result.res} onClose={() => setResult(null)} />}
      <Confirm
        open={!!deleting}
        onClose={() => setDeleting(null)}
        title={t('conn.deleteTitle')}
        text={t('conn.deleteText')}
        confirmLabel={t('common.delete')}
        onConfirm={async () => {
          try {
            await del('/connections/' + deleting!.id)
            onChanged()
          } catch (err) {
            toast(err instanceof ApiError && err.code === 'in_use' ? t('conn.inUse') : errorText(t, err), 'error')
          }
          setDeleting(null)
        }}
      />
    </>
  )
}

export function ConnectionDialog({ open, spaceId, conn, onClose, onSaved }: { open: boolean; spaceId: string; conn?: Connection; onClose: () => void; onSaved: (c: Connection, created: boolean) => void }) {
  const { t } = useI18n()
  const { me } = useSession()
  const features = me?.features
  const [method, setMethod] = useState<Connection['method']>('role')
  const [form, setForm] = useState({ name: '', roleArn: '', externalId: '', profile: '', accessKeyId: '', secretKey: '', regions: 'all' })
  const [costs, setCosts] = useState(false)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setMethod(conn?.method || 'role')
    setForm({
      name: conn?.name || '',
      roleArn: conn?.roleArn || '',
      externalId: conn?.externalId || '',
      profile: conn?.profile || '',
      accessKeyId: conn?.accessKeyId || '',
      secretKey: '',
      regions: conn?.regions || 'all',
    })
    setCosts(!!conn?.costs)
    setError('')
  }, [open, conn])

  const set = (k: keyof typeof form) => (e: { target: { value: string } }) => setForm((f) => ({ ...f, [k]: e.target.value }))
  const methods: { m: Connection['method']; show: boolean }[] = [
    { m: 'role', show: true },
    { m: 'keys', show: true },
    { m: 'profile', show: !!features?.profiles || conn?.method === 'profile' },
    { m: 'server', show: !!features?.serverIdentity || conn?.method === 'server' },
  ]

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const body = { ...form, method, costs }
      const c = conn ? await put<Connection>('/connections/' + conn.id, body) : await post<Connection>('/spaces/' + spaceId + '/connections', body)
      onClose()
      onSaved(c, !conn)
    } catch (err) {
      setError(errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open={open}
      onClose={onClose}
      wide
      title={conn ? t('conn.editTitle') : t('conn.new')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="conn-form" loading={busy}>
            {conn ? t('common.save') : t('common.create')}
          </Button>
        </>
      }
    >
      <form id="conn-form" onSubmit={submit} className="flex flex-col gap-5 pb-2">
        <TextField label={t('common.name')} required maxLength={80} value={form.name} onChange={set('name')} placeholder="Production" />
        <fieldset>
          <legend className="mb-2 text-[13px] font-medium text-muted">{t('conn.method')}</legend>
          <div className="grid gap-2 sm:grid-cols-2">
            {methods
              .filter((x) => x.show)
              .map(({ m }) => {
                const Icon = methodIcons[m]
                return (
                  <label
                    key={m}
                    className={cx(
                      'flex cursor-pointer gap-3 rounded-2xl border p-4 transition-colors',
                      method === m ? 'border-primary bg-primary-c/40' : 'border-line hover:bg-fg/4',
                    )}
                  >
                    <input type="radio" name="method" value={m} checked={method === m} onChange={() => setMethod(m)} className="sr-only" />
                    <Icon size={22} className={method === m ? 'text-primary' : 'text-muted'} />
                    <span className="min-w-0">
                      <span className="flex flex-wrap items-center gap-2 text-sm font-medium">
                        {t(('conn.m.' + m) as 'conn.m.role')}
                        {m === 'role' && <Badge tone="success">{t('conn.recommended')}</Badge>}
                      </span>
                      <span className="mt-1 block text-xs leading-relaxed text-muted">{t(('conn.m.' + m + '.d') as 'conn.m.role.d')}</span>
                    </span>
                  </label>
                )
              })}
          </div>
        </fieldset>
        {method === 'role' && (
          <>
            <TextField label={t('conn.roleArn')} value={form.roleArn} onChange={set('roleArn')} placeholder="arn:aws:iam::123456789012:role/ArchAnalyserReadOnly" hint={t('conn.roleArnHint')} dir="ltr" />
            <TextField label={t('conn.externalId') + ' (' + t('common.optional') + ')'} value={form.externalId} onChange={set('externalId')} hint={t('conn.externalIdHint')} dir="ltr" />
            {features?.profiles && (
              <TextField label={t('conn.profile') + ' (' + t('common.optional') + ')'} value={form.profile} onChange={set('profile')} dir="ltr" />
            )}
          </>
        )}
        {method === 'keys' && (
          <div className="grid gap-4 sm:grid-cols-2">
            <TextField label={t('conn.accessKeyId')} required value={form.accessKeyId} onChange={set('accessKeyId')} placeholder="AKIA…" autoComplete="off" dir="ltr" />
            <TextField
              label={t('conn.secretKey')}
              type="password"
              required={!conn?.hasSecret}
              value={form.secretKey}
              onChange={set('secretKey')}
              autoComplete="new-password"
              hint={conn?.hasSecret ? t('conn.secretKeep') : undefined}
              dir="ltr"
            />
          </div>
        )}
        {method === 'profile' && <TextField label={t('conn.profile')} required value={form.profile} onChange={set('profile')} dir="ltr" />}
        <TextField label={t('conn.regions')} value={form.regions} onChange={set('regions')} hint={t('conn.regionsHint')} dir="ltr" />
        <Switch checked={costs} onChange={setCosts} label={t('conn.costs')} hint={t('conn.costsHint')} />
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

interface SetupInfo {
  externalId: string
  trustedPrincipal: string
  identityError: string
  managedPolicies: string[]
  extraActions: string[]
  trustPolicy: string
  permissionsPolicy: string
  cloudformation: string
  cli: string
}

export function RoleSetupDialog({ conn, onClose, onEdit }: { conn: Connection; onClose: () => void; onEdit: () => void }) {
  const { t } = useI18n()
  const [info, setInfo] = useState<SetupInfo | null>(null)
  const [error, setError] = useState('')
  useEffect(() => {
    get<SetupInfo>('/connections/' + conn.id + '/setup')
      .then(setInfo)
      .catch((err) => setError(errorText(t, err)))
  }, [conn.id, t])

  const download = () => {
    if (!info) return
    const blob = new Blob([info.cloudformation], { type: 'application/x-yaml' })
    const a = document.createElement('a')
    a.href = URL.createObjectURL(blob)
    a.download = 'archanalyser-role.yaml'
    a.click()
    URL.revokeObjectURL(a.href)
  }

  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={t('conn.setupTitle')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.close')}
          </Button>
          <Button variant="tonal" icon={<Pencil size={16} />} onClick={onEdit}>
            {t('conn.roleArn')}
          </Button>
        </>
      }
    >
      {error && <Alert tone="error">{error}</Alert>}
      {!info ? (
        !error && (
          <div className="flex justify-center py-10 text-primary">
            <Spinner />
          </div>
        )
      ) : (
        <div className="flex flex-col gap-5 pb-2 text-sm">
          <p className="leading-relaxed text-muted">{t('conn.setupIntro')}</p>
          <ol className="flex flex-col gap-2">
            {[t('conn.setupStep1'), t('conn.setupStep2'), t('conn.setupStep3')].map((s, i) => (
              <li key={i} className="flex gap-3">
                <span className="flex size-6 shrink-0 items-center justify-center rounded-full bg-primary-c text-xs font-medium text-on-primary-c">{i + 1}</span>
                <span className="pt-0.5">{s}</span>
              </li>
            ))}
          </ol>
          <div>
            <Button icon={<Download size={18} />} onClick={download}>
              {t('conn.downloadTemplate')}
            </Button>
          </div>
          <CopyField label={t('conn.externalId')} value={info.externalId} />
          {info.trustedPrincipal ? <CopyField label={t('conn.trusted')} value={info.trustedPrincipal} /> : <Alert tone="warning">{t('conn.trustedMissing')}</Alert>}
          <CopyField label={t('conn.cli')} value={info.cli} multiline wrap />
          <details className="rounded-2xl bg-surface-1 px-4 py-3">
            <summary className="cursor-pointer font-medium">{t('conn.trustPolicy')}</summary>
            <div className="mt-3">
              <CopyField value={info.trustPolicy} multiline />
            </div>
          </details>
          <details className="rounded-2xl bg-surface-1 px-4 py-3">
            <summary className="cursor-pointer font-medium">{t('conn.permissions')}</summary>
            <p className="mt-3 text-muted">{t('conn.permissionsText', { policies: (info.managedPolicies ?? []).map((a) => a.split('/').pop()).join(' + ') })}</p>
            <ul className="mt-2 flex flex-wrap gap-1">
              {(info.extraActions ?? []).map((a) => (
                <li key={a}>
                  <code className="rounded-md bg-surface px-1.5 py-0.5 font-mono text-xs" dir="ltr">
                    {a}
                  </code>
                </li>
              ))}
            </ul>
          </details>
        </div>
      )}
    </Dialog>
  )
}

export function TestDialog({ conn, res, onClose }: { conn: Connection; res: TestResult; onClose: () => void }) {
  const { t } = useI18n()
  return (
    <Dialog
      open
      onClose={onClose}
      wide
      title={conn.name}
      actions={
        <Button variant="text" onClick={onClose}>
          {t('common.close')}
        </Button>
      }
    >
      <div className="flex flex-col gap-4 pb-2">
        {res.error ? (
          <Alert tone="error">{res.error}</Alert>
        ) : (
          <Alert tone={res.denied ? 'warning' : 'success'}>
            {t('conn.testOk', { caller: res.caller, account: res.account })}
            {res.denied > 0 && <div className="mt-1">{t('conn.testDenied', { n: res.denied })}</div>}
          </Alert>
        )}
        {res.probes.length > 0 && <ProbeList t={t} probes={res.probes} />}
      </div>
    </Dialog>
  )
}

function ProbeList({ t, probes }: { t: TFunc; probes: TestResult['probes'] }) {
  return (
    <ul className="divide-y divide-line/70 rounded-2xl border border-line/70">
      {probes.map((p) => (
        <li key={p.action} className="flex items-start gap-3 px-4 py-3">
          {p.ok ? (
            <CheckCircle2 size={20} className="mt-0.5 shrink-0 text-success" />
          ) : p.denied ? (
            <XCircle size={20} className="mt-0.5 shrink-0 text-error" />
          ) : (
            <CircleAlert size={20} className="mt-0.5 shrink-0 text-warning" />
          )}
          <div className="min-w-0 flex-1">
            <div className="flex flex-wrap items-center gap-2">
              <code className="font-mono text-[13px]" dir="ltr">
                {p.action}
              </code>
              <span className="text-xs text-muted">{p.ok ? t('conn.probe.ok') : p.denied ? t('conn.probe.denied') : t('conn.probe.error')}</span>
            </div>
            <p className="mt-0.5 text-xs leading-relaxed text-muted">{p.text}</p>
            {!p.ok && !p.denied && p.error && <p className="mt-0.5 text-xs text-error">{p.error}</p>}
          </div>
        </li>
      ))}
    </ul>
  )
}

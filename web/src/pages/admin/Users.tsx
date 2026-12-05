import { useCallback, useEffect, useMemo, useState, type FormEvent } from 'react'
import { Bot, Code2, Globe, KeyRound, Link2, LogOut, Pencil, Power, ShieldCheck, ShieldOff, Trash2, UserPlus, X } from 'lucide-react'
import { ApiError, del, get, post, put, type Role, type Space, type User } from '../../lib/api'
import { LANGS, useFormat, useI18n } from '../../lib/i18n'
import { errorText, useMe, useToast } from '../../lib/session'
import { Alert, Avatar, Badge, Button, Card, Checkbox, Confirm, CopyField, Dialog, IconButton, PageHeader, Pagination, Select, Skeleton, Switch, TextField, type Tone } from '../../components/ui'

const ROLES: Role[] = ['admin', 'architect', 'reader', 'support']
const PAGE = 25
const roleTone: Record<Role, Tone> = { admin: 'primary', architect: 'success', reader: 'neutral', support: 'warning' }

type Filters = { name: string; role: string; email: string; status: string; mfa: string; space: string }
const noFilters: Filters = { name: '', role: '', email: '', status: '', mfa: '', space: '' }
const statusOf = (u: User) => (u.disabled ? 'disabled' : u.pending ? 'pending' : 'active')
// administrators and support see every space
const seesAll = (role: Role) => role === 'admin' || role === 'support'

export function UsersPage() {
  const me = useMe()
  const { t } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [users, setUsers] = useState<User[] | null>(null)
  const [spaces, setSpaces] = useState<Space[]>([])
  const [filters, setFilters] = useState<Filters>(noFilters)
  const [page, setPage] = useState(0)
  const [inviting, setInviting] = useState(false)
  const [editing, setEditing] = useState<User | null>(null)
  const [link, setLink] = useState<{ link: string; sent: boolean; kind: string; email: string } | null>(null)
  const [confirm, setConfirm] = useState<{ user: User; action: 'delete' | 'mfa' } | null>(null)
  const isAdmin = me.user.role === 'admin'

  const load = useCallback(() => {
    get<User[]>('/admin/users')
      .then(setUsers)
      .catch(() => setUsers([]))
  }, [])
  useEffect(load, [load])
  useEffect(() => {
    get<Space[]>('/spaces')
      .then(setSpaces)
      .catch(() => {})
  }, [])

  const setFilter = (k: keyof Filters, v: string) => {
    setFilters((x) => ({ ...x, [k]: v }))
    setPage(0)
  }
  const filtered = useMemo(() => {
    const has = (v: string, q: string) => v.toLowerCase().includes(q.trim().toLowerCase())
    return (users || []).filter(
      (u) =>
        (!filters.name || has(u.name, filters.name)) &&
        (!filters.role || u.role === filters.role) &&
        (!filters.email || has(u.email, filters.email)) &&
        (!filters.status || statusOf(u) === filters.status) &&
        (!filters.mfa || (filters.mfa === 'on') === u.mfa) &&
        (!filters.space || (filters.space === '-' ? !u.spaces?.length && !seesAll(u.role) : !!u.spaces?.some((s) => s.id === filters.space))),
    )
  }, [users, filters])
  const filtering = Object.values(filters).some(Boolean)

  const action = async (fn: () => Promise<unknown>, ok?: string) => {
    try {
      await fn()
      if (ok) toast(ok, 'success')
      load()
    } catch (err) {
      toast(err instanceof ApiError && err.code === 'last_admin' ? t('users.lastAdmin') : errorText(t, err), 'error')
    }
  }

  const sendLink = async (u: User) => {
    try {
      const r = await post<{ link: string; sent: boolean; kind: string }>('/admin/users/' + u.id + '/link')
      setLink({ ...r, email: u.email })
    } catch (err) {
      toast(errorText(t, err), 'error')
    }
  }

  const canManage = (u: User) => isAdmin || u.role === 'reader' || u.role === 'support'
  const cell = 'h-8 w-full min-w-0 rounded-lg border border-line bg-surface px-2 text-xs font-normal text-fg'

  return (
    <div className="aa-enter">
      <PageHeader
        title={t('users.title')}
        subtitle={users ? t('users.count', { n: f.number(users.length) }) : undefined}
        actions={
          isAdmin && (
            <Button icon={<UserPlus size={18} />} onClick={() => setInviting(true)}>
              {t('users.add')}
            </Button>
          )
        }
      />
      {!users ? (
        <Skeleton className="h-60" />
      ) : (
        <Card className="overflow-hidden">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[1100px] text-sm">
              <thead>
                <tr className="border-b border-line/70 text-xs text-muted">
                  <th className="px-4 py-3 text-start font-medium">{t('common.name')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('common.role')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('common.email')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('common.status')}</th>
                  <th className="px-3 py-3 text-start font-medium">{t('users.spaces')}</th>
                  <th className="px-3 py-3 text-start font-medium" title={t('users.lastActivityHint')}>
                    {t('users.lastActivity')}
                  </th>
                  <th className="px-3 py-3 text-end font-medium">{t('common.actions')}</th>
                </tr>
                <tr className="border-b border-line/70 bg-surface-1">
                  <th className="px-4 py-2 font-normal">
                    <input className={cell} value={filters.name} onChange={(e) => setFilter('name', e.target.value)} placeholder={t('common.all')} aria-label={t('common.name')} />
                  </th>
                  <th className="px-3 py-2 font-normal">
                    <select className={cell} value={filters.role} onChange={(e) => setFilter('role', e.target.value)} aria-label={t('common.role')}>
                      <option value="">{t('common.all')}</option>
                      {ROLES.map((r) => (
                        <option key={r} value={r}>
                          {t(('role.' + r) as 'role.admin')}
                        </option>
                      ))}
                    </select>
                  </th>
                  <th className="px-3 py-2 font-normal">
                    <input className={cell} value={filters.email} onChange={(e) => setFilter('email', e.target.value)} placeholder={t('common.all')} aria-label={t('common.email')} />
                  </th>
                  <th className="px-3 py-2 font-normal">
                    <div className="flex flex-col gap-1">
                      <select className={cell} value={filters.status} onChange={(e) => setFilter('status', e.target.value)} aria-label={t('common.status')}>
                        <option value="">{t('common.all')}</option>
                        <option value="active">{t('users.active')}</option>
                        <option value="pending">{t('users.pending')}</option>
                        <option value="disabled">{t('users.disabledStatus')}</option>
                      </select>
                      <select className={cell} value={filters.mfa} onChange={(e) => setFilter('mfa', e.target.value)} aria-label={t('users.mfa')}>
                        <option value="">{t('users.mfaAny')}</option>
                        <option value="on">{t('users.mfaOn')}</option>
                        <option value="off">{t('users.mfaOff')}</option>
                      </select>
                    </div>
                  </th>
                  <th className="px-3 py-2 font-normal">
                    <select className={cell} value={filters.space} onChange={(e) => setFilter('space', e.target.value)} aria-label={t('users.spaces')}>
                      <option value="">{t('common.all')}</option>
                      <option value="-">{t('users.noSpace')}</option>
                      {spaces.map((s) => (
                        <option key={s.id} value={s.id}>
                          {s.name}
                        </option>
                      ))}
                    </select>
                  </th>
                  <th className="px-3 py-2" />
                  <th className="px-3 py-2 text-end font-normal">
                    {filtering && (
                      <button
                        type="button"
                        onClick={() => (setFilters(noFilters), setPage(0))}
                        className="inline-flex items-center gap-1 rounded-full px-2 py-1 text-xs font-medium text-primary hover:bg-primary/8"
                      >
                        <X size={14} /> {t('common.reset')}
                      </button>
                    )}
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-line/60">
                {filtered.slice(page * PAGE, (page + 1) * PAGE).map((u) => (
                  <tr key={u.id} className="hover:bg-fg/3">
                    <td className="px-4 py-2.5">
                      <div className="flex items-center gap-3">
                        <Avatar name={u.name} email={u.email} size={32} />
                        <span className="min-w-0 truncate font-medium">
                          {u.name || '—'} {u.id === me.user.id && <span className="font-normal text-muted">({t('users.you')})</span>}
                        </span>
                      </div>
                    </td>
                    <td className="px-3 py-2.5">
                      <Badge tone={roleTone[u.role]}>{t(('role.' + u.role) as 'role.admin')}</Badge>
                    </td>
                    <td className="max-w-60 truncate px-3 py-2.5 text-muted" title={u.email}>
                      {u.email}
                    </td>
                    <td className="px-3 py-2.5">
                      <div className="flex items-center gap-2">
                        {u.disabled ? <Badge tone="error">{t('users.disabledStatus')}</Badge> : u.pending ? <Badge tone="warning">{t('users.pending')}</Badge> : <Badge tone="success">{t('users.active')}</Badge>}
                        <span title={u.mfa ? t('users.mfaOn') : t('users.mfaOff')}>{u.mfa ? <ShieldCheck size={16} className="text-success" /> : <ShieldOff size={16} className="text-muted" />}</span>
                      </div>
                    </td>
                    <td className="px-3 py-2.5">
                      <SpacesCell user={u} />
                    </td>
                    <td className="px-3 py-2.5">
                      <ActivityCell user={u} />
                    </td>
                    <td className="px-2 py-1.5">
                      {canManage(u) && (
                        <div className="flex justify-end">
                          {isAdmin && (
                            <IconButton className="size-8!" label={t('common.edit')} onClick={() => setEditing(u)}>
                              <Pencil size={16} />
                            </IconButton>
                          )}
                          {isAdmin && u.id !== me.user.id && (
                            <IconButton
                              className="size-8! text-warning"
                              label={u.disabled ? t('users.enable') : t('users.disableAction')}
                              onClick={() => action(() => put('/admin/users/' + u.id, { name: u.name, role: u.role, disabled: !u.disabled }), u.disabled ? t('users.enabledToast') : t('users.disabledToast'))}
                            >
                              <Power size={16} />
                            </IconButton>
                          )}
                          <IconButton className="size-8!" label={u.pending ? t('users.resendInvite') : t('users.resetLink')} onClick={() => sendLink(u)}>
                            {u.pending ? <Link2 size={16} /> : <KeyRound size={16} />}
                          </IconButton>
                          <IconButton className="size-8!" label={t('users.revoke')} onClick={() => action(() => post('/admin/users/' + u.id + '/revoke-sessions'), t('users.revoked'))}>
                            <LogOut size={16} />
                          </IconButton>
                          {u.mfa && (
                            <IconButton className="size-8!" label={t('users.resetMfa')} onClick={() => setConfirm({ user: u, action: 'mfa' })}>
                              <ShieldOff size={16} />
                            </IconButton>
                          )}
                          {isAdmin && u.id !== me.user.id && (
                            <IconButton className="size-8! hover:text-error" label={t('common.delete')} onClick={() => setConfirm({ user: u, action: 'delete' })}>
                              <Trash2 size={16} />
                            </IconButton>
                          )}
                        </div>
                      )}
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
          {filtered.length === 0 && <p className="py-10 text-center text-sm text-muted">{t('users.none')}</p>}
          <Pagination page={page} total={filtered.length} size={PAGE} onChange={setPage} />
        </Card>
      )}
      {inviting && (
        <InviteDialog
          spaces={spaces}
          onClose={() => setInviting(false)}
          onDone={(r) => {
            setInviting(false)
            setLink(r)
            load()
          }}
        />
      )}
      {editing && <EditUserDialog user={editing} spaces={spaces} onClose={() => setEditing(null)} onSaved={load} />}
      <Dialog
        open={!!link}
        onClose={() => setLink(null)}
        title={link?.kind === 'reset' ? t('users.resetLink') : t('users.inviteDone')}
        actions={<Button onClick={() => setLink(null)}>{t('common.close')}</Button>}
      >
        {link && (
          <div className="flex flex-col gap-4 pb-2">
            {link.kind === 'reset' ? (
              <p className="text-sm text-muted">{t('users.resetLinkText')}</p>
            ) : (
              <Alert tone={link.sent ? 'success' : 'warning'}>{link.sent ? t('users.mailSent', { email: link.email }) : t('users.mailNotSent')}</Alert>
            )}
            <CopyField value={link.link} />
          </div>
        )}
      </Dialog>
      <Confirm
        open={!!confirm}
        onClose={() => setConfirm(null)}
        title={confirm?.action === 'delete' ? t('users.deleteTitle', { email: confirm.user.email }) : t('users.resetMfa')}
        text={confirm?.action === 'delete' ? t('users.deleteText') : t('users.resetMfaText')}
        confirmLabel={confirm?.action === 'delete' ? t('common.delete') : t('common.confirm')}
        onConfirm={() => {
          const c = confirm!
          setConfirm(null)
          action(() => (c.action === 'delete' ? del('/admin/users/' + c.user.id) : post('/admin/users/' + c.user.id + '/reset-mfa')))
        }}
      />
    </div>
  )
}

function SpacesCell({ user }: { user: User }) {
  const { t } = useI18n()
  if (seesAll(user.role)) return <span className="text-xs text-muted">{t('users.allSpaces')}</span>
  const sp = user.spaces || []
  if (!sp.length) return <span className="text-xs text-muted italic">{t('users.noSpace')}</span>
  return (
    <div className="flex flex-wrap gap-1">
      {sp.slice(0, 2).map((s) => (
        <span key={s.id} className="max-w-32 truncate rounded-md bg-surface-2 px-1.5 py-0.5 text-xs" title={s.name}>
          {s.name}
        </span>
      ))}
      {sp.length > 2 && (
        <span className="px-1 py-0.5 text-xs text-muted" title={sp.slice(2).map((s) => s.name).join(', ')}>
          +{sp.length - 2}
        </span>
      )}
    </div>
  )
}

const channels = [
  { key: 'web', icon: Globe, color: 'text-primary' },
  { key: 'api', icon: Code2, color: 'text-[var(--edge-access)]' },
  { key: 'mcp', icon: Bot, color: 'text-success' },
] as const

/** Last use of the interface, the API and the MCP server, newest first. */
function ActivityCell({ user }: { user: User }) {
  const { t } = useI18n()
  const f = useFormat()
  const at = { web: user.lastWeb || user.lastLogin, api: user.lastApi, mcp: user.lastMcp }
  const used = channels.filter((c) => at[c.key]).sort((a, b) => (at[b.key]! > at[a.key]! ? 1 : -1))
  if (!used.length) return <span className="text-xs text-muted">{t('common.never')}</span>
  return (
    <div className="flex flex-col gap-0.5 text-xs">
      {used.map(({ key, icon: Icon, color }) => (
        <span key={key} className="flex items-center gap-1.5 whitespace-nowrap" title={t(('users.channel.' + key) as 'users.channel.web') + ' · ' + f.dateTime(at[key]!)}>
          <Icon size={14} className={color} />
          {f.relative(at[key]!)}
        </span>
      ))}
    </div>
  )
}

function SpacesPicker({ role, spaces, chosen, onChange }: { role: Role; spaces: Space[]; chosen: string[]; onChange: (ids: string[]) => void }) {
  const { t } = useI18n()
  return (
    <fieldset>
      <legend className="mb-1 text-[13px] font-medium text-muted">{t('users.spaces')}</legend>
      <p className="mb-2 text-xs leading-relaxed text-muted">{seesAll(role) ? t('users.spacesAll') : t('users.spacesHint')}</p>
      {spaces.length === 0 ? (
        <p className="text-sm text-muted">{t('users.spacesNone')}</p>
      ) : (
        <div className="grid gap-x-4 sm:grid-cols-2">
          {spaces.map((s) => (
            <Checkbox key={s.id} checked={chosen.includes(s.id)} onChange={(on) => onChange(on ? [...chosen, s.id] : chosen.filter((x) => x !== s.id))} label={s.name} />
          ))}
        </div>
      )}
    </fieldset>
  )
}

function RolePicker({ value, onChange }: { value: Role; onChange: (r: Role) => void }) {
  const { t } = useI18n()
  return (
    <fieldset>
      <legend className="mb-2 text-[13px] font-medium text-muted">{t('common.role')}</legend>
      <div className="flex flex-col gap-1">
        {ROLES.map((r) => (
          <label key={r} className={'flex cursor-pointer items-start gap-3 rounded-2xl border px-4 py-3 ' + (value === r ? 'border-primary bg-primary-c/40' : 'border-line hover:bg-fg/4')}>
            <input type="radio" name="role" checked={value === r} onChange={() => onChange(r)} className="mt-1 accent-[var(--primary)]" />
            <span>
              <span className="block text-sm font-medium">{t(('role.' + r) as 'role.admin')}</span>
              <span className="block text-xs text-muted">{t(('role.' + r + '.help') as 'role.admin.help')}</span>
            </span>
          </label>
        ))}
      </div>
    </fieldset>
  )
}

function InviteDialog({ spaces, onClose, onDone }: { spaces: Space[]; onClose: () => void; onDone: (r: { link: string; sent: boolean; kind: string; email: string }) => void }) {
  const { t, lang } = useI18n()
  const [email, setEmail] = useState('')
  const [name, setName] = useState('')
  const [role, setRole] = useState<Role>('reader')
  const [userLang, setUserLang] = useState<string>(lang)
  const [chosen, setChosen] = useState<string[]>([])
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const r = await post<{ link: string; sent: boolean }>('/admin/users', { email, name, role, lang: userLang, spaces: chosen })
      onDone({ ...r, kind: 'invite', email })
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'conflict' ? t('users.exists') : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={t('users.newUser')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="invite-form" loading={busy}>
            {t('users.invite')}
          </Button>
        </>
      }
    >
      <form id="invite-form" onSubmit={submit} className="flex flex-col gap-4 pb-2">
        <p className="text-sm leading-relaxed text-muted">{t('users.newUserText')}</p>
        <div className="grid gap-4 sm:grid-cols-2">
          <TextField label={t('common.email')} type="email" required value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="off" />
          <TextField label={t('common.name') + ' (' + t('common.optional') + ')'} value={name} onChange={(e) => setName(e.target.value)} autoComplete="off" />
        </div>
        <Select label={t('common.language')} value={userLang} onChange={(e) => setUserLang(e.target.value)}>
          {LANGS.map((l) => (
            <option key={l.code} value={l.code}>
              {l.name}
            </option>
          ))}
        </Select>
        <RolePicker value={role} onChange={setRole} />
        <SpacesPicker role={role} spaces={spaces} chosen={chosen} onChange={setChosen} />
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

function EditUserDialog({ user, spaces, onClose, onSaved }: { user: User; spaces: Space[]; onClose: () => void; onSaved: () => void }) {
  const { t } = useI18n()
  const [name, setName] = useState(user.name)
  const [role, setRole] = useState<Role>(user.role)
  const [active, setActive] = useState(!user.disabled)
  const [chosen, setChosen] = useState<string[]>((user.spaces || []).map((s) => s.id))
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await put('/admin/users/' + user.id, { name, role, disabled: !active, spaces: chosen })
      onClose()
      onSaved()
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'last_admin' ? t('users.lastAdmin') : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={t('users.editTitle')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="edit-user" loading={busy}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <form id="edit-user" onSubmit={submit} className="flex flex-col gap-4 pb-2">
        <div className="text-sm text-muted">{user.email}</div>
        <TextField label={t('common.name')} value={name} onChange={(e) => setName(e.target.value)} />
        <RolePicker value={role} onChange={setRole} />
        <SpacesPicker role={role} spaces={spaces} chosen={chosen} onChange={setChosen} />
        <Switch checked={active} onChange={setActive} label={t('users.active')} hint={!active ? t('users.inactiveHint') : undefined} />
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

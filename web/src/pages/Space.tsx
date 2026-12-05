import { useCallback, useEffect, useState, type FormEvent } from 'react'
import { Boxes, Cable, MoreVertical, Pencil, Plus, Trash2, UserPlus, Users } from 'lucide-react'
import { del, get, post, put, type Connection, type Project, type Space, type User } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Link, match, useRouter } from '../lib/router'
import { errorText, useMe, useToast } from '../lib/session'
import { ProjectCard } from '../components/project'
import { ConnectionList } from '../components/connections'
import { AccountsMapTab } from '../components/AccountsMap'
import { scopeLabel } from '../lib/explorer'
import {
  Alert,
  Avatar,
  Badge,
  Button,
  Card,
  Confirm,
  Dialog,
  EmptyState,
  IconButton,
  Menu,
  MenuItem,
  PageHeader,
  Select,
  Skeleton,
  Tabs,
  TextArea,
  TextField,
} from '../components/ui'

type Tab = 'projects' | 'connections' | 'members' | 'map'

export function SpacePage() {
  const { path, navigate, search } = useRouter()
  const id = match('/spaces/:id', path)!.id
  const { t } = useI18n()
  const toast = useToast()
  const [data, setData] = useState<{ space: Space; canWrite: boolean } | null>(null)
  const [missing, setMissing] = useState(false)
  const [tab, setTab] = useState<Tab>((search.get('tab') as Tab) || 'projects')
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [busy, setBusy] = useState(false)

  const load = useCallback(() => {
    get<{ space: Space; canWrite: boolean }>('/spaces/' + id)
      .then(setData)
      .catch(() => setMissing(true))
  }, [id])
  useEffect(load, [load])

  const changeTab = (v: Tab) => {
    setTab(v)
    navigate('/spaces/' + id + (v === 'projects' ? '' : '?tab=' + v), { replace: true })
  }

  if (missing) return <EmptyState icon={<Boxes size={28} />} title={t('common.notFound')} />
  if (!data) return <Skeleton className="mt-4 h-40" />
  const { space, canWrite } = data

  return (
    <div className="aa-enter">
      <PageHeader
        eyebrow={<Link to="/spaces" className="hover:underline">{t('spaces.title')}</Link>}
        title={space.name}
        subtitle={space.description}
        actions={
          canWrite && (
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
                      setEditing(true)
                    }}
                  >
                    {t('spaces.edit')}
                  </MenuItem>
                  <MenuItem
                    danger
                    icon={<Trash2 size={18} />}
                    onClick={() => {
                      close()
                      setDeleting(true)
                    }}
                  >
                    {t('common.delete')}
                  </MenuItem>
                </>
              )}
            </Menu>
          )
        }
      />
      <Tabs<Tab>
        value={tab}
        onChange={changeTab}
        items={[
          { value: 'projects', label: t('space.projects'), count: space.projects },
          { value: 'map', label: t('space.map') },
          { value: 'connections', label: t('space.connections') },
          { value: 'members', label: t('space.members'), count: space.members },
        ]}
      />
      <div className="mt-6">
        {tab === 'projects' && <ProjectsTab space={space} canWrite={canWrite} onChange={load} />}
        {tab === 'map' && <AccountsMapTab spaceId={space.id} onProjects={() => changeTab('projects')} />}
        {tab === 'connections' && <ConnectionsTab space={space} canWrite={canWrite} />}
        {tab === 'members' && <MembersTab space={space} canWrite={canWrite} onChange={load} />}
      </div>
      <SpaceEditDialog open={editing} space={space} onClose={() => setEditing(false)} onSaved={load} />
      <Confirm
        open={deleting}
        onClose={() => setDeleting(false)}
        title={t('spaces.deleteTitle')}
        text={t('spaces.deleteText')}
        confirmLabel={t('common.delete')}
        busy={busy}
        onConfirm={async () => {
          setBusy(true)
          try {
            await del('/spaces/' + space.id)
            navigate('/spaces', { replace: true })
          } catch (err) {
            toast(errorText(t, err), 'error')
          } finally {
            setBusy(false)
          }
        }}
      />
    </div>
  )
}

function SpaceEditDialog({ open, space, onClose, onSaved }: { open: boolean; space: Space; onClose: () => void; onSaved: () => void }) {
  const { t } = useI18n()
  const [name, setName] = useState(space.name)
  const [description, setDescription] = useState(space.description)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  useEffect(() => {
    if (open) {
      setName(space.name)
      setDescription(space.description)
      setError('')
    }
  }, [open, space])
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    try {
      await put('/spaces/' + space.id, { name, description })
      onClose()
      onSaved()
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
      title={t('spaces.edit')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="edit-space" loading={busy}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <form id="edit-space" onSubmit={submit} className="flex flex-col gap-4 pb-2">
        <TextField label={t('common.name')} required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} />
        <TextArea label={t('common.description')} value={description} onChange={(e) => setDescription(e.target.value)} rows={3} />
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

function ProjectsTab({ space, canWrite, onChange }: { space: Space; canWrite: boolean; onChange: () => void }) {
  const { t } = useI18n()
  const { navigate } = useRouter()
  const [projects, setProjects] = useState<Project[] | null>(null)
  const [creating, setCreating] = useState(false)
  const load = useCallback(() => {
    get<Project[]>('/projects?space=' + space.id)
      .then(setProjects)
      .catch(() => setProjects([]))
  }, [space.id])
  useEffect(load, [load])
  if (!projects) return <Skeleton className="h-36" />
  return (
    <>
      {canWrite && projects.length > 0 && (
        <div className="mb-4 flex justify-end">
          <Button icon={<Plus size={18} />} onClick={() => setCreating(true)}>
            {t('projects.new')}
          </Button>
        </div>
      )}
      {projects.length === 0 ? (
        <Card>
          <EmptyState
            icon={<Boxes size={28} />}
            title={t('projects.empty')}
            text={t('onboard.s3d')}
            action={
              canWrite && (
                <Button icon={<Plus size={18} />} onClick={() => setCreating(true)}>
                  {t('projects.new')}
                </Button>
              )
            }
          />
        </Card>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {projects.map((p) => (
            <ProjectCard key={p.id} project={p} onFavorite={load} />
          ))}
        </div>
      )}
      <ProjectDialog
        open={creating}
        spaceId={space.id}
        onClose={() => setCreating(false)}
        onSaved={(p) => {
          onChange()
          navigate('/projects/' + p.id)
        }}
      />
    </>
  )
}

export function ProjectDialog({ open, spaceId, project, onClose, onSaved }: { open: boolean; spaceId: string; project?: Project; onClose: () => void; onSaved: (p: Project) => void }) {
  const { t } = useI18n()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [tags, setTags] = useState('')
  const [connectionId, setConnectionId] = useState('')
  const [connections, setConnections] = useState<Connection[] | null>(null)
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    if (!open) return
    setName(project?.name || '')
    setDescription(project?.description || '')
    setTags(project?.tags.join(', ') || '')
    setConnectionId(project?.connectionId || '')
    setError('')
    get<Connection[]>('/spaces/' + spaceId + '/connections')
      .then((cs) => {
        setConnections(cs)
        if (!project && cs.length > 0) setConnectionId(cs[0].id)
      })
      .catch(() => setConnections([]))
  }, [open, project, spaceId])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    const body = {
      name,
      description,
      tags: tags
        .split(',')
        .map((s) => s.trim())
        .filter(Boolean),
      connectionId,
      scope: project?.scope || { kind: 'all' },
    }
    try {
      const p = project ? await put<Project>('/projects/' + project.id, body) : await post<Project>('/spaces/' + spaceId + '/projects', body)
      onClose()
      onSaved(p)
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
      title={project ? t('projects.editTitle') : t('projects.createTitle')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="project-form" loading={busy}>
            {project ? t('common.save') : t('common.create')}
          </Button>
        </>
      }
    >
      <form id="project-form" onSubmit={submit} className="flex flex-col gap-4 pb-2">
        <TextField label={t('common.name')} required maxLength={100} value={name} onChange={(e) => setName(e.target.value)} />
        <TextArea label={t('common.description') + ' (' + t('common.optional') + ')'} value={description} onChange={(e) => setDescription(e.target.value)} rows={2} />
        <TextField label={t('projects.tags')} value={tags} onChange={(e) => setTags(e.target.value)} hint={t('projects.tagsHint')} />
        {connections && connections.length === 0 ? (
          <Alert tone="warning">{t('projects.noConnection')}</Alert>
        ) : (
          <Select label={t('projects.connection')} value={connectionId} onChange={(e) => setConnectionId(e.target.value)}>
            {connections?.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name}
                {c.accountId ? ' · ' + c.accountId : ''}
              </option>
            ))}
          </Select>
        )}
        <div>
          <div className="mb-1 text-[13px] font-medium text-muted">{t('projects.scope')}</div>
          <div className="text-sm">{scopeLabel(t, project?.scope || { kind: 'all' })}</div>
          <p className="mt-1 text-xs text-muted">{project?.lastScan ? t('projects.scopeExplorer') : t('projects.scopeLater')}</p>
        </div>
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

// Connections.

function ConnectionsTab({ space, canWrite }: { space: Space; canWrite: boolean }) {
  const { t } = useI18n()
  const [conns, setConns] = useState<Connection[] | null>(null)
  const [creating, setCreating] = useState(false)

  const load = useCallback(() => {
    get<Connection[]>('/spaces/' + space.id + '/connections')
      .then(setConns)
      .catch(() => setConns([]))
  }, [space.id])
  useEffect(load, [load])

  if (!conns) return <Skeleton className="h-36" />
  return (
    <>
      {canWrite && conns.length > 0 && (
        <div className="mb-4 flex justify-end">
          <Button icon={<Plus size={18} />} onClick={() => setCreating(true)}>
            {t('conn.new')}
          </Button>
        </div>
      )}
      {conns.length === 0 && (
        <Card>
          <EmptyState
            icon={<Cable size={28} />}
            title={t('conn.empty')}
            text={t('onboard.s2d')}
            action={
              canWrite && (
                <Button icon={<Plus size={18} />} onClick={() => setCreating(true)}>
                  {t('conn.new')}
                </Button>
              )
            }
          />
        </Card>
      )}
      <ConnectionList items={conns} canWrite={canWrite} createIn={creating ? space.id : null} onCreateDone={() => setCreating(false)} onChanged={load} />
    </>
  )
}

// Members.

function MembersTab({ space, canWrite, onChange }: { space: Space; canWrite: boolean; onChange: () => void }) {
  const { t } = useI18n()
  const me = useMe()
  const toast = useToast()
  const [members, setMembers] = useState<User[] | null>(null)
  const [adding, setAdding] = useState(false)
  const [removing, setRemoving] = useState<User | null>(null)
  const load = useCallback(() => {
    get<User[]>('/spaces/' + space.id + '/members')
      .then(setMembers)
      .catch(() => setMembers([]))
  }, [space.id])
  useEffect(load, [load])
  if (!members) return <Skeleton className="h-36" />
  return (
    <>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-3">
        <p className="max-w-2xl text-sm text-muted">{t('members.hint')}</p>
        {canWrite && (
          <Button icon={<UserPlus size={18} />} onClick={() => setAdding(true)}>
            {t('members.add')}
          </Button>
        )}
      </div>
      <Card className="divide-y divide-line/70 overflow-hidden">
        {members.length === 0 && <EmptyState icon={<Users size={28} />} title={t('members.none')} />}
        {members.map((u) => (
          <div key={u.id} className="flex items-center gap-3 px-5 py-3">
            <Avatar name={u.name} email={u.email} size={36} />
            <div className="min-w-0 flex-1">
              <div className="truncate text-sm font-medium">
                {u.name || u.email} {u.id === me.user.id && <span className="text-muted">({t('users.you')})</span>}
              </div>
              <div className="truncate text-xs text-muted">{u.email}</div>
            </div>
            <Badge>{t(('role.' + u.role) as 'role.admin')}</Badge>
            {canWrite && (
              <IconButton label={t('common.remove')} onClick={() => setRemoving(u)}>
                <Trash2 size={18} />
              </IconButton>
            )}
          </div>
        ))}
      </Card>
      {adding && (
        <AddMemberDialog
          space={space}
          existing={members}
          onClose={() => setAdding(false)}
          onAdded={() => {
            load()
            onChange()
          }}
        />
      )}
      <Confirm
        open={!!removing}
        onClose={() => setRemoving(null)}
        title={t('members.removeConfirm', { email: removing?.email || '' })}
        confirmLabel={t('common.remove')}
        onConfirm={async () => {
          try {
            await del('/spaces/' + space.id + '/members/' + removing!.id)
            load()
            onChange()
          } catch (err) {
            toast(errorText(t, err), 'error')
          }
          setRemoving(null)
        }}
      />
    </>
  )
}

function AddMemberDialog({ space, existing, onClose, onAdded }: { space: Space; existing: User[]; onClose: () => void; onAdded: () => void }) {
  const { t } = useI18n()
  const toast = useToast()
  const [q, setQ] = useState('')
  const [results, setResults] = useState<Pick<User, 'id' | 'email' | 'name' | 'role'>[]>([])
  useEffect(() => {
    const h = window.setTimeout(() => {
      get<Pick<User, 'id' | 'email' | 'name' | 'role'>[]>('/users/lookup?q=' + encodeURIComponent(q))
        .then(setResults)
        .catch(() => setResults([]))
    }, 200)
    return () => window.clearTimeout(h)
  }, [q])
  const add = async (id: string) => {
    try {
      await post('/spaces/' + space.id + '/members', { userId: id })
      onAdded()
      onClose()
    } catch (err) {
      toast(errorText(t, err), 'error')
    }
  }
  const ids = new Set(existing.map((u) => u.id))
  return (
    <Dialog open onClose={onClose} title={t('members.add')}>
      <div className="flex flex-col gap-3 pb-4">
        <TextField label={t('members.search')} value={q} onChange={(e) => setQ(e.target.value)} />
        <div className="max-h-80 overflow-y-auto">
          {results
            .filter((u) => !ids.has(u.id))
            .map((u) => (
              <button key={u.id} type="button" onClick={() => add(u.id)} className="flex w-full items-center gap-3 rounded-2xl px-3 py-2.5 text-start hover:bg-fg/6">
                <Avatar name={u.name} email={u.email} size={32} />
                <span className="min-w-0 flex-1">
                  <span className="block truncate text-sm">{u.name || u.email}</span>
                  <span className="block truncate text-xs text-muted">{u.email}</span>
                </span>
                <Badge>{t(('role.' + u.role) as 'role.admin')}</Badge>
              </button>
            ))}
        </div>
      </div>
    </Dialog>
  )
}

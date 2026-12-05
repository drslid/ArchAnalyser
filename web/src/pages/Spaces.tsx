import { useEffect, useState, type FormEvent } from 'react'
import { FolderKanban, FolderPlus, Users, Boxes } from 'lucide-react'
import { get, post, type Space } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { errorText, useMe } from '../lib/session'
import { Alert, Button, Card, Dialog, EmptyState, PageHeader, Skeleton, TextArea, TextField } from '../components/ui'

export function NewSpaceDialog({ open, onClose, onCreated }: { open: boolean; onClose: () => void; onCreated: (s: Space) => void }) {
  const { t } = useI18n()
  const [name, setName] = useState('')
  const [description, setDescription] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const sp = await post<Space>('/spaces', { name, description })
      setName('')
      setDescription('')
      onClose()
      onCreated(sp)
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
      title={t('spaces.createTitle')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button type="submit" form="new-space" loading={busy}>
            {t('common.create')}
          </Button>
        </>
      }
    >
      <form id="new-space" onSubmit={submit} className="flex flex-col gap-4 pb-2">
        <TextField label={t('common.name')} required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} hint={t('spaces.nameHint')} />
        <TextArea label={t('common.description') + ' (' + t('common.optional') + ')'} value={description} onChange={(e) => setDescription(e.target.value)} rows={3} />
        {error && <Alert tone="error">{error}</Alert>}
      </form>
    </Dialog>
  )
}

export function SpacesPage() {
  const me = useMe()
  const { t } = useI18n()
  const [spaces, setSpaces] = useState<(Space & { canWrite: boolean })[] | null>(null)
  const [creating, setCreating] = useState(false)
  const load = () => {
    get<(Space & { canWrite: boolean })[]>('/spaces')
      .then(setSpaces)
      .catch(() => setSpaces([]))
  }
  useEffect(load, [])
  const canCreate = me.user.role === 'admin' || me.user.role === 'architect'

  return (
    <div className="aa-enter">
      <PageHeader
        title={t('spaces.title')}
        actions={
          canCreate && (
            <Button icon={<FolderPlus size={18} />} onClick={() => setCreating(true)}>
              {t('spaces.new')}
            </Button>
          )
        }
      />
      {!spaces ? (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-36" />
          ))}
        </div>
      ) : spaces.length === 0 ? (
        <Card>
          <EmptyState
            icon={<FolderKanban size={28} />}
            title={t('spaces.empty')}
            text={canCreate ? t('onboard.s1d') : t('onboard.reader')}
            action={
              canCreate && (
                <Button icon={<FolderPlus size={18} />} onClick={() => setCreating(true)}>
                  {t('spaces.new')}
                </Button>
              )
            }
          />
        </Card>
      ) : (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {spaces.map((s) => (
            <Card key={s.id} className="relative flex flex-col p-5 transition-shadow hover:shadow-e1">
              <div className="mb-3 flex size-11 items-center justify-center rounded-2xl bg-primary-c text-on-primary-c">
                <FolderKanban size={22} />
              </div>
              <Link to={'/spaces/' + s.id} className="text-[17px] font-medium after:absolute after:inset-0 after:content-[''] hover:underline">
                {s.name}
              </Link>
              {s.description && <p className="mt-1 line-clamp-2 text-sm text-muted">{s.description}</p>}
              <div className="mt-auto flex gap-4 pt-4 text-xs text-muted">
                <span className="inline-flex items-center gap-1">
                  <Boxes size={14} /> {t('spaces.projects', { n: s.projects })}
                </span>
                <span className="inline-flex items-center gap-1">
                  <Users size={14} /> {t('spaces.members', { n: s.members })}
                </span>
              </div>
            </Card>
          ))}
        </div>
      )}
      <NewSpaceDialog open={creating} onClose={() => setCreating(false)} onCreated={load} />
    </div>
  )
}

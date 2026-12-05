// Personal API keys (REST API, CI, MCP): created with a validity, shown once, revocable.
import { useEffect, useState, type FormEvent } from 'react'
import { KeyRound, Plus, Trash2 } from 'lucide-react'
import { ApiError, del, get, post, type ApiKey } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { errorText, useToast } from '../lib/session'
import { Alert, Badge, Button, Confirm, CopyField, IconButton, Section, Select, TextField } from './ui'

export const MAX_KEYS = 10
const DAYS = [30, 90, 180, 365]

export function ApiKeysCard() {
  const { t } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [keys, setKeys] = useState<ApiKey[] | null>(null)
  const [name, setName] = useState('')
  const [days, setDays] = useState('90')
  const [created, setCreated] = useState('')
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')

  const load = () => {
    get<ApiKey[]>('/me/keys')
      .then(setKeys)
      .catch(() => setKeys([]))
  }
  useEffect(load, [])

  const create = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const r = await post<{ value: string }>('/me/keys', { name, days: Number(days) })
      setCreated(r.value)
      setName('')
      load()
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'key_limit' ? t('profile.keyLimit', { n: MAX_KEYS }) : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  const expiry = (k: ApiKey) => {
    if (!k.expiresAt) return { text: t('profile.keyNoExpiry'), tone: '' }
    const left = Math.ceil((new Date(k.expiresAt).getTime() - Date.now()) / 86400000)
    if (left <= 0) return { text: t('profile.keyExpired'), tone: 'text-error' }
    if (left <= 7) return { text: t('profile.keyExpiresIn', { n: left }), tone: 'text-warning' }
    return { text: t('profile.keyExpires', { date: f.date(k.expiresAt) }), tone: '' }
  }

  return (
    <Section
      title={t('profile.keys')}
      description={t('profile.keysText')}
      actions={
        keys && (
          <Badge>
            {keys.length}/{MAX_KEYS}
          </Badge>
        )
      }
    >
      {created && (
        <div className="mb-4 flex flex-col gap-3 rounded-2xl bg-warning-c p-4">
          <p className="text-sm font-medium text-on-warning-c">{t('profile.keyCreated')}</p>
          <CopyField value={created} />
        </div>
      )}
      {keys && keys.length === 0 && <p className="text-sm text-muted">{t('profile.noKeys')}</p>}
      {keys && keys.length > 0 && (
        <ul className="divide-y divide-line/70 rounded-2xl border border-line/70">
          {keys.map((k) => {
            const x = expiry(k)
            return (
              <li key={k.id} className="flex items-center gap-3 px-4 py-3">
                <KeyRound size={20} className="shrink-0 text-muted" />
                <div className="min-w-0 flex-1">
                  <div className="flex flex-wrap items-center gap-2">
                    <span className="truncate text-sm font-medium">{k.name}</span>
                    <code className="rounded-md bg-surface-2 px-1.5 py-0.5 font-mono text-xs" dir="ltr">
                      {k.prefix}…
                    </code>
                  </div>
                  <div className="mt-0.5 flex flex-wrap gap-x-3 text-xs text-muted">
                    <span>{t('profile.keyCreatedAt', { date: f.relative(k.createdAt) })}</span>
                    <span>{k.lastUsed ? t('profile.keyUsed', { date: f.relative(k.lastUsed) }) : t('profile.keyNeverUsed')}</span>
                    <span className={x.tone}>{x.text}</span>
                  </div>
                </div>
                <IconButton label={t('profile.keyRevoke')} onClick={() => setRevoking(k)} className="hover:text-error">
                  <Trash2 size={18} />
                </IconButton>
              </li>
            )
          })}
        </ul>
      )}
      {keys && keys.length < MAX_KEYS && (
        <form onSubmit={create} className="mt-4 flex flex-wrap items-end gap-3">
          <div className="min-w-56 flex-1">
            <TextField label={t('profile.keyName')} required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} placeholder={t('profile.keyNamePlaceholder')} />
          </div>
          <div className="w-40">
            <Select label={t('profile.keyValidity')} value={days} onChange={(e) => setDays(e.target.value)}>
              {DAYS.map((d) => (
                <option key={d} value={d}>
                  {t('profile.keyDaysN', { n: d })}
                </option>
              ))}
            </Select>
          </div>
          <Button type="submit" icon={<Plus size={18} />} loading={busy}>
            {t('common.create')}
          </Button>
        </form>
      )}
      {error && (
        <div className="mt-3">
          <Alert tone="error">{error}</Alert>
        </div>
      )}
      <Confirm
        open={!!revoking}
        onClose={() => setRevoking(null)}
        title={t('profile.keyRevokeConfirm', { name: revoking?.name || '' })}
        text={t('profile.keyRevokeText')}
        confirmLabel={t('profile.keyRevoke')}
        onConfirm={async () => {
          try {
            await del('/me/keys/' + revoking!.id)
            load()
          } catch (err) {
            toast(errorText(t, err), 'error')
          }
          setRevoking(null)
        }}
      />
    </Section>
  )
}

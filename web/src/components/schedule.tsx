import { useEffect, useState } from 'react'
import { CalendarClock } from 'lucide-react'
import { del, get, put, type Project, type User } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { errorText, useMe, useToast } from '../lib/session'
import { Alert, Button, Card, Checkbox, Confirm, Select } from './ui'

interface Schedule {
  freq: 'daily' | 'weekly'
  weekday: number
  hour: number
  tz: string
  recipients: string[]
  onlyChanges: boolean
  nextAt: string
}

type Draft = Omit<Schedule, 'nextAt'>

const zones = (): string[] => {
  try {
    return Intl.supportedValuesOf('timeZone')
  } catch {
    return ['UTC']
  }
}

/** Daily or weekly scans of a project, and who receives what changed. */
export function ScheduleCard({ project, canWrite }: { project: Project; canWrite: boolean }) {
  const { t, lang } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const me = useMe()
  const [state, setState] = useState<{ schedule: Schedule | null; mail: boolean } | null>(null)
  const [draft, setDraft] = useState<Draft | null>(null)
  const [members, setMembers] = useState<User[]>([])
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [stopping, setStopping] = useState(false)
  const base = '/projects/' + project.id + '/schedule'

  useEffect(() => {
    get<{ schedule: Schedule | null; mail: boolean }>(base)
      .then(setState)
      .catch(() => setState({ schedule: null, mail: false }))
  }, [base])

  if (!state) return null
  const sc = state.schedule
  if (!sc && !canWrite) return null

  // 2026-11-29 is a Sunday: day 0 of time.Weekday on the server
  const day = (d: number) => new Intl.DateTimeFormat(lang, { weekday: 'long', timeZone: 'UTC' }).format(new Date(Date.UTC(2026, 10, 29 + d)))
  const hour = (h: number) => String(h).padStart(2, '0') + ':00'

  const edit = () => {
    setError('')
    setDraft(sc ? { freq: sc.freq, weekday: sc.weekday, hour: sc.hour, tz: sc.tz, recipients: sc.recipients, onlyChanges: sc.onlyChanges } : { freq: 'weekly', weekday: 1, hour: 6, tz: Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC', recipients: [me.user.id], onlyChanges: true })
    get<User[]>('/spaces/' + project.spaceId + '/members')
      .then((list) => setMembers(list.some((u) => u.id === me.user.id) ? list : [me.user, ...list]))
      .catch(() => setMembers([me.user]))
  }

  const save = async () => {
    if (!draft) return
    setBusy(true)
    setError('')
    try {
      const saved = await put<Schedule>(base, draft)
      setState({ mail: state.mail, schedule: saved })
      setDraft(null)
      toast(t('schedule.saved'), 'success')
    } catch (err) {
      setError(errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  const stop = async () => {
    try {
      await del(base)
      setState({ mail: state.mail, schedule: null })
      toast(t('schedule.stopped'))
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setStopping(false)
    }
  }

  const set = (p: Partial<Draft>) => setDraft((d) => (d ? { ...d, ...p } : d))
  const toggle = (id: string, on: boolean) => set({ recipients: on ? [...(draft?.recipients || []), id] : (draft?.recipients || []).filter((x) => x !== id) })

  return (
    <Card className="mt-4 p-5">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-3">
        <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-secondary-c text-on-secondary-c">
          <CalendarClock size={20} />
        </div>
        <div className="min-w-0 flex-1 basis-64">
          <div className="font-medium">{t('schedule.title')}</div>
          <p className="mt-0.5 text-sm text-muted">
            {!sc
              ? t('schedule.none')
              : [
                  (sc.freq === 'daily' ? t('schedule.daily', { hour: hour(sc.hour) }) : t('schedule.weekly', { day: day(sc.weekday), hour: hour(sc.hour) })) + ` (${sc.tz})`,
                  t('schedule.next', { date: f.dateTime(sc.nextAt) }),
                  t('schedule.recipients', { n: f.number(sc.recipients.length) }),
                ].join(' · ')}
          </p>
        </div>
        {canWrite && !draft && (
          <div className="flex shrink-0 gap-2">
            {sc && (
              <Button variant="text" onClick={() => setStopping(true)}>
                {t('schedule.stop')}
              </Button>
            )}
            <Button variant="tonal" onClick={edit}>
              {sc ? t('common.edit') : t('schedule.set')}
            </Button>
          </div>
        )}
      </div>

      {sc && !state.mail && <p className="mt-3 text-sm text-muted">{t('schedule.noMail')}</p>}

      {draft && (
        <div className="mt-5 border-t border-line/60 pt-5">
          <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-4">
            <Select label={t('schedule.freq')} value={draft.freq} onChange={(e) => set({ freq: e.target.value as Draft['freq'] })}>
              <option value="daily">{t('schedule.freq.daily')}</option>
              <option value="weekly">{t('schedule.freq.weekly')}</option>
            </Select>
            {draft.freq === 'weekly' && (
              <Select label={t('schedule.day')} value={draft.weekday} onChange={(e) => set({ weekday: Number(e.target.value) })}>
                {[1, 2, 3, 4, 5, 6, 0].map((d) => (
                  <option key={d} value={d}>
                    {day(d)}
                  </option>
                ))}
              </Select>
            )}
            <Select label={t('schedule.hour')} value={draft.hour} onChange={(e) => set({ hour: Number(e.target.value) })}>
              {Array.from({ length: 24 }, (_, h) => (
                <option key={h} value={h}>
                  {hour(h)}
                </option>
              ))}
            </Select>
            <Select label={t('schedule.tz')} value={draft.tz} onChange={(e) => set({ tz: e.target.value })}>
              {[...new Set([draft.tz, 'UTC', ...zones()])].map((z) => (
                <option key={z} value={z}>
                  {z}
                </option>
              ))}
            </Select>
          </div>
          <fieldset className="mt-5">
            <legend className="text-sm font-medium">{t('schedule.who')}</legend>
            <div className="mt-1 grid gap-x-6 sm:grid-cols-2 lg:grid-cols-3">
              {members.map((u) => (
                <Checkbox key={u.id} checked={draft.recipients.includes(u.id)} onChange={(on) => toggle(u.id, on)} label={u.name || u.email} hint={u.name ? u.email : undefined} />
              ))}
            </div>
            <div className="mt-2">
              <Checkbox checked={draft.onlyChanges} onChange={(v) => set({ onlyChanges: v })} label={t('schedule.onlyChanges')} />
            </div>
          </fieldset>
          {!state.mail && (
            <div className="mt-4">
              <Alert tone="warning">{t('schedule.noMail')}</Alert>
            </div>
          )}
          {error && (
            <div className="mt-4">
              <Alert tone="error">{error}</Alert>
            </div>
          )}
          <div className="mt-5 flex flex-wrap items-center justify-between gap-3">
            <p className="text-xs text-muted">{t('schedule.hint')}</p>
            <div className="flex gap-2">
              <Button variant="text" onClick={() => setDraft(null)}>
                {t('common.cancel')}
              </Button>
              <Button onClick={save} loading={busy}>
                {t('common.save')}
              </Button>
            </div>
          </div>
        </div>
      )}

      <Confirm open={stopping} onClose={() => setStopping(false)} onConfirm={stop} title={t('schedule.stop')} text={t('schedule.stopConfirm', { name: project.name })} confirmLabel={t('schedule.stop')} />
    </Card>
  )
}

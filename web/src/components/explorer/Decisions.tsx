import { useCallback, useEffect, useMemo, useState } from 'react'
import { ChevronDown, Download, Pencil, Plus, ScrollText, Trash2, X } from 'lucide-react'
import { del, get, post, put } from '../../lib/api'
import { ADR_LIMITS, ADR_STATUSES, type Adr, type AdrInput, type AdrStatus } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { errorText, useToast } from '../../lib/session'
import { Alert, Badge, Button, Card, Confirm, cx, Dialog, EmptyState, IconButton, Select, Skeleton, TextArea, TextField, type Tone } from '../ui'
import { shortId } from './c4text'
import { ResourcePicker, resourceLabel } from './ResourcePicker'

// A status is not a severity: only accepted and rejected carry a meaning colour.
export const statusTone: Record<AdrStatus, Tone> = { proposed: 'primary', accepted: 'success', rejected: 'error', deprecated: 'neutral', superseded: 'neutral' }

export const adrRef = (n: number) => 'ADR-' + String(n).padStart(4, '0')
const ref = adrRef

/** Decisions written by people about the project, linked to resources. They belong to the project: every scan shows them. */
export function Decisions({
  projectId,
  scanId,
  canWrite,
  focus,
  onFocus,
  onOpen,
}: {
  projectId: string
  scanId: string
  canWrite: boolean
  focus: string | null
  onFocus: (id: string | null) => void
  onOpen: (id: string) => void
}) {
  const { t } = useI18n()
  const toast = useToast()
  const [list, setList] = useState<Adr[] | null>(null)
  const [failed, setFailed] = useState(false)
  const [editing, setEditing] = useState<Adr | 'new' | null>(null)
  const [deleting, setDeleting] = useState<Adr | null>(null)
  const [busy, setBusy] = useState(false)
  const [shown, setShown] = useState<Set<string>>(() => new Set(focus ? [focus] : []))

  const load = useCallback(() => {
    get<{ adrs: Adr[] }>(`/projects/${projectId}/adrs`)
      .then((r) => {
        setList(r.adrs)
        setFailed(false)
      })
      .catch(() => setFailed(true))
  }, [projectId])
  useEffect(() => {
    setList(null)
    load()
  }, [load])

  // a decision opened from a resource panel is shown in full and brought into view
  useEffect(() => {
    if (!focus || !list) return
    setShown((s) => new Set(s).add(focus))
    document.getElementById('adr-' + focus)?.scrollIntoView({ block: 'start', behavior: 'smooth' })
  }, [focus, list])

  const byId = useMemo(() => new Map((list || []).map((a) => [a.id, a])), [list])

  const remove = async () => {
    if (!deleting) return
    setBusy(true)
    try {
      await del(`/adrs/${deleting.id}`)
      toast(t('adr.deleted'), 'success')
      setDeleting(null)
      if (focus === deleting.id) onFocus(null)
      load()
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <div className="mx-auto max-w-4xl space-y-4">
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="min-w-0">
          <h2 className="text-lg leading-7 font-medium">{t('adr.title')}</h2>
          {list && <p className="text-xs text-muted tabular-nums">{t('adr.count', { n: list.length })}</p>}
        </div>
        <div className="ms-auto flex flex-wrap gap-2">
          <a
            href={`/api/projects/${projectId}/adrs.md`}
            download
            className="inline-flex h-10 items-center gap-2 rounded-full border border-line px-4 text-sm font-medium text-primary hover:bg-primary/8"
          >
            <Download size={16} />
            {t('adr.download')}
          </a>
          {canWrite && (
            <Button icon={<Plus size={18} />} onClick={() => setEditing('new')}>
              {t('adr.new')}
            </Button>
          )}
        </div>
      </div>
      <Alert tone="primary">{t('adr.intro')}</Alert>
      {!canWrite && <p className="text-sm text-muted">{t('adr.readOnly')}</p>}

      {failed && <EmptyState icon={<ScrollText size={28} />} title={t('common.error')} />}
      {!failed && !list && (
        <div className="space-y-3">
          <Skeleton className="h-24" />
          <Skeleton className="h-24" />
        </div>
      )}
      {list && list.length === 0 && (
        <Card>
          <EmptyState icon={<ScrollText size={28} />} title={t('adr.empty')} text={t('adr.emptyText')} />
        </Card>
      )}
      <ul className="space-y-3">
        {(list || []).map((a) => (
          <DecisionCard
            key={a.id}
            adr={a}
            by={byId.get(a.supersededBy)}
            focused={focus === a.id}
            open={shown.has(a.id)}
            onToggle={() =>
              setShown((s) => {
                const n = new Set(s)
                if (!n.delete(a.id)) n.add(a.id)
                return n
              })
            }
            canWrite={canWrite}
            onEdit={() => setEditing(a)}
            onDelete={() => setDeleting(a)}
            onFocus={onFocus}
            onOpen={onOpen}
          />
        ))}
      </ul>

      {editing && (
        <AdrDialog
          key={editing === 'new' ? 'new' : editing.id}
          adr={editing === 'new' ? null : editing}
          all={list || []}
          projectId={projectId}
          scanId={scanId}
          onClose={() => setEditing(null)}
          onSaved={(a) => {
            setEditing(null)
            toast(t('adr.saved'), 'success')
            onFocus(a.id)
            load()
          }}
        />
      )}
      <Confirm
        open={!!deleting}
        onClose={() => setDeleting(null)}
        onConfirm={remove}
        busy={busy}
        title={t('adr.deleteTitle', { ref: deleting ? ref(deleting.number) : '' })}
        text={t('adr.deleteText', { title: deleting?.title || '' })}
        confirmLabel={t('adr.delete')}
      />
    </div>
  )
}

function useDay() {
  const { locale } = useI18n()
  return useMemo(() => {
    const fmt = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
    // YYYY-MM-DD is a calendar day, not an instant: no time zone shift
    return (iso: string) => {
      const [y, m, d] = iso.slice(0, 10).split('-').map(Number)
      return y && m && d ? fmt.format(new Date(y, m - 1, d)) : ''
    }
  }, [locale])
}

function DecisionCard({
  adr,
  by,
  focused,
  open,
  onToggle,
  canWrite,
  onEdit,
  onDelete,
  onFocus,
  onOpen,
}: {
  adr: Adr
  by?: Adr
  focused: boolean
  open: boolean
  onToggle: () => void
  canWrite: boolean
  onEdit: () => void
  onDelete: () => void
  onFocus: (id: string) => void
  onOpen: (id: string) => void
}) {
  const { t } = useI18n()
  const day = useDay()
  const texts = [
    { label: t('adr.field.context'), text: adr.context },
    { label: t('adr.field.decision'), text: adr.decision },
    { label: t('adr.field.consequences'), text: adr.consequences },
  ]
  return (
    <li id={'adr-' + adr.id} className={cx('scroll-mt-4 rounded-xl border bg-surface p-4', focused ? 'border-primary ring-1 ring-primary' : 'border-line')}>
      <div className="flex flex-wrap items-center gap-x-2 gap-y-1">
        <span className="font-mono text-xs text-muted tabular-nums" dir="ltr">
          {ref(adr.number)}
        </span>
        <Badge tone={statusTone[adr.status]}>{t(`adr.status.${adr.status}`)}</Badge>
        {adr.decidedOn && <span className="text-xs text-muted tabular-nums">{day(adr.decidedOn)}</span>}
        {canWrite && (
          <span className="ms-auto flex gap-1">
            <IconButton label={t('adr.edit')} onClick={onEdit} className="size-9">
              <Pencil size={18} />
            </IconButton>
            <IconButton label={t('adr.delete')} onClick={onDelete} className="size-9">
              <Trash2 size={18} />
            </IconButton>
          </span>
        )}
      </div>
      <h3 className="mt-1 text-base leading-6 font-medium [overflow-wrap:anywhere]" dir="auto">
        {adr.title}
      </h3>
      <p className="mt-0.5 text-xs text-muted">
        {[adr.createdByName && t('adr.by', { name: adr.createdByName }), adr.updatedAt !== adr.createdAt && t('adr.updated', { date: day(adr.updatedAt) })].filter(Boolean).join(' · ')}
      </p>
      {adr.status === 'superseded' && by && (
        <p className="mt-1 text-sm">
          <button type="button" onClick={() => onFocus(by.id)} className="inline-flex min-h-6 items-center font-medium text-primary hover:underline">
            {t('adr.supersededByRef', { ref: ref(by.number) })}
          </button>
        </p>
      )}
      {adr.resourceIds.length > 0 && (
        <ul className="mt-2 flex flex-wrap gap-1.5" aria-label={t('adr.linked')}>
          {adr.resourceIds.map((id) => (
            <li key={id} className="max-w-full">
              <button
                type="button"
                onClick={() => onOpen(id)}
                title={id}
                aria-label={t('adr.resources.open', { name: resourceLabel(id, shortId(id)) })}
                className="inline-flex min-h-6 max-w-full items-center rounded-md bg-surface-2 px-2 font-mono text-xs [overflow-wrap:anywhere] hover:bg-surface-3"
                dir="ltr"
              >
                {resourceLabel(id, shortId(id))}
              </button>
            </li>
          ))}
        </ul>
      )}
      <button type="button" onClick={onToggle} aria-expanded={open} className="mt-2 inline-flex min-h-8 items-center gap-1 rounded-full text-sm font-medium text-primary hover:underline">
        <ChevronDown size={16} className={cx('transition-transform', open && 'rotate-180')} aria-hidden />
        {t(open ? 'adr.hideText' : 'adr.showText')}
      </button>
      {open && (
        <div className="mt-2 space-y-3">
          {texts.map((x) => (
            <section key={x.label}>
              <h4 className="text-xs font-medium text-muted">{x.label}</h4>
              <p className={cx('mt-0.5 text-sm whitespace-pre-wrap [overflow-wrap:anywhere]', !x.text && 'text-muted')} dir="auto">
                {x.text || t('adr.noText')}
              </p>
            </section>
          ))}
        </div>
      )}
    </li>
  )
}

function AdrDialog({ adr, all, projectId, scanId, onClose, onSaved }: { adr: Adr | null; all: Adr[]; projectId: string; scanId: string; onClose: () => void; onSaved: (a: Adr) => void }) {
  const { t } = useI18n()
  const [form, setForm] = useState<AdrInput>(() => ({
    title: adr?.title || '',
    status: adr?.status || 'proposed',
    decidedOn: adr?.decidedOn || '',
    context: adr?.context || '',
    decision: adr?.decision || '',
    consequences: adr?.consequences || '',
    supersededBy: adr?.supersededBy || '',
    resourceIds: adr?.resourceIds || [],
  }))
  const [tried, setTried] = useState(false)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const set = <K extends keyof AdrInput>(k: K, v: AdrInput[K]) => setForm((f) => ({ ...f, [k]: v }))
  const others = all.filter((a) => a.id !== adr?.id)

  const save = async () => {
    setTried(true)
    if (!form.title.trim()) return
    setSaving(true)
    setError('')
    const body = { ...form, title: form.title.trim(), supersededBy: form.status === 'superseded' ? form.supersededBy : '' }
    try {
      onSaved(adr ? await put<Adr>(`/adrs/${adr.id}`, body) : await post<Adr>(`/projects/${projectId}/adrs`, body))
    } catch (err) {
      setError(errorText(t, err))
      setSaving(false)
    }
  }

  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={adr ? `${t('adr.edit')} · ${ref(adr.number)}` : t('adr.new')}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button onClick={save} loading={saving}>
            {t('common.save')}
          </Button>
        </>
      }
    >
      <form
        className="space-y-4 pb-2"
        onSubmit={(e) => {
          e.preventDefault()
          save()
        }}
      >
        {error && <Alert tone="error">{error}</Alert>}
        <TextField label={t('adr.field.title')} value={form.title} maxLength={ADR_LIMITS.title} onChange={(e) => set('title', e.target.value)} error={tried && !form.title.trim() ? t('adr.titleRequired') : undefined} dir="auto" />
        <div className="grid gap-4 sm:grid-cols-2">
          <Select label={t('adr.field.status')} value={form.status} onChange={(e) => set('status', e.target.value as AdrStatus)}>
            {ADR_STATUSES.map((s) => (
              <option key={s} value={s}>
                {t(`adr.status.${s}`)}
              </option>
            ))}
          </Select>
          <TextField label={t('adr.field.date')} type="date" value={form.decidedOn} onChange={(e) => set('decidedOn', e.target.value)} />
        </div>
        {form.status === 'superseded' && (
          <Select label={t('adr.field.supersededBy')} value={form.supersededBy} onChange={(e) => set('supersededBy', e.target.value)}>
            <option value="">{t('adr.supersededBy.none')}</option>
            {others.map((a) => (
              <option key={a.id} value={a.id}>
                {ref(a.number)} · {a.title}
              </option>
            ))}
          </Select>
        )}
        <TextArea label={t('adr.field.context')} rows={3} value={form.context} maxLength={ADR_LIMITS.text} onChange={(e) => set('context', e.target.value)} dir="auto" />
        <TextArea label={t('adr.field.decision')} rows={3} value={form.decision} maxLength={ADR_LIMITS.text} onChange={(e) => set('decision', e.target.value)} dir="auto" />
        <TextArea label={t('adr.field.consequences')} rows={3} value={form.consequences} maxLength={ADR_LIMITS.text} onChange={(e) => set('consequences', e.target.value)} dir="auto" />

        <div>
          <div className="mb-1.5 text-[13px] font-medium text-muted">{t('adr.field.resources')}</div>
          {form.resourceIds.length === 0 ? (
            <p className="text-sm text-muted">{t('adr.resources.empty')}</p>
          ) : (
            <ul className="flex flex-wrap gap-1.5">
              {form.resourceIds.map((id) => {
                const name = resourceLabel(id, shortId(id))
                return (
                  <li key={id} className="inline-flex max-w-full items-center rounded-md bg-surface-2 ps-2" title={id}>
                    <span className="min-w-0 py-0.5 font-mono text-xs [overflow-wrap:anywhere]" dir="ltr">
                      {name}
                    </span>
                    <button
                      type="button"
                      onClick={() => set('resourceIds', form.resourceIds.filter((x) => x !== id))}
                      aria-label={t('adr.resources.remove', { name })}
                      title={t('adr.resources.remove', { name })}
                      className="inline-flex size-7 shrink-0 items-center justify-center rounded-md text-muted hover:bg-fg/10"
                    >
                      <X size={14} />
                    </button>
                  </li>
                )
              })}
            </ul>
          )}
          <div className="mt-3">
            <ResourcePicker scanId={scanId} linked={form.resourceIds} onAdd={(id) => set('resourceIds', [...form.resourceIds, id])} />
          </div>
        </div>
        <button type="submit" hidden />
      </form>
    </Dialog>
  )
}

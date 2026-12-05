// AWS Organizations: from an organization connection, list the member accounts, deploy the
// read-only role in all of them with a StackSet, and connect the chosen accounts (a project each)
// in one go; the new connections are then tested.
import { useEffect, useMemo, useState } from 'react'
import { CheckCircle2, CircleAlert, Download, Search, XCircle } from 'lucide-react'
import { ApiError, get, post, type Connection } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { errorText } from '../lib/session'
import { Alert, Badge, Button, CopyField, cx, Dialog, Spinner, Switch, TextField } from './ui'
import type { TestResult } from './connections'

interface OrgAccount {
  id: string
  name: string
  state: string
  management?: boolean
  connectionId?: string
  connectionName?: string
  imported?: boolean
}

interface OrgInfo {
  id: string
  managementAccountId: string
  accounts: OrgAccount[]
  roleName: string
  externalId: string
  trustedPrincipal: string
  cloudformation: string
  cli: string
}

interface Imported {
  connection: Connection
  projectId?: string
}

type TestState = { state: 'testing' | 'ok' | 'partial' | 'error'; text?: string }

const importable = (a: OrgAccount) => a.state === 'ACTIVE' && !a.connectionId
const explained = ['org_none', 'org_denied', 'org_not_management']

export function OrganizationDialog({ conn, onClose, onChanged }: { conn: Connection; onClose: () => void; onChanged: () => void }) {
  const { t } = useI18n()
  const [info, setInfo] = useState<OrgInfo | null>(null)
  const [error, setError] = useState<{ code: string; message: string; account: string } | null>(null)
  const [selected, setSelected] = useState<Set<string>>(new Set())
  const [filter, setFilter] = useState('')
  const [projects, setProjects] = useState(true)
  const [regions, setRegions] = useState(conn.regions || 'all')
  const [busy, setBusy] = useState(false)
  const [formError, setFormError] = useState('')
  const [done, setDone] = useState<Imported[] | null>(null)
  const [tests, setTests] = useState<Record<string, TestState>>({})

  useEffect(() => {
    get<OrgInfo>('/connections/' + conn.id + '/organization')
      .then((o) => {
        setInfo(o)
        // StackSets skip the management account: it is left out of the default choice
        setSelected(new Set(o.accounts.filter((a) => importable(a) && !a.management).map((a) => a.id)))
      })
      .catch((err) =>
        setError(err instanceof ApiError ? { code: err.code, message: err.message, account: String(err.data.managementAccountId || '') } : { code: 'error', message: errorText(t, err), account: '' }),
      )
  }, [conn.id, t])

  const shown = useMemo(() => {
    const q = filter.trim().toLowerCase()
    return (info?.accounts || []).filter((a) => !q || a.name.toLowerCase().includes(q) || a.id.includes(q))
  }, [info, filter])
  const candidates = shown.filter(importable)
  const allOn = candidates.length > 0 && candidates.every((a) => selected.has(a.id))
  const toggle = (ids: string[], on: boolean) =>
    setSelected((s) => {
      const n = new Set(s)
      for (const id of ids) {
        if (on) n.add(id)
        else n.delete(id)
      }
      return n
    })

  const runTests = async (items: Imported[]) => {
    let next = 0
    const worker = async () => {
      while (next < items.length) {
        const c = items[next++].connection
        setTests((s) => ({ ...s, [c.id]: { state: 'testing' } }))
        let st: TestState
        try {
          const res = await post<TestResult>('/connections/' + c.id + '/test')
          st = res.error ? { state: 'error', text: res.error } : res.denied ? { state: 'partial', text: t('conn.testDenied', { n: res.denied }) } : { state: 'ok' }
        } catch (err) {
          st = { state: 'error', text: errorText(t, err) }
        }
        setTests((s) => ({ ...s, [c.id]: st }))
      }
    }
    await Promise.all([worker(), worker(), worker()])
    onChanged()
  }

  const submit = async () => {
    setBusy(true)
    setFormError('')
    try {
      const res = await post<Imported[]>('/connections/' + conn.id + '/organization/import', { accounts: [...selected], regions, projects })
      setDone(res)
      onChanged()
      runTests(res)
    } catch (err) {
      setFormError(errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  const download = () => {
    if (!info) return
    const a = document.createElement('a')
    a.href = URL.createObjectURL(new Blob([info.cloudformation], { type: 'application/x-yaml' }))
    a.download = 'archanalyser-role.yaml'
    a.click()
    URL.revokeObjectURL(a.href)
  }

  const errorMessage = error && (explained.includes(error.code) ? t(('org.err.' + error.code) as 'org.err.org_none', { account: error.account || '?' }) : error.message)

  return (
    <Dialog
      open
      wide
      onClose={onClose}
      title={t('org.title')}
      actions={
        info && !done ? (
          <>
            <Button variant="text" onClick={onClose}>
              {t('common.cancel')}
            </Button>
            <Button loading={busy} disabled={selected.size === 0} onClick={submit}>
              {t('org.import', { n: selected.size })}
            </Button>
          </>
        ) : (
          <Button variant="text" onClick={onClose}>
            {t('common.close')}
          </Button>
        )
      }
    >
      {!info && !error && (
        <div className="flex flex-col items-center gap-3 py-10 text-sm text-muted">
          <Spinner className="text-primary" />
          {t('org.loading')}
        </div>
      )}
      {error && (
        <div className="flex flex-col gap-2 pb-2">
          <Alert tone="error">{errorMessage}</Alert>
          {errorMessage !== error.message && <p className="text-xs text-muted [overflow-wrap:anywhere]">{error.message}</p>}
        </div>
      )}
      {info && !done && (
        <div className="flex flex-col gap-5 pb-2 text-sm">
          <p className="text-muted">{t('org.summary', { id: info.id, account: info.managementAccountId, n: info.accounts.length })}</p>
          <details open={!info.accounts.some((a) => a.imported)} className="rounded-2xl bg-surface-1 px-4 py-3">
            <summary className="cursor-pointer font-medium">{t('org.step1')}</summary>
            <div className="mt-3 flex flex-col gap-4">
              <p className="leading-relaxed text-muted">{t('org.step1Text', { role: info.roleName })}</p>
              <div>
                <Button variant="tonal" icon={<Download size={18} />} onClick={download}>
                  {t('conn.downloadTemplate')}
                </Button>
              </div>
              {info.trustedPrincipal ? <CopyField label={t('conn.trusted')} value={info.trustedPrincipal} /> : <Alert tone="warning">{t('conn.trustedMissing')}</Alert>}
              <CopyField label={t('conn.externalId')} value={info.externalId} />
              <CopyField label={t('conn.cli')} value={info.cli} multiline wrap />
            </div>
          </details>

          <section>
            <h3 className="mb-2 font-medium">{t('org.step2')}</h3>
            {info.accounts.length > 8 && (
              <label className="mb-3 flex h-10 items-center gap-2 rounded-full bg-surface-1 px-4 focus-within:ring-2 focus-within:ring-primary/40">
                <Search size={18} className="shrink-0 text-muted" />
                <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('org.filter')} aria-label={t('org.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
              </label>
            )}
            <div className="mb-1.5 flex items-center justify-between gap-3 text-xs">
              <button
                type="button"
                disabled={candidates.length === 0}
                onClick={() => toggle(candidates.map((a) => a.id), !allOn)}
                className="font-medium text-primary hover:underline disabled:opacity-40"
              >
                {allOn ? t('org.selectNone') : t('org.selectAll')}
              </button>
              <span className="text-muted">{t('org.selected', { n: selected.size })}</span>
            </div>
            <ul className="max-h-80 divide-y divide-line/70 overflow-y-auto rounded-2xl border border-line/70">
              {shown.map((a) => {
                const can = importable(a)
                return (
                  <li key={a.id}>
                    <label className={cx('flex items-center gap-3 px-4 py-2.5', can ? 'cursor-pointer hover:bg-fg/4' : 'text-muted')}>
                      <input
                        type="checkbox"
                        disabled={!can}
                        checked={can && selected.has(a.id)}
                        onChange={(e) => toggle([a.id], e.target.checked)}
                        className="size-[18px] shrink-0 accent-[var(--primary)]"
                      />
                      <span className="min-w-0 flex-1">
                        <span className="flex flex-wrap items-center gap-2">
                          <span className={cx('font-medium', can && 'text-fg')}>{a.name}</span>
                          {a.management && <Badge>{t('org.management')}</Badge>}
                          {a.state !== 'ACTIVE' && <Badge tone="warning">{a.state}</Badge>}
                        </span>
                        <span className="block font-mono text-xs text-muted" dir="ltr">
                          {a.id}
                        </span>
                      </span>
                      {a.connectionId && <span className="max-w-[45%] truncate text-xs">{t('org.connected', { name: a.connectionName || '' })}</span>}
                    </label>
                  </li>
                )
              })}
            </ul>
            {info.accounts.every((a) => !importable(a)) && <p className="mt-2 text-muted">{t('org.nothing')}</p>}
          </section>

          <div className="grid gap-4 sm:grid-cols-2">
            <Switch checked={projects} onChange={setProjects} label={t('org.projects')} hint={t('org.projectsHint')} />
            <TextField label={t('conn.regions')} value={regions} onChange={(e) => setRegions(e.target.value)} hint={t('conn.regionsHint')} dir="ltr" />
          </div>
          {formError && <Alert tone="error">{formError}</Alert>}
        </div>
      )}
      {done && (
        <div className="flex flex-col gap-4 pb-2 text-sm">
          <Alert tone="success">{t('org.done', { n: done.length })}</Alert>
          {done.length > 0 && (
            <>
              <p className="leading-relaxed text-muted">{t('org.doneHint')}</p>
              <ul className="divide-y divide-line/70 rounded-2xl border border-line/70">
                {done.map(({ connection: c }) => {
                  const s = tests[c.id]
                  return (
                    <li key={c.id} className="flex items-start gap-3 px-4 py-2.5">
                      {!s || s.state === 'testing' ? (
                        <Spinner size={18} className="mt-0.5 shrink-0 text-primary" />
                      ) : s.state === 'ok' ? (
                        <CheckCircle2 size={18} className="mt-0.5 shrink-0 text-success" />
                      ) : s.state === 'partial' ? (
                        <CircleAlert size={18} className="mt-0.5 shrink-0 text-warning" />
                      ) : (
                        <XCircle size={18} className="mt-0.5 shrink-0 text-error" />
                      )}
                      <div className="min-w-0 flex-1">
                        <div className="flex flex-wrap items-center gap-2">
                          <span className="font-medium">{c.name}</span>
                          <span className="font-mono text-xs text-muted" dir="ltr">
                            {c.accountId}
                          </span>
                        </div>
                        {s?.text && <p className="mt-0.5 line-clamp-2 text-xs text-muted [overflow-wrap:anywhere]">{s.text}</p>}
                      </div>
                    </li>
                  )
                })}
              </ul>
            </>
          )}
        </div>
      )}
    </Dialog>
  )
}

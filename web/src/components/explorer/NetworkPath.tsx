import { useEffect, useState } from 'react'
import { AlertTriangle, Check, Route, X } from 'lucide-react'
import { get } from '../../lib/api'
import type { Hit } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { Button, cx } from '../ui'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

interface Step {
  kind: string
  ok: boolean
  partial?: boolean
  id?: string
  name?: string
  rule?: string
}

interface Path {
  reachable: boolean
  fromSubnet?: string
  toSubnet?: string
  reason?: string
  steps: Step[]
}

const field =
  'h-9 rounded-md border border-outline/70 bg-transparent px-3 text-sm text-fg outline-none transition-colors placeholder:text-muted hover:border-fg focus:border-primary focus:ring-1 focus:ring-primary'

/** Whether this resource may open a connection to another one, checked step by step. */
export function NetworkPath({ scanId, from, onOpen }: { scanId: string; from: string; onOpen: (id: string) => void }) {
  const { t } = useI18n()
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<Hit[]>([])
  const [to, setTo] = useState<Hit | null>(null)
  const [port, setPort] = useState('443')
  const [proto, setProto] = useState('tcp')
  const [path, setPath] = useState<Path | null>(null)
  const [busy, setBusy] = useState(false)
  const [failed, setFailed] = useState(false)

  useEffect(() => {
    const query = q.trim()
    if (to || query.length < 2) {
      setHits([])
      return
    }
    const timer = window.setTimeout(() => {
      get<{ hits: Hit[] }>(`/scans/${scanId}/search?q=${encodeURIComponent(query)}`)
        .then((r) => setHits(r.hits.filter((h) => h.id !== from).slice(0, 8)))
        .catch(() => setHits([]))
    }, 250)
    return () => window.clearTimeout(timer)
  }, [q, to, scanId, from])

  useEffect(() => setPath(null), [to, port, proto])

  const check = async () => {
    if (!to) return
    setBusy(true)
    setFailed(false)
    try {
      setPath(await get<Path>(`/scans/${scanId}/path?from=${encodeURIComponent(from)}&to=${encodeURIComponent(to.id)}&port=${encodeURIComponent(port)}&protocol=${proto}`))
    } catch {
      setFailed(true)
    } finally {
      setBusy(false)
    }
  }

  const portOK = /^\d{1,5}$/.test(port) && Number(port) >= 1 && Number(port) <= 65535
  return (
    <section className="px-4 pt-5">
      <h3 className="mb-2 flex items-center gap-2 text-xs font-medium text-muted">
        <Route size={14} />
        {t('path.title')}
      </h3>
      {to ? (
        <div className="flex items-center gap-2 rounded-xl border border-line px-2 py-1.5">
          <TypeIcon type={to.type} size={22} />
          <span className="min-w-0 flex-1 truncate text-xs" dir="auto" title={to.id}>
            {to.name}
            <span className="block truncate text-[11px] text-muted">{typeName(to.type)}</span>
          </span>
          <button type="button" onClick={() => setTo(null)} aria-label={t('common.cancel')} className="rounded-full p-1 text-muted hover:bg-fg/5">
            <X size={14} />
          </button>
        </div>
      ) : (
        <div className="relative">
          <input
            value={q}
            onChange={(e) => setQ(e.target.value)}
            placeholder={t('path.search')}
            aria-label={t('path.to')}
            className={cx(field, 'w-full')}
          />
          {hits.length > 0 && (
            <ul className="absolute inset-x-0 top-10 z-10 max-h-64 overflow-y-auto rounded-xl bg-surface py-1 shadow-e2 ring-1 ring-line">
              {hits.map((h) => (
                <li key={h.id}>
                  <button type="button" onClick={() => setTo(h)} className="flex w-full items-center gap-2 px-3 py-1.5 text-start hover:bg-fg/5">
                    <TypeIcon type={h.type} size={20} />
                    <span className="min-w-0 flex-1 truncate text-xs" dir="auto">
                      {h.name}
                    </span>
                  </button>
                </li>
              ))}
            </ul>
          )}
        </div>
      )}
      <div className="mt-2 flex items-end gap-2">
        <label className="w-24 text-[11px] text-muted">
          {t('path.port')}
          <input
            value={port}
            onChange={(e) => setPort(e.target.value.trim())}
            inputMode="numeric"
            aria-invalid={!portOK}
            className={cx(field, 'mt-0.5 w-full', !portOK && 'border-error')}
          />
        </label>
        <select value={proto} onChange={(e) => setProto(e.target.value)} aria-label={t('path.protocol')} className={cx(field, 'appearance-auto bg-surface px-2')}>
          <option value="tcp">TCP</option>
          <option value="udp">UDP</option>
        </select>
        <Button size="sm" className="ms-auto" onClick={check} loading={busy} disabled={!to || !portOK}>
          {t('path.check')}
        </Button>
      </div>
      {failed && <p className="mt-2 text-xs text-error">{t('common.error')}</p>}
      {path && (
        <div className="mt-3">
          {path.reason ? (
            <p className="text-xs text-muted">{t('path.noSubnet')}</p>
          ) : (
            <>
              <p className={cx('flex items-center gap-1.5 text-sm font-medium', path.reachable ? 'text-success' : 'text-error')}>
                {path.reachable ? <Check size={16} /> : <X size={16} />}
                {t(path.reachable ? 'path.ok' : 'path.blocked')}
              </p>
              <p className="mt-0.5 text-[11px] text-muted" dir="auto">
                {t('path.subnets', { from: path.fromSubnet || '', to: path.toSubnet || '' })}
              </p>
              <ol className="aa-route mt-3">
                {path.steps.map((s, i) => {
                  const cut = path.steps.findIndex((x) => !x.ok)
                  const unreached = cut >= 0 && i > cut
                  return (
                  <li key={i} className={cx(unreached ? 'is-unreached' : !s.ok ? 'is-blocked' : s.partial ? 'is-partial' : 'is-ok')}>
                    <span className="aa-stop">{unreached ? null : !s.ok ? <X size={12} strokeWidth={3} /> : s.partial ? <AlertTriangle size={11} strokeWidth={2.5} /> : <Check size={12} strokeWidth={3} />}</span>
                    <span className="min-w-0 flex-1 leading-5">
                      <span className="font-medium">{t(('path.step.' + s.kind) as 'path.step.route')}</span>
                      {s.name &&
                        (s.id ? (
                          <button type="button" onClick={() => onOpen(s.id!)} className="ms-1 text-primary hover:underline" dir="auto">
                            {s.name}
                          </button>
                        ) : (
                          <span className="ms-1" dir="auto">
                            {s.name}
                          </span>
                        ))}
                      <span className="block font-mono text-[11px] text-muted" dir="ltr">
                        {s.rule || t('path.noRule')}
                        {s.partial ? ' · ' + t('path.partial') : ''}
                      </span>
                    </span>
                  </li>
                  )
                })}
              </ol>
            </>
          )}
        </div>
      )}
    </section>
  )
}

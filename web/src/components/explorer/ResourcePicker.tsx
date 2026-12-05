import { useEffect, useId, useState } from 'react'
import { Plus, Search } from 'lucide-react'
import { get } from '../../lib/api'
import { ADR_LIMITS, type Hit } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { cx } from '../ui'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

/** Names of the resources picked on this page, to label their chips. */
const labels = new Map<string, string>()
export const resourceLabel = (id: string, fallback: string) => labels.get(id) || fallback

/** Searches the scan on screen and offers the resources to link; an identifier typed in full can be added as it is. */
export function ResourcePicker({ scanId, linked, onAdd }: { scanId: string; linked: string[]; onAdd: (id: string) => void }) {
  const { t } = useI18n()
  const [q, setQ] = useState('')
  const [hits, setHits] = useState<Hit[]>([])
  const [active, setActive] = useState(0)
  const id = useId()
  const query = q.trim()
  const full = linked.length >= ADR_LIMITS.resources

  useEffect(() => {
    if (!query) {
      setHits([])
      return
    }
    let live = true
    const timer = window.setTimeout(() => {
      get<{ hits: Hit[] }>(`/scans/${scanId}/search?q=${encodeURIComponent(query.slice(0, 200))}`)
        .then((r) => live && setHits(r.hits))
        .catch(() => live && setHits([]))
    }, 250)
    return () => {
      live = false
      window.clearTimeout(timer)
    }
  }, [scanId, query])
  useEffect(() => setActive(0), [query])

  const items: { id: string; name: string; type: string; sub: string; raw: boolean }[] = hits
    .filter((h) => !linked.includes(h.id))
    .map((h) => ({ id: h.id, name: h.name, type: h.type, sub: [typeName(h.type), h.program, h.env].filter(Boolean).join(' · '), raw: false }))
  if (query.startsWith('arn:') && query.length <= ADR_LIMITS.resource && !linked.includes(query) && !items.some((i) => i.id === query))
    items.push({ id: query, name: t('adr.resources.addId', { id: query }), type: '', sub: '', raw: true })

  const pick = (i: number) => {
    const it = items[i]
    if (!it || full) return
    if (!it.raw) labels.set(it.id, it.name)
    onAdd(it.id)
    setQ('')
  }

  return (
    <div>
      <label htmlFor={id} className="text-[13px] font-medium text-muted">
        {t('adr.resources.search')}
      </label>
      <div className="mt-1.5 flex h-12 items-center gap-2 rounded-[4px] border border-outline px-3 focus-within:border-primary focus-within:ring-1 focus-within:ring-primary">
        <Search size={18} className="shrink-0 text-muted" aria-hidden />
        <input
          id={id}
          role="combobox"
          aria-expanded={!!query && items.length > 0}
          aria-controls={id + '-list'}
          aria-activedescendant={query && items[active] ? id + '-' + active : undefined}
          aria-describedby={id + '-hint'}
          value={q}
          disabled={full}
          onChange={(e) => setQ(e.target.value)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault()
              setActive((a) => Math.min(a + 1, items.length - 1))
            } else if (e.key === 'ArrowUp') {
              e.preventDefault()
              setActive((a) => Math.max(a - 1, 0))
            } else if (e.key === 'Enter') {
              e.preventDefault()
              pick(active)
            }
          }}
          className="min-w-0 flex-1 bg-transparent text-[15px] outline-none disabled:opacity-50"
        />
      </div>
      <p id={id + '-hint'} className="mt-1.5 text-xs text-muted">
        {full ? t('adr.resources.max', { max: ADR_LIMITS.resources }) : t('adr.resources.hint', { max: ADR_LIMITS.resources })}
      </p>
      {query && !full && (
        <ul id={id + '-list'} role="listbox" aria-label={t('adr.resources.search')} className="mt-1 max-h-56 overflow-y-auto rounded-lg border border-line">
          {items.length === 0 && <li className="px-3 py-3 text-sm text-muted">{t('adr.resources.none')}</li>}
          {items.map((it, i) => (
            <li key={it.id} role="presentation">
              <button
                type="button"
                id={id + '-' + i}
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onClick={() => pick(i)}
                className={cx('flex min-h-10 w-full items-center gap-3 px-3 py-1.5 text-start', i === active && 'bg-fg/6')}
              >
                {it.raw ? <Plus size={20} className="shrink-0 text-primary" aria-hidden /> : <TypeIcon type={it.type} size={24} />}
                <span className="min-w-0 flex-1">
                  <span className={cx('block text-sm [overflow-wrap:anywhere]', it.raw && 'font-mono text-xs')} dir={it.raw ? 'ltr' : 'auto'}>
                    {it.name}
                  </span>
                  {it.sub && <span className="block truncate text-[11px] text-muted">{it.sub}</span>}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}

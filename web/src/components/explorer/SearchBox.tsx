import { useEffect, useId, useMemo, useRef, useState } from 'react'
import { ListFilter, Search, X } from 'lucide-react'
import { get } from '../../lib/api'
import type { Hit, VNode } from '../../lib/explorer'
import { useI18n } from '../../lib/i18n'
import { cx } from '../ui'
import { typeName } from './icons'
import { TypeIcon } from './TypeIcon'

/** Finds a resource in the diagram, or anywhere in the scan; or draws every block containing the words. */
export function SearchBox({ scanId, nodes, onPick, onKeywords }: { scanId: string; nodes: VNode[]; onPick: (id: string, inView: boolean) => void; onKeywords?: (words: string) => void }) {
  const { t } = useI18n()
  const [q, setQ] = useState('')
  const [open, setOpen] = useState(false)
  const [remote, setRemote] = useState<Hit[]>([])
  const [active, setActive] = useState(0)
  const box = useRef<HTMLDivElement>(null)
  const listId = useId()
  const query = q.trim().toLowerCase()

  const local = useMemo(() => {
    if (!query) return []
    return nodes
      .filter((n) => n.name.toLowerCase().includes(query) || (n.sub || '').toLowerCase().includes(query) || n.id.toLowerCase().includes(query))
      .sort((a, b) => Number(!a.name.toLowerCase().startsWith(query)) - Number(!b.name.toLowerCase().startsWith(query)) || a.name.localeCompare(b.name))
      .slice(0, 8)
  }, [nodes, query])

  useEffect(() => {
    if (!query) {
      setRemote([])
      return
    }
    let live = true
    const timer = window.setTimeout(() => {
      get<{ hits: Hit[] }>(`/scans/${scanId}/search?q=${encodeURIComponent(query)}`)
        .then((r) => live && setRemote(r.hits))
        .catch(() => live && setRemote([]))
    }, 250)
    return () => {
      live = false
      window.clearTimeout(timer)
    }
  }, [scanId, query])

  const inView = useMemo(() => new Set(nodes.map((n) => n.id)), [nodes])
  const others = remote.filter((h) => !inView.has(h.id)).slice(0, 8)
  const keywords = onKeywords && query.length >= 2
  const items = [
    ...(keywords ? [{ id: '', name: t('explorer.search.showAll', { q: q.trim() }), type: '', sub: t('explorer.search.showAllHint'), view: true, all: true }] : []),
    ...local.map((n) => ({ id: n.id, name: n.name, type: n.type, sub: n.sub, view: true, all: false })),
    ...others.map((h) => ({ id: h.id, name: h.name, type: h.type, sub: [h.program, h.env].filter(Boolean).join(' · '), view: false, all: false })),
  ]
  const firstLocal = keywords ? 1 : 0

  useEffect(() => setActive(0), [query])
  useEffect(() => {
    const onDown = (e: MouseEvent) => {
      if (box.current && !box.current.contains(e.target as Node)) setOpen(false)
    }
    document.addEventListener('mousedown', onDown)
    return () => document.removeEventListener('mousedown', onDown)
  }, [])

  const choose = (i: number) => {
    const it = items[i]
    if (!it) return
    if (it.all) onKeywords?.(q.trim())
    else onPick(it.id, it.view)
    setOpen(false)
  }

  return (
    <div ref={box} className="relative w-full max-w-sm">
      <div className="flex h-10 items-center gap-2 rounded-md bg-surface-1 px-3.5 focus-within:bg-surface focus-within:shadow-e1 focus-within:ring-1 focus-within:ring-line">
        <Search size={18} className="shrink-0 text-muted" />
        <input
          role="combobox"
          aria-expanded={open && items.length > 0}
          aria-controls={listId}
          aria-activedescendant={open && items[active] ? listId + '-' + active : undefined}
          aria-label={t('explorer.search')}
          value={q}
          placeholder={t('explorer.search')}
          onChange={(e) => {
            setQ(e.target.value)
            setOpen(true)
          }}
          onFocus={() => setOpen(true)}
          onKeyDown={(e) => {
            if (e.key === 'ArrowDown') {
              e.preventDefault()
              setActive((a) => Math.min(a + 1, items.length - 1))
            } else if (e.key === 'ArrowUp') {
              e.preventDefault()
              setActive((a) => Math.max(a - 1, 0))
            } else if (e.key === 'Enter') {
              e.preventDefault()
              choose(active)
            } else if (e.key === 'Escape') setOpen(false)
          }}
          className="min-w-0 flex-1 bg-transparent text-sm outline-none"
        />
        {q && (
          <button type="button" onClick={() => setQ('')} className="rounded-full p-0.5 text-muted hover:bg-fg/8" aria-label={t('common.clear')}>
            <X size={16} />
          </button>
        )}
      </div>
      {open && query && (
        <div className="absolute inset-x-0 top-12 z-40 max-h-[60vh] overflow-y-auto rounded-lg bg-surface py-2 shadow-e2 ring-1 ring-line/60" id={listId} role="listbox">
          {items.length === 0 && <div className="px-4 py-3 text-sm text-muted">{t('explorer.search.none')}</div>}
          {items.map((it, i) => (
            <div key={it.all ? '__all' : it.id}>
              {(i === firstLocal && it.view && !it.all) || (i === firstLocal + local.length && !it.view) ? (
                <div className="px-4 pt-2 pb-1 text-[11px] font-medium tracking-wide text-muted">{it.view ? t('explorer.search.inView') : t('explorer.search.inAccount')}</div>
              ) : null}
              <button
                type="button"
                id={listId + '-' + i}
                role="option"
                aria-selected={i === active}
                onMouseEnter={() => setActive(i)}
                onClick={() => choose(i)}
                className={cx('flex w-full items-center gap-3 px-4 py-1.5 text-start', i === active && 'bg-fg/6', it.all && 'border-b border-line/60 pb-2')}
              >
                {it.all ? (
                  <span className="flex size-6 shrink-0 items-center justify-center rounded-md bg-primary-c text-on-primary-c">
                    <ListFilter size={15} />
                  </span>
                ) : (
                  <TypeIcon type={it.type} sub={it.sub} size={24} />
                )}
                <span className="min-w-0 flex-1">
                  <span className={cx('block truncate text-sm', it.all && 'font-medium text-primary')} dir="auto">
                    {it.name}
                  </span>
                  <span className="block truncate text-[11px] text-muted">{it.all ? it.sub : [typeName(it.type), it.sub].filter(Boolean).join(' · ')}</span>
                </span>
              </button>
            </div>
          ))}
        </div>
      )}
    </div>
  )
}

import { useEffect, useMemo, useState } from 'react'
import { ListChecks, Search } from 'lucide-react'
import type { Scope } from '../../lib/api'
import { sortEnvs, type Outline } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { Link } from '../../lib/router'
import { Button, cx, Dialog, Tabs } from '../ui'
import { TypeIcon } from './TypeIcon'

type Tab = 'program' | 'entry' | 'vpc' | 'tag' | 'keyword'

/** Dialog to choose what the explorer draws: a program (and environment), an entry point, VPCs, a tag, keywords or everything. */
export function ScopePicker({
  open,
  onClose,
  outline,
  current,
  onPick,
  reviewHref,
}: {
  open: boolean
  onClose: () => void
  outline: Outline
  current: Scope
  onPick: (s: Scope) => void
  /** page where the classification into programs and environments is checked */
  reviewHref?: string
}) {
  const { t } = useI18n()
  const f = useFormat()
  const [tab, setTab] = useState<Tab>(current.kind === 'all' ? 'program' : current.kind)
  const [q, setQ] = useState('')
  const [chosen, setChosen] = useState<Set<string>>(new Set())
  const [words, setWords] = useState('')
  const query = q.trim().toLowerCase()
  const has = (...xs: (string | undefined)[]) => !query || xs.some((x) => x?.toLowerCase().includes(query))

  // every opening starts from the scope on screen
  useEffect(() => {
    if (!open) return
    setTab(current.kind === 'all' ? 'program' : current.kind)
    setChosen(new Set(current.kind === 'vpc' ? (current.vpc || '').split(',').filter(Boolean) : []))
    setWords(current.kind === 'keyword' ? current.keywords || '' : '')
  }, [open]) // eslint-disable-line react-hooks/exhaustive-deps

  const toggle = (id: string) =>
    setChosen((cur) => {
      const next = new Set(cur)
      if (next.has(id)) next.delete(id)
      else next.add(id)
      return next
    })

  const pick = (s: Scope) => {
    onPick(s)
    onClose()
  }

  const programs = useMemo(() => outline.programs.filter((p) => has(p.name, ...Object.keys(p.envs))), [outline, query]) // eslint-disable-line react-hooks/exhaustive-deps
  const entries = useMemo(() => outline.entries.filter((e) => has(e.name, e.program, e.env, e.type)), [outline, query]) // eslint-disable-line react-hooks/exhaustive-deps
  const vpcs = useMemo(() => outline.vpcs.filter((v) => has(v.name, v.id, v.cidr, v.region)), [outline, query]) // eslint-disable-line react-hooks/exhaustive-deps
  const tags = useMemo(() => outline.tags.filter((tg) => has(tg.key, ...Object.keys(tg.values))), [outline, query]) // eslint-disable-line react-hooks/exhaustive-deps

  const chip = (active: boolean) =>
    cx('inline-flex h-7 items-center gap-1 rounded-lg border px-2.5 text-xs whitespace-nowrap', active ? 'border-transparent bg-secondary-c text-on-secondary-c' : 'border-line hover:bg-fg/5')

  return (
    <Dialog open={open} onClose={onClose} title={t('explorer.scope.pick')} wide>
      <div className="flex flex-wrap items-center gap-2">
        <button type="button" onClick={() => pick({ kind: 'all' })} className={chip(current.kind === 'all')}>
          {t('projects.scopeAll')}
        </button>
        <label className="ms-auto flex h-9 w-full items-center gap-2 rounded-md bg-surface-1 px-3 text-sm focus-within:ring-2 focus-within:ring-primary/40 sm:w-64">
          <Search size={16} className="shrink-0 text-muted" />
          <input value={q} onChange={(e) => setQ(e.target.value)} placeholder={t('explorer.scope.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
        </label>
      </div>
      <div className="mt-3">
        <Tabs
          value={tab}
          onChange={setTab}
          items={[
            { value: 'program', label: t('explorer.scope.program'), count: programs.length },
            { value: 'entry', label: t('explorer.scope.entry'), count: entries.length },
            { value: 'vpc', label: 'VPC', count: vpcs.length },
            { value: 'tag', label: t('explorer.scope.tag'), count: tags.length },
            { value: 'keyword', label: t('explorer.scope.keywords') },
          ]}
        />
      </div>
      <div className="mt-2 min-h-72">
        {tab === 'program' && (
          <ul className="divide-y divide-line/60">
            {programs.map((p) => {
              const active = current.kind === 'program' && current.program === p.name
              return (
                <li key={p.name} className="py-2.5">
                  <div className="flex items-baseline gap-3">
                    <button type="button" onClick={() => pick({ kind: 'program', program: p.name })} className={cx('text-sm font-medium hover:underline', active && 'text-primary')}>
                      {p.name}
                    </button>
                    <span className="text-xs text-muted">
                      {t('explorer.scope.resources', { n: f.number(p.resources) })} · {t('explorer.scope.flows', { n: f.number(p.flows) })}
                    </span>
                  </div>
                  {Object.keys(p.envs).length > 0 && (
                    <div className="mt-1.5 flex flex-wrap gap-1">
                      <button type="button" onClick={() => pick({ kind: 'program', program: p.name })} className={chip(active && !current.env)}>
                        {t('explorer.scope.allEnvs')}
                      </button>
                      {sortEnvs(Object.keys(p.envs), outline.envOrder).map((env) => {
                        const n = p.envs[env]
                        return (
                          <button key={env} type="button" onClick={() => pick({ kind: 'program', program: p.name, env })} className={chip(active && current.env === env)}>
                            {env}
                            <span className="text-muted tabular-nums">{n}</span>
                          </button>
                        )
                      })}
                    </div>
                  )}
                </li>
              )
            })}
          </ul>
        )}
        {tab === 'program' && reviewHref && (
          <Link to={reviewHref} className="mt-3 inline-flex items-center gap-2 text-sm font-medium text-primary hover:underline">
            <ListChecks size={16} />
            {t('review.fromPicker')}
          </Link>
        )}
        {tab === 'entry' && (
          <ul className="-mx-2">
            {entries.map((e) => (
              <li key={e.id}>
                <button
                  type="button"
                  onClick={() => pick({ kind: 'entry', entry: e.id })}
                  className={cx('flex w-full items-center gap-3 rounded-xl px-2 py-2 text-start hover:bg-fg/5', current.kind === 'entry' && current.entry === e.id && 'bg-secondary-c')}
                >
                  <TypeIcon type={e.type} size={28} />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate text-sm" dir="ltr">
                      {e.name}
                    </span>
                    <span className="block truncate text-xs text-muted">{[e.program, e.env].filter(Boolean).join(' · ')}</span>
                  </span>
                  <span className="shrink-0 text-xs text-muted">{t('explorer.scope.flows', { n: e.flows })}</span>
                </button>
              </li>
            ))}
          </ul>
        )}
        {tab === 'vpc' && (
          <>
            <p className="pt-2 pb-1 text-xs text-muted">{t('explorer.scope.vpcHint')}</p>
            <ul className="-mx-2">
              {vpcs.map((v) => {
                const on = chosen.has(v.id)
                return (
                  <li key={v.id} className={cx('flex items-center gap-2 rounded-xl ps-3 pe-2 hover:bg-fg/5', on && 'bg-secondary-c/70')}>
                    <input type="checkbox" checked={on} onChange={() => toggle(v.id)} aria-label={v.name} className="size-4 shrink-0 accent-[var(--primary)]" />
                    <button type="button" onClick={() => pick({ kind: 'vpc', vpc: v.id })} className="flex min-w-0 flex-1 items-center gap-3 py-2 text-start">
                      <TypeIcon type="ec2:vpc" size={28} />
                      <span className="min-w-0 flex-1">
                        <span className={cx('block truncate text-sm', current.kind === 'vpc' && current.vpc === v.id && 'font-medium text-primary')}>{v.name}</span>
                        <span className="block truncate font-mono text-xs text-muted" dir="ltr">
                          {v.cidr} · {v.region}
                        </span>
                      </span>
                      <span className="shrink-0 text-xs text-muted">{t('explorer.scope.resources', { n: f.number(v.resources) })}</span>
                    </button>
                  </li>
                )
              })}
            </ul>
            {chosen.size > 0 && (
              <div className="sticky bottom-0 mt-2 flex justify-end bg-surface py-2">
                <Button size="sm" onClick={() => pick({ kind: 'vpc', vpc: [...chosen].join(',') })}>
                  {t('explorer.scope.vpcShow', { n: chosen.size })}
                </Button>
              </div>
            )}
          </>
        )}
        {tab === 'keyword' && (
          <form
            className="space-y-3 pt-3"
            onSubmit={(e) => {
              e.preventDefault()
              if (words.trim()) pick({ kind: 'keyword', keywords: words.trim() })
            }}
          >
            <p className="text-sm leading-relaxed text-muted">{t('explorer.scope.keywordsHelp')}</p>
            <div className="flex flex-wrap gap-2">
              <input
                value={words}
                onChange={(e) => setWords(e.target.value)}
                placeholder={t('explorer.scope.keywordsPlaceholder')}
                aria-label={t('explorer.scope.keywords')}
                className="h-10 min-w-0 flex-1 basis-60 rounded-xl border border-line bg-surface px-3 text-sm outline-none focus:border-primary focus:ring-2 focus:ring-primary/30"
              />
              <Button type="submit" disabled={!words.trim()}>
                {t('explorer.scope.keywordsShow')}
              </Button>
            </div>
          </form>
        )}
        {tab === 'tag' && (
          <ul className="divide-y divide-line/60">
            {tags.map((tg) => (
              <li key={tg.key} className="py-2.5">
                <div className="flex items-baseline gap-3">
                  <button type="button" onClick={() => pick({ kind: 'tag', tagKey: tg.key })} className="font-mono text-sm font-medium hover:underline" dir="ltr">
                    {tg.key}
                  </button>
                  <span className="text-xs text-muted">{t('explorer.scope.resources', { n: f.number(tg.count) })}</span>
                </div>
                <div className="mt-1.5 flex flex-wrap gap-1">
                  {Object.entries(tg.values)
                    .sort(([, a], [, b]) => b - a)
                    .slice(0, 24)
                    .map(([v, n]) => (
                      <button
                        key={v}
                        type="button"
                        onClick={() => pick({ kind: 'tag', tagKey: tg.key, tagValue: v })}
                        className={chip(current.kind === 'tag' && current.tagKey === tg.key && current.tagValue === v)}
                        dir="auto"
                      >
                        <span className="max-w-48 truncate">{v}</span>
                        <span className="text-muted tabular-nums">{n}</span>
                      </button>
                    ))}
                </div>
              </li>
            ))}
          </ul>
        )}
      </div>
    </Dialog>
  )
}

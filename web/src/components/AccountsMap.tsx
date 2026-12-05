import { lazy, Suspense, useCallback, useEffect, useMemo, useState, type ReactNode } from 'react'
import { ArrowLeft, ArrowRight, ChevronDown, FileSpreadsheet, List, Network } from 'lucide-react'
import { get } from '../lib/api'
import { accountTitle, RELATION_KINDS, type AccountLink, type AccountNode, type AccountProject, type AccountsMap } from '../lib/accounts'
import { useFormat, useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { Alert, Badge, Button, Card, cx, Dialog, EmptyState, Skeleton } from './ui'
import { FindingBadges } from './project'

const AccountsDiagram = lazy(() => import('./AccountsDiagram'))

type View = 'diagram' | 'list'

function useMedia(query: string) {
  const [on, setOn] = useState(() => window.matchMedia(query).matches)
  useEffect(() => {
    const mq = window.matchMedia(query)
    const change = () => setOn(mq.matches)
    mq.addEventListener('change', change)
    change()
    return () => mq.removeEventListener('change', change)
  }, [query])
  return on
}

const canvasHeight = 'h-[28rem] sm:h-[34rem] xl:h-[40rem]'

/** Every AWS account of a space with the links between them, from the latest scan of each project. */
export function AccountsMapTab({ spaceId, onProjects }: { spaceId: string; onProjects: () => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const [map, setMap] = useState<AccountsMap | null>(null)
  const [failed, setFailed] = useState(false)
  const wide = useMedia('(min-width: 768px)')
  const side = useMedia('(min-width: 1024px)')
  const [chosen, setChosen] = useState<View | null>(null)
  const view: View = chosen ?? (wide ? 'diagram' : 'list')
  const [selected, setSelected] = useState<string | null>(null)

  const load = useCallback(() => {
    setFailed(false)
    setMap(null)
    get<AccountsMap>(`/spaces/${spaceId}/accounts-map`)
      .then(setMap)
      .catch(() => setFailed(true))
  }, [spaceId])
  useEffect(load, [load])

  const byId = useMemo(() => new Map((map?.accounts ?? []).map((a) => [a.id, a])), [map])
  const current = selected ? byId.get(selected) : undefined
  const select = useCallback((id: string | null) => setSelected(id), [])

  if (failed)
    return (
      <EmptyState
        icon={<Network size={28} />}
        title={t('common.error')}
        action={
          <Button variant="tonal" onClick={load}>
            {t('common.retry')}
          </Button>
        }
      />
    )
  if (!map)
    return (
      <div className="space-y-3" aria-busy="true">
        <Skeleton className="h-10 w-full max-w-md" />
        <Skeleton className={canvasHeight} />
      </div>
    )
  if (!map.accounts.length)
    return (
      <div className="space-y-4">
        <EmptyState
          icon={<Network size={28} />}
          title={t('accounts.empty.title')}
          text={t('accounts.empty.text')}
          action={
            <Button variant="tonal" onClick={onProjects}>
              {t('accounts.empty.action')}
            </Button>
          }
        />
        <Unscanned projects={map.unscanned} />
      </div>
    )

  const panel = current && <AccountPanel account={current} map={map} byId={byId} onSelect={select} showTitle={side} />
  return (
    <div className="space-y-4">
      <Alert tone="primary">{t('accounts.intro')}</Alert>
      <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
        <div className="flex flex-wrap items-baseline gap-x-4 gap-y-1 text-sm text-muted tabular-nums">
          <span>{t('accounts.count', { n: f.number(map.accounts.length) })}</span>
          <span>{t('accounts.relations', { n: f.number(map.links.reduce((n, l) => n + l.count, 0)) })}</span>
        </div>
        <div className="ms-auto flex flex-wrap items-center gap-2">
          <div role="group" aria-label={t('accounts.view')} className="flex overflow-hidden rounded-full border border-line text-sm">
            {(['diagram', 'list'] as const).map((v) => (
              <button
                key={v}
                type="button"
                aria-pressed={view === v}
                onClick={() => setChosen(v)}
                className={cx('inline-flex h-9 items-center gap-2 px-4 not-first:border-s border-line', view === v ? 'bg-secondary-c font-medium text-on-secondary-c' : 'hover:bg-fg/5')}
              >
                {v === 'diagram' ? <Network size={16} /> : <List size={16} />}
                {t(v === 'diagram' ? 'accounts.view.diagram' : 'accounts.view.list')}
              </button>
            ))}
          </div>
          <a href={`/api/spaces/${spaceId}/accounts-map?format=csv`} download className="inline-flex h-9 items-center gap-2 rounded-full border border-line px-3 text-sm font-medium hover:bg-fg/5">
            <FileSpreadsheet size={16} className="text-muted" />
            {t('tables.csv')}
          </a>
        </div>
      </div>

      <p className="text-xs text-muted">{t('accounts.legend')}</p>
      <div className="grid items-start gap-4 lg:grid-cols-[minmax(0,1fr)_22rem]">
        <div className="min-w-0 space-y-4">
          {view === 'diagram' ? (
            <>
              <p className="text-xs text-muted">{t('accounts.diagramHint')}</p>
              <div role="group" aria-label={t('accounts.diagramLabel')} className={cx('overflow-hidden rounded-xl border border-line', canvasHeight)}>
                <Suspense fallback={<Skeleton className="h-full rounded-none" />}>
                  <AccountsDiagram accounts={map.accounts} links={map.links} selected={selected} onSelect={select} />
                </Suspense>
              </div>
            </>
          ) : (
            <AccountList accounts={map.accounts} selected={selected} onSelect={select} />
          )}
          <Unscanned projects={map.unscanned} />
        </div>
        {side && (
          <Card className="p-5 lg:sticky lg:top-20">
            {panel || <p className="text-sm text-muted">{t('accounts.selectHint')}</p>}
          </Card>
        )}
      </div>
      {!side && current && (
        <Dialog open onClose={() => setSelected(null)} title={accountTitle(current)} wide>
          <div className="pb-4">{panel}</div>
        </Dialog>
      )}
    </div>
  )
}

function AccountList({ accounts, selected, onSelect }: { accounts: AccountNode[]; selected: string | null; onSelect: (id: string | null) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  return (
    <Card className="@container min-h-[12rem]">
      <ul aria-label={t('accounts.listLabel')} className="divide-y divide-line/70">
        {accounts.map((a) => (
          <li key={a.id}>
            <button
              type="button"
              aria-pressed={selected === a.id}
              onClick={() => onSelect(selected === a.id ? null : a.id)}
              className={cx(
                'w-full space-y-1.5 px-4 py-3 text-start @2xl:grid @2xl:grid-cols-[minmax(0,1.4fr)_minmax(0,1fr)_8rem_9rem_6rem] @2xl:items-center @2xl:gap-x-4 @2xl:space-y-0',
                selected === a.id ? 'bg-secondary-c' : 'hover:bg-fg/5',
              )}
            >
              <span className="block min-w-0">
                <span className="flex flex-wrap items-center gap-2">
                  <span className={cx('text-sm font-medium break-words', !a.name && 'font-mono')} dir={a.name ? undefined : 'ltr'}>
                    {accountTitle(a)}
                  </span>
                  {!a.inSpace && <Badge>{t('accounts.outside')}</Badge>}
                </span>
                {a.name && (
                  <span className="block font-mono text-xs text-muted" dir="ltr">
                    {a.id}
                  </span>
                )}
              </span>
              <span className="block min-w-0 text-sm break-words text-muted">{a.projects.length ? a.projects.map((p) => p.name).join(', ') : ''}</span>
              <span className="flex flex-wrap gap-x-3 text-xs text-muted tabular-nums @2xl:block">
                {a.scanned ? (
                  <>
                    <span className="block">{t('accounts.resourcesN', { n: f.number(a.resources) })}</span>
                    <span className="block">{t('accounts.regionsN', { n: f.number(a.regions.length) })}</span>
                  </>
                ) : (
                  <span>{a.inSpace ? t('accounts.notScanned') : t('accounts.noScan')}</span>
                )}
              </span>
              <span className="block min-h-6">{a.scanned && (a.findings.high || a.findings.medium || a.findings.low) ? <FindingBadges findings={a.findings} /> : a.scanned ? <span className="text-xs text-muted">{t('accounts.none')}</span> : null}</span>
              <span className="block text-xs text-muted tabular-nums">{t('accounts.outIn', { out: f.number(a.linksOut), inn: f.number(a.linksIn) })}</span>
            </button>
          </li>
        ))}
      </ul>
    </Card>
  )
}

function Unscanned({ projects }: { projects: AccountProject[] }) {
  const { t } = useI18n()
  if (!projects.length) return null
  return (
    <Card className="p-4">
      <h2 className="text-sm font-medium">{t('accounts.unscanned.title')}</h2>
      <p className="mt-1 text-xs text-muted">{t('accounts.unscanned.text')}</p>
      <ul className="mt-2 flex flex-wrap gap-2">
        {projects.map((p) => (
          <li key={p.id}>
            <Link to={'/projects/' + p.id} className="inline-flex min-h-8 items-center gap-2 rounded-full border border-line px-3 text-sm text-primary hover:bg-primary/8">
              <span className="break-words">{p.name}</span>
              {p.env && <span className="text-xs text-muted">{p.env}</span>}
            </Link>
          </li>
        ))}
      </ul>
    </Card>
  )
}

function Fact({ label, children }: { label: string; children: ReactNode }) {
  return (
    <div className="flex items-baseline justify-between gap-4 text-sm">
      <dt className="shrink-0 text-muted">{label}</dt>
      <dd className="min-w-0 text-end break-words tabular-nums">{children}</dd>
    </div>
  )
}

function AccountPanel({ account: a, map, byId, onSelect, showTitle }: { account: AccountNode; map: AccountsMap; byId: Map<string, AccountNode>; onSelect: (id: string | null) => void; showTitle: boolean }) {
  const { t } = useI18n()
  const f = useFormat()
  const out = map.links.filter((l) => l.from === a.id)
  const inn = map.links.filter((l) => l.to === a.id)
  return (
    <div className="space-y-5">
      <div className="space-y-2">
        <div className="flex flex-wrap items-center gap-2">
          <Badge tone={a.inSpace ? 'primary' : 'neutral'}>{a.inSpace ? t('accounts.inSpace') : t('accounts.outside')}</Badge>
          {!a.scanned && <Badge>{a.inSpace ? t('accounts.notScanned') : t('accounts.noScan')}</Badge>}
        </div>
        {showTitle && <h2 className={cx('text-lg leading-7 font-medium break-words', !a.name && 'font-mono')} dir={a.name ? undefined : 'ltr'}>{accountTitle(a)}</h2>}
        {(a.name || !showTitle) && (
          <div className="font-mono text-xs break-all text-muted" dir="ltr">
            {a.id}
          </div>
        )}
      </div>

      {a.scanned && (
        <dl className="space-y-1.5">
          <Fact label={t('accounts.resources')}>{f.number(a.resources)}</Fact>
          <Fact label={t('accounts.regions')}>
            {a.regions.length ? (
              <span className="font-mono text-xs" dir="ltr">
                {a.regions.join(', ')}
              </span>
            ) : (
              '–'
            )}
          </Fact>
          {a.lastScan && <Fact label={t('accounts.lastScan')}>{f.dateTime(a.lastScan)}</Fact>}
          <Fact label={t('accounts.findings')}>{a.findings.high || a.findings.medium || a.findings.low ? <FindingBadges findings={a.findings} /> : t('accounts.none')}</Fact>
        </dl>
      )}

      {a.projects.length > 0 && (
        <section>
          <h3 className="mb-1 text-sm font-medium">{t('accounts.projects')}</h3>
          <ul className="space-y-0.5">
            {a.projects.map((p) => (
              <li key={p.id} className="flex flex-wrap items-center gap-2 text-sm">
                <Link to={p.scanned ? `/projects/${p.id}/explore` : `/projects/${p.id}`} className="inline-flex min-h-8 items-center text-primary break-words hover:underline" title={t(p.scanned ? 'accounts.openExplorer' : 'accounts.openProject')}>
                  {p.name}
                </Link>
                {p.env && <span className="text-xs text-muted">{p.env}</span>}
                {!p.scanned && <Badge>{t('accounts.notScanned')}</Badge>}
              </li>
            ))}
          </ul>
        </section>
      )}

      <LinkSection title={t('accounts.outbound')} links={out} dir="out" byId={byId} onSelect={onSelect} />
      <LinkSection title={t('accounts.inbound')} links={inn} dir="in" byId={byId} onSelect={onSelect} />
      {!out.length && !inn.length && a.scanned && <p className="text-sm text-muted">{t('accounts.noLinks')}</p>}
    </div>
  )
}

function LinkSection({ title, links, dir, byId, onSelect }: { title: string; links: AccountLink[]; dir: 'out' | 'in'; byId: Map<string, AccountNode>; onSelect: (id: string | null) => void }) {
  if (!links.length) return null
  return (
    <section>
      <h3 className="mb-1 text-sm font-medium">{title}</h3>
      <div className="divide-y divide-line/70 rounded-lg border border-line">
        {links.map((l) => {
          const other = dir === 'out' ? l.to : l.from
          return <LinkItem key={l.from + l.to} link={l} dir={dir} other={byId.get(other) ?? { id: other, name: '', inSpace: false, scanned: false, projects: [], resources: 0, findings: { high: 0, medium: 0, low: 0, info: 0 }, regions: [], linksOut: 0, linksIn: 0 }} onSelect={onSelect} />
        })}
      </div>
    </section>
  )
}

function LinkItem({ link, dir, other, onSelect }: { link: AccountLink; dir: 'out' | 'in'; other: AccountNode; onSelect: (id: string | null) => void }) {
  const { t } = useI18n()
  const f = useFormat()
  const Arrow = dir === 'out' ? ArrowRight : ArrowLeft
  return (
    <details className="group">
      <summary className="flex min-h-11 cursor-pointer list-none items-center gap-2 px-3 py-2 hover:bg-fg/5 [&::-webkit-details-marker]:hidden">
        <Arrow size={16} className="shrink-0 text-muted rtl:rotate-180" aria-hidden />
        <span className="min-w-0 flex-1 text-sm">
          <span className={cx('block break-words', other.name ? 'font-medium' : 'font-mono text-xs')} dir={other.name ? undefined : 'ltr'}>
            {accountTitle(other)}
          </span>
          {other.name && (
            <span className="block font-mono text-xs text-muted" dir="ltr">
              {other.id}
            </span>
          )}
        </span>
        <span className="shrink-0 text-sm tabular-nums">{f.number(link.count)}</span>
        <ChevronDown size={16} className="shrink-0 text-muted transition-transform group-open:rotate-180" aria-hidden />
      </summary>
      <div className="space-y-2 border-t border-line/70 px-3 py-2">
        <div className="flex flex-wrap gap-1">
          {RELATION_KINDS.filter((k) => link.kinds[k]).map((k) => (
            <Badge key={k}>
              {t(('accounts.kind.' + k) as 'accounts.kind.traffic')} {f.number(link.kinds[k]!)}
            </Badge>
          ))}
        </div>
        <ul className="space-y-2">
          {link.examples.map((x, i) => (
            <li key={i} className="text-xs">
              <div className="flex flex-wrap gap-x-2 text-muted">
                <span className="font-mono" dir="ltr">
                  {x.kind}
                </span>
                {x.label && (
                  <span className="font-mono break-all" dir="ltr">
                    {x.label}
                  </span>
                )}
              </div>
              <div className="font-mono break-all" dir="ltr">
                {x.sourceName}
              </div>
              {x.source !== x.target && (
                <div className="font-mono break-all text-muted" dir="ltr">
                  → {x.targetName}
                </div>
              )}
            </li>
          ))}
        </ul>
        {link.count > link.examples.length && <p className="text-xs text-muted tabular-nums">{t('accounts.moreRelations', { n: f.number(link.count - link.examples.length) })}</p>}
        <Button variant="text" size="sm" onClick={() => onSelect(other.id)}>
          {t('accounts.showAccount')}
        </Button>
      </div>
    </details>
  )
}

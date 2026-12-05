import { useEffect, useState } from 'react'
import { AlertTriangle, Cable, Check, FolderPlus, Radar, Star, X } from 'lucide-react'
import { get, type Project, type Scan, type Space } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { Link, useRouter } from '../lib/router'
import { useMe } from '../lib/session'
import { ProjectCard } from '../components/project'
import { Button, Card, cx, Skeleton, Spinner } from '../components/ui'
import { NewSpaceDialog } from './Spaces'

type BoardScan = Scan & { project: string }

interface Dashboard {
  projects: Project[]
  scans: BoardScan[]
  totals: Record<string, number>
}

type BoardState = Scan['status'] | 'partial'

function boardState(s: BoardScan): BoardState {
  return s.status === 'done' && (s.summary.denied || 0) > 0 ? 'partial' : s.status
}

function ScanState({ state, denied }: { state: BoardState; denied: number }) {
  const { t } = useI18n()
  if (state === 'running')
    return (
      <span className="inline-flex items-center gap-1.5 font-medium text-primary">
        <Spinner size={14} />
        {t('scan.status.running')}
      </span>
    )
  if (state === 'failed')
    return (
      <span className="inline-flex items-center gap-1.5 font-medium text-error">
        <X size={16} />
        {t('scan.status.failed')}
      </span>
    )
  if (state === 'partial')
    return (
      <span className="inline-flex flex-col text-warning">
        <span className="inline-flex items-center gap-1.5 font-medium">
          <AlertTriangle size={15} />
          {t('home.partial')}
        </span>
        <span className="text-xs">{t('scan.denied', { n: denied })}</span>
      </span>
    )
  if (state === 'queued') return <span className="font-medium text-muted">{t('scan.status.queued')}</span>
  return (
    <span className="inline-flex items-center gap-1.5 font-medium text-success">
      <Check size={16} />
      {t('scan.status.done')}
    </span>
  )
}

/** Findings of one scan in a table cell: a coloured square and a count per severity. */
function FindingCounts({ findings }: { findings?: Record<string, number> }) {
  const { t } = useI18n()
  const f = useFormat()
  const sev: [string, string, string][] = [
    ['high', 'bg-error', t('scan.sevHigh')],
    ['medium', 'bg-amber', t('scan.sevMedium')],
    ['low', 'bg-outline', t('scan.sevLow')],
  ]
  return (
    <span className="inline-flex gap-3 tabular-nums">
      {sev.map(([k, dot, label]) => (
        <span key={k} className="inline-flex items-center gap-1.5" title={label}>
          <span className={cx('size-2.5 rounded-full', dot)} aria-hidden />
          <span className={cx('font-medium', k === 'high' && (findings?.high || 0) > 0 && 'text-error')}>{f.number(findings?.[k] || 0)}</span>
          <span className="sr-only">{label}</span>
        </span>
      ))}
    </span>
  )
}

/** The latest scans; a scan's state tints its row. */
function ScanTable({ scans }: { scans: BoardScan[] }) {
  const { t, lang } = useI18n()
  const f = useFormat()
  const { navigate } = useRouter()
  if (scans.length === 0) return <p className="px-5 py-6 text-sm text-muted">{t('home.noScans')}</p>
  const time = new Intl.DateTimeFormat(lang, { hour: '2-digit', minute: '2-digit' })
  const day = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'short' })
  return (
    <table className="w-full text-sm">
      <thead>
        <tr className="border-b border-line text-xs text-muted">
          <th className="py-2.5 ps-4 pe-3 text-start font-medium">{t('home.col.time')}</th>
          <th className="px-3 py-2.5 text-start font-medium">{t('home.col.project')}</th>
          <th className="hidden px-3 py-2.5 text-start font-medium xl:table-cell">{t('scan.regions')}</th>
          <th className="hidden px-3 py-2.5 text-end font-medium sm:table-cell">{t('scan.resources')}</th>
          <th className="hidden px-3 py-2.5 text-start font-medium md:table-cell">{t('home.col.findings')}</th>
          <th className="py-2.5 ps-3 pe-4 text-start font-medium">{t('common.status')}</th>
        </tr>
      </thead>
      <tbody>
        {scans.map((s) => {
          const state = boardState(s)
          return (
            <tr
              key={s.id}
              onClick={() => navigate('/projects/' + s.projectId)}
              className={cx(
                'h-16 cursor-pointer border-b border-line align-top transition-colors last:border-b-0 hover:bg-fg/4',
                state === 'failed' && 'bg-error-c/50',
                state === 'partial' && 'bg-warning-c/50',
                state === 'running' && 'bg-primary-c/50',
              )}
            >
              <td className="py-3 ps-4 pe-3 whitespace-nowrap">
                <span className="block text-base leading-5 font-medium tabular-nums">{time.format(new Date(s.createdAt))}</span>
                <span className="text-xs text-muted">{day.format(new Date(s.createdAt))}</span>
              </td>
              <td className="w-full max-w-0 px-3 py-3">
                <Link to={'/projects/' + s.projectId} onClick={(e) => e.stopPropagation()} className="block truncate font-medium hover:underline" dir="auto">
                  {s.project}
                </Link>
                <span className="block truncate font-mono text-xs text-muted" dir="ltr">
                  {s.summary.alias || s.summary.account || ''}
                </span>
              </td>
              <td className="hidden px-3 py-3 xl:table-cell" dir="ltr">
                <span className="flex flex-wrap gap-1">
                  {(s.summary.regions || []).slice(0, 3).map((r) => (
                    <span key={r} className="inline-flex h-6 items-center rounded-lg bg-surface-2 px-2 font-mono text-xs whitespace-nowrap">
                      {r}
                    </span>
                  ))}
                  {(s.summary.regions || []).length > 3 && <span className="self-center text-xs text-muted">+{(s.summary.regions || []).length - 3}</span>}
                </span>
              </td>
              <td className="hidden px-3 py-3 text-end font-medium tabular-nums sm:table-cell">{s.status === 'done' ? f.number(s.summary.resources || 0) : '–'}</td>
              <td className="hidden px-3 py-3 whitespace-nowrap md:table-cell">{s.status === 'done' && <FindingCounts findings={s.summary.findings} />}</td>
              <td className="py-3 ps-3 pe-4 whitespace-nowrap">
                <ScanState state={state} denied={s.summary.denied || 0} />
              </td>
            </tr>
          )
        })}
      </tbody>
    </table>
  )
}

/** Findings of the latest finished scan of each project, by severity. */
function FindingsPanel({ scans }: { scans: BoardScan[] }) {
  const { t } = useI18n()
  const f = useFormat()
  const seen = new Set<string>()
  const sum: Record<string, number> = {}
  for (const s of scans) {
    if (s.status !== 'done' || seen.has(s.projectId)) continue
    seen.add(s.projectId)
    for (const [k, v] of Object.entries(s.summary.findings || {})) sum[k] = (sum[k] || 0) + v
  }
  const rows: [string, string, string][] = [
    ['high', t('scan.sevHigh'), 'bg-error'],
    ['medium', t('scan.sevMedium'), 'bg-amber'],
    ['low', t('scan.sevLow'), 'bg-outline'],
  ]
  return (
    <Card className="px-5 pt-4 pb-2">
      <h2 className="text-sm font-medium">{t('home.col.findings')}</h2>
      <dl className="mt-2 divide-y divide-line">
        {rows.map(([k, label, dot]) => (
          <div key={k} className="flex items-center gap-3 py-3">
            <span className={cx('size-3 shrink-0 rounded-full', dot)} />
            <dt className="flex-1 text-sm">{label}</dt>
            <dd className={cx('text-xl font-medium tabular-nums', k === 'high' && (sum.high || 0) > 0 && 'text-error')}>{f.number(sum[k] || 0)}</dd>
          </div>
        ))}
      </dl>
    </Card>
  )
}

export function DashboardPage() {
  const me = useMe()
  const { t } = useI18n()
  const f = useFormat()
  const { navigate } = useRouter()
  const [data, setData] = useState<Dashboard | null>(null)
  const [spaces, setSpaces] = useState<Space[]>([])
  const [creating, setCreating] = useState(false)

  const load = () => {
    get<Dashboard>('/dashboard').then(setData).catch(() => setData({ projects: [], scans: [], totals: {} }))
    get<Space[]>('/spaces').then(setSpaces).catch(() => {})
  }
  useEffect(load, [])

  const canCreate = me.user.role === 'admin' || me.user.role === 'architect'
  const spaceName = (id: string) => spaces.find((s) => s.id === id)?.name
  const favorites = data?.projects.filter((p) => p.favorite) || []
  const others = data?.projects.filter((p) => !p.favorite) || []
  const first = me.user.name.split(' ')[0]
  const latest = data?.scans.find((s) => s.status === 'done')
  const facts: [string, number, boolean][] = data
    ? [
        [t('home.spaces'), data.totals.spaces || 0, false],
        [t('home.projects'), data.totals.projects || 0, false],
        [t('home.resources'), data.totals.resources || 0, false],
      ]
    : []

  return (
    <div className="aa-enter">
      <div className="mb-7 flex flex-col items-start gap-x-6 gap-y-4 sm:flex-row sm:items-end">
        <div className="min-w-0 flex-1">
          <h1 className="text-[28px] leading-9 font-normal">{first ? t('home.hello', { name: first }) : t('home.helloAnon')}</h1>
          {data && (data.projects.length > 0 || spaces.length > 0) ? (
            <p className="mt-1.5 flex min-h-5 flex-wrap gap-x-4 gap-y-1 text-sm text-muted">
              {facts.map(([label, n, alert]) => (
                <span key={label} className="whitespace-nowrap">
                  {label} <b className={cx('font-medium tabular-nums', alert ? 'text-error' : 'text-fg')}>{f.number(n)}</b>
                </span>
              ))}
            </p>
          ) : data ? (
            <p className="mt-1 text-muted">{t('home.subtitle')}</p>
          ) : (
            <Skeleton className="mt-2 h-5 w-72 max-w-full" />
          )}
        </div>
        {latest ? (
          <Button icon={<Radar size={18} />} onClick={() => navigate('/projects/' + latest.projectId + '/explore')}>
            {t('home.openLatest')}
          </Button>
        ) : (
          !data && <Skeleton className="h-10 w-48 rounded-full" />
        )}
      </div>

      {!data ? (
        <Skeleton className="h-72" />
      ) : data.projects.length === 0 && spaces.length === 0 ? (
        <Onboarding canCreate={canCreate} onCreate={() => setCreating(true)} />
      ) : (
        <>
          <div className="grid gap-6 xl:grid-cols-[minmax(0,1fr)_260px]">
            <section className="min-w-0">
              <h2 className="mb-3 text-lg font-medium">{t('home.recent')}</h2>
              <Card className="overflow-x-auto">
                <ScanTable scans={data.scans} />
              </Card>
            </section>
            <div className="min-w-0 xl:pt-10">
              <FindingsPanel scans={data.scans} />
            </div>
          </div>

          <div className="mt-10 min-w-0">
            {favorites.length === 0 ? (
              <p className="flex items-center gap-2 text-sm text-muted">
                <Star size={16} aria-hidden /> {t('home.noFavorites')}
              </p>
            ) : (
              <>
                <h2 className="mb-4 flex items-center gap-2 text-lg font-medium">
                  <Star size={20} className="text-muted" aria-hidden /> {t('home.favorites')}
                </h2>
                <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
                  {favorites.map((p) => (
                    <ProjectCard key={p.id} project={p} spaceName={spaceName(p.spaceId)} onFavorite={load} />
                  ))}
                </div>
              </>
            )}
            {others.length > 0 && (
              <>
                <h2 className="mt-10 mb-4 text-lg font-medium">{t('home.allProjects')}</h2>
                <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
                  {others.slice(0, 9).map((p) => (
                    <ProjectCard key={p.id} project={p} spaceName={spaceName(p.spaceId)} onFavorite={load} />
                  ))}
                </div>
                {others.length > 9 && (
                  <div className="mt-4">
                    <Button variant="text" onClick={() => navigate('/spaces')}>
                      {t('nav.spaces')}
                    </Button>
                  </div>
                )}
              </>
            )}
          </div>
        </>
      )}
      <NewSpaceDialog open={creating} onClose={() => setCreating(false)} onCreated={(sp) => navigate('/spaces/' + sp.id)} />
    </div>
  )
}

function Onboarding({ canCreate, onCreate }: { canCreate: boolean; onCreate: () => void }) {
  const { t } = useI18n()
  const steps = [
    { icon: <FolderPlus size={22} />, title: t('onboard.s1'), text: t('onboard.s1d') },
    { icon: <Cable size={22} />, title: t('onboard.s2'), text: t('onboard.s2d') },
    { icon: <Radar size={22} />, title: t('onboard.s3'), text: t('onboard.s3d') },
  ]
  return (
    <Card className="p-8">
      <h2 className="text-xl font-medium">{t('onboard.title')}</h2>
      {canCreate ? (
        <>
          <ol className="mt-6 grid gap-6 md:grid-cols-3">
            {steps.map((s, i) => (
              <li key={i} className="flex flex-col gap-3">
                <div className="flex size-11 items-center justify-center rounded-full bg-primary-c text-on-primary-c">
                  {s.icon}
                </div>
                <div className="font-medium">
                  {i + 1}. {s.title}
                </div>
                <p className="text-sm leading-relaxed text-muted">{s.text}</p>
              </li>
            ))}
          </ol>
          <div className="mt-8">
            <Button icon={<FolderPlus size={18} />} onClick={onCreate}>
              {t('onboard.cta')}
            </Button>
          </div>
        </>
      ) : (
        <p className="mt-3 text-sm text-muted">{t('onboard.reader')}</p>
      )}
    </Card>
  )
}

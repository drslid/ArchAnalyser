import { useCallback, useEffect, useRef, useState } from 'react'
import { Boxes, FileJson, FileSpreadsheet, FileText, ListChecks, MoreVertical, Network, Pencil, Play, Radar, Trash2, X } from 'lucide-react'
import { ApiError, del, get, post, type Connection, type Project, type Scan, type Space } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { Link, match, useRouter } from '../lib/router'
import { errorText, useToast } from '../lib/session'
import { FavoriteButton, FindingBadges, ScanStatus } from '../components/project'
import { Alert, Badge, Button, Card, Confirm, cx, EmptyState, IconButton, LinearProgress, Menu, MenuItem, PageHeader, Skeleton } from '../components/ui'
import { ProjectDialog } from './Space'
import { connectionState } from '../components/connections'
import { ScheduleCard } from '../components/schedule'
import { CostCard } from '../components/costs'
import { scopeLabel, scopeParams } from '../lib/explorer'

interface ProjectData {
  project: Project
  space: Space
  connection: Connection | null
  scans: Scan[]
  canWrite: boolean
}

export function ProjectPage() {
  const { path, navigate } = useRouter()
  const id = match('/projects/:id', path)!.id
  const { t, lang } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [data, setData] = useState<ProjectData | null>(null)
  const [missing, setMissing] = useState(false)
  const [editing, setEditing] = useState(false)
  const [deleting, setDeleting] = useState(false)
  const [deletingScan, setDeletingScan] = useState<Scan | null>(null)
  const [starting, setStarting] = useState(false)
  const [customConventions, setCustomConventions] = useState<boolean | null>(null)
  const timer = useRef<number>(0)

  const load = useCallback(() => {
    return get<ProjectData>('/projects/' + id)
      .then((d) => {
        setData(d)
        return d
      })
      .catch(() => {
        setMissing(true)
        return null
      })
  }, [id])

  useEffect(() => {
    load()
  }, [load])

  const spaceId = data?.project.spaceId
  useEffect(() => {
    if (!spaceId) return
    get<{ custom: boolean }>('/spaces/' + spaceId + '/conventions')
      .then((c) => setCustomConventions(c.custom))
      .catch(() => setCustomConventions(null))
  }, [spaceId])

  const active = data?.scans.find((s) => s.status === 'queued' || s.status === 'running')
  useEffect(() => {
    if (!active) return
    const tick = async () => {
      try {
        const r = await get<{ scan: Scan }>('/scans/' + active.id)
        if (r.scan.status === 'done' || r.scan.status === 'failed') {
          await load()
          toast(r.scan.status === 'done' ? t('scan.finished') : t('scan.failedToast') + ': ' + r.scan.error, r.scan.status === 'done' ? 'success' : 'error')
          return
        }
        setData((d) => (d ? { ...d, scans: d.scans.map((s) => (s.id === r.scan.id ? r.scan : s)) } : d))
      } catch {
        /* keep polling */
      }
      timer.current = window.setTimeout(tick, 1500)
    }
    timer.current = window.setTimeout(tick, 1000)
    return () => window.clearTimeout(timer.current)
  }, [active?.id, load, t, toast])

  if (missing) return <EmptyState icon={<Boxes size={28} />} title={t('common.notFound')} />
  if (!data) return <Skeleton className="mt-4 h-48" />
  const { project, space, connection, scans, canWrite } = data

  const start = async () => {
    setStarting(true)
    try {
      await post('/projects/' + project.id + '/scans')
      toast(t('scan.started'))
      await load()
    } catch (err) {
      const code = err instanceof ApiError ? err.code : ''
      toast(
        code === 'scan_active' ? t('scan.active') : code === 'no_connection' ? t('scan.noConnection') : code === 'connection_incomplete' ? t('scan.incomplete') : errorText(t, err),
        'error',
      )
    } finally {
      setStarting(false)
    }
  }

  const st = connection && connectionState(connection)
  const lastDone = scans.find((s) => s.status === 'done')

  return (
    <div className="aa-enter">
      <PageHeader
        eyebrow={
          <Link to={'/spaces/' + space.id} className="hover:underline">
            {space.name}
          </Link>
        }
        title={
          <span className="inline-flex items-center gap-1">
            {project.name}
            <FavoriteButton project={project} onChange={(on) => setData({ ...data, project: { ...project, favorite: on } })} />
          </span>
        }
        subtitle={project.description}
        actions={
          <>
            {lastDone && (
              <Link
                to={'/projects/' + project.id + '/explore'}
                className="inline-flex h-10 shrink-0 items-center gap-2 rounded-full bg-secondary-c ps-4 pe-6 text-sm font-medium text-on-secondary-c hover:shadow-e1"
              >
                <Network size={18} />
                {t('explorer.open')}
              </Link>
            )}
            {canWrite && (
              <Button icon={<Play size={18} />} onClick={start} loading={starting} disabled={!!active || !connection}>
                {t('scan.run')}
              </Button>
            )}
            {canWrite && (
              <Menu
                trigger={(_, toggle) => (
                  <IconButton label={t('common.more')} onClick={toggle}>
                    <MoreVertical size={20} />
                  </IconButton>
                )}
              >
                {(close) => (
                  <>
                    <MenuItem
                      icon={<Pencil size={18} />}
                      onClick={() => {
                        close()
                        setEditing(true)
                      }}
                    >
                      {t('projects.editTitle')}
                    </MenuItem>
                    <MenuItem
                      danger
                      icon={<Trash2 size={18} />}
                      onClick={() => {
                        close()
                        setDeleting(true)
                      }}
                    >
                      {t('common.delete')}
                    </MenuItem>
                  </>
                )}
              </Menu>
            )}
          </>
        }
      />

      {project.tags.length > 0 && (
        <div className="-mt-3 mb-6 flex flex-wrap gap-1">
          {project.tags.map((tag) => (
            <Badge key={tag}>{tag}</Badge>
          ))}
        </div>
      )}

      <div className="grid gap-4 lg:grid-cols-[minmax(0,2fr)_minmax(0,1fr)]">
        <Card className="p-5">
          <div className="text-xs font-medium text-muted">{t('scan.last')}</div>
          {lastDone ? (
            <>
              <div className="mt-1 text-2xl font-medium tabular-nums">
                {f.number(lastDone.summary.resources || 0)} <span className="text-sm font-normal text-muted">{t('scan.resources').toLowerCase()}</span>
              </div>
              <div className="mt-1 flex flex-wrap items-center gap-2 text-xs text-muted">
                <span>{f.relative(lastDone.createdAt)}</span>
                <Link to={'/projects/' + project.id + '/explore?tab=tables&table=findings'} className="rounded-lg hover:opacity-80">
                  <FindingBadges findings={lastDone.summary.findings} />
                </Link>
              </div>
            </>
          ) : (
            <p className="mt-1 text-sm text-muted">{t('projects.never')}</p>
          )}
        </Card>
        <Card className="p-5">
          <div className="text-xs font-medium text-muted">{t('projects.connection')}</div>
          {connection ? (
            <>
              <div className="mt-1 flex flex-wrap items-center gap-2">
                <Link to={'/spaces/' + space.id + '?tab=connections'} className="font-medium hover:underline">
                  {connection.name}
                </Link>
                {st && <Badge tone={st.tone}>{t(st.label as 'conn.status.ok')}</Badge>}
              </div>
              <div className="mt-1 text-xs text-muted">
                {t(('conn.m.' + connection.method) as 'conn.m.role')}
                {connection.accountId && <span className="font-mono"> · {connection.accountId}</span>}
              </div>
            </>
          ) : (
            <p className="mt-1 text-sm text-muted">{t('scan.noConnection')}</p>
          )}
          <div className="mt-3 text-xs font-medium text-muted">{t('projects.scope')}</div>
          <div className="mt-0.5 text-sm">{scopeLabel(t, project.scope || { kind: 'all' })}</div>
        </Card>
      </div>

      {active && <ActiveScan scan={active} canWrite={canWrite} onCancel={load} />}

      <h2 className="mt-10 mb-4 text-lg font-medium">{t('scan.history')}</h2>
      {scans.length === 0 ? (
        <Card>
          <EmptyState
            icon={<Radar size={28} />}
            title={t('scan.none')}
            action={
              canWrite &&
              connection && (
                <Button icon={<Play size={18} />} onClick={start} loading={starting}>
                  {t('scan.run')}
                </Button>
              )
            }
          />
        </Card>
      ) : (
        <Card className="overflow-x-auto">
          <table className="w-full min-w-[720px] text-sm">
            <thead>
              <tr className="border-b border-line/70 text-start text-xs text-muted">
                <th className="px-5 py-3 text-start font-medium">{t('scan.date')}</th>
                <th className="px-3 py-3 text-start font-medium">{t('common.status')}</th>
                <th className="px-3 py-3 text-end font-medium">{t('scan.resources')}</th>
                <th className="px-3 py-3 text-end font-medium">{t('scan.flows')}</th>
                <th className="px-3 py-3 text-start font-medium">{t('scan.findings')}</th>
                <th className="px-3 py-3 text-end font-medium">{t('scan.duration')}</th>
                <th className="px-3 py-3" />
              </tr>
            </thead>
            <tbody className="divide-y divide-line/60">
              {scans.map((s) => (
                <tr key={s.id} className="hover:bg-fg/3">
                  <td className="px-5 py-3 whitespace-nowrap">{f.dateTime(s.createdAt)}</td>
                  <td className="px-3 py-3">
                    <div className="flex flex-wrap items-center gap-2">
                      <ScanStatus scan={s} />
                      {s.status === 'done' && (s.summary.denied || 0) > 0 && <Badge tone="warning">{t('scan.denied', { n: s.summary.denied || 0 })}</Badge>}
                    </div>
                    {s.status === 'failed' && s.error && <div className="mt-1 max-w-xs truncate text-xs text-error" title={s.error}>{s.error}</div>}
                  </td>
                  <td className="px-3 py-3 text-end tabular-nums">{s.status === 'done' ? f.number(s.summary.resources || 0) : ''}</td>
                  <td className="px-3 py-3 text-end tabular-nums">{s.status === 'done' ? f.number(s.summary.flows || 0) : ''}</td>
                  <td className="px-3 py-3">{s.status === 'done' && <FindingBadges findings={s.summary.findings} />}</td>
                  <td className="px-3 py-3 text-end whitespace-nowrap tabular-nums">{s.status === 'done' ? f.duration(s.summary.seconds || 0) : ''}</td>
                  <td className="px-3 py-2">
                    <div className="flex justify-end gap-0.5">
                      {s.status === 'done' && (
                        <>
                          <Link to={'/projects/' + project.id + '/explore' + (s.id === lastDone?.id ? '' : '?scan=' + s.id)} className="inline-flex size-10 items-center justify-center rounded-full text-muted hover:bg-fg/8" title={t('explorer.open')} aria-label={t('explorer.open')}>
                            <Network size={18} />
                          </Link>
                          <a href={'/api/scans/' + s.id + '/export/xlsx?' + scopeParams(project.scope || { kind: 'all' }).toString() + '&lang=' + lang} className="inline-flex size-10 items-center justify-center rounded-full text-muted hover:bg-fg/8" title={t('export.xlsx')} aria-label={t('export.xlsx')}>
                            <FileSpreadsheet size={18} />
                          </a>
                          <a href={'/api/scans/' + s.id + '/report.html'} target="_blank" rel="noopener" className="inline-flex size-10 items-center justify-center rounded-full text-muted hover:bg-fg/8" title={t('scan.report')} aria-label={t('scan.report')}>
                            <FileText size={18} />
                          </a>
                          <a href={'/api/scans/' + s.id + '/scan.json?download=1'} className="inline-flex size-10 items-center justify-center rounded-full text-muted hover:bg-fg/8" title={t('scan.json')} aria-label={t('scan.json')}>
                            <FileJson size={18} />
                          </a>
                        </>
                      )}
                      {canWrite && s.status !== 'queued' && s.status !== 'running' && (
                        <IconButton label={t('common.delete')} onClick={() => setDeletingScan(s)}>
                          <Trash2 size={18} />
                        </IconButton>
                      )}
                    </div>
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
        </Card>
      )}

      {(connection || (lastDone && customConventions !== null)) && <h2 className="mt-10 mb-4 text-lg font-medium">{t('projects.setup')}</h2>}
      {lastDone && customConventions !== null && (
        <Card className={cx('flex flex-wrap items-center gap-x-4 gap-y-3 p-5', !customConventions && !project.env && 'border-primary/40 bg-primary/5')}>
          <div className="flex size-10 shrink-0 items-center justify-center rounded-full bg-primary-c text-on-primary-c">
            <ListChecks size={20} />
          </div>
          <div className="min-w-0 flex-1 basis-64">
            <div className="font-medium">{t('review.card')}</div>
            <p className="mt-0.5 text-sm text-muted">
              {!customConventions && !project.env ? t('review.cardTodo') : t('review.cardDone')}
              {project.env ? ' ' + t('review.cardAccount', { env: project.env }) : ''}
            </p>
          </div>
          <Link
            to={'/projects/' + project.id + '/review'}
            className={cx(
              'inline-flex h-10 shrink-0 items-center gap-2 rounded-full px-6 text-sm font-medium hover:shadow-e1',
              !customConventions && !project.env ? 'bg-primary text-on-primary' : 'bg-secondary-c text-on-secondary-c',
            )}
          >
            {t('review.open')}
          </Link>
        </Card>
      )}

      {connection && <ScheduleCard project={project} canWrite={canWrite} />}
      {connection && <CostCard project={project} canWrite={canWrite} />}

      <ProjectDialog open={editing} spaceId={space.id} project={project} onClose={() => setEditing(false)} onSaved={() => load()} />
      <Confirm
        open={deleting}
        onClose={() => setDeleting(false)}
        title={t('projects.deleteTitle')}
        text={t('projects.deleteText')}
        confirmLabel={t('common.delete')}
        onConfirm={async () => {
          try {
            await del('/projects/' + project.id)
            navigate('/spaces/' + space.id, { replace: true })
          } catch (err) {
            toast(errorText(t, err), 'error')
          }
        }}
      />
      <Confirm
        open={!!deletingScan}
        onClose={() => setDeletingScan(null)}
        title={t('scan.deleteTitle')}
        text={deletingScan ? f.dateTime(deletingScan.createdAt) : ''}
        confirmLabel={t('common.delete')}
        onConfirm={async () => {
          try {
            await del('/scans/' + deletingScan!.id)
            await load()
          } catch (err) {
            toast(errorText(t, err), 'error')
          }
          setDeletingScan(null)
        }}
      />
    </div>
  )
}

function ActiveScan({ scan, canWrite, onCancel }: { scan: Scan; canWrite: boolean; onCancel: () => void }) {
  const { t } = useI18n()
  const toast = useToast()
  const p = scan.progress || {}
  const pct = p.total ? Math.round(((p.done || 0) / p.total) * 100) : undefined
  const phase = scan.status === 'queued' ? t('scan.queued') : p.phase ? t(('scan.phase.' + p.phase) as 'scan.phase.collect') : t('scan.running')
  return (
    <Card className="mt-4 border-primary/40 p-5">
      <div className="mb-3 flex flex-wrap items-center justify-between gap-3">
        <div className="flex items-center gap-3">
          <ScanStatus scan={scan} />
          <span className="text-sm font-medium">{phase}</span>
          {pct !== undefined && <span className="text-sm text-muted tabular-nums">{pct}%</span>}
        </div>
        {canWrite && (
          <Button
            variant="text"
            size="sm"
            icon={<X size={16} />}
            onClick={async () => {
              try {
                await del('/scans/' + scan.id)
                onCancel()
              } catch (err) {
                toast(errorText(t, err), 'error')
              }
            }}
          >
            {t('scan.cancel')}
          </Button>
        )}
      </div>
      <LinearProgress value={scan.status === 'queued' ? undefined : pct} />
      {p.current && (
        <div className="mt-2 truncate font-mono text-xs text-muted" dir="ltr">
          {p.current}
        </div>
      )}
      {scan.status === 'failed' && <Alert tone="error">{scan.error}</Alert>}
    </Card>
  )
}

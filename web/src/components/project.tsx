import { Star } from 'lucide-react'
import { put, type Project, type Scan } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { useToast, errorText } from '../lib/session'
import { Badge, Card, cx, IconButton, Spinner, type Tone } from './ui'

export function ScanStatus({ scan }: { scan: Pick<Scan, 'status'> }) {
  const { t } = useI18n()
  const tone: Record<Scan['status'], Tone> = { queued: 'neutral', running: 'primary', done: 'success', failed: 'error' }
  return (
    <Badge tone={tone[scan.status]} icon={scan.status === 'running' ? <Spinner size={12} /> : undefined}>
      {t(('scan.status.' + scan.status) as 'scan.status.done')}
    </Badge>
  )
}

export function FindingBadges({ findings }: { findings?: Record<string, number> }) {
  const { t } = useI18n()
  if (!findings) return null
  const items: [string, Tone, string][] = [
    ['high', 'error', t('scan.sevHigh')],
    ['medium', 'warning', t('scan.sevMedium')],
    ['low', 'neutral', t('scan.sevLow')],
  ]
  return (
    <span className="inline-flex flex-wrap gap-1">
      {items
        .filter(([k]) => findings[k])
        .map(([k, tone, label]) => (
          <Badge key={k} tone={tone}>
            {findings[k]} {label}
          </Badge>
        ))}
    </span>
  )
}

export function FavoriteButton({ project, onChange }: { project: Project; onChange: (on: boolean) => void }) {
  const { t } = useI18n()
  const toast = useToast()
  return (
    <IconButton
      label={project.favorite ? t('projects.unfavorite') : t('projects.favorite')}
      onClick={async (e) => {
        e.preventDefault()
        e.stopPropagation()
        try {
          await put('/projects/' + project.id + '/favorite', { on: !project.favorite })
          onChange(!project.favorite)
        } catch (err) {
          toast(errorText(t, err), 'error')
        }
      }}
    >
      <Star size={20} className={cx(project.favorite && 'fill-favorite text-favorite')} />
    </IconButton>
  )
}

export function ProjectCard({ project, onFavorite, spaceName }: { project: Project; onFavorite: (on: boolean) => void; spaceName?: string }) {
  const { t } = useI18n()
  const f = useFormat()
  const last = project.lastScan
  return (
    <Card className="group relative flex flex-col p-5 transition-shadow hover:shadow-e1">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Link to={'/projects/' + project.id} className="text-[17px] font-medium after:absolute after:inset-0 after:content-[''] hover:underline">
            {project.name}
          </Link>
          {spaceName && <div className="mt-0.5 truncate text-xs text-muted">{spaceName}</div>}
        </div>
        <div className="relative z-10 -me-2 -mt-2">
          <FavoriteButton project={project} onChange={onFavorite} />
        </div>
      </div>
      {project.description && <p className="mt-1 line-clamp-2 text-sm text-muted">{project.description}</p>}
      {project.tags.length > 0 && (
        <div className="mt-3 flex flex-wrap gap-1">
          {project.tags.map((tag) => (
            <Badge key={tag}>{tag}</Badge>
          ))}
        </div>
      )}
      <div className="mt-auto flex flex-wrap items-center gap-2 pt-4 text-xs text-muted">
        {last ? (
          <>
            <ScanStatus scan={last} />
            <span>{t('projects.lastScan', { date: f.relative(last.createdAt) })}</span>
            {last.status === 'done' && last.summary.resources !== undefined && (
              <span>
                · {f.number(last.summary.resources)} {t('scan.resources').toLowerCase()}
              </span>
            )}
            {last.status === 'done' && last.summary.findings && <FindingBadges findings={last.summary.findings} />}
          </>
        ) : (
          <span>{t('projects.never')}</span>
        )}
      </div>
    </Card>
  )
}

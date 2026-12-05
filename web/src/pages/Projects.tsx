import { useEffect, useMemo, useState } from 'react'
import { Boxes, Search } from 'lucide-react'
import { get, type Project, type Space } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { EmptyState, PageHeader, Skeleton } from '../components/ui'
import { ProjectCard } from '../components/project'

/** Every project the user can read, across spaces. */
export function ProjectsPage() {
  const { t } = useI18n()
  const [projects, setProjects] = useState<Project[] | null>(null)
  const [spaces, setSpaces] = useState<Record<string, string>>({})
  const [filter, setFilter] = useState('')
  const [space, setSpace] = useState('')

  useEffect(() => {
    get<Project[]>('/projects')
      .then(setProjects)
      .catch(() => setProjects([]))
    get<Space[]>('/spaces')
      .then((list) => setSpaces(Object.fromEntries(list.map((s) => [s.id, s.name]))))
      .catch(() => {})
  }, [])

  const shown = useMemo(() => {
    const q = filter.trim().toLowerCase()
    return (projects || [])
      .filter((p) => !space || p.spaceId === space)
      .filter((p) => !q || [p.name, p.description, spaces[p.spaceId] || '', ...p.tags].some((s) => s.toLowerCase().includes(q)))
      .sort((a, b) => Number(b.favorite) - Number(a.favorite) || a.name.localeCompare(b.name))
  }, [projects, filter, space, spaces])

  const setFavorite = (id: string, on: boolean) => setProjects((ps) => (ps ? ps.map((p) => (p.id === id ? { ...p, favorite: on } : p)) : ps))

  return (
    <div className="aa-enter flex flex-col gap-6">
      <PageHeader title={t('nav.projects')} subtitle={t('projects.subtitle')} />
      {projects && projects.length > 0 && (
        <div className="flex flex-wrap items-center gap-3">
          <label className="flex h-10 w-full max-w-sm items-center gap-2 rounded-full bg-surface-1 px-4 text-sm focus-within:ring-2 focus-within:ring-primary/40">
            <Search size={18} className="shrink-0 text-muted" />
            <input value={filter} onChange={(e) => setFilter(e.target.value)} placeholder={t('projects.filter')} aria-label={t('projects.filter')} className="min-w-0 flex-1 bg-transparent outline-none" />
          </label>
          {Object.keys(spaces).length > 1 && (
            <select value={space} onChange={(e) => setSpace(e.target.value)} aria-label={t('nav.spaces')} className="h-10 rounded-full border border-line bg-surface px-4 text-sm">
              <option value="">{t('projects.allSpaces')}</option>
              {Object.entries(spaces)
                .sort(([, a], [, b]) => a.localeCompare(b))
                .map(([id, name]) => (
                  <option key={id} value={id}>
                    {name}
                  </option>
                ))}
            </select>
          )}
        </div>
      )}
      {!projects && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {[0, 1, 2].map((i) => (
            <Skeleton key={i} className="h-40" />
          ))}
        </div>
      )}
      {projects && projects.length === 0 && (
        <EmptyState
          icon={<Boxes size={28} />}
          title={t('projects.none')}
          action={
            <Link to="/spaces" className="inline-flex h-10 items-center rounded-full bg-primary px-6 text-sm font-medium text-on-primary">
              {t('nav.spaces')}
            </Link>
          }
        />
      )}
      {projects && projects.length > 0 && shown.length === 0 && <p className="py-10 text-center text-sm text-muted">{t('projects.noMatch')}</p>}
      {shown.length > 0 && (
        <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
          {shown.map((p) => (
            <ProjectCard key={p.id} project={p} spaceName={spaces[p.spaceId]} onFavorite={(on) => setFavorite(p.id, on)} />
          ))}
        </div>
      )}
    </div>
  )
}

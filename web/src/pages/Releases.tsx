// Release notes ("What's new"), apart from the help: one card per version of the changelog.
import { useEffect, useState } from 'react'
import { Megaphone, Tag } from 'lucide-react'
import { get } from '../lib/api'
import { useFormat, useI18n } from '../lib/i18n'
import { useSession } from '../lib/session'
import { Badge, Card, EmptyState, PageHeader, Pagination, Skeleton } from '../components/ui'
import { Markdown } from '../components/Markdown'

interface Release {
  version: string
  date: string
  body: string
}

/** Version last opened on this browser: the menu shows a dot until the running version is seen. */
export const SEEN_RELEASE = 'aa-release-seen'

/** "## 1.2.0 (2026-11-26)" sections of the changelog, newest first. */
function parseReleases(md: string): Release[] {
  const out: Release[] = []
  for (const part of md.split(/^## /m).slice(1)) {
    const nl = part.indexOf('\n')
    const head = (nl < 0 ? part : part.slice(0, nl)).trim()
    const m = head.match(/^v?(\S+)\s*(?:\(([^)]*)\))?/)
    if (!m) continue
    out.push({ version: m[1], date: /^\d{4}-\d{2}-\d{2}$/.test(m[2] || '') ? m[2] : '', body: nl < 0 ? '' : part.slice(nl + 1).trim() })
  }
  return out
}

const PAGE = 10

export function ReleasesPage() {
  const { t } = useI18n()
  const f = useFormat()
  const { meta } = useSession()
  const [releases, setReleases] = useState<Release[] | null>(null)
  const [page, setPage] = useState(0)

  useEffect(() => {
    get<{ markdown: string }>('/changelog')
      .then((r) => setReleases(parseReleases(r.markdown)))
      .catch(() => setReleases([]))
  }, [])

  useEffect(() => {
    if (!meta?.version) return
    localStorage.setItem(SEEN_RELEASE, meta.version)
    window.dispatchEvent(new Event('aa-release-seen'))
  }, [meta?.version])

  const latest = releases?.find((r) => r.date)?.version
  return (
    <div className="aa-enter flex flex-col gap-4">
      <PageHeader title={t('releases.title')} subtitle={meta?.version ? t('releases.subtitle', { v: '\u2066' + meta.version + '\u2069' }) : undefined} />
      {!releases && <Skeleton className="h-64" />}
      {releases && releases.length === 0 && (
        <Card>
          <EmptyState icon={<Megaphone size={28} />} title={t('releases.empty')} />
        </Card>
      )}
      {releases?.slice(page * PAGE, (page + 1) * PAGE).map((r) => (
        <Card key={r.version} className="p-6">
          <div className="mb-3 flex flex-wrap items-center gap-2">
            <Badge tone="primary" icon={<Tag size={14} />}>
              {r.version}
            </Badge>
            {r.version === latest && <Badge tone="success">{t('releases.latest')}</Badge>}
            {!r.date && <Badge tone="warning">{t('releases.upcoming')}</Badge>}
            {r.date && <span className="text-sm text-muted">{f.date(r.date)}</span>}
          </div>
          <Markdown text={r.body} />
        </Card>
      ))}
      {releases && <Pagination page={page} total={releases.length} size={PAGE} onChange={setPage} />}
    </div>
  )
}

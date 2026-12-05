import { Blocks, Cloud, User } from 'lucide-react'
import type { C4Element, C4Relation } from '../../lib/explorer'
import { useFormat, useI18n, type TFunc } from '../../lib/i18n'
import { TypeIcon } from './TypeIcon'

const ROLES = ['entry', 'compute', 'data', 'messaging', 'identity'] as const

/** Name of an element, translated where the model holds a fixed English word. */
export function elementName(el: C4Element, t: TFunc): string {
  if (el.id === 'c4:person:internet') return t('arch.person.internet')
  if (el.id.startsWith('c4:ext:account:')) return t('arch.external.account', { id: el.id.slice('c4:ext:account:'.length) })
  return el.name
}

/** Technology line: what the resources are; people and the system have no technology, so their kind is shown. */
export function elementTech(el: C4Element, t: TFunc): string {
  if (el.id.startsWith('c4:ext:account:')) return t('arch.external.accountKind')
  if (el.id.startsWith('c4:ext:program:')) return t('arch.external.programKind')
  return el.technology || t(`arch.kind.${el.kind}`)
}

/** Facts of an element: counts, regions and zones, as the scan holds them. */
export function ElementFacts({ el }: { el: C4Element }) {
  const { t } = useI18n()
  const f = useFormat()
  const counts =
    el.kind === 'system'
      ? ROLES.filter((r) => (el.counts?.[r] || 0) > 0)
          .map((r) => `${t(`arch.role.${r}`)}: ${f.number(el.counts![r])}`)
          .join(' · ')
      : t(el.kind === 'person' ? 'arch.fact.reach' : 'arch.fact.resources', { n: f.number(el.count) })
  return (
    <>
      {counts}
      {el.regions && el.regions.length > 0 && (
        <>
          {' · '}
          <span dir="ltr" className="font-mono">
            {el.regions.join(', ')}
          </span>
        </>
      )}
      {!!el.azs && ` · ${t('arch.fact.azs', { n: f.number(el.azs) })}`}
    </>
  )
}

/** "traffic :8080 ×3": the kind of the collapsed edges, their ports and how many there are. */
export function relationText(r: C4Relation, t: TFunc): string {
  return [t(`arch.rel.${r.kind}`), r.label, r.count > 1 ? `×${r.count}` : ''].filter(Boolean).join(' ')
}

/** Last part of a resource identifier: the name people know it by. */
export function shortId(id: string): string {
  const s = id.replace(/[/:]+$/, '')
  const i = Math.max(s.lastIndexOf('/'), s.lastIndexOf(':'))
  return i >= 0 && i < s.length - 1 ? s.slice(i + 1) : s || id
}

/** AWS icon of the resources of an element; people, the system and other systems have a generic one. */
export function ElementIcon({ el }: { el: C4Element }) {
  if (el.kind === 'person') return <User size={24} className="shrink-0 text-muted" aria-hidden />
  if (el.kind === 'system') return <Blocks size={24} className="shrink-0 text-muted" aria-hidden />
  if (el.kind === 'external' || !el.types?.length) return <Cloud size={24} className="shrink-0 text-muted" aria-hidden />
  return <TypeIcon type={el.types[0]} size={24} />
}

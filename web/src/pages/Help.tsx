import { BookOpen, FileText, GitCompareArrows, KeyRound, Lightbulb, ListTree, Megaphone, Network, Plug, ShieldCheck, Sparkles, Terminal, Users } from 'lucide-react'
import { useI18n } from '../lib/i18n'
import { Link } from '../lib/router'
import { useSession } from '../lib/session'
import { CopyField, PageHeader, Section } from '../components/ui'

export function HelpPage() {
  const { t } = useI18n()
  const { meta } = useSession()
  const roles = ['admin', 'architect', 'reader', 'support'] as const

  const features = [
    { icon: <Network size={22} />, title: t('help.explore'), text: t('help.exploreText') },
    { icon: <ListTree size={22} />, title: t('review.title'), text: t('help.reviewText') },
    { icon: <Lightbulb size={22} />, title: t('advice.title'), text: t('help.adviceText') },
    { icon: <FileText size={22} />, title: t('help.exports'), text: t('help.exportsText') },
    { icon: <GitCompareArrows size={22} />, title: t('help.compare'), text: t('help.compareText') },
    { icon: <Sparkles size={22} />, title: t('help.assistant'), text: t('help.assistantText') },
  ]

  return (
    <div className="aa-enter flex flex-col gap-6">
      <PageHeader title={t('help.title')} subtitle={meta ? t('help.version', { v: '\u2066' + meta.version + '\u2069' }) : undefined} />
      <p className="max-w-3xl leading-relaxed text-muted">{t('help.intro')}</p>
      <Section title={t('help.start')}>
        <ol className="flex flex-col gap-3">
          {[t('help.s1'), t('help.s2'), t('help.s3'), t('help.s4')].map((s, i) => (
            <li key={i} className="flex gap-3 text-sm leading-relaxed">
              <span className="flex h-7 min-w-7 shrink-0 items-center justify-center rounded-full px-1.5 bg-primary-c text-xs font-medium text-on-primary-c">{i + 1}</span>
              <span className="pt-1">{s}</span>
            </li>
          ))}
        </ol>
      </Section>
      <div className="grid gap-6 md:grid-cols-2">
        {features.map((x) => (
          <Section key={x.title} title={x.title}>
            <div className="flex gap-3 text-sm leading-relaxed text-muted">
              <span className="shrink-0 text-primary">{x.icon}</span>
              <p>{x.text}</p>
            </div>
          </Section>
        ))}
      </div>
      <div className="grid gap-6 md:grid-cols-2">
        <Section title={t('help.safety')}>
          <div className="flex gap-3 text-sm leading-relaxed text-muted">
            <ShieldCheck size={22} className="shrink-0 text-success" />
            <p>{t('help.safetyText')}</p>
          </div>
        </Section>
        <Section title={t('help.permissions')}>
          <div className="flex gap-3 text-sm leading-relaxed text-muted">
            <KeyRound size={22} className="shrink-0 text-primary" />
            <p>{t('help.permissionsText')}</p>
          </div>
        </Section>
      </div>
      <Section title={t('help.roles')}>
        <ul className="grid gap-4 sm:grid-cols-2">
          {roles.map((r) => (
            <li key={r} className="flex gap-3">
              <Users size={20} className="mt-0.5 shrink-0 text-muted" />
              <div>
                <div className="text-sm font-medium">{t(('role.' + r) as 'role.admin')}</div>
                <div className="text-sm text-muted">{t(('role.' + r + '.help') as 'role.admin.help')}</div>
              </div>
            </li>
          ))}
        </ul>
      </Section>
      <Section title={t('help.api')}>
        <div className="flex flex-col items-start gap-4">
          <p className="flex gap-2 text-sm leading-relaxed text-muted">
            <Plug size={18} className="mt-0.5 shrink-0" /> {t('help.apiText')}
          </p>
          <Link to="/integrations" className="inline-flex h-10 items-center gap-2 rounded-full bg-secondary-c px-5 text-sm font-medium text-on-secondary-c hover:brightness-95">
            {t('help.apiLink')}
          </Link>
        </div>
      </Section>
      <Section title={t('help.cli')}>
        <div className="flex flex-col gap-3">
          <p className="flex items-center gap-2 text-sm text-muted">
            <Terminal size={18} /> {t('help.cliText')}
          </p>
          <CopyField
            multiline
            value={'archanalyser scan --profile my-profile --regions eu-central-1 --lang en --formats html,xlsx,md --out ./report\narchanalyser permissions --format cloudformation > archanalyser-role.yaml'}
          />
          <p className="flex items-center gap-2 text-xs text-muted">
            <BookOpen size={14} /> README.md
          </p>
        </div>
      </Section>
      <Section title={t('help.changes')}>
        <div className="flex flex-col items-start gap-4">
          <p className="flex gap-2 text-sm leading-relaxed text-muted">
            <Megaphone size={18} className="mt-0.5 shrink-0" /> {t('help.releasesText')}
          </p>
          <Link to="/releases" className="inline-flex h-10 items-center gap-2 rounded-full bg-secondary-c px-5 text-sm font-medium text-on-secondary-c hover:brightness-95">
            {t('nav.releases')}
          </Link>
        </div>
      </Section>
    </div>
  )
}

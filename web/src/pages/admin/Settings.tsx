import { useCallback, useEffect, useMemo, useState } from 'react'
import { Cable, Mail, Radar, ScrollText, Send, Server, Share2, ShieldCheck, SlidersHorizontal, Sparkles } from 'lucide-react'
import { ApiError, get, post, put } from '../../lib/api'
import { LANGS, useFormat, useI18n } from '../../lib/i18n'
import { useLeaveGuard, useRouter } from '../../lib/router'
import { errorText, useMe, useSession, useToast } from '../../lib/session'
import { Alert, Button, cx, PageHeader, Section, Select, Skeleton, Switch, TextField } from '../../components/ui'

const SECTIONS = [
  { key: 'general', icon: SlidersHorizontal },
  { key: 'security', icon: ShieldCheck },
  { key: 'aws', icon: Cable },
  { key: 'scans', icon: Radar },
  { key: 'mail', icon: Mail },
  { key: 'ai', icon: Sparkles },
  { key: 'shares', icon: Share2 },
  { key: 'audit', icon: ScrollText },
  { key: 'system', icon: Server },
] as const

interface Settings {
  general: { publicUrl: string; orgName: string; defaultLang: string }
  security: { mfa: 'off' | 'admins' | 'all'; sessionHours: number; passwordMinLength: number; allowProfiles: boolean; allowServerIdentity: boolean }
  scans: { workers: number; retentionDays: number; defaultRegions: string }
  mail: { enabled: boolean; host: string; port: number; username: string; password?: string; from: string; fromName: string; security: string }
  ai: { enabled: boolean; provider: string; model: string; region: string; bedrockAuth: string; baseUrl: string; apiKey?: string; maxTokens: number }
  audit: { retentionDays: number }
  shares: { enabled: boolean; maxDays: number }
  secretsSet?: Record<string, boolean>
}

interface System {
  version: string
  users: number
  dbBytes: number
  scanBytes: number
  awsAccount: string
  awsIdentity: string
  awsError: string
  aiUsage: { month: string; provider: string; model: string; calls: number; inputTokens: number; outputTokens: number }[]
}

export function SettingsPage() {
  const { t } = useI18n()
  const f = useFormat()
  const me = useMe()
  const toast = useToast()
  const { refresh } = useSession()
  const { path, search, navigate } = useRouter()
  const section = (SECTIONS.find((x) => x.key === search.get('section')) || SECTIONS[0]).key
  const [saved, setSaved] = useState<Settings | null>(null)
  const [s, setS] = useState<Settings | null>(null)
  const [clear, setClear] = useState<string[]>([])
  const [system, setSystem] = useState<System | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [mailBusy, setMailBusy] = useState(false)
  const [aiBusy, setAiBusy] = useState(false)

  useEffect(() => {
    get<Settings>('/admin/settings').then((v) => {
      setSaved(v)
      setS(v)
    })
    get<System>('/admin/system').then(setSystem).catch(() => {})
  }, [])

  const dirty = useMemo(() => JSON.stringify(s) !== JSON.stringify(saved) || clear.length > 0, [s, saved, clear])
  useLeaveGuard(useCallback(() => !dirty || window.confirm(t('common.unsaved')), [dirty, t]))
  useEffect(() => {
    if (!dirty) return
    const h = (e: BeforeUnloadEvent) => e.preventDefault()
    window.addEventListener('beforeunload', h)
    return () => window.removeEventListener('beforeunload', h)
  }, [dirty])

  if (!s) return <Skeleton className="mt-4 h-96" />

  const up = <K extends keyof Settings>(section: K, patch: Partial<Settings[K]>) => setS((cur) => (cur ? { ...cur, [section]: { ...(cur[section] as object), ...patch } } : cur))
  const num = (v: string) => (v === '' ? 0 : Number(v))

  const save = async () => {
    setBusy(true)
    setError('')
    try {
      const v = await put<Settings>('/admin/settings', { ...s, clear })
      setSaved(v)
      setS(v)
      setClear([])
      toast(t('settings.saved'), 'success')
      refresh()
    } catch (err) {
      setError(errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  const secretField = (key: string, label: string, value: string | undefined, onChange: (v: string) => void) => {
    const isSet = s.secretsSet?.[key] && !clear.includes(key)
    return (
      <div>
        <TextField label={label} type="password" autoComplete="new-password" value={value || ''} onChange={(e) => onChange(e.target.value)} hint={isSet ? t('settings.secretSet') : undefined} />
        {isSet && (
          <button type="button" className="mt-1 text-xs font-medium text-primary hover:underline" onClick={() => setClear((c) => [...c, key])}>
            {t('settings.secretClear')}
          </button>
        )}
      </div>
    )
  }

  return (
    <div className="aa-enter pb-20">
      <PageHeader title={t('nav.configuration')} subtitle={t('settings.subtitle')} />
      <div className="grid gap-6 lg:grid-cols-[224px_minmax(0,1fr)]">
        <nav aria-label={t('nav.configuration')} className="-mx-1 flex gap-1 overflow-x-auto px-1 pb-1 lg:sticky lg:top-20 lg:flex-col lg:self-start lg:overflow-visible">
          {SECTIONS.map(({ key, icon: Icon }) => (
            <button
              key={key}
              type="button"
              aria-current={section === key ? 'page' : undefined}
              onClick={() => navigate(path + '?section=' + key, { replace: true })}
              className={cx(
                'flex h-10 shrink-0 items-center gap-3 rounded-full px-4 text-sm font-medium whitespace-nowrap transition-colors',
                section === key ? 'bg-secondary-c text-on-secondary-c' : 'text-fg hover:bg-fg/8',
              )}
            >
              <Icon size={18} className={section === key ? '' : 'text-muted'} />
              {t(('settings.' + key) as 'settings.general')}
            </button>
          ))}
        </nav>
        <div className="flex min-w-0 flex-col gap-6">
      {section === 'general' && (
      <Section title={t('settings.general')} description={t('settings.generalText')}>
        <div className="grid gap-4 md:grid-cols-2">
          <TextField label={t('settings.publicUrl')} value={s.general.publicUrl} onChange={(e) => up('general', { publicUrl: e.target.value })} hint={t('settings.publicUrlHint')} dir="ltr" />
          <TextField label={t('settings.orgName')} value={s.general.orgName} onChange={(e) => up('general', { orgName: e.target.value })} />
          <Select label={t('settings.defaultLang')} value={s.general.defaultLang} onChange={(e) => up('general', { defaultLang: e.target.value })}>
            {LANGS.map((l) => (
              <option key={l.code} value={l.code}>
                {l.name}
              </option>
            ))}
          </Select>
        </div>
      </Section>
      )}

      {section === 'security' && (
      <Section title={t('settings.security')} description={t('settings.securityText')}>
        <div className="grid gap-4 md:grid-cols-3">
          <Select label={t('settings.mfa')} value={s.security.mfa} onChange={(e) => up('security', { mfa: e.target.value as Settings['security']['mfa'] })}>
            <option value="off">{t('settings.mfa.off')}</option>
            <option value="admins">{t('settings.mfa.admins')}</option>
            <option value="all">{t('settings.mfa.all')}</option>
          </Select>
          <TextField label={t('settings.sessionHours')} type="number" min={1} max={720} value={s.security.sessionHours} onChange={(e) => up('security', { sessionHours: num(e.target.value) })} />
          <TextField label={t('settings.passwordMin')} type="number" min={8} max={128} value={s.security.passwordMinLength} onChange={(e) => up('security', { passwordMinLength: num(e.target.value) })} />
        </div>
      </Section>
      )}

      {section === 'aws' && (
      <Section title={t('settings.aws')} description={t('settings.awsText')}>
        <div className="flex max-w-3xl flex-col gap-3">
          <Switch checked={s.security.allowProfiles} onChange={(v) => up('security', { allowProfiles: v })} label={t('settings.allowProfiles')} hint={t('settings.allowProfilesHint')} />
          <Switch checked={s.security.allowServerIdentity} onChange={(v) => up('security', { allowServerIdentity: v })} label={t('settings.allowServer')} hint={t('settings.allowServerHint')} />
        </div>
      </Section>
      )}

      {section === 'scans' && (
      <Section title={t('settings.scans')} description={t('settings.scansText')}>
        <div className="grid gap-4 md:grid-cols-3">
          <TextField label={t('settings.workers')} type="number" min={1} max={16} value={s.scans.workers} onChange={(e) => up('scans', { workers: num(e.target.value) })} />
          <TextField label={t('settings.retention')} type="number" min={0} value={s.scans.retentionDays} onChange={(e) => up('scans', { retentionDays: num(e.target.value) })} hint={t('settings.retentionHint')} />
          <TextField label={t('settings.defaultRegions')} value={s.scans.defaultRegions} onChange={(e) => up('scans', { defaultRegions: e.target.value })} dir="ltr" />
        </div>
      </Section>
      )}

      {section === 'mail' && (
      <Section
        title={t('settings.mail')}
        description={t('settings.mailText')}
        actions={
          <Button
            variant="outlined"
            size="sm"
            icon={<Send size={16} />}
            loading={mailBusy}
            disabled={!saved?.mail.enabled}
            title={dirty ? t('settings.saveFirst') : undefined}
            onClick={async () => {
              if (dirty) return toast(t('settings.saveFirst'), 'error')
              setMailBusy(true)
              try {
                await post('/admin/settings/test-mail', {})
                toast(t('settings.testMailSent', { email: me.user.email }), 'success')
              } catch (err) {
                toast(err instanceof ApiError ? err.message : errorText(t, err), 'error')
              } finally {
                setMailBusy(false)
              }
            }}
          >
            {t('settings.testMail')}
          </Button>
        }
      >
        <Switch checked={s.mail.enabled} onChange={(v) => up('mail', { enabled: v })} label={t('settings.mailEnabled')} />
        <div className="mt-4 grid gap-4 md:grid-cols-3">
          <TextField label={t('settings.smtpHost')} value={s.mail.host} onChange={(e) => up('mail', { host: e.target.value })} dir="ltr" />
          <TextField label={t('settings.smtpPort')} type="number" value={s.mail.port} onChange={(e) => up('mail', { port: num(e.target.value) })} />
          <Select label={t('settings.smtpSecurity')} value={s.mail.security} onChange={(e) => up('mail', { security: e.target.value })}>
            <option value="starttls">STARTTLS</option>
            <option value="tls">TLS</option>
            <option value="none">—</option>
          </Select>
          <TextField label={t('settings.smtpUser')} value={s.mail.username} onChange={(e) => up('mail', { username: e.target.value })} autoComplete="off" dir="ltr" />
          {secretField('mail.password', t('settings.smtpPassword'), s.mail.password, (v) => up('mail', { password: v }))}
          <div />
          <TextField label={t('settings.from')} type="email" value={s.mail.from} onChange={(e) => up('mail', { from: e.target.value })} dir="ltr" />
          <TextField label={t('settings.fromName')} value={s.mail.fromName} onChange={(e) => up('mail', { fromName: e.target.value })} />
        </div>
      </Section>
      )}

      {section === 'ai' && (
      <Section
        title={t('settings.ai')}
        description={t('settings.aiPrivacy')}
        actions={
          <Button
            variant="outlined"
            size="sm"
            icon={<Sparkles size={16} />}
            loading={aiBusy}
            disabled={!saved?.ai.enabled}
            title={dirty ? t('settings.saveFirst') : undefined}
            onClick={async () => {
              if (dirty) return toast(t('settings.saveFirst'), 'error')
              setAiBusy(true)
              try {
                const r = await post<{ text: string }>('/admin/settings/test-ai', {})
                toast(t('settings.testAiOk', { text: r.text.slice(0, 160) }), 'success')
                get<System>('/admin/system').then(setSystem).catch(() => {})
              } catch (err) {
                toast(errorText(t, err), 'error')
              } finally {
                setAiBusy(false)
              }
            }}
          >
            {t('settings.testAi')}
          </Button>
        }
      >
        <Switch checked={s.ai.enabled} onChange={(v) => up('ai', { enabled: v })} label={t('settings.aiEnabled')} />
        <div className="mt-4 grid gap-4 md:grid-cols-3">
          <Select label={t('settings.aiProvider')} value={s.ai.provider} onChange={(e) => up('ai', { provider: e.target.value })}>
            <option value="bedrock">Amazon Bedrock</option>
            <option value="anthropic">Anthropic API</option>
            <option value="openai">OpenAI API</option>
            <option value="ollama">Ollama</option>
          </Select>
          <TextField label={t('settings.aiModel')} value={s.ai.model} onChange={(e) => up('ai', { model: e.target.value })} dir="ltr" />
          <TextField label={t('settings.aiMaxTokens')} type="number" min={256} max={64000} value={s.ai.maxTokens} onChange={(e) => up('ai', { maxTokens: num(e.target.value) })} />
          {s.ai.provider === 'bedrock' && (
            <>
              <TextField label={t('settings.aiRegion')} value={s.ai.region} onChange={(e) => up('ai', { region: e.target.value })} dir="ltr" />
              <Select label={t('settings.aiAuth')} value={s.ai.bedrockAuth} onChange={(e) => up('ai', { bedrockAuth: e.target.value })}>
                <option value="iam">{t('settings.aiAuthIam')}</option>
                <option value="apikey">{t('settings.aiAuthKey')}</option>
              </Select>
            </>
          )}
          {(s.ai.provider === 'openai' || s.ai.provider === 'ollama') && (
            <TextField
              label={t('settings.aiBaseUrl')}
              value={s.ai.baseUrl}
              onChange={(e) => up('ai', { baseUrl: e.target.value })}
              placeholder={s.ai.provider === 'ollama' ? 'http://localhost:11434' : 'https://api.openai.com/v1'}
              dir="ltr"
            />
          )}
          {(s.ai.provider !== 'bedrock' || s.ai.bedrockAuth === 'apikey') && s.ai.provider !== 'ollama' && secretField('ai.apiKey', t('settings.aiApiKey'), s.ai.apiKey, (v) => up('ai', { apiKey: v }))}
        </div>
        {s.ai.provider === 'openai' && (
          <div className="mt-4">
            <Alert tone="primary">{t('settings.aiChatgpt')}</Alert>
          </div>
        )}
      </Section>
      )}

      {section === 'shares' && (
        <Section title={t('settings.shares')} description={t('settings.sharesText')}>
          <Switch checked={s.shares.enabled} onChange={(v) => up('shares', { enabled: v })} label={t('settings.sharesEnabled')} />
          <div className="mt-4 max-w-xs">
            <TextField label={t('settings.sharesMax')} type="number" min={1} max={365} value={s.shares.maxDays} onChange={(e) => up('shares', { maxDays: num(e.target.value) })} />
          </div>
        </Section>
      )}

      {section === 'audit' && (
        <Section title={t('settings.audit')} description={t('settings.auditText')}>
          <div className="max-w-xs">
            <TextField label={t('settings.auditRetention')} type="number" min={0} value={s.audit.retentionDays} onChange={(e) => up('audit', { retentionDays: num(e.target.value) })} />
          </div>
        </Section>
      )}

      {section === 'system' && !system && <Skeleton className="h-48" />}
      {section === 'system' && system && (
        <Section title={t('settings.system')} description={t('settings.systemText')}>
          <dl className="grid gap-x-8 gap-y-3 text-sm sm:grid-cols-[max-content_1fr]">
            <dt className="text-muted">{t('settings.version')}</dt>
            <dd>{system.version}</dd>
            <dt className="text-muted">{t('settings.awsIdentity')}</dt>
            <dd className="font-mono text-xs break-all" dir="ltr">
              {system.awsIdentity || t('settings.none')}
            </dd>
            <dt className="text-muted">{t('settings.storage')}</dt>
            <dd>
              SQLite {f.bytes(system.dbBytes)} · scans {f.bytes(system.scanBytes)}
            </dd>
            <dt className="text-muted">{t('settings.aiUsage')}</dt>
            <dd className="min-w-0">
              {!system.aiUsage?.length ? (
                t('settings.aiUsageNone')
              ) : (
                <div className="overflow-x-auto">
                  <table className="text-xs">
                    <tbody>
                      {system.aiUsage.map((u) => (
                        <tr key={u.month + u.provider + u.model}>
                          <td className="pe-4 pb-1 tabular-nums">{u.month}</td>
                          <td className="pe-4 pb-1 font-mono" dir="ltr">
                            {u.provider} · {u.model}
                          </td>
                          <td className="pe-4 pb-1 tabular-nums">{t('settings.aiUsageCalls', { n: f.number(u.calls) })}</td>
                          <td className="pb-1 text-muted tabular-nums">{t('settings.aiUsageTokens', { in: f.number(u.inputTokens), out: f.number(u.outputTokens) })}</td>
                        </tr>
                      ))}
                    </tbody>
                  </table>
                </div>
              )}
            </dd>
          </dl>
        </Section>
      )}

      {error && <Alert tone="error">{error}</Alert>}
        </div>
      </div>
      {dirty && (
        <div className="aa-enter fixed inset-x-0 bottom-0 z-20">
          <div className="mx-auto flex max-w-3xl items-center justify-between gap-4 rounded-t-3xl bg-surface-1 px-6 py-4 shadow-e2">
            <span className="text-sm">{t('settings.unsaved')}</span>
            <div className="flex gap-2">
              <Button
                variant="text"
                onClick={() => {
                  setS(saved)
                  setClear([])
                }}
              >
                {t('common.cancel')}
              </Button>
              <Button onClick={save} loading={busy}>
                {t('common.save')}
              </Button>
            </div>
          </div>
        </div>
      )}
    </div>
  )
}

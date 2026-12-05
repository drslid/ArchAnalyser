import { useState, type FormEvent } from 'react'
import { ShieldCheck, ShieldOff } from 'lucide-react'
import { ApiError, post, put } from '../lib/api'
import { isLang, LANGS, useI18n } from '../lib/i18n'
import { useRouter } from '../lib/router'
import { errorText, useMe, useSession, useTheme, useToast } from '../lib/session'
import { MfaEnroll } from './Auth'
import { ApiKeysCard } from '../components/apikeys'
import { Alert, Badge, Button, Dialog, PageHeader, Section, Select, Switch, Tabs, TextField } from '../components/ui'

const TABS = ['profile', 'prefs', 'security', 'keys'] as const
type Tab = (typeof TABS)[number]

export function ProfilePage() {
  const me = useMe()
  const { refresh, meta } = useSession()
  const { t, lang, setLang } = useI18n()
  const { theme, setTheme } = useTheme()
  const { path, search, navigate } = useRouter()
  const toast = useToast()
  const [name, setName] = useState(me.user.name)
  const [notify, setNotify] = useState(me.user.notifyScans)
  const [saving, setSaving] = useState(false)
  const tab: Tab = (TABS as readonly string[]).includes(search.get('section') || '') ? (search.get('section') as Tab) : 'profile'

  const saveInfo = async (e: FormEvent) => {
    e.preventDefault()
    setSaving(true)
    try {
      await put('/me', { name, lang, theme, notifyScans: notify })
      await refresh()
      toast(t('common.saved'))
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setSaving(false)
    }
  }

  return (
    <div className="aa-enter flex flex-col gap-6">
      <PageHeader title={t('profile.title')} subtitle={me.user.email} />
      <Tabs value={tab} onChange={(v) => navigate(path + '?section=' + v, { replace: true })} items={TABS.map((v) => ({ value: v, label: t(('profile.tab.' + v) as 'profile.tab.profile') }))} />
      {tab === 'profile' && (
        <Section title={t('profile.info')}>
          <form onSubmit={saveInfo} className="flex max-w-xl flex-col gap-4">
            <TextField label={t('common.name')} value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" />
            <TextField label={t('common.email')} value={me.user.email} readOnly disabled hint={t('profile.emailHint')} />
            <TextField label={t('common.role')} value={t(('role.' + me.user.role) as 'role.admin')} readOnly disabled hint={t(('role.' + me.user.role + '.help') as 'role.admin.help')} />
            <div>
              <Button type="submit" loading={saving}>
                {t('common.save')}
              </Button>
            </div>
          </form>
        </Section>
      )}
      {tab === 'prefs' && (
        <Section title={t('profile.tab.prefs')}>
          <form onSubmit={saveInfo} className="flex max-w-xl flex-col gap-4">
            <div className="grid gap-4 sm:grid-cols-2">
              <Select label={t('common.language')} value={lang} onChange={(e) => isLang(e.target.value) && setLang(e.target.value)}>
                {LANGS.map((l) => (
                  <option key={l.code} value={l.code}>
                    {l.name}
                  </option>
                ))}
              </Select>
              <Select label={t('common.theme')} value={theme} onChange={(e) => setTheme(e.target.value as '' | 'light' | 'dark')}>
                <option value="">{t('common.themeSystem')}</option>
                <option value="light">{t('common.themeLight')}</option>
                <option value="dark">{t('common.themeDark')}</option>
              </Select>
            </div>
            <Switch checked={notify} onChange={setNotify} label={t('profile.notify')} hint={!me.features?.mail ? t('forgot.noMail') : undefined} />
            <div>
              <Button type="submit" loading={saving}>
                {t('common.save')}
              </Button>
            </div>
          </form>
        </Section>
      )}
      {tab === 'security' && (
        <>
          <PasswordSection min={meta?.passwordMinLength || 12} />
          <MfaSection />
        </>
      )}
      {tab === 'keys' && <ApiKeysCard />}
    </div>
  )
}

function PasswordSection({ min }: { min: number }) {
  const { t } = useI18n()
  const me = useMe()
  const toast = useToast()
  const [current, setCurrent] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) return setError(t('password.mismatch'))
    setBusy(true)
    setError('')
    try {
      await post('/me/password', { current, password })
      setCurrent('')
      setPassword('')
      setConfirm('')
      toast(t('profile.changed'), 'success')
    } catch (err) {
      const c = err instanceof ApiError ? err.code : ''
      setError(c === 'bad_credentials' ? t('profile.badCurrent') : c === 'password_short' ? t('password.short', { n: min }) : c === 'password_email' ? t('password.email') : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <Section title={t('profile.password')}>
      <form onSubmit={submit} className="flex max-w-xl flex-col gap-4">
        <input type="email" autoComplete="username" value={me.user.email} readOnly hidden />
        <TextField label={t('profile.current')} type="password" autoComplete="current-password" required value={current} onChange={(e) => setCurrent(e.target.value)} />
        <TextField label={t('password.new')} type="password" autoComplete="new-password" required value={password} onChange={(e) => setPassword(e.target.value)} hint={t('password.hint', { n: min })} />
        <TextField label={t('password.confirm')} type="password" autoComplete="new-password" required value={confirm} onChange={(e) => setConfirm(e.target.value)} />
        {error && <Alert tone="error">{error}</Alert>}
        <div>
          <Button type="submit" variant="tonal" loading={busy}>
            {t('profile.change')}
          </Button>
        </div>
      </form>
    </Section>
  )
}

function MfaSection() {
  const { t } = useI18n()
  const me = useMe()
  const { refresh } = useSession()
  const toast = useToast()
  const [enrolling, setEnrolling] = useState(false)
  const [disabling, setDisabling] = useState(false)
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const on = me.user.mfa
  return (
    <Section
      title={t('profile.mfa')}
      description={on ? t('profile.mfaOn') : t('profile.mfaOff')}
      actions={
        on ? (
          <Badge tone="success" icon={<ShieldCheck size={14} />}>
            {t('common.enabled')}
          </Badge>
        ) : (
          <Badge tone="warning" icon={<ShieldOff size={14} />}>
            {t('common.disabled')}
          </Badge>
        )
      }
    >
      {on ? (
        me.features?.mfaRequired ? (
          <p className="text-sm text-muted">{t('profile.mfaRequired')}</p>
        ) : (
          <Button variant="outlined" onClick={() => setDisabling(true)}>
            {t('profile.mfaDisable')}
          </Button>
        )
      ) : (
        <Button icon={<ShieldCheck size={18} />} onClick={() => setEnrolling(true)}>
          {t('profile.mfaEnable')}
        </Button>
      )}
      <Dialog open={enrolling} onClose={() => setEnrolling(false)} title={t('mfaSetup.title')} wide>
        <div className="pb-4">
          {enrolling && (
            <MfaEnroll
              onCancel={() => setEnrolling(false)}
              onDone={async () => {
                setEnrolling(false)
                await refresh()
                toast(t('common.saved'), 'success')
              }}
            />
          )}
        </div>
      </Dialog>
      <Dialog
        open={disabling}
        onClose={() => setDisabling(false)}
        title={t('profile.mfaDisable')}
        actions={
          <>
            <Button variant="text" onClick={() => setDisabling(false)}>
              {t('common.cancel')}
            </Button>
            <Button
              variant="danger"
              onClick={async () => {
                setError('')
                try {
                  await post('/me/mfa/disable', { password })
                  setDisabling(false)
                  setPassword('')
                  await refresh()
                } catch (err) {
                  setError(err instanceof ApiError && err.code === 'bad_credentials' ? t('profile.badCurrent') : errorText(t, err))
                }
              }}
            >
              {t('profile.mfaDisable')}
            </Button>
          </>
        }
      >
        <div className="flex flex-col gap-4 pb-2">
          <p className="text-sm text-muted">{t('profile.mfaDisableText')}</p>
          <TextField label={t('common.password')} type="password" autoComplete="current-password" value={password} onChange={(e) => setPassword(e.target.value)} />
          {error && <Alert tone="error">{error}</Alert>}
        </div>
      </Dialog>
    </Section>
  )
}

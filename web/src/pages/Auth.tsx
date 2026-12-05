import { useEffect, useState, type FormEvent } from 'react'
import QRCode from 'qrcode'
import { ApiError, post } from '../lib/api'
import { useI18n } from '../lib/i18n'
import { hashParam, Link, useRouter } from '../lib/router'
import { errorText, useSession } from '../lib/session'
import { AuthLayout } from '../components/Shell'
import { Alert, Button, CopyField, Spinner, TextField } from '../components/ui'

function passwordError(t: ReturnType<typeof useI18n>['t'], code: string, min: number) {
  if (code === 'password_short') return t('password.short', { n: min })
  if (code === 'password_email') return t('password.email')
  return ''
}

export function LoginPage() {
  const { me, meta, refresh, expired } = useSession()
  const { t } = useI18n()
  const { navigate, search } = useRouter()
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const [forgot, setForgot] = useState(false)

  const done = (stage: string) => {
    if (stage === 'ok') navigate(search.get('next')?.startsWith('/') ? search.get('next')! : '/', { replace: true })
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      const r = await post<{ stage: string }>('/auth/login', { email, password })
      await refresh()
      done(r.stage)
    } catch (err) {
      const code = err instanceof ApiError ? err.code : ''
      setError(code === 'bad_credentials' ? t('login.bad') : code === 'locked' ? t('login.locked') : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  if (me?.stage === 'mfa') return <MfaStep onDone={() => done('ok')} />
  if (me?.stage === 'mfa-setup')
    return (
      <AuthLayout wide>
        <h1 className="text-2xl">{t('mfaSetup.title')}</h1>
        <p className="mt-2 mb-6 text-sm text-muted">{t('mfaSetup.required')}</p>
        <MfaEnroll
          onDone={async () => {
            await refresh()
            done('ok')
          }}
        />
        <OtherAccount />
      </AuthLayout>
    )
  if (forgot) return <ForgotStep onBack={() => setForgot(false)} />

  return (
    <AuthLayout>
      <h1 className="text-2xl">{t('login.title')}</h1>
      <p className="mt-1 mb-8 text-[15px] text-muted">{t('login.subtitle')}</p>
      {expired && (
        <div className="mb-4">
          <Alert tone="warning">{t('login.expired')}</Alert>
        </div>
      )}
      <form onSubmit={submit} className="flex flex-col gap-4">
        <TextField label={t('common.email')} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} autoFocus />
        <TextField label={t('common.password')} type="password" autoComplete="current-password" required value={password} onChange={(e) => setPassword(e.target.value)} />
        {error && <Alert tone="error">{error}</Alert>}
        <div className="mt-4 flex items-center justify-between gap-2">
          <button type="button" className="rounded-full px-2 py-1 text-sm font-medium text-primary hover:bg-primary/8" onClick={() => setForgot(true)}>
            {t('login.forgot')}
          </button>
          <Button type="submit" loading={busy}>
            {t('login.submit')}
          </Button>
        </div>
      </form>
      {meta && <p className="mt-8 text-center text-xs text-muted">ArchAnalyser {meta.version}</p>}
    </AuthLayout>
  )
}

function OtherAccount() {
  const { logout } = useSession()
  const { t } = useI18n()
  return (
    <div className="mt-6 text-center">
      <button type="button" className="rounded-full px-3 py-1 text-sm font-medium text-primary hover:bg-primary/8" onClick={() => logout()}>
        {t('mfa.other')}
      </button>
    </div>
  )
}

function MfaStep({ onDone }: { onDone: () => void }) {
  const { t } = useI18n()
  const { refresh, me } = useSession()
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await post('/auth/mfa', { code })
      await refresh()
      onDone()
    } catch (err) {
      const c = err instanceof ApiError ? err.code : ''
      if (c === 'rate_limited') await refresh()
      setError(c === 'bad_code' ? t('mfa.bad') : errorText(t, err))
      setCode('')
    } finally {
      setBusy(false)
    }
  }
  return (
    <AuthLayout>
      <h1 className="text-2xl">{t('mfa.title')}</h1>
      <p className="mt-1 mb-2 text-sm text-muted">{me?.user.email}</p>
      <p className="mb-6 text-[15px] text-muted">{t('mfa.subtitle')}</p>
      <form onSubmit={submit} className="flex flex-col gap-4">
        <TextField
          label={t('mfa.code')}
          inputMode="numeric"
          autoComplete="one-time-code"
          pattern="[0-9 ]{6,7}"
          maxLength={7}
          required
          autoFocus
          value={code}
          onChange={(e) => setCode(e.target.value)}
          className="font-mono text-lg tracking-[0.3em]"
        />
        {error && <Alert tone="error">{error}</Alert>}
        <div className="mt-2 flex justify-end">
          <Button type="submit" loading={busy}>
            {t('mfa.verify')}
          </Button>
        </div>
      </form>
      <OtherAccount />
    </AuthLayout>
  )
}

/** TOTP enrolment: QR code, manual key and first code. */
export function MfaEnroll({ onDone, onCancel }: { onDone: () => void; onCancel?: () => void }) {
  const { t } = useI18n()
  const [data, setData] = useState<{ secret: string; url: string; qr: string } | null>(null)
  const [code, setCode] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const start = async () => {
    setError('')
    try {
      const r = await post<{ secret: string; url: string }>('/auth/mfa/enroll')
      const qr = await QRCode.toDataURL(r.url, { margin: 1, width: 200, errorCorrectionLevel: 'M' })
      setData({ ...r, qr })
    } catch (err) {
      setError(errorText(t, err))
    }
  }
  useEffect(() => {
    start()
  }, [])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await post('/auth/mfa/confirm', { code })
      onDone()
    } catch (err) {
      const c = err instanceof ApiError ? err.code : ''
      if (c === 'expired') {
        setError(t('mfaSetup.expired'))
        start()
      } else setError(c === 'bad_code' ? t('mfa.bad') : errorText(t, err))
      setCode('')
    } finally {
      setBusy(false)
    }
  }

  if (!data)
    return error ? (
      <Alert tone="error">{error}</Alert>
    ) : (
      <div className="flex justify-center py-10 text-primary">
        <Spinner />
      </div>
    )
  return (
    <form onSubmit={submit} className="flex flex-col gap-5">
      <ol className="flex flex-col gap-5 text-sm leading-relaxed">
        <li className="flex flex-col gap-3">
          <span>1. {t('mfaSetup.step1')}</span>
          <div className="flex flex-wrap items-center gap-5">
            <img src={data.qr} alt="QR code" width={168} height={168} className="rounded-xl border border-line bg-white p-1" />
            <div className="min-w-0 flex-1">
              <p className="mb-2 text-xs text-muted">{t('mfaSetup.manual')}</p>
              <CopyField value={data.secret.replace(/(.{4})/g, '$1 ').trim()} />
            </div>
          </div>
        </li>
        <li className="flex flex-col gap-3">
          <span>2. {t('mfaSetup.step2')}</span>
          <TextField
            label={t('mfa.code')}
            inputMode="numeric"
            autoComplete="one-time-code"
            maxLength={7}
            required
            value={code}
            onChange={(e) => setCode(e.target.value)}
            className="font-mono text-lg tracking-[0.3em]"
          />
        </li>
      </ol>
      {error && <Alert tone="error">{error}</Alert>}
      <div className="flex justify-end gap-2">
        {onCancel && (
          <Button variant="text" onClick={onCancel}>
            {t('common.cancel')}
          </Button>
        )}
        <Button type="submit" loading={busy}>
          {t('mfaSetup.confirm')}
        </Button>
      </div>
    </form>
  )
}

function ForgotStep({ onBack }: { onBack: () => void }) {
  const { t } = useI18n()
  const { meta } = useSession()
  const [email, setEmail] = useState('')
  const [sent, setSent] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await post('/auth/forgot', { email })
      setSent(true)
    } catch (err) {
      setError(errorText(t, err))
    } finally {
      setBusy(false)
    }
  }
  return (
    <AuthLayout>
      <h1 className="text-2xl">{t('forgot.title')}</h1>
      {!meta?.mailEnabled ? (
        <div className="mt-6">
          <Alert tone="warning">{t('forgot.noMail')}</Alert>
        </div>
      ) : sent ? (
        <div className="mt-6">
          <Alert tone="success">{t('forgot.sent')}</Alert>
        </div>
      ) : (
        <form onSubmit={submit} className="mt-6 flex flex-col gap-4">
          <p className="text-sm text-muted">{t('forgot.text')}</p>
          <TextField label={t('common.email')} type="email" autoComplete="username" required value={email} onChange={(e) => setEmail(e.target.value)} autoFocus />
          {error && <Alert tone="error">{error}</Alert>}
          <div className="flex justify-end">
            <Button type="submit" loading={busy}>
              {t('forgot.send')}
            </Button>
          </div>
        </form>
      )}
      <div className="mt-6">
        <button type="button" className="rounded-full px-2 py-1 text-sm font-medium text-primary hover:bg-primary/8" onClick={onBack}>
          {t('forgot.back')}
        </button>
      </div>
    </AuthLayout>
  )
}

function NewPassword({
  min,
  email,
  password,
  setPassword,
  confirm,
  setConfirm,
}: {
  min: number
  email?: string
  password: string
  setPassword: (v: string) => void
  confirm: string
  setConfirm: (v: string) => void
}) {
  const { t } = useI18n()
  const short = password.length > 0 && [...password].length < min
  const mismatch = confirm.length > 0 && confirm !== password
  return (
    <>
      {email && <input type="email" autoComplete="username" value={email} readOnly hidden />}
      <TextField
        label={t('password.new')}
        type="password"
        autoComplete="new-password"
        required
        value={password}
        onChange={(e) => setPassword(e.target.value)}
        hint={t('password.hint', { n: min })}
        error={short ? t('password.short', { n: min }) : undefined}
      />
      <TextField
        label={t('password.confirm')}
        type="password"
        autoComplete="new-password"
        required
        value={confirm}
        onChange={(e) => setConfirm(e.target.value)}
        error={mismatch ? t('password.mismatch') : undefined}
      />
    </>
  )
}

export function SetupPage() {
  const { t, lang } = useI18n()
  const { meta, refresh } = useSession()
  const { navigate } = useRouter()
  const [fromLink] = useState(() => hashParam('token'))
  const [code, setCode] = useState(fromLink || '')
  const [verified, setVerified] = useState(false)
  const [org, setOrg] = useState('')
  const [name, setName] = useState('')
  const [email, setEmail] = useState('')
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const min = meta?.passwordMinLength || 12

  useEffect(() => {
    if (fromLink) window.history.replaceState(null, '', '/setup')
  }, [fromLink])

  if (meta && !meta.setupRequired)
    return (
      <AuthLayout>
        <Alert tone="primary">{t('setup.done')}</Alert>
        <div className="mt-6 flex justify-end">
          <Button onClick={() => navigate('/login')}>{t('login.submit')}</Button>
        </div>
      </AuthLayout>
    )

  const check = async (e: FormEvent) => {
    e.preventDefault()
    setBusy(true)
    setError('')
    try {
      await post('/setup/check', { token: code })
      setVerified(true)
    } catch (err) {
      setError(err instanceof ApiError && err.code === 'bad_token' ? t('setup.badToken') : errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) return setError(t('password.mismatch'))
    setBusy(true)
    setError('')
    try {
      await post('/setup', { token: code, email, name, password, lang, orgName: org })
      await refresh()
      navigate('/login', { replace: true })
    } catch (err) {
      const c = err instanceof ApiError ? err.code : ''
      setError(c === 'bad_token' ? t('setup.badToken') : passwordError(t, c, min) || errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthLayout wide>
      <h1 className="text-2xl">{t('setup.title')}</h1>
      <p className="mt-1 mb-8 text-[15px] text-muted">{t('setup.subtitle')}</p>
      {!verified ? (
        <form onSubmit={check} className="flex flex-col gap-4">
          <TextField
            label={t('setup.code')}
            hint={t('setup.codeHelp')}
            required
            value={code}
            onChange={(e) => setCode(e.target.value)}
            autoComplete="one-time-code"
            autoCapitalize="characters"
            spellCheck={false}
            placeholder="XXXX-XXXX-XXXX"
            dir="ltr"
            className="font-mono text-lg tracking-[0.12em] uppercase"
          />
          {error && <Alert tone="error">{error}</Alert>}
          <div className="mt-2 flex justify-end">
            <Button type="submit" loading={busy}>
              {t('common.next')}
            </Button>
          </div>
        </form>
      ) : (
        <form onSubmit={submit} className="flex flex-col gap-4">
          <TextField label={t('setup.org') + ' (' + t('common.optional') + ')'} value={org} onChange={(e) => setOrg(e.target.value)} autoComplete="organization" />
          <TextField label={t('setup.name')} value={name} onChange={(e) => setName(e.target.value)} autoComplete="name" />
          <TextField label={t('common.email')} type="email" required value={email} onChange={(e) => setEmail(e.target.value)} autoComplete="username" />
          <NewPassword min={min} password={password} setPassword={setPassword} confirm={confirm} setConfirm={setConfirm} />
          <Alert tone="primary">{t('setup.mfaNext')}</Alert>
          {error && <Alert tone="error">{error}</Alert>}
          <div className="mt-2 flex justify-end">
            <Button type="submit" loading={busy}>
              {t('setup.submit')}
            </Button>
          </div>
        </form>
      )}
    </AuthLayout>
  )
}

/** Invitation acceptance and password reset. */
export function SetPasswordPage({ kind }: { kind: 'invite' | 'reset' }) {
  const { t, lang } = useI18n()
  const { meta, refresh } = useSession()
  const { navigate } = useRouter()
  const [token] = useState(() => hashParam('token'))
  const [info, setInfo] = useState<{ email: string } | null>(null)
  const [invalid, setInvalid] = useState(false)
  const [password, setPassword] = useState('')
  const [confirm, setConfirm] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)
  const min = meta?.passwordMinLength || 12

  useEffect(() => {
    if (!token) {
      setInvalid(true)
      return
    }
    window.history.replaceState(null, '', '/' + kind)
    post<{ email: string }>('/auth/token', { token, kind })
      .then(setInfo)
      .catch(() => setInvalid(true))
  }, [token, kind])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (password !== confirm) return setError(t('password.mismatch'))
    setBusy(true)
    setError('')
    try {
      await post('/auth/password', { token, kind, password, lang })
      await refresh()
      navigate('/login', { replace: true })
    } catch (err) {
      const c = err instanceof ApiError ? err.code : ''
      if (c === 'bad_token') setInvalid(true)
      setError(passwordError(t, c, min) || errorText(t, err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <AuthLayout>
      <h1 className="text-2xl">{kind === 'invite' ? t('invite.title') : t('reset.title')}</h1>
      {invalid ? (
        <div className="mt-6 flex flex-col gap-6">
          <Alert tone="error">{t('link.invalid')}</Alert>
          <Link to="/login" className="self-end rounded-full px-3 py-1 text-sm font-medium text-primary hover:bg-primary/8">
            {t('forgot.back')}
          </Link>
        </div>
      ) : !info ? (
        <div className="flex justify-center py-10 text-primary">
          <Spinner />
        </div>
      ) : (
        <>
          <p className="mt-1 mb-8 text-[15px] text-muted">{kind === 'invite' ? t('invite.subtitle', { email: info.email }) : t('reset.subtitle', { email: info.email })}</p>
          <form onSubmit={submit} className="flex flex-col gap-4">
            <NewPassword min={min} email={info.email} password={password} setPassword={setPassword} confirm={confirm} setConfirm={setConfirm} />
            {error && <Alert tone="error">{error}</Alert>}
            <div className="mt-2 flex justify-end">
              <Button type="submit" loading={busy}>
                {kind === 'invite' ? t('invite.submit') : t('reset.submit')}
              </Button>
            </div>
          </form>
        </>
      )}
    </AuthLayout>
  )
}

import {
  forwardRef,
  useEffect,
  useId,
  useRef,
  useState,
  type ButtonHTMLAttributes,
  type InputHTMLAttributes,
  type ReactNode,
  type SelectHTMLAttributes,
  type TextareaHTMLAttributes,
} from 'react'
import { Check, ChevronLeft, ChevronRight, Copy, Eye, EyeOff, Info, AlertTriangle, CircleAlert, CircleCheck, X } from 'lucide-react'
import { useI18n } from '../lib/i18n'

export function cx(...parts: (string | false | null | undefined)[]) {
  return parts.filter(Boolean).join(' ')
}

type Variant = 'filled' | 'tonal' | 'outlined' | 'text' | 'danger'

const variants: Record<Variant, string> = {
  filled: 'bg-action text-on-action hover:shadow-e1 hover:brightness-90 dark:hover:brightness-110 disabled:bg-fg/10 disabled:text-fg/40',
  tonal: 'bg-secondary-c text-on-secondary-c hover:shadow-e1 disabled:bg-fg/10 disabled:text-fg/40',
  outlined: 'border border-line text-primary hover:bg-primary/8 hover:border-primary/40 disabled:border-fg/10 disabled:text-fg/40',
  text: 'text-primary hover:bg-primary/8 disabled:text-fg/40',
  danger: 'bg-error text-surface hover:shadow-e1 hover:brightness-90 disabled:bg-fg/10 disabled:text-fg/40',
}

export const Button = forwardRef<
  HTMLButtonElement,
  ButtonHTMLAttributes<HTMLButtonElement> & { variant?: Variant; icon?: ReactNode; loading?: boolean; size?: 'md' | 'sm' }
>(function Button({ variant = 'filled', icon, loading, size = 'md', className, children, disabled, type = 'button', ...props }, ref) {
  return (
    <button
      ref={ref}
      type={type}
      disabled={disabled || loading}
      className={cx(
        'inline-flex shrink-0 items-center justify-center gap-2 rounded-full font-medium transition-[box-shadow,background-color,filter] select-none',
        size === 'md' ? 'h-10 px-6 text-sm' : 'h-8 px-4 text-[13px]',
        icon ? (size === 'md' ? 'ps-4' : 'ps-3') : '',
        variants[variant],
        className,
      )}
      {...props}
    >
      {loading ? <Spinner size={18} /> : icon}
      {children}
    </button>
  )
})

export function IconButton({
  label,
  className,
  children,
  active,
  ...props
}: ButtonHTMLAttributes<HTMLButtonElement> & { label: string; active?: boolean }) {
  return (
    <button
      type="button"
      aria-label={label}
      title={label}
      className={cx(
        'inline-flex size-10 shrink-0 items-center justify-center rounded-full text-muted transition-colors hover:bg-fg/8 disabled:opacity-40',
        active && 'bg-secondary-c text-on-secondary-c',
        className,
      )}
      {...props}
    >
      {children}
    </button>
  )
}

export function Spinner({ size = 24, className }: { size?: number; className?: string }) {
  return (
    <svg className={cx('animate-spin', className)} width={size} height={size} viewBox="0 0 24 24" fill="none" aria-hidden>
      <circle cx="12" cy="12" r="9" stroke="currentColor" strokeOpacity="0.2" strokeWidth="3" />
      <path d="M21 12a9 9 0 0 0-9-9" stroke="currentColor" strokeWidth="3" strokeLinecap="round" />
    </svg>
  )
}

export function LinearProgress({ value }: { value?: number }) {
  return (
    <div className="relative h-1 w-full overflow-hidden rounded-full bg-primary-c" role="progressbar" aria-valuenow={value} aria-valuemin={0} aria-valuemax={100}>
      {value === undefined ? (
        <div className="aa-indeterminate absolute inset-y-0 w-2/5 rounded-full bg-primary" />
      ) : (
        <div className="absolute inset-y-0 start-0 rounded-full bg-primary transition-[width] duration-500" style={{ width: Math.min(100, Math.max(2, value)) + '%' }} />
      )}
    </div>
  )
}

interface FieldProps {
  label: string
  hint?: ReactNode
  error?: string
}

function FieldShell({ id, label, hint, error, children }: FieldProps & { id: string; children: ReactNode }) {
  return (
    <div className="flex flex-col gap-1.5">
      <label htmlFor={id} className="text-[13px] font-medium text-muted">
        {label}
      </label>
      {children}
      {error ? (
        <p id={id + '-msg'} className="text-xs text-error">
          {error}
        </p>
      ) : hint ? (
        <p id={id + '-msg'} className="text-xs text-muted">
          {hint}
        </p>
      ) : null}
    </div>
  )
}

const inputClass =
  'h-12 w-full rounded-[4px] border border-outline bg-transparent px-4 text-[15px] text-fg outline-none transition-colors placeholder:text-muted hover:border-fg focus:border-primary focus:ring-1 focus:ring-primary disabled:opacity-50'

export const TextField = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement> & FieldProps>(function TextField(
  { label, hint, error, className, id, type, ...props },
  ref,
) {
  const auto = useId()
  const fid = id || auto
  const [show, setShow] = useState(false)
  const { t } = useI18n()
  const isPassword = type === 'password'
  return (
    <FieldShell id={fid} label={label} hint={hint} error={error}>
      <div className="relative">
        <input
          ref={ref}
          id={fid}
          type={isPassword && show ? 'text' : type}
          aria-invalid={!!error}
          aria-describedby={hint || error ? fid + '-msg' : undefined}
          className={cx(inputClass, isPassword && 'pe-12', error && 'border-error', className)}
          {...props}
        />
        {isPassword && (
          <button
            type="button"
            className="absolute inset-y-0 end-1 my-auto flex size-10 items-center justify-center rounded-full text-muted hover:bg-fg/8"
            onClick={() => setShow((s) => !s)}
            aria-label={show ? t('password.hide') : t('password.show')}
            title={show ? t('password.hide') : t('password.show')}
          >
            {show ? <EyeOff size={20} /> : <Eye size={20} />}
          </button>
        )}
      </div>
    </FieldShell>
  )
})

export function TextArea({ label, hint, error, className, id, ...props }: TextareaHTMLAttributes<HTMLTextAreaElement> & FieldProps) {
  const auto = useId()
  const fid = id || auto
  return (
    <FieldShell id={fid} label={label} hint={hint} error={error}>
      <textarea id={fid} className={cx(inputClass, 'h-auto min-h-24 py-3', className)} {...props} />
    </FieldShell>
  )
}

export function Select({ label, hint, error, className, id, children, ...props }: SelectHTMLAttributes<HTMLSelectElement> & FieldProps) {
  const auto = useId()
  const fid = id || auto
  return (
    <FieldShell id={fid} label={label} hint={hint} error={error}>
      <select id={fid} className={cx(inputClass, 'bg-surface', className)} {...props}>
        {children}
      </select>
    </FieldShell>
  )
}

export function Switch({ checked, onChange, label, hint, disabled }: { checked: boolean; onChange: (v: boolean) => void; label: string; hint?: ReactNode; disabled?: boolean }) {
  const id = useId()
  return (
    <div className="flex items-start justify-between gap-6 py-1">
      <div className="min-w-0">
        <label htmlFor={id} className="text-[15px] text-fg">
          {label}
        </label>
        {hint && <p className="mt-0.5 text-xs leading-relaxed text-muted">{hint}</p>}
      </div>
      <button
        id={id}
        type="button"
        role="switch"
        aria-checked={checked}
        disabled={disabled}
        onClick={() => onChange(!checked)}
        className={cx(
          'relative mt-0.5 inline-flex h-8 w-[52px] shrink-0 items-center rounded-full border-2 transition-colors disabled:opacity-40',
          checked ? 'border-primary bg-primary' : 'border-outline bg-surface-3',
        )}
      >
        <span
          className={cx(
            'flex items-center justify-center rounded-full transition-all',
            checked ? 'ms-[22px] size-6 bg-on-primary text-primary' : 'ms-1.5 size-4 bg-outline',
          )}
        >
          {checked && <Check size={14} strokeWidth={3} />}
        </span>
      </button>
    </div>
  )
}

export function Checkbox({ checked, onChange, label, hint }: { checked: boolean; onChange: (v: boolean) => void; label: ReactNode; hint?: string }) {
  return (
    <label className="flex cursor-pointer items-start gap-3 rounded-lg py-1.5">
      <input type="checkbox" checked={checked} onChange={(e) => onChange(e.target.checked)} className="mt-0.5 size-[18px] accent-[var(--primary)]" />
      <span className="text-sm">
        {label}
        {hint && <span className="block text-xs text-muted">{hint}</span>}
      </span>
    </label>
  )
}

export function Card({ className, children, ...props }: { className?: string; children: ReactNode } & React.HTMLAttributes<HTMLDivElement>) {
  return (
    <div className={cx('rounded-xl border border-line bg-surface', className)} {...props}>
      {children}
    </div>
  )
}

export type Tone = 'neutral' | 'primary' | 'success' | 'warning' | 'error'

const tones: Record<Tone, string> = {
  neutral: 'bg-surface-2 text-muted',
  primary: 'bg-primary-c text-on-primary-c',
  success: 'bg-success-c text-on-success-c',
  warning: 'bg-warning-c text-on-warning-c',
  error: 'bg-error-c text-on-error-c',
}

export function Badge({ tone = 'neutral', children, className, icon }: { tone?: Tone; children: ReactNode; className?: string; icon?: ReactNode }) {
  return (
    <span className={cx('inline-flex h-6 shrink-0 items-center gap-1 rounded-lg px-2 text-xs font-medium whitespace-nowrap', tones[tone], className)}>
      {icon}
      {children}
    </span>
  )
}

export function Alert({ tone = 'primary', children, title }: { tone?: Tone; children: ReactNode; title?: string }) {
  const Icon = tone === 'error' ? CircleAlert : tone === 'warning' ? AlertTriangle : tone === 'success' ? CircleCheck : Info
  return (
    <div className={cx('flex gap-3 rounded-lg px-4 py-3 text-sm leading-relaxed', tones[tone])} role={tone === 'error' ? 'alert' : undefined}>
      <Icon size={20} className="mt-0.5 shrink-0" />
      <div className="min-w-0">
        {title && <div className="font-medium">{title}</div>}
        {children}
      </div>
    </div>
  )
}

export function Dialog({
  open,
  onClose,
  title,
  children,
  actions,
  wide,
}: {
  open: boolean
  onClose: () => void
  title: string
  children: ReactNode
  actions?: ReactNode
  wide?: boolean
}) {
  const panel = useRef<HTMLDivElement>(null)
  const { t } = useI18n()
  useEffect(() => {
    if (!open) return
    const prev = document.activeElement as HTMLElement | null
    const first = panel.current?.querySelector<HTMLElement>('input:not([type=hidden]),select,textarea,button[data-autofocus]')
    ;(first || panel.current)?.focus()
    const onKey = (e: KeyboardEvent) => {
      if (e.key === 'Escape') onClose()
      if (e.key === 'Tab' && panel.current) {
        const items = panel.current.querySelectorAll<HTMLElement>('a[href],button:not(:disabled),input:not(:disabled),select,textarea,[tabindex]:not([tabindex="-1"])')
        if (!items.length) return
        const firstEl = items[0]
        const lastEl = items[items.length - 1]
        if (e.shiftKey && document.activeElement === firstEl) {
          e.preventDefault()
          lastEl.focus()
        } else if (!e.shiftKey && document.activeElement === lastEl) {
          e.preventDefault()
          firstEl.focus()
        }
      }
    }
    document.addEventListener('keydown', onKey)
    const overflow = document.body.style.overflow
    document.body.style.overflow = 'hidden'
    return () => {
      document.removeEventListener('keydown', onKey)
      document.body.style.overflow = overflow
      prev?.focus?.()
    }
  }, [open, onClose])
  if (!open) return null
  return (
    <div className="fixed inset-0 z-50 flex items-center justify-center bg-[var(--scrim)] p-4" onMouseDown={(e) => e.target === e.currentTarget && onClose()}>
      <div
        ref={panel}
        role="dialog"
        aria-modal="true"
        aria-label={title}
        tabIndex={-1}
        className={cx('aa-enter flex max-h-[90vh] w-full flex-col rounded-xl bg-surface shadow-e2 outline-none', wide ? 'max-w-3xl' : 'max-w-lg')}
      >
        <div className="flex items-start justify-between gap-4 px-6 pt-6 pb-4">
          <h2 className="text-2xl leading-8 font-normal">{title}</h2>
          <IconButton label={t('common.close')} onClick={onClose} className="-me-2 -mt-1">
            <X size={20} />
          </IconButton>
        </div>
        <div className="min-h-0 flex-1 overflow-y-auto px-6 pb-2">{children}</div>
        {actions && <div className="flex flex-wrap justify-end gap-2 px-6 pt-4 pb-6">{actions}</div>}
      </div>
    </div>
  )
}

export function Confirm({
  open,
  onClose,
  onConfirm,
  title,
  text,
  confirmLabel,
  danger = true,
  busy,
}: {
  open: boolean
  onClose: () => void
  onConfirm: () => void
  title: string
  text?: ReactNode
  confirmLabel: string
  danger?: boolean
  busy?: boolean
}) {
  const { t } = useI18n()
  return (
    <Dialog
      open={open}
      onClose={onClose}
      title={title}
      actions={
        <>
          <Button variant="text" onClick={onClose}>
            {t('common.cancel')}
          </Button>
          <Button variant={danger ? 'danger' : 'filled'} onClick={onConfirm} loading={busy} data-autofocus>
            {confirmLabel}
          </Button>
        </>
      }
    >
      {text && <p className="text-sm leading-relaxed text-muted">{text}</p>}
    </Dialog>
  )
}

export function Tabs<T extends string>({ value, onChange, items }: { value: T; onChange: (v: T) => void; items: { value: T; label: string; count?: number }[] }) {
  return (
    <div role="tablist" className="flex gap-1 overflow-x-auto border-b border-line">
      {items.map((it) => (
        <button
          key={it.value}
          role="tab"
          aria-selected={value === it.value}
          onClick={() => onChange(it.value)}
          className={cx(
            'relative h-12 shrink-0 px-3 text-sm font-medium whitespace-nowrap transition-colors hover:bg-fg/5 sm:px-4',
            value === it.value ? 'text-primary' : 'text-muted',
          )}
        >
          {it.label}
          {it.count !== undefined && <span className="ms-2 rounded-full bg-surface-2 px-2 py-0.5 text-xs text-muted">{it.count}</span>}
          {value === it.value && <span className="absolute inset-x-3 bottom-0 h-[3px] rounded-t-full bg-primary" />}
        </button>
      ))}
    </div>
  )
}

export function Menu({ trigger, children, align = 'end' }: { trigger: (open: boolean, toggle: () => void) => ReactNode; children: (close: () => void) => ReactNode; align?: 'start' | 'end' }) {
  const [open, setOpen] = useState(false)
  const ref = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!open) return
    const onDown = (e: MouseEvent) => {
      if (ref.current && !ref.current.contains(e.target as Node)) setOpen(false)
    }
    const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false)
    document.addEventListener('mousedown', onDown)
    document.addEventListener('keydown', onKey)
    return () => {
      document.removeEventListener('mousedown', onDown)
      document.removeEventListener('keydown', onKey)
    }
  }, [open])
  return (
    <div ref={ref} className="relative">
      {trigger(open, () => setOpen((o) => !o))}
      {open && (
        <div
          role="menu"
          className={cx('aa-enter absolute top-full z-40 mt-1 min-w-56 overflow-hidden rounded-xl bg-surface py-1.5 shadow-e2 ring-1 ring-line', align === 'end' ? 'end-0' : 'start-0')}
        >
          {children(() => setOpen(false))}
        </div>
      )}
    </div>
  )
}

export function MenuItem({ icon, children, onClick, danger, disabled }: { icon?: ReactNode; children: ReactNode; onClick: () => void; danger?: boolean; disabled?: boolean }) {
  return (
    <button
      role="menuitem"
      type="button"
      disabled={disabled}
      onClick={onClick}
      className={cx('flex h-12 w-full items-center gap-3 px-4 text-start text-sm hover:bg-fg/8 disabled:opacity-40', danger ? 'text-error' : 'text-fg')}
    >
      {icon && <span className="text-muted">{icon}</span>}
      {children}
    </button>
  )
}

export function EmptyState({ icon, title, text, action }: { icon: ReactNode; title: string; text?: string; action?: ReactNode }) {
  return (
    <div className="flex flex-col items-center px-6 py-14 text-center">
      <div className="mb-4 flex size-16 items-center justify-center rounded-full bg-primary-c text-on-primary-c">{icon}</div>
      <h3 className="text-lg font-medium">{title}</h3>
      {text && <p className="mt-1 max-w-md text-sm leading-relaxed text-muted">{text}</p>}
      {action && <div className="mt-6">{action}</div>}
    </div>
  )
}

export function PageHeader({ title, subtitle, actions, eyebrow }: { title: ReactNode; subtitle?: ReactNode; actions?: ReactNode; eyebrow?: ReactNode }) {
  return (
    <div className="mb-6 flex flex-wrap items-end justify-between gap-4">
      <div className="min-w-0">
        {eyebrow && <div className="mb-1 text-sm text-muted">{eyebrow}</div>}
        <h1 className="text-[28px] leading-9 font-normal break-words">{title}</h1>
        {subtitle && <div className="mt-1 text-sm text-muted">{subtitle}</div>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </div>
  )
}

/** Numbered pages (first, last, current and its neighbours) with the range shown. */
export function Pagination({ page, total, size, onChange }: { page: number; total: number; size: number; onChange: (page: number) => void }) {
  const { t } = useI18n()
  const pages = Math.ceil(total / size)
  if (pages <= 1) return null
  const nums: (number | null)[] = []
  for (let i = 0; i < pages; i++) {
    if (i === 0 || i === pages - 1 || Math.abs(i - page) <= 1) nums.push(i)
    else if (nums[nums.length - 1] !== null) nums.push(null)
  }
  return (
    <nav className="flex flex-wrap items-center justify-between gap-3 px-4 py-3 text-sm">
      <span className="text-muted tabular-nums">{t('common.range', { from: page * size + 1, to: Math.min(total, (page + 1) * size), total })}</span>
      <div className="flex items-center gap-1">
        <IconButton label={t('common.previous')} disabled={page === 0} onClick={() => onChange(page - 1)} className="size-8">
          <ChevronLeft size={18} className="rtl:rotate-180" />
        </IconButton>
        {nums.map((n, i) =>
          n === null ? (
            <span key={'gap' + i} className="px-1 text-muted">
              …
            </span>
          ) : (
            <button
              key={n}
              type="button"
              aria-current={n === page ? 'page' : undefined}
              onClick={() => onChange(n)}
              className={cx('h-8 min-w-8 rounded-full px-2 tabular-nums', n === page ? 'bg-primary text-on-primary' : 'hover:bg-fg/8')}
            >
              {n + 1}
            </button>
          ),
        )}
        <IconButton label={t('common.next')} disabled={page >= pages - 1} onClick={() => onChange(page + 1)} className="size-8">
          <ChevronRight size={18} className="rtl:rotate-180" />
        </IconButton>
      </div>
    </nav>
  )
}

export function CopyField({ value, multiline, label, wrap }: { value: string; multiline?: boolean; label?: string; wrap?: boolean }) {
  const { t } = useI18n()
  const [done, setDone] = useState(false)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value)
    } catch {
      const ta = document.createElement('textarea')
      ta.value = value
      document.body.appendChild(ta)
      ta.select()
      document.execCommand('copy')
      ta.remove()
    }
    setDone(true)
    window.setTimeout(() => setDone(false), 1500)
  }
  return (
    <div className="min-w-0">
      {label && <div className="mb-1.5 text-[13px] font-medium text-muted">{label}</div>}
      <div className="flex items-start gap-1 rounded-xl bg-surface-1 ps-3">
        {multiline ? (
          <pre className={cx('max-h-72 min-w-0 flex-1 overflow-auto py-2.5 font-mono text-xs leading-relaxed', wrap ? 'break-all whitespace-pre-wrap' : 'whitespace-pre')} dir="ltr">
            {value}
          </pre>
        ) : (
          <code className="min-w-0 flex-1 truncate py-2.5 font-mono text-[13px]" dir="ltr" title={value}>
            {value}
          </code>
        )}
        <IconButton label={done ? t('common.copied') : t('common.copy')} onClick={copy}>
          {done ? <Check size={18} className="text-success" /> : <Copy size={18} />}
        </IconButton>
      </div>
    </div>
  )
}

export function Avatar({ name, email, size = 32 }: { name: string; email: string; size?: number }) {
  const label = (name || email || '?').trim()
  const initials = label
    .split(/[\s@._-]+/)
    .filter(Boolean)
    .slice(0, 2)
    .map((p) => p[0]!.toUpperCase())
    .join('')
  return (
    <span
      className="inline-flex shrink-0 items-center justify-center rounded-full bg-primary-c font-medium text-on-primary-c"
      style={{ width: size, height: size, fontSize: size * 0.42 }}
      aria-hidden
    >
      {initials}
    </span>
  )
}

export function Skeleton({ className }: { className?: string }) {
  return <div className={cx('animate-pulse rounded-lg bg-surface-2', className)} />
}

export function Section({ title, description, children, actions }: { title: string; description?: ReactNode; children: ReactNode; actions?: ReactNode }) {
  return (
    <Card className="p-6">
      <div className="mb-5 flex flex-wrap items-start justify-between gap-3">
        <div>
          <h2 className="text-lg font-medium">{title}</h2>
          {description && <p className="mt-1 max-w-2xl text-sm leading-relaxed text-muted">{description}</p>}
        </div>
        {actions}
      </div>
      {children}
    </Card>
  )
}

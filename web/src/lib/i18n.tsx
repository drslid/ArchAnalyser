import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from 'react'
import en, { type Dict, type Key } from '../i18n/en'

export type Lang = 'en' | 'fr' | 'it' | 'de' | 'es' | 'ar' | 'ru' | 'pt' | 'zh'

export const LANGS: { code: Lang; name: string }[] = [
  { code: 'en', name: 'English' },
  { code: 'fr', name: 'Français' },
  { code: 'it', name: 'Italiano' },
  { code: 'de', name: 'Deutsch' },
  { code: 'es', name: 'Español' },
  { code: 'pt', name: 'Português' },
  { code: 'ru', name: 'Русский' },
  { code: 'ar', name: 'العربية' },
  { code: 'zh', name: '中文' },
]

const loaders: Record<Exclude<Lang, 'en'>, () => Promise<{ default: Dict }>> = {
  fr: () => import('../i18n/fr'),
  it: () => import('../i18n/it'),
  de: () => import('../i18n/de'),
  es: () => import('../i18n/es'),
  ar: () => import('../i18n/ar'),
  ru: () => import('../i18n/ru'),
  pt: () => import('../i18n/pt'),
  zh: () => import('../i18n/zh'),
}

export function isLang(v: string | null | undefined): v is Lang {
  return !!v && LANGS.some((l) => l.code === v)
}

/** Initial language: saved choice, then browser, then English. */
export function initialLang(): Lang {
  const saved = localStorage.getItem('aa-lang')
  if (isLang(saved)) return saved
  for (const l of navigator.languages || [navigator.language]) {
    const code = l.slice(0, 2).toLowerCase()
    if (isLang(code)) return code
  }
  return 'en'
}

export type TFunc = (key: Key, vars?: Record<string, string | number>) => string

interface I18nValue {
  lang: Lang
  setLang: (l: Lang) => void
  t: TFunc
  dir: 'ltr' | 'rtl'
  locale: string
}

const I18nContext = createContext<I18nValue>({ lang: 'en', setLang: () => {}, t: (k) => en[k], dir: 'ltr', locale: 'en' })

export function I18nProvider({ children }: { children: ReactNode }) {
  const [lang, setLangState] = useState<Lang>(initialLang)
  const [dict, setDict] = useState<Dict>(en)

  useEffect(() => {
    let alive = true
    if (lang === 'en') setDict(en)
    else
      loaders[lang]()
        .then((m) => alive && setDict(m.default))
        .catch(() => alive && setDict(en))
    const dir = lang === 'ar' ? 'rtl' : 'ltr'
    document.documentElement.lang = lang
    document.documentElement.dir = dir
    return () => {
      alive = false
    }
  }, [lang])

  const setLang = useCallback((l: Lang) => {
    localStorage.setItem('aa-lang', l)
    setLangState(l)
  }, [])

  const t = useCallback<TFunc>(
    (key, vars) => {
      let s = dict[key] ?? en[key] ?? key
      if (vars) for (const [k, v] of Object.entries(vars)) s = s.split('{' + k + '}').join(String(v))
      return s
    },
    [dict],
  )

  const value = useMemo<I18nValue>(
    () => ({ lang, setLang, t, dir: lang === 'ar' ? 'rtl' : 'ltr', locale: lang === 'zh' ? 'zh-CN' : lang }),
    [lang, setLang, t],
  )
  return <I18nContext.Provider value={value}>{children}</I18nContext.Provider>
}

export const useI18n = () => useContext(I18nContext)

/** Formats dates and durations in the interface language. */
export function useFormat() {
  const { locale } = useI18n()
  return useMemo(() => {
    const dt = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' })
    const d = new Intl.DateTimeFormat(locale, { dateStyle: 'medium' })
    const rel = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' })
    const num = new Intl.NumberFormat(locale)
    const pct = new Intl.NumberFormat(locale, { style: 'percent', maximumFractionDigits: 0 })
    const unit = (u: string, n: number) => new Intl.NumberFormat(locale, { style: 'unit', unit: u, unitDisplay: 'short' }).format(n)
    return {
      dateTime: (iso: string) => (iso ? dt.format(new Date(iso)) : ''),
      date: (iso: string) => (iso ? d.format(new Date(iso)) : ''),
      number: (n: number) => num.format(n),
      percent: (ratio: number) => pct.format(ratio),
      relative: (iso: string) => {
        if (!iso) return ''
        const s = (new Date(iso).getTime() - Date.now()) / 1000
        const a = Math.abs(s)
        if (a < 60) return rel.format(Math.round(s), 'second')
        if (a < 3600) return rel.format(Math.round(s / 60), 'minute')
        if (a < 86400) return rel.format(Math.round(s / 3600), 'hour')
        if (a < 86400 * 30) return rel.format(Math.round(s / 86400), 'day')
        return d.format(new Date(iso))
      },
      duration: (sec: number) => {
        if (sec < 60) return unit('second', Math.max(0, Math.round(sec)))
        const m = Math.floor(sec / 60)
        const s = Math.round(sec % 60)
        return unit('minute', m) + (s ? ' ' + unit('second', s) : '')
      },
      bytes: (b: number) => {
        if (b < 1024 * 1024) return new Intl.NumberFormat(locale, { style: 'unit', unit: 'kilobyte', maximumFractionDigits: 0 }).format(b / 1024)
        if (b < 1024 * 1024 * 1024) return new Intl.NumberFormat(locale, { style: 'unit', unit: 'megabyte', maximumFractionDigits: 1 }).format(b / 1024 / 1024)
        return new Intl.NumberFormat(locale, { style: 'unit', unit: 'gigabyte', maximumFractionDigits: 2 }).format(b / 1024 / 1024 / 1024)
      },
    }
  }, [locale])
}

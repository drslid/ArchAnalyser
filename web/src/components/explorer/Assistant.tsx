import { useEffect, useRef, useState } from 'react'
import { Copy, Download, MessageSquarePlus, SendHorizontal, Sparkles, X } from 'lucide-react'
import { post, type Scope } from '../../lib/api'
import { useFormat, useI18n } from '../../lib/i18n'
import { errorText, useToast } from '../../lib/session'
import { cx, IconButton, Spinner } from '../ui'
import { Markdown } from '../Markdown'

export interface ChatMessage {
  role: 'user' | 'assistant'
  content: string
  tools?: string[]
  tokens?: [number, number]
}

interface Reply {
  text: string
  tools: string[]
  inputTokens: number
  outputTokens: number
}

const QUICK = ['assistant.q1', 'assistant.q2', 'assistant.q3', 'assistant.q4', 'assistant.q5', 'assistant.q6'] as const
const MAX_SENT = 40

/**
 * Side panel to ask the assistant about the scan shown, within the current scope. Keep it mounted while
 * hidden to keep the conversation, and key it by scan: a new scan starts a new conversation.
 */
export function AssistantPanel({
  scanId,
  scope,
  scopeText,
  projectName,
  provider,
  onClose,
}: {
  scanId: string
  scope: Scope
  scopeText: string
  projectName: string
  provider: string
  onClose: () => void
}) {
  const { t, lang } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [messages, setMessages] = useState<ChatMessage[]>([])
  const [draft, setDraft] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [elapsed, setElapsed] = useState(0)
  const list = useRef<HTMLDivElement>(null)
  const request = useRef(0)

  useEffect(() => {
    list.current?.scrollTo({ top: list.current.scrollHeight, behavior: 'smooth' })
  }, [messages, busy])

  useEffect(() => {
    if (!busy) return
    const start = Date.now()
    setElapsed(0)
    const timer = window.setInterval(() => setElapsed(Math.round((Date.now() - start) / 1000)), 1000)
    return () => window.clearInterval(timer)
  }, [busy])

  const send = async (text: string) => {
    const q = text.trim()
    if (!q || busy) return
    const next: ChatMessage[] = [...messages, { role: 'user', content: q }]
    let sent = next.slice(-MAX_SENT)
    if (sent[0].role === 'assistant') sent = sent.slice(1)
    setMessages(next)
    setDraft('')
    setError('')
    setBusy(true)
    const id = ++request.current
    try {
      const r = await post<Reply>(`/scans/${scanId}/chat`, { ...scope, lang, messages: sent.map(({ role, content }) => ({ role, content })) })
      if (id !== request.current) return
      setMessages([...next, { role: 'assistant', content: r.text || '…', tools: r.tools, tokens: [r.inputTokens, r.outputTokens] }])
    } catch (err) {
      if (id !== request.current) return
      // the question goes back to the input, so that the conversation keeps alternating
      setMessages(messages)
      setDraft(q)
      setError(errorText(t, err))
    } finally {
      if (id === request.current) setBusy(false)
    }
  }

  const copy = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text)
      toast(t('assistant.copied'))
    } catch {
      toast(t('export.copyFailed'), 'error')
    }
  }

  const download = () => {
    const head = `# ${projectName} · ${scopeText}\n\n_${t('assistant.title')} · ${f.dateTime(new Date().toISOString())}_\n\n`
    const body = messages.map((m) => (m.role === 'user' ? `> **${t('assistant.you')}:** ${m.content.replace(/\n/g, '\n> ')}` : m.content)).join('\n\n---\n\n')
    const url = URL.createObjectURL(new Blob([head + body + '\n'], { type: 'text/markdown;charset=utf-8' }))
    const a = document.createElement('a')
    a.href = url
    a.download = `${projectName.replace(/[^\w.-]+/g, '-').toLowerCase() || 'archanalyser'}-assistant.md`
    a.click()
    setTimeout(() => URL.revokeObjectURL(url), 1000)
  }

  const toolNames = (tools: string[]) => {
    const n = new Map<string, number>()
    for (const tl of tools) n.set(tl, (n.get(tl) || 0) + 1)
    return [...n].map(([k, c]) => k.replace(/_/g, ' ') + (c > 1 ? ' ×' + c : '')).join(', ')
  }

  return (
    <aside className="flex h-full w-full flex-col bg-surface" aria-label={t('assistant.title')}>
      <div className="flex items-start gap-3 border-b border-line/70 px-4 py-3">
        <span className="mt-0.5 flex size-9 shrink-0 items-center justify-center rounded-full bg-primary-c text-on-primary-c">
          <Sparkles size={18} />
        </span>
        <div className="min-w-0 flex-1">
          <div className="text-[15px] font-medium">{t('assistant.title')}</div>
          <div className="truncate text-xs text-muted" title={scopeText}>
            {t('assistant.scope', { scope: scopeText })}
          </div>
        </div>
        {messages.length > 0 && (
          <>
            <IconButton label={t('assistant.download')} onClick={download}>
              <Download size={18} />
            </IconButton>
            <IconButton
              label={t('assistant.clear')}
              onClick={() => {
                request.current++
                setBusy(false)
                setError('')
                setMessages([])
              }}
            >
              <MessageSquarePlus size={18} />
            </IconButton>
          </>
        )}
        <IconButton label={t('common.close')} onClick={onClose}>
          <X size={20} />
        </IconButton>
      </div>

      <div ref={list} className="min-h-0 flex-1 overflow-y-auto px-4 py-4" aria-live="polite">
        {messages.length === 0 && (
          <div className="flex flex-col gap-2">
            <p className="mb-1 text-sm text-muted">{t('assistant.intro')}</p>
            {QUICK.map((k) => (
              <button
                key={k}
                type="button"
                onClick={() => send(t(k))}
                className="rounded-xl border border-line px-3 py-2 text-start text-sm hover:border-primary/50 hover:bg-primary/5"
              >
                {t(k)}
              </button>
            ))}
          </div>
        )}
        <div className="flex flex-col gap-4">
          {messages.map((m, i) =>
            m.role === 'user' ? (
              <div key={i} className="ms-8 self-end rounded-2xl rounded-ee-md bg-primary-c px-3.5 py-2 text-sm whitespace-pre-wrap text-on-primary-c" dir="auto">
                {m.content}
              </div>
            ) : (
              <div key={i} className="group">
                <Markdown text={m.content} />
                <div className="mt-1.5 flex flex-wrap items-center gap-x-3 gap-y-1 text-[11px] text-muted">
                  {m.tools && m.tools.length > 0 && <span title={m.tools.join(', ')}>{t('assistant.tools', { list: toolNames(m.tools) })}</span>}
                  {m.tokens && <span className="tabular-nums">{t('assistant.tokens', { in: f.number(m.tokens[0]), out: f.number(m.tokens[1]) })}</span>}
                  <button type="button" onClick={() => copy(m.content)} className="inline-flex items-center gap-1 rounded-full px-1.5 py-0.5 hover:bg-fg/8 hover:text-fg">
                    <Copy size={12} /> {t('assistant.copy')}
                  </button>
                </div>
              </div>
            ),
          )}
          {busy && (
            <div className="flex items-center gap-2 text-sm text-muted">
              <Spinner size={16} />
              {t('assistant.thinking')}
              {elapsed >= 3 && <span className="tabular-nums">{elapsed} s</span>}
            </div>
          )}
          {error && <p className="rounded-xl bg-error-c px-3 py-2 text-sm text-on-error-c">{t('assistant.failed', { error })}</p>}
        </div>
      </div>

      <form
        className="border-t border-line/70 px-3 pt-3 pb-2"
        onSubmit={(e) => {
          e.preventDefault()
          send(draft)
        }}
      >
        <div className="flex items-end gap-2 rounded-2xl bg-surface-1 px-3 py-2 focus-within:ring-2 focus-within:ring-primary/40">
          <textarea
            value={draft}
            onChange={(e) => setDraft(e.target.value)}
            onKeyDown={(e) => {
              if (e.key === 'Enter' && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault()
                send(draft)
              }
            }}
            rows={Math.min(6, Math.max(1, draft.split('\n').length))}
            maxLength={20000}
            placeholder={t('assistant.placeholder')}
            aria-label={t('assistant.placeholder')}
            className="max-h-40 min-h-6 flex-1 resize-none bg-transparent text-sm leading-6 outline-none"
            dir="auto"
          />
          <button
            type="submit"
            disabled={busy || !draft.trim()}
            className={cx('flex size-9 shrink-0 items-center justify-center rounded-full', busy || !draft.trim() ? 'text-muted' : 'bg-primary text-on-primary hover:brightness-110')}
            aria-label={t('assistant.send')}
            title={t('assistant.send')}
          >
            <SendHorizontal size={18} className="rtl:rotate-180" />
          </button>
        </div>
        <p className="mt-1.5 px-1 text-[11px] leading-snug text-muted">{t('assistant.notice', { provider })}</p>
      </form>
    </aside>
  )
}

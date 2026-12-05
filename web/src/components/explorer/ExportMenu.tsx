import { useEffect, useState, type ReactNode } from 'react'
import { BookOpen, ClipboardCopy, Download, FileCode2, FileJson, FileSpreadsheet, FileText, Image, Link2, Mail, Printer, Share2, Shapes, Trash2 } from 'lucide-react'
import { del, get, post, postFile, type Scope } from '../../lib/api'
import { scopeParams } from '../../lib/explorer'
import { useFormat, useI18n } from '../../lib/i18n'
import { errorText, useMe, useToast } from '../../lib/session'
import { Alert, Badge, Button, Checkbox, CopyField, Dialog, IconButton, Menu, MenuItem, Select, Spinner, TextArea } from '../ui'
import type { DiagramHandle } from './Diagram'

interface Props {
  projectId: string
  projectName: string
  scanId: string
  scanDate: string
  scope: Scope
  scopeLabel: string
  level: number
  canWrite: boolean
  /** the diagram, when it is drawn and visible */
  diagram: DiagramHandle | null
}

function slug(s: string) {
  return s
    .toLowerCase()
    .normalize('NFKD')
    .replace(/[^a-z0-9]+/g, '-')
    .replace(/^-+|-+$/g, '')
}

export function save(blob: Blob, name: string) {
  const url = URL.createObjectURL(blob)
  const a = document.createElement('a')
  a.href = url
  a.download = name
  document.body.appendChild(a)
  a.click()
  a.remove()
  window.setTimeout(() => URL.revokeObjectURL(url), 10000)
}

// decoded locally: fetching a data: URL is refused by the content security policy (connect-src 'self')
function dataURLBlob(url: string): Blob {
  const [head, b64] = url.split(',', 2)
  const bin = atob(b64 || '')
  const bytes = new Uint8Array(bin.length)
  for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i)
  return new Blob([bytes], { type: /data:([^;]+)/.exec(head)?.[1] || 'application/octet-stream' })
}

/** Export menu of the explorer: files, print, clipboard, share link and e-mail. */
export function ExportMenu(p: Props) {
  const { t, lang } = useI18n()
  const toast = useToast()
  const me = useMe()
  const [busy, setBusy] = useState('')
  const [sharing, setSharing] = useState(false)
  const [sending, setSending] = useState(false)

  const base = [slug(p.projectName), slug(p.scopeLabel)].filter(Boolean).join('-') + '-' + p.scanDate.slice(0, 10)
  const query = (() => {
    const q = scopeParams(p.scope)
    q.set('level', String(p.level))
    q.set('lang', lang)
    return q.toString()
  })()
  const body = async (withDiagram: boolean) => ({
    ...p.scope,
    level: p.level,
    lang,
    diagram: withDiagram && p.diagram ? await p.diagram.capture() : '',
  })

  const run = async (key: string, fn: () => Promise<void>) => {
    setBusy(key)
    try {
      await fn()
    } catch (err) {
      toast(err instanceof Error && err.message === 'clipboard' ? t('export.copyFailed') : errorText(t, err), 'error')
    } finally {
      setBusy('')
    }
  }

  const download = (format: string) => {
    const a = document.createElement('a')
    a.href = `/api/scans/${p.scanId}/export/${format}?${query}`
    a.download = ''
    document.body.appendChild(a)
    a.click()
    a.remove()
  }

  const document_ = () =>
    run('document', async () => {
      const { blob, name } = await postFile(`/scans/${p.scanId}/document`, await body(true))
      save(blob, name)
    })

  const dossier = (format: 'docx' | 'html') =>
    run('dossier-' + format, async () => {
      const { blob, name } = await postFile(`/scans/${p.scanId}/dossier`, { ...(await body(true)), format })
      save(blob, name)
    })

  const print = () => {
    // the window must open during the click, before any await (pop-up blockers)
    const w = window.open('', '_blank')
    if (!w) {
      toast(t('export.popup'), 'error')
      return
    }
    w.document.write(`<p style="font-family:sans-serif;color:#5f6368;padding:24px">${t('export.working').replace(/</g, '&lt;')}</p>`)
    run('print', async () => {
      try {
        const { blob } = await postFile(`/scans/${p.scanId}/document`, await body(true))
        const html = await blob.text()
        w.document.open()
        w.document.write(html)
        w.document.close()
        w.focus()
        window.setTimeout(() => w.print(), 400)
      } catch (err) {
        w.close()
        throw err
      }
    })
  }

  const png = () =>
    run('png', async () => {
      if (!p.diagram) return
      save(await dataURLBlob(await p.diagram.capture()), base + '.png')
    })

  const drawio = () => {
    if (!p.diagram) return
    save(new Blob([p.diagram.drawio(p.projectName + (p.scopeLabel ? ' · ' + p.scopeLabel : ''))], { type: 'application/xml' }), base + '.drawio')
  }

  const copyImage = () =>
    run('copyImage', async () => {
      if (!p.diagram) return
      if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined') throw new Error('clipboard')
      const blob = await dataURLBlob(await p.diagram.capture())
      await navigator.clipboard.write([new ClipboardItem({ 'image/png': blob })]).catch(() => {
        throw new Error('clipboard')
      })
      toast(t('export.copied'), 'success')
    })

  const copyTables = () =>
    run('copyTables', async () => {
      if (!navigator.clipboard?.write || typeof ClipboardItem === 'undefined') throw new Error('clipboard')
      const { blob } = await postFile(`/scans/${p.scanId}/document`, await body(false))
      const doc = new DOMParser().parseFromString(await blob.text(), 'text/html')
      const main = doc.querySelector('main')
      if (!main) throw new Error('document')
      // Confluence keeps the headings and tables of rich text; inline the few styles that matter
      main.querySelectorAll('table').forEach((tb) => tb.setAttribute('style', 'border-collapse:collapse'))
      main.querySelectorAll('th, td').forEach((c) => c.setAttribute('style', 'border:1px solid #c4c7c5;padding:4px 6px;vertical-align:top;text-align:start'))
      await navigator.clipboard
        .write([new ClipboardItem({ 'text/html': new Blob([main.outerHTML], { type: 'text/html' }), 'text/plain': new Blob([main.textContent || ''], { type: 'text/plain' }) })])
        .catch(() => {
          throw new Error('clipboard')
        })
      toast(t('export.copied'), 'success')
    })

  const item = (key: string, icon: ReactNode, label: string, onClick: () => void, close: () => void, needsDiagram = false, hint?: string) => (
    <MenuItem
      icon={busy === key ? <Spinner size={18} /> : icon}
      disabled={!!busy || (needsDiagram && !p.diagram)}
      onClick={() => {
        close()
        onClick()
      }}
    >
      <span className="flex flex-col">
        <span>{label}</span>
        {needsDiagram && !p.diagram ? <span className="text-xs text-muted">{t('export.diagramOnly')}</span> : hint && <span className="text-xs text-muted">{hint}</span>}
      </span>
    </MenuItem>
  )

  return (
    <>
      <Menu
        trigger={(_, toggle) => (
          <IconButton label={t('export.menu')} onClick={toggle} className="border border-line">
            {busy ? <Spinner size={18} /> : <Download size={18} />}
          </IconButton>
        )}
      >
        {(close) => (
          <div className="max-h-[75vh] min-w-72 overflow-y-auto">
            {item('xlsx', <FileSpreadsheet size={18} />, t('export.xlsx'), () => download('xlsx'), close)}
            {item('document', <FileText size={18} />, t('export.document'), document_, close)}
            {item('dossier-docx', <BookOpen size={18} />, t('export.dossierDocx'), () => dossier('docx'), close, false, t('export.dossierHint'))}
            {item('dossier-html', <BookOpen size={18} />, t('export.dossierHtml'), () => dossier('html'), close)}
            {item('print', <Printer size={18} />, t('export.print'), print, close)}
            {item('drawio', <Shapes size={18} />, t('export.drawio'), drawio, close, true)}
            {item('png', <Image size={18} />, t('export.png'), png, close, true)}
            {item('md', <FileCode2 size={18} />, t('export.md'), () => download('md'), close, false, t('export.mdHint'))}
            {item('json', <FileJson size={18} />, t('export.json'), () => download('json'), close)}
            <div className="my-1 border-t border-line" />
            {item('copyImage', <Image size={18} />, t('export.copyImage'), copyImage, close, true)}
            {item('copyTables', <ClipboardCopy size={18} />, t('export.copyTables'), copyTables, close)}
            {p.canWrite && (
              <>
                <div className="my-1 border-t border-line" />
                {item('share', <Share2 size={18} />, t('export.share'), () => setSharing(true), close)}
                {item('send', <Mail size={18} />, t('export.send'), () => setSending(true), close)}
              </>
            )}
          </div>
        )}
      </Menu>
      {sharing && <ShareDialog {...p} onClose={() => setSharing(false)} enabled={!!me.features?.shares} body={body} />}
      {sending && <SendDialog {...p} onClose={() => setSending(false)} enabled={!!me.features?.mail} body={body} />}
    </>
  )
}

interface ShareItem {
  id: string
  label: string
  by: string
  createdAt: string
  expiresAt: string
  revoked: boolean
  views: number
}

type BodyFn = (withDiagram: boolean) => Promise<Record<string, unknown>>

function ShareDialog(p: Props & { onClose: () => void; enabled: boolean; body: BodyFn }) {
  const { t } = useI18n()
  const f = useFormat()
  const toast = useToast()
  const [days, setDays] = useState('7')
  const [withDiagram, setWithDiagram] = useState(!!p.diagram)
  const [busy, setBusy] = useState(false)
  const [url, setUrl] = useState('')
  const [list, setList] = useState<ShareItem[] | null>(null)

  const load = () =>
    get<ShareItem[]>(`/projects/${p.projectId}/shares`)
      .then(setList)
      .catch(() => setList([]))
  useEffect(() => {
    load()
  }, []) // eslint-disable-line react-hooks/exhaustive-deps

  const create = async () => {
    setBusy(true)
    try {
      const r = await post<{ url: string }>(`/projects/${p.projectId}/shares`, { ...(await p.body(withDiagram)), scanId: p.scanId, days: Number(days) })
      setUrl(r.url)
      load()
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setBusy(false)
    }
  }

  const now = Date.now()
  return (
    <Dialog
      open
      onClose={p.onClose}
      title={t('share.title')}
      wide
      actions={
        <>
          <Button variant="text" onClick={p.onClose}>
            {t('common.close')}
          </Button>
          {!url && p.enabled && (
            <Button icon={<Link2 size={18} />} onClick={create} loading={busy}>
              {t('share.create')}
            </Button>
          )}
        </>
      }
    >
      {!p.enabled ? (
        <Alert tone="warning">{t('share.disabled')}</Alert>
      ) : url ? (
        <div className="space-y-3">
          <Alert tone="success" title={t('share.created')}>
            {t('share.copyHint')}
          </Alert>
          <CopyField value={url} />
        </div>
      ) : (
        <div className="space-y-4">
          <p className="text-sm text-muted">{t('share.text')}</p>
          <div className="text-sm">
            <span className="text-muted">{t('explorer.scope')} · </span>
            {p.scopeLabel || t('projects.scopeAll')}
          </div>
          <Select label={t('share.days')} value={days} onChange={(e) => setDays(e.target.value)}>
            {[1, 7, 30].map((d) => (
              <option key={d} value={d}>
                {d === 1 ? t('share.day1') : t('share.daysN', { n: d })}
              </option>
            ))}
          </Select>
          <Checkbox checked={withDiagram && !!p.diagram} onChange={setWithDiagram} label={p.diagram ? t('share.withDiagram') : t('export.diagramOnly')} />
        </div>
      )}
      <h3 className="mt-6 mb-2 text-sm font-medium">{t('share.active')}</h3>
      {list === null ? (
        <Spinner size={20} />
      ) : list.length === 0 ? (
        <p className="text-sm text-muted">{t('share.none')}</p>
      ) : (
        <ul className="divide-y divide-line/60">
          {list.map((s) => {
            const expired = new Date(s.expiresAt).getTime() < now
            return (
              <li key={s.id} className="flex flex-wrap items-center gap-x-3 gap-y-1 py-2 text-sm">
                <span className="min-w-0 flex-1 truncate font-medium">{s.label || t('projects.scopeAll')}</span>
                <span className="text-xs text-muted">{s.by}</span>
                <span className="text-xs text-muted">{t('share.views', { n: s.views })}</span>
                {s.revoked ? (
                  <Badge>{t('share.revoked')}</Badge>
                ) : expired ? (
                  <Badge>{t('share.expired')}</Badge>
                ) : (
                  <>
                    <span className="text-xs text-muted">{t('share.expires', { date: f.dateTime(s.expiresAt) })}</span>
                    <IconButton
                      label={t('share.revoke')}
                      onClick={async () => {
                        try {
                          await del('/shares/' + s.id)
                          load()
                        } catch (err) {
                          toast(errorText(t, err), 'error')
                        }
                      }}
                    >
                      <Trash2 size={18} />
                    </IconButton>
                  </>
                )}
              </li>
            )
          })}
        </ul>
      )}
    </Dialog>
  )
}

function SendDialog(p: Props & { onClose: () => void; enabled: boolean; body: BodyFn }) {
  const { t } = useI18n()
  const toast = useToast()
  const [to, setTo] = useState('')
  const [message, setMessage] = useState('')
  const [formats, setFormats] = useState<Record<string, boolean>>({ xlsx: true, html: true, md: false })
  const [withDiagram, setWithDiagram] = useState(!!p.diagram)
  const [busy, setBusy] = useState(false)

  const send = async () => {
    const list = to
      .split(/[\s,;]+/)
      .map((x) => x.trim())
      .filter(Boolean)
    setBusy(true)
    try {
      const r = await post<{ sent: number; failed: string[] }>(`/scans/${p.scanId}/send`, {
        ...(await p.body(withDiagram && formats.html)),
        to: list,
        message,
        formats: Object.keys(formats).filter((k) => formats[k]),
      })
      if (r.failed.length) toast(t('send.partial', { list: r.failed.join(', ') }), 'error')
      else toast(t('send.sent', { n: r.sent }), 'success')
      p.onClose()
    } catch (err) {
      toast(errorText(t, err), 'error')
    } finally {
      setBusy(false)
    }
  }

  return (
    <Dialog
      open
      onClose={p.onClose}
      title={t('send.title')}
      actions={
        <>
          <Button variant="text" onClick={p.onClose}>
            {t('common.cancel')}
          </Button>
          {p.enabled && (
            <Button icon={<Mail size={18} />} onClick={send} loading={busy} disabled={!to.trim() || !Object.values(formats).some(Boolean)}>
              {t('send.submit')}
            </Button>
          )}
        </>
      }
    >
      {!p.enabled ? (
        <Alert tone="warning">{t('send.noMail')}</Alert>
      ) : (
        <div className="space-y-4">
          <div className="text-sm">
            <span className="text-muted">{t('explorer.scope')} · </span>
            {p.scopeLabel || t('projects.scopeAll')}
          </div>
          <TextArea label={t('send.to')} hint={t('send.toHint')} value={to} onChange={(e) => setTo(e.target.value)} rows={2} />
          <div>
            <div className="mb-1 text-[13px] font-medium text-muted">{t('send.files')}</div>
            <div className="flex flex-col gap-1">
              <Checkbox checked={formats.xlsx} onChange={(v) => setFormats({ ...formats, xlsx: v })} label={t('export.xlsx')} />
              <Checkbox checked={formats.html} onChange={(v) => setFormats({ ...formats, html: v })} label={t('export.document')} />
              <Checkbox checked={formats.md} onChange={(v) => setFormats({ ...formats, md: v })} label={t('export.md')} />
            </div>
          </div>
          {formats.html && <Checkbox checked={withDiagram && !!p.diagram} onChange={setWithDiagram} label={p.diagram ? t('send.withDiagram') : t('export.diagramOnly')} />}
          <TextArea label={t('send.message')} value={message} onChange={(e) => setMessage(e.target.value)} rows={3} maxLength={2000} />
        </div>
      )}
    </Dialog>
  )
}

import { Fragment, type ReactNode } from 'react'

/**
 * Small Markdown renderer for assistant answers and release notes: headings, paragraphs, lists,
 * tables, quotes, code, bold, italics and http(s) links. It builds React elements only (no HTML
 * injection), so model output cannot add markup or scripts.
 */
export function Markdown({ text, className }: { text: string; className?: string }) {
  return <div className={'aa-md ' + (className || '')}>{blocks(text.replace(/\r\n?/g, '\n').split('\n'))}</div>
}

const reFence = /^\s*(```|~~~)\s*([\w+-]*)\s*$/
const reHeading = /^(#{1,6})\s+(.*?)\s*#*\s*$/
const reItem = /^(\s*)([-*+]|\d{1,3}[.)])\s+(.*)$/
const reRule = /^\s*([-*_])(\s*\1){2,}\s*$/
const reTableSep = /^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$/

function blocks(lines: string[]): ReactNode[] {
  const out: ReactNode[] = []
  let i = 0
  while (i < lines.length) {
    const line = lines[i]
    if (!line.trim()) {
      i++
      continue
    }
    const fence = line.match(reFence)
    if (fence) {
      const body: string[] = []
      i++
      while (i < lines.length && !lines[i].trim().startsWith(fence[1])) body.push(lines[i++])
      i++
      out.push(
        <figure key={out.length} className="aa-md-code">
          {fence[2] && <figcaption>{fence[2]}</figcaption>}
          <pre dir="ltr">
            <code>{body.join('\n')}</code>
          </pre>
        </figure>,
      )
      continue
    }
    const h = line.match(reHeading)
    if (h) {
      const level = Math.min(6, h[1].length + 2)
      const Tag = ('h' + level) as 'h3'
      out.push(
        <Tag key={out.length} dir="auto">
          {inline(h[2])}
        </Tag>,
      )
      i++
      continue
    }
    if (reRule.test(line)) {
      out.push(<hr key={out.length} />)
      i++
      continue
    }
    if (line.trim().startsWith('|') && i + 1 < lines.length && reTableSep.test(lines[i + 1])) {
      const rows: string[][] = [cells(line)]
      i += 2
      while (i < lines.length && lines[i].trim().startsWith('|')) rows.push(cells(lines[i++]))
      const [head, ...body] = rows
      out.push(
        <div key={out.length} className="aa-md-table">
          <table>
            <thead>
              <tr>
                {head.map((c, j) => (
                  <th key={j} dir="auto">
                    {inline(c)}
                  </th>
                ))}
              </tr>
            </thead>
            <tbody>
              {body.map((r, k) => (
                <tr key={k}>
                  {head.map((_, j) => (
                    <td key={j} dir="auto">
                      {inline(r[j] || '')}
                    </td>
                  ))}
                </tr>
              ))}
            </tbody>
          </table>
        </div>,
      )
      continue
    }
    if (line.trimStart().startsWith('>')) {
      const quote: string[] = []
      while (i < lines.length && lines[i].trimStart().startsWith('>')) quote.push(lines[i++].trimStart().replace(/^>\s?/, ''))
      out.push(<blockquote key={out.length}>{blocks(quote)}</blockquote>)
      continue
    }
    if (reItem.test(line)) {
      const items: { depth: number; ordered: boolean; text: string }[] = []
      while (i < lines.length) {
        const m = lines[i].match(reItem)
        if (m) {
          items.push({ depth: Math.min(3, Math.floor(m[1].replace(/\t/g, '  ').length / 2)), ordered: /\d/.test(m[2]), text: m[3] })
        } else if (lines[i].trim() && /^\s+/.test(lines[i]) && items.length) {
          items[items.length - 1].text += ' ' + lines[i].trim() // continuation of the item
        } else break
        i++
      }
      out.push(list(items, out.length))
      continue
    }
    const para: string[] = []
    while (i < lines.length && lines[i].trim() && !reFence.test(lines[i]) && !reHeading.test(lines[i]) && !reItem.test(lines[i]) && !lines[i].trimStart().startsWith('>') && !(lines[i].trim().startsWith('|') && i + 1 < lines.length && reTableSep.test(lines[i + 1])))
      para.push(lines[i++].trim())
    out.push(
      <p key={out.length} dir="auto">
        {para.map((p, j) => (
          <Fragment key={j}>
            {j > 0 && (para[j - 1].endsWith('  ') ? <br /> : ' ')}
            {inline(p)}
          </Fragment>
        ))}
      </p>,
    )
  }
  return out
}

function list(items: { depth: number; ordered: boolean; text: string }[], key: number): ReactNode {
  const Tag = items[0].ordered ? 'ol' : 'ul'
  return (
    <Tag key={key}>
      {items.map((it, j) => (
        <li key={j} dir="auto" style={it.depth ? { marginInlineStart: it.depth * 18 } : undefined}>
          {inline(it.text)}
        </li>
      ))}
    </Tag>
  )
}

function cells(line: string): string[] {
  let s = line.trim()
  if (s.startsWith('|')) s = s.slice(1)
  if (s.endsWith('|') && !s.endsWith('\\|')) s = s.slice(0, -1)
  const out: string[] = []
  let cur = ''
  for (let i = 0; i < s.length; i++) {
    if (s[i] === '\\' && s[i + 1] === '|') {
      cur += '|'
      i++
    } else if (s[i] === '|') {
      out.push(cur.trim())
      cur = ''
    } else cur += s[i]
  }
  out.push(cur.trim())
  return out
}

// code, bold, link, italic (asterisks only: underscores are common in identifiers)
const reInline = /(`+)([^`]+?)\1|\*\*(.+?)\*\*|\[([^\]]+)\]\(([^)\s]+)\)|\*(\S(?:.*?\S)?)\*|(https?:\/\/[^\s<>()]+[^\s<>().,;:!?'"])/g

function inline(text: string): ReactNode[] {
  const out: ReactNode[] = []
  let last = 0
  for (const m of text.matchAll(reInline)) {
    const at = m.index || 0
    if (at > last) out.push(text.slice(last, at))
    const k = out.length
    if (m[2] !== undefined) out.push(<code key={k}>{m[2]}</code>)
    else if (m[3] !== undefined) out.push(<strong key={k}>{inline(m[3])}</strong>)
    else if (m[4] !== undefined) out.push(link(m[5], inline(m[4]), k))
    else if (m[6] !== undefined) out.push(<em key={k}>{inline(m[6])}</em>)
    else if (m[7] !== undefined) out.push(link(m[7], m[7], k))
    last = at + m[0].length
  }
  if (last < text.length) out.push(text.slice(last))
  return out
}

function link(href: string, children: ReactNode, key: number): ReactNode {
  if (!/^https?:\/\//i.test(href)) return <Fragment key={key}>{children}</Fragment>
  return (
    <a key={key} href={href} target="_blank" rel="noopener noreferrer nofollow">
      {children}
    </a>
  )
}

import type { Lang } from '@/lib/i18n'

export function extractReadmeSection (raw: string, lang: Lang): string {
  const markers: Record<Lang, string> = {
    zh: '## 简体中文',
    zhHant: '## 繁體中文',
    en: '## English',
  }
  const text = raw.replace(/\r\n/g, '\n')
  const marker = markers[lang]
  const start = text.indexOf(marker)
  if (start < 0) {
    const first = text.indexOf('## ')
    return (first >= 0 ? text.slice(first) : text).trim()
  }
  const rest = text.slice(start + marker.length)
  const next = rest.search(/\n##\s+/)
  return (next >= 0 ? rest.slice(0, next) : rest).replace(/^\n+/, '').trim()
}

function escapeHtml (s: string): string {
  return s
    .replace(/&/g, '&amp;')
    .replace(/</g, '&lt;')
    .replace(/>/g, '&gt;')
    .replace(/"/g, '&quot;')
    .replace(/'/g, '&#39;')
}

function unescapeHtml (s: string): string {
  return s
    .replace(/&amp;/g, '&')
    .replace(/&lt;/g, '<')
    .replace(/&gt;/g, '>')
    .replace(/&quot;/g, '"')
    .replace(/&#39;/g, "'")
}

function resolveHref (href: string, repoBase: string): string {
  const h = href.trim()
  if (/^https?:\/\//.test(h)) return h
  if (h.startsWith('#')) return h
  const clean = h.replace(/^\.\//, '')
  if (!clean || clean.includes('..')) return ''
  return `${repoBase}/blob/main/${clean}`
}

function renderInline (source: string, repoBase: string): string {
  const codeSpans: string[] = []
  let text = escapeHtml(source)
  text = text.replace(/`([^`]+)`/g, (_, code: string) => {
    codeSpans.push(code)
    return `\u0000${codeSpans.length - 1}\u0000`
  })
  text = text.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>')
  text = text.replace(/\[([^\]]+)\]\(([^)]+)\)/g, (_, label: string, rawHref: string) => {
    const url = resolveHref(unescapeHtml(rawHref), repoBase)
    if (!url) return label
    return `<a href="${escapeHtml(url)}" target="_blank" rel="noopener noreferrer">${label}</a>`
  })
  text = text.replace(/\u0000(\d+)\u0000/g, (_, index: string) => `<code>${codeSpans[Number(index)] ?? ''}</code>`)
  return text
}

/** 轻量 Markdown 渲染：支持标题、列表、段落、粗体、行内代码、链接与代码块 */
export function renderReadmeMarkdown (markdown: string, repoBase: string): string {
  const lines = markdown.replace(/\r\n/g, '\n').split('\n')
  const html: string[] = []
  let listOpen = false
  let inCode = false
  let codeLines: string[] = []
  let paragraph: string[] = []

  const flushParagraph = () => {
    if (paragraph.length === 0) return
    html.push(`<p>${renderInline(paragraph.join(' '), repoBase)}</p>`)
    paragraph = []
  }
  const closeList = () => {
    if (listOpen) {
      html.push('</ul>')
      listOpen = false
    }
  }

  for (const rawLine of lines) {
    const line = rawLine.trimEnd()
    if (inCode) {
      if (line.trim().startsWith('```')) {
        html.push(`<pre><code>${escapeHtml(codeLines.join('\n'))}</code></pre>`)
        codeLines = []
        inCode = false
      } else {
        codeLines.push(rawLine)
      }
      continue
    }
    if (line.trim().startsWith('```')) {
      flushParagraph()
      closeList()
      inCode = true
      continue
    }
    const trimmed = line.trim()
    if (!trimmed || /^-{3,}$/.test(trimmed)) {
      flushParagraph()
      if (!trimmed) closeList()
      continue
    }
    const heading = /^(#{3,5})\s+(.+)$/.exec(trimmed)
    if (heading) {
      flushParagraph()
      closeList()
      const rawLevel = heading[1]?.length ?? 3
      const level = Math.min(5, Math.max(3, rawLevel + 1))
      html.push(`<h${level}>${renderInline(heading[2] ?? '', repoBase)}</h${level}>`)
      continue
    }
    const item = /^[-*]\s+(.+)$/.exec(trimmed)
    if (item) {
      flushParagraph()
      if (!listOpen) {
        html.push('<ul>')
        listOpen = true
      }
      html.push(`<li>${renderInline(item[1] ?? '', repoBase)}</li>`)
      continue
    }
    closeList()
    paragraph.push(trimmed)
  }
  if (inCode) html.push(`<pre><code>${escapeHtml(codeLines.join('\n'))}</code></pre>`)
  flushParagraph()
  closeList()
  return html.join('')
}

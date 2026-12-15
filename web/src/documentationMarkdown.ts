import { classHighlighter, highlightTree } from '@lezer/highlight'
import hljs from 'highlight.js/lib/common'
import dockerfile from 'highlight.js/lib/languages/dockerfile'
import powershell from 'highlight.js/lib/languages/powershell'
import MarkdownIt from 'markdown-it'
import { sysmlLanguage } from './sourceLanguage'

hljs.registerLanguage('dockerfile', dockerfile)
hljs.registerLanguage('powershell', powershell)

const markdown = new MarkdownIt({ html: false, highlight: highlightFence })
const escape = markdown.utils.escapeHtml
const safeLink = markdown.validateLink.bind(markdown)
markdown.validateLink = href => safeLink(href) && !/^data:/i.test(href)

// A documentation preview must never download an image on behalf of its reader.
markdown.renderer.rules.image = (tokens, index) => {
  const token = tokens[index]
  const url = escape(String(token.attrGet('src') ?? ''))
  const label = escape(token.content || 'Image')
  return `<a href="${url}" target="_blank" rel="noopener noreferrer">${label}</a>`
}
const renderLink = markdown.renderer.rules.link_open
markdown.renderer.rules.link_open = (tokens, index, options, env, renderer) => {
  const href = tokens[index].attrGet('href')
  if (typeof href === 'string' && !href.startsWith('#')) {
    tokens[index].attrSet('target', '_blank')
    tokens[index].attrSet('rel', 'noopener noreferrer')
  }
  return renderLink?.(tokens, index, options, env, renderer) ?? renderer.renderToken(tokens, index, options)
}

function highlightFence(code: string, language: string): string {
  const name = language.toLowerCase()
  if (name === 'sysml' || name === 'kerml') {
    let end = 0
    let html = ''
    highlightTree(sysmlLanguage.parser.parse(code), classHighlighter, (from, to, classes) => {
      html += escape(code.slice(end, from))
      html += `<span class="${classes}">${escape(code.slice(from, to))}</span>`
      end = to
    })
    return html + escape(code.slice(end))
  }
  return name && hljs.getLanguage(name) ? hljs.highlight(code, { language: name }).value : ''
}

export function renderDocumentation(value: string) {
  return markdown.render(value)
}

export function renderHelpChapter(value: string) {
  const env = {}
  const tokens = markdown.parse(value, env)
  for (const token of tokens) {
    if (token.type === 'heading_open' || token.type === 'heading_close') {
      token.tag = 'h' + Math.min(Number(token.tag.slice(1)) + 1, 6)
    }
  }
  return markdown.renderer.render(tokens, markdown.options, env)
}

export function helpTopics(value: string) {
  const lines = value.split(/\r?\n/)
  const tokens = markdown.parse(value, {})
  const headings = tokens.flatMap((token, index) => {
    if (token.type !== 'heading_open' || token.tag !== 'h2' || !token.map) return []
    const title = tokens[index + 1].content
    const id = title.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-|-$/g, '')
    return [{ title, id, start: token.map[0] }]
  })
  return headings.map(({ id, title, start }, index) => {
    const body = lines.slice(start + 1, headings[index + 1]?.start).join('\n').trim()
    const summary = body.split(/\r?\n\s*\r?\n/, 1)[0]
    return { id, title, body, summary }
  })
}

export function helpLink(href: string) {
  return /^(?:(?:\.\/)?(?:README|hosted)\.md)?#([a-z0-9-]+)$/.exec(href)?.[1]
}

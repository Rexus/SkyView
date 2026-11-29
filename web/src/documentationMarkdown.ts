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

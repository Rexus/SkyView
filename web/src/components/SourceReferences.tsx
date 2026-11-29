import { useEffect, useMemo, useRef, useState } from 'react'
import { ChevronDown, ChevronUp, ExternalLink, X } from 'lucide-react'
import type { SourceReferencesResult, SourceSite } from '../sourceIntelligence'
import { normalizeSource } from '../sourceDiagnostics'
import { plural } from '../utils'

export interface ReferenceSelection {
  result: SourceReferencesResult
  selected: number
}

interface Props {
  selection: ReferenceSelection
  file: string
  draft: string
  peek?: boolean
  keyboard?: boolean
  onPick: (index: number, open: boolean) => void
  onClose: () => void
  read?: (file: string, signal: AbortSignal) => Promise<string>
}

export default function SourceReferences({ selection, file, draft, peek, keyboard, onPick, onClose, read }: Props) {
  const { result, selected } = selection
  const active = result.sites[selected]
  const groups = useMemo(() => {
    const files = new Map<string, { site: SourceSite; index: number }[]>()
    result.sites.forEach((site, index) => {
      if (!files.has(site.file)) files.set(site.file, [])
      files.get(site.file)!.push({ site, index })
    })
    return [...files]
  }, [result])
  const ref = useRef<HTMLElement>(null)
  const lines = useMemo(() => draft.split('\n'), [draft])
  const step = (offset: number) => {
    if (!result.sites.length) return
    const next = selected < 0 && offset < 0 ? result.sites.length - 1
      : (selected + offset + result.sites.length) % result.sites.length
    onPick(next, !peek)
  }
  useEffect(() => {
    const row = ref.current?.querySelector<HTMLButtonElement>('[aria-current="location"]')
    const group = row?.closest('details')
    if (group) group.open = true
    row?.scrollIntoView?.({ block: 'nearest' })
  }, [selection])
  useEffect(() => {
    if (!keyboard) return
    const key = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.key !== 'F4' || event.altKey || event.ctrlKey || event.metaKey ||
        document.querySelector('[aria-modal="true"]')) return
      if (!(event.target instanceof Element) || !event.target.closest('.source-layout')) return
      event.preventDefault()
      step(event.shiftKey ? -1 : 1)
    }
    window.addEventListener('keydown', key)
    return () => window.removeEventListener('keydown', key)
  })
  const title = result.symbol.qualifiedName ?? result.symbol.name
  return <section ref={ref} className={`reference-pane${peek ? ' reference-peek' : ''}`}
    aria-label={peek ? 'Peek references' : 'References'}
    onKeyDown={event => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      event.stopPropagation()
      onClose()
    }}>
    <header className="reference-heading">
      <div><strong>{peek ? 'Peek references' : 'References'}</strong><span>{plural(result.sites.length, 'result')}</span></div>
      <button className="icon-button" aria-label="Previous reference" title="Previous reference (Shift+F4)"
        disabled={!result.sites.length} onClick={() => step(-1)}><ChevronUp size={15} /></button>
      <button className="icon-button" aria-label="Next reference" title="Next reference (F4)"
        disabled={!result.sites.length} onClick={() => step(1)}><ChevronDown size={15} /></button>
      <button className="icon-button" aria-label={peek ? 'Close peek' : 'Close references'} onClick={onClose}><X size={15} /></button>
    </header>
    <div className="reference-symbol" title={title}>{title}</div>
    {result.truncated && <div className="reference-status" role="status">The index reached its size limit. More references may exist.</div>}
    {!result.sites.length ? <p className="reference-status">No references found in this project.</p> :
      <div className="reference-body">
        {peek && active && <ReferencePreview site={active} local={active.file === file ? lines : undefined}
          read={read} onOpen={() => onPick(selected, true)} />}
        <div className="reference-results">
          {groups.map(([name, items]) => <details key={name} open>
            <summary title={name}>{name}<span>{items.length}</span></summary>
            <ul>{items.map(({ site, index }) => {
              const snippet = site.file === file ? lines[site.line - 1]?.trim() : undefined
              return <li key={site.from}><button type="button" aria-current={index === selected ? 'location' : undefined}
                title={`${name}:${site.line}:${site.column}`}
                onClick={() => onPick(index, !peek)}
                onDoubleClick={peek ? () => onPick(index, true) : undefined}
                onKeyDown={peek ? event => {
                  if (event.key === 'Enter') { event.preventDefault(); onPick(index, true) }
                } : undefined}>
                <span className="reference-location">{site.line}:{site.column}</span>
                {snippet && <code>{snippet}</code>}
              </button></li>
            })}</ul>
          </details>)}
        </div>
      </div>}
  </section>
}

function ReferencePreview({ site, local, read, onOpen }: {
  site: SourceSite; local?: string[]; read: Props['read']; onOpen: () => void
}) {
  const [remote, setRemote] = useState<{ file: string; lines?: string[]; failed?: boolean }>()
  useEffect(() => {
    if (local || !read) return
    const controller = new AbortController()
    read(site.file, controller.signal).then(content => {
      if (!controller.signal.aborted) setRemote({ file: site.file, lines: normalizeSource(content).split('\n') })
    }).catch(() => {
      if (!controller.signal.aborted) setRemote({ file: site.file, failed: true })
    })
    return () => controller.abort()
  }, [site.file, local, read])
  const content = local ?? (remote?.file === site.file ? remote.lines : undefined)
  const from = Math.max(0, site.line - 4)
  return <div className="reference-preview">
    <button type="button" className="reference-open" onClick={onOpen} title="Open in Code">
      <ExternalLink size={13} /> <span>{site.file}:{site.line}</span>
    </button>
    {content ? <pre aria-label="Code preview">{content.slice(from, site.line + 3).map((text, offset) => {
      const number = offset + from + 1
      const start = Math.max(0, site.column - 1)
      const end = start + site.to - site.from
      return <span className="reference-code-line" key={number}><span aria-hidden="true">{number}</span>
        <code>{number === site.line ? <>{text.slice(0, start)}<mark>{text.slice(start, end)}</mark>{text.slice(end)}</> : text}</code>
      </span>
    })}</pre> : <p className="reference-status" role="status">
      {!read || remote?.file === site.file && remote.failed ? 'Code preview unavailable.' : 'Loading code preview…'}
    </p>}
  </div>
}

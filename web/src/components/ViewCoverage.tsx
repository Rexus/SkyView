import { useEffect, useMemo, useRef, useState } from 'react'
import { X } from 'lucide-react'
import { getViewCoverage } from '../api'
import { coverageLabels, matchingCoverageEntries, type CoverageEntry, type CoverageStatus, type ViewCoverage } from '../viewCoverage'
import ToolbarButton from './ToolbarButton'
import './viewCoverage.css'

const refreshDelay = 4_000
const pageSize = 100

type CoverageSnapshot = { context: string; report?: ViewCoverage; error?: true }

export function useViewCoverage(file: string, version: string, open: boolean) {
  const context = JSON.stringify([file, version])
  const [snapshot, setSnapshot] = useState<CoverageSnapshot>()

  useEffect(() => {
    if (!open) {
      setSnapshot(undefined)
      return
    }

    const controller = new AbortController()
    let timer: ReturnType<typeof setTimeout>
    const pause = () => { timer = setTimeout(refresh, refreshDelay) }
    async function refresh() {
      if (document.visibilityState === 'hidden') {
        pause()
        return
      }
      try {
        const report = await getViewCoverage(file, controller.signal)
        if (controller.signal.aborted) return
        setSnapshot(current => current?.context === context && current.report?.revision &&
          current.report.revision === report.revision && current.report.state === report.state &&
          current.report.reason === report.reason ? current : { context, report })
      } catch {
        if (controller.signal.aborted) return
        setSnapshot({ context, error: true })
      }
      pause()
    }

    void refresh()
    return () => { controller.abort(); clearTimeout(timer) }
  }, [open, context, file])

  return open && snapshot?.context === context ? snapshot : undefined
}

function CoverageResult({ entry, onOpen }: { entry: CoverageEntry; onOpen: (file: string, view: string) => void }) {
  return <li className="view-coverage-result" data-coverage-kind={entry.kind} data-coverage-status={entry.status}>
    <div className="view-coverage-result-heading">
      <strong>{entry.name}</strong>
      <span className="view-coverage-status">{coverageLabels[entry.status]}</span>
    </div>
    <span className="view-coverage-kind">{entry.kind === 'relationship' ? 'Relationship' : 'Element'}</span>
    {entry.views.length > 0 && <ul aria-label="Saved views">
      {entry.views.map(view => <li key={JSON.stringify([view.file, view.id, view.status])}>
        {view.status === 'represented' ? <button type="button" className="view-coverage-link"
          aria-label={`Open ${view.name} in ${view.file}`} onClick={() => onOpen(view.file, view.id)}>
          <span>{view.name}</span> <small>{view.file}</small>
        </button> : <span className="view-coverage-view-detail">
          {view.name} <small>{view.file} · {coverageLabels[view.status]}</small>
        </span>}
      </li>)}
    </ul>}
  </li>
}

export function ViewCoveragePanel({ id, snapshot, highlight, focusOnOpen, onHighlight, onOpen, onClose }: {
  id: string
  snapshot?: CoverageSnapshot
  highlight: boolean
  focusOnOpen: boolean
  onHighlight: (value: boolean) => void
  onOpen: (file: string, view: string) => void
  onClose: () => void
}) {
  const [search, setSearch] = useState('')
  const [status, setStatus] = useState<CoverageStatus | 'all'>('all')
  const [limit, setLimit] = useState(pageSize)
  const filterInput = useRef<HTMLInputElement>(null)
  useEffect(() => { if (focusOnOpen) filterInput.current?.focus() }, [focusOnOpen])
  const report = snapshot?.report
  const matching = useMemo(() => matchingCoverageEntries(report?.entries ?? [], search, status), [report, search, status])
  const message = snapshot?.error ? 'Coverage is unavailable. Checking again shortly.'
    : !report || report.state === 'pending' ? report?.reason || 'Checking coverage…'
    : report.state === 'partial' ? report.reason || 'Some model or saved-view data is unavailable.' : undefined

  return <section id={id} className="view-coverage-panel" aria-label="View coverage"
    onKeyDown={event => {
      if (event.key !== 'Escape') return
      event.preventDefault()
      event.stopPropagation()
      onClose()
    }}>
    <div className="view-coverage-heading">
      <h2>View coverage</h2>
      <ToolbarButton icon={X} label="Close view coverage" onClick={onClose} />
    </div>
    <div className="view-coverage-controls">
      <input ref={filterInput} className="input input-sm" type="search" aria-label="Filter coverage"
        placeholder="Filter coverage" value={search} onChange={event => { setSearch(event.target.value); setLimit(pageSize) }} />
      <select className="select input-sm" aria-label="Coverage status" value={status}
        onChange={event => { setStatus(event.target.value as CoverageStatus | 'all'); setLimit(pageSize) }}>
        <option value="all">All statuses</option>
        {Object.entries(coverageLabels).map(([value, label]) => <option key={value} value={value}>{label}</option>)}
      </select>
      <label className="view-coverage-highlight">
        <input type="checkbox" checked={highlight} onChange={event => onHighlight(event.target.checked)} />
        Highlight coverage gaps
      </label>
    </div>
    {message && <p className="view-coverage-message" role="status">{message}</p>}
    {report && <div className="view-coverage-results">
      {matching.length > 0 ? <ul>
        {matching.slice(0, limit).map(entry => <CoverageResult key={JSON.stringify([entry.kind, entry.key])} entry={entry} onOpen={onOpen} />)}
      </ul> : report.state === 'ready' && <p className="view-coverage-message">
        {report.entries.length ? 'No model content matches these filters.' : 'The file has no model content to check.'}
      </p>}
      {matching.length > limit && <button className="btn btn-ghost" type="button" onClick={() => setLimit(limit + pageSize)}>
        Show more ({matching.length - limit} remaining)
      </button>}
    </div>}
  </section>
}

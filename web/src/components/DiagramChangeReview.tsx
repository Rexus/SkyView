import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { GitCompareArrows, RotateCcw } from 'lucide-react'
import { compareDiagramChanges, diagramChangeMarks, diagramChangeSymbol, type DiagramChange, type DiagramDraftProjection } from '../diagramChanges'
import type { FileResponse } from '../types'
import './diagramChangeReview.css'

export function useDiagramChangeReview(file: FileResponse | null, hasDraft: boolean) {
  const [enabled, setEnabled] = useState(false)
  const [baseline, setBaseline] = useState<FileResponse>()
  const [draft, setDraft] = useState<DiagramDraftProjection>()
  useEffect(() => {
    setBaseline(current => file && current?.name === file.name ? current : file ?? undefined)
  }, [file])
  const savedChanges = useMemo(() => enabled && file && baseline ? compareDiagramChanges(baseline, file) : [],
    [baseline, enabled, file])
  const draftProjection = enabled && hasDraft && draft?.fileName === file?.name && draft?.savedRevision === file?.revision ? draft : undefined
  const draftChanges = useMemo(() => file && draftProjection?.state === 'ready' ? compareDiagramChanges(file, draftProjection.file) : [],
    [file, draftProjection])
  const marks = useMemo(() => diagramChangeMarks(savedChanges, draftChanges), [savedChanges, draftChanges])
  const toggle = useCallback(() => setEnabled(value => !value), [])
  const reset = useCallback(() => setBaseline(file ?? undefined), [file])
  return { enabled, toggle, reset, marks, savedChanges, draftChanges, draftStatus: hasDraft ? draftProjection?.state ?? 'checking' : undefined, setDraft }
}

export const DiagramChangeReviewContext = createContext<ReturnType<typeof useDiagramChangeReview> | undefined>(undefined)

export function DiagramChangeReviewButton() {
  const review = useContext(DiagramChangeReviewContext)
  if (!review) return null
  return <button type="button" className="icon-button tooltip" aria-label="Review diagram changes" data-tip="Review diagram changes"
    aria-pressed={review.enabled} onClick={review.toggle}><GitCompareArrows size={15} aria-hidden="true" /></button>
}

function ChangeList({ title, changes }: { title: string; changes: DiagramChange[] }) {
  return <details className="diagram-change-list">
    <summary>{title} ({changes.length})</summary>
    {changes.length ? <ul>{changes.map(change => <li key={`${change.kind}:${change.id}`} data-diagram-change={change.kind}>
      <span className="diagram-change-sign" aria-hidden="true">{diagramChangeSymbol(change.kind)}</span>
      <span>{change.kind[0].toUpperCase() + change.kind.slice(1)} {change.label}</span>
    </li>)}</ul> : <p>No semantic changes.</p>}
  </details>
}

export function DiagramChangeReviewPanel() {
  const review = useContext(DiagramChangeReviewContext)
  if (!review?.enabled) return null
  return <section className="diagram-change-review nodrag nopan nowheel" aria-label="Diagram change review">
    <div className="diagram-change-review-baseline">
      <ChangeList title="Saved since review baseline" changes={review.savedChanges} />
      <button type="button" className="icon-button" aria-label="Reset saved review baseline" title="Reset saved review baseline"
        onClick={review.reset}><RotateCcw size={14} aria-hidden="true" /></button>
    </div>
    {review.draftStatus === 'ready' && <ChangeList title="Unsaved Code changes" changes={review.draftChanges} />}
    {review.draftStatus === 'checking' && <p role="status">Checking unsaved Code changes…</p>}
    {review.draftStatus === 'unavailable' && <p role="status">Unsaved Code changes cannot be projected.</p>}
  </section>
}

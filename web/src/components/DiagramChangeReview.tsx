import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react'
import { AlertCircle, GitCompareArrows, RotateCcw } from 'lucide-react'
import { compareDiagramChanges, diagramChangeMarks, diagramChangeSymbol, type DiagramChange, type DiagramDraftProjection } from '../diagramChanges'
import type { FileResponse } from '../types'
import './diagramChangeReview.css'

type DraftFrame = Extract<DiagramDraftProjection, { state: 'ready' }>
type DraftState = DiagramDraftProjection['state']

function isSameBase(left: DiagramDraftProjection | undefined, right: DiagramDraftProjection | undefined) {
  return left && right && left.fileName === right.fileName && left.savedRevision === right.savedRevision
}

export function useDiagramChangeReview(file: FileResponse | null, hasDraft: boolean, view: string | null) {
  const [enabled, setEnabled] = useState(false)
  const [baseline, setBaseline] = useState<FileResponse>()
  const [draft, setDraft] = useState<{ latest: DiagramDraftProjection; frame?: DraftFrame }>()
  const [drawing, setDrawing] = useState<{ file: FileResponse; view: string | null; state: DraftState }>()
  const updateDraft = useCallback((latest?: DiagramDraftProjection) => {
    setDraft(current => latest && {
      latest,
      frame: latest.state === 'ready' ? latest : isSameBase(current?.frame, latest) ? current?.frame : undefined,
    })
  }, [])
  const updateDrawing = useCallback((file: FileResponse, state: DraftState) => {
    setDrawing(current => current?.file === file && current.view === view && current.state === state ? current : { file, view, state })
  }, [view])
  useEffect(() => {
    setBaseline(current => file && current?.name === file.name ? current : file ?? undefined)
  }, [file])
  useEffect(() => {
    if (!hasDraft) {
      setDraft(undefined)
      setDrawing(undefined)
    }
  }, [hasDraft])
  const savedChanges = useMemo(() => enabled && file && baseline ? compareDiagramChanges(baseline, file) : [],
    [baseline, enabled, file])
  const current = hasDraft && draft?.latest.fileName === file?.name && draft?.latest.savedRevision === file?.revision ? draft : undefined
  const frame = current?.frame?.file
  const candidate = current?.latest.state === 'ready' ? current.latest.file : undefined
  const projectionState = hasDraft ? current?.latest.state ?? 'checking' : undefined
  const draftStatus = projectionState === 'ready' && view !== null
    ? drawing && drawing.file === frame && drawing.view === view ? drawing.state : 'checking'
    : projectionState
  const readyDraft = draftStatus === 'ready' ? frame : undefined
  const draftChanges = useMemo(() => enabled && file && candidate
    ? compareDiagramChanges(file, candidate) : [], [candidate, enabled, file])
  const marks = useMemo(() => diagramChangeMarks(savedChanges, readyDraft ? draftChanges : []), [savedChanges, draftChanges, readyDraft])
  const toggle = useCallback(() => setEnabled(value => !value), [])
  const reset = useCallback(() => setBaseline(file ?? undefined), [file])
  return { enabled, toggle, reset, marks, savedChanges, draftChanges, draftStatus, frame, candidate, readyDraft, updateDraft, updateDrawing }
}

export const DiagramChangeReviewContext = createContext<ReturnType<typeof useDiagramChangeReview> | undefined>(undefined)

export function DiagramChangeReviewButton() {
  const review = useContext(DiagramChangeReviewContext)
  if (!review) return null
  return <button type="button" className="icon-button tooltip" aria-label="Review diagram changes" data-tip="Review diagram changes"
    aria-pressed={review.enabled} onClick={review.toggle}><GitCompareArrows size={15} aria-hidden="true" /></button>
}

export function DiagramDraftNotice() {
  const status = useContext(DiagramChangeReviewContext)?.draftStatus
  if (!status) return null
  return <p className="diagram-draft-notice nodrag nopan nowheel" data-draft-state={status} role="status">
    {status === 'unavailable'
      ? <><AlertCircle size={14} aria-hidden="true" /> Showing the last valid diagram. The current Code draft cannot be rendered.</>
      : status === 'checking' ? 'Updating diagram from Code…' : 'Save or revert Code edits to edit the diagram.'}
  </p>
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
  </section>
}

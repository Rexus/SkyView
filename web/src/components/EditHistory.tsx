import type { ReactNode } from 'react'
import { Redo2, Undo2 } from 'lucide-react'

export default function EditHistory({ label = 'Edit history', onUndo, onRedo, children }: {
  label?: string
  onUndo?: () => void
  onRedo?: () => void
  children?: ReactNode
}) {
  return <div className="view-history" role="group" aria-label={label}>
    <button type="button" className="icon-button tooltip" aria-label="Undo" data-tip="Undo" disabled={!onUndo} onClick={onUndo}>
      <Undo2 size={15} aria-hidden="true" />
    </button>
    <button type="button" className="icon-button tooltip" aria-label="Redo" data-tip="Redo" disabled={!onRedo} onClick={onRedo}>
      <Redo2 size={15} aria-hidden="true" />
    </button>
    {children}
  </div>
}

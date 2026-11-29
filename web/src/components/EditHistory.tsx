import type { ReactNode } from 'react'
import { Redo2, Undo2 } from 'lucide-react'
import ToolbarButton from './ToolbarButton'

export default function EditHistory({ label = 'Edit history', onUndo, onRedo, children }: {
  label?: string
  onUndo?: () => void
  onRedo?: () => void
  children?: ReactNode
}) {
  return <div className="view-history" role="group" aria-label={label}>
    <ToolbarButton icon={Undo2} label="Undo" disabled={!onUndo} onClick={onUndo} />
    <ToolbarButton icon={Redo2} label="Redo" disabled={!onRedo} onClick={onRedo} />
    {children}
  </div>
}

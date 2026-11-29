import { RotateCcw } from 'lucide-react'
import ToolbarButton from './ToolbarButton'

export default function RevertButton({ label = 'Revert', disabled, onClick }: {
  label?: string
  disabled?: boolean
  onClick: () => void
}) {
  return <ToolbarButton icon={RotateCcw} label={label} disabled={disabled} onClick={onClick} />
}

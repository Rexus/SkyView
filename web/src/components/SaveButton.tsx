import { Loader2, Save } from 'lucide-react'
import ToolbarButton from './ToolbarButton'

export default function SaveButton({ label = 'Save', disabled, saving, onClick }: {
  label?: string
  disabled: boolean
  saving: boolean
  onClick: () => void
}) {
  return <ToolbarButton icon={saving ? Loader2 : Save} label={label} tip={saving ? 'Saving…' : label}
    className={!disabled || saving ? 'active' : undefined} aria-busy={saving || undefined}
    disabled={disabled || saving} onClick={onClick} />
}

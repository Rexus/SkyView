import type { ReactNode } from 'react'
import { ChevronDown, Ellipsis } from 'lucide-react'
import { useDisclosureDismissal } from '../useDisclosureDismissal'

export default function ActionMenu({ label, iconOnly, className, trigger, children }: {
  label: string
  iconOnly?: boolean
  className?: string
  trigger?: ReactNode
  children: ReactNode
}) {
  const { ref, close, onKeyDown } = useDisclosureDismissal()
  return <details className={className ? `action-menu ${className}` : 'action-menu'} ref={ref} onKeyDown={onKeyDown}>
    <summary className={iconOnly ? 'icon-button' : 'btn btn-sm'} aria-label={label} title={iconOnly ? label : undefined}>
      {trigger ?? (iconOnly ? <Ellipsis size={16} /> : <>{label}<ChevronDown size={13} /></>)}
    </summary>
    <div className="action-menu-items" onClick={event => {
      if ((event.target as Element).closest('button:not(:disabled), a[href]')) close()
    }}>{children}</div>
  </details>
}

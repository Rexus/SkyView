import { useCallback, useEffect, type DragEventHandler, type ReactNode } from 'react'
import { ChevronDown, Ellipsis } from 'lucide-react'
import { useDisclosureDismissal } from '../useDisclosureDismissal'

export default function ActionMenu({ label, description, iconOnly, className, trigger, disabled, restoreFocus, floating, onDragStart, practiceTarget, children }: {
  label: string
  description?: string
  iconOnly?: boolean
  className?: string
  trigger?: ReactNode
  disabled?: boolean
  restoreFocus?: boolean
  floating?: boolean
  onDragStart?: DragEventHandler<HTMLElement>
  practiceTarget?: string
  children: ReactNode
}) {
  const { ref, close, onKeyDown } = useDisclosureDismissal()
  const position = useCallback(() => {
    const disclosure = ref.current
    if (!disclosure?.open) return
    const summary = disclosure.querySelector('summary')!
    const menu = disclosure.querySelector<HTMLDivElement>('.action-menu-items')!
    const { right, top, bottom } = summary.getBoundingClientRect()
    const { clientWidth, clientHeight } = document.documentElement
    const margin = 8, gap = 4
    const above = top - gap - margin, below = clientHeight - bottom - gap - margin
    const opensAbove = below < menu.scrollHeight && above > below
    const left = Math.max(margin, Math.min(right, clientWidth - margin) - menu.offsetWidth)
    menu.style.left = `${left}px`
    menu.style.top = opensAbove ? 'auto' : `${bottom + gap}px`
    menu.style.bottom = opensAbove ? `${clientHeight - top + gap}px` : 'auto'
    menu.style.setProperty('--action-menu-space', `${Math.max(0, opensAbove ? above : below)}px`)
  }, [ref])
  useEffect(() => {
    if (!floating) return
    window.addEventListener('resize', position)
    return () => window.removeEventListener('resize', position)
  }, [floating, position])

  return <details className={className ? `action-menu ${className}` : 'action-menu'} ref={ref} onKeyDown={onKeyDown}
    data-floating={floating || undefined} onToggle={floating ? position : undefined}>
    <summary className={iconOnly ? 'icon-button' : 'btn btn-sm'} aria-label={label}
      aria-disabled={disabled || undefined} tabIndex={disabled ? -1 : undefined}
      draggable={onDragStart ? !disabled : undefined} onDragStart={onDragStart}
      onKeyDown={event => {
        // Keep native Space activation when a diagram listens for Space to pan.
        if (event.key === ' ') event.stopPropagation()
      }}
      onClick={event => { if (disabled) event.preventDefault() }}
      aria-description={description} title={iconOnly ? description ?? label : undefined} data-practice-target={practiceTarget}>
      {trigger ?? (iconOnly ? <Ellipsis size={16} /> : <>{label}<ChevronDown size={13} /></>)}
    </summary>
    <div className="action-menu-items" onClick={event => {
      if ((event.target as Element).closest('button:not(:disabled), a[href]')) close(restoreFocus)
    }}>{children}</div>
  </details>
}

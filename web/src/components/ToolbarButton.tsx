import type { ComponentPropsWithoutRef } from 'react'
import type { LucideIcon } from 'lucide-react'

export default function ToolbarButton({ icon: Icon, label, tip = label, className, ...props }:
  Omit<ComponentPropsWithoutRef<'button'>, 'children' | 'type' | 'aria-label'> & {
    icon: LucideIcon
    label: string
    tip?: string
  }) {
  return <button {...props} type="button" className={className ? `icon-button tooltip ${className}` : 'icon-button tooltip'}
    aria-label={label} data-tip={tip}>
    <Icon size={15} aria-hidden="true" />
  </button>
}

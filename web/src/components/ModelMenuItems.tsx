import { useState, type ReactNode } from 'react'
import { ChevronRight } from 'lucide-react'
import type { MenuItem } from '../diagramAuthoring'

const practiceCommands: Record<string, string> = {
  'Add part': 'add-part',
  'Connect ports…': 'connect-ports',
  'Satisfies requirement…': 'satisfy-requirement',
  Properties: 'case-properties',
}

export default function ModelMenuItems({ items, context, onInvoke }: {
  items: MenuItem[]
  context?: boolean
  onInvoke?: (item: MenuItem) => void
}) {
  const entries: Array<MenuItem | { category: string; items: MenuItem[] }> = []
  const groups = new Map<string, MenuItem[]>()
  for (const item of items) {
    if (!item.group) {
      entries.push(item)
      continue
    }
    let group = groups.get(item.group)
    if (!group) {
      group = []
      groups.set(item.group, group)
      entries.push({ category: item.group, items: group })
    }
    group.push(item)
  }
  const command = (item: MenuItem) => <button key={item.label} type="button" title={item.description}
    role={context ? 'menuitem' : undefined} tabIndex={context ? -1 : undefined}
    aria-description={item.description} aria-keyshortcuts={item.shortcut} disabled={item.disabled}
    data-practice-target={practiceCommands[item.label]}
    onClick={() => onInvoke ? onInvoke(item) : item.run()}>
    <span>{item.label}</span>{item.shortcut && <span className="mono" aria-hidden="true">{item.shortcut}</span>}
  </button>
  return entries.map(item => 'category' in item
    ? <MenuCategory key={item.category} label={item.category} context={context}>{item.items.map(command)}</MenuCategory>
    : command(item))
}

function MenuCategory({ label, context, children }: {
  label: string
  context?: boolean
  children: ReactNode
}) {
  const [open, setOpen] = useState(false)
  return <details className="model-menu-category" onToggle={event => setOpen(event.currentTarget.open)}>
    <summary role={context ? 'menuitem' : undefined} tabIndex={context ? -1 : undefined} aria-expanded={open}
      data-practice-target={context && label === 'Relationships' ? 'relationship-menu' :
        !context && label === 'Structure' ? 'structure' : undefined}>
      <ChevronRight size={13} aria-hidden="true" />{label}
    </summary>
    <div role={context ? 'group' : undefined} aria-label={context ? label : undefined}>{children}</div>
  </details>
}

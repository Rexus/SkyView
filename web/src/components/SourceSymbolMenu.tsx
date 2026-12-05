import { useEffect, useLayoutEffect, useRef, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import type { SourceSymbolMenuTarget } from '../sourceIntelligence'
import type { MenuItem } from '../diagramAuthoring'

export default function SourceSymbolMenu({ target, onDismiss }: {
  target: SourceSymbolMenuTarget
  onDismiss: () => void
}) {
  return <ContextMenu target={target} label="Code symbol actions" onDismiss={onDismiss} restoreFocus={() => target.view.focus()} />
}

export function ContextMenu({ target, label, onDismiss, restoreFocus }: {
  target: { x: number; y: number; items: MenuItem[] }
  label: string
  onDismiss: () => void
  restoreFocus: () => void
}) {
  const ref = useRef<HTMLDivElement>(null)
  useLayoutEffect(() => {
    const menu = ref.current
    if (!menu) return
    const { width, height } = menu.getBoundingClientRect()
    menu.style.left = `${Math.max(4, Math.min(target.x, window.innerWidth - width - 4))}px`
    menu.style.top = `${Math.max(4, Math.min(target.y, window.innerHeight - height - 4))}px`
    menu.querySelector<HTMLButtonElement>('button:not(:disabled)')?.focus()
  }, [target])

  useEffect(() => {
    const outside = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) onDismiss()
    }
    document.addEventListener('pointerdown', outside, true)
    window.addEventListener('resize', onDismiss)
    window.addEventListener('scroll', onDismiss, true)
    return () => {
      document.removeEventListener('pointerdown', outside, true)
      window.removeEventListener('resize', onDismiss)
      window.removeEventListener('scroll', onDismiss, true)
    }
  }, [onDismiss])

  const close = () => {
    onDismiss()
    restoreFocus()
  }
  const keyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    if (event.key === 'Escape' || event.key === 'Tab') {
      event.preventDefault()
      event.stopPropagation()
      close()
      return
    }
    if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
    event.preventDefault()
    const items = [...event.currentTarget.querySelectorAll<HTMLButtonElement>('button:not(:disabled)')]
    const current = items.findIndex(item => item === document.activeElement)
    const step = event.key === 'ArrowUp' ? -1 : 1
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1
      : (current + step + items.length) % items.length
    items[next]?.focus()
  }

  return createPortal(<div ref={ref} className="diagram-tab-menu source-symbol-menu" role="menu"
    aria-label={label} onKeyDown={keyDown}>
    {target.items.map(item => <button type="button" role="menuitem" tabIndex={-1} key={item.label}
      aria-keyshortcuts={item.shortcut} aria-description={item.description} title={item.description}
      disabled={item.disabled} onClick={() => { close(); item.run() }}>
      <span>{item.label}</span>{item.shortcut && <span className="mono" aria-hidden="true">{item.shortcut}</span>}
    </button>)}
  </div>, document.body)
}

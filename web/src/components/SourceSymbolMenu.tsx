import { useEffect, useLayoutEffect, useRef, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import type { SourceSymbolMenuTarget } from '../sourceIntelligence'
import type { MenuItem } from '../diagramAuthoring'
import ModelMenuItems from './ModelMenuItems'

function commands(menu: HTMLDivElement) {
  return [...menu.querySelectorAll<HTMLElement>('button:not(:disabled), .model-menu-category > summary')].filter(item =>
    item.tagName === 'SUMMARY' || !item.closest('details.model-menu-category:not([open])'))
}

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
    const position = () => {
      const { width, height } = menu.getBoundingClientRect()
      menu.style.left = `${Math.max(4, Math.min(target.x, window.innerWidth - width - 4))}px`
      menu.style.top = `${Math.max(4, Math.min(target.y, window.innerHeight - height - 4))}px`
    }
    position()
    commands(menu)[0]?.focus()
    const observer = typeof ResizeObserver === 'undefined' ? undefined : new ResizeObserver(position)
    observer?.observe(menu)
    return () => observer?.disconnect()
  }, [target])

  useEffect(() => {
    const outside = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) onDismiss()
    }
    const scroll = (event: Event) => {
      if (!ref.current?.contains(event.target as Node)) onDismiss()
    }
    document.addEventListener('pointerdown', outside, true)
    window.addEventListener('resize', onDismiss)
    window.addEventListener('scroll', scroll, true)
    return () => {
      document.removeEventListener('pointerdown', outside, true)
      window.removeEventListener('resize', onDismiss)
      window.removeEventListener('scroll', scroll, true)
    }
  }, [onDismiss])

  const close = () => {
    onDismiss()
    restoreFocus()
  }
  const keyDown = (event: KeyboardEvent<HTMLDivElement>) => {
    const active = event.target as HTMLElement
    const category = active.closest<HTMLDetailsElement>('details.model-menu-category')
    if (category && event.key === 'ArrowRight' && active.tagName === 'SUMMARY') {
      event.preventDefault()
      event.stopPropagation()
      category.open = true
      category.querySelector<HTMLElement>('button:not(:disabled)')?.focus()
      return
    }
    if (category?.open && (event.key === 'ArrowLeft' || event.key === 'Escape' && active.tagName !== 'SUMMARY')) {
      event.preventDefault()
      event.stopPropagation()
      category.open = false
      category.querySelector('summary')?.focus()
      return
    }
    if (event.key === 'Escape' || event.key === 'Tab') {
      event.preventDefault()
      event.stopPropagation()
      close()
      return
    }
    if (!['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
    event.preventDefault()
    event.stopPropagation()
    const items = commands(event.currentTarget)
    const current = items.findIndex(item => item === document.activeElement)
    const step = event.key === 'ArrowUp' ? -1 : 1
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? items.length - 1
      : (current + step + items.length) % items.length
    items[next]?.focus()
  }

  return createPortal(<div ref={ref} className="diagram-tab-menu source-symbol-menu" role="menu"
    aria-label={label} onKeyDown={keyDown}>
    <ModelMenuItems items={target.items} context onInvoke={item => { close(); item.run() }} />
  </div>, document.body)
}

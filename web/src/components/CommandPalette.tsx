import { useId, useLayoutEffect, useRef, useState, type KeyboardEvent, type ReactNode, type RefObject } from 'react'
import { ArrowDown, ArrowUp, CornerDownLeft, Search } from 'lucide-react'
import { plural, score } from '../utils'

export interface PaletteCommand {
  id: string
  label: string
  hint?: string
  group: string
  icon?: ReactNode
  run: () => void
}

interface Props {
  open: boolean
  commands: PaletteCommand[]
  useMacShortcut: boolean
  onOpen: () => void
  onClose: () => void
}

export default function CommandPalette({ open, commands, useMacShortcut, onOpen, onClose }: Props) {
  const trigger = useRef<HTMLButtonElement>(null)
  const dialogId = useId()
  const [mounted, setMounted] = useState(false)

  useLayoutEffect(() => {
    if (open) setMounted(true)
  }, [open])

  return (
    <>
      <button ref={trigger} type="button" className="cmd-trigger" aria-label="Search" aria-haspopup="dialog"
        aria-expanded={open} aria-controls={open ? dialogId : undefined} aria-keyshortcuts="Control+K Meta+K"
        onClick={() => { trigger.current?.focus(); onOpen() }}>
        <Search size={15} aria-hidden="true" />
        <span className="cmd-trigger-label">Search</span>
        <kbd className="kbd" aria-hidden="true">{useMacShortcut ? '⌘ K' : 'Ctrl K'}</kbd>
      </button>
      {(open || mounted) && <SearchDialog trigger={trigger} id={dialogId} open={open} commands={commands}
        onClose={onClose} setMounted={setMounted} />}
    </>
  )
}

function SearchDialog({ trigger, id, open, commands, onClose, setMounted }: {
  trigger: RefObject<HTMLButtonElement | null>
  id: string
  open: boolean
  commands: PaletteCommand[]
  onClose: () => void
  setMounted: (mounted: boolean) => void
}) {
  const [query, setQuery] = useState('')
  const [active, setActive] = useState(0)
  const dialog = useRef<HTMLDialogElement>(null)
  const list = useRef<HTMLDivElement>(null)
  const listId = useId()
  const optionId = (index: number) => `${listId}-${index}`

  useLayoutEffect(() => {
    const anchor = trigger.current
    const panel = dialog.current
    if (!anchor || !panel) return

    const position = () => {
      const bounds = anchor.getBoundingClientRect()
      const viewport = document.documentElement.clientWidth
      const margin = 8
      const triggerRight = viewport - bounds.right
      const right = viewport <= 520 ? margin : Math.max(margin, triggerRight)
      panel.style.setProperty('--palette-top', `${bounds.top}px`)
      panel.style.setProperty('--palette-right', `${right}px`)
      panel.style.setProperty('--palette-available', `${viewport - right - margin}px`)
      panel.style.setProperty('--palette-trigger-right', `${triggerRight}px`)
      panel.style.setProperty('--palette-trigger-width', `${bounds.width}px`)
      panel.style.setProperty('--palette-input-height', `${bounds.height}px`)
    }

    position()
    panel.showModal()
    const header = new ResizeObserver(position)
    header.observe(anchor.parentElement ?? anchor)
    window.addEventListener('resize', position)
    return () => {
      header.disconnect()
      window.removeEventListener('resize', position)
      panel.close()
    }
  }, [trigger])

  useLayoutEffect(() => {
    const panel = dialog.current
    if (open || !panel?.open) return

    const finish = () => {
      panel.close()
      setMounted(false)
    }
    const animations = panel.getAnimations()
    if (animations.length === 0) {
      finish()
      return
    }
    let cancelled = false
    void Promise.allSettled(animations.map(animation => animation.finished)).then(() => {
      if (!cancelled) finish()
    })
    return () => { cancelled = true }
  }, [open, setMounted])

  const filtered = query.trim() ? commands
    .map(command => ({ command, rank: score(query, `${command.label} ${command.hint ?? ''} ${command.group}`) }))
    .filter(result => result.rank > 0)
    .sort((a, b) => b.rank - a.rank)
    .map(result => result.command) : commands
  const selected = Math.min(active, filtered.length - 1)

  const run = (command: PaletteCommand) => {
    dialog.current?.close()
    setMounted(false)
    onClose()
    command.run()
  }

  const handleKey = (event: KeyboardEvent<HTMLInputElement>) => {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Enter') {
      event.preventDefault()
      const command = filtered[selected]
      if (command) run(command)
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      event.preventDefault()
      if (!filtered.length) return
      const step = event.key === 'ArrowDown' ? 1 : -1
      const next = Math.max(0, Math.min(selected + step, filtered.length - 1))
      setActive(next)
      document.getElementById(optionId(next))?.scrollIntoView({ block: 'nearest' })
    }
  }

  return (
    <dialog ref={dialog} id={id} className="palette" data-closing={open ? undefined : ''}
      aria-modal={open || undefined} aria-label="Search" inert={!open}
      onCancel={event => { event.preventDefault(); onClose() }}
      onClick={event => { if (event.target === event.currentTarget) onClose() }}>
      <div className="palette-input">
        <Search size={15} aria-hidden="true" />
        <input autoFocus role="combobox" aria-expanded="true" aria-autocomplete="list" aria-controls={listId}
          aria-activedescendant={selected >= 0 ? optionId(selected) : undefined}
          aria-label="Search commands, elements, types" placeholder="Search commands, elements, types…"
          autoComplete="off" spellCheck={false} value={query} onKeyDown={handleKey} onChange={event => {
            setQuery(event.target.value)
            setActive(0)
            if (list.current) list.current.scrollTop = 0
          }} />
        <button type="button" className="kbd palette-dismiss" aria-label="Close search" onClick={onClose}>Esc</button>
      </div>

      <div ref={list} className="palette-list">
        <div id={listId} role="listbox" aria-label={query.trim() ? 'Search results' : 'Suggested commands'}>
          {filtered.map((command, index) => (
            <div key={command.id} role="presentation">
              {command.group !== filtered[index - 1]?.group &&
                <div className="palette-group" aria-hidden="true">{command.group}</div>}
              <div id={optionId(index)} role="option" aria-selected={index === selected} className="palette-item"
                onMouseMove={() => setActive(index)} onClick={() => run(command)}>
                {command.icon && <span className="icon" aria-hidden="true">{command.icon}</span>}
                <span className="palette-label">{command.label}</span>
                {command.hint && <span className="meta">{command.hint}</span>}
              </div>
            </div>
          ))}
        </div>
        {filtered.length === 0 && <div className="palette-empty">No matches for “{query}”.</div>}
      </div>

      <div className="palette-foot">
        <span><ArrowUp size={11} /> <ArrowDown size={11} /> Navigate</span>
        <span><CornerDownLeft size={11} /> Open</span>
        <span className="palette-count" role="status">{plural(filtered.length, 'result')}</span>
      </div>
    </dialog>
  )
}

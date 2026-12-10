import { useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type KeyboardEvent } from 'react'
import { createPortal } from 'react-dom'
import { HelpLabel } from './HelpCenter'

export type ReferenceOption = { name: string; reference: string; file?: string }
export type InlineReferenceEdit = { onCommit: (value: string) => void; onCancel: () => void }

function matchingOptions(candidates: ReferenceOption[], value: string) {
  const query = value.trim().toLowerCase()
  return candidates.map(option => {
    const name = option.name.toLowerCase(), reference = option.reference.toLowerCase()
    const rank = name === query || reference === query ? 0
      : name.startsWith(query) ? 1 : reference.startsWith(query) ? 2
        : name.includes(query) || reference.includes(query) || option.file?.toLowerCase().includes(query) ? 3 : 4
    return { option, rank }
  }).filter(result => result.rank < 4).sort((a, b) => a.rank - b.rank)
    .slice(0, 8).map(result => result.option)
}

export default function ReferenceField({ label, listLabel, placeholder, emptyMessage, value, candidates, disabled,
  onChange, onPick, onRequest, inline, helpTopic }: {
  label: string
  listLabel: string
  placeholder: string
  emptyMessage: string
  value: string
  candidates: ReferenceOption[]
  disabled?: boolean
  onChange: (value: string) => void
  onPick?: (reference: string) => void
  onRequest?: () => void
  inline?: InlineReferenceEdit
  helpTopic?: string
}) {
  const id = useId()
  const listId = id + '-references'
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState<string>()
  const [typed, setTyped] = useState(false)
  const inputRef = useRef<HTMLInputElement>(null)
  const popupRef = useRef<HTMLDivElement>(null)
  const isInline = Boolean(inline)
  const query = isInline && !typed ? '' : value
  const options = useMemo(() => matchingOptions(candidates, query), [candidates, query])
  const showPopup = open && !disabled
  const expanded = open && !disabled && options.length > 0
  const selected = options.findIndex(option => option.reference === active)
  useEffect(() => {
    if (expanded && selected >= 0) {
      document.getElementById(listId + '-' + selected)?.scrollIntoView?.({ block: 'nearest' })
    }
  }, [expanded, listId, selected])

  useLayoutEffect(() => {
    if (!isInline || !showPopup) return
    const position = () => {
      const input = inputRef.current, popup = popupRef.current
      if (!input || !popup) return
      const bounds = input.getBoundingClientRect()
      const width = Math.min(Math.max(bounds.width, 240), window.innerWidth - 16)
      const roomBelow = window.innerHeight - bounds.bottom
      const above = roomBelow < 170 && bounds.top > roomBelow
      popup.style.width = width + 'px'
      popup.style.left = Math.max(8, Math.min(bounds.left, window.innerWidth - width - 8)) + 'px'
      popup.style.top = above ? 'auto' : bounds.bottom + 4 + 'px'
      popup.style.bottom = above ? window.innerHeight - bounds.top + 4 + 'px' : 'auto'
      popup.style.maxHeight = Math.max(0, (above ? bounds.top : roomBelow) - 12) + 'px'
      const grid = input.closest('.grid-wrap')?.getBoundingClientRect()
      popup.style.visibility = grid && (bounds.bottom <= grid.top || bounds.top >= grid.bottom) ? 'hidden' : ''
    }
    position()
    window.addEventListener('resize', position)
    window.addEventListener('scroll', position, true)
    return () => {
      window.removeEventListener('resize', position)
      window.removeEventListener('scroll', position, true)
    }
  }, [isInline, showPopup])

  function show() {
    onRequest?.()
    setOpen(true)
  }

  function close() {
    setOpen(false)
    setActive(undefined)
  }

  function choose(option: ReferenceOption) {
    if (inline) inline.onCommit(option.reference)
    else onChange(option.reference)
    onPick?.(option.reference)
    close()
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Escape' && (open || inline)) {
      event.preventDefault()
      event.stopPropagation()
      if (inline) inline.onCancel()
      else close()
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (!options.length) return
      event.preventDefault()
      show()
      const last = options.length - 1
      const next = event.key === 'ArrowDown' ? Math.min(selected + 1, last)
        : selected > 0 ? selected - 1 : selected === -1 ? last : 0
      setActive(options[next].reference)
    } else if (event.key === 'Enter' && (inline || expanded && selected >= 0)) {
      event.preventDefault()
      if (expanded && selected >= 0) choose(options[selected])
      else inline?.onCommit(value)
    }
  }

  const suggestions = expanded ? <ul id={listId} role="listbox" aria-label={listLabel} className="reference-suggestions">
    {options.map((option, index) => <li key={option.reference} id={listId + '-' + index}
      role="option" aria-selected={index === selected} onMouseDown={event => event.preventDefault()}
      onClick={event => { if (inline) event.stopPropagation(); choose(option) }}
      title={option.file ? `${option.reference} — ${option.file}` : option.reference}>
      {option.name !== option.reference && <strong>{option.name}</strong>}
      <span className="mono">{option.reference}</span>
      {option.file && <small className="reference-file">{option.file}</small>}
    </li>)}
  </ul> : <span className="form-hint" role="status">{emptyMessage}</span>

  return <div className={inline ? undefined : 'field'} onBlur={() => {
    if (inline) inline.onCommit(value)
    else close()
  }}>
    {!inline && (helpTopic ? <HelpLabel label={label} htmlFor={id} topic={helpTopic} />
      : <label className="field-label" htmlFor={id}>{label}</label>)}
    <input ref={inputRef} id={id} className={inline ? 'cell-editor' : 'input mono'}
      aria-label={inline ? label : undefined} autoFocus={Boolean(inline)} role="combobox" aria-autocomplete="list"
      aria-expanded={expanded} aria-controls={expanded ? listId : undefined}
      aria-activedescendant={expanded && selected >= 0 ? listId + '-' + selected : undefined}
      autoComplete="off" spellCheck={false} placeholder={placeholder}
      disabled={disabled} value={value} onFocus={show} onClick={event => {
        if (inline) event.stopPropagation()
        show()
      }} onKeyDown={onKeyDown} onChange={event => {
        onChange(event.target.value)
        if (isInline) setTyped(true)
        setActive(undefined)
        show()
      }} />
    {showPopup && (inline ? createPortal(<div ref={popupRef} className="grid-reference-popup">{suggestions}</div>,
      document.body) : suggestions)}
  </div>
}

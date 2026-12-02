import { useEffect, useId, useMemo, useState, type KeyboardEvent } from 'react'

export type ReferenceOption = { name: string; reference: string }

function matchingOptions(candidates: ReferenceOption[], value: string) {
  const query = value.trim().toLowerCase()
  return candidates.map(option => {
    const name = option.name.toLowerCase(), reference = option.reference.toLowerCase()
    const rank = name === query || reference === query ? 0
      : name.startsWith(query) ? 1 : reference.startsWith(query) ? 2
        : name.includes(query) || reference.includes(query) ? 3 : 4
    return { option, rank }
  }).filter(result => result.rank < 4).sort((a, b) => a.rank - b.rank)
    .slice(0, 8).map(result => result.option)
}

export default function ReferenceField({ label, listLabel, placeholder, emptyMessage, value, candidates, disabled,
  onChange, onRequest }: {
  label: string
  listLabel: string
  placeholder: string
  emptyMessage: string
  value: string
  candidates: ReferenceOption[]
  disabled?: boolean
  onChange: (value: string) => void
  onRequest?: () => void
}) {
  const id = useId()
  const listId = id + '-references'
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState<string>()
  const options = useMemo(() => matchingOptions(candidates, value), [candidates, value])
  const expanded = open && !disabled && options.length > 0
  const selected = options.findIndex(option => option.reference === active)
  useEffect(() => {
    if (expanded && selected >= 0) {
      document.getElementById(listId + '-' + selected)?.scrollIntoView?.({ block: 'nearest' })
    }
  }, [expanded, listId, selected])

  function show() {
    onRequest?.()
    setOpen(true)
  }

  function close() {
    setOpen(false)
    setActive(undefined)
  }

  function choose(option: ReferenceOption) {
    onChange(option.reference)
    close()
  }

  function onKeyDown(event: KeyboardEvent<HTMLInputElement>) {
    if (event.nativeEvent.isComposing) return
    if (event.key === 'Escape' && open) {
      event.preventDefault()
      event.stopPropagation()
      close()
    } else if (event.key === 'ArrowDown' || event.key === 'ArrowUp') {
      if (!options.length) return
      event.preventDefault()
      show()
      const last = options.length - 1
      const next = event.key === 'ArrowDown' ? Math.min(selected + 1, last)
        : selected > 0 ? selected - 1 : selected === -1 ? last : 0
      setActive(options[next].reference)
    } else if (event.key === 'Enter' && expanded && selected >= 0) {
      event.preventDefault()
      choose(options[selected])
    }
  }

  return <div className="field" onBlur={close}>
    <label className="field-label" htmlFor={id}>{label}</label>
    <input id={id} className="input mono" role="combobox" aria-autocomplete="list"
      aria-expanded={expanded} aria-controls={expanded ? listId : undefined}
      aria-activedescendant={expanded && selected >= 0 ? listId + '-' + selected : undefined}
      autoComplete="off" spellCheck={false} placeholder={placeholder}
      disabled={disabled} value={value} onFocus={show} onClick={show} onKeyDown={onKeyDown} onChange={event => {
        onChange(event.target.value)
        setActive(undefined)
        show()
      }} />
    {expanded && <ul id={listId} role="listbox" aria-label={listLabel} className="reference-suggestions">
      {options.map((option, index) => <li key={option.reference} id={listId + '-' + index}
        role="option" aria-selected={index === selected} onMouseDown={event => event.preventDefault()}
        onClick={() => choose(option)} title={option.reference}>
        {option.name !== option.reference && <strong>{option.name}</strong>}
        <span className="mono">{option.reference}</span>
      </li>)}
    </ul>}
    {open && !disabled && !options.length && <span className="form-hint" role="status">{emptyMessage}</span>}
  </div>
}

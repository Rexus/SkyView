import { useEffect, useId, useMemo, useState, type KeyboardEvent } from 'react'
import { getLibraryCatalog, getLibrarySourceIndex, getSourceIndex } from '../api'
import { modelTypes, type TypeCandidate } from '../modelTypes'
import type { SourceIndex } from '../sourceIntelligence'
import type { FileResponse, SysmlElement, SysmlModel } from '../types'

export type TypeSource = Pick<FileResponse, 'name' | 'content' | 'revision'>

function matchingTypes(candidates: TypeCandidate[], value: string) {
  const query = value.trim().toLowerCase()
  return candidates.map(candidate => {
    const name = candidate.name.toLowerCase()
    const reference = candidate.reference.toLowerCase()
    const rank = name === query || reference === query ? 0
      : name.startsWith(query) ? 1 : reference.startsWith(query) ? 2
        : name.includes(query) || reference.includes(query) ? 3 : 4
    return { candidate, rank }
  }).filter(result => result.rank < 4).sort((a, b) => a.rank - b.rank)
    .slice(0, 8).map(result => result.candidate)
}

export default function TypeReferenceField({ value, onChange, disabled, source, standardsVersion, model, element }: {
  value: string
  onChange: (value: string) => void
  disabled: boolean
  source?: TypeSource
  standardsVersion?: string
  model: SysmlModel
  element: SysmlElement
}) {
  const id = useId()
  const listId = id + '-types'
  const [requested, setRequested] = useState(false)
  const [open, setOpen] = useState(false)
  const [active, setActive] = useState<string>()
  const [projectIndex, setProjectIndex] = useState<SourceIndex | null>()
  const [scalarIndex, setScalarIndex] = useState<SourceIndex | null>()
  const canLookup = Boolean(source && standardsVersion)
  const isAttribute = element.kind === 'attribute'

  useEffect(() => {
    if (!requested || !source || !standardsVersion) return
    const controller = new AbortController()
    void getSourceIndex(source.name, source.content, controller.signal).then(index => {
      if (!controller.signal.aborted) setProjectIndex(index)
    }).catch(() => { if (!controller.signal.aborted) setProjectIndex(null) })
    return () => controller.abort()
  }, [requested, source?.name, source?.content, standardsVersion])

  useEffect(() => {
    if (!requested || !isAttribute || !standardsVersion || scalarIndex !== undefined) return
    const controller = new AbortController()
    const load = async () => {
      try {
        const { files } = await getLibraryCatalog(controller.signal)
        const file = files.find(name => name.endsWith('/ScalarValues.kerml'))
        const result = file ? await getLibrarySourceIndex(file, controller.signal) : null
        if (!controller.signal.aborted) setScalarIndex(result)
      } catch {
        if (!controller.signal.aborted) setScalarIndex(null)
      }
    }
    void load()
    return () => controller.abort()
  }, [requested, isAttribute, standardsVersion, scalarIndex])

  const types = useMemo(() => modelTypes(model, element, source?.content, projectIndex ?? undefined,
    scalarIndex ?? undefined), [model, element, source?.content, projectIndex, scalarIndex])
  const options = useMemo(() => matchingTypes(types, value), [types, value])
  const expanded = open && !disabled && options.length > 0
  const selected = options.findIndex(option => option.reference === active)
  const loading = canLookup && (projectIndex === undefined || isAttribute && scalarIndex === undefined)
  useEffect(() => {
    if (expanded && selected >= 0) {
      document.getElementById(listId + '-' + selected)?.scrollIntoView?.({ block: 'nearest' })
    }
  }, [expanded, listId, selected])

  function show() {
    setRequested(true)
    setOpen(true)
  }

  function close() {
    setOpen(false)
    setActive(undefined)
  }

  function choose(option: TypeCandidate) {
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
    } else if (event.key === 'Enter' && expanded && selected !== -1) {
      event.preventDefault()
      choose(options[selected])
    }
  }

  return <div className="field" onBlur={close}>
    <label className="field-label" htmlFor={id}>Type</label>
    <input id={id} className="input mono" role="combobox" aria-autocomplete="list"
      aria-expanded={expanded} aria-controls={expanded ? listId : undefined}
      aria-activedescendant={expanded && selected >= 0 ? listId + '-' + selected : undefined}
      autoComplete="off" spellCheck={false} placeholder="Type name or qualified reference"
      disabled={disabled} value={value} onFocus={show} onKeyDown={onKeyDown} onChange={event => {
        onChange(event.target.value)
        setActive(undefined)
        show()
      }} />
    {expanded && <ul id={listId} role="listbox" aria-label="Type suggestions" className="type-suggestions">
      {options.map((option, index) => <li key={option.reference} id={listId + '-' + index}
        role="option" aria-selected={index === selected} onMouseDown={event => event.preventDefault()}
        onClick={() => choose(option)} title={option.reference}>
        <strong>{option.name}</strong><span className="mono">{option.reference}</span>
      </li>)}
    </ul>}
    {open && !disabled && !options.length && <span className="form-hint" role="status">
      {loading ? 'Looking up types…' : 'No matching types found'}
    </span>}
  </div>
}

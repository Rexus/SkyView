import { useEffect, useState } from 'react'
import { API_BASE } from '../api'
import { canPlaceElement } from '../elementDrag'
import type { FileResponse } from '../types'
import { declarationMember, type ViewMember } from '../viewSelection'
import Modal from './Modal'

export default function ViewElementPicker({ file, shown, onAdd, onClose }: {
 file: FileResponse
 shown: ReadonlySet<string>
 onAdd: (member: ViewMember) => void
 onClose: () => void
}) {
 const [parents, setParents] = useState<ViewMember[]>([])
 const [members, setMembers] = useState<ViewMember[]>()
 const [filter, setFilter] = useState('')
 const [selection, setSelection] = useState('')
 const [error, setError] = useState('')
 const parent = parents.at(-1)
 const roots = [...file.model.elements, ...(file.model.external ?? [])].filter(canPlaceElement).map(declarationMember)
 const candidates = (parent ? members ?? [] : roots).filter(member =>
  [member.name, member.kind, member.file].some(value => value?.toLowerCase().includes(filter.trim().toLowerCase())))
 const selected = candidates.find(member => member.key === selection)
 useEffect(() => {
  if (!parent) return
  const stop = new AbortController()
  const params = new URLSearchParams({ parent: parent.key })
  fetch(`${API_BASE}/files/${encodeURIComponent(file.name)}/view-members?${params}`, {
   headers: { 'If-Match': file.revision }, signal: stop.signal,
  }).then(async response => {
   const data = await response.json()
   if (!response.ok) throw new Error(data.error)
   if (!stop.signal.aborted) setMembers(data)
  }).catch(reason => {
   if (!stop.signal.aborted) setError(String(reason.message ?? reason))
  })
  return () => stop.abort()
 }, [file.name, file.revision, parent])

 const browse = (next: ViewMember[]) => {
  setMembers(undefined)
  setError('')
  setFilter('')
  setSelection('')
  setParents(next)
 }
 return <Modal title="Add existing element" subtitle={parent?.name ?? 'Project model elements'} onClose={onClose} footer={<>
  {parent && <button className="btn btn-ghost" onClick={() => browse(parents.slice(0, -1))}>Back to parent</button>}
  <button className="btn" disabled={!selected} onClick={() => selected && browse([...parents, selected])}>Browse members</button>
  <button className="btn btn-primary" disabled={!selected || shown.has(selected.id)} onClick={() => selected && onAdd(selected)}>Add to view</button>
 </>}>
  <label className="field">Filter elements
   <input value={filter} onChange={event => setFilter(event.target.value)} />
  </label>
  <label className="field">Elements
   <select aria-label="Elements" className="select" size={8} value={selection} onChange={event => setSelection(event.target.value)}>
    {candidates.map(member => <option key={member.key} value={member.key}>
     {member.name} · {member.kind}{member.file && ` · ${member.file}`}{shown.has(member.id) && ' · In view'}
    </option>)}
   </select>
  </label>
  {parent && !members && !error && <p role="status">Loading members…</p>}
  {(!parent || members) && !candidates.length && <p role="status">No matching elements.</p>}
  {error && <p role="alert">{error}</p>}
 </Modal>
}

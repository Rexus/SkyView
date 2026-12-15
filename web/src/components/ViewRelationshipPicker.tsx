import { useState } from 'react'
import type { DiagramScene } from '../diagramScene'
import type { SysmlElement, SysmlModel } from '../types'
import { relationshipMembers } from '../viewContent'
import { isDiagramRelationship, relationshipName } from '../viewSelection'
import Modal from './Modal'

export default function ViewRelationshipPicker({ model, scene, onAdd, onClose }: {
 model: SysmlModel
 scene: DiagramScene
 onAdd: (relation: SysmlElement) => void
 onClose: () => void
}) {
 const [query, setQuery] = useState('')
 const [id, setID] = useState('')
 const attached = new Map(scene.nodes.flatMap(node => node.elementId ? [[node.elementId, node] as const] : []))
 const included = new Set(scene.edges.map(edge => edge.elementId))
 const relationships = [...model.elements, ...(model.external ?? []), ...Object.values(scene.omittedContextual ?? {})]
 const options = relationships.filter(relation => isDiagramRelationship(model, relation)).map(relation => {
  const [source, target] = relationshipMembers(model, relation, attached)
  const matchingText = [relationshipName(relation), relation.qname, relation.kind, relation.file, source?.name, target?.name]
  return { relation, source, target, matchingText }
 }).filter(option => option.matchingText.some(value => value?.toLowerCase().includes(query.trim().toLowerCase())))
 const selected = options.find(option => option.relation.id === id)
 const missing = selected && [selected.source, selected.target].filter(endpoint => endpoint && !attached.has(endpoint.id))
 const canAdd = selected?.source && selected.target && !included.has(id)
 return <Modal title="Add existing relationship" onClose={onClose} footer={
  <button className="btn btn-primary" disabled={!canAdd}
   onClick={() => canAdd && onAdd(selected.relation)}>{missing?.length ? 'Add endpoints and relationship' : 'Add to view'}</button>
 }>
  <label className="field">Filter relationships
   <input value={query} onChange={event => setQuery(event.target.value)} />
  </label>
  <label className="field">Relationships
   <select aria-label="Relationships" className="select" size={8} value={id} onChange={event => setID(event.target.value)}>
    {options.map(({ relation, source, target }) => {
     const status = included.has(relation.id) ? ' · In view' : scene.omitted && Object.hasOwn(scene.omitted, relation.id) ? ' · Omitted' : ''
     return <option key={relation.id} value={relation.id}>
      {relation.declarationId ? relation.qname : relationshipName(relation) || relation.kind} · {source?.name ?? '?'} → {target?.name ?? '?'}{status}
     </option>
    })}
   </select>
  </label>
  {!options.length && <p role="status">No matching relationships.</p>}
  {selected && (!selected.source || !selected.target) && <p role="status">This relationship has missing or unsupported endpoints.</p>}
  {!!missing?.length && <p role="status">The view also needs {missing.map(endpoint => endpoint!.name).join(' and ')}.</p>}
 </Modal>
}

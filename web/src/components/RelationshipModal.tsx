import { useState, type FormEvent } from 'react'
import { Link2 } from 'lucide-react'
import type { NewRelationship } from '../api'
import { canPlaceElement } from '../elementDrag'
import {
  editablePortChoices, eligibleRelationshipEndpoints, eligibleRetargetEndpoints, interfacePortChoices,
  interfacePortsMatch, relationshipLabel, relationshipOptions,
  type RelationshipStart,
} from '../relationshipAuthoring'
import type { FileResponse, SysmlElement } from '../types'
import { byId, displayName } from '../utils'
import RelationshipFormFrame from './RelationshipFormFrame'
import ReferenceField from './ReferenceField'
import TypedFlowModal from './TypedFlowModal'
import MessageRelationshipModal from './MessageRelationshipModal'

export type RelationshipModalProps = {
  file: FileResponse
  start: RelationshipStart
  inline?: boolean
  offerViewExposure?: boolean
  onClose: () => void
  onCreate: (relationship: NewRelationship, exposeEndpoints?: boolean) => Promise<void>
}

export default function RelationshipModal(props: RelationshipModalProps) {
  if (props.start.kind === 'message') return <MessageRelationshipModal {...props} />
  return props.start.kind === 'flow' ? <TypedFlowModal {...props} /> : <ReferenceRelationshipModal {...props} />
}

function ReferenceRelationshipModal({ file, start, inline, offerViewExposure, onClose, onCreate }: RelationshipModalProps) {
  const { kind } = start
  const editing = Boolean(start.edit)
  const [source, setSource] = useState((start.portConnection ? start.source : byId(file.model, start.source)?.qname) ?? '')
  const [target, setTarget] = useState((start.portConnection ? start.target : byId(file.model, start.target)?.qname) ?? '')
  const [exposeEndpoints, setExposeEndpoints] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const owner = byId(file.model, start.owner)
  if (!owner) return null
  const choices = (role: 'source' | 'target', other?: SysmlElement) => editing
    ? eligibleRetargetEndpoints(file, owner, kind, role, other, start[role])
    : eligibleRelationshipEndpoints(file, owner, kind, role, other)
  const targetChoice = choices('target').find(element => element.qname === target)
  const sources = choices('source', targetChoice)
  const sourceChoice = sources.find(element => element.qname === source)
  const targets = choices('target', sourceChoice)
  const validTarget = targets.find(element => element.qname === target)
  const ports = kind === 'interface' ? interfacePortChoices(file, owner)
    : start.portConnection ? editablePortChoices(file, owner) : []
  const from = ports.find(endpoint => endpoint.reference === source)
  const to = ports.find(endpoint => endpoint.reference === target)
  const selected: NewRelationship | undefined = start.portConnection
    ? from && to && from !== to && (kind !== 'interface' || interfacePortsMatch(from, to))
      ? { kind, parent: owner.id, sourceId: '', targetId: '',
      from: { nodeId: from.nodeId, portId: from.portId }, to: { nodeId: to.nodeId, portId: to.portId } } : undefined
    : sourceChoice && validTarget ? { kind, parent: owner.id, sourceId: sourceChoice.id, targetId: validTarget.id } : undefined
  const changed = !editing || (start.portConnection ? source !== start.source || target !== start.target
    : selected?.sourceId !== start.source || selected?.targetId !== start.target)
  const canExpose = !!offerViewExposure && !editing && kind !== 'succession' && !!selected &&
    (start.portConnection || !!sourceChoice && !!validTarget && canPlaceElement(sourceChoice) && canPlaceElement(validTarget))
  const emptyMessage = 'No compatible declarations match this selection.'
  const sourceLabel = kind === 'satisfy' ? 'Satisfied by' : kind === 'verify' ? 'Verification case'
    : kind === 'derivation' ? 'Original requirement' : start.portConnection ? 'Source port' : 'Source'
  const targetLabel = kind === 'satisfy' || kind === 'verify' ? 'Requirement'
    : kind === 'derivation' ? 'Derived requirement' : start.portConnection ? 'Target port' : 'Target'

  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    if (busy || !selected || !changed) return
    setBusy(true)
    setError('')
    try {
      await onCreate(selected, canExpose && exposeEndpoints)
      onClose()
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason))
    } finally {
      setBusy(false)
    }
  }

  return <RelationshipFormFrame inline={inline} busy={busy} title={editing ? 'Edit relationship endpoints' : `Add ${relationshipLabel(kind).toLowerCase()}`}
    viewExposure={canExpose ? { checked: exposeEndpoints, onChange: setExposeEndpoints } : undefined}
    subtitle={editing ? displayName(start.edit) : `In ${displayName(owner)}`}
    icon={<Link2 size={18} />} onClose={onClose} footer={<>
      <button className="btn" type="button" disabled={busy} onClick={onClose}>Cancel</button>
      <button className="btn btn-primary" type="button" disabled={busy || !selected || !changed}
        onClick={() => void submit()}>{editing ? 'Apply endpoints' : 'Create relationship'}</button>
    </>}>
    <form onSubmit={event => void submit(event)}>
      <div className="modal-grid">
        <ReferenceField label={sourceLabel} listLabel={kind === 'derivation' ? 'Original requirements' : 'Source candidates'}
          value={source} onChange={setSource} placeholder="Search by name" emptyMessage={emptyMessage}
          candidates={start.portConnection ? ports.filter(endpoint => endpoint.reference !== target &&
            (!to || kind !== 'interface' || interfacePortsMatch(endpoint, to))) : relationshipOptions(sources)}
          disabled={busy || editing && kind === 'verify'} />
        <ReferenceField label={targetLabel} listLabel={kind === 'derivation' ? 'Derived requirements' : 'Target candidates'}
          value={target} onChange={setTarget} placeholder="Search by name" emptyMessage={emptyMessage}
          candidates={start.portConnection ? ports.filter(endpoint => endpoint.reference !== source &&
            (!from || kind !== 'interface' || interfacePortsMatch(from, endpoint))) : relationshipOptions(targets)} disabled={busy} />
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  </RelationshipFormFrame>
}

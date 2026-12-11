import { useState, type FormEvent } from 'react'
import { Link2 } from 'lucide-react'
import { messageEvents, messagePayloads, relationshipOptions } from '../relationshipAuthoring'
import { byId, displayName } from '../utils'
import RelationshipFormFrame from './RelationshipFormFrame'
import ReferenceField from './ReferenceField'
import type { RelationshipModalProps } from './RelationshipModal'

export default function MessageRelationshipModal({ file, start, inline, offerViewExposure, onClose, onCreate }: RelationshipModalProps) {
  const editing = Boolean(start.edit)
  const [source, setSource] = useState(byId(file.model, start.source)?.qname ?? '')
  const [target, setTarget] = useState(byId(file.model, start.target)?.qname ?? '')
  const [payload, setPayload] = useState(byId(file.model, start.edit?.typeId)?.qname ?? '')
  const [exposeEndpoints, setExposeEndpoints] = useState(false)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const owner = byId(file.model, start.owner)
  if (!owner) return null
  const choices = messageEvents(file, owner)
  const items = messagePayloads(file)
  const from = choices.find(option => option.reference === source)
  const to = choices.find(option => option.reference === target)
  const item = items.find(option => option.qname === payload)
  const changed = !editing || from?.event.id !== start.source || to?.event.id !== start.target
  const ready = !!from && !!to && !!item && from.participant.id !== to.participant.id && changed
  const canExpose = !!offerViewExposure && !editing && ready

  async function submit(event?: FormEvent) {
    event?.preventDefault()
    if (busy || !ready || !from || !to || !item || !owner) return
    setError('')
    setBusy(true)
    try {
      await onCreate({ kind: 'message', parent: owner.id, payloadId: item.id,
        sourceId: from.event.id, targetId: to.event.id, sourceNodeId: from.participant.id, targetNodeId: to.participant.id },
      canExpose && exposeEndpoints)
      onClose()
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason))
    } finally {
      setBusy(false)
    }
  }

  return <RelationshipFormFrame inline={inline} busy={busy} title={editing ? 'Edit relationship endpoints' : 'Add message'}
    viewExposure={canExpose ? { checked: exposeEndpoints, onChange: setExposeEndpoints } : undefined}
    subtitle={editing ? displayName(start.edit) : `In ${displayName(owner)}`} icon={<Link2 size={18} />}
    onClose={onClose} footer={<>
      <button className="btn" type="button" disabled={busy} onClick={onClose}>Cancel</button>
      <button className="btn btn-primary" type="button" disabled={!ready || busy}
        onClick={() => void submit()}>{editing ? 'Apply endpoints' : 'Create relationship'}</button>
    </>}>
    <form onSubmit={event => void submit(event)}>
      <ReferenceField label="Payload item definition" listLabel="Message payload choices" value={payload} onChange={setPayload}
        placeholder="Search item definitions" emptyMessage="No item definitions match." candidates={relationshipOptions(items)}
        disabled={editing || busy} />
      <div className="modal-grid">
        <ReferenceField label="Sender event" listLabel="Sender event choices" value={source} onChange={setSource}
          placeholder="Search participant events" emptyMessage="No sender events match."
          candidates={choices.filter(option => option.participant.id !== to?.participant.id)} disabled={busy} />
        <ReferenceField label="Receiver event" listLabel="Receiver event choices" value={target} onChange={setTarget}
          placeholder="Search participant events" emptyMessage="No receiver events match."
          candidates={choices.filter(option => option.participant.id !== from?.participant.id)} disabled={busy} />
      </div>
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  </RelationshipFormFrame>
}

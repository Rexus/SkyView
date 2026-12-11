import { useState, type FormEvent } from 'react'
import { MoveRight } from 'lucide-react'
import { partOwnerName } from '../partOwnership'
import type { SysmlElement } from '../types'
import Modal from './Modal'
import ReferenceField from './ReferenceField'

export default function PartOwnerDialog({ part, owners, onClose, onMove }: {
  part: SysmlElement
  owners: SysmlElement[]
  onClose: () => void
  onMove: (owner: string) => Promise<void>
}) {
  const [input, setInput] = useState('')
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const owner = owners.find(candidate => partOwnerName(candidate) === input)
  const submit = async (event?: FormEvent) => {
    event?.preventDefault()
    if (!owner || busy) return
    setBusy(true)
    setError('')
    try { await onMove(owner.id); onClose() }
    catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)) }
    finally { setBusy(false) }
  }
  return <Modal title="Move part into owner" subtitle={part.qname} icon={<MoveRight size={18} />}
    onClose={() => { if (!busy) onClose() }} footer={<>
      <button className="btn" type="button" disabled={busy} onClick={onClose}>Cancel</button>
      <button className="btn btn-primary" type="button" disabled={!owner || busy} onClick={() => void submit()}>
        {busy ? 'Checking and moving…' : 'Move part'}
      </button>
    </>}>
    <form onSubmit={event => void submit(event)}>
      <ReferenceField label="New owner" listLabel="Eligible owners" placeholder="Search parts by name"
        emptyMessage="No eligible sibling parts match." value={input} onChange={setInput}
        candidates={owners.map(candidate => ({ name: candidate.name, reference: partOwnerName(candidate) }))} disabled={busy} />
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  </Modal>
}

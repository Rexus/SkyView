import { useEffect, useState, type FormEvent } from 'react'
import { Link2 } from 'lucide-react'
import { getFlowEndpoints, type FlowEndpoint } from '../api'
import { byId, displayName } from '../utils'
import RelationshipFormFrame from './RelationshipFormFrame'
import ReferenceField from './ReferenceField'
import type { RelationshipModalProps } from './RelationshipModal'

const flowOptions = (choices: FlowEndpoint[]) => choices.map(endpoint => ({
  reference: endpoint.path,
  name: `${endpoint.path} · ${endpoint.payloadName}`,
}))

export default function TypedFlowModal({ file, start, inline, offerViewExposure, onClose, onCreate }: RelationshipModalProps) {
  const [endpoints, setEndpoints] = useState<FlowEndpoint[]>([])
  const [initialSource, setInitialSource] = useState('')
  const [initialTarget, setInitialTarget] = useState('')
  const [source, setSource] = useState('')
  const [target, setTarget] = useState('')
  const [exposeEndpoints, setExposeEndpoints] = useState(false)
  const [payload, setPayload] = useState('')
  const [loading, setLoading] = useState(true)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const editing = Boolean(start.edit)

  useEffect(() => {
    const request = new AbortController()
    getFlowEndpoints(file.name, file.revision, start.owner, start.edit?.id, request.signal).then(result => {
      if (request.signal.aborted) return
      const sourcePath = result.endpoints.find(endpoint => endpoint.id === result.sourceId)?.path ?? ''
      const targetPath = result.endpoints.find(endpoint => endpoint.id === result.targetId)?.path ?? ''
      setEndpoints(result.endpoints)
      setInitialSource(sourcePath)
      setInitialTarget(targetPath)
      setSource(sourcePath)
      setTarget(targetPath)
      setPayload(result.payloadId ?? '')
      setLoading(false)
    }).catch(reason => {
      if (request.signal.aborted) return
      setError(reason instanceof Error ? reason.message : String(reason))
      setLoading(false)
    })
    return () => request.abort()
  }, [file.name, file.revision, start.owner, start.edit?.id])

  const sourceCandidates = endpoints.filter(endpoint => endpoint.direction !== 'in' && (!payload || payload === endpoint.payloadId))
  const targetCandidates = endpoints.filter(endpoint => endpoint.direction !== 'out' && (!payload || payload === endpoint.payloadId))
  const sourceChoice = sourceCandidates.find(endpoint => endpoint.path === source)
  const targetChoice = targetCandidates.find(endpoint => endpoint.path === target)
  const compatible = (from: FlowEndpoint, to: FlowEndpoint) => from.payloadId === to.payloadId && from.nodeId !== to.nodeId
  const includesSelected = (from: FlowEndpoint, to: FlowEndpoint) =>
    editing || !start.source || from.nodeId === start.source || to.nodeId === start.source
  const validPair = (from: FlowEndpoint, to: FlowEndpoint) => compatible(from, to) && includesSelected(from, to)
  const sources = sourceCandidates.filter(endpoint => targetChoice
    ? validPair(endpoint, targetChoice)
    : targetCandidates.some(peer => validPair(endpoint, peer)))
  const targets = targetCandidates.filter(endpoint => sourceChoice
    ? validPair(sourceChoice, endpoint)
    : sourceCandidates.some(peer => validPair(peer, endpoint)))
  const changed = !editing || source !== initialSource || target !== initialTarget
  const ready = Boolean(sourceChoice && targetChoice && validPair(sourceChoice, targetChoice) && changed)
  const canExpose = !!offerViewExposure && !editing && ready

  async function submit(event?: FormEvent) {
    event?.preventDefault()
    if (busy || !ready || !sourceChoice || !targetChoice) return
    setBusy(true)
    setError('')
    try {
      await onCreate({
        kind: 'flow', parent: start.owner, payloadId: sourceChoice.payloadId,
        sourceId: sourceChoice.id, targetId: targetChoice.id,
        sourceNodeId: sourceChoice.nodeId, targetNodeId: targetChoice.nodeId,
      }, canExpose && exposeEndpoints)
      onClose()
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason))
    } finally {
      setBusy(false)
    }
  }

  return <RelationshipFormFrame inline={inline} busy={busy} title={editing ? 'Edit relationship endpoints' : 'Add typed flow'}
    viewExposure={canExpose ? { checked: exposeEndpoints, onChange: setExposeEndpoints } : undefined}
    subtitle={editing ? displayName(start.edit) : `In ${displayName(byId(file.model, start.owner))}`}
    icon={<Link2 size={18} />} onClose={onClose} footer={<>
      <button className="btn" type="button" disabled={busy} onClick={onClose}>Cancel</button>
      <button className="btn btn-primary" type="button" disabled={loading || busy || !ready}
        onClick={() => void submit()}>{editing ? 'Apply endpoints' : 'Create relationship'}</button>
    </>}>
    <form onSubmit={event => void submit(event)}>
      <div className="modal-grid">
        <ReferenceField label="Source" listLabel="Flow outputs" value={source} onChange={setSource}
          placeholder="Search output features" emptyMessage="No compatible outputs match."
          candidates={flowOptions(sources)} disabled={loading || busy} />
        <ReferenceField label="Target" listLabel="Flow inputs" value={target} onChange={setTarget}
          placeholder="Search input features" emptyMessage="No compatible inputs match."
          candidates={flowOptions(targets)} disabled={loading || busy} />
      </div>
      {loading && <p role="status">Finding typed flow endpoints…</p>}
      {!loading && !error && !sources.length && !targets.length &&
        <p>No output and input with a common item type are available in this scope.</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
    </form>
  </RelationshipFormFrame>
}

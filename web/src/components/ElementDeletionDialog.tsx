import { useEffect, useState } from 'react'
import { getElementDeletionImpact, type ElementDeletionImpact } from '../api'
import { ConfirmModal } from './modals'

export type ElementDeletionSelection = { file: string; id: string; name: string; revision: string }

export default function ElementDeletionDialog({ selection, onClose, onDelete }: {
  selection: ElementDeletionSelection
  onClose: () => void
  onDelete: () => Promise<void>
}) {
  const [impact, setImpact] = useState<ElementDeletionImpact>()
  const [error, setError] = useState('')
  const { file, id, revision, name } = selection
  useEffect(() => {
    const request = new AbortController()
    getElementDeletionImpact(file, id, revision, request.signal).then(result => {
      if (!request.signal.aborted) setImpact(result)
    }).catch(reason => {
      if (!request.signal.aborted) setError(reason instanceof Error ? reason.message : String(reason))
    })
    return () => request.abort()
  }, [file, id, revision])

  return <ConfirmModal title="Delete element" confirmLabel="Delete element"
    confirmDisabled={!impact || impact.blockers.length > 0}
    onClose={onClose} onConfirm={onDelete}
    message={<>
      <p>Delete “{name}” from {file}?</p>
      {impact && impact.ownedDeclarations > 0 && <p>
        This also deletes {impact.ownedDeclarations} owned {impact.ownedDeclarations === 1 ? 'declaration' : 'declarations'}.
      </p>}
      {!!impact?.omittedEntries && <p>
        This also clears {impact.omittedEntries} saved-view {impact.omittedEntries === 1 ? 'omission' : 'omissions'} for this relationship.
      </p>}
      {impact && impact.blockers.length > 0 && <ul aria-label="Resolve before deleting">
        {impact.blockers.map(reason => <li key={reason}>{reason}</li>)}
      </ul>}
      {!impact && !error && <p role="status">Checking references and saved views…</p>}
      {error && <p role="alert">{error}</p>}
    </>}
  />
}

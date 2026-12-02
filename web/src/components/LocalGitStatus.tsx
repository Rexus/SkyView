import { useCallback, useEffect, useState } from 'react'
import { GitBranch } from 'lucide-react'
import { PROJECT_ID } from '../api'
import { getLocalGitStatus, type LocalGitStatus as Status } from '../projects'
import { useDirectoryRefresh } from '../useDirectoryRefresh'

export default function LocalGitStatus({ visible }: { visible: boolean }) {
  const [status, setStatus] = useState<Status | null>(null)
  const [error, setError] = useState('')
  const enabled = visible && PROJECT_ID.startsWith('local-')
  const refresh = useCallback(async (signal: AbortSignal) => {
    try {
      const result = await getLocalGitStatus(PROJECT_ID, signal)
      if (signal.aborted) return
      setStatus(result.status)
      setError('')
    } catch (error) {
      if (!signal.aborted) setError(error instanceof Error ? error.message : String(error))
    }
  }, [])
  useEffect(() => {
    if (!enabled) return
    const request = new AbortController()
    void refresh(request.signal)
    return () => request.abort()
  }, [enabled, refresh])
  useDirectoryRefresh(refresh, enabled)
  if (!enabled || (!status && !error)) return null
  const changes = status ? [
    status.staged && `${status.staged} staged`, status.modified && `${status.modified} modified`,
    status.untracked && `${status.untracked} untracked`, status.conflicts && `${status.conflicts} conflicts`,
  ].filter(Boolean) : []
  return <section className="local-git-status" aria-label="Git status">
    <div className="local-git-branch" title={status?.revision}><GitBranch size={14} aria-hidden="true" />
      <strong>{status?.branch === '(detached)' ? `Detached HEAD ${status.revision?.slice(0, 7) ?? ''}` : status?.branch || 'Git'}</strong>
    </div>
    {error ? <span role="status">{error}</span> : status && <>
      <span>{changes.join(' · ') || 'Working tree clean'}</span>
      {status.upstream && <span>{status.upstream}{status.ahead !== undefined && status.behind !== undefined && ` · ${status.ahead} ahead · ${status.behind} behind`}</span>}
    </>}
  </section>
}

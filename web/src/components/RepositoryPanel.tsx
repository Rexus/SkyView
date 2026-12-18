import { useCallback, useEffect, useId, useRef, useState } from 'react'
import { ArrowDownToLine, ArrowUpFromLine, Download, GitBranch, GitCommitHorizontal, ListPlus, RefreshCw } from 'lucide-react'
import { EXAMPLE_PROJECT, PROJECT_ID } from '../api'
import { getLocalGitStatus, ProjectRequestError, repositoryDisplayOrigin, updateRepository, type RepositoryAction, type RepositoryWorkspace } from '../projects'
import { useDirectoryRefresh } from '../useDirectoryRefresh'
import ActionMenu from './ActionMenu'
import GitActionForm from './GitActionForm'
import ToolbarButton from './ToolbarButton'
import { ConfirmModal } from './modals'

const sourceNames = { local: 'Mounted folder', 'local-folder': 'Local folder', 'git-clone': 'Managed clone' }
const resultMessages: Record<RepositoryAction, string> = {
  fetch: 'Fetched remote updates.', pull: 'Finished fast-forward pull.', push: 'Pushed commits.',
  publish: 'Published branch and set its upstream.', commit: 'Committed staged changes.',
  switch: 'Switched branch.', 'stage-model': 'Staged changes in the model directory.',
}
const errorMessage = (error: unknown) => error instanceof Error ? error.message : String(error)
type GitDialog = 'switch' | 'commit' | 'pull' | 'push' | 'publish'

export default function RepositoryPanel({ visible, draftsPending, onWorktreeChange }: {
  visible: boolean
  draftsPending: boolean
  onWorktreeChange?: () => Promise<void>
}) {
  const heading = useId()
  const [workspace, setWorkspace] = useState<RepositoryWorkspace>()
  const [readError, setReadError] = useState('')
  const [reading, setReading] = useState(false)
  const [resultMessage, setResultMessage] = useState('')
  const [actionError, setActionError] = useState('')
  const [dialog, setDialog] = useState<GitDialog>()
  const [pending, setPending] = useState(false)
  const [refreshKey, setRefreshKey] = useState(0)
  const refreshRequested = useRef(false)
  const activeRead = useRef<{ controller: AbortController, signal: AbortSignal } | undefined>(undefined)
  const running = useRef(false)
  const enabled = visible && !!PROJECT_ID && !EXAMPLE_PROJECT
  const refresh = useCallback(async (signal: AbortSignal, force = false) => {
    if (running.current || (activeRead.current && !activeRead.current.signal.aborted)) return
    const controller = new AbortController()
    const request = { controller, signal: AbortSignal.any([signal, controller.signal]) }
    activeRead.current = request
    setReading(true)
    setReadError('')
    try {
      const current = await getLocalGitStatus(PROJECT_ID, request.signal, force)
      if (request.signal.aborted || activeRead.current !== request) return
      setWorkspace(current)
    } catch (error) {
      if (request.signal.aborted || activeRead.current !== request) return
      if (error instanceof ProjectRequestError && [403, 404].includes(error.status)) {
        setWorkspace(undefined)
      } else setReadError(errorMessage(error))
    } finally {
      if (activeRead.current === request) {
        activeRead.current = undefined
        setReading(false)
      }
    }
  }, [])
  const requestRefresh = () => {
    refreshRequested.current = true
    setRefreshKey(value => value + 1)
  }
  useEffect(() => {
    if (!enabled) return
    const request = new AbortController()
    const force = refreshRequested.current
    refreshRequested.current = false
    void refresh(request.signal, force)
    return () => request.abort()
  }, [enabled, refresh, refreshKey])
  useDirectoryRefresh(refresh, enabled && !pending)

  const status = workspace?.status
  const source = workspace?.currentSource
  if (!enabled || (!status && !source && !reading && !readError)) return null
  const changes = status ? [
    status.staged && `${status.staged} staged`, status.modified && `${status.modified} modified`,
    status.untracked && `${status.untracked} untracked`, status.conflicts && `${status.conflicts} conflicts`,
  ].filter(Boolean).join(' · ') : ''
  const origin = repositoryDisplayOrigin(workspace?.repository)
  const branch = status?.branch === '(detached)' ? `Detached HEAD ${status.revision?.slice(0, 7) ?? ''}` : status?.branch
  const buttonsDisabled = pending || reading || draftsPending || !!readError
  const localBranches = workspace?.branches ?? []
  const branches = localBranches.filter(name => name !== status?.branch)
  const remoteBranches = (workspace?.remoteBranches ?? []).filter(name =>
    !localBranches.includes(name) && !localBranches.includes(name.slice(name.indexOf('/') + 1)) && name !== status?.upstream)
  const canFetch = !!origin && workspace?.fetchAvailable !== false
  const canSync = canFetch && !!status?.upstream && !status.conflicts

  const execute = async (action: RepositoryAction, fields?: { branch?: string; message?: string }) => {
    if (running.current || draftsPending) throw new Error('Save or discard workbench changes before running a Git action.')
    running.current = true
    activeRead.current?.controller.abort()
    setPending(true)
    setActionError('')
    setResultMessage('')
    try {
      const updated = await updateRepository(PROJECT_ID, action, fields)
      setWorkspace(updated)
      setReadError('')
      setResultMessage(resultMessages[action])
      if (action === 'switch' || action === 'pull') await onWorktreeChange?.()
    } catch (error) {
      requestRefresh()
      throw error
    } finally {
      running.current = false
      setPending(false)
    }
  }
  const direct = (action: 'fetch' | 'stage-model') => void execute(action).catch(error => setActionError(errorMessage(error)))
  const close = () => setDialog(undefined)

  return <section className="repository-panel" aria-labelledby={heading}>
    <div className="repository-heading">
      <h3 id={heading}>Repository</h3>
      <ToolbarButton label="Refresh repository status" icon={RefreshCw} disabled={pending || reading} onClick={requestRefresh} />
      {workspace?.writable && status && <ActionMenu label="Git actions" iconOnly floating restoreFocus disabled={buttonsDisabled}>
        <button type="button" disabled={buttonsDisabled || (!branches.length && !remoteBranches.length)} onClick={() => setDialog('switch')}><GitBranch size={14} /> Switch branch…</button>
        <button type="button" disabled={buttonsDisabled || !canFetch} onClick={() => direct('fetch')}><Download size={14} /> Fetch</button>
        <button type="button" disabled={buttonsDisabled || !canSync} onClick={() => setDialog('pull')}><ArrowDownToLine size={14} /> Pull (fast-forward)…</button>
        <button type="button" disabled={buttonsDisabled || (!status.modified && !status.untracked) || !!status.conflicts} onClick={() => direct('stage-model')}><ListPlus size={14} /> Stage model files</button>
        <button type="button" disabled={buttonsDisabled || !status.staged || !!status.conflicts} onClick={() => setDialog('commit')}><GitCommitHorizontal size={14} /> Commit staged changes…</button>
        {workspace.canPublish
          ? <button type="button" disabled={buttonsDisabled || !canFetch || !!status.conflicts} onClick={() => setDialog('publish')}><ArrowUpFromLine size={14} /> Publish branch…</button>
          : <button type="button" disabled={buttonsDisabled || !canSync} onClick={() => setDialog('push')}><ArrowUpFromLine size={14} /> Push…</button>}
      </ActionMenu>}
    </div>
    {status && <>
      <div className="repository-branch" title={status.revision}><GitBranch size={14} aria-hidden="true" /><strong>{branch || 'Git'}</strong></div>
      {workspace?.statusScope === 'model'
        ? <span>Model directory{changes ? ` · ${changes}` : ' clean'}</span>
        : <span>{changes || 'Working tree clean'}</span>}
      {status.upstream && <span>{status.upstream}{status.ahead !== undefined && status.behind !== undefined && ` · ${status.ahead} ahead · ${status.behind} behind`}</span>}
    </>}
    {source && <dl className="repository-details">
      <dt>Source</dt><dd>{sourceNames[source]}</dd>
      {workspace?.location && <><dt>Working directory</dt><dd>{workspace.location}</dd></>}
      {workspace?.modelRoot && <><dt>Model directory</dt><dd>{workspace.modelRoot}</dd></>}
      {origin && <><dt>Origin</dt><dd>{origin}</dd></>}
    </dl>}
    {!readError && !!status?.ignoredModelFiles?.length && <details className="ignored-model-files">
      <summary onKeyDown={event => { if (event.key === ' ') event.stopPropagation() }}>Ignored SkyView files</summary>
      <p>Git ignores these files in the model directory.</p>
      <ul>{status.ignoredModelFiles.map(({ kind, path, count }) => <li key={kind}>
        {count} {kind === 'saved-views' ? 'saved view' : 'layout'} {count === 1 ? 'file' : 'files'}
        {count === 1 ? ' ' : ' including '}<code>{path}</code>.
      </li>)}</ul>
      <p>Review your ignore rules and commit the files you want to include in a Git Snapshot,
        or export the project as a ZIP.</p>
    </details>}
    {status && workspace?.writable && !origin && <span>Configure a Git remote in the checkout to synchronize changes.</span>}
    {status && workspace?.writable && canFetch && !status.upstream && !workspace.canPublish && <span>Set an upstream branch in the checkout to synchronize changes.</span>}
    {workspace?.writeBlocked && <p className="form-hint">{workspace.writeBlocked}</p>}
    {workspace?.writable && draftsPending && <p className="form-hint">Save or discard workbench changes before using Git actions.</p>}
    {!!status?.conflicts && <p className="form-hint">Resolve conflicts in the checkout, then refresh repository status.</p>}
    {(pending || reading || resultMessage) && <span role="status">{pending ? 'Running Git action…' : reading ? 'Reading Git status…' : resultMessage}</span>}
    {(actionError || readError) && <span className="form-error" role="alert">{actionError || readError}</span>}
    {dialog === 'switch' && <GitActionForm title="Switch branch" busy={pending} disabled={buttonsDisabled} close={close}
      branches={branches} remoteBranches={remoteBranches} onSubmit={branch => execute('switch', { branch })} />}
    {dialog === 'commit' && <GitActionForm title="Commit staged changes" busy={pending} disabled={buttonsDisabled} close={close}
      count={status?.staged} onSubmit={message => execute('commit', { message })} />}
    {dialog === 'pull' && <ConfirmModal title="Pull updates?" confirmLabel="Pull (fast-forward)" danger={false}
      confirmDisabled={buttonsDisabled} onClose={close} onConfirm={() => execute('pull')}
      message="Fetch the upstream branch and update this checkout if Git can fast-forward it. If the branches have diverged, resolve that in Git before retrying." />}
    {(dialog === 'push' || dialog === 'publish') && <ConfirmModal title={dialog === 'push' ? 'Push commits?' : 'Publish branch?'}
      confirmLabel={dialog === 'push' ? 'Push' : 'Publish branch'} danger={false} confirmDisabled={buttonsDisabled}
      message={dialog === 'push' ? `Send the commits from ${branch} to ${status?.upstream}.` : `Publish ${branch} to ${origin || 'the configured remote'} and set its upstream.`}
      onClose={close} onConfirm={() => execute(dialog)} />}
  </section>
}

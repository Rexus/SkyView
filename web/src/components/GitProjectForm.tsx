import { useId, useState, type FormEvent } from 'react'
import { HelpLabel } from './HelpCenter'

export type GitProjectFields = { name: string; repository: string; ref: string; directory: string }
type GitProjectAction = 'clone' | 'snapshot'

export default function GitProjectForm({ fields, busy, disabled, canClone, onChange, onAdd }: {
  fields: GitProjectFields
  busy: boolean
  disabled: boolean
  canClone: boolean
  onChange: (fields: GitProjectFields) => void
  onAdd: (action: GitProjectAction, fields: GitProjectFields) => void
}) {
  const repositoryId = useId()
  const refHint = useId()
  const cloneHelp = useId()
  const snapshotHelp = useId()
  const [error, setError] = useState('')
  const [pending, setPending] = useState<GitProjectAction>()
  const blocked = disabled || busy
  const edit = (name: keyof GitProjectFields, value: string) => {
    setError('')
    onChange({ ...fields, [name]: value })
  }

  const submit = (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    const action = ((event.nativeEvent as SubmitEvent).submitter as HTMLButtonElement | null)?.value
    if (blocked || (action !== 'clone' && action !== 'snapshot') || (action === 'clone' && !canClone)) return
    const name = fields.name.trim()
    const repository = fields.repository.trim()
    const ref = fields.ref.trim() || (action === 'snapshot' ? 'HEAD' : '')
    const directory = fields.directory.trim() || '.'
    const problem = gitProjectError(action, { name, repository, ref, directory })
    setError(problem ?? '')
    if (problem) return
    setPending(action)
    onAdd(action, { name, repository, ref, directory })
  }

  return <form className="project-form" onSubmit={submit}>
    <label className="field"><span className="field-label">Project name</span>
      <input className="input" value={fields.name} onChange={event => edit('name', event.target.value)}
        required maxLength={120} disabled={blocked} placeholder="My project" />
    </label>
    <div className="field">
      <HelpLabel label="Repository URL" htmlFor={repositoryId} topic="work-with-git" />
      <input className="input" id={repositoryId} value={fields.repository}
        onChange={event => edit('repository', event.target.value)} required autoComplete="off" spellCheck={false}
        disabled={blocked} placeholder="https://github.com/owner/repository" />
    </div>
    <label className="field"><span className="field-label">Branch, tag or commit (optional)</span>
      <input className="input" value={fields.ref} onChange={event => edit('ref', event.target.value)}
        disabled={blocked} autoComplete="off" spellCheck={false} aria-describedby={refHint} placeholder="Default branch" />
      <span className="form-hint" id={refHint}>{canClone ? 'Clone uses a branch name. ' : ''}
        Download snapshot accepts a branch, tag or commit.</span>
    </label>
    <label className="field"><span className="field-label">Model directory (optional)</span>
      <input className="input" value={fields.directory} onChange={event => edit('directory', event.target.value)}
        disabled={blocked} autoComplete="off" spellCheck={false} placeholder=". or models/example" />
    </label>
    {canClone ? <p className="form-hint">For private clones, configure the Git credential helper or SSH agent on the server first.</p>
      : <p className="form-hint">Cloning is unavailable in this session. You can download a snapshot from a public GitHub.com or GitLab.com repository.</p>}
    {error && <p className="form-error" role="alert">{error}</p>}
    <div className="git-project-actions">
      <div className="git-project-action">
        <button className={`btn ${canClone ? 'btn-primary' : ''}`} type={canClone ? 'submit' : 'button'} value="clone" disabled={blocked}
          aria-disabled={!canClone || undefined} aria-describedby={cloneHelp}>
          {busy && pending === 'clone' ? 'Cloning repository…' : 'Clone repository'}
        </button>
        <span className="git-project-explanation" role="tooltip" id={cloneHelp}>
          {canClone ? 'Keep a working checkout on the SkyView server. Switch branches, commit changes and sync with the remote.'
            : 'A working checkout requires a standalone SkyView session with Git.'}
        </span>
      </div>
      <div className="git-project-action">
        <button className={`btn ${canClone ? '' : 'btn-primary'}`} type="submit" value="snapshot" disabled={blocked}
          aria-describedby={snapshotHelp}>
          {busy && pending === 'snapshot' ? 'Downloading snapshot…' : 'Download snapshot'}
        </button>
        <span className="git-project-explanation" role="tooltip" id={snapshotHelp}>
          Import an independent copy pinned to a commit on public GitHub.com or GitLab.com. It has no Git synchronization.
        </span>
      </div>
    </div>
  </form>
}

function gitProjectError(action: GitProjectAction, { name, repository, ref, directory }: GitProjectFields) {
  if (!name) return 'Enter a project name.'
  if (action === 'clone' && !acceptsCloneRepository(repository)) {
    return 'Use an HTTPS or SSH repository address without a password, token, query, or fragment.'
  }
  if (action === 'snapshot' && !acceptsSnapshotRepository(repository)) {
    return 'Use a public HTTPS repository URL on GitHub.com or GitLab.com without credentials or a branch or file path.'
  }
  if (action === 'clone' && ref && !acceptsBranch(ref)) {
    return 'Enter a branch name for the working checkout, or leave it blank for the default branch.'
  }
  if (action === 'snapshot' && (new TextEncoder().encode(ref).length > 256 || /[\0\r\n]/.test(ref))) {
    return 'Enter a branch, tag or commit of no more than 256 bytes for the snapshot.'
  }
  if (directory !== '.' && (/[:\\\0]/.test(directory) || directory.split('/').some(part => !part || part === '.' || part === '..'))) {
    return 'Enter a model directory relative to the repository, or use . for the root.'
  }
}

function acceptsCloneRepository(remote: string) {
  if (/[?#%\\\s]/.test(remote)) return false
  const scp = /^(?:([\w.-]+)@)?([\w.-]+):(?!\/\/)[^\s]+$/.exec(remote)
  if (scp) return !!scp[1] || scp[2].includes('.')
  try {
    const url = new URL(remote)
    return !!url.hostname && !url.password && (remote.startsWith('ssh://') ||
      remote.startsWith('https://') && !/^https:\/\/[^/]*@/.test(remote))
  } catch { return false }
}

function acceptsSnapshotRepository(remote: string) {
  if (!remote.startsWith('https://') || /[?#\s\\]/.test(remote) || /^https:\/\/[^/]*@/.test(remote)) return false
  try {
    const url = new URL(remote)
    if (url.host === 'gitlab.com' && url.pathname.includes('/-/')) return false
    const parts = url.pathname.replace(/^\/+|\/+$/g, '').replace(/\.git$/, '').split('/')
    return (url.host === 'github.com' && parts.length === 2 || url.host === 'gitlab.com' && parts.length >= 2) &&
      parts.every(part => /^[\w.-]+$/.test(part) && part !== '.' && part !== '..')
  } catch { return false }
}

function acceptsBranch(branch: string) {
  return new TextEncoder().encode(branch).length <= 250 && !['HEAD', '@', '(detached)'].includes(branch) &&
    !branch.startsWith('-') && !branch.endsWith('.') && !branch.includes('..') && !branch.includes('@{') &&
    !/[\s\p{Cc}~^:?*[\\\]]/u.test(branch) && branch.split('/').every(part => !!part && !part.startsWith('.') && !part.endsWith('.lock'))
}

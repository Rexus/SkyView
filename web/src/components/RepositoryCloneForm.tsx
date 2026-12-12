import { useId, useState, type FormEvent } from 'react'
import { HelpLabel } from './HelpCenter'

export default function RepositoryCloneForm({ busy, disabled, onClone }: {
  busy: boolean
  disabled: boolean
  onClone: (name: string, repository: string, branch: string, modelRoot: string) => void
}) {
  const repositoryId = useId()
  const [name, setName] = useState('')
  const [repository, setRepository] = useState('')
  const [branch, setBranch] = useState('')
  const [modelRoot, setModelRoot] = useState('')
  const [error, setError] = useState('')

  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (busy || disabled) return
    const remote = repository.trim()
    if (!acceptsRepository(remote)) {
      setError('Use an HTTPS or SSH repository address without a password, token, query, or fragment.')
      return
    }
    setError('')
    onClone(name.trim(), remote, branch.trim(), modelRoot.trim() || '.')
  }

  return <form className="project-form" onSubmit={submit}>
    <label className="field"><span className="field-label">Project name</span>
      <input className="input" value={name} onChange={event => setName(event.target.value)} required maxLength={120} disabled={disabled || busy} />
    </label>
    <div className="field">
      <HelpLabel label="Repository URL" htmlFor={repositoryId} topic="work-with-git" />
      <input className="input" id={repositoryId} value={repository} onChange={event => { setRepository(event.target.value); setError('') }}
        required autoComplete="off" spellCheck={false} disabled={disabled || busy} placeholder="https://git.example.com/team/project.git" />
    </div>
    <label className="field"><span className="field-label">Branch (optional)</span>
      <input className="input" value={branch} onChange={event => setBranch(event.target.value)}
        disabled={disabled || busy} autoComplete="off" spellCheck={false} placeholder="Default branch" />
    </label>
    <label className="field"><span className="field-label">Model directory (optional)</span>
      <input className="input" value={modelRoot} onChange={event => setModelRoot(event.target.value)}
        disabled={disabled || busy} autoComplete="off" spellCheck={false} placeholder=". or models/example" />
    </label>
    <p className="form-hint">SkyView will keep a working checkout on the server. For private repositories, configure the Git credential helper or SSH agent on the server first.</p>
    {error && <p className="form-error" role="alert">{error}</p>}
    <button className="btn btn-primary" type="submit" disabled={disabled || busy || !name.trim() || !repository.trim()}>
      {busy ? 'Cloning repository…' : 'Clone repository'}
    </button>
  </form>
}

function acceptsRepository(remote: string) {
  if (/^[\w.%+-]+@[\w.-]+:[^?#\s]+$/.test(remote)) return true
  try {
    const url = new URL(remote)
    return !!url.hostname && !url.search && !url.hash && !url.password && (url.protocol === 'ssh:' || url.protocol === 'https:' && !url.username)
  } catch { return false }
}

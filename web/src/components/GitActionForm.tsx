import { useState, type FormEvent } from 'react'
import { GitFork } from 'lucide-react'
import Modal from './Modal'

export default function GitActionForm({ title, busy, disabled, close, branches, remoteBranches, count, onSubmit }: {
  title: string
  busy: boolean
  disabled: boolean
  close: () => void
  branches?: string[]
  remoteBranches?: string[]
  count?: number
  onSubmit: (value: string) => Promise<void>
}) {
  const [value, setValue] = useState('')
  const [error, setError] = useState('')
  const submittedValue = value.trim()
  const invalidMessage = !branches && (new TextEncoder().encode(submittedValue).byteLength > 4000 || submittedValue.includes('\0'))
  const submit = async (event: FormEvent) => {
    event.preventDefault()
    if (busy || disabled || !submittedValue || invalidMessage) return
    setError('')
    try { await onSubmit(submittedValue); close() }
    catch (error) { setError(error instanceof Error ? error.message : String(error)) }
  }
  return <Modal title={title} icon={<GitFork size={16} aria-hidden="true" />} onClose={() => { if (!busy) close() }}>
    <form className="project-form" onSubmit={event => void submit(event)}>
      {branches ? <label className="field"><span className="field-label">Branch</span>
        <select className="input" value={value} required disabled={busy} onChange={event => setValue(event.target.value)}>
          <option value="">Choose a branch</option>
          {branches.length > 0 && <optgroup label="Local branches">{branches.map(name => <option key={name}>{name}</option>)}</optgroup>}
          {!!remoteBranches?.length && <optgroup label="Remote branches">{remoteBranches.map(name => <option key={name}>{name}</option>)}</optgroup>}
        </select>
      </label> : <>
        <p className="form-hint">{count ?? 0} staged · This commits the files already staged in Git.</p>
        <label className="field"><span className="field-label">Commit message</span>
          <textarea className="input" value={value} rows={3} required aria-invalid={invalidMessage || undefined}
            disabled={busy} onChange={event => setValue(event.target.value)} />
        </label>
        {invalidMessage && <p className="form-error" role="alert">Use a message of at most 4,000 UTF-8 bytes with no null characters.</p>}
      </>}
      {error && <p className="form-error" role="alert">{error}</p>}
      <button className="btn btn-primary" type="submit" disabled={disabled || busy || !submittedValue || invalidMessage}>{title}</button>
    </form>
  </Modal>
}

import { useEffect, useRef, useState } from 'react'
import type { SourceRenamePreview, SourceRenameTarget } from '../sourceIntelligence'
import { plural } from '../utils'
import Modal from './Modal'

interface Props {
  target: SourceRenameTarget
  preview: (line: number, column: number, name: string, signal: AbortSignal) => Promise<SourceRenamePreview>
  apply: (token: string) => Promise<void>
  onClose: () => void
}

export default function SourceRename({ target, preview, apply, onClose }: Props) {
  const [name, setName] = useState(target.symbol.name)
  const [plan, setPlan] = useState<SourceRenamePreview>()
  const [busy, setBusy] = useState<'preview' | 'apply'>()
  const [error, setError] = useState('')
  const pending = useRef<AbortController>(undefined)
  useEffect(() => () => pending.current?.abort(), [])

  const prepare = async () => {
    if (busy || !name.trim() || name.trim() === target.symbol.name) return
    const controller = new AbortController()
    pending.current = controller
    setError('')
    setPlan(undefined)
    setBusy('preview')
    try {
      const next = await preview(target.line, target.column, name.trim(), controller.signal)
      if (!controller.signal.aborted) setPlan(next)
    } catch (failure) {
      if (!controller.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    } finally {
      if (!controller.signal.aborted) setBusy(undefined)
    }
  }
  const save = async () => {
    if (busy || !plan) return
    setError('')
    setBusy('apply')
    try {
      await apply(plan.token)
      onClose()
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure))
      setPlan(undefined)
    } finally {
      setBusy(undefined)
    }
  }

  const close = () => { if (busy !== 'apply') onClose() }
  return <Modal title="Rename symbol" subtitle={target.symbol.qualifiedName ?? target.symbol.name} wide onClose={close}
    footer={<>
      <button type="button" className="btn" onClick={close} disabled={busy === 'apply'}>Cancel</button>
      {plan ? <button type="button" className="btn btn-primary" onClick={() => void save()} disabled={!!busy}>
        {busy === 'apply' ? 'Saving…' : 'Apply and save'}
      </button> : <button type="submit" form="source-rename-form" className="btn btn-primary"
        disabled={!!busy || !name.trim() || name.trim() === target.symbol.name}>Preview changes</button>}
    </>}>
    <form id="source-rename-form" onSubmit={event => { event.preventDefault(); void prepare() }}>
      <label className="field">New name
        <input className="input mono" value={name} onFocus={event => event.currentTarget.select()} disabled={!!busy}
          onChange={event => { setName(event.target.value); setPlan(undefined); setError('') }} />
      </label>
    </form>
    {busy === 'preview' && <p role="status">Checking references and validating the renamed project…</p>}
    {error && <p className="form-error" role="alert">{error}</p>}
    {plan && <>
      <p>{plural(plan.changes.length, 'change')} in {plural(new Set(plan.changes.map(change => change.file)).size, 'file')}.</p>
      <ul className="source-reference-list">
        {plan.changes.slice(0, 120).map(change => <li key={`${change.file}:${change.from}`}>
          <span>{change.file}:{change.line}:{change.column}</span>{' '}
          <del><code>{change.before}</code></del>{' → '}<code>{change.after}</code>
        </li>)}
      </ul>
      {plan.changes.length > 120 && <p>Showing the first 120 changes.</p>}
    </>}
  </Modal>
}

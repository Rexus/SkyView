import { useEffect, useId, useRef, useState } from 'react'
import { FileOutput } from 'lucide-react'
import { getMoveFileOptions, type MoveFileDestination, type MoveFileOptions, type MoveFilePreview } from '../api'
import { moveFilePath } from '../moveFile'
import { plural } from '../utils'
import { HelpLabel } from './HelpCenter'
import Modal from './Modal'
import './MoveFileDialog.css'

type Props = {
  sourceFile: string
  elementId: string
  qualifiedName: string
  preview: (destination: MoveFileDestination, signal: AbortSignal) => Promise<MoveFilePreview>
  apply: (plan: MoveFilePreview, createsFile: boolean) => Promise<void>
  onClose: () => void
}

export default function MoveFileDialog({ sourceFile, elementId, qualifiedName, preview, apply, onClose }: Props) {
  const formId = useId()
  const [options, setOptions] = useState<MoveFileOptions>()
  const [mode, setMode] = useState<'existing' | 'new'>('existing')
  const [filter, setFilter] = useState('')
  const [file, setFile] = useState('')
  const [ownerId, setOwnerId] = useState('')
  const [folder, setFolder] = useState('.')
  const [name, setName] = useState('')
  const [packageName, setPackageName] = useState('')
  const [plan, setPlan] = useState<MoveFilePreview>()
  const [busy, setBusy] = useState<'options' | 'preview' | 'apply' | undefined>('options')
  const [error, setError] = useState('')
  const pending = useRef<AbortController>(undefined)
  const applyButton = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    const request = new AbortController()
    getMoveFileOptions(sourceFile, elementId, request.signal).then(result => {
      if (request.signal.aborted) return
      setOptions(result)
      setMode(result.files.length ? 'existing' : 'new')
      const currentFolder = sourceFile.includes('/') ? sourceFile.slice(0, sourceFile.lastIndexOf('/')) : '.'
      const preferredFolder = result.folders.find(folder => folder === result.suggestedFolder) ?? currentFolder
      setFolder(result.folders.includes(preferredFolder) ? preferredFolder : '.')
      setName(result.fileName)
      setPackageName(result.suggestedPackage ?? '')
    }).catch(failure => {
      if (!request.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    }).finally(() => { if (!request.signal.aborted) setBusy(undefined) })
    return () => { request.abort(); pending.current?.abort() }
  }, [sourceFile, elementId])

  useEffect(() => { if (plan) applyButton.current?.focus() }, [plan])

  const reset = () => { setPlan(undefined); setError('') }
  const existing = options?.files.find(item => item.file === file)
  const query = filter.trim().toLowerCase()
  const visible = options?.files.filter(item => `${item.file} ${item.owners.map(owner => owner.qualifiedName).join(' ')}`
    .toLowerCase().includes(query)) ?? []
  const visibleSelection = existing && visible.includes(existing)
  const newPath = moveFilePath(folder, name)
  const destination: MoveFileDestination | undefined = mode === 'new'
    ? newPath && options?.folders.includes(folder) ? { file: newPath, newFile: true, package: packageName.trim() } : undefined
    : visibleSelection && existing.owners.some(owner => owner.id === ownerId) ? { file, ownerId } : undefined

  const prepare = async () => {
    if (busy || !destination) return
    const request = new AbortController()
    pending.current = request
    setBusy('preview')
    reset()
    try {
      const result = await preview(destination, request.signal)
      if (!request.signal.aborted) setPlan(result)
    } catch (failure) {
      if (!request.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    } finally {
      if (!request.signal.aborted) setBusy(undefined)
    }
  }

  const save = async () => {
    if (busy || !plan) return
    setBusy('apply')
    setError('')
    try {
      await apply(plan, mode === 'new')
      onClose()
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure))
      setPlan(undefined)
    } finally { setBusy(undefined) }
  }

  const close = () => { if (busy !== 'apply') onClose() }
  return <Modal title="Move to file" subtitle={qualifiedName} icon={<FileOutput size={18} aria-hidden="true" />}
    className="move-file-dialog" onClose={close} footer={<>
      <button type="button" className="btn" onClick={close} disabled={busy === 'apply'}>Cancel</button>
      {plan ? <button ref={applyButton} type="button" className="btn btn-primary" onClick={() => void save()} disabled={!!busy}>
        {busy === 'apply' ? 'Moving…' : 'Move and save'}
      </button> : <button type="submit" form={formId} className="btn btn-primary" disabled={!!busy || !destination}>
        Preview move
      </button>}
    </>}>
      <dl className="move-file-summary"><dt>Current file</dt><dd className="mono">{sourceFile}</dd>
        {options?.sourceOwner && <><dt>Current owner</dt><dd className="mono">{options.sourceOwner}</dd></>}
      </dl>
      <p className="form-hint">The selected declaration moves with its owned contents.</p>
      {busy === 'options' && <p role="status">Finding destination files…</p>}
      {options && <form id={formId} onSubmit={event => { event.preventDefault(); void prepare() }}>
        <div className="pane-switch" role="group" aria-label="Destination mode">
          <button type="button" aria-pressed={mode === 'existing'} disabled={!!busy || !options.files.length}
            onClick={() => { setMode('existing'); reset() }}>Existing file</button>
          <button type="button" aria-pressed={mode === 'new'} disabled={!!busy}
            onClick={() => { setMode('new'); reset() }}>Create new file</button>
        </div>
        {mode === 'existing' ? <>
          <label className="field">Find a destination file
            <input type="search" className="input" value={filter} disabled={!!busy}
              onChange={event => { setFilter(event.target.value); reset() }} />
          </label>
          <label className="field">Destination file
            <select className="input mono move-file-options" size={Math.min(5, Math.max(2, visible.length))}
              value={visibleSelection ? file : ''} disabled={!!busy} onChange={event => {
                const next = event.target.value
                setFile(next)
                setOwnerId(visible.find(item => item.file === next)?.owners[0]?.id ?? '')
                reset()
              }}>
              <option value="" disabled hidden>Choose a destination file</option>
              {visible.map(item => <option key={item.file} value={item.file}>{item.file}</option>)}
            </select>
          </label>
          {!visible.length && <p className="form-hint" role="status">No destination files match.</p>}
          <div className="field">
            <HelpLabel label="Destination owner" htmlFor={formId + '-owner'} topic="move-an-element-to-another-file" />
            <select id={formId + '-owner'} className="input mono" value={ownerId}
              disabled={!!busy || !visibleSelection} onChange={event => { setOwnerId(event.target.value); reset() }}>
              {existing?.owners.map(owner => <option key={owner.id} value={owner.id}>
                {owner.qualifiedName && owner.id ? owner.qualifiedName : owner.name || 'Model root'}
              </option>)}
            </select>
          </div>
        </> : <>
          <label className="field">Destination folder
            <select className="input mono" value={folder} disabled={!!busy}
              onChange={event => { setFolder(event.target.value); reset() }}>
              {options.folders.map(item => <option key={item} value={item}>{item === '.' ? 'Project root' : item}</option>)}
            </select>
          </label>
          <div className="field">
            <HelpLabel label="New file name" htmlFor={formId + '-name'} topic="name-model-files-and-packages" />
            <input id={formId + '-name'} className="input mono" value={name} disabled={!!busy}
              spellCheck={false} onChange={event => { setName(event.target.value); reset() }} />
          </div>
          <div className="field">
            <HelpLabel label="New package name" htmlFor={formId + '-package'} topic="move-an-element-to-another-file" />
            <input id={formId + '-package'} className="input mono" value={packageName} disabled={!!busy}
              placeholder="Optional · model root" spellCheck={false} onChange={event => { setPackageName(event.target.value); reset() }} />
          </div>
          {newPath && <p className="form-hint">New file <code>{newPath}</code></p>}
        </>}
      </form>}
      {busy === 'preview' && <p role="status">Checking references and saved views with the native model…</p>}
      {error && <p className="form-error" role="alert">{error}</p>}
      {plan && <section className="move-file-plan" aria-label="Move preview">
        <h3>Move preview</h3>
        <dl className="move-file-summary">
          <dt>Destination</dt><dd className="mono">{plan.file}</dd>
          <dt>Qualified name</dt><dd className="mono">{plan.newQualifiedName}</dd>
          {plan.oldQualifiedName !== plan.newQualifiedName && <><dt>Previous name</dt><dd className="mono">{plan.oldQualifiedName}</dd></>}
        </dl>
        {plan.referenceCount !== undefined && <p>{plural(plan.referenceCount, 'reference')} to update.</p>}
        <h4>Affected files</h4>
        <ul>{plan.affectedFiles.map(path => <li key={path}><code>{path}</code></li>)}</ul>
        <h4>Saved views</h4>
        {plan.affectedViews.length ? <ul>{plan.affectedViews.map(view => <li key={view}>{view}</li>)}</ul>
          : <p className="form-hint">No saved view updates needed.</p>}
      </section>}
  </Modal>
}

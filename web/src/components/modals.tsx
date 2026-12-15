import { useEffect, useId, useMemo, useRef, useState, type FormEvent, type ReactNode } from 'react'
import {
  CheckCheck,
  CircleAlert,
  FileCode2,
  FilePlus2,
  Keyboard,
  Link2,
  Loader2,
  Plus,
  Trash2,
  Upload,
  X,
} from 'lucide-react'
import { createFile, getNewFileOptions, type NewFileOptions } from '../api'
import type {
  NewConnection,
  NewElement,
  NewSatisfy,
} from '../api'
import { practiceGoalDefinition, type PracticeAuthoring } from '../blankProjectLesson'
import { connectionEndpoints, isConnectionFeature } from '../connectionEndpoints'
import type { FileResponse, SysmlElement, SysmlModel } from '../types'
import {
  byId,
  connectionScope,
  cx,
  displayName,
  elementPaths,
  formatBytes,
  isContainer,
  plural,
  refFor,
  requirementsOf,
  safeImportName,
  shortKind,
} from '../utils'
import Modal from './Modal'
import ReferenceField from './ReferenceField'
import { HelpLabel } from './HelpCenter'

// ------------------------------------------------------------------ new file

export function NewFileModal({
  sourceFile,
  sourceElementId,
  onClose,
  onCreate,
}: {
  sourceFile?: string
  sourceElementId?: string
  onClose: () => void
  onCreate: (name: string) => Promise<void>
}) {
  const [name, setName] = useState('new-model.sysml')
  const fileNameId = useId()
  const formId = useId()
  const edited = useRef(false)
  const [suggestion, setSuggestion] = useState<NewFileOptions>()
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  useEffect(() => {
    const request = new AbortController()
    void getNewFileOptions(sourceFile, sourceElementId, request.signal).then(result => {
      if (request.signal.aborted) return
      setSuggestion(result)
      if (!edited.current && result.suggestedFile) setName(result.suggestedFile)
    }).catch(() => {
      // Filename input remains available when suggestions cannot be loaded.
    })
    return () => request.abort()
  }, [sourceFile, sourceElementId])

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    if (busy) return
    setError('')
    if (!/^[A-Za-z0-9._/-]+\.sysml$/.test(name)) {
      setError('Use a relative path with letters, digits, dots, dashes and underscores, ending in .sysml')
      return
    }
    setBusy(true)
    try {
      await onCreate(name)
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title="New model file"
      subtitle="Create a SysML v2 textual model in the selected project"
      icon={<FilePlus2 size={18} />}
      onClose={() => { if (!busy) onClose() }}
      footer={
        <>
          <button className="btn" type="button" onClick={onClose} disabled={busy}>Cancel</button>
          <button className="btn btn-primary" type="submit" form={formId} disabled={busy}>
            {busy ? <Loader2 size={13} className="spin" /> : <Plus size={13} />} Create file
          </button>
        </>
      }
    >
      <form className="field" id={formId} onSubmit={event => void submit(event)}>
        <HelpLabel label="File name" htmlFor={fileNameId} topic="name-model-files-and-packages" />
        <input id={fileNameId} className="input mono" value={name} aria-describedby={`${fileNameId}-hint`}
          onChange={event => { edited.current = true; setName(event.target.value); setError('') }}
          disabled={busy} spellCheck={false} />
        <span className="form-hint" id={`${fileNameId}-hint`}>
          {suggestion?.suggestedFile === name && suggestion.suggestedPackage
            ? <>Starter package <code>{suggestion.suggestedPackage}</code>.</>
            : 'Use a name or nested path such as models/System.sysml. A starter package is created.'}
        </span>
        {error && <p className="form-error" role="alert">{error}</p>}
      </form>
    </Modal>
  )
}

// ------------------------------------------------------------------ import

export interface ImportFile {
  name: string
  content: string
  size: number
}

export function ImportModal({
  initialFiles,
  onClose,
  onImported,
}: {
  initialFiles?: ImportFile[]
  onClose: () => void
  onImported: (name: string) => void
}) {
  const [files, setFiles] = useState<ImportFile[]>(initialFiles ?? [])
  const [dragOver, setDragOver] = useState(false)
  const [busy, setBusy] = useState(false)
  const [errors, setErrors] = useState<Array<{ name: string; message: string }>>([])
  const [message, setMessage] = useState('')
  const inputRef = useRef<HTMLInputElement>(null)

  const addFiles = async (list: FileList | File[]) => {
    const next = [...files]
    const newErrors: Array<{ name: string; message: string }> = []
    for (const file of Array.from(list)) {
      if (!/\.sysml$/i.test(file.name)) {
        newErrors.push({ name: file.name, message: 'Not a .sysml file' })
        continue
      }
      if (file.size > 16 * 1024 * 1024) {
        newErrors.push({ name: file.name, message: 'File is larger than 16 MiB' })
        continue
      }
      let name = safeImportName(file.name)
      let suffix = 2
      while (next.some((f) => f.name === name)) {
        name = safeImportName(`${file.name.replace(/\.sysml$/i, '')}-${suffix}`)
        suffix++
      }
      try {
        const content = await file.text()
        next.push({ name, content, size: file.size })
      } catch {
        newErrors.push({ name: file.name, message: 'Could not read the file' })
      }
    }
    setFiles(next)
    setErrors((current) => [...current, ...newErrors])
    setMessage('')
  }

  const runImport = async () => {
    if (files.length === 0 || busy) return
    setBusy(true)
    setErrors([])
    const imported: string[] = []
    const failed: Array<{ name: string; message: string }> = []
    for (const file of files) {
      try {
        await createFile(file.name, file.content)
        imported.push(file.name)
      } catch (err) {
        failed.push({
          name: file.name,
          message: err instanceof Error ? err.message : String(err),
        })
      }
    }
    setBusy(false)
    if (imported.length > 0) onImported(imported[0])
    if (failed.length === 0) {
      onClose()
      return
    }
    setFiles(files.filter((f) => !imported.includes(f.name)))
    setErrors(failed)
    setMessage(
      imported.length > 0
        ? `Imported ${plural(imported.length, 'file')}. ${plural(failed.length, 'file')} failed — rename and retry.`
        : 'Import failed. Fix the names or conflicts and try again.',
    )
  }

  return (
    <Modal
      title="Import SysML files"
      subtitle="Bring .sysml files from your computer into the workspace"
      icon={<Upload size={18} />}
      onClose={onClose}
      wide
      footer={
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" onClick={() => void runImport()} disabled={busy || files.length === 0}>
            {busy ? <Loader2 size={13} className="spin" /> : <Upload size={13} />}
            Import {files.length > 0 ? plural(files.length, 'file') : ''}
          </button>
        </>
      }
    >
      <div
        className={cx('dropzone', dragOver && 'active')}
        onDragOver={(e) => {
          e.preventDefault()
          setDragOver(true)
        }}
        onDragLeave={() => setDragOver(false)}
        onDrop={(e) => {
          e.preventDefault()
          setDragOver(false)
          void addFiles(e.dataTransfer.files)
        }}
        onClick={() => inputRef.current?.click()}
        role="button"
        tabIndex={0}
        onKeyDown={(e) => {
          if (e.key === 'Enter' || e.key === ' ') inputRef.current?.click()
        }}
      >
        <Upload size={24} />
        <div style={{ fontWeight: 600, fontSize: 13 }}>Drop .sysml files here</div>
        <div style={{ fontSize: 11.5, color: 'var(--text-dim)' }}>
          or click to choose from your desktop
        </div>
        <input
          ref={inputRef}
          type="file"
          accept=".sysml,text/plain"
          multiple
          hidden
          onChange={(e) => {
            if (e.target.files) void addFiles(e.target.files)
            e.target.value = ''
          }}
        />
      </div>

      {message && <div className="form-hint">{message}</div>}

      {files.length > 0 && (
        <div className="import-list">
          {files.map((file, index) => (
            <div className="import-row" key={`${file.name}-${index}`}>
              <FileCode2 size={14} style={{ color: 'var(--accent)', flex: '0 0 auto' }} />
              <input
                className="input input-sm mono"
                value={file.name}
                onChange={(e) => {
                  const name = e.target.value
                  setFiles((current) =>
                    current.map((f, i) => (i === index ? { ...f, name } : f)),
                  )
                }}
                spellCheck={false}
                aria-label="Import file name"
              />
              <span style={{ fontSize: 10.5, color: 'var(--text-dim)', flex: '0 0 auto' }}>
                {formatBytes(file.size)}
              </span>
              <button
                className="icon-button"
                style={{ width: 24, height: 24 }}
                onClick={(e) => {
                  e.stopPropagation()
                  setFiles((current) => current.filter((_, i) => i !== index))
                }}
                aria-label="Remove file"
              >
                <X size={12} />
              </button>
            </div>
          ))}
        </div>
      )}

      {errors.length > 0 && (
        <div style={{ display: 'flex', flexDirection: 'column', gap: 5 }}>
          {errors.map((err, i) => (
            <div key={i} className="form-error">
              <span className="mono">{err.name}</span>: {err.message}
            </div>
          ))}
        </div>
      )}

      <span className="form-hint">
        Names are sanitized to SysML workspace rules (letters, digits, dots, dashes and underscores).
        If a name already exists, rename the imported file or remove it.
      </span>
    </Modal>
  )
}

// ------------------------------------------------------------------ add element

const elementKinds = [
  'package', 'part', 'port', 'attribute', 'requirement', 'action', 'state',
  'item', 'enum', 'constraint', 'calc', 'use case', 'analysis', 'verification', 'occurrence',
]

export function AddElementModal({
  model,
  defaultParent,
  defaultKind,
  defaultIsDef,
  practice,
  onClose,
  onCreate,
}: {
  model: SysmlModel
  defaultParent?: string
  defaultKind?: string
  defaultIsDef?: boolean
  practice?: PracticeAuthoring
  onClose: () => void
  onCreate: (element: NewElement) => Promise<unknown>
}) {
  const fieldId = useId()
  const containers = model.elements.filter(el => isContainer(el) || el.kind === 'part').sort((a, b) => a.qname.localeCompare(b.qname))
  const fallback = containers.find((e) => e.kind === 'root') ?? containers[0]
  const initialParent = defaultParent && containers.some((e) => e.id === defaultParent)
    ? defaultParent
    : fallback?.id ?? ''
  const [parent, setParent] = useState(initialParent)
  const [kind, setKind] = useState(defaultKind ?? 'part')
  const [isDef, setIsDef] = useState(defaultIsDef ?? false)
  const [withDefinition, setWithDefinition] = useState(false)
  const [name, setName] = useState('')
  const [type, setType] = useState('')
  const [doc, setDoc] = useState('')
  const [value, setValue] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const parentEl = byId(model, parent)
  const definitionOnly = kind === 'package' || kind === 'enum'
  const definition = definitionOnly || isDef
  const pair = kind === 'part' && !definition && withDefinition
  const showValue = kind === 'attribute' && !definition
  const goal = practice?.goal
  const requirement = goal?.kind === 'requirement'
  const expectedDefinition = !!goal && practiceGoalDefinition(goal)
  const expectedType = goal?.type?.split('::').at(-1)
  let practiceTarget: 'parent' | 'kind' | 'declaration' | 'name' | 'type' | 'doc' | 'create' | undefined
  if (practice && goal) {
    if (parent !== practice.owner) practiceTarget = 'parent'
    else if (kind !== goal.kind) practiceTarget = 'kind'
    else if (definition !== expectedDefinition || pair) practiceTarget = 'declaration'
    else if (name.trim() !== goal.name) practiceTarget = 'name'
    else if (goal.type !== undefined && type.trim() !== expectedType && type.trim() !== goal.type) practiceTarget = 'type'
    else if (goal.doc !== undefined && doc.trim() !== goal.doc) practiceTarget = 'doc'
    else practiceTarget = 'create'
  }
  const practiceField = (field: string) => goal && `${goal.kind}-${field}`
  const createBlocked = busy || (!!goal && goal.kind !== 'part' && practiceTarget !== 'create')

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    if (name.trim() && !/^[A-Za-z_][A-Za-z0-9_]*$/.test(name.trim())) {
      setError('Name must be a valid SysML identifier (letters, digits, underscore).')
      return
    }
    setBusy(true)
    try {
      await onCreate({
        parent,
        kind,
        isDef: definition,
        withDefinition: pair,
        name: name.trim(),
        type: definition || pair ? '' : type,
        doc,
        value: showValue ? value : '',
      })
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Add element"
      subtitle={parentEl ? `Inside ${parentEl.qname || 'root'}` : undefined}
      icon={<Plus size={18} />}
      onClose={onClose}
      wide
      footer={
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" onClick={(e) => void submit(e as unknown as FormEvent)} disabled={createBlocked}
            data-practice-target={goal && `create-${goal.kind}`} data-practice-active={practiceTarget === 'create' && !busy || undefined}>
            {busy ? <Loader2 size={13} className="spin" /> : <Plus size={13} />} Create element
          </button>
        </>
      }
    >
      {practiceTarget && goal && <p className="practice-dialog-hint" role="status">
        {practiceTarget === 'parent' && <>Choose <strong>{goal.owner ?? 'System'}</strong> in <strong>Parent container</strong> at the top left.</>}
        {practiceTarget === 'kind' && <>Choose <strong>{goal.kind === 'verification' ? 'Verification case' : goal.kind}</strong> in <strong>Kind</strong> at the top right.</>}
        {practiceTarget === 'declaration' && <>Choose <strong>{expectedDefinition ? 'Definition' : 'Usage'}</strong> under <strong>Declaration</strong>.</>}
        {practiceTarget === 'name' && <>Click <strong>Name</strong> below and type <strong>{goal.name}</strong>.
          {!requirement && !expectedType && <> Leave <strong>Type</strong> empty.</>}</>}
        {practiceTarget === 'type' && <>In <strong>Type</strong>, enter <strong>{expectedType}</strong>.</>}
        {practiceTarget === 'doc' && <>Copy this sentence into <strong>Documentation</strong> below. <q>{goal.doc}</q></>}
        {practiceTarget === 'create' && <>Click <strong>Create element</strong> at the bottom right to save your {goal.kind}.</>}
      </p>}
      <div className="modal-grid">
        <div className="field">
          <HelpLabel label="Parent container" htmlFor={fieldId + '-parent'} topic="name-model-files-and-packages" />
          <select id={fieldId + '-parent'} className="select" value={parent} onChange={(e) => setParent(e.target.value)}
            data-practice-target={practiceField('parent')} data-practice-active={practiceTarget === 'parent' || undefined}>
            {containers.map((c) => (
              <option key={c.id} value={c.id}>
                {c.kind === 'root' ? 'root (top level)' : c.qname}
              </option>
            ))}
          </select>
        </div>
        <div className="field">
          <label className="field-label" htmlFor={fieldId + '-kind'}>Kind</label>
          <select
            id={fieldId + '-kind'}
            className="select"
            value={kind}
            data-practice-target={practiceField('kind')} data-practice-active={practiceTarget === 'kind' || undefined}
            onChange={(e) => {
              setKind(e.target.value)
              setWithDefinition(false)
            }}
          >
            {elementKinds.map((k) => (
              <option key={k} value={k}>{k}</option>
            ))}
          </select>
        </div>
      </div>

      <div className="modal-grid">
        <div className="field">
          <HelpLabel label="Name" htmlFor={fieldId + '-name'} topic="name-model-files-and-packages" />
          <input id={fieldId + '-name'} className="input mono" value={name} onChange={(e) => setName(e.target.value)}
            data-practice-target={practiceField('name')} data-practice-active={practiceTarget === 'name' || undefined}
            placeholder="Automatic if blank" spellCheck={false} autoFocus />
        </div>
        <div className="field">
          <HelpLabel label="Type" htmlFor={fieldId + '-type'} topic="choose-a-sysml-type" />
          <input id={fieldId + '-type'} className="input mono" value={definition || pair ? '' : type} onChange={(e) => setType(e.target.value)}
            data-practice-target={practiceField('type')} data-practice-active={practiceTarget === 'type' || undefined}
            placeholder="Optional existing type" spellCheck={false} disabled={definition || pair} />
        </div>
      </div>

      <div className="modal-grid">
        <div className="field">
          <HelpLabel label="Declaration" htmlFor={fieldId + '-declaration'} topic="create-elements-and-connections" />
          <select id={fieldId + '-declaration'} className="select" value={definition ? 'definition' : pair ? 'pair' : 'usage'}
            data-practice-target={practiceField('declaration')} data-practice-active={practiceTarget === 'declaration' || undefined}
            onChange={event => {
              setIsDef(event.target.value === 'definition')
              setWithDefinition(event.target.value === 'pair')
            }} disabled={definitionOnly}>
            {!definitionOnly && <option value="usage">Usage</option>}
            <option value="definition">{kind === 'package' ? 'Package' : 'Definition'}</option>
            {kind === 'part' && <option value="pair">Part and new definition</option>}
          </select>
        </div>
        {showValue && (
          <label className="field">
            <span className="field-label">Value</span>
            <input className="input mono" value={value} onChange={(e) => setValue(e.target.value)} placeholder='"text" or 42' spellCheck={false} />
          </label>
        )}
      </div>

      <div className="field">
        <label className="field-label" htmlFor={fieldId + '-doc'}>Documentation</label>
        <textarea id={fieldId + '-doc'} className="textarea" value={doc} onChange={(e) => setDoc(e.target.value)} rows={4}
          data-practice-target={practiceField('doc')} data-practice-active={practiceTarget === 'doc' || undefined}
          placeholder="What is this element and why does it exist?" />
      </div>

      {error && <div className="form-error">{error}</div>}
    </Modal>
  )
}

// ------------------------------------------------------------------ add connection

export function AddConnectionModal({
  file,
  defaultParent,
  defaultSourcePart,
  onClose,
  onCreate,
}: {
  file: FileResponse
  defaultParent?: string
  defaultSourcePart?: string
  onClose: () => void
  onCreate: (connection: NewConnection) => Promise<void>
}) {
  const containerId = useId()
  const { model } = file
  const containers = model.elements.filter(isContainer).sort((a, b) => a.qname.localeCompare(b.qname))
  const [parent, setParent] = useState(() => {
    const preferred = defaultParent ?? connectionScope(model)?.id
    if (containers.some(element => element.id === preferred) && preferred) return preferred
    const featuresByOwner = new Map<string, number>()
    for (const element of model.elements) {
      if (isConnectionFeature(element)) {
        featuresByOwner.set(element.parentId, (featuresByOwner.get(element.parentId) ?? 0) + 1)
      }
    }
    return containers.find(element => (featuresByOwner.get(element.id) ?? 0) >= 2)?.id ?? model.rootId
  })
  const [name, setName] = useState('')
  const [source, setSource] = useState(() => {
    const owner = byId(model, parent)
    if (!owner || !defaultSourcePart) return ''
    return connectionEndpoints(file, owner).find(endpoint => endpoint.partId === defaultSourcePart)?.reference ?? ''
  })
  const [target, setTarget] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const parentEl = byId(model, parent)
  const suggestions = useMemo(() => parentEl ? connectionEndpoints(file, parentEl) : [], [file, parentEl])
  const emptyMessage = suggestions.length ? 'No matching features' : 'No features available in this container'

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    if (!source.trim() || !target.trim()) {
      setError('Both endpoints are required.')
      return
    }
    setBusy(true)
    try {
      await onCreate({ parent, name, source, target })
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Add connection"
      subtitle="Connect two features in the selected container"
      icon={<Link2 size={18} />}
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" onClick={(e) => void submit(e as unknown as FormEvent)} disabled={busy}>
            {busy ? <Loader2 size={13} className="spin" /> : <Link2 size={13} />} Create connection
          </button>
        </>
      }
    >
      <div className="field">
        <HelpLabel label="Container" htmlFor={containerId} topic="choose-connection-endpoints" />
        <select id={containerId} className="select" value={parent} onChange={(e) => { setParent(e.target.value); setSource(''); setTarget('') }}>
          {containers.map((c) => (
            <option key={c.id} value={c.id}>{c.kind === 'root' ? 'root (top level)' : c.qname}</option>
          ))}
        </select>
      </div>

      <label className="field">
        <span className="field-label">Name (optional)</span>
        <input className="input mono" value={name} onChange={(e) => setName(e.target.value)} placeholder="auto-generated if empty" spellCheck={false} />
      </label>

      <div className="modal-grid">
        <ReferenceField label="Source feature" listLabel="Source feature suggestions" value={source} onChange={setSource}
          placeholder="Search or enter a feature path" emptyMessage={emptyMessage} candidates={suggestions} disabled={busy} helpTopic="choose-connection-endpoints" />
        <ReferenceField label="Target feature" listLabel="Target feature suggestions" value={target} onChange={setTarget}
          placeholder="Search or enter a feature path" emptyMessage={emptyMessage} candidates={suggestions} disabled={busy} helpTopic="choose-connection-endpoints" />
      </div>
      <span className="form-hint">
        Ports are shown as <span className="mono">part.port</span>. The source and target must resolve inside the container.
      </span>

      {error && <div className="form-error">{error}</div>}
    </Modal>
  )
}

// ------------------------------------------------------------------ add satisfy

export function AddSatisfyModal({
  model,
  defaultRequirement,
  defaultParent,
  onClose,
  onCreate,
}: {
  model: SysmlModel
  defaultRequirement?: string
  defaultParent?: string
  onClose: () => void
  onCreate: (link: NewSatisfy) => Promise<void>
}) {
  const reqs = requirementsOf(model).sort((a, b) => a.qname.localeCompare(b.qname))
  const containers = model.elements.filter(isContainer).sort((a, b) => a.qname.localeCompare(b.qname))
  const reqContext =
    model.elements.find((e) => e.kind !== 'root' && /requirements?context/i.test(e.name)) ??
    containers.find((e) => e.kind === 'root') ??
    containers[0]
  const initialParent = defaultParent && containers.some((e) => e.id === defaultParent)
    ? defaultParent
    : reqContext?.id ?? ''
  const [requirement, setRequirement] = useState(defaultRequirement ?? reqs[0]?.id ?? '')
  const [parent, setParent] = useState(initialParent)
  const [satisfier, setSatisfier] = useState('')
  const [error, setError] = useState('')
  const [busy, setBusy] = useState(false)

  const parentEl = byId(model, parent)
  const reqEl = byId(model, requirement)
  const suggestions = elementPaths(model)

  const submit = async (e: FormEvent) => {
    e.preventDefault()
    setError('')
    if (!parentEl || !reqEl || !satisfier.trim()) {
      setError('Choose a requirement, a container and a satisfier.')
      return
    }
    setBusy(true)
    try {
      await onCreate({
        parent,
        requirement: refFor(parentEl, reqEl),
        satisfier: satisfier.trim(),
      })
      onClose()
    } catch (err) {
      setError(err instanceof Error ? err.message : String(err))
    } finally {
      setBusy(false)
    }
  }

  return (
    <Modal
      title="Add satisfaction link"
      subtitle="Trace a requirement to the element that fulfils it"
      icon={<CheckCheck size={18} />}
      onClose={onClose}
      footer={
        <>
          <button className="btn" onClick={onClose}>Cancel</button>
          <button className="btn btn-primary" onClick={(e) => void submit(e as unknown as FormEvent)} disabled={busy}>
            {busy ? <Loader2 size={13} className="spin" /> : <CheckCheck size={13} />} Add link
          </button>
        </>
      }
    >
      <label className="field">
        <span className="field-label">Requirement</span>
        <select className="select" value={requirement} onChange={(e) => setRequirement(e.target.value)}>
          {reqs.map((r) => (
            <option key={r.id} value={r.id}>
              {r.qname} {r.isDef ? '(definition)' : ''}
            </option>
          ))}
        </select>
      </label>

      <label className="field">
        <span className="field-label">Link container</span>
        <select className="select" value={parent} onChange={(e) => setParent(e.target.value)}>
          {containers.map((c) => (
            <option key={c.id} value={c.id}>{c.kind === 'root' ? 'root (top level)' : c.qname}</option>
          ))}
        </select>
      </label>

      <label className="field">
        <span className="field-label">Satisfied by</span>
        <input className="input mono" list="skyview-satisfier-paths" value={satisfier} onChange={(e) => setSatisfier(e.target.value)} placeholder="ai.gateway" spellCheck={false} />
        <span className="form-hint">Use a feature path relative to the container, or a qualified name.</span>
      </label>
      <datalist id="skyview-satisfier-paths">
        {suggestions.map((s) => <option key={s} value={s} />)}
      </datalist>

      {error && <div className="form-error">{error}</div>}
    </Modal>
  )
}

// ------------------------------------------------------------------ confirm

export function ConfirmModal({
  title,
  message,
  confirmLabel = 'Delete',
  confirmDisabled = false,
  danger = true,
  onClose,
  onConfirm,
}: {
  title: string
  message: ReactNode
  confirmLabel?: string
  confirmDisabled?: boolean
  danger?: boolean
  onClose: () => void
  onConfirm: () => Promise<void>
}) {
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const close = () => { if (!busy) onClose() }
  return (
    <Modal
      title={title}
      icon={danger ? <Trash2 size={18} /> : <CircleAlert size={18} />}
      onClose={close}
      footer={
        <>
          <button className="btn" disabled={busy} onClick={close}>Cancel</button>
          <button
            className={danger ? 'btn btn-danger' : 'btn btn-primary'}
            disabled={busy || confirmDisabled}
            onClick={async () => {
              setBusy(true)
              try {
                await onConfirm()
                onClose()
              } catch (err) {
                setError(err instanceof Error ? err.message : String(err))
                setBusy(false)
              }
            }}
          >
            {busy ? <Loader2 size={13} className="spin" /> : danger ? <Trash2 size={13} /> : null}
            {confirmLabel}
          </button>
        </>
      }
    >
      <div style={{ margin: 0, color: 'var(--text-muted)', fontSize: 13 }}>{message}</div>
      {error && <div role="alert" className="form-error">{error}</div>}
    </Modal>
  )
}

// ------------------------------------------------------------------ help

export function HelpModal({ onClose }: { onClose: () => void }) {
  const rows = [
    ['⌘K / Ctrl+K', 'Open the command palette'],
    ['⌘B / Ctrl+B', 'Show or hide the left sidebar'],
    ['⌘S / Ctrl+S', 'Save the source editor'],
    ['Ctrl+Space, then Tab', 'Show and accept SysML completions in Code or Split'],
    ['F12 / Ctrl+click / ⌘+click', 'Open the source declaration of a resolved symbol'],
    ['Shift+F12', 'Peek references inline'],
    ['Shift+Alt+F12', 'Find all references in the References pane'],
    ['F4 / Shift+F4', 'Move to the next or previous reference'],
    ['⌘Z / Ctrl+Z', 'Undo the last visual model edit'],
    ['⇧⌘Z / Ctrl+Y', 'Redo the last visual model edit'],
    ['Alt+1 … Alt+4', 'Switch between Grid, Diagram, Requirements and Code'],
    ['Esc', 'Close a modal or the palette'],
    ['Double-click a grid cell', 'Edit name, type, value or documentation'],
    ['Drag a port handle', 'Create a connection between two ports'],
    ['Add a note', 'Annotate a diagram node with a draggable note and dashed line'],
    ['Drop a .sysml file', 'Import it from your desktop into the workspace'],
    ['Click an element', 'Open the inspector for structured editing'],
  ]
  return (
    <Modal
      title="Keyboard & workflow"
      subtitle="SkyView is designed to be driven from the keyboard"
      icon={<Keyboard size={18} />}
      onClose={onClose}
      footer={<button className="btn" onClick={onClose}>Got it</button>}
    >
      <div style={{ display: 'flex', flexDirection: 'column', gap: 7 }}>
        {rows.map(([key, text]) => (
          <div key={key} style={{ display: 'flex', alignItems: 'center', gap: 10 }}>
            <span className="kbd" style={{ minWidth: 110, justifyContent: 'center' }}>{key}</span>
            <span style={{ fontSize: 12.5, color: 'var(--text-muted)' }}>{text}</span>
          </div>
        ))}
      </div>
      <div className="divider" />
      <span className="form-hint">
        The grid is a spreadsheet over the SysML model. Every structured edit is written back to the
        .sysml source, so the file stays the single source of truth.
      </span>
    </Modal>
  )
}

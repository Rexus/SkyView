import { useEffect, useId, useRef, useState, type FormEvent } from 'react'
import { projectRequest } from '../projects'
import type { FileResponse } from '../types'
import './EngineeringPackages.css'

type PackageChoice = { concern: string; name: string; guide: string }
type PackageOptions = {
  revision: string
  owners: { id: string; qualifiedName: string; members: string[]; packages: string[] }[]
  packages: PackageChoice[]
}
type PackagePreview = {
  previewRevision: string
  additions: { qualifiedName: string; source: string }[]
}

export default function EngineeringPackages({ project, disabled, preferredRoot, onApplied }: {
  project: string
  disabled: boolean
  preferredRoot?: string
  onApplied?: (file: FileResponse) => void
}) {
  const sectionId = useId()
  const previewId = useId()
  const previewHeading = useRef<HTMLHeadingElement>(null)
  const request = useRef<AbortController | null>(null)
  const [open, setOpen] = useState(false)
  const [files, setFiles] = useState<string[]>()
  const [file, setFile] = useState('')
  const [options, setOptions] = useState<PackageOptions>()
  const [ownerId, setOwnerId] = useState('')
  const [choices, setChoices] = useState<Record<string, string>>({})
  const [preview, setPreview] = useState<PackagePreview>()
  const [busy, setBusy] = useState(false)
  const [reload, setReload] = useState(0)
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const base = `projects/${encodeURIComponent(project)}/files`
  const path = `${base}/${encodeURIComponent(file)}/engineering-packages`

  useEffect(() => {
    if (!open) return
    const controller = new AbortController()
    void projectRequest<{ files: { name: string }[] }>(base, { signal: controller.signal, cache: 'no-store' }).then(reply => {
      if (controller.signal.aborted) return
      setFiles(reply.files.map(entry => entry.name))
      const preferred = reply.files.find(entry => entry.name.split('/').at(-1) === `${preferredRoot}.sysml`)
      setFile(current => reply.files.some(entry => entry.name === current) ? current
        : preferred?.name || (reply.files.length === 1 ? reply.files[0].name : ''))
    }).catch(err => {
      if (!controller.signal.aborted) setError(err.message)
    })
    return () => controller.abort()
  }, [open, base, preferredRoot])

  useEffect(() => {
    if (!open || !file) return
    const controller = new AbortController()
    void projectRequest<PackageOptions>(path, { signal: controller.signal, cache: 'no-store' }).then(reply => {
      if (controller.signal.aborted) return
      setOptions(reply)
      const preferred = reply.owners.find(owner => owner.qualifiedName === preferredRoot)
      setOwnerId(current => reply.owners.some(owner => owner.id === current) ? current
        : preferred?.id || (reply.owners.length === 1 ? reply.owners[0].id : ''))
    }).catch(err => {
      if (!controller.signal.aborted) setError(err.message)
    })
    return () => controller.abort()
  }, [open, file, path, preferredRoot, reload])

  useEffect(() => () => request.current?.abort(), [])
  useEffect(() => { if (preview) previewHeading.current?.focus() }, [preview])

  const owner = options?.owners.find(candidate => candidate.id === ownerId)
  const packages = options?.packages.flatMap(({ concern }) => concern in choices
    ? [{ concern, name: choices[concern] }] : []) ?? []
  const refresh = () => {
    setOptions(undefined)
    setChoices({})
    setPreview(undefined)
    setReload(current => current + 1)
  }
  const submit = async (apply: boolean) => {
    if (!options || !owner || disabled || busy || !packages.length || apply && !preview) return
    const controller = new AbortController()
    request.current = controller
    setBusy(true)
    setNotice('')
    setError('')
    const init = {
      method: apply ? 'PUT' : 'POST', signal: controller.signal,
      headers: { 'Content-Type': 'application/json', 'If-Match': options.revision },
      body: JSON.stringify({ owner: owner.id, packages, previewRevision: apply ? preview?.previewRevision : undefined }),
    }
    try {
      if (apply) {
        const saved = await projectRequest<FileResponse>(path, init)
        if (controller.signal.aborted) return
        setNotice(`Added ${packages.length === 1 ? 'one package' : `${packages.length} packages`} in ${saved.name}.`)
        refresh()
        onApplied?.(saved)
      } else {
        const next = await projectRequest<PackagePreview>(path, init)
        if (!controller.signal.aborted) setPreview(next)
      }
    } catch (err) {
      if (!controller.signal.aborted) {
        setPreview(undefined)
        setError(err instanceof Error ? err.message : 'SkyView could not prepare the package change.')
      }
    } finally {
      if (!controller.signal.aborted) setBusy(false)
    }
  }

  const chooseFile = (name: string) => {
    setFile(name)
    setOwnerId('')
    setError('')
    setNotice('')
    refresh()
  }

  const choosePackage = (item: PackageChoice, selected: boolean) => {
    setChoices(current => {
      const next = { ...current }
      if (selected) next[item.concern] = item.name
      else delete next[item.concern]
      return next
    })
    setPreview(undefined)
  }

  const showPreview = (event: FormEvent) => {
    event.preventDefault()
    void submit(false)
  }

  return <section className="project-methodology">
    <button className="btn" type="button" aria-expanded={open} aria-controls={sectionId}
      disabled={busy} onClick={() => setOpen(current => !current)}>
      {open ? 'Hide engineering packages' : 'Add engineering packages'}
    </button>
    <form id={sectionId} hidden={!open} className="engineering-packages" onSubmit={showPreview}>
      {open && <>
        {error && <p className="form-error" role="alert">{error}</p>}
        {notice && <p role="status">{notice}</p>}
        {!files && !error && <p role="status">Loading project models…</p>}
        {files?.length === 0 && <p>Create or import a model with a top-level package first.</p>}
        {files && files.length > 0 && <label>
          <span className="field-label">Model file</span>
          <select className="input" value={file} disabled={disabled || busy} onChange={event => chooseFile(event.target.value)}>
            <option value="">Choose a model file</option>
            {files.map(name => <option key={name}>{name}</option>)}
          </select>
        </label>}
        {options && <label>
          <span className="field-label">Owning package</span>
          <select className="input" disabled={disabled || busy || !options.owners.length} value={ownerId} onChange={event => {
            setOwnerId(event.target.value)
            setChoices({})
            setPreview(undefined)
          }}>
            <option value="">Choose a top-level package</option>
            {options.owners.map(item => <option key={item.id} value={item.id}>{item.qualifiedName}</option>)}
          </select>
        </label>}
        {options?.owners.length === 0 && <p>This file has no unambiguous top-level package to extend.</p>}
        {owner && <fieldset disabled={disabled || busy}>
          <legend>Packages to add</legend>
          {options?.packages.map(item => {
            const selected = item.concern in choices
            const present = owner.packages.includes(item.name)
            const nameTaken = owner.members.includes(item.name)
            return <div key={item.concern} className="engineering-package-choice">
              <label>
                <input type="checkbox" checked={selected} disabled={present} onChange={event => choosePackage(item, event.target.checked)} />
                {item.concern}{present ? ' (already present)' : nameTaken ? ' (choose a different name)' : ''}
              </label>
              <small>{item.guide}</small>
              {selected && <label>
                <span className="field-label">{item.concern} package name</span>
                <input className="input" value={choices[item.concern]} required maxLength={120} onChange={event => {
                  setChoices(current => ({ ...current, [item.concern]: event.target.value }))
                  setPreview(undefined)
                }} />
              </label>}
            </div>
          })}
        </fieldset>}
        {owner && <button className="btn" disabled={disabled || busy || !packages.length}>Preview package additions</button>}
        {error && file && <button className="btn" type="button" disabled={busy} onClick={() => {
          setError('')
          refresh()
        }}>Reload model choices</button>}
        {preview && <section className="project-methodology-preview" aria-labelledby={previewId}>
          <h5 id={previewId} tabIndex={-1} ref={previewHeading}>Package additions in {file}</h5>
          {preview.additions.map(item => <div key={item.qualifiedName}>
            <code>{item.qualifiedName}</code>
            <pre>{item.source}</pre>
          </div>)}
          <div className="project-methodology-actions">
            <button type="button" className="btn btn-primary" disabled={disabled || busy} onClick={() => void submit(true)}>Apply package additions</button>
            <button type="button" className="btn" disabled={busy} onClick={() => setPreview(undefined)}>Cancel preview</button>
          </div>
        </section>}
      </>}
    </form>
  </section>
}

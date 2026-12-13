import { useCallback, useEffect, useId, useRef, useState, type FormEvent } from 'react'
import {
  getProjectMethodology, ProjectRequestError, saveProjectMethodology,
  type MethodologySettings, type ProjectMethodologyState,
} from '../projects'
import type { FileResponse } from '../types'
import EngineeringPackages from './EngineeringPackages'
import { NamingRulesPreview, ProjectNamingRules } from './ProjectNamingRules'

const unrestricted = 'unrestricted'
const profileName = (profile: string) => profile === unrestricted ? 'Unrestricted SysML' : profile
const libraryStatus = {
  available: 'Source matches the declared pin. Available for native modelling.',
  missing: 'The declared library file is missing.',
  unreadable: 'The declared library file could not be read.',
  'source-mismatch': 'The local library source differs from the declared pin.',
  'unsupported-pin': 'This SkyView installation does not recognize the declared version and checksum.',
}

export default function ProjectMethodology({ project, readOnly, disabled, modelEditsBlocked, onEngineeringPackagesApplied }: {
  project: string
  readOnly: boolean
  disabled: boolean
  modelEditsBlocked?: boolean
  onEngineeringPackagesApplied?: (file: FileResponse) => void
}) {
  const headingId = useId()
  const processId = useId()
  const packageId = useId()
  const previewId = useId()
  const request = useRef<AbortController | null>(null)
  const processInput = useRef<HTMLInputElement>(null)
  const previewButton = useRef<HTMLButtonElement>(null)
  const reloadButton = useRef<HTMLButtonElement>(null)
  const [snapshot, setSnapshot] = useState<ProjectMethodologyState>()
  const [draft, setDraft] = useState<MethodologySettings>()
  const [preview, setPreview] = useState<MethodologySettings>()
  const [loading, setLoading] = useState(true)
  const [saving, setSaving] = useState(false)
  const [conflict, setConflict] = useState(false)
  const [error, setError] = useState('')
  const [saved, setSaved] = useState(false)

  const load = useCallback(async () => {
    request.current?.abort()
    const controller = new AbortController()
    request.current = controller
    setSnapshot(undefined)
    setDraft(undefined)
    setPreview(undefined)
    setLoading(true)
    setConflict(false)
    setError('')
    setSaved(false)
    try {
      const state = await getProjectMethodology(project, controller.signal)
      if (!controller.signal.aborted) {
        setSnapshot(state)
        setDraft(state.settings)
      }
    } catch (e) {
      if (!controller.signal.aborted) setError(e instanceof Error ? e.message : String(e))
    } finally {
      if (!controller.signal.aborted) setLoading(false)
    }
  }, [project])

  useEffect(() => {
    void load()
    return () => request.current?.abort()
  }, [load])
  useEffect(() => {
    if (conflict) reloadButton.current?.focus()
    else if (saved) previewButton.current?.focus()
  }, [conflict, saved])

  const edit = (values: Partial<MethodologySettings>) => {
    setDraft(current => current && { ...current, ...values })
    setPreview(undefined)
    if (!conflict) setError('')
    setSaved(false)
  }
  const canEdit = !readOnly && draft?.profile === unrestricted
  const locked = disabled || saving || conflict
  const showPreview = (event: FormEvent) => {
    event.preventDefault()
    if (!canEdit || locked || !draft) return
    setPreview({ ...draft, process: draft.process?.trim() || undefined, rootPackage: draft.rootPackage?.trim() || undefined })
    setError('')
    setSaved(false)
  }
  const apply = async () => {
    if (!canEdit || locked || !snapshot || !preview) return
    const controller = new AbortController()
    request.current = controller
    setSaving(true)
    setError('')
    try {
      const state = await saveProjectMethodology(project, snapshot.revision, preview, controller.signal)
      if (controller.signal.aborted) return
      setSnapshot(state)
      setDraft(state.settings)
      setPreview(undefined)
      setSaved(true)
    } catch (e) {
      if (controller.signal.aborted) return
      setConflict(e instanceof ProjectRequestError && e.status === 409)
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      if (!controller.signal.aborted) setSaving(false)
    }
  }

  return <section className="project-methodology" aria-labelledby={headingId}>
    <h4 id={headingId}>Methodology</h4>
    {loading && <p role="status">Loading methodology…</p>}
    {snapshot && draft && <>
      <p>Current profile <strong>{profileName(snapshot.settings.profile)}</strong></p>
      {!snapshot.profileAvailable && <p>This profile is unavailable on this SkyView installation.</p>}
      {snapshot.revision === 'default' && <p>Uses the default until you save shared methodology settings.</p>}
      {snapshot.settings.template && <p>Starting template <code>{snapshot.settings.template}</code></p>}
      {!readOnly && draft.profile !== unrestricted && <button className="btn" type="button" disabled={locked}
        onClick={() => { edit({ profile: unrestricted }); processInput.current?.focus() }}>Use Unrestricted SysML</button>}
      {draft.profile !== snapshot.settings.profile && <p>Profile to apply <strong>{profileName(draft.profile)}</strong></p>}
      <form className="project-form" onSubmit={showPreview}>
        <div className="field">
          <label className="field-label" htmlFor={processId}>Process identifier (optional)</label>
          <input id={processId} ref={processInput} className="input" maxLength={64} pattern="[a-z0-9]+(?:-[a-z0-9]+)*"
            value={draft.process ?? ''} readOnly={!canEdit} disabled={disabled || saving}
            aria-describedby={canEdit ? processId + '-hint' : undefined}
            onChange={event => edit({ process: event.target.value })} />
          {canEdit && <span id={processId + '-hint'} className="form-hint">Use lowercase letters, digits or hyphens.</span>}
        </div>
        <div className="field">
          <label className="field-label" htmlFor={packageId}>Root package convention (optional)</label>
          <input id={packageId} className="input" maxLength={120} pattern="[A-Z][A-Za-z0-9_]*"
            value={draft.rootPackage ?? ''} readOnly={!canEdit} disabled={disabled || saving}
            aria-describedby={canEdit ? packageId + '-hint' : undefined}
            onChange={event => edit({ rootPackage: event.target.value })} />
          {canEdit && <span id={packageId + '-hint'} className="form-hint">Start with an uppercase letter. Use letters, digits or underscores.</span>}
        </div>
        <ProjectNamingRules naming={draft.naming} disabled={!canEdit || locked} onChange={naming => edit({ naming })} />
        {canEdit && <button ref={previewButton} className="btn" type="submit" disabled={locked}>Preview methodology</button>}
      </form>
      {snapshot.realizationLibrary && <p>
        <strong>SkyViewAaC</strong> {libraryStatus[snapshot.realizationLibrary.status]}{' '}
        <code>{snapshot.realizationLibrary.path}</code>
      </p>}
      {snapshot.settings.dependencies && snapshot.settings.dependencies.length > 0 && <details>
        <summary>Declared dependencies</summary>
        <ul className="project-methodology-dependencies">
          {snapshot.settings.dependencies.map(dependency => <li key={dependency.id}>
            <strong>{dependency.id}</strong> <span>{dependency.version}</span>
            <code>{dependency.source}</code><code>{dependency.sha256}</code>
          </li>)}
        </ul>
      </details>}
      {preview && <section className="project-methodology-preview" aria-labelledby={previewId}>
        <h4 id={previewId}>Methodology preview</h4>
        <p>Apply writes <code>.skyview.methodology.json</code>. Existing model paths and diagram geometry stay the same.</p>
        <dl className="project-methodology-values">
          <dt>Profile</dt><dd>{profileName(preview.profile)}</dd>
          <dt>Process</dt><dd>{preview.process || 'Unspecified'}</dd>
          <dt>Root package convention</dt><dd>{preview.rootPackage || 'Unspecified'}</dd>
          <dt>Naming</dt><dd><NamingRulesPreview naming={preview.naming} /></dd>
        </dl>
        <div className="project-methodology-actions">
          <button className="btn btn-primary" type="button" disabled={locked}
            onClick={() => void apply()}>{saving ? 'Applying…' : 'Apply methodology settings'}</button>
          <button className="btn" type="button" disabled={saving} onClick={() => {
            setPreview(undefined)
            if (conflict) reloadButton.current?.focus()
            else previewButton.current?.focus()
          }}>Cancel preview</button>
        </div>
      </section>}
      {!readOnly && snapshot.profileAvailable && snapshot.settings.profile === unrestricted &&
        <EngineeringPackages project={project} disabled={disabled || saving || !!modelEditsBlocked}
          preferredRoot={snapshot.settings.rootPackage} onApplied={onEngineeringPackagesApplied} />}
    </>}
    {error && <p className="form-error" role="alert">{error}</p>}
    {saved && <p role="status">Methodology settings saved.</p>}
    {(conflict || (error && !snapshot)) && <button ref={reloadButton} className="btn" type="button" disabled={disabled}
      onClick={() => void load()}>Reload methodology</button>}
  </section>
}

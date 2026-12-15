import { useEffect, useId, useRef, useState } from 'react'
import { ACTION_FLOW_VIEW } from '../actionFlow'
import { getFile, PROJECT_ID, validateNativeFile, WORKSPACE_ID } from '../api'
import { appPath } from '../appPath'
import { practiceFile, practiceLesson, practiceLessonHref, type PracticeAuthoring, type PracticeLessonName } from '../blankProjectLesson'
import { loadModelViews, type ModelViews } from '../modelViews'
import { createProject, projectRequest, removeProject, type ProjectInfo } from '../projects'
import type { FileResponse } from '../types'
import { viewReference } from '../viewSelection'
import { ProjectValidationDialog } from './AnalysisDialogs'
import { ConfirmModal } from './modals'
import './PracticeLesson.css'

const isManagedId = (id: string) => /^project-[0-9a-f]{16}$/.test(id)
const matchesPractice = (project: ProjectInfo, projectName: string) => isManagedId(project.id) && !project.readOnly &&
  project.name === projectName && project.origin.kind === 'new' && (project.workspaceId ?? 'default') === 'default'

type Checkpoint = { revision: string; view: string; etag: string }
type Practice = { project: string; reopened?: Checkpoint }

const storageKey = (account: string, lesson: PracticeLessonName) =>
  'skyview-practice:' + JSON.stringify([appPath('/'), account, lesson])

function readPractice(key: string): Practice | undefined {
  try {
    const stored = JSON.parse(sessionStorage.getItem(key) ?? 'null') as Practice | null
    if (stored && typeof stored.project === 'string' && isManagedId(stored.project)) return stored
  } catch { /* An empty or expired lesson has no project authority. */ }
}

const sameCheckpoint = (a: Checkpoint | undefined, b: Checkpoint | undefined) =>
  !!a && !!b && a.revision === b.revision && a.view === b.view && a.etag === b.etag

async function sourceSnapshot(content: string) {
  // The official checker hashes each path and its text, terminated by NUL, in path order.
  const bytes = await crypto.subtle.digest('SHA-256', new TextEncoder().encode(`${practiceFile}\0${content}\0`))
  return Array.from(new Uint8Array(bytes), byte => byte.toString(16).padStart(2, '0')).join('')
}

export default function BlankProjectLesson({ name, account, file, views, activeView, activeViewTitle, diagramVisible, requirementsVisible,
  layoutSettingsVisible, busy, pending, changed, elementsInView, onGuide, onOpenModel, onAddPart, onAuthoring, onViewSettings }: {
  name: PracticeLessonName
  account: string
  file: FileResponse | null
  views?: ModelViews
  activeView: string | null
  activeViewTitle?: string
  diagramVisible: boolean
  requirementsVisible: boolean
  layoutSettingsVisible: boolean
  busy: boolean
  pending: boolean
  changed: boolean
  elementsInView?: ReadonlySet<string>
  onGuide: () => void
  onOpenModel: () => void
  onAddPart: (owner: string) => void
  onAuthoring: (authoring: PracticeAuthoring | undefined) => void
  onViewSettings: () => void
}) {
  const { title, projectName, viewTitle, goals } = practiceLesson(name)
  const requirements = name === 'requirements'
  const key = storageKey(account, name)
  const [practice] = useState(() => readPractice(key))
  const [checked, setChecked] = useState<boolean>()
  const [launching, setLaunching] = useState(false)
  const [paused, setPaused] = useState(false)
  const [confirming, setConfirming] = useState(false)
  const [validating, setValidating] = useState(false)
  const [verified, setVerified] = useState<Checkpoint>()
  const [error, setError] = useState('')
  const exitHint = useId()
  const heading = useRef<HTMLHeadingElement>(null)
  const matchingWindow = WORKSPACE_ID === 'default' && !!practice && practice.project === PROJECT_ID
  const owned = matchingWindow && checked === true
  const writable = owned && !busy && !pending && !changed
  const model = owned && file?.name === practiceFile ? file : undefined
  const owner = model?.model.elements.find(element => element.kind === 'package' && element.qname === 'System')
  const authored = goals.map(goal => model && owner && model.model.elements.find(element =>
    element.kind === goal.kind && element.isDef === (goal.kind === 'requirement') && element.name === goal.name &&
    element.parentId === owner.id && (goal.doc === undefined || element.doc?.trim() === goal.doc)))
  const next = authored.findIndex(element => !element)
  const goal = goals[next]
  const references = model && authored.map(element => element && viewReference(model.model, element))
  const saved = next === -1 && references && views?.etag && views.config.views.find(view =>
    view.title === viewTitle && references.every(reference => view.nodes.some(node => node.element === reference)))
  const checkpoint = model && saved && views ? { revision: model.revision, view: saved.id, etag: views.etag } : undefined
  const visible = elementsInView && authored.every(element => element && elementsInView.has(element.id))
  const reopened = writable && diagramVisible && visible &&
    activeView === checkpoint?.view && sameCheckpoint(practice?.reopened, checkpoint)
  const complete = reopened && sameCheckpoint(verified, checkpoint)
  let step = 'complete'
  if (!owned) step = PROJECT_ID ? 'verify-project' : 'start'
  else if (!model) step = 'open'
  else if (goal) step = goal.kind
  else if (!checkpoint) step = 'view'
  else if (!reopened) step = 'reopen'
  else if (!complete) step = 'validate'
  const guidedOwner = !paused && !confirming && writable && goal ? owner?.id : undefined
  let cue: string | undefined
  if (!paused && !confirming) {
    if (step === 'part') cue = diagramVisible ? 'part' : 'diagram'
    if (step === 'requirement') cue = requirementsVisible ? 'add-requirement' : 'requirements'
    if (step === 'view') {
      if (!diagramVisible) cue = 'diagram'
      else if (activeView === '') cue = 'create-view'
      else if (!activeView || activeView === ACTION_FLOW_VIEW || visible === false) cue = 'new-view'
      else if (activeViewTitle === viewTitle) cue = 'save-view'
      else cue = layoutSettingsVisible ? 'name-view' : 'view-settings'
    }
  }

  useEffect(() => {
    if (!matchingWindow) return
    const request = new AbortController()
    projectRequest<{ projects: ProjectInfo[] }>('projects', { signal: request.signal, cache: 'no-store' })
      .then(({ projects }) => {
        if (!request.signal.aborted) setChecked(projects.some(project => project.id === PROJECT_ID && matchesPractice(project, projectName)))
      }).catch(() => {
        if (!request.signal.aborted) setChecked(false)
      })
    return () => request.abort()
  }, [matchingWindow, projectName])

  useEffect(() => {
    onAuthoring(guidedOwner && goal ? { owner: guidedOwner, goal } : undefined)
    return () => onAuthoring(undefined)
  }, [guidedOwner, goal, onAuthoring])

  useEffect(() => { if (!validating && !confirming) heading.current?.focus() }, [step, next, paused, validating, confirming])

  async function start() {
    setLaunching(true)
    setError('')
    try {
      // Check window storage before making a managed project that needs a receipt for safe cleanup.
      sessionStorage.setItem(key, JSON.stringify({ project: 'pending-0000000000000000' }))
    } catch {
      setError('Allow window storage to start a practice project.')
      setLaunching(false)
      return
    }
    try {
      const project = await createProject(projectName, undefined, 'default', requirements ? { practice: 'requirements' } : undefined)
      if (!matchesPractice(project, projectName)) throw new Error(`SkyView could not identify the new practice project. Check the project picker for ${projectName}.`)
      try { sessionStorage.setItem(key, JSON.stringify({ project: project.id } satisfies Practice)) }
      catch { throw new Error(`${projectName} was created. Open it from the project picker to keep it, or enable window storage and start a fresh lesson.`) }
      location.replace(practiceLessonHref(name, project.id))
    } catch (reason) {
      setError(reason instanceof Error ? reason.message : String(reason))
      setLaunching(false)
    }
  }

  function reopen() {
    if (!practice || !checkpoint || !writable) return
    setError('')
    try {
      sessionStorage.setItem(key, JSON.stringify({ ...practice, reopened: checkpoint }))
      location.assign(practiceLessonHref(name, practice.project, checkpoint.view))
    } catch {
      setError('Could not remember the saved view. Allow window storage and try again.')
    }
  }

  async function validate(signal: AbortSignal) {
    if (!reopened || !checkpoint) throw new Error('Reopen the saved lesson model and view first.')
    setVerified(undefined)
    const result = await validateNativeFile(practiceFile, undefined, signal)
    if (result.status !== 'passed') return result
    const [current, catalog] = await Promise.all([getFile(practiceFile, signal), loadModelViews(practiceFile, signal)])
    const digest = await sourceSnapshot(current.content)
    signal.throwIfAborted()
    if (result.filesChecked !== 1 || result.sourceSHA256 !== digest ||
        current.revision !== checkpoint.revision || catalog.etag !== checkpoint.etag) {
      throw new Error('The saved model or view differs from the reopened lesson. Keep only System.sysml in this practice project, then reopen the saved view and validate again.')
    }
    setVerified(checkpoint)
    return result
  }

  async function remove() {
    if (!practice || !owned || busy || pending) throw new Error('Save any open changes before removing the practice project.')
    const { projects } = await projectRequest<{ projects: ProjectInfo[] }>('projects', { cache: 'no-store' })
    const project = projects.find(item => item.id === practice.project)
    if (!project || !matchesPractice(project, projectName)) {
      throw new Error('This project no longer matches the original practice copy. Keep it as a regular project.')
    }
    await removeProject(practice.project)
    try { sessionStorage.removeItem(key) } catch { /* The catalog already retired this copy. */ }
    location.replace(practiceLessonHref(undefined))
  }

  function closeGuide() {
    if (!practice || !owned || busy || pending) return
    try { sessionStorage.removeItem(key) }
    catch { setError('Could not clear the lesson from this window. Open the project in another tab to keep working.'); return }
    location.replace(practiceLessonHref(undefined, practice.project, activeView ?? ''))
  }

  return <section className="guided-tour practice-lesson" aria-label={title}
    data-practice-step={paused ? undefined : step} data-practice-cue={cue}>
    <div className="guided-tour-heading">
      <h2 tabIndex={-1} ref={heading}>{title}</h2>
      {owned && <button type="button" className="btn btn-xs"
        onClick={() => setPaused(!paused)}>{paused ? 'Resume lesson' : 'Pause lesson'}</button>}
    </div>
    {paused ? <p role="status">Lesson paused. Your practice model is still open.</p> : <>
      <div role="status" className="practice-lesson-instruction">
        {step === 'start' && (practice
          ? <p>Click <strong>Resume practice project</strong> below to return to the ventilation model.</p>
          : <p>Click <strong>Create practice project</strong> below to open {requirements ? 'a modeled room ventilation system' : 'a blank room ventilation model'} in this tab.</p>)}
        {step === 'verify-project' && <p>{!matchingWindow || checked === false
          ? 'This tab cannot resume the original practice project. Start a fresh lesson or continue working outside the lesson.'
          : 'Checking the practice project…'}</p>}
        {step === 'open' && <p>Click <strong>Open lesson model</strong> below to open <strong>System.sysml</strong>.</p>}
        {cue === 'diagram' && <p>Click the <strong>Diagram</strong> tab above the workbench to see the model and its toolbar.</p>}
        {cue === 'part' && <p>In the toolbar above the canvas, click the cube icon <strong>Add model element</strong>.
          Open <strong>Structure</strong>, then click <strong>Add part</strong>. You’ll name your fan in the dialog.</p>}
        {cue === 'requirements' && <p><strong>RoomVentilation</strong> defines the equipment and its fan.
          <strong> roomVentilation</strong> is a usage of that definition. Click the <strong>Requirements</strong> tab at the top to record what the equipment must do.</p>}
        {cue === 'add-requirement' && <p>On the left of the Requirements toolbar, click <strong>Add requirement</strong> (the plus icon).
          In the form, name the requirement <strong>{goal?.name}</strong> and describe its measurable limit.</p>}
        {cue === 'new-view' && <p>Click <strong>+</strong> next to <strong>Diagram view</strong> above the canvas.
          A saved view remembers which elements to show and where to draw them.</p>}
        {cue === 'create-view' && <p>Below the toolbar, check that <strong>Model scope</strong> shows <strong>System</strong>,
          then click <strong>Create view</strong>.</p>}
        {cue === 'view-settings' && <p>Open <strong>Diagram actions</strong> (the three dots) in the toolbar above the canvas.
          Click <strong>Layout properties</strong> to open the settings on the left.</p>}
        {cue === 'name-view' && <p>In the panel on the left, check that <strong>Layout target</strong> shows <strong>Whole view</strong>.
          In <strong>View title</strong>, type <strong>{viewTitle}</strong>.</p>}
        {cue === 'save-view' && <p>In the toolbar above the canvas, click the disk icon <strong>Save views</strong> when it becomes available.</p>}
        {step === 'reopen' && <p>Click <strong>Reopen saved view</strong> below. When <strong>{viewTitle}</strong> opens, check that
          {requirements ? ' both requirements are there.' : <> <strong>fan</strong> is there.</>}</p>}
        {step === 'validate' && <p>The saved model and view reopened. Click <strong>Validate saved project</strong> below to open the checker.</p>}
        {step === 'complete' && <p><strong>Lesson complete.</strong> The saved {requirements ? 'requirements' : 'fan part'} and
          <strong> {viewTitle}</strong> view reopened, and the saved SysML passed native validation.</p>}
      </div>
      <div className="guided-tour-links">
        {step === 'start' && practice && <a className="btn btn-primary" href={practiceLessonHref(name, practice.project, practice.reopened?.view)}>
          Resume practice project
        </a>}
        {step === 'start' && !practice && <button type="button" className="btn btn-primary" disabled={launching}
          data-practice-active={!launching || undefined}
          onClick={() => void start()}>{launching ? 'Creating practice project…' : 'Create practice project'}</button>}
        {step === 'verify-project' && (!matchingWindow || checked === false) &&
          <a className="btn btn-primary" href={practiceLessonHref(name)} target="_blank" rel="noopener">Start a fresh lesson</a>}
        {step === 'open' && <button type="button" className="btn btn-primary" disabled={busy || pending}
          data-practice-active={!busy && !pending || undefined}
          onClick={onOpenModel}>Open lesson model</button>}
        {step === 'part' && <button type="button" className="btn btn-xs" disabled={!writable || !owner}
          onClick={() => { if (owner) onAddPart(owner.id) }}>Open Add element</button>}
        {cue === 'view-settings' && <button type="button" className="btn btn-xs" disabled={busy}
          onClick={onViewSettings}>Open Diagram settings</button>}
        {step === 'reopen' && <button type="button" className="btn btn-xs btn-primary" disabled={!writable}
          data-practice-target="reopen" data-practice-active={writable || undefined}
          onClick={reopen}>Reopen saved view</button>}
        {step === 'validate' && <button type="button" className="btn btn-xs btn-primary"
          data-practice-target="validate" data-practice-active={!validating || undefined}
          onClick={() => setValidating(true)}>Validate saved project</button>}
        <button type="button" className="btn btn-xs" onClick={onGuide}>Read lesson guide</button>
      </div>
    </>}
    {owned && <div className="practice-lesson-exit">
      <p id={exitHint} className="form-hint">{pending
        ? 'Save or discard your unsaved changes before reopening or ending the lesson.'
        : 'Closing the guide keeps your practice project.'}</p>
      <div className="guided-tour-actions">
        <button type="button" className="btn btn-primary" aria-describedby={exitHint}
          disabled={busy || pending} onClick={closeGuide}>Close guide</button>
        <button type="button" className="btn btn-danger" disabled={busy || pending}
          onClick={() => setConfirming(true)}>Close and remove project</button>
      </div>
    </div>}
    {error && <p className="form-error" role="alert">{error}</p>}
    {validating && <ProjectValidationDialog validate={validate} onClose={() => setValidating(false)} practice />}
    {confirming && <ConfirmModal title="Remove practice project?" confirmLabel="Remove practice project"
      confirmDisabled={busy || pending} onClose={() => setConfirming(false)} onConfirm={remove}
      message={`Close the guide and remove ${projectName} from the project list? Its saved files and history stay on the server.`} />}
  </section>
}

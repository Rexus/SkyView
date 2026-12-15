import { useEffect, useId, useRef, useState } from 'react'
import { ACTION_FLOW_VIEW } from '../actionFlow'
import { getFile, PROJECT_ID, validateNativeFile, WORKSPACE_ID } from '../api'
import { appPath } from '../appPath'
import { nextPracticeLesson, practiceFile, practiceGoalDefinition, practiceLesson, practiceLessonHref, type PracticeAuthoring, type PracticeGoal, type PracticeLessonName } from '../blankProjectLesson'
import { loadModelViews, type ModelViews } from '../modelViews'
import { createProject, projectRequest, removeProject, type ProjectInfo } from '../projects'
import type { FileResponse } from '../types'
import { verificationCasesFor } from '../utils'
import { viewKeyFor, viewReference } from '../viewSelection'
import { ProjectValidationDialog } from './AnalysisDialogs'
import { ConfirmModal } from './modals'
import './PracticeLesson.css'

const isManagedId = (id: string) => /^project-[0-9a-f]{16}$/.test(id)
const matchesPractice = (project: ProjectInfo, projectName: string) => isManagedId(project.id) && !project.readOnly &&
  project.name === projectName && project.origin.kind === 'new' && (project.workspaceId ?? 'default') === 'default'

type Checkpoint = { revision: string; view: string; etag: string }
type Practice = { project: string; reopened?: Checkpoint; reviewedTraceGap?: boolean; reviewedTraceRevision?: string }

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
  layoutSettingsVisible, propertiesElement, busy, pending, changed, elementsInView, onGuide, onOpenModel,
  onAddElement, onAuthoring, onViewSettings }: {
  name: PracticeLessonName
  account: string
  file: FileResponse | null
  views?: ModelViews
  activeView: string | null
  activeViewTitle?: string
  diagramVisible: boolean
  requirementsVisible: boolean
  layoutSettingsVisible: boolean
  propertiesElement?: string
  busy: boolean
  pending: boolean
  changed: boolean
  elementsInView?: ReadonlySet<string>
  onGuide: () => void
  onOpenModel: () => void
  onAddElement: (owner: string, kind: PracticeGoal['kind']) => void
  onAuthoring: (authoring: PracticeAuthoring | undefined) => void
  onViewSettings: () => void
}) {
  const { title, projectName, viewTitle, viewScope, goals, satisfaction, connection, context, verification } = practiceLesson(name)
  const nextLesson = nextPracticeLesson(name)
  const requirements = name === 'requirements'
  const key = storageKey(account, name)
  const [practice, setPractice] = useState(() => readPractice(key))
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
  const elementAt = (qname: string) => model?.model.elements.find(element => element.qname === qname)
  const authored = goals.map(goal => {
    const owner = elementAt(goal.owner ?? 'System')
    const type = goal.type && elementAt(goal.type)
    return model && owner && model.model.elements.find(element =>
      (element.kind === goal.kind || goal.kind === 'verification' && element.kind === 'verification case') &&
      element.isDef === practiceGoalDefinition(goal) && element.name === goal.name &&
      element.parentId === owner.id && (!goal.type || type && element.typeId === type.id) &&
      (goal.doc === undefined || element.doc?.trim() === goal.doc))
  })
  const next = authored.findIndex(element => !element)
  const goal = goals[next]
  const owner = goal && elementAt(goal.owner ?? 'System')
  const satisfier = satisfaction && elementAt(satisfaction.satisfier)
  const requirement = satisfaction && elementAt(satisfaction.requirement)
  const linkOwner = satisfaction && elementAt('System')
  const satisfactionLink = satisfier && requirement && linkOwner && model?.model.elements.find(element =>
    element.kind === 'satisfy' && element.satisfierId === satisfier.id && element.requirementId === requirement.id &&
    element.parentId === linkOwner.id)
  const sourceCard = connection && elementAt(connection.from.nodeId)
  const targetCard = connection && elementAt(connection.to.nodeId)
  const sourcePort = connection && elementAt(connection.from.portId)
  const targetPort = connection && elementAt(connection.to.portId)
  const connectionOwner = connection && elementAt(connection.owner)
  const connectionLink = connection && connectionOwner && sourcePort && targetPort && model?.model.elements.find(element =>
    element.kind === 'connection' && element.name === connection.name && element.parentId === connectionOwner.id &&
    element.sourceId === sourcePort.id && element.targetId === targetPort.id)
  const caseElement = (context || verification) ? authored[0] : undefined
  const actorType = context && elementAt(context.actorType)
  const systemPart = context && elementAt(context.subjectPart)
  const actor = context && caseElement && actorType && model?.model.elements.find(element =>
    element.kind === 'actor' && element.name === context.actor && element.parentId === caseElement.id && element.typeId === actorType.id)
  const subject = context && caseElement && systemPart && model?.model.elements.find(element =>
    element.kind === 'subject' && element.name === context.subject && element.parentId === caseElement.id && element.valueId === systemPart.id)
  const verificationRequirement = verification && elementAt(verification.requirement)
  const objective = verification && caseElement && model?.model.elements.find(element =>
    element.kind === 'objective' && !element.implicit && element.parentId === caseElement.id)
  const verificationLink = objective && verificationRequirement && model?.model.elements.find(element =>
    element.kind === 'verify' && element.parentId === objective.id && element.requirementId === verificationRequirement.id)
  const traceCases = model && verificationRequirement ? verificationCasesFor(model.model, verificationRequirement) : undefined
  const link = satisfactionLink || connectionLink || verificationLink
  const needsLink = !!(satisfaction || connection || verification)
  const depicted = satisfaction ? [satisfier, requirement] : connection ? [sourceCard, targetCard] :
    context ? [caseElement, systemPart, actorType] : verification ? [caseElement, verificationRequirement] : authored
  const edge = model && link && viewReference(model.model, link)
  const scope = viewScope ? elementAt(viewScope) : undefined
  const saved = next === -1 && model && (!context || actor && subject) && (!needsLink || edge) && views?.etag && views.config.views.find(view => {
    if (view.title !== viewTitle || (viewScope && (!scope || view.subject !== (scope.shortName || scope.qname)))) return false
    const references = depicted.map(element => element && viewKeyFor(view, model.model, element))
    return references.every(reference => view.nodes.some(node => node.element === reference)) &&
      (!edge || view.edges.some(relationship => relationship.element === edge &&
        relationship.from === references[0] && relationship.to === references[1]))
  })
  const checkpoint = model && saved && views ? { revision: model.revision, view: saved.id, etag: views.etag } : undefined
  const visible = elementsInView && depicted.every(element => element && elementsInView.has(element.id)) &&
    (!needsLink || !!link && elementsInView.has(link.id)) &&
    (!connection || !!sourcePort && !!targetPort && elementsInView.has(sourcePort.id) && elementsInView.has(targetPort.id))
  const reopened = writable && diagramVisible && visible &&
    activeView === checkpoint?.view && sameCheckpoint(practice?.reopened, checkpoint)
  const complete = reopened && sameCheckpoint(verified, checkpoint)
  let step = 'complete'
  if (!owned) step = PROJECT_ID ? 'verify-project' : 'start'
  else if (!model) step = 'open'
  else if (traceCases && !traceCases.length && !practice?.reviewedTraceGap) step = 'trace-before'
  else if (goal) step = goal.kind
  else if (context && !subject) step = 'subject'
  else if (context && !actor) step = 'actor'
  else if (verification && !verificationLink) step = 'objective'
  else if (verificationLink && practice?.reviewedTraceRevision !== model.revision) step = 'trace-after'
  else if (satisfaction && !link) step = 'satisfaction'
  else if (connection && !link) step = 'connection'
  else if (!checkpoint) step = 'view'
  else if (!reopened) step = 'reopen'
  else if (!complete) step = 'validate'
  const guidedOwner = !paused && !confirming && writable && goal ? owner?.id : undefined
  const caseStep = step === 'subject' || step === 'actor' || step === 'objective' ? step : undefined
  const traceStep = step === 'trace-before' || step === 'trace-after' ? step : undefined
  const traceReady = writable && requirementsVisible && (traceStep === 'trace-before' ? traceCases?.length === 0
    : !!caseElement && !!traceCases?.some(item => item.id === caseElement.id))
  let cue: string | undefined
  if (!paused && !confirming) {
    if (step === 'part') cue = diagramVisible ? 'part' : 'diagram'
    if (step === 'port') cue = diagramVisible ? 'port' : 'diagram'
    if (step === 'use case' || step === 'verification') cue = diagramVisible ? 'add-case' : 'diagram'
    if (traceStep && !requirementsVisible) cue = 'requirements'
    if (step === 'requirement') cue = requirementsVisible ? 'add-requirement' : 'requirements'
    if (step === 'satisfaction') cue = diagramVisible ? 'satisfaction' : 'diagram'
    if (step === 'connection') {
      if (!diagramVisible || activeView !== null) cue = 'model-diagram'
      else if (sourceCard && elementsInView?.has(sourceCard.id)) cue = 'connection'
      else cue = 'connection-scope'
    }
    if (caseStep) {
      if (!diagramVisible || activeView !== null) cue = 'model-diagram'
      else if (caseElement?.id !== propertiesElement) cue = 'case-properties'
      else cue = caseStep
    }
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
      const project = await createProject(projectName, undefined, 'default', name === 'blank-project' ? undefined : { practice: name })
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

  function reviewTrace() {
    if (!practice || !model || !traceStep || !traceReady) return
    const updated = traceStep === 'trace-before' ? { ...practice, reviewedTraceGap: true }
      : { ...practice, reviewedTraceRevision: model.revision }
    try {
      sessionStorage.setItem(key, JSON.stringify(updated))
      setPractice(updated)
      setError('')
    } catch { setError('Allow window storage to remember the trace check, then try again.') }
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
    data-practice-step={paused ? undefined : step} data-practice-cue={cue} data-practice-case={caseStep && caseElement?.kind}>
    <div className="guided-tour-heading">
      <h2 tabIndex={-1} ref={heading}>{title}</h2>
      {owned && <button type="button" className="btn btn-xs"
        onClick={() => setPaused(!paused)}>{paused ? 'Resume lesson' : 'Pause lesson'}</button>}
    </div>
    {paused ? <p role="status">Lesson paused. Your practice model is still open.</p> : <>
      <div role="status" className="practice-lesson-instruction">
        {step === 'start' && (practice
          ? <p>Click <strong>Resume practice project</strong> below to return to the ventilation model.</p>
          : <p>Click <strong>Create practice project</strong> below to open {connection ? 'the ventilation design before its controls are wired' : satisfaction ? 'the ventilation requirements and use case'
            : verification ? 'the ventilation design and its airflow requirement'
            : context || requirements ? 'a modeled room ventilation system' : 'a blank room ventilation model'} in this tab.</p>)}
        {step === 'verify-project' && <p>{!matchingWindow || checked === false
          ? 'This tab cannot resume the original practice project. Start a fresh lesson or continue working outside the lesson.'
          : 'Checking the practice project…'}</p>}
        {step === 'open' && <p>Click <strong>Open lesson model</strong> below to open <strong>System.sysml</strong>.</p>}
        {cue === 'diagram' && <p>Click the <strong>Diagram</strong> tab above the workbench to see the model and its toolbar.</p>}
        {cue === 'model-diagram' && <p>Open <strong>System.sysml → Diagrams → Model diagram</strong> from the project map on the left.</p>}
        {cue === 'part' && <p>Open the cube menu <strong>Add model element</strong> above the canvas, then choose <strong>Structure → Add part</strong>. {satisfaction
          ? <>Add <strong>controller</strong> inside <strong>RoomVentilation</strong> alongside its fan.</>
          : <>Name the part <strong>fan</strong>. It moves fresh air into the room.</>}</p>}
        {cue === 'port' && <p>Click <strong>Open Add element</strong> below to add a port to <strong>{owner?.name}</strong>.
          In the dialog, enter <strong>{goal?.name}</strong> and use <strong>ControlCommandPort</strong> as its type.</p>}
        {cue === 'add-case' && <p>Click <strong>Open Add element</strong> below. Choose <strong>Usage</strong> and name the
          {verification ? ' verification case ' : ' use case '}<strong>{goal?.name}</strong>.</p>}
        {cue === 'case-properties' && <p>On the Model diagram, right-click <strong>{caseElement?.name}</strong> and choose <strong>Properties</strong>.</p>}
        {cue === 'subject' && <p>In <strong>Properties</strong>, under <strong>Use case participants</strong>, click <strong>Set subject</strong>.
          Enter <strong>installation</strong>, choose <strong>roomVentilation</strong> as the system part, then click <strong>Set subject</strong>.</p>}
        {cue === 'actor' && <p>In <strong>Properties</strong>, under <strong>Use case participants</strong>, click <strong>Add actor</strong>.
          Enter <strong>occupant</strong>, choose <strong>Occupant</strong> as the actor type, then click <strong>Add actor</strong>.</p>}
        {cue === 'objective' && <p>In <strong>Properties</strong>, click <strong>Add verification objective</strong>.
          Choose <strong>airflowTarget</strong> as the requirement, then click <strong>Add objective</strong>.</p>}
        {traceStep && !requirementsVisible && <p>Click <strong>Requirements</strong> above the workbench to check the <strong>airflowTarget</strong> trace.</p>}
        {traceStep && requirementsVisible && <p>Find <strong>airflowTarget</strong> in the table and read its <strong>Planned verification</strong> column.
          {traceStep === 'trace-before' ? <> It shows <strong>No linked case</strong>. Confirm the gap below.</>
            : <> It lists <strong>checkAirflow</strong>. Confirm the planned case below. The link records a check to perform. Actual airflow measurements provide evidence.</>}
          {' '}Scroll right if needed. If the column is hidden, enable <strong>Planned verification</strong> in <strong>Columns</strong>.</p>}
        {cue === 'requirements' && !traceStep && (satisfaction
          ? <p>Open <strong>Requirements</strong> to create the airflow target for this ventilation system.</p>
          : <p><strong>RoomVentilation</strong> defines the equipment that supplies fresh air.
            <strong> roomVentilation</strong> is a usage of that definition. Open <strong>Requirements</strong> to record airflow and sound limits.</p>)}
        {cue === 'add-requirement' && <p>On the left of the Requirements toolbar, click <strong>Add requirement</strong> (the plus icon).
          {satisfaction ? <> Choose <strong>Usage</strong>, name it <strong>airflowTarget</strong>, and set its type to <strong>MinimumAirflow</strong>.</>
            : <> Name it <strong>{goal?.name}</strong>. In <strong>Documentation</strong>, state what to measure, the limit with units, and when to check it.</>}</p>}
        {cue === 'satisfaction' && <p>In the <strong>System</strong> Model diagram, right-click <strong>roomVentilation</strong>.
          Choose <strong>Relationships → Satisfies requirement…</strong>, select <strong>airflowTarget</strong>, then create the link.</p>}
        {cue === 'connection-scope' && <p>Above the Model diagram, open <strong>Model scope</strong> and choose <strong>RoomVentilation</strong> to see its controller and fan.</p>}
        {cue === 'connection' && <p>Right-click <strong>controller</strong> on the diagram and choose <strong>Relationships → Connect ports…</strong>.
          Name the connection <strong>{connection?.name}</strong>, select <strong>controller.commandOut</strong> and <strong>fan.commandIn</strong>,
          then click <strong>Create connection</strong>.</p>}
        {cue === 'new-view' && <p>Click <strong>+</strong> next to <strong>Diagram view</strong> above the canvas.
          A saved view remembers which elements to show and where to draw them.</p>}
        {cue === 'create-view' && <p>Below the toolbar, set <strong>Model scope</strong> to <strong>{scope?.name ?? 'System'}</strong>,
          then click <strong>Create view</strong>.</p>}
        {cue === 'view-settings' && <p>Open <strong>Diagram actions</strong> (the three dots) in the toolbar above the canvas.
          Click <strong>Layout properties</strong> to open the settings on the left.</p>}
        {cue === 'name-view' && <p>In the panel on the left, check that <strong>Layout target</strong> shows <strong>Whole view</strong>.
          In <strong>View title</strong>, type <strong>{viewTitle}</strong>.</p>}
        {cue === 'save-view' && <p>In the toolbar above the canvas, click the disk icon <strong>Save views</strong> when it becomes available.</p>}
        {step === 'reopen' && <p>Click <strong>Reopen saved view</strong> below. When <strong>{viewTitle}</strong> opens, check that
          {connection ? ' fanCommand still joins the two ports.' : satisfaction ? ' the satisfaction link still reaches airflowTarget.' :
            context ? ' the use case, system and occupant are there.' : verification ? ' the verification link still reaches airflowTarget.' :
            requirements ? ' both requirements are there.' : <> <strong>fan</strong> is there.</>}</p>}
        {step === 'validate' && <p>The saved model and view reopened. Click <strong>Validate saved project</strong> below to open the checker.</p>}
        {step === 'complete' && <p><strong>Lesson complete.</strong> The saved {connection ? 'ports and connection' : satisfaction ? 'architecture and satisfaction link' :
          context ? 'use case and participants' : verification ? 'verification objective and link' : requirements ? 'requirements' : 'fan part'} and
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
        {goal && (step === 'part' || cue === 'port' || cue === 'add-case') &&
          <button type="button" className="btn btn-xs" disabled={!writable || !owner}
            data-practice-target={cue === 'port' ? 'add-port' : cue}
            data-practice-active={(cue === 'port' || cue === 'add-case') && writable && !!owner || undefined}
            onClick={() => { if (owner) onAddElement(owner.id, goal.kind) }}>Open Add element</button>}
        {traceStep && requirementsVisible && <button type="button" className="btn btn-xs btn-primary" disabled={!traceReady}
          data-practice-target={traceStep} data-practice-active={traceReady || undefined} onClick={reviewTrace}>
          {traceStep === 'trace-before' ? 'Confirm no linked case' : 'Confirm planned case'}</button>}
        {cue === 'view-settings' && <button type="button" className="btn btn-xs" disabled={busy}
          onClick={onViewSettings}>Open Diagram settings</button>}
        {step === 'reopen' && <button type="button" className="btn btn-xs btn-primary" disabled={!writable}
          data-practice-target="reopen" data-practice-active={writable || undefined}
          onClick={reopen}>Reopen saved view</button>}
        {step === 'validate' && <button type="button" className="btn btn-xs btn-primary"
          data-practice-target="validate" data-practice-active={!validating || undefined}
          onClick={() => setValidating(true)}>Validate saved project</button>}
        {step === 'complete' && nextLesson && <a className="btn btn-xs" href={practiceLessonHref(nextLesson)} target="_blank" rel="noopener">
          Next lesson: {practiceLesson(nextLesson).title}
        </a>}
        <button type="button" className="btn btn-xs" onClick={onGuide}>Read lesson guide</button>
      </div>
    </>}
    {owned && <div className="practice-lesson-exit">
      <p id={exitHint} className="form-hint">{pending
        ? 'Save or discard your unsaved changes before reopening or ending the lesson.'
        : 'Closing the guide keeps your practice project.'}</p>
      <div className="guided-tour-actions">
        <a className="btn btn-xs" href={practiceLessonHref(name)} target="_blank" rel="noopener"
          aria-label="Restart lesson in a new tab">Restart lesson</a>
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

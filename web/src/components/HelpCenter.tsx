import { createContext, useContext, useEffect, useId, useMemo, useRef, useState } from 'react'
import { CircleHelp, X } from 'lucide-react'
import { appPath } from '../appPath'
import { firstProject, practiceLesson, practiceLessonHref, requirementsPractice } from '../blankProjectLesson'
import { helpLink, helpTopics, renderDocumentation, renderHelpChapter } from '../documentationMarkdown'
import Modal from './Modal'
import './HelpCenter.css'

export const OpenGuide = createContext<(topic?: string) => void>(() => {})
export const gettingStartedTopic = 'getting-started'

type Topic = ReturnType<typeof helpTopics>[number]
const guideGroups = new Map([
  ['getting-started', 'Start here'],
  ['name-model-files-and-packages', 'Workbench'],
  ['create-elements-and-connections', 'Model editing'],
  ['review-diagram-changes', 'Diagrams and review'],
  ['configure-a-project', 'Project setup and validation'],
  ['sign-in-to-hosted-skyview', 'Hosted operation'],
])
const practiceChapterStarts = [
  ['context', 'Start system context lesson'],
  ['architecture', 'Start architecture lesson'],
  ['detailed-design', 'Start detailed design lesson'],
  ['verification', 'Start verification lesson'],
] as const
const guideFigures = new Map([
  [gettingStartedTopic, {
    file: 'beta-1-workbench.jpg',
    alt: 'SkyView displays a system diagram and its SysML source side by side.',
    caption: 'SkyView v1.0.0-beta.1 workbench',
  }],
  [firstProject.topic, {
    file: 'first-project.jpg',
    alt: 'The System diagram shows the newly created fan part.',
    caption: 'Room ventilation',
  }],
  [requirementsPractice.topic, {
    file: 'requirements.jpg',
    alt: 'The System diagram shows MinimumAirflow and MaximumSoundLevel.',
    caption: 'Ventilation requirements',
  }],
  [practiceLesson('context').topic, {
    file: 'context.jpg',
    alt: 'The System diagram shows the requestFreshAir use case with its occupant and installation.',
    caption: 'Ventilation system context',
  }],
  [practiceLesson('architecture').topic, {
    file: 'architecture.jpg',
    alt: 'The ventilation equipment is linked to the airflowTarget requirement.',
    caption: 'Ventilation architecture',
  }],
  [practiceLesson('detailed-design').topic, {
    file: 'detailed-design.jpg',
    alt: 'The fanCommand connection joins the controller and fan at their command ports.',
    caption: 'Fan control wiring',
  }],
  [practiceLesson('verification').topic, {
    file: 'verification.jpg',
    alt: 'The System diagram shows the checkAirflow verification case and the airflowTarget requirement.',
    caption: 'Airflow verification',
  }],
])
let guideRequest: Promise<Topic[]> | undefined

function useGuide() {
  const [topics, setTopics] = useState<Topic[]>()
  const [error, setError] = useState(false)
  const [attempt, retry] = useState(0)
  useEffect(() => {
    let active = true
    guideRequest ??= fetch(appPath('/api/help')).then(async response => {
      if (!response.ok || !response.headers.get('content-type')?.startsWith('text/plain')) {
        throw new Error('Guide unavailable')
      }
      return helpTopics(await response.text())
    }).catch(error => {
      guideRequest = undefined
      throw error
    })
    guideRequest.then(
      data => { if (active) setTopics(data) },
      () => { if (active) setError(true) },
    )
    return () => { active = false }
  }, [attempt])
  return { topics, error, retry: () => { setError(false); retry(value => value + 1) } }
}

export function UserGuide({ initialTopic, version, onStartTour, onClose }: {
  initialTopic: string
  version?: string
  onStartTour?: () => void
  onClose: () => void
}) {
  const { topics, error, retry } = useGuide()
  const [selected, setSelected] = useState(initialTopic)
  const [query, setQuery] = useState('')
  const heading = useRef<HTMLHeadingElement>(null)
  const navigation = useRef<HTMLElement>(null)
  const reader = useRef<HTMLElement>(null)
  const moveFocus = useRef(false)
  const terms = query.toLowerCase().trim().split(/\s+/).filter(Boolean)
  const filtering = terms.length > 0
  const groups: { title: string; topics: Topic[] }[] = []
  for (const topic of topics ?? []) {
    const title = guideGroups.get(topic.id)
    if (title || groups.length === 0) groups.push({ title: title ?? 'Start here', topics: [] })
    const text = (topic.title + ' ' + topic.body).toLowerCase()
    if (terms.every(term => text.includes(term))) groups.at(-1)?.topics.push(topic)
  }
  const matches = groups.flatMap(group => group.topics)
  const current = matches.find(topic => topic.id === selected) ?? matches[0]
  const currentHTML = useMemo(() => current ? renderHelpChapter(current.body) : '', [current])
  const practiceStart = practiceChapterStarts.find(([name]) => current?.id === practiceLesson(name).topic)
  const figure = current && guideFigures.get(current.id)

  useEffect(() => {
    if (reader.current) reader.current.scrollTop = 0
    if (!moveFocus.current) return
    moveFocus.current = false
    heading.current?.focus({ preventScroll: true })
  }, [current?.id])

  useEffect(() => {
    const nav = navigation.current
    if (!nav) return
    const revealCurrent = () => {
      const active = nav.querySelector('[aria-current="page"]')
      if (!active) return
      const bounds = nav.getBoundingClientRect()
      const row = active.getBoundingClientRect()
      if (row.top < bounds.top || row.bottom > bounds.bottom) {
        nav.scrollTop += row.top - bounds.top - (bounds.height - row.height) / 2
      }
    }
    revealCurrent()
    window.addEventListener('resize', revealCurrent)
    return () => window.removeEventListener('resize', revealCurrent)
  }, [current?.id, filtering])

  function choose(id: string) {
    if (id === current?.id) {
      if (reader.current) reader.current.scrollTop = 0
      heading.current?.focus({ preventScroll: true })
    } else moveFocus.current = true
    setQuery('')
    setSelected(id)
  }

  return <Modal title="SkyView user guide" subtitle={version} wide className="help-guide" onClose={onClose}>
    <div className="help-guide-search">
      <input type="search" className="input" aria-label="Search the user guide" placeholder="Search the user guide…"
        value={query} onChange={event => setQuery(event.target.value)} />
    </div>
    {error ? <div className="help-guide-status" role="status">User guide unavailable. <button className="btn btn-xs" onClick={retry}>Retry</button></div>
      : !topics ? <p className="help-guide-status" role="status">Loading the user guide…</p>
        : !current ? <p className="help-guide-status" role="status">No matching help topics.</p> : <div className="help-guide-layout">
          <nav ref={navigation} aria-label="Help topics">
            {groups.filter(group => group.topics.length > 0).map(group => <div className="help-guide-group" key={group.title}>
              <h3>{group.title}</h3>
              {group.topics.map(topic => <button type="button" key={topic.id}
                aria-current={topic.id === current.id ? 'page' : undefined} onClick={() => choose(topic.id)}>{topic.title}</button>)}
            </div>)}
          </nav>
          <article ref={reader} className="help-guide-topic" onClick={event => {
            if (!(event.target instanceof Element)) return
            const href = event.target.closest('a')?.getAttribute('href')
            const id = href && helpLink(href)
            if (!id || !topics?.some(topic => topic.id === id)) return
            event.preventDefault()
            choose(id)
          }}>
            <div className="help-guide-content">
              <h3 ref={heading} tabIndex={-1}>{current.title}</h3>
              {(current.id === gettingStartedTopic || current.id === firstProject.topic || current.id === requirementsPractice.topic) && <div className="help-guide-actions">
                {current.id !== requirementsPractice.topic &&
                  <a className="btn btn-primary" href={practiceLessonHref('blank-project')} target="_blank" rel="noopener">
                    Start blank-project lesson
                  </a>}
                {current.id !== firstProject.topic &&
                  <a className={current.id === requirementsPractice.topic ? 'btn btn-primary' : 'btn'}
                    href={practiceLessonHref('requirements')} target="_blank" rel="noopener">Start requirements lesson</a>}
                {current.id === gettingStartedTopic && onStartTour && <button type="button" className="btn"
                  onClick={onStartTour}>Open guided tour</button>}
              </div>}
              {practiceStart && <div className="help-guide-actions">
                <a className="btn btn-primary" href={practiceLessonHref(practiceStart[0])} target="_blank" rel="noopener">
                  {practiceStart[1]}
                </a>
              </div>}
              {figure && <figure className="help-guide-figure">
                <img src={appPath('/help/' + figure.file)} width={1600} height={900} alt={figure.alt} />
                <figcaption>{figure.caption}</figcaption>
              </figure>}
              <div className="element-doc-preview" dangerouslySetInnerHTML={{ __html: currentHTML }} />
            </div>
          </article>
        </div>}
  </Modal>
}

export function ContextHelp({ label, topic }: { label: string; topic: string }) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const popup = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)
  function close() {
    popup.current?.hidePopover()
    setOpen(false)
    trigger.current?.focus()
  }
  return <div className="context-help" onKeyDown={event => {
    if (event.key !== 'Escape' || !popup.current?.matches(':popover-open')) return
    event.preventDefault()
    event.stopPropagation()
    close()
  }}>
    <button ref={trigger} type="button" className="icon-button context-help-button"
      aria-label={'Help for ' + label} title={'Help for ' + label} popoverTarget={id}
      aria-controls={id} aria-expanded={open}>
      <CircleHelp size={14} aria-hidden="true" />
    </button>
    <div id={id} ref={popup} popover="auto" className="context-help-popover" role="region" aria-label={label + ' help'}
      onToggle={event => setOpen(event.newState === 'open')}
      onBeforeToggle={event => {
        if (event.newState !== 'open' || !trigger.current) return
        const bounds = trigger.current.getBoundingClientRect()
        const popup = event.currentTarget
        const width = Math.min(340, window.innerWidth - 16)
        const above = window.innerHeight - bounds.bottom < 210 && bounds.top > window.innerHeight - bounds.bottom
        popup.style.width = width + 'px'
        popup.style.left = Math.max(8, Math.min(bounds.left, window.innerWidth - width - 8)) + 'px'
        popup.style.top = above ? 'auto' : bounds.bottom + 5 + 'px'
        popup.style.bottom = above ? window.innerHeight - bounds.top + 5 + 'px' : 'auto'
        popup.style.maxHeight = Math.max(0, (above ? bounds.top : window.innerHeight - bounds.bottom) - 13) + 'px'
      }}>
      {open && <ContextHelpContent label={label} topic={topic} onGuide={close} />}
    </div>
  </div>
}

export function HelpLabel({ label, topic, htmlFor }: { label: string; topic: string; htmlFor: string }) {
  return <div className="context-help-label">
    <label className="field-label" htmlFor={htmlFor}>{label}</label>
    <ContextHelp label={label} topic={topic} />
  </div>
}

function ContextHelpContent({ label, topic, onGuide }: { label: string; topic: string; onGuide: () => void }) {
  const openGuide = useContext(OpenGuide)
  const { topics, error } = useGuide()
  const content = topics?.find(entry => entry.id === topic)
  return <>
    <strong>{label}</strong>
    {content ? <div className="element-doc-preview" dangerouslySetInnerHTML={{ __html: renderDocumentation(content.summary) }} />
      : <p role="status">{error || topics ? 'Help is unavailable.' : 'Loading help…'}</p>}
    <button className="btn btn-xs" type="button" onClick={() => { onGuide(); openGuide(topic) }}>Read in user guide</button>
  </>
}

export const tourSteps = [
  { title: 'Choose a practice project', topic: 'open-a-project', action: 'example',
    instruction: 'Open the read-only Inverted pendulum example. Its System overall diagram is the starting point for the tour.' },
  { title: 'Explore the system', topic: 'navigate-the-model', action: 'diagram',
    instruction: 'In Diagram, select a box to see its properties. Double-click a subsystem to explore its view, or select a view in the project tree.' },
  { title: 'Create a part and connect it', topic: 'create-elements-and-connections', action: 'duplicate',
    instruction: 'In an editable copy of the example, use the canvas menu to add two sibling parts. Right-click each part to add a port, then use Connect ports on the first part.' },
  { title: 'Arrange a diagram', topic: 'arrange-and-save-views', action: 'diagram',
    instruction: 'Find the arrow next to Auto layout to choose a direction. In an editable view, try locking a box and moving a connector label. View layout saves separately from model edits.' },
  { title: 'Follow a SysML reference', topic: 'navigate-the-model', action: 'split',
    instruction: 'Open Split and select a diagram element to locate its declaration. In Code, right-click a named symbol and choose Go to definition or Find all references.' },
  { title: 'Review model diagnostics', topic: 'validate-the-model', action: 'requirements',
    instruction: 'Open Issues for diagnostic messages and go to Requirements to see coverage. Project actions also offers Validate project for a check across the saved files.' },
  { title: 'Review project settings and Git', topic: 'work-with-git', action: 'settings',
    instruction: 'Open Project settings to inspect the standards bundle. The guide explains how to work in a Git checkout or import a Git snapshot for review.' },
] as const

const tourStorageKey = (account: string) => 'skyview-tour:' + JSON.stringify([appPath('/'), account])

type TourPreference = { enabled: boolean; revision: string }
type TourMode = 'automatic' | 'manual' | typeof gettingStartedTopic
type TourProgress = { revision: string; mode: TourMode; step: number | 'closed' }

function savedTourProgress(key: string): TourProgress | undefined {
  let saved: string | null
  try { saved = window.sessionStorage.getItem(key) }
  catch { return undefined }
  if (!saved) return undefined
  const separator = saved.indexOf(':')
  if (separator < 0) return undefined
  const prefix = saved.slice(0, separator)
  const mode = prefix === 'manual' || prefix === gettingStartedTopic ? prefix : 'automatic'
  const revision = mode === 'automatic' ? prefix : ''
  const value = saved.slice(separator + 1)
  if (value === 'closed') return { revision, mode, step: value }
  const step = Number(value)
  if (value && Number.isInteger(step) && step >= 0 && step < tourSteps.length) return { revision, mode, step }
}

export function useGuidedTour(account: string | undefined) {
  const [preference, setPreference] = useState<{ key: string; value: TourPreference }>()
  const [progress, setProgress] = useState<TourProgress & { key: string }>()
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const key = tourStorageKey(account ?? '')
  const changeKey = key + ':preference-change'
  const settings = preference?.key === key ? preference.value : undefined
  const revision = settings?.revision ?? ''

  useEffect(() => {
    if (account === undefined) return
    let active: AbortController | undefined
    function load() {
      active?.abort()
      const request = new AbortController()
      active = request
      setError('')
      fetch(appPath('/api/help/tour'), { signal: request.signal, cache: 'no-store' }).then(async response => {
        if (!response.ok) throw new Error('Tour preference unavailable')
        const value = await response.json() as TourPreference
        if (!request.signal.aborted) setPreference({ key, value })
      }).catch(() => {
        if (!request.signal.aborted) setError('Could not load your tour preference.')
      })
    }
    function preferenceChanged(event: StorageEvent) {
      if (event.key === changeKey) load()
    }
    window.addEventListener('storage', preferenceChanged)
    load()
    return () => {
      active?.abort()
      window.removeEventListener('storage', preferenceChanged)
    }
  }, [account, changeKey, key])

  function remember(step: TourProgress['step'], mode: TourMode = 'automatic', forRevision = revision) {
    setProgress({ key, revision: forRevision, mode, step })
    // Manual replay is local to this window and survives navigation without the account preference revision.
    const prefix = mode === 'automatic' ? forRevision : mode
    try { window.sessionStorage.setItem(key, prefix + ':' + step) }
    catch { /* The open window still keeps its progress in memory. */ }
  }

  async function setEnabled(enabled: boolean) {
    if (saving || account === undefined) return
    setError('')
    setSaving(true)
    try {
      const response = await fetch(appPath('/api/help/tour'), {
        method: 'PUT', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ enabled }),
      })
      if (!response.ok) throw new Error('Tour preference unavailable')
      const value = await response.json() as TourPreference
      setPreference({ key, value })
      remember(enabled ? 0 : 'closed', 'automatic', value.revision)
      // Other tabs refresh from the account store rather than reading a local setting.
      try { window.localStorage.setItem(changeKey, value.revision) }
      catch { /* A fresh window can still load the saved preference. */ }
    } catch {
      setError('Could not save your tour preference.')
    } finally {
      setSaving(false)
    }
  }

  const remembered = progress?.key === key ? progress : account === undefined ? undefined : savedTourProgress(key)
  const current = remembered && (remembered.mode !== 'automatic' || remembered.revision === settings?.revision)
    ? remembered : undefined
  const mode = current?.mode ?? 'automatic'
  const close = () => remember('closed', settings ? 'automatic' : mode)
  return {
    visible: current?.step !== 'closed' && (current !== undefined || settings?.enabled === true),
    step: typeof current?.step === 'number' ? current.step : null,
    returnToGettingStarted: mode === gettingStartedTopic,
    onReplay: (fromGuide = false) => { if (account !== undefined) remember(0, fromGuide ? gettingStartedTopic : 'manual') },
    onStep: (step: number) => remember(step, mode),
    onClose: close,
    onOptOut: () => mode !== 'automatic' || settings?.enabled === false ? close() : void setEnabled(false),
    savingPreference: saving,
    preferenceError: error,
    autoShow: account === undefined ? undefined : { enabled: settings?.enabled, saving, error, setEnabled },
  }
}

export function GuidedTour({ step, action, onStep, onClose, onOptOut, returnToGettingStarted, savingPreference, preferenceError }: {
  step: number | null
  returnToGettingStarted?: boolean
  action?: { label: string; disabled?: boolean; run: (trigger: HTMLElement) => void }
  onStep: (step: number) => void
  onClose: () => void
  onOptOut: () => void
  savingPreference: boolean
  preferenceError: string
}) {
  const heading = useRef<HTMLHeadingElement>(null)
  const openGuide = useContext(OpenGuide)
  const current = step === null ? undefined : tourSteps[step]
  useEffect(() => { if (step !== null) heading.current?.focus() }, [step, returnToGettingStarted])
  return <section className="guided-tour" aria-label="SkyView guided tour" onKeyDown={event => {
    if (event.key !== 'Escape') return
    event.stopPropagation()
    onClose()
  }}>
    <div className="guided-tour-heading">
      <h2 tabIndex={-1} ref={heading}>{current?.title ?? 'Explore SkyView'}</h2>
      <button type="button" className="icon-button" aria-label="Close guided tour" onClick={onClose}><X size={15} /></button>
    </div>
    <p>{current?.instruction ?? 'Try the main workbench tools in a bundled example. You can reopen this tour from Help.'}</p>
    {step === null || !current ? <div className="guided-tour-actions">
      <button type="button" className="btn btn-xs" disabled={savingPreference} onClick={onOptOut}>Skip</button>
      <button type="button" className="btn btn-xs btn-primary" onClick={() => onStep(0)}>Start guided tour</button>
    </div> : <>
      <div className="guided-tour-links">
        {action && <button type="button" className="btn btn-xs" disabled={action.disabled}
          onClick={event => action.run(event.currentTarget)}>{action.label}</button>}
        <button type="button" className="btn btn-xs" onClick={() => openGuide(current.topic)}>Read guide</button>
        {returnToGettingStarted && <button type="button" className="btn btn-xs"
          onClick={() => openGuide(gettingStartedTopic)}>Back to Getting started</button>}
      </div>
      <div className="guided-tour-actions">
        <span aria-label={`Step ${step + 1} of ${tourSteps.length}`}>{step + 1} / {tourSteps.length}</span>
        <button type="button" className="btn btn-xs" disabled={step === 0} onClick={() => onStep(step - 1)}>Back</button>
        <button type="button" className="btn btn-xs btn-primary" disabled={savingPreference && step === tourSteps.length - 1}
          onClick={() => step === tourSteps.length - 1 ? onOptOut() : onStep(step + 1)}>
          {step === tourSteps.length - 1 ? 'Finish' : 'Next'}
        </button>
      </div>
    </>}
    {preferenceError && <p role="status">{preferenceError}</p>}
  </section>
}

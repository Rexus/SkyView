import { createContext, useContext, useEffect, useId, useRef, useState } from 'react'
import { CircleHelp, X } from 'lucide-react'
import { appPath } from '../appPath'
import { helpLink, helpTopics, renderDocumentation } from '../documentationMarkdown'
import Modal from './Modal'
import './HelpCenter.css'

export const OpenGuide = createContext<(topic?: string) => void>(() => {})

type Topic = ReturnType<typeof helpTopics>[number]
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

export function UserGuide({ initialTopic, version, onClose }: {
  initialTopic: string
  version?: string
  onClose: () => void
}) {
  const { topics, error, retry } = useGuide()
  const [selected, setSelected] = useState(initialTopic)
  const [query, setQuery] = useState('')
  const heading = useRef<HTMLHeadingElement>(null)
  const moveFocus = useRef(false)
  const terms = query.toLowerCase().trim().split(/\s+/).filter(Boolean)
  const matches = topics?.filter(topic => {
    const text = (topic.title + ' ' + topic.body).toLowerCase()
    return terms.every(term => text.includes(term))
  })
  const current = matches?.find(topic => topic.id === selected) ?? matches?.[0]
  useEffect(() => {
    if (!moveFocus.current) return
    moveFocus.current = false
    heading.current?.focus()
  }, [current?.id])

  function choose(id: string) {
    if (id === current?.id) heading.current?.focus()
    else moveFocus.current = true
    setQuery('')
    setSelected(id)
  }

  return <Modal title="SkyView user guide" subtitle={version} wide className="help-guide" onClose={onClose}>
    <input type="search" className="input" aria-label="Search the user guide" placeholder="Search the user guide…"
      value={query} onChange={event => setQuery(event.target.value)} />
    {error ? <div role="status">User guide unavailable. <button className="btn btn-xs" onClick={retry}>Retry</button></div>
      : !matches ? <p role="status">Loading the user guide…</p>
        : !current ? <p role="status">No matching help topics.</p> : <div className="help-guide-layout">
          <nav aria-label="Help topics">
            {matches.map(topic => <button type="button" key={topic.id}
              aria-current={topic.id === current.id ? 'page' : undefined} onClick={() => choose(topic.id)}>{topic.title}</button>)}
          </nav>
          <article className="help-guide-topic" onClick={event => {
            if (!(event.target instanceof Element)) return
            const href = event.target.closest('a')?.getAttribute('href')
            const id = href && helpLink(href)
            if (!id || !topics?.some(topic => topic.id === id)) return
            event.preventDefault()
            choose(id)
          }}>
            <h3 ref={heading} tabIndex={-1}>{current.title}</h3>
            <div className="element-doc-preview" dangerouslySetInnerHTML={{ __html: renderDocumentation(current.body) }} />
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
type TourProgress = { revision: string; step: number | 'closed' }

function savedTourStep(key: string, revision: string) {
  let saved: string | null
  try { saved = window.sessionStorage.getItem(key) }
  catch { return null }
  if (!saved) return null
  const separator = saved.indexOf(':')
  const storedRevision = separator < 0 ? '' : saved.slice(0, separator)
  if (storedRevision !== revision) return null
  const value = saved.slice(separator + 1)
  if (value === 'closed') return value
  const step = Number(value)
  return value && Number.isInteger(step) && step >= 0 && step < tourSteps.length ? step : null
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

  function remember(step: TourProgress['step'], forRevision = revision) {
    setProgress({ key, revision: forRevision, step })
    try { window.sessionStorage.setItem(key, forRevision + ':' + step) }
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
      remember(enabled ? 0 : 'closed', value.revision)
      // Other tabs refresh from the account store rather than reading a local setting.
      try { window.localStorage.setItem(changeKey, value.revision) }
      catch { /* A fresh window can still load the saved preference. */ }
    } catch {
      setError('Could not save your tour preference.')
    } finally {
      setSaving(false)
    }
  }

  const current = progress?.key === key && progress.revision === revision
    ? progress.step : settings ? savedTourStep(key, revision) : null
  return {
    visible: current !== 'closed' && (current !== null || settings?.enabled === true),
    step: typeof current === 'number' ? current : null,
    onStep: (step: number) => remember(step),
    onClose: () => remember('closed'),
    onOptOut: () => settings?.enabled === false ? remember('closed') : void setEnabled(false),
    savingPreference: saving,
    preferenceError: error,
    autoShow: account === undefined ? undefined : { enabled: settings?.enabled, saving, error, setEnabled },
  }
}

export function GuidedTour({ step, action, onStep, onClose, onOptOut, savingPreference, preferenceError }: {
  step: number | null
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
  useEffect(() => { if (step !== null) heading.current?.focus() }, [step])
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

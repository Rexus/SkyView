import { useEffect, useState } from 'react'
import { ArrowUpRight, Compass } from 'lucide-react'
import {
  getAssistancePreferences, getEngineeringOverview, guidanceLevel,
  type AssistanceDiscipline, type AssistancePreferences, type EngineeringArtifact, type EngineeringOverviewState,
  type EngineeringSelection,
} from '../engineeringAssistance'
import Modal from './Modal'
import './EngineeringHelp.css'

const groups = [
  { kind: 'view', heading: 'Saved views' },
  { kind: 'stakeholder', heading: 'Stakeholders' },
  { kind: 'context', heading: 'System context' },
  { kind: 'requirement', heading: 'Requirements' },
  { kind: 'function', heading: 'Functions' },
  { kind: 'architecture', heading: 'Architecture' },
  { kind: 'verification', heading: 'Verification' },
]

const guidance: Record<string, { discipline: AssistanceDiscipline; next: string; tip: string }> = {
  view: { discipline: 'diagramming', next: 'context', tip: 'Use saved views to explore the system boundary and selected details.' },
  stakeholder: { discipline: 'methodology', next: 'context', tip: 'Review how the system boundary addresses stakeholder concerns.' },
  context: { discipline: 'methodology', next: 'requirement', tip: 'Review requirements against the system boundary and its external interactions.' },
  requirement: { discipline: 'requirements', next: 'verification', tip: 'Check which verification cases can provide evidence for requirements.' },
  function: { discipline: 'architecture', next: 'architecture', tip: 'Review the model elements responsible for realizing these functions.' },
  architecture: { discipline: 'architecture', next: 'function', tip: 'Compare the architecture with the functions it needs to perform.' },
  verification: { discipline: 'verification', next: 'requirement', tip: 'Check the requirements and expected results that drive verification.' },
}
const projectGuidance = {
  discipline: 'methodology',
  next: 'view',
  tip: 'Start with System overall or a model of the system boundary.',
} as const

const namingExamples: Record<string, string> = {
  'pascal-case': 'PressureSensor',
  'camel-case': 'pressureSensor',
  'snake-case': 'pressure_sensor',
  'kebab-case': 'pressure-sensor',
}

export default function EngineeringOverview({ project, currentFile, currentLine, currentView, selection, onOpen, onViewModel, onClose }: {
  project: string
  currentFile?: string
  currentLine?: number
  currentView?: string | null
  selection?: EngineeringSelection
  onOpen: (artifact: EngineeringArtifact) => void
  onViewModel?: (artifact: EngineeringArtifact) => void
  onClose: () => void
}) {
  const [overview, setOverview] = useState<EngineeringOverviewState>()
  const [settings, setSettings] = useState<AssistancePreferences>()
  const [error, setError] = useState('')
  const [settingsError, setSettingsError] = useState(false)
  const [attempt, setAttempt] = useState(0)
  useEffect(() => {
    const request = new AbortController()
    let timer: number | undefined
    let waiting = true
    let checking = false
    async function load() {
      if (!waiting || checking || document.hidden || request.signal.aborted) return
      window.clearTimeout(timer)
      checking = true
      try {
        const result = await getEngineeringOverview(project, request.signal)
        if (request.signal.aborted) return
        setOverview(result)
        waiting = result.state === 'pending'
      } catch (error) {
        waiting = false
        if (!request.signal.aborted) setError(error instanceof Error ? error.message : 'Engineering overview is unavailable.')
      } finally {
        checking = false
        if (waiting && !document.hidden && !request.signal.aborted) timer = window.setTimeout(load, 4000)
      }
    }
    const visibilityChanged = () => {
      if (document.hidden) window.clearTimeout(timer)
      else void load()
    }
    document.addEventListener('visibilitychange', visibilityChanged)
    void load()
    getAssistancePreferences(request.signal).then(result => {
      if (!request.signal.aborted) setSettings(result.settings)
    }).catch(() => {
      if (!request.signal.aborted) setSettingsError(true)
    })
    return () => {
      request.abort()
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', visibilityChanged)
    }
  }, [project, attempt])
  const refresh = () => {
    setOverview(undefined)
    setSettings(undefined)
    setError('')
    setSettingsError(false)
    setAttempt(value => value + 1)
  }

  const artifacts = overview?.artifacts ?? []
  const selected = selection
    ? artifacts.find(item => item.file === selection.file && item.qualifiedName === selection.qualifiedName)
    : artifacts.find(item => item.file === currentFile && currentLine !== undefined && item.line === currentLine)
  const focus = selected
    ?? artifacts.find(item => item.file === currentFile && !!currentView && item.view === currentView)
  const context = (focus && guidance[focus.kind]) || projectGuidance
  const level = overview?.profile.available === false ? 'off' : guidanceLevel(settings, context.discipline)
  const related = selected && artifacts.filter(item => item.id !== selected.id && selection?.related.some(peer =>
    item.file === peer.file && item.qualifiedName === peer.qualifiedName))
  const next = focus
    ? related?.find(item => item.kind === context.next) ?? related?.[0]
    : artifacts.find(item => item.view === 'system-overall') ?? artifacts.find(item => item.kind === context.next)
  const namingCategory = selection?.namingCategory ?? 'files'
  const naming = overview?.naming?.[namingCategory]
  const example = naming && namingExamples[naming.style]
  const profileName = overview?.profile.id === 'unrestricted' ? 'Unrestricted SysML' : overview?.profile.id
  const parts = groups.map(group => ({ ...group, entries: artifacts.filter(item => item.kind === group.kind) }))
  const other = artifacts.filter(item => !groups.some(group => group.kind === item.kind))
  if (other.length) parts.push({ kind: 'other', heading: 'Other model artifacts', entries: other })

  return <Modal title="Engineering overview" subtitle={profileName} icon={<Compass size={17} />} wide className="engineering-overview"
    onClose={onClose} footer={<button className="btn" type="button" onClick={refresh}>Refresh overview</button>}>
    {error ? <p className="form-error" role="alert">{error}</p> : <>
      {overview?.profile.available === false && <p className="form-hint" role="status">This methodology profile is unavailable in this installation.</p>}
      {!overview && <p className="form-hint" role="status">Loading the model overview…</p>}
      {overview?.state === 'pending' && <p className="form-hint" role="status">The overview is waiting for the saved model index.</p>}
      {overview?.state === 'partial' && <p className="form-hint" role="status">Some saved model artifacts are unavailable. Refresh to check again.</p>}
      {settingsError && <p className="form-hint" role="status">Assistance settings are unavailable.</p>}
      {overview && level !== 'off' && <section className="engineering-guidance" aria-label="Contextual guidance">
        {level === 'guided' && <h3>{focus ? `Working with ${focus.name}` : 'Where to start'}</h3>}
        <p>{context.tip}</p>
        {example && <p className="form-hint">This project {naming?.enforcement === 'enforced' ? 'requires' : 'recommends'} names like{' '}
          <code>{example}</code> for {namingCategory === 'files' ? 'model files' : namingCategory}.</p>}
        {level === 'guided' && next && <button className="btn btn-xs" type="button" onClick={() => onOpen(next)}>
          Review {next.name}
        </button>}
      </section>}
      {overview?.state === 'ready' && !artifacts.length && <p className="form-hint">The saved model has no artifacts to show here.</p>}
      {parts.filter(part => part.entries.length).map(part => <section className="engineering-artifacts" key={part.kind} aria-label={part.heading}>
        <h3>{part.heading}</h3>
        <ul>{part.entries.map(artifact => <li key={artifact.id}>
          <button type="button" className="engineering-artifact" onClick={() => onOpen(artifact)}
            aria-label={`Open ${artifact.name} in ${artifact.file}`}>
            <span><strong>{artifact.name}</strong><small>{artifact.file}{artifact.line ? `:${artifact.line}` : ''}</small></span>
            <ArrowUpRight size={14} aria-hidden="true" />
          </button>
          {onViewModel && artifact.qualifiedName && <button className="btn btn-xs" type="button" onClick={() => onViewModel(artifact)}
            aria-label={`Open ${artifact.name} in Model diagram`}>Model diagram</button>}
        </li>)}</ul>
      </section>)}
    </>}
  </Modal>
}

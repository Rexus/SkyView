import { useEffect, useRef, useState, type FormEvent } from 'react'
import { SlidersHorizontal } from 'lucide-react'
import {
  assistanceDisciplines, assistanceModes, getAssistancePreferences, saveAssistancePreferences,
  type AssistanceDiscipline, type AssistanceLevel, type AssistanceMode, type AssistancePreferences, type AssistanceState,
} from '../engineeringAssistance'
import { ProjectRequestError } from '../projects'
import Modal from './Modal'
import './EngineeringHelp.css'

const disciplines = Object.keys(assistanceDisciplines) as AssistanceDiscipline[]
const descriptions: Record<AssistanceMode, string> = {
  guided: 'Show contextual next steps with links to model artifacts.',
  tips: 'Show short contextual suggestions.',
  professional: 'Keep guidance available through Help.',
  custom: 'Choose a guidance level for each discipline.',
}

export default function AssistanceSettings({ onClose }: { onClose: () => void }) {
  const [saved, setSaved] = useState<AssistanceState>()
  const [draft, setDraft] = useState<AssistancePreferences>()
  const [attempt, setAttempt] = useState(0)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const [stale, setStale] = useState(false)
  const [applied, setApplied] = useState(false)
  const writeRequest = useRef<AbortController | null>(null)
  const reloadAction = useRef<HTMLButtonElement>(null)

  useEffect(() => {
    const request = new AbortController()
    getAssistancePreferences(request.signal).then(result => {
      if (request.signal.aborted) return
      setSaved(result)
      setDraft(result.settings)
    }).catch(error => {
      if (!request.signal.aborted) setError(error instanceof Error ? error.message : 'Assistance settings are unavailable.')
    })
    return () => request.abort()
  }, [attempt])
  useEffect(() => () => writeRequest.current?.abort(), [])
  useEffect(() => { if (stale) reloadAction.current?.focus() }, [stale])

  const reload = () => {
    setSaved(undefined)
    setDraft(undefined)
    setStale(false)
    setError('')
    setApplied(false)
    setAttempt(value => value + 1)
  }
  const change = (next: AssistancePreferences) => {
    setDraft(next)
    setApplied(false)
    if (!stale) setError('')
  }
  const modified = !!draft && !!saved && (
    draft.mode !== saved.settings.mode ||
    disciplines.some(id => (draft.disciplines?.[id] ?? 'tips') !== (saved.settings.disciplines?.[id] ?? 'tips'))
  )

  const apply = async (event: FormEvent<HTMLFormElement>) => {
    event.preventDefault()
    if (!saved || !draft || !modified || saving || stale) return
    const request = new AbortController()
    writeRequest.current = request
    setSaving(true)
    setError('')
    setApplied(false)
    try {
      const result = await saveAssistancePreferences(draft, saved.revision, request.signal)
      if (request.signal.aborted) return
      setSaved(result)
      setDraft(result.settings)
      setApplied(true)
    } catch (error) {
      if (request.signal.aborted) return
      setStale(error instanceof ProjectRequestError && error.status === 409)
      setError(error instanceof Error ? error.message : 'Assistance settings could not be saved.')
    } finally {
      if (!request.signal.aborted) setSaving(false)
    }
  }

  return <Modal title="Assistance settings" subtitle="Personal settings" icon={<SlidersHorizontal size={17} />} onClose={onClose}>
    {draft && saved ? <form className="assistance-form" onSubmit={apply}>
      <label className="field">
        <span className="field-label">Assistance mode</span>
        <select className="input" value={draft.mode} disabled={saving}
          onChange={event => change({ ...draft, mode: event.currentTarget.value as AssistanceMode })}>
          {Object.entries(assistanceModes).map(([id, title]) => <option key={id} value={id}>{title}</option>)}
        </select>
      </label>
      <p className="form-hint">{descriptions[draft.mode]}</p>
      {draft.mode === 'custom' && <fieldset className="assistance-disciplines" disabled={saving}>
        <legend>Discipline guidance</legend>
        {disciplines.map(id => <label className="field" key={id}>
          <span className="field-label">{assistanceDisciplines[id]}</span>
          <select className="input input-sm" value={draft.disciplines?.[id] ?? 'tips'}
            onChange={event => change({
              ...draft, disciplines: { ...draft.disciplines, [id]: event.currentTarget.value as AssistanceLevel },
            })}>
            <option value="guided">Guided</option><option value="tips">Tips</option><option value="off">Off</option>
          </select>
        </label>)}
      </fieldset>}
      {error && <p className="form-error" role="alert">{error}</p>}
      {applied && <p className="form-hint" role="status">Assistance settings saved.</p>}
      <div className="engineering-help-actions">
        {stale && <button ref={reloadAction} className="btn" type="button" onClick={reload}>Reload assistance settings</button>}
        <button className="btn btn-primary" type="submit" disabled={!modified || saving || stale}>
          {saving ? 'Applying…' : 'Apply assistance settings'}
        </button>
      </div>
    </form> : error ? <div role="alert">
      <p className="form-error">{error}</p>
      <button className="btn" type="button" onClick={reload}>Reload assistance settings</button>
    </div> : <p role="status">Loading assistance settings…</p>}
  </Modal>
}

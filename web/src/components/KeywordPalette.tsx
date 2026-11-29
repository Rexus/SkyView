import { useEffect, useState } from 'react'
import { RotateCcw } from 'lucide-react'
import { saveProjectPalette, type ProjectPalette } from '../api'
import RevertButton from './RevertButton'
import SaveButton from './SaveButton'
import ToolbarButton from './ToolbarButton'

interface Props {
  palette: ProjectPalette
  onSave: (palette: ProjectPalette) => void
  onPreview: (colours: ProjectPalette['colours'] | undefined) => void
  onDirtyChange: (dirty: boolean) => void
}

export default function KeywordPalette({ palette, onSave, onPreview, onDirtyChange }: Props) {
  const [filter, setFilter] = useState('')
  const matches = palette.keywords.filter(entry => entry.keyword.includes(filter.trim().toLowerCase()))
  const [draft, setDraft] = useState(palette.colours)
  const [saving, setSaving] = useState(false)
  const [error, setError] = useState('')
  const dirty = Object.keys(draft).length !== Object.keys(palette.colours).length ||
    Object.entries(draft).some(([key, value]) => palette.colours[key] !== value)
  useEffect(() => { onDirtyChange(dirty || saving) }, [dirty, saving, onDirtyChange])
  useEffect(() => () => onDirtyChange(false), [onDirtyChange])
  useEffect(() => { onPreview(dirty ? draft : undefined) }, [dirty, draft, onPreview])
  useEffect(() => () => onPreview(undefined), [onPreview])

  const changeColour = (keyword: string, fill?: string) => {
    setDraft(current => {
      if (current[keyword] === fill) return current
      const next = { ...current }
      if (fill === undefined) delete next[keyword]
      else next[keyword] = fill
      return next
    })
  }

  const save = async () => {
    setSaving(true)
    setError('')
    try {
      const next = await saveProjectPalette(palette.revision, draft)
      setDraft(next.colours)
      onSave(next)
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure))
    } finally {
      setSaving(false)
    }
  }

  return <section className="keyword-palette" aria-labelledby="keyword-palette-title">
    <div className="keyword-palette-heading">
      <h3 id="keyword-palette-title">Project keyword colours</h3>
      <input className="input input-sm" aria-label="Filter keywords" placeholder="Filter keywords…" value={filter}
        onChange={event => setFilter(event.target.value)} />
    </div>
    <div className="keyword-actions">
      <RevertButton disabled={!dirty || saving} onClick={() => { setDraft(palette.colours); setError('') }} />
      <SaveButton label="Save colours" disabled={!dirty} saving={saving} onClick={() => void save()} />
      {!!Object.keys(draft).length && <button type="button" className="btn btn-sm" disabled={saving} onClick={() => setDraft({})}>Reset all</button>}
    </div>
    {error && <p className="form-error" role="alert">{error}</p>}
    <div className="keyword-list">
      {matches.map(entry => {
        const fill = draft[entry.keyword] ?? entry.default
        const custom = fill !== entry.default
        return <div className="keyword-row" key={entry.keyword}>
          <label>
            <input type="color" aria-label={`${entry.keyword} colour`} aria-description={custom ? 'Custom colour' : undefined} disabled={saving}
              value={fill} onInput={event => {
                const next = event.currentTarget.value
                changeColour(entry.keyword, next === entry.default ? undefined : next)
              }} />
            <span>«{entry.keyword}»</span>
          </label>
          {custom && <>
            <span className="keyword-custom" title={`Default colour ${entry.default}`}>Custom</span>
            <ToolbarButton icon={RotateCcw} label={`Reset ${entry.keyword} colour to default`} disabled={saving}
              onClick={event => {
                event.currentTarget.parentElement?.querySelector('input')?.focus()
                changeColour(entry.keyword)
              }} />
          </>}
        </div>
      })}
    </div>
    {!matches.length && <p className="explorer-message">No matching keywords.</p>}
  </section>
}

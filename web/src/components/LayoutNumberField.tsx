import { useId, useState } from 'react'

interface Props {
 label: string
 value: number
 disabled?: boolean
 min?: number
 max?: number
 onValue: (value: number) => void
}

export default function LayoutNumberField({ label, value, disabled, min, max, onValue }: Props) {
 const id = useId()
 const [draft, setDraft] = useState<string>()
 const [error, setError] = useState('')

 const commit = () => {
  if (draft === undefined) return
  const number = Number(draft)
  setDraft(undefined)
  if (!draft.trim() || !Number.isFinite(number)) { setError('Enter a finite number.'); return }
  if (min !== undefined && number < min) { setError(`Minimum ${min}.`); return }
  if (max !== undefined && number > max) { setError(`Maximum ${max}.`); return }
  if (number !== value) onValue(number)
 }

 return <label><span id={id}>{label}</span>
  <input className="input" type="number" step="any" min={min} max={max} disabled={disabled}
   value={draft ?? value} aria-labelledby={id} aria-invalid={Boolean(error)}
   aria-describedby={error ? id + '-error' : undefined}
   onChange={event => { setDraft(event.currentTarget.value); setError('') }}
   onBlur={commit} onKeyDown={event => {
    if (event.key === 'Enter') { event.preventDefault(); event.currentTarget.blur() }
    if (event.key === 'Escape' && draft !== undefined) {
     event.preventDefault()
     event.stopPropagation()
     setDraft(undefined)
     setError('')
    }
   }} />
  {error && <span id={id + '-error'} role="alert">{error}</span>}
 </label>
}

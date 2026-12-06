import { useState } from 'react'

export default function LayoutTextField({ label, value, maxLength, onValue }: {
 label: string
 value: string
 maxLength: number
 onValue: (value: string) => void
}) {
 const [draft, setDraft] = useState<string>()
 return <label>{label}
  <input className="input" type="text" maxLength={maxLength} value={draft ?? value}
   onChange={event => setDraft(event.currentTarget.value)}
   onBlur={() => {
    if (draft !== undefined && draft !== value) onValue(draft)
    setDraft(undefined)
   }}
   onKeyDown={event => {
    if (event.key === 'Enter') { event.preventDefault(); event.currentTarget.blur() }
    if (event.key === 'Escape' && draft !== undefined) {
     event.preventDefault()
     event.stopPropagation()
     setDraft(undefined)
    }
   }} />
 </label>
}

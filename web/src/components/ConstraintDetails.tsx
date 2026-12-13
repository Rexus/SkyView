import { useState } from 'react'
import type { SysmlElement } from '../types'
import './ConstraintDetails.css'

type ConstraintGroup = { label: string; entries: SysmlElement[] }

const languageNames = new Intl.DisplayNames(['en'], { type: 'language', fallback: 'none' })

function isProseLanguage(language: string) {
 const name = language.trim()
 if (/^(english|natural language)$/i.test(name)) return true
 try { return !!languageNames.of(name) }
 catch { return false }
}

export default function ConstraintDetails({ groups, onSelect, includeDocumentation = true }: {
 groups: ConstraintGroup[]
 onSelect?: (id: string) => void
 includeDocumentation?: boolean
}) {
 const [code, setCode] = useState(false)
 const populated = groups.filter(group => group.entries.length)
 const hasRepresentation = populated.some(group => group.entries.some(entry => entry.textualRepresentations?.length))
 if (!populated.length) return null
 return <section className="constraint-details" aria-label="Constraint content">
  {hasRepresentation && <div className="constraint-details-toolbar">
   <span className="field-label">Constraints</span>
   <div className="segmented" role="group" aria-label="Constraint view">
    <button type="button" className={code ? 'active' : ''} aria-pressed={code} onClick={() => setCode(true)}>Code</button>
    <button type="button" className={code ? '' : 'active'} aria-pressed={!code} onClick={() => setCode(false)}>Preview</button>
   </div>
  </div>}
  {populated.map(group => <section key={group.label} className="constraint-detail-group" aria-label={group.label}>
   <h3 className="field-label">{group.label}</h3>
   <ul className="constraint-detail-list">
    {group.entries.map(entry => {
     const named = entry.spans?.name && entry.spans.name.end > entry.spans.name.start
     const documentation = includeDocumentation ? entry.doc : undefined
     return <li key={entry.id} className="constraint-detail">
      {onSelect ? <button type="button" className="chip constraint-detail-link" title={entry.qname} onClick={() => onSelect(entry.id)}>
       {named ? entry.name : 'Select constraint'}
      </button> : null}
      {entry.textualRepresentations?.map(representation => <div key={representation.declaration.start}>
       {code ? <pre className="constraint-detail-block constraint-source"><code>{representation.source}</code></pre> : <>
        {representation.language && <div className="constraint-detail-meta">{representation.language}</div>}
        {!representation.text ? <p className="constraint-detail-empty">No text in this representation</p> :
         isProseLanguage(representation.language) ? <p className="constraint-detail-block constraint-prose">{representation.text}</p> :
          <pre className="constraint-detail-block constraint-expression"><code>{representation.text}</code></pre>}
       </>}
      </div>)}
      {entry.expression && <pre className="constraint-detail-block constraint-expression"><code>{entry.expression}</code></pre>}
      {documentation && <div>
       <div className="constraint-detail-meta">Constraint documentation</div>
       <p className="constraint-detail-block constraint-prose">{documentation}</p>
      </div>}
      {!entry.textualRepresentations?.length && !entry.expression && !documentation && !entry.doc &&
       <p className="constraint-detail-empty">No constraint body</p>}
     </li>
    })}
   </ul>
  </section>)}
 </section>
}

import { ArrowUpRight, CircleAlert, Info, TriangleAlert } from 'lucide-react'
import type { Diagnostic } from '../types'

export const diagnosticKinds = [
  { severity: 'error', name: 'error', icon: CircleAlert },
  { severity: 'warning', name: 'warning', icon: TriangleAlert },
  { severity: 'info', name: 'note', icon: Info },
] as const

export function diagnosticKind(diagnostic: Diagnostic) {
  return diagnosticKinds.find(kind => kind.severity === diagnostic.severity) ?? diagnosticKinds[2]
}

export default function DiagnosticDetails({ diagnostic, onOpen }: {
  diagnostic: Diagnostic
  onOpen?: (diagnostic: Diagnostic) => void
}) {
  const { name, icon: Icon } = diagnosticKind(diagnostic)
  const location = diagnostic.column > 0 ? `${diagnostic.line}:${diagnostic.column}` : diagnostic.line
  const hint = diagnostic.hint ?? 'Use Validate project in Code to check this finding with the official SysML checker.'
  return <div className="diagnostic-detail">
    <div className="diagnostic-detail-heading">
      <span className={`diagnostic-severity diag-icon ${diagnostic.severity}`}>
        <Icon size={13} aria-hidden="true" />{name}
      </span>
      {diagnostic.line > 0 && (onOpen
        ? <button type="button" className="diagnostic-location" onClick={() => onOpen(diagnostic)}
            aria-label={`Open issue in Code at line ${diagnostic.line}${diagnostic.column > 0 ? `, column ${diagnostic.column}` : ''}`}>
            Line {location} <ArrowUpRight size={12} aria-hidden="true" />
          </button>
        : <span className="diagnostic-location">Line {location}</span>)}
    </div>
    <p className="diagnostic-message">{diagnostic.message}</p>
    <p className="diagnostic-guidance">{hint}</p>
  </div>
}

export function ElementDiagnostics({ issues, onOpen }: {
  issues: Diagnostic[]
  onOpen?: (diagnostic: Diagnostic) => void
}) {
  if (!issues.length) return null
  return <section className="element-diagnostics" aria-label="Element diagnostics">
    <div className="field-label">SkyView model check</div>
    {diagnosticKinds.flatMap(({ severity }) => issues.filter(issue => issue.severity === severity))
      .map((issue, index) => <DiagnosticDetails key={index} diagnostic={issue} onOpen={onOpen} />)}
  </section>
}

import { useId, type ReactNode } from 'react'
import type { MethodologySettings, NamingRule } from '../projects'

const targets = [
  ['packages', 'Package names'],
  ['definitions', 'Definition names'],
  ['usages', 'Usage names'],
  ['files', 'Model file names'],
  ['directories', 'Folder names'],
] as const

const styles: Record<NamingRule['style'], string> = {
  'pascal-case': 'PascalCase',
  'camel-case': 'camelCase',
  'kebab-case': 'kebab-case',
  'snake-case': 'snake_case',
  preserve: 'Keep names as entered',
}
const styleChoices = Object.entries(styles) as [NamingRule['style'], string][]

export function ProjectNamingRules({ naming, disabled, onChange }: {
  naming: MethodologySettings['naming']
  disabled: boolean
  onChange: (rules: MethodologySettings['naming']) => void
}) {
  const fieldId = useId()
  const control = (key: typeof targets[number][0], rule?: NamingRule) => {
    const updated = { ...naming }
    if (rule) updated[key] = rule
    else delete updated[key]
    onChange(Object.keys(updated).length ? updated : undefined)
  }

  return <details className="project-naming-rules">
    <summary>Naming conventions</summary>
    <p className="form-hint">Advisory rules suggest names. Enforced rules are checked in supported workbench authoring commands.</p>
    {targets.map(([key, label]) => {
      const rule = naming?.[key]
      const path = key === 'files' || key === 'directories'
      return <div key={key} className="project-naming-rule">
        <label className="field" htmlFor={`${fieldId}-${key}`}>
          <span className="field-label">{label}</span>
          <select className="input" id={`${fieldId}-${key}`} value={rule?.style ?? ''} disabled={disabled}
            onChange={event => {
              const style = event.target.value as NamingRule['style'] | ''
              control(key, style ? { style, enforcement: style === 'preserve' ? 'advisory' : rule?.enforcement ?? 'advisory' } : undefined)
            }}>
            <option value="">Default recommendation</option>
            {styleChoices.filter(([style]) => path || style !== 'kebab-case').map(([style, title]) =>
              <option key={style} value={style}>{title}</option>)}
          </select>
        </label>
        <label className="field" htmlFor={`${fieldId}-${key}-policy`}>
          <span className="field-label">Policy</span>
          <select className="input" id={`${fieldId}-${key}-policy`} aria-label={`${label} policy`}
            disabled={disabled || !rule || rule.style === 'preserve'} value={rule?.enforcement ?? 'advisory'}
            onChange={event => rule && control(key, { ...rule, enforcement: event.target.value as NamingRule['enforcement'] })}>
            <option value="advisory">Advisory</option>
            <option value="enforced">Enforced</option>
          </select>
        </label>
      </div>
    })}
  </details>
}

export function NamingRulesPreview({ naming }: { naming: MethodologySettings['naming'] }) {
  const rules: ReactNode[] = []
  for (const [key, label] of targets) {
    const rule = naming?.[key]
    if (rule) rules.push(<li key={key}>{label} · {styles[rule.style]}
      {rule.style === 'preserve' ? '' : ` (${rule.enforcement})`}</li>)
  }
  return rules.length ? <ul className="project-naming-preview">{rules}</ul> : 'Default recommendations'
}

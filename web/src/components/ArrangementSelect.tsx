import type { LayoutChoice } from '../flowLayout'

const flowDirections = [
  ['TB', 'Top to bottom'],
  ['BT', 'Bottom to top'],
  ['LR', 'Left to right'],
  ['RL', 'Right to left'],
] as const

export default function ArrangementSelect({ choice, onChange, className = 'select', disabled }: {
  choice: LayoutChoice
  onChange: (choice: LayoutChoice) => void
  className?: string
  disabled?: boolean
}) {
  const pattern = choice.pattern ?? 'flow'
  return <select className={className} disabled={disabled} aria-label="Arrangement" title="Arrangement"
    value={pattern === 'flow' ? choice.direction ?? 'flow' : pattern}
    onChange={event => {
      const value = event.target.value
      const direction = flowDirections.find(([key]) => key === value)?.[0]
      onChange(direction ? { pattern: 'flow', direction } : { pattern: value as LayoutChoice['pattern'], direction: undefined })
    }}>
    <option value="flow">Automatic (compact)</option>
    <optgroup label="Follow connections">
      {flowDirections.map(([direction, label]) => <option key={direction} value={direction}>{label}</option>)}
    </optgroup>
    <optgroup label="Rows and columns">
      <option value="horizontal">Single row</option>
      <option value="vertical">Single column</option>
      <option value="grid">Grid</option>
    </optgroup>
  </select>
}

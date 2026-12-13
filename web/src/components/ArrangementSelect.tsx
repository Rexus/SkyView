import { useContext } from 'react'
import { BookOpen, Check, ChevronDown } from 'lucide-react'
import type { LayoutChoice } from '../flowLayout'
import ActionMenu from './ActionMenu'
import { OpenGuide } from './HelpCenter'

type ArrangementProps = {
  choice: LayoutChoice
  onChange: (choice: LayoutChoice) => void
  disabled?: boolean
}

const automatic = { label: 'Automatic (compact)', choice: { pattern: 'flow', direction: undefined } } as const
const groups: { label: string; options: { label: string; choice: LayoutChoice }[] }[] = [
  { label: 'Follow connections', options: [
    { label: 'Top to bottom', choice: { pattern: 'flow', direction: 'TB' } },
    { label: 'Bottom to top', choice: { pattern: 'flow', direction: 'BT' } },
    { label: 'Left to right', choice: { pattern: 'flow', direction: 'LR' } },
    { label: 'Right to left', choice: { pattern: 'flow', direction: 'RL' } },
  ] },
  { label: 'Rows and columns', options: [
    { label: 'Single row', choice: { pattern: 'horizontal', direction: undefined } },
    { label: 'Single column', choice: { pattern: 'vertical', direction: undefined } },
    { label: 'Grid', choice: { pattern: 'grid', direction: undefined } },
  ] },
]
const options = [automatic, ...groups.flatMap(group => group.options)]
const valueOf = ({ pattern = 'flow', direction }: LayoutChoice) => pattern === 'flow' ? direction ?? pattern : pattern

export default function ArrangementSelect({ choice, onChange, disabled }: ArrangementProps) {
  return <select className="select" disabled={disabled} aria-label="Arrangement" title="Arrangement" value={valueOf(choice)}
    onChange={event => {
      const selected = options.find(option => valueOf(option.choice) === event.target.value)
      if (selected) onChange(selected.choice)
    }}>
    <option value="flow">{automatic.label}</option>
    {groups.map(group => <optgroup key={group.label} label={group.label}>
      {group.options.map(option => <option key={option.label} value={valueOf(option.choice)}>{option.label}</option>)}
    </optgroup>)}
  </select>
}

export function ArrangementMenu({ choice, onChange, disabled }: ArrangementProps) {
  const openGuide = useContext(OpenGuide)
  const current = valueOf(choice)
  const selected = options.find(option => valueOf(option.choice) === current) ?? automatic
  const item = (option: typeof options[number]) => <button key={option.label} type="button" disabled={disabled}
    aria-pressed={option === selected} onClick={() => { if (option !== selected) onChange(option.choice) }}>
    <Check size={14} aria-hidden="true" />{option.label}
  </button>

  return <ActionMenu label="Layout arrangement" description={`Layout arrangement · ${selected.label}`} iconOnly
    className="arrangement-menu" trigger={<ChevronDown size={13} aria-hidden="true" />} restoreFocus floating>
    {item(automatic)}
    {groups.map(group => <div className="arrangement-group" key={group.label} role="group" aria-label={group.label}>
      <span aria-hidden="true">{group.label}</span>
      {group.options.map(item)}
    </div>)}
    <div className="arrangement-group">
      <button type="button" aria-haspopup="dialog" onClick={() => openGuide('arrange-and-save-views')}>
        <BookOpen size={14} aria-hidden="true" />Auto layout help
      </button>
    </div>
  </ActionMenu>
}

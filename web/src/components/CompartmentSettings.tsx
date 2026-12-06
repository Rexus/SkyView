import { interiorLocked, lockedAncestor } from '../sharedViews'
import type { Compartment, CompartmentVisibility, SharedView, ViewNode } from '../sharedViews'

const compartments = [['documentation', 'Documentation'], ['attributes', 'Attributes'], ['ports', 'Ports']] as const
const choices = [['auto', 'Automatic'], ['show', 'Show'], ['hide', 'Hide']] as const
const visibilityLabel = (value: unknown) => choices.find(([key]) => key === value)?.[1] ?? 'Automatic'

interface Props {
 view: SharedView
 node?: ViewNode
 disabled: boolean
 onChange: (key: Compartment, value: CompartmentVisibility | '') => void
}

export default function CompartmentSettings({ view, node, disabled, onChange }: Props) {
 const scope = node ?? view
 const lockedNodes = node ? [] : view.nodes.filter(box => interiorLocked(box.layout) || lockedAncestor(view, box.element))
 const inheritsLocked = (key: Compartment) => lockedNodes.some(box => box.compartments?.[key] === undefined)
 const hasLockedDefaults = compartments.some(([key]) => inheritsLocked(key))

 return <fieldset className="shared-compartments" disabled={disabled}>
  <legend>Compartments</legend>
  {compartments.map(([key, label]) => {
   const value = scope.compartments?.[key] ?? (node ? '' : 'auto')
   const imported = value !== '' && !choices.some(([choice]) => choice === value)
   return <label key={key}>{label}
    <select className="select" value={imported ? 'imported' : value} disabled={inheritsLocked(key)}
     onChange={event => {
      const selected = event.currentTarget.value
      if (selected === '' || selected === 'auto' || selected === 'show' || selected === 'hide') onChange(key, selected)
     }}>
     {node && <option value="">Inherit view setting ({visibilityLabel(view.compartments?.[key])})</option>}
     {imported && <option value="imported" disabled>Unsupported imported setting</option>}
     {choices.map(([choice, name]) => <option key={choice} value={choice}>{name}</option>)}
    </select>
   </label>
  })}
  {hasLockedDefaults && <p>Unlock elements that inherit these settings to change the view defaults.</p>}
 </fieldset>
}

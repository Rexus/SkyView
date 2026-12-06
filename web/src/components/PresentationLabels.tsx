import type { PresentationLabel, ViewNode } from '../sharedViews'
import LayoutNumberField from './LayoutNumberField'
import LayoutTextField from './LayoutTextField'

export default function PresentationLabels({ node, disabled, onLabels, onResetShape }: {
 node: ViewNode
 disabled: boolean
 onLabels: (labels: PresentationLabel[]) => void
 onResetShape: () => void
}) {
 const labels = node.labels ?? []
 const importedShape = node.shape && node.shape !== 'rectangle' ? node.shape : undefined
 const updateLabel = (index: number, patch: Partial<PresentationLabel>) =>
  onLabels(labels.map((label, current) => current === index ? { ...label, ...patch } : label))

 return <fieldset className="shared-presentation-editor" disabled={disabled}>
  <legend>Presentation labels</legend>
  {importedShape && <div>
   <p>The imported {importedShape} shape uses the native outline.</p>
   <button type="button" className="btn btn-sm" onClick={onResetShape}>Use native outline</button>
  </div>}
  {labels.map((label, index) => <fieldset key={index} className="shared-presentation-label">
   <legend>Label {index + 1}</legend>
   <LayoutTextField label="Text" value={label.text} maxLength={500}
    onValue={text => updateLabel(index, { text })} />
   <div className="shared-dimensions">
    <LayoutNumberField label="Label X" value={label.x} min={0} max={node.width}
     onValue={x => updateLabel(index, { x })} />
    <LayoutNumberField label="Label Y" value={label.y} min={0} max={node.height}
     onValue={y => updateLabel(index, { y })} />
   </div>
   <LayoutNumberField label="Font size" value={label.size || 12} min={1} max={40}
    onValue={size => updateLabel(index, { size })} />
   <button type="button" className="btn btn-sm" onClick={() => onLabels(labels.filter((_, current) => current !== index))}>
    Remove label
   </button>
  </fieldset>)}
  <button type="button" className="btn btn-sm" disabled={labels.length >= 12}
   onClick={() => onLabels([...labels, { text: 'Label', x: Math.min(12, node.width / 2), y: Math.max(0, node.height - 18) }])}>
   Add label
  </button>
 </fieldset>
}

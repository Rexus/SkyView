import { X } from 'lucide-react'
import { boxesOf, boxKey, descendants, interiorLocked, lockedAncestor, relationshipLayoutTarget } from '../sharedViews'
import type { DiagramScene } from '../diagramScene'
import type { SysmlElement, SysmlModel } from '../types'
import type { MenuItem } from '../diagramAuthoring'
import type { Arrangement, SharedView } from '../sharedViews'
import { resizeLimits } from '../sharedLayout'
import { canEditSavedConnector } from '../savedDiagramRouting'
import ArrangementSelect from './ArrangementSelect'
import { ContextHelp } from './HelpCenter'
import LayoutNumberField from './LayoutNumberField'
import LayoutTextField from './LayoutTextField'
import CompartmentSettings from './CompartmentSettings'
import PresentationLabels from './PresentationLabels'
import ToolbarButton from './ToolbarButton'

interface Props {
 view: SharedView
 model: SysmlModel
 scene?: DiagramScene | null
 target: string
 onChange: (view: SharedView) => void
 onArrange: (key?: string) => void
 onClose?: () => void
 onTarget: (key: string) => void
 onResize: (key: string, size: { width: number; height: number }) => void
 onPosition: (key: string, axis: 'x' | 'y', value: number) => void
 onCanvasSize: (size: { width: number; height: number }) => void
 onFitCanvas: () => void
 canvasReady: boolean
 resetLayout?: MenuItem
}

const boundaryKinds = [['group', 'Group'], ['tier', 'Tier'], ['zone', 'Zone'], ['network', 'Network']] as const

export default function SharedSettings({ view, model, scene, target, onChange, onArrange, onClose, onTarget,
 onResize, onPosition, onCanvasSize, onFitCanvas, canvasReady, resetLayout }: Props) {
 const boxes = boxesOf(view), box = boxes.find(b => boxKey(b) === target)
 const relationship = view.edges.find(edge => relationshipLayoutTarget(edge.element) === target)
 const container = !target || !!box && ('id' in box || boxes.some(b => b.parent === target))
 const options = box?.layout ?? (target ? {} : view.layout ?? {})
 const frozen = interiorLocked(options)
 const locker = target ? lockedAncestor(view, target) : undefined
 const dimensions = box && resizeLimits(view, target, scene?.nodes.find(node => node.key === target))
 const boundary = box && 'id' in box ? box : undefined
 const node = box && 'element' in box ? box : undefined
 const descendantsOfTarget = target ? descendants(view, target) : new Set<string>()
 const byId = new Map(model.elements.map(element => [element.id, element]))
 const sceneNames = new Map(scene?.nodes.map(node => [node.key, byId.get(node.elementId ?? '')]))
 // Resolve the draft too, so a failed preview still lets you repair its layout.
 // A reference matches only a unique qualified or short name, as on the server.
 const references = new Map<string, SysmlElement | null>()
 for (const element of model.elements) {
  for (const reference of new Set([element.qname, element.shortName])) {
   if (reference) references.set(reference, references.has(reference) ? null : element)
  }
 }
 const names = new Map(boxes.map(box => {
  if ('id' in box) return [box.id, box.label || box.id]
  const element = sceneNames.get(box.element) ?? references.get(box.element)
  return [box.element, element?.name || (element ? box.element : `Unresolved: ${box.element}`)]
 }))
 const liveRelationships = new Map(scene?.edges.map(edge => [edge.key, byId.get(edge.elementId)]))
 for (const edge of view.edges) {
  const native = liveRelationships.get(edge.element) ?? references.get(edge.element)
  names.set(relationshipLayoutTarget(edge.element), native?.name || native?.shortName || edge.element)
 }
 const counts = new Map<string, number>()
 for (const name of names.values()) counts.set(name, (counts.get(name) ?? 0) + 1)
 const nameOf = (key: string) => names.get(key) ?? key
 const option = (key: string) => {
  const name = nameOf(key)
  return <option key={key} value={key}>{(counts.get(name) ?? 0) > 1 ? `${name} (${key})` : name}</option>
 }
 const update = (change: (v: SharedView) => void) => { const v = structuredClone(view); v.presentation = true; change(v); onChange(v) }
 const layout = (patch: Partial<Arrangement>) => update(v => { const b = boxesOf(v).find(b => boxKey(b) === target); if (b) b.layout = { ...options, ...patch }; else v.layout = { ...options, ...patch } })
 const pattern = options.pattern ?? 'flow'
 return <aside className="shared-settings" aria-label="Layout properties" data-practice-whole-view={!target || undefined}>
  <div className="shared-settings-head">
   <strong>{target ? nameOf(target) : 'Whole view'}</strong>
   <div className="toolbar-end-actions">
    <ContextHelp label="Layout properties" topic="arrange-and-save-views" />
    {onClose && <ToolbarButton icon={X} label="Close layout properties" onClick={onClose} />}
   </div>
  </div>
  <label>Layout target
   <select className="select" aria-label="Settings target" value={target} onChange={e => onTarget(e.target.value)} data-practice-target="layout-target">
    <option value="">Whole view</option>
    {!!view.nodes.length && <optgroup label="Model elements">{view.nodes.map(node => option(node.element))}</optgroup>}
    {!!view.boundaries?.length && <optgroup label="Layout boundaries">{view.boundaries.map(boundary => option(boundary.id))}</optgroup>}
    {!!view.edges.length && <optgroup label="Relationships">{view.edges.map(edge => option(relationshipLayoutTarget(edge.element)))}</optgroup>}
   </select>
  </label>
  {locker && <p className="shared-layout-lock">
   <strong>{nameOf(locker)}</strong> has locked contents.
   <button type="button" className="btn btn-sm" onClick={() => onTarget(locker)}>Go to locking group</button>
  </p>}
  {box && <label className="shared-checkbox"><input type="checkbox" checked={options.positionLocked ?? false}
   disabled={Boolean(locker)} onChange={e => layout({ positionLocked: e.target.checked })} /> Lock placement</label>}
  <fieldset disabled={Boolean(locker)}>
   {relationship && <fieldset className="shared-presentation-editor"
    disabled={!canEditSavedConnector(view, relationship.from, relationship.to)}>
    <LayoutTextField key={relationship.element} label="Presentation caption" value={relationship.caption ?? ''} maxLength={200}
     onValue={caption => update(v => {
      const edge = v.edges.find(candidate => candidate.element === relationship.element)!
      if (caption.trim()) edge.caption = caption
      else delete edge.caption
     })} />
   </fieldset>}
   {relationship && !canEditSavedConnector(view, relationship.from, relationship.to) &&
    <p>Unlock the containing group to edit this caption.</p>}
   {!target && <>
    <label>View title<input className="input" value={view.title} onChange={e => update(v => { v.title = e.target.value })} data-practice-target="view-title" /></label>
    <label>Owner folder<input className="input" value={view.owner} onChange={e => update(v => { v.owner = e.target.value })} /></label>
    <div className="shared-dimensions" key={view.id}>
     <LayoutNumberField label="Canvas width" value={view.width} disabled={frozen || !canvasReady}
      onValue={width => onCanvasSize({ width, height: view.height })} />
     <LayoutNumberField label="Canvas height" value={view.height} disabled={frozen || !canvasReady}
      onValue={height => onCanvasSize({ width: view.width, height })} />
    </div>
    <button className="btn" type="button" disabled={frozen || !canvasReady || !boxes.length} onClick={onFitCanvas}>
     Fit canvas to contents
    </button>
    <p>Canvas size sets the SVG export bounds. Use Fit diagram to window to change the zoom.</p>
   </>}
   {boundary && <>
    <label>Boundary label<input className="input" value={boundary.label} onChange={e => update(v => { v.boundaries!.find(b => b.id === target)!.label = e.target.value })} /></label>
    <label>Boundary kind
     <select className="select" value={boundary.kind || ''} disabled={frozen} onChange={event => {
      const kind = event.currentTarget.value
      if (boundaryKinds.some(([value]) => value === kind)) {
       update(v => { v.boundaries!.find(item => item.id === target)!.kind = kind })
      }
     }}>
      {!boundary.kind && <option value="" disabled>Unspecified</option>}
      {boundary.kind && !boundaryKinds.some(([kind]) => kind === boundary.kind) &&
       <option value={boundary.kind} disabled>Imported: {boundary.kind}</option>}
      {boundaryKinds.map(([kind, label]) => <option key={kind} value={kind}>{label}</option>)}
     </select>
    </label>
   </>}
   {box && <>
    <label>Inside<select className="select" value={box.parent ?? ''} disabled={options.positionLocked} onChange={e => update(v => { boxesOf(v).find(b => boxKey(b) === target)!.parent = e.target.value || undefined })}>
     <option value="">Whole view</option>
     {boxes.filter(candidate => boxKey(candidate) === box.parent ||
      (!descendantsOfTarget.has(boxKey(candidate)) && !interiorLocked(candidate.layout) &&
       !lockedAncestor(view, boxKey(candidate)))).map(boxKey).map(option)}
    </select></label>
    <div className="shared-dimensions" key={target}>
     <LayoutNumberField label="X" value={box.x} disabled={options.positionLocked} onValue={x => onPosition(target, 'x', x)} />
     <LayoutNumberField label="Y" value={box.y} disabled={options.positionLocked} onValue={y => onPosition(target, 'y', y)} />
     <LayoutNumberField label="Width" value={box.width} disabled={!dimensions} min={dimensions?.minWidth}
      max={dimensions?.maxWidth} onValue={width => onResize(target, { width, height: box.height })} />
     <LayoutNumberField label="Height" value={box.height}
      disabled={!dimensions || (dimensions.maxHeight ?? Infinity) < dimensions.minHeight} min={dimensions?.minHeight}
      max={dimensions?.maxHeight} onValue={height => onResize(target, { width: box.width, height })} />
    </div>
    {frozen && <p>Unlock placement and contents to resize this box.</p>}
    {resetLayout && <button className="btn" type="button" disabled={resetLayout.disabled}
     title={resetLayout.description} onClick={resetLayout.run}>{resetLayout.label}</button>}
   </>}
   {(!target || node) && <CompartmentSettings view={view} node={node} disabled={frozen}
    onChange={(key, value) => update(v => {
     const scope = node ? v.nodes.find(candidate => candidate.element === node.element)! : v
     const settings = { ...scope.compartments }
     if (value && (node || value !== 'auto')) settings[key] = value
     else delete settings[key]
     if (Object.keys(settings).length) scope.compartments = settings
     else delete scope.compartments
    })} />}
   {node && <PresentationLabels key={node.element} node={node} disabled={frozen}
    onLabels={labels => update(v => {
     const selected = v.nodes.find(candidate => candidate.element === node.element)!
     if (labels.length) selected.labels = labels
     else delete selected.labels
    })}
    onResetShape={() => update(v => { delete v.nodes.find(candidate => candidate.element === node.element)!.shape })} />}
   {container && <>
   {!!target && <label className="shared-checkbox"><input type="checkbox" checked={options.locked ?? false} disabled={options.positionLocked} onChange={e => layout({ locked: e.target.checked })} /> Lock contents</label>}
    <label>Arrangement<ArrangementSelect choice={options} onChange={layout} disabled={frozen} /></label>
    {pattern === 'grid' && <label>Columns<input className="input" type="number" min="1" max="20" disabled={frozen} value={options.columns ?? 2} onChange={e => layout({ columns: Number(e.target.value) })} /></label>}
    <label>Spacing<input className="input" type="number" min="8" max="200" disabled={frozen} value={options.gap ?? 40} onChange={e => layout({ gap: Number(e.target.value) })} /></label>
    <button className="btn" disabled={frozen} onClick={() => onArrange(target || undefined)}>Arrange {target ? 'contents' : 'view'}</button>
   </>}
   {box && 'id' in box && <button className="btn" disabled={frozen || boxes.some(child => child.parent === target && child.layout?.positionLocked)} onClick={() => {
    update(v => {
     for (const child of boxesOf(v)) if (child.parent === target) child.parent = box.parent
     v.boundaries = v.boundaries!.filter(boundary => boundary.id !== target)
    })
    onTarget('')
   }}>Remove boundary, keep elements</button>}
  </fieldset>
  <p>Use <strong>Save views</strong> to keep changes to this diagram’s layout.</p>
 </aside>
}

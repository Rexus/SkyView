import { Handle, Position, type Node, type NodeProps } from '@xyflow/react'
import { Link2, LockKeyhole, LockKeyholeOpen } from 'lucide-react'
import type { SysmlElement } from '../types'
import type { SceneNode } from '../diagramScene'
import { cx } from '../utils'
import { genericHandles, portHandle } from '../modelDiagramRouting'
import { relationshipFromHandle, relationshipToHandle } from '../diagramConnections'
import DiagramNodeResize, { type NodeResizeLimits, type NodeSize } from './DiagramNodeResize'
import { diagramChangeDescription, diagramChangeSymbol, type DiagramChangeMark } from '../diagramChanges'

export type SysmlNodeData = {
 element: SysmlElement; ports: SysmlElement[]; attributes: SysmlElement[]; doc: string; diagnostics: number
 selected?: boolean; genericSource?: boolean; genericTarget?: boolean
 glyph?: SceneNode; viewKey?: string; layoutTarget?: boolean; settingsLabel?: string
 ownLock?: boolean; inheritedLock?: boolean; onToggleLock?: (key: string) => void
 resize?: { limits: NodeResizeLimits; onChange: (size: NodeSize) => void }
 change?: DiagramChangeMark; portChanges?: ReadonlyMap<string, DiagramChangeMark>
 relationshipHandle?: boolean; relationshipTarget?: boolean
}
export type SysmlFlowNode = Node<SysmlNodeData, 'sysml'>

function ChangeBadge({ change, name, portY }: { change: DiagramChangeMark; name: string; portY?: number }) {
 return <span className={cx('diagram-change-badge', portY !== undefined && 'diagram-change-port-badge')}
  role="img" aria-label={diagramChangeDescription(change, name)} data-diagram-change={change.kind}
  data-diagram-draft-change={change.draft || undefined} style={portY !== undefined ? { top: portY } : undefined}>
  {diagramChangeSymbol(change.kind)}
 </span>
}
/** The engine's drawing is a glyph of this native node, not a diagram image.
 * Selection, dragging, ports, source inspection and nesting belong to ReactFlow. */
export function GlyphNode({ data, selected, annotation = false }: { data: Partial<SysmlNodeData>; selected?: boolean; annotation?: boolean }) {
 const glyph = data.glyph
 if (!glyph) return <div className="native-node-loading" role="status">Loading element…</div>
 const element = data.element
 const handleId = glyph.elementId || element?.id
 const canConnect = !glyph.declarationId && !element?.declarationId && element?.kind === 'part' && !element.isDef
 const locked = data.ownLock || data.inheritedLock
 const lockHint = data.inheritedLock
  ? (data.ownLock ? 'Remove this lock. The containing group stays locked.' : 'Lock this box independently of its containing group.')
  : data.ownLock ? 'Unlock layout' : 'Lock placement'
 const name = element?.qname || data.settingsLabel || glyph.key
 return <div className={cx('native-diagram-node', (selected || data.selected) && 'selected', annotation && 'annotation')}
  data-layout-target={data.layoutTarget || undefined} data-native-id={handleId} data-view-key={data.viewKey || glyph.key}
  data-diagram-change={data.change?.kind} style={{width:glyph.width,height:glyph.height}} title={element?.qname || data.settingsLabel}>
  <div className="node-glyph" dangerouslySetInnerHTML={{__html:glyph.svg}} />
  {!annotation && data.change && <ChangeBadge name={name} change={data.change} />}
  {!annotation && glyph.ports.map(port => {
   const change = data.portChanges?.get(port.id)
   return <span key={port.id}>
   <Handle type="target" position={Position.Left} id={portHandle(port.id, 'target', 'left')} isConnectable={canConnect}
    data-diagram-port={port.id} title={`${port.name} : ${port.type}`} style={{top:port.y}} />
   <Handle type="source" position={Position.Right} id={portHandle(port.id, 'source', 'right')} isConnectable={canConnect}
    data-diagram-port={port.id} tabIndex={0} aria-label={`Port ${port.name}`} aria-haspopup="menu"
    title={`${port.name} : ${port.type}`} style={{top:port.y}} />
   <Handle type="source" position={Position.Left} id={portHandle(port.id, 'source', 'left')} isConnectable={false} className="generic-handle" style={{top:port.y}} />
   <Handle type="target" position={Position.Right} id={portHandle(port.id, 'target', 'right')} isConnectable={false} className="generic-handle" style={{top:port.y}} />
   {change && <ChangeBadge name={port.name} change={change} portY={port.y} />}
  </span>})}
  {!annotation && handleId && genericHandles(handleId).map(({ id, type, side }) =>
   <Handle key={id} id={id} type={type} position={side as Position} isConnectable={false} className="generic-handle" />,
  )}
  {!annotation && data.relationshipHandle && <>
   <Handle type="source" position={Position.Right} id={relationshipFromHandle} isConnectableEnd={false}
    className="relationship-drag-handle nodrag" aria-label={`Draw a relationship from ${name}`}
    data-relationship-handle="source" title="Drag to draw a relationship" style={{ top: 16 }}>
    <Link2 size={12} aria-hidden="true" />
   </Handle>
   <Handle type="target" position={Position.Left} id={relationshipToHandle} isConnectableStart={false}
    className="relationship-drag-handle relationship-drop-handle nodrag" aria-label={`Relationship destination ${name}`}
    data-relationship-handle="target" data-compatible={data.relationshipTarget || undefined} style={{ top: 16 }} />
  </>}
  {data.onToggleLock && <button type="button" className="node-layout-lock nodrag nopan"
   data-locked={locked || undefined} aria-pressed={Boolean(data.ownLock)}
   aria-label={`Lock layout for ${data.settingsLabel || glyph.key}`} title={lockHint}
   onClick={event => { event.stopPropagation(); data.onToggleLock?.(glyph.key) }}>
   {locked ? <LockKeyhole size={12} aria-hidden="true" /> : <LockKeyholeOpen size={12} aria-hidden="true" />}
  </button>}
  {!annotation && selected && !locked && data.resize && <DiagramNodeResize label={data.settingsLabel || element?.name || glyph.key}
   size={{ width: glyph.width, height: glyph.height }} {...data.resize} />}
 </div>
}
export default function SysmlNode({data,selected}: NodeProps<SysmlFlowNode>) { return <GlyphNode data={data} selected={selected} /> }

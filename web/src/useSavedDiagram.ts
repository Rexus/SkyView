import { useEffect, useRef } from 'react'
import { useNodesState, useEdgesState, type Node, type Edge } from '@xyflow/react'
import type { DiagramScene, SceneNode } from './diagramScene'
import { parentFirst, relativePosition, sceneNodeId } from './diagramScene'
import { lockedParent, boxesOf, boxKey, interiorLocked } from './sharedViews'
import type { SharedView } from './sharedViews'
import type { SysmlModel } from './types'
import { visibleOwner } from './sourceNavigation'
import { canEditSavedConnector } from './savedDiagramRouting'
import { labelBounds } from './relationshipLabels'

export function useSavedDiagram(scene: DiagramScene | null, view: SharedView | undefined, model: SysmlModel, picked: string[], busy: boolean, onToggleLock: ((key: string) => void) | undefined, selectedId?: string | null, layoutTarget?: string, draftView?: SharedView) {
 const [nodes,setNodes,onNodesChange]=useNodesState<Node>([])
 const [edges,setEdges,onEdgesChange]=useEdgesState<Edge>([])
 const lastScene = useRef<DiagramScene | null>(null)
 useEffect(()=>{
  const sameScene = lastScene.current === scene
  lastScene.current = scene
  if(!scene || !view) {setNodes([]);setEdges([]);return}
  const byKey = new Map(scene.nodes.map(n=>[n.key,n])), elements = new Map([...model.elements, ...(model.external ?? [])].map(e=>[e.id,e]))
  const visible = visibleOwner(model, selectedId, new Set(scene.nodes.flatMap(node => node.elementId ? [node.elementId] : [])))
  const locks = draftView ?? view
  const boxes = new Map(boxesOf(locks).map(box => [boxKey(box), box]))
  setNodes(current => {
   const previousNodes = new Map(current.map(node => [node.id, node]))
   return parentFirst(scene.nodes).map(n => {
    const id = sceneNodeId(n)
    const previous = previousNodes.get(id)
    const previousGlyph = previous?.data.glyph as SceneNode | undefined
    // React Flow uses measured dimensions to retain handle bounds across controlled updates.
    const sameGeometry = previousGlyph && previousGlyph.width === n.width && previousGlyph.height === n.height &&
     previousGlyph.annotation === n.annotation && previousGlyph.ports.length === n.ports.length &&
     previousGlyph.ports.every((port, index) => port.id === n.ports[index].id && port.y === n.ports[index].y)
    const parent = byKey.get(n.parent || ''), element = elements.get(n.declarationId || n.elementId || '')
    const box = boxes.get(n.key)
    const inherited = lockedParent(locks, n.key)
    const ownLock = interiorLocked(box?.layout)
    return {id,type:n.annotation?'boundary':'sysml',parentId:parent?sceneNodeId(parent):undefined,
     position:(sameScene ? previous?.position : undefined) ?? relativePosition(n,scene),width:n.width,height:n.height,style:{width:n.width,height:n.height},
     measured:sameGeometry ? previous?.measured : undefined,
     selected:picked.includes(n.key) || (!!visible && visible === n.elementId),draggable:!busy&&!inherited&&!box?.layout?.positionLocked,deletable:false,
     data:{element,glyph:n,ports:[],attributes:[],doc:'',diagnostics:0,viewKey:n.key,settingsLabel: box && 'label' in box ? box.label : element?.name || n.label || n.key,
      layoutTarget: layoutTarget === n.key, ownLock, inheritedLock: inherited, onToggleLock: box ? onToggleLock : undefined}}
   })
  })
  setEdges(scene.edges.map(e=>{
   const from=byKey.get(e.from)!,to=byKey.get(e.to)!,route=view.edges.find(r=>r.element===e.key)
   const relationship = elements.get(e.declarationId ?? e.elementId)
   const labelPosition = e.labelPosition ?? route?.label
   return {id:e.elementId,source:sceneNodeId(from),target:sceneNodeId(to),sourceHandle:`${from.elementId}-generic-out`,targetHandle:`${to.elementId}-generic-in`,type:'relationship',zIndex:1000,label:e.label,selected: selectedId === e.elementId,
    data:{kind:relationship?.kind,points:e.points,editPoints:e.editPoints,gaps:e.gaps,routeIssue:e.routeIssue,unrouted:e.unrouted,labelPosition,elementId:e.elementId,viewKey:e.key,
     labelMoved:route?.labelMoved,labelLeader:e.labelLeader,labelBounds:e.label && labelPosition ? labelBounds(e.label, labelPosition) : undefined,
     movableAttachments: {
      source: !(e.sourcePort ?? from.ports.some(port => port.id === (relationship?.sourcePortId ?? relationship?.sourceId))),
      target: !(e.targetPort ?? to.ports.some(port => port.id === (relationship?.targetPortId ?? relationship?.targetId))),
     },
     routeEditable:!busy && !!route && canEditSavedConnector(locks,route.from,route.to) && canEditSavedConnector(locks,e.from,e.to)}}
  }))
 // Drawing updates are tied to validated source/view snapshots. Settings callback is refreshed by its caller.
 },[scene,view,model,picked,busy,setNodes,setEdges,onToggleLock,selectedId,layoutTarget,draftView])
 return {nodes,edges,onNodesChange,onEdgesChange}
}

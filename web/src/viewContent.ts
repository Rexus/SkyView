import type { DiagramScene, SceneNode } from './diagramScene.ts'
import { attachmentSide } from './connectorRoutes.ts'
import { canPlaceElement } from './elementDrag.ts'
import { canEditSavedConnector, routeEdges } from './savedDiagramRouting.ts'
import { boxKey, boxesOf, interiorLocked, lockedParent, type SharedView, type ViewEdge } from './sharedViews.ts'
import type { SysmlElement, SysmlModel } from './types.ts'
import { byId } from './utils.ts'
import { addViewMember, declarationMember, relationshipEnds, viewKeyFor } from './viewSelection.ts'

export function nodeRemovalReason(view: SharedView, key: string) {
 const node = view.nodes.find(item => item.element === key)
 if (!node) return 'Choose a model element.'
 if (interiorLocked(node.layout) || lockedParent(view, key)) return 'Unlock the element and its group first.'
 if (boxesOf(view).some(box => box.parent === key)) return 'Move or remove the contained boxes first.'
}

function omit(next: SharedView, edges: ViewEdge[]) {
 if (!edges.length) return
 const keys = new Set(edges.map(edge => edge.element))
 next.edges = next.edges.filter(edge => !keys.has(edge.element))
 next.omittedEdges = [...(next.omittedEdges ?? []).filter(edge => !keys.has(edge.element)), ...edges]
}

export function removeViewElement(view: SharedView, key: string) {
 const reason = nodeRemovalReason(view, key)
 if (reason) throw new Error(reason)
 const next = structuredClone(view)
 next.presentation = true
 next.nodes = next.nodes.filter(node => boxKey(node) !== key)
 omit(next, next.edges.filter(edge => edge.from === key || edge.to === key))
 return next
}

export function omitViewRelationship(view: SharedView, key: string) {
 const next = structuredClone(view)
 const edge = next.edges.find(item => item.element === key)
 if (!edge || !canEditSavedConnector(next, edge.from, edge.to)) throw new Error('Unlock the group before hiding its connector.')
 next.presentation = true
 omit(next, [edge])
 return next
}

export function relationshipMembers(model: SysmlModel, relation: SysmlElement, selected: ReadonlyMap<string, SceneNode>) {
 return relationshipEnds(relation, selected).map(id => {
  const drawn = id && selected.get(id)
  if (drawn) return { id, key: drawn.key, name: drawn.label || drawn.key }
  const occurrence = id && model.occurrences?.[id]
  if (occurrence) return { ...declarationMember(occurrence), key: occurrence.id }
  const element = byId(model, id)
  return element && canPlaceElement(element) ? declarationMember(element) : undefined
 })
}

export function includeViewRelationship(view: SharedView, scene: DiagramScene, model: SysmlModel, relation: SysmlElement) {
 if (scene.edges.some(edge => edge.elementId === relation.id)) return view
 const key = scene.omitted && Object.hasOwn(scene.omitted, relation.id) ? scene.omitted[relation.id] : declarationMember(relation).key
 const remembered = view.omittedEdges?.find(edge => edge.element === key)
 const rememberedFrom = remembered && scene.nodes.find(node => node.key === remembered.from)
 const rememberedTo = remembered && scene.nodes.find(node => node.key === remembered.to)
 const previous = new Map<string, SceneNode>()
 if (rememberedFrom?.elementId && rememberedTo?.elementId) {
  previous.set(rememberedFrom.elementId, rememberedFrom)
  previous.set(rememberedTo.elementId, rememberedTo)
 }
 const [previousFrom, previousTo] = relationshipEnds(relation, previous)
 const endpointsStillMatch = previous.size > 0 && rememberedFrom?.elementId === previousFrom && rememberedTo?.elementId === previousTo
 const selected = new Map(scene.nodes.flatMap(node => node.elementId ? [[node.elementId, node] as const] : []))
 const [source, target] = relationshipMembers(model, relation, endpointsStillMatch ? previous : selected)
 if (!source || !target) throw new Error('The native relationship has missing or unsupported endpoints.')
 const keys = new Map(scene.nodes.map(node => [node.elementId, node.key]))
 let next: SharedView = { ...view, presentation: true }
 for (const member of [source, target]) {
  if (keys.has(member.id)) continue
  const declaration = byId(model, member.id)
  const existing = declaration && viewKeyFor(next, model, declaration)
  if (existing && next.nodes.some(node => node.element === existing)) {
   keys.set(member.id, existing)
   continue
  }
  next = addViewMember(next, member.key)
  keys.set(member.id, member.key)
 }
 next = structuredClone(next)
 const from = keys.get(source.id)!, to = keys.get(target.id)!
 if (!canEditSavedConnector(next, from, to)) throw new Error('Unlock the group before including its connector.')
 const edge: ViewEdge = remembered ? { ...remembered, from, to } : { element: key, from, to, points: [], label: [0, 0] }
 if (edge.points.length && (!attachmentSide(edge.points[0], next.nodes.find(node => node.element === from)!) ||
  !attachmentSide(edge.points.at(-1)!, next.nodes.find(node => node.element === to)!))) {
  edge.points = []
  delete edge.routeMoved
 }
 next.edges.push(edge)
 if (next.omittedEdges) {
  next.omittedEdges = next.omittedEdges.filter(item => item.element !== key)
  if (!next.omittedEdges.length) delete next.omittedEdges
 }
 routeEdges(next, { ...next, nodes: view.nodes })
 return next
}

import type { SysmlElement, SysmlModel } from './types'
import type { SharedView } from './sharedViews.ts'
import { boxesOf, lockedAncestor, expandCanvas } from './sharedViews.ts'
import { routeEdges } from './savedDiagramRouting.ts'
import { canPlaceElement, type DropPosition } from './elementDrag.ts'
import { byId } from './utils.ts'

export interface ViewMember {
 id: string
 key: string
 name: string
 kind: string
 file?: string
 declarationId?: string
}

export function isSavedRelationship(element: SysmlElement) {
 return !element.isDef && (['binding', 'connection', 'interface', 'flow', 'dependency', 'allocation', 'satisfy', 'verify', 'derivation'].includes(element.kind) ||
  element.kind === 'message' && !!element.typeId && !!element.sourceId && !!element.targetId)
}

export function isDiagramRelationship(model: SysmlModel, relationship: SysmlElement) {
 if (!isSavedRelationship(relationship)) return false
 if (relationship.kind === 'derivation') return !!relationship.typeId && !!relationship.sourceId && !!relationship.targetId
 if (relationship.kind !== 'message') return true
 const payload = byId(model, relationship.typeId)
 const source = byId(model, relationship.sourceId), target = byId(model, relationship.targetId)
 return !!payload?.isDef && payload.kind === 'item' && source?.kind === 'event occurrence' && !source.isDef &&
  target?.kind === 'event occurrence' && !target.isDef
}

export function relationshipEnds(element: SysmlElement, visible?: Pick<ReadonlySet<string>, 'has'>) {
 const choose = (defaultId?: string, ids?: string[]) => {
  if (!visible || !ids?.length) return defaultId
  return ids.find(id => visible.has(id)) ?? ids.find(id => id === defaultId) ?? ids[0]
 }
 return element.kind === 'allocation' ?
  [element.sourceOccurrenceId ?? element.sourceId, element.targetOccurrenceId ?? element.targetId] as const :
  [choose(element.sourceNodeId || element.sourceId, element.sourceDiagramIds),
   choose(element.targetNodeId || element.targetId, element.targetDiagramIds)] as const
}

export function relationshipName(element: SysmlElement) {
 const unnamed = element.spans.name.start === element.spans.name.end
 const name = unnamed && ['allocation', 'connection'].includes(element.kind) ? element.shortName ?? '' : element.name
 if (element.kind === 'binding') return ['«bind»', element.name || element.shortName].filter(Boolean).join(' ')
 if (element.kind === 'interface') return ['«interface»', unnamed ? element.shortName : element.name].filter(Boolean).join(' ')
 if (element.kind === 'satisfy') return element.negated ? '«not satisfy»' : '«satisfy»'
 if (element.kind === 'verify') return '«verify»'
 if (element.kind === 'derivation') return `«derivation» ${element.name}`
 if (element.kind === 'message') return `«message» ${unnamed ? element.shortName ?? '' : element.name}`.trim() + ` of ${element.type}`
 return element.kind === 'allocation' ? ('«allocate» ' + name).trim() : name
}

export function declarationMember(element: SysmlElement): ViewMember {
 const key = element.file ? 'file:' + encodeURIComponent(element.file) + '#' + element.qname : element.qname
 return { id: element.id, key, name: element.qname, file: element.file, kind: element.kind }
}

export function viewReference(model: SysmlModel, element: SysmlElement) {
 const short = element.shortName
 return short && ![...model.elements, ...(model.external ?? [])].some(other => other.id !== element.id &&
  (other.shortName === short || other.qname === short)) ? short : element.qname
}

export function viewKeyFor(view: SharedView, model: SysmlModel, element: SysmlElement) {
 const key = viewReference(model, element)
 const qualified = declarationMember(element).key
 return view.nodes.find(node => node.element === key || node.element === element.qname || node.element === qualified)?.element ?? key
}

/** Select an existing native element and preserve the placement of other boxes. */
export function addViewElement(view: SharedView, model: SysmlModel, id: string, drop?: DropPosition): SharedView {
 const element = byId(model, id)
 if (!element || !canPlaceElement(element)) throw new Error('Choose an element that can be shown as a diagram box.')
 const key = viewKeyFor(view, model, element)
 return addViewMember(view, key, drop)
}

export function addViewMember(view: SharedView, key: string, drop?: DropPosition): SharedView {
 if (view.nodes.some(node => node.element === key)) return view
 const width = 220, height = 110, margin = 24
 const boxes = boxesOf(view).filter(box => !box.parent)
 const right = Math.max(0, ...boxes.map(box => box.x + box.width))
 const start = drop && Number.isFinite(drop.x) && Number.isFinite(drop.y) ?
  { x: Math.round(drop.x), y: Math.round(drop.y) } :
  { x: right + 40, y: 80 }
 const candidates = [start, { x: right + 40, y: start.y }]
 for (const box of boxes) {
  candidates.push({ x: box.x + box.width + margin, y: start.y }, { x: start.x, y: box.y + box.height + margin })
 }
 const distance = ({ x, y }: DropPosition) => Math.abs(start.x - x) + Math.abs(start.y - y)
 const place = candidates.sort((a, b) => distance(a) - distance(b)).find(({ x, y }) =>
  boxes.every(box => x + width <= box.x || x >= box.x + box.width || y + height <= box.y || y >= box.y + box.height),
 )
 if (!place) throw new Error('No clear space for this element. Arrange the view before adding it.')
 const next = structuredClone(view)
 next.nodes.push({ element: key, ...place, width, height })
 expandCanvas(next)
 routeEdges(next, view)
 return next
}

export function addViewConnection(view: SharedView, relation: string, from: string, to: string) {
 const lock = lockedAncestor(view, from)
 if (lock && lock === lockedAncestor(view, to)) throw new Error('Unlock the containing group before adding an internal connection.')
 const next = structuredClone(view)
 next.edges.push({ element: relation, from, to, points: [], label: [0, 0] })
 routeEdges(next, view)
 return next
}

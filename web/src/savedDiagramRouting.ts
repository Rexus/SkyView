import { anchor, approachPoint, compactRoute, routeLabel, routeSides, segments } from './sharedRouting.ts'
import type { RouteBox, RouteSegment } from './sharedRouting.ts'
import { followRoute, isLabelPosition, labelBounds, placeRouteLabels } from './relationshipLabels.ts'
import { boxKey, boxesOf, canvasBounds, expandCanvas, interiorLocked, lockedAncestor } from './sharedViews.ts'
import type { Point, SharedView } from './sharedViews.ts'
import { alignConnectorEnds, attachmentSide, bestConnector, clearConnector, freeAttachment, routingBounds, tangentAxis } from './connectorRoutes.ts'

const boxIndex = (view: SharedView) => new Map(boxesOf(view).map(box => [boxKey(box), box]))

function endpointParents(view: SharedView, from: string, to: string) {
 const boxes = boxIndex(view)
 return new Set([...parentKeys(boxes, from), ...parentKeys(boxes, to)])
}

function parentKeys(boxes: ReturnType<typeof boxIndex>, key: string) {
 const parents = new Set<string>()
 let parent = boxes.get(key)?.parent
 while (parent && !parents.has(parent)) { parents.add(parent); parent = boxes.get(parent)?.parent }
 return parents
}

export function canEditSavedConnector(view: SharedView, from: string, to: string) {
 const lock = lockedAncestor(view, from)
 return !lock || lock !== lockedAncestor(view, to)
}

export function editSavedConnector(view: SharedView, key: string, points: Point[], labels: ReadonlyMap<string, string>,
 endpoints?: Pick<SharedView['edges'][number], 'from' | 'to'>) {
 const edge = view.edges.find(candidate => candidate.element === key)
 if (!edge || !canEditSavedConnector(view, edge.from, edge.to)) throw new Error('Unlock the group to move its connectors.')
 const { from: fromKey, to: toKey } = endpoints ?? edge
 if (!canEditSavedConnector(view, fromKey, toKey)) throw new Error('Unlock the group to move its connectors.')
 const parents = endpointParents(view, fromKey, toKey)
 const obstacles = view.nodes.filter(node => !parents.has(node.element))
 const from = view.nodes.find(node => node.element === fromKey), to = view.nodes.find(node => node.element === toKey)
 if (!from || !to || (!view.presentation && points.length > 20) || !clearConnector(points, obstacles, [from, to]) ||
     !attachmentSide(points[0], from) || !attachmentSide(points.at(-1)!, to)) {
  throw new Error('The connector must stay clear of diagram boxes.')
 }
 const next = structuredClone(view)
 const adjusted = next.edges.find(candidate => candidate.element === key)!
 adjusted.from = fromKey
 adjusted.to = toKey
 adjusted.points = points
 adjusted.routeMoved = true
 if (adjusted.labelMoved) {
  adjusted.label = followRoute(edge.label, edge.points, points)
  expandCanvas(next, 12, [labelBounds(labels.get(key) ?? '', adjusted.label)])
  return next
 }
 placeSavedLabel(next, adjusted, labels, obstacles)
 return next
}

export function resetSavedConnectorRoute(view: SharedView, key: string) {
 const edge = view.edges.find(candidate => candidate.element === key)
 if (!edge?.routeMoved) return view
 if (!canEditSavedConnector(view, edge.from, edge.to)) throw new Error('Unlock the group to move its connectors.')
 const automatic = { ...edge }
 // The renderer uses the original points to preserve a custom label's offset.
 delete automatic.routeMoved
 return { ...view, edges: view.edges.map(candidate => candidate === edge ? automatic : candidate) }
}

function placeSavedLabel(view: SharedView, edge: SharedView['edges'][number], labels: ReadonlyMap<string, string>, obstacles: RouteBox[]) {
 const candidates = view.edges.map(candidate => ({
  points: candidate.points, text: labels.get(candidate.element) ?? '',
  fixed: candidate === edge ? undefined : candidate.label,
 }))
 expandCanvas(view)
 const label = placeRouteLabels(candidates, obstacles, canvasBounds(view))[view.edges.indexOf(edge)]
 edge.label = label?.position ?? routeLabel(edge.points)
 expandCanvas(view, 0)
}

export function moveSavedLabel(view: SharedView, key: string, position: Point | null, labels: ReadonlyMap<string, string>) {
 const edge = view.edges.find(candidate => candidate.element === key)
 if (!edge || !canEditSavedConnector(view, edge.from, edge.to) ||
     (position === null ? !edge.labelMoved || edge.points.length < 2 : !isLabelPosition(position))) return view
 const next = structuredClone(view)
 const adjusted = next.edges.find(candidate => candidate.element === key)!
 if (position === null) {
  delete adjusted.labelMoved
  const parents = endpointParents(view, edge.from, edge.to)
  placeSavedLabel(next, adjusted, labels, next.nodes.filter(node => !parents.has(node.element)))
 } else {
  adjusted.label = position
  adjusted.labelMoved = true
  expandCanvas(next, 12, [labelBounds(labels.get(key) ?? '', position)])
 }
 return next
}

// Keep the authored bends when the original attachment sides can still reach them.
function refitManualRoute(points: Point[], oldFrom: RouteBox, oldTo: RouteBox, from: RouteBox, to: RouteBox) {
 const end = (point: Point, before: RouteBox, after: RouteBox) => {
  const side = attachmentSide(point, before)
  if (!side) return
  const axis = tangentAxis(side)
  const adjusted = anchor(after, side)
  adjusted[axis] = axis === 1 ? after.y + Math.min(after.height, point[1] - before.y)
   : after.x + Math.min(after.width, point[0] - before.x)
  return { axis, point: adjusted }
 }
 const start = end(points[0], oldFrom, from), finish = end(points.at(-1)!, oldTo, to)
 if (!start || !finish) return
 if (points.length === 2) {
  return start.point[start.axis] === finish.point[start.axis] ? [start.point, finish.point] : undefined
 }
 const startBend: Point = [...points[1]], endBend: Point = [...points[points.length - 2]]
 startBend[start.axis] = start.point[start.axis]
 endBend[finish.axis] = finish.point[finish.axis]
 return compactRoute([start.point, startBend, ...points.slice(1, -1), endBend, finish.point])
}

export function routeEdges(view: SharedView, previous?: SharedView, improve = false,
 labels?: ReadonlyMap<string, string>, protectLockedRoutes = false,
) {
 const nodes = new Map(view.nodes.map(n => [n.element, n]))
 const old = new Map(previous?.nodes.map(n => [n.element, n]) ?? [])
 const boxes = boxIndex(view)
 const labelRoutes = new Map<SharedView['edges'][number], Parameters<typeof placeRouteLabels>[0][number]>()
 const distance = (edge: SharedView['edges'][number]) => {
  const a = nodes.get(edge.from)!, b = nodes.get(edge.to)!
  return Math.abs(a.x + a.width / 2 - b.x - b.width / 2) + Math.abs(a.y + a.height / 2 - b.y - b.height / 2)
 }
 const ordered = [...view.edges].sort((a, b) => distance(a) - distance(b))
 const geometry = ordered.map(edge => {
  const a = nodes.get(edge.from)!, b = nodes.get(edge.to)!
  const oa = old.get(edge.from), ob = old.get(edge.to)
  const fromParents = parentKeys(boxes, edge.from), toParents = parentKeys(boxes, edge.to)
  const ancestors = new Set([...fromParents, ...toParents])
  const obstacles = view.nodes.filter(n => !ancestors.has(n.element))
  const lockedInterior = [...fromParents].some(id => toParents.has(id) && interiorLocked(boxes.get(id)?.layout))
  const clear = clearConnector(edge.points, obstacles, [a, b])
  if (protectLockedRoutes && lockedInterior && !clear && previous && oa && ob &&
    clearConnector(edge.points, previous.nodes.filter(n => !ancestors.has(n.element)), [oa, ob])) {
   throw new Error(`Reset layout would obstruct the locked route of ${edge.element}.`)
  }
  // Preserve translated interior geometry. A moved unrelated obstacle can still
  // require rerouting an unlocked edge whose endpoints did not move.
  const sameTranslation = oa && ob && a.width === oa.width && a.height === oa.height &&
   b.width === ob.width && b.height === ob.height && a.x - oa.x === b.x - ob.x && a.y - oa.y === b.y - ob.y
  let preserve = edge.points.length >= 2 && sameTranslation && (lockedInterior || (clear && (!improve || edge.routeMoved)))
  if (!preserve && edge.routeMoved && edge.points.length >= 2 && !sameTranslation && oa && ob) {
   const route = refitManualRoute(edge.points, oa, ob, a, b)
   if (route && clearConnector(route, obstacles, [a, b])) {
    edge.label = edge.labelMoved ? followRoute(edge.label, edge.points, route) : routeLabel(route)
    edge.points = route
    preserve = true
   }
  }
  return { edge, a, b, ancestors, obstacles, preserve }
 })
 const preserved = geometry.filter(item => item.preserve).map(item => item.edge.points)
 const occupied: RouteSegment[] = preserved.flatMap(segments)
 const used = preserved.flatMap(points => [points[0], points.at(-1)!])
 for (const { edge, a, b, ancestors, obstacles, preserve } of geometry) {
  if (!preserve) {
   const before = edge.points
   edge.points = routeWithApproach(a, b, obstacles, occupied, used)
   delete edge.routeMoved
   edge.label = edge.labelMoved ? followRoute(edge.label, before, edge.points) : routeLabel(edge.points)
   occupied.push(...segments(edge.points))
   used.push(edge.points[0], edge.points.at(-1)!)
  }
  if (labels) {
   const headings = [...ancestors].flatMap(id => {
    const box = boxes.get(id)
    return box ? [{ x: box.x, y: box.y, width: box.width, height: 24 }] : []
   })
   labelRoutes.set(edge, { points: edge.points, text: labels.get(edge.element) ?? '', boxes: [...obstacles, ...headings],
    fixed: preserve || edge.labelMoved ? edge.label : undefined })
  }
 }
 expandCanvas(view, 0)
 if (labels) placeRouteLabels(view.edges.map(edge => labelRoutes.get(edge)!), view.nodes, canvasBounds(view, 8)).forEach((placement, i) => {
  if (placement && !labelRoutes.get(view.edges[i])?.fixed) view.edges[i].label = placement.position
 })
 if (labels) expandCanvas(view, 0, view.edges.flatMap(edge =>
  edge.labelMoved ? [labelBounds(labels.get(edge.element) ?? '', edge.label)] : []))
}

function routeWithApproach(a: RouteBox, b: RouteBox, obstacles: RouteBox[], occupied: RouteSegment[], used: Point[]) {
 const bounds = routingBounds(a, b)
 const ends = routeSides(a, b).flatMap(([from, to]) => {
  const start = freeAttachment(a, from, anchor(a, from), used), finish = freeAttachment(b, to, anchor(b, to), used)
  if (!start || !finish) return []
  const source = { box: a, side: from, points: approachPoint(start, from) }
  const target = { box: b, side: to, points: approachPoint(finish, to) }
  return [...alignConnectorEnds(source, target, used), { source, target }]
 })
 const pairs = ends.map(({ source, target }) => ({ source: source.points, target: target.points }))
 const best = bestConnector(pairs, obstacles, bounds, occupied, [a, b])
 if (best) return best.points
 throw new Error('No clear connector route. Move the boxes farther apart.')
}

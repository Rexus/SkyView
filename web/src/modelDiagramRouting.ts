import type { Edge } from '@xyflow/react'
import type { SceneNode } from './diagramScene'
import { anchor, approachPoint, compactRoute, facingSides, routeSides, segments } from './sharedRouting.ts'
import type { RouteBox, RouteSegment, RouteSide } from './sharedRouting.ts'
import { isLabelPosition, placeRouteLabels, routeMidpoint } from './relationshipLabels.ts'
import type { Point } from './sharedViews'
import { alignConnectorEnds, attachmentSide, bestConnector, clearConnector, freeAttachment, routingBounds, samePoint, type LabelEdits, type RouteEdits } from './connectorRoutes.ts'

type NodeGeometry = RouteBox & { glyph: SceneNode }
type End = 'source' | 'target'
const sides: RouteSide[] = ['left', 'right', 'top', 'bottom']

export function genericHandle(node: string, end: End, side: RouteSide) {
  const usual = end === 'source' ? 'right' : 'left'
  const suffix = end === 'source' ? 'out' : 'in'
  return side === usual ? `${node}-generic-${suffix}` : `${node}-generic-${side}-${suffix}`
}

export const genericHandles = (node: string) => sides.flatMap(side =>
  (['source', 'target'] as const).map(type => ({ side, type, id: genericHandle(node, type, side) })),
)

export function portHandle(id: string, end: End, side: 'left' | 'right') {
  if (end === 'source' && side === 'right') return `${id}-out`
  if (end === 'target' && side === 'left') return `${id}-in`
  return `${end}:${id}:${side}`
}

function endpoint(node: string, box: NodeGeometry, handle: string | null | undefined, type: End, side: RouteSide, portSide?: 'left' | 'right') {
  const port = box.glyph.ports.find(port => handle === `${port.id}-${type === 'source' ? 'out' : 'in'}`)
  if (handle && handle !== genericHandle(node, type, type === 'source' ? 'right' : 'left') && !port) return undefined
  const nativeSide = portSide ?? (type === 'source' ? 'right' : 'left')
  const realSide = port ? nativeSide : side
  const base = anchor(box, realSide, port?.y)
  return {
    group: JSON.stringify([node, realSide, port?.id]), box, base, port, fixed: !!port, side: realSide,
    handle: port ? portHandle(port.id, type, nativeSide) : genericHandle(node, type, side),
    points: approachPoint(base, realSide) as Point[],
  }
}

type Endpoint = NonNullable<ReturnType<typeof endpoint>>
type PortBranch = { end: Endpoint; peer: Endpoint }

function portSides(a: NodeGeometry, b: NodeGeometry): ['left' | 'right', 'left' | 'right'] {
  if (a.x + a.width <= b.x) return ['right', 'left']
  if (b.x + b.width <= a.x) return ['left', 'right']
  // Stacked cards can run alongside one another on the side of the peer.
  const side = a.x + a.width / 2 <= b.x + b.width / 2 ? 'left' : 'right'
  return [side, side]
}

function distribute(branches: PortBranch[]) {
  if (branches.length < 2) return
  const { end: { base, side } } = branches[0]
  const [x, y] = base
  const outward = side === 'left' ? -1 : 1
  const verticalOffset = ({ peer }: PortBranch) => peer.base[1] - y
  const bearing = (branch: PortBranch) =>
    Math.atan2(Math.abs(verticalOffset(branch)), (branch.peer.base[0] - x) * outward)
  // Give the most aligned branch the straight approach. The rest share a
  // junction and change angle as their ports move away from that axis.
  const [, ...angled] = branches.sort((a, b) => bearing(a) - bearing(b))
  const gaps = branches.map(branch => (branch.peer.base[0] - x) * outward).filter(gap => gap > 0)
  const reach = Math.min(28, ...gaps.map(gap => gap / 2 - 8))
  if (reach < 8) return
  const above: PortBranch[] = [], below: PortBranch[] = []
  for (const branch of angled) {
    const offset = verticalOffset(branch)
    const goesAbove = offset < 0 || (offset === 0 && above.length <= below.length)
    const lane = goesAbove ? above : below
    lane.push(branch)
  }
  for (const lane of [above, below]) {
    if (!lane.length) continue
    lane.sort((a, b) => Math.abs(verticalOffset(a)) - Math.abs(verticalOffset(b)))
    const spacing = Math.min(5, 48 / lane.length)
    const scale = 48 / Math.max(48, Math.abs(verticalOffset(lane.at(-1) ?? branches[0])))
    let previous = 0
    for (const [index, branch] of lane.entries()) {
      const desired = Math.abs(verticalOffset(branch)) * scale
      const distance = Math.min(48 - spacing * (lane.length - index - 1), Math.max(previous + spacing, desired))
      const offset = lane === above ? -distance : distance
      branch.end.points = [base, [x + outward * 8, y], [x + outward * (8 + reach), y + offset]]
      previous = distance
    }
  }
}

export function routeModelEdges(edges: Edge[], boxes: Map<string, NodeGeometry>, annotations: RouteBox[] = [], overrides: RouteEdits = {}, labelOverrides: LabelEdits = {}): Edge[] {
  const occupied: RouteSegment[] = []
  const used: Point[] = [...boxes.values()].flatMap(box => box.glyph.ports.flatMap(port =>
    [anchor(box, 'left', port.y), anchor(box, 'right', port.y)]))
  const obstacles = [...boxes.values(), ...annotations]
  const groups = new Map<string, PortBranch[]>()
  const ends = edges.map(edge => {
    const a = boxes.get(edge.source), b = boxes.get(edge.target)
    if (!a || !b) return undefined
    const [from, to] = a === b ? ['right', 'bottom'] as const : facingSides(a, b)
    let source = endpoint(edge.source, a, edge.sourceHandle, 'source', from)
    let target = endpoint(edge.target, b, edge.targetHandle, 'target', to)
    if (!source || !target) return undefined
    if (source.port && target.port && a !== b) {
      const [start, end] = portSides(a, b)
      source = endpoint(edge.source, a, edge.sourceHandle, 'source', from, start)!
      target = endpoint(edge.target, b, edge.targetHandle, 'target', to, end)!
    }
    for (const [end, peer] of [[source, target], [target, source]]) {
      if (!end.port) continue
      const group = groups.get(end.group) ?? []
      group.push({ end, peer })
      groups.set(end.group, group)
    }
    return { source, target }
  })
  for (const group of groups.values()) distribute(group)
  const reserveRoute = (points: Point[], pair: { source: Endpoint; target: Endpoint }) => {
    // The first eight units are a junction only for branches of the same port.
    const lines = segments(points)
    for (const [end, i, j] of [[pair.source, 0, 0], [pair.target, lines.length - 1, 1]] as const) {
      if (!end.port || (groups.get(end.group)?.length ?? 0) < 2) continue
      const line = lines[i], at = line[j], next = line[1 - j]
      if (at[1] === next[1]) line[j] = [at[0] + Math.sign(next[0] - at[0]) * Math.min(8, Math.abs(next[0] - at[0])), at[1]]
    }
    occupied.push(...lines.filter(([a, b]) => !samePoint(a, b) && (a[0] === b[0] || a[1] === b[1])))
    used.push(points[0], points.at(-1)!)
  }
  const paths = ends.map((pair, i): Point[] => {
    const edge = edges[i], points = overrides[edge.id]
    if (!pair || !Array.isArray(points) || !clearConnector(points, obstacles, [pair.source.box, pair.target.box])) return []
    const { source, target } = pair
    const from = attachmentSide(points[0], source.box), to = attachmentSide(points.at(-1)!, target.box)
    if (!from || !to) return []
    const restoredSource = endpoint(edge.source, source.box, edge.sourceHandle, 'source', from,
      from === 'left' || from === 'right' ? from : undefined)!
    const restoredTarget = endpoint(edge.target, target.box, edge.targetHandle, 'target', to,
      to === 'left' || to === 'right' ? to : undefined)!
    if (source.port && !samePoint(points[0], restoredSource.base) ||
        target.port && !samePoint(points.at(-1), restoredTarget.base)) return []
    ends[i] = { source: restoredSource, target: restoredTarget }
    reserveRoute(points, ends[i]!)
    return points
  })
  const order = ends.flatMap((pair, i) => pair ? [{ i, pair, aligned: straightPorts(pair), distance: centerDistance(pair.source.box, pair.target.box) }] : [])
    .sort((a, b) => Number(b.aligned) - Number(a.aligned) || a.distance - b.distance)
  for (const { i, pair } of order) {
    if (paths[i].length) continue
    const edge = edges[i]
    const { source, target } = pair
    // Give shorter relationships the direct lane before routing longer branches.
    const sides = source.port && target.port ? [] : routeSides(source.box, target.box)
    const defaultCandidates = [pair, ...sides.map(([from, to]) => {
      const a = source.port ? source : endpoint(edge.source, source.box, edge.sourceHandle, 'source', from)!
      const b = target.port ? target : endpoint(edge.target, target.box, edge.targetHandle, 'target', to)!
      return { source: a, target: b }
    })]
    // Both glyphs of a named port represent the same native endpoint. Try
    // either face for a single branch, retaining the approach of shared ports.
    const otherFace = (end: Endpoint, type: End) => {
      if (!end.port || source.box === target.box || groups.get(end.group)?.length !== 1) return
      const side = end.side === 'left' ? 'right' : 'left'
      const alternate = endpoint(edge[type], end.box, type === 'source' ? edge.sourceHandle : edge.targetHandle, type, side, side)
      if (alternate && !groups.has(alternate.group)) return alternate
    }
    const otherSource = otherFace(source, 'source'), otherTarget = otherFace(target, 'target')
    const candidates = defaultCandidates.flatMap(({ source, target }) =>
      (otherSource ? [source, otherSource] : [source]).flatMap(start =>
        (otherTarget ? [target, otherTarget] : [target]).map(end => ({ source: start, target: end }))))
    const reserve = (end: Endpoint) => {
      if (end.fixed) return end
      const point = freeAttachment(end.box, end.side, end.points[0], used)
      return point && { ...end, points: approachPoint(point, end.side) }
    }
    const tested = new Set<string>()
    const options = candidates.flatMap(({ source, target }) => {
      const key = source.side + ':' + target.side
      if (tested.has(key)) return []
      tested.add(key)
      const a = reserve(source), b = reserve(target)
      return a && b ? [...alignConnectorEnds(a, b, used), { source: a, target: b }] : []
    })
    const bounds = routingBounds(source.box, target.box)
    const pairs = options.map(ends => ({ ends, source: ends.source.points, target: ends.target.points }))
    const best = bestConnector(pairs, obstacles, bounds, occupied, [source.box, target.box]) ?? (source.points.length > 2 || target.points.length > 2
      ? bestConnector(pairs.map(pair => ({ ...pair,
        source: pair.source.length > 2 ? approachPoint(source.base, source.side) : pair.source,
        target: pair.target.length > 2 ? approachPoint(target.base, target.side) : pair.target,
      })), obstacles, bounds, occupied, [source.box, target.box]) : undefined)
    if (!best) continue
    paths[i] = best.points
    ends[i] = best.pair.ends
    reserveRoute(best.points, best.pair.ends)
  }
  const labelInputs = paths.map((points, i) => {
    const saved = labelOverrides[edges[i].id]
    let fixed = isLabelPosition(saved) ? saved : undefined
    if (points.length >= 2 && saved && !Array.isArray(saved) && isLabelPosition(saved.offset)) {
      const [x, y] = routeMidpoint(points)
      fixed = [x + saved.offset[0], y + saved.offset[1]]
    }
    return { points, text: String(edges[i].label ?? ''), fixed, showLeader: true }
  })
  const labels = placeRouteLabels(labelInputs, obstacles)
  const gaps = crossingGaps(paths)
  return edges.map((edge, i) => {
    const pair = ends[i]
    const points = paths[i]
    if (!pair || points.length < 2) return { ...edge, data: { ...edge.data, unrouted: true } }
    return { ...edge, sourceHandle: pair.source.handle, targetHandle: pair.target.handle, data: {
      ...edge.data, points, anchors: [pair.source.base, pair.target.base], gaps: gaps[i],
      movableAttachments: { source: !pair.source.port, target: !pair.target.port },
      labelPosition: labels[i]?.position, labelBounds: labels[i]?.bounds, labelLeader: labels[i]?.leader,
      labelMoved: !!labelInputs[i].fixed,
    } }
  })
}

function straightPorts({ source, target }: { source: Endpoint; target: Endpoint }) {
  return source.fixed && target.fixed && source.points.length === 2 && target.points.length === 2 &&
    source.base[1] === target.base[1] && source.side !== target.side
}

function centerDistance(a: RouteBox, b: RouteBox) {
 return Math.abs(a.x + a.width / 2 - b.x - b.width / 2) + Math.abs(a.y + a.height / 2 - b.y - b.height / 2)
}

function crossingGaps(paths: Point[][]): Point[][] {
  const legs = paths.map(points => segments(compactRoute(points)))
  const vertical: { x: number; top: number; bottom: number; route: number }[] = []
  legs.forEach((routeLegs, route) => {
    for (const [[x, y], [u, v]] of routeLegs) {
      if (x === u && Math.abs(y - v) > 18) vertical.push({ x, top: Math.min(y, v), bottom: Math.max(y, v), route })
    }
  })
  vertical.sort((a, b) => a.x - b.x)
  return legs.map((routeLegs, route) => {
    const crossings: Point[] = []
    const seen = new Set<string>()
    for (const [[x, y], [u, v]] of routeLegs) {
      if (y !== v || Math.abs(x - u) <= 18) continue
      const left = Math.min(x, u) + 9, right = Math.max(x, u) - 9
      let low = 0, high = vertical.length
      while (low < high) {
        const middle = (low + high) >>> 1
        if (vertical[middle].x <= left) low = middle + 1
        else high = middle
      }
      for (let i = low; i < vertical.length && vertical[i].x < right; i++) {
        const cross = vertical[i]
        const key = cross.x + ':' + y
        if (cross.route !== route && cross.top + 9 < y && y < cross.bottom - 9 &&
          !seen.has(key)) {
          seen.add(key)
          crossings.push([cross.x, y])
        }
      }
    }
    return crossings
  })
}

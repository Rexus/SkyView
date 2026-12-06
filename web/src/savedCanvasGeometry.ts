import type { DiagramScene } from './diagramScene.ts'
import { labelBounds } from './relationshipLabels.ts'
import { boxesOf, canvasBounds } from './sharedViews.ts'
import type { Box, Point, SharedView } from './sharedViews.ts'

type Rect = Pick<Box, 'x' | 'y' | 'width' | 'height'>

function contentBounds(view: SharedView, scene: DiagramScene | null): Rect | undefined {
 const point = ([x, y]: Point): Rect => ({ x, y, width: 0, height: 0 })
 const boxes: Rect[] = [
  ...boxesOf(view),
  ...view.edges.flatMap(edge => [...edge.points, edge.label].map(point)),
  ...(scene?.edges.flatMap(edge => [
   ...edge.points.map(point), ...(edge.labelLeader ?? []).map(point),
   ...(edge.label && edge.labelPosition ? [labelBounds(edge.label, edge.labelPosition)] : []),
  ]) ?? []),
 ]
 if (!boxes.length) return
 const x = Math.min(...boxes.map(box => box.x)), y = Math.min(...boxes.map(box => box.y))
 const right = Math.max(...boxes.map(box => box.x + box.width))
 const bottom = Math.max(...boxes.map(box => box.y + box.height))
 return { x, y, width: right - x, height: bottom - y }
}

export function resizeCanvas(view: SharedView, size: Pick<Box, 'width' | 'height'>, scene: DiagramScene | null): SharedView {
 const { width, height } = size
 if (!Number.isFinite(width) || !Number.isFinite(height) || width <= 0 || height <= 0) {
  throw new Error('Canvas width and height must be positive finite numbers.')
 }
 if (width === view.width && height === view.height) return view
 const { x, y } = canvasBounds(view)
 const measured = contentBounds(view, scene)
 if (measured && (measured.x < x || measured.y < y ||
  measured.x + measured.width > x + width || measured.y + measured.height > y + height)) {
  throw new Error('This size would clip diagram contents. Enter a larger size or use Fit canvas to contents.')
 }
 if (!Number.isFinite(x + width) || !Number.isFinite(y + height)) throw new Error('The canvas size is too large.')
 return { ...view, width, height }
}

export function fitCanvas(view: SharedView, scene: DiagramScene | null): SharedView {
 const measured = contentBounds(view, scene)
 if (!measured) return view
 const padding = view.layout?.padding || 24
 const x = Math.floor(measured.x - padding), y = Math.floor(measured.y - padding)
 const width = Math.max(300, Math.ceil(measured.x + measured.width + padding) - x)
 const height = Math.max(200, Math.ceil(measured.y + measured.height + padding) - y)
 if (x === (view.origin?.[0] ?? 0) && y === (view.origin?.[1] ?? 0) &&
  width === view.width && height === view.height) return view
 const next = { ...view, width, height }
 if (x || y) next.origin = [x, y]
 else delete next.origin
 return next
}

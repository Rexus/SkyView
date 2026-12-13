export interface ScenePort { id: string; name: string; type: string; y: number }
export interface SceneNode { key: string; label?: string; elementId?: string; declarationId?: string; annotation?: boolean; parent?: string; x: number; y: number; width: number; height: number; minWidth?: number; minHeight?: number; svg: string; ports: ScenePort[] }
export interface SceneEdge {
  key: string
  elementId: string
  from: string
  to: string
  sourcePort?: boolean
  targetPort?: boolean
  points: [number, number][]
  editPoints?: [number, number][]
  authoredPoints?: [number, number][]
  gaps?: [number, number][]
  routeIssue?: string
  unrouted?: boolean
  label: string
  labelPosition?: [number, number]
  svg: string
  labelLeader?: [[number, number], [number, number]]
}
export interface DiagramScene { svg: string; resources: string; nodes: SceneNode[]; edges: SceneEdge[]; omitted?: Record<string, string>; diagnostics?: string[] }
export const sceneNodeId = (node: SceneNode) => node.elementId || `annotation:${node.key}`

// The canonical export embeds both palettes. Select only the document theme;
// native drawing, project colour overrides and geometry remain backend-owned.
export function themedDiagramSVG(svg: string, theme: string | undefined): string {
 return svg.replace(/^(<svg\b[^>]*\bdata-theme=")light(")/, `$1${theme === 'dark' ? 'dark' : 'light'}$2`)
}

export function parentFirst(nodes: SceneNode[]): SceneNode[] {
 const remaining = [...nodes], result: SceneNode[] = [], placed = new Set<string>()
 while (remaining.length) {
  const index = remaining.findIndex(n => !n.parent || placed.has(n.parent))
  if (index < 0) throw new Error('The diagram contains an unresolved or cyclic parent.')
  const [node] = remaining.splice(index, 1); result.push(node); placed.add(node.key)
 }
 return result
}
export function relativePosition(node: SceneNode, scene: DiagramScene) {
 const parent = scene.nodes.find(n => n.key === node.parent)
 return { x: node.x - (parent?.x || 0), y: node.y - (parent?.y || 0) }
}

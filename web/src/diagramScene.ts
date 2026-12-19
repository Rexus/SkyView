import type { SysmlElement } from './types'

export interface ScenePort { id: string; name: string; type: string; y: number }
export interface SceneNode { key: string; label?: string; elementId?: string; declarationId?: string; annotation?: boolean; parent?: string; x: number; y: number; width: number; height: number; minWidth?: number; minHeight?: number; portMinHeight?: number; defaultWidth?: number; defaultHeight?: number; svg: string; ports: ScenePort[] }
export interface SceneEdge {
  key: string
  elementId: string
  declarationId?: string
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
export interface DiagramScene { svg: string; resources: string; nodes: SceneNode[]; edges: SceneEdge[]; omitted?: Record<string, string>; omittedContextual?: Record<string, SysmlElement>; diagnostics?: string[] }
export const sceneNodeId = (node: SceneNode) => node.elementId || `annotation:${node.key}`

const sceneHeader = 'SkyView-Scene-Revision'
const recentScenes = new Map<string, { tag: string; scene: DiagramScene }>()

// Each tab retains at most six saved drawings of up to 512 Ki characters
// each. The server rechecks the source, layout and colours before reuse.
export async function previewScene(url: string, body: string, headers: Record<string, string>, signal: AbortSignal, saved: boolean) {
 const cached = saved ? recentScenes.get(url) : undefined
 const response = await fetch(url, {
  method: 'POST', signal, body, headers: cached ? { ...headers, [sceneHeader]: cached.tag } : headers,
 })
 if (!response.ok) throw new Error((await response.json()).error || 'This layout cannot be rendered.')
 const tag = response.headers.get(sceneHeader)
 if (response.status === 204) {
  if (!cached || cached.tag !== tag) throw new Error('The saved diagram could not be verified.')
  // A confirmed layout must reset transient drag positions even if the user
  // undid a move before the debounced draft preview started.
  return { ...cached.scene }
 }
 if (!saved || !tag) return await response.json() as DiagramScene
 const text = await response.text()
 const scene: DiagramScene = JSON.parse(text)
 if (!signal.aborted && text.length <= 512 * 1024) {
  recentScenes.delete(url)
  recentScenes.set(url, { tag, scene })
  if (recentScenes.size > 6) recentScenes.delete(recentScenes.keys().next().value!)
 }
 return scene
}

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

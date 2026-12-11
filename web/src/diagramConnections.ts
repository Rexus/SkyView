import type { Connection } from '@xyflow/react'
import type { SysmlElement, SysmlModel } from './types'
import { byId, portsOf } from './utils.ts'

type PortEndpoint = { nodeId: string; portId: string }
export type DiagramPortConnection = { from: PortEndpoint; to: PortEndpoint }
export type AddDiagramConnection = (connection: DiagramPortConnection) => Promise<SysmlElement | undefined>
type HandleConnection = Pick<Connection, 'source' | 'target'> & Partial<Pick<Connection, 'sourceHandle' | 'targetHandle'>>

export const relationshipFromHandle = 'draw-relationship-out'
export const relationshipToHandle = 'draw-relationship-in'

/** Frames and generic route handles never become native connector ends. */
export function resolveDiagramPortConnection(model: SysmlModel, params: HandleConnection): DiagramPortConnection | undefined {
 const portFor = (id: string, handle: string | null | undefined, suffix: string) => {
  const part = byId(model, id)
  if (!part || part.kind !== 'part' || part.isDef || part.implicit || part.declarationId || !handle?.endsWith(suffix)) return
  const port = portsOf(model, part).find(port => !port.isDef && port.id === handle.slice(0, -suffix.length))
  if (port) return { part, port }
 }
 const source = portFor(params.source, params.sourceHandle, '-out')
 const target = portFor(params.target, params.targetHandle, '-in')
 if (!source || !target || source.part.parentId !== target.part.parentId ||
   (source.part.id === target.part.id && source.port.id === target.port.id)) return
 const from = { nodeId: source.part.id, portId: source.port.id }, to = { nodeId: target.part.id, portId: target.port.id }
 const equal = (node: string | undefined, port: string | undefined, endpoint: PortEndpoint) =>
  node === endpoint.nodeId && port === endpoint.portId
 const exists = model.elements.some(link => link.kind === 'connection' && !link.isDef && link.parentId === source.part.parentId &&
   (equal(link.sourceNodeId, link.sourceId, from) && equal(link.targetNodeId, link.targetId, to) ||
    equal(link.sourceNodeId, link.sourceId, to) && equal(link.targetNodeId, link.targetId, from)))
 if (!exists) return { from, to }
}

/** Resolve the real handles, leaving reference syntax and scope checks to the server. */
export async function connectModelPorts(model: SysmlModel, params: Connection, add: AddDiagramConnection) {
 const connection = resolveDiagramPortConnection(model, params)
 if (connection) return add(connection)
}

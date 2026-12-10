import { referenceName } from './modelTypes.ts'
import type { FileResponse, SysmlElement } from './types'
import { childrenOf, portsOf } from './utils.ts'

type Endpoint = { name: string; reference: string; partId?: string; portId?: string }
const occurrenceKinds = new Set(['part', 'item', 'occurrence'])

export function isConnectionFeature(element: SysmlElement) {
  return Boolean(element.name) && !element.isDef && (element.kind === 'port' || occurrenceKinds.has(element.kind))
}

/** Present relative paths from the native owner, using real and inherited ports. */
export function connectionEndpoints(file: FileResponse, owner: SysmlElement): Endpoint[] {
  const { model } = file
  const content = new TextEncoder().encode(file.content)
  const decoder = new TextDecoder()
  const ports = new Map<string, Endpoint>()
  const occurrences = new Map<string, Endpoint>()

  function segment(element: SysmlElement) {
    const span = element.spans.name
    if ((!element.file || element.file === file.name) && span && span.end > span.start) {
      return decoder.decode(content.subarray(span.start, span.end))
    }
    return referenceName(element.name)
  }

  function walk(container: SysmlElement, prefix: string) {
    for (const port of portsOf(model, container)) {
      if (!isConnectionFeature(port)) continue
      const reference = prefix + segment(port)
      ports.set(reference, { name: port.name, reference, partId: container.id, portId: port.id })
    }
    for (const child of childrenOf(model, container.id)) {
      if (child.kind === 'port' || !isConnectionFeature(child)) continue
      const reference = prefix + segment(child)
      occurrences.set(reference, { name: child.name, reference })
      walk(child, reference + '.')
    }
  }
  walk(owner, '')
  return [...ports.values(), ...occurrences.values()]
}

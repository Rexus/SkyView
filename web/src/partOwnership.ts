import type { FileResponse, SysmlElement } from './types'

export type PartOwnerChoices = { into: SysmlElement[]; out?: SysmlElement }

export function isPartOwnershipCandidate(element?: SysmlElement): element is SysmlElement {
  return !!element && element.kind === 'part' && !element.isDef && !element.implicit && !element.declarationId &&
    element.spans.name.end > element.spans.name.start && !element.direction && !element.redefines && !element.specializes
}

export function partOwnerChoices(file: FileResponse, id: string): PartOwnerChoices | undefined {
  const local = file.model.elements.filter(element => !element.implicit && !element.declarationId &&
    (!element.file || element.file === file.name))
  const part = local.find(element => element.id === id)
  if (!isPartOwnershipCandidate(part)) return
  const owner = local.find(element => element.id === part.parentId)
  if (!owner || !['part', 'package', 'root'].includes(owner.kind)) return

  const into = local.filter(element => element.id !== id && element.parentId === owner.id && isPartOwnershipCandidate(element))
  const out = owner.kind === 'part'
    ? local.find(element => element.id === owner.parentId && ['part', 'package', 'root'].includes(element.kind))
    : undefined
  return { into, out }
}

export const partOwnerName = (element: SysmlElement) => element.kind === 'root' ? 'Model root' : element.qname

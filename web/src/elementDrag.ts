import type { SysmlElement } from './types'

export const elementDragType = 'application/x-skyview-element'
export const partDragType = 'application/x-skyview-new-part'

const drawableKinds = new Set([
 'part', 'item', 'package', 'requirement', 'action', 'state', 'use case', 'occurrence',
 'analysis', 'analysis case', 'verification', 'verification case', 'calc',
 'enum', 'view', 'viewpoint', 'concern', 'comment', 'metadata',
])

export const canPlaceElement = (element: SysmlElement) =>
 !element.implicit && (drawableKinds.has(element.kind) || element.kind === 'interface' && element.isDef)

type ElementDrag = { project: string; file: string; id: string }
export type DropPosition = { x: number; y: number }

export function startElementDrag(transfer: DataTransfer, element: ElementDrag) {
 transfer.setData(elementDragType, JSON.stringify(element))
 transfer.effectAllowed = 'copy'
}

export function readElementDrag(transfer: DataTransfer): ElementDrag | undefined {
 try {
  const value = JSON.parse(transfer.getData(elementDragType))
  return value && typeof value.project === 'string' && typeof value.file === 'string' &&
   typeof value.id === 'string' && value.id ? value : undefined
 } catch {
  return undefined
 }
}

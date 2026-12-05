import type { NewElement } from './api'
import type { DropPosition } from './elementDrag'
import type { SharedView } from './sharedViews'
import type { FileResponse, SysmlElement } from './types'
import { byId, portsOf } from './utils'

export type CreatedElement = { file: FileResponse; element: SysmlElement }
export type ViewPlacement = { before: SharedView; after: SharedView }
export type CreateDiagramElement = (declaration: NewElement,
  place?: (created: CreatedElement) => ViewPlacement | undefined) => Promise<CreatedElement | undefined>

export type DiagramAuthoring = {
  create?: CreateDiagramElement
  rename: (id: string) => void
  showInCode: (element: SysmlElement) => void
}

export type MenuItem = { label: string; shortcut?: string; disabled?: boolean; description?: string; run: () => void }
export type DiagramMenuTarget = { element?: SysmlElement; nodeKey?: string; edgeKey?: string; point: DropPosition }
export type DiagramCreation = {
  menu: (target: DiagramMenuTarget) => MenuItem[]
  addPart?: (point: DropPosition) => void
}

export function partOwner(element: SysmlElement | undefined): element is SysmlElement {
  return !!element && ['root', 'package', 'part'].includes(element.kind) && !element.implicit
}

function typeReference(file: FileResponse, element: SysmlElement) {
  const segments: string[] = []
  const source = new TextEncoder().encode(file.content)
  const decoder = new TextDecoder()
  for (let item: SysmlElement | undefined = element; item && item.kind !== 'root'; item = byId(file.model, item.parentId)) {
    const { start, end } = item.spans.name
    segments.unshift(decoder.decode(source.subarray(start, end)))
  }
  return segments.join('::')
}

export function diagramCreation({ file, owner, actions, create, openConnection }: {
  file: FileResponse
  owner?: SysmlElement
  actions?: DiagramAuthoring
  create?: (request: NewElement, point?: DropPosition) => void
  openConnection?: (owner: string, part?: string) => void
}): DiagramCreation {
  return {
    addPart: create && partOwner(owner) ? point => create({ parent: owner.id, kind: 'part', isDef: false }, point) : undefined,
    menu: ({ element, point }) => {
      const items: MenuItem[] = []
      const addPart = (parent: SysmlElement, label: string, options: Partial<NewElement> = {}, position?: DropPosition) => {
        items.push({ label, run: () => create?.({ parent: parent.id, kind: 'part', isDef: false, ...options }, position) })
      }
      if (create && !element && partOwner(owner)) {
        addPart(owner, 'Add part', {}, point)
        addPart(owner, 'Add part definition', { isDef: true }, point)
        addPart(owner, 'Add part and new definition', { withDefinition: true }, point)
        if (openConnection) items.push({ label: 'Add connection…', run: () => openConnection(owner.id) })
      }
      if (create && element?.kind === 'part') {
        addPart(element, 'Add child part')
        items.push({ label: 'Add port', run: () => create({ parent: element.id, kind: 'port', isDef: false }) })
        const parent = byId(file.model, element.parentId)
        if (element.isDef && partOwner(parent)) {
          addPart(parent, 'Create typed part', { type: typeReference(file, element) })
        }
        if (!element.isDef && parent && openConnection && portsOf(file.model, element).some(port => !port.isDef)) {
          items.push({ label: 'Connect ports…', run: () => openConnection(parent.id, element.id) })
        }
      } else if (create && element?.kind === 'package') {
        addPart(element, 'Add part to package')
        addPart(element, 'Add part definition to package', { isDef: true })
      }
      if (actions && element) {
        if (create && element.name !== '' && !element.implicit && element.spans.name.end > element.spans.name.start) {
          items.push({ label: 'Rename…', run: () => actions.rename(element.id) })
        }
        items.push({ label: 'Show in Code', run: () => actions.showInCode(element) })
      }
      return items
    },
  }
}

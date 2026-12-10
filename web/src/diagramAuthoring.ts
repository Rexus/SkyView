import type { NewElement } from './api'
import type { DropPosition } from './elementDrag'
import type { SharedView } from './sharedViews'
import type { FileResponse, SysmlElement } from './types'
import { byId, portsOf } from './utils.ts'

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
  commands: (element?: SysmlElement) => MenuItem[]
  addPart?: (point: DropPosition) => void
}

const structuralKinds = ['part', 'item', 'attribute', 'port']
const connectionOwners = ['root', 'package', 'part']
const structuralOwners = [...connectionOwners, 'item', 'port']

function allowsUsage(owner: SysmlElement, kind: string) {
  return owner.kind !== 'port' || kind === 'attribute' || kind === 'port'
}

function typeReference(file: FileResponse, element: SysmlElement) {
  const segments: string[] = []
  const source = new TextEncoder().encode(file.content)
  const decoder = new TextDecoder()
  for (let item: SysmlElement | undefined = element; item && item.kind !== 'root'; item = byId(file.model, item.parentId)) {
    const { start, end } = item.spans.name
    if (end <= start) return ''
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
  const writable = (element: SysmlElement | undefined): element is SysmlElement =>
    !!element && !element.implicit && (!element.file || element.file === file.name) &&
    file.model.elements.some(local => local.id === element.id)
  const ownerOf = (element: SysmlElement | undefined): element is SysmlElement =>
    writable(element) && structuralOwners.includes(element.kind)

  const connectionCommand = (element?: SysmlElement): MenuItem | undefined => {
    if (!create || !openConnection) return
    if (!element && writable(owner) && connectionOwners.includes(owner.kind)) {
      return { label: 'Add connection…', run: () => openConnection(owner.id) }
    }
    if (!writable(element) || element.kind !== 'part' || element.isDef) return
    const container = byId(file.model, element.parentId)
    if (writable(container) && connectionOwners.includes(container.kind) && portsOf(file.model, element).some(port => !port.isDef)) {
      return { label: 'Connect ports…', run: () => openConnection(container.id, element.id) }
    }
  }
  const creationCommands = (element?: SysmlElement, point?: DropPosition) => {
    const items: MenuItem[] = []
    if (!create) return items
    const add = (label: string, parent: SysmlElement, kind: string,
      options: Partial<NewElement> = {}, position?: DropPosition) => {
      const description = parent.kind === 'root' ? 'In the model root' : `Inside ${parent.qname}`
      items.push({ label, description, run: () => create({ parent: parent.id, kind, isDef: false, ...options }, position) })
    }
    const parent = element ?? owner
    if (ownerOf(parent)) {
      for (const kind of structuralKinds) {
        const usage = allowsUsage(parent, kind)
        if (usage) add(kind === 'part' && element?.kind === 'part' ? 'Add child part' : `Add ${kind}`, parent, kind, {}, point)
        add(`Add ${kind} definition`, parent, kind, { isDef: true }, point)
        if (usage && kind === 'part') add('Add part and new definition', parent, kind, { withDefinition: true }, point)
      }
    }
    if (writable(element)) {
      const container = byId(file.model, element.parentId)
      if (element.isDef && structuralKinds.includes(element.kind) && ownerOf(container) && allowsUsage(container, element.kind)) {
        const type = typeReference(file, element)
        if (type) add(`Create typed ${element.kind}`, container, element.kind, { type })
      }
    }
    return items
  }
  return {
    addPart: create && ownerOf(owner) && allowsUsage(owner, 'part')
      ? point => create({ parent: owner.id, kind: 'part', isDef: false }, point) : undefined,
    commands: element => {
      let items = creationCommands(element)
      if (element && !items.length) items = creationCommands()
      const connection = connectionCommand(element) ?? connectionCommand()
      if (connection) items.push(connection)
      return items
    },
    menu: ({ element, point }) => {
      const items = creationCommands(element, element ? undefined : point)
      const connection = connectionCommand(element)
      if (connection) items.push(connection)
      if (actions && element) {
        if (create && writable(element) && element.name !== '' && element.spans.name.end > element.spans.name.start) {
          items.push({ label: 'Rename…', run: () => actions.rename(element.id) })
        }
        items.push({ label: 'Show in Code', run: () => actions.showInCode(element) })
      }
      return items
    },
  }
}

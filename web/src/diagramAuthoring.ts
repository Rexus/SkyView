import type { NewElement, NewRelationship } from './api'
import type { DropPosition } from './elementDrag'
import type { SharedView } from './sharedViews'
import type { FileResponse, SysmlElement } from './types'
import type { RealizationDefinition, RealizationLibrary } from './projects'
import { compatibleRealizationDefinitions } from './realizationLibrary.ts'
import { partOwnerChoices, partOwnerName, type PartOwnerChoices } from './partOwnership.ts'
import { canMoveToFile, moveFileOwners } from './moveFile.ts'
import { byId, childrenOf, editCapabilities, portsOf } from './utils.ts'

export type CreatedElement = { file: FileResponse; element: SysmlElement }
export type ViewPlacement = { before: SharedView; after: SharedView }
export type PlaceRelationship = (created: CreatedElement, exposeEndpoints?: boolean) => ViewPlacement | undefined
export type CreateDiagramElement = (declaration: NewElement,
  place?: (created: CreatedElement) => ViewPlacement | undefined) => Promise<CreatedElement | undefined>
export type LibraryTypeRequest = {
  owner: SysmlElement
  kind: string
  name: string
  apply: (type: string) => void
}

export type DiagramAuthoring = {
  create?: CreateDiagramElement
  namedPart?: { owner: string; open: () => void }
  rename: (id: string) => void
  showInCode: (element: SysmlElement) => void
  openProperties?: (id: string) => void
  deleteElement?: (id: string) => void
  movePart?: (id: string, parentId: string) => void
  choosePartOwner?: (id: string) => void
  moveToFile?: (id: string) => void
  movingPart?: boolean
  chooseLibraryType?: (request: LibraryTypeRequest) => void
  realizationLibrary?: RealizationLibrary
  openRealizationDefinition?: (definition: RealizationDefinition) => void
  relationshipCommands?: (owner: SysmlElement | undefined, element?: SysmlElement, place?: PlaceRelationship) => MenuItem[]
  drawRelationship?: (change: NewRelationship, place?: PlaceRelationship) => void
}

export type MenuItem = { label: string; group?: string; shortcut?: string; disabled?: boolean; description?: string; run: () => void }
export type DiagramMenuTarget = { element?: SysmlElement; nodeKey?: string; edgeKey?: string; point: DropPosition; readOnly?: boolean }
export type DiagramCreation = {
  menu: (target: DiagramMenuTarget) => MenuItem[]
  commands: (element?: SysmlElement) => MenuItem[]
  addPart?: (point: DropPosition) => void
  ownership?: { file: string; choices: (id: string) => PartOwnerChoices | undefined; move: (id: string, owner: string) => void }
}

const catalogue = [
  { group: 'Structure', kind: 'part' },
  { group: 'Structure', kind: 'item' },
  { group: 'Structure', kind: 'attribute' },
  { group: 'Structure', kind: 'port' },
  { group: 'Structure', kind: 'interface', definitionOnly: true },
  { group: 'Structure', kind: 'enum', name: 'enumeration', definitionOnly: true },
  { group: 'Requirements', kind: 'requirement' },
  { group: 'Requirements', kind: 'concern' },
  { group: 'Requirements', kind: 'constraint' },
  { group: 'Requirements', kind: 'verification', name: 'verification case' },
  { group: 'Behavior', kind: 'action' },
  { group: 'Behavior', kind: 'state' },
  { group: 'Behavior', kind: 'use case' },
  { group: 'Behavior', kind: 'occurrence' },
  { group: 'Analysis', kind: 'calc', name: 'calculation' },
  { group: 'Analysis', kind: 'analysis', name: 'analysis case' },
  { group: 'Model organization', kind: 'package', definitionOnly: true },
  { group: 'Model organization', kind: 'view' },
  { group: 'Model organization', kind: 'viewpoint' },
  { group: 'Annotations', kind: 'metadata', name: 'metadata', definitionOnly: true },
]
const structuralKinds = ['part', 'item', 'attribute', 'port']
const connectionOwners = ['root', 'package', 'part']
const structuralOwners = [...connectionOwners, 'item', 'port']
const namespaceKinds = ['root', 'package']
const annotationOwners = [...namespaceKinds, 'part', 'item']
const dataFeatureOwners = ['action', 'state', 'requirement', 'use case', 'analysis', 'analysis case',
  'verification', 'verification case', 'calc']

function allowsCreation(owner: SysmlElement, kind: string, isDef: boolean) {
  if (namespaceKinds.includes(owner.kind)) return true
  if (structuralKinds.includes(kind) && structuralOwners.includes(owner.kind)) {
    return isDef || owner.kind !== 'port' || kind === 'attribute' || kind === 'port'
  }
  if (kind === 'attribute' && dataFeatureOwners.includes(owner.kind)) return true
  if (isDef) return false
  if (kind === 'action') return ['part', 'action'].includes(owner.kind)
  if (kind === 'state') return ['part', 'state'].includes(owner.kind)
  return kind === 'requirement' && ['part', 'requirement'].includes(owner.kind)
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
  const ownership = create && actions?.movePart
    ? { file: file.name, choices: (id: string) => partOwnerChoices(file, id), move: actions.movePart } : undefined
  const libraryCommands = (element?: SysmlElement): MenuItem[] => {
    const open = actions?.openRealizationDefinition
    if (!element || !open) return []
    return compatibleRealizationDefinitions(actions?.realizationLibrary, element).map(definition => ({
      group: 'SkyViewAaC library', label: `Open ${definition.qualifiedName.replace(/^SkyViewAaC::/, '')} definition`,
      description: definition.support, run: () => open(definition),
    }))
  }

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
  const relationshipCommands = (element?: SysmlElement, toolbar = false) => {
    if (!create || element && !writable(element)) return []
    const connection = connectionCommand(element) ?? (toolbar ? connectionCommand() : undefined)
    return [...(connection ? [connection] : []), ...(actions?.relationshipCommands?.(owner, element) ?? [])]
      .map(command => ({ ...command, group: 'Relationships' }))
  }
  const creationCommands = (element?: SysmlElement, point?: DropPosition) => {
    const items: MenuItem[] = []
    const libraryItems: MenuItem[] = []
    if (!create) return items
    const add = (group: string, label: string, parent: SysmlElement, kind: string,
      options: Partial<NewElement> = {}, position?: DropPosition) => {
      const location = parent.kind === 'root' ? 'In the model root' : `Inside ${parent.qname}`
      const description = kind === 'constraint' ? `${location}. Open the declaration in Model or Code.`
        : kind === 'view' ? `${location}. Creates a SysML declaration.` : location
      items.push({ label, group, description, run: () => create({ parent: parent.id, kind, isDef: false, ...options }, position) })
    }
    const parent = element ?? owner
    if (writable(parent)) {
      for (const { group, kind, name = kind, definitionOnly } of catalogue) {
        const usage = !definitionOnly && allowsCreation(parent, kind, false)
        const definition = allowsCreation(parent, kind, true)
        if (usage) {
          add(group, kind === 'part' && element?.kind === 'part' ? 'Add child part' : `Add ${name}`, parent, kind, {}, point)
        }
        if (definition) {
          add(group, kind === 'package' ? 'Add package' : `Add ${name} definition`, parent, kind, { isDef: true }, point)
        }
        if (usage && definition && kind === 'part') add(group, 'Add part and new definition', parent, kind, { withDefinition: true }, point)
        if (usage && actions?.chooseLibraryType) {
          libraryItems.push({ group: 'From library', label: `Add typed ${name}…`,
            run: () => actions.chooseLibraryType?.({
              owner: parent, kind, name,
              apply: type => create({ parent: parent.id, kind, isDef: false, type }, point),
            }) })
        }
      }
      if (parent.kind === 'part' && !parent.isDef) {
        add('Behavior', 'Add event occurrence', parent, 'event occurrence', {}, point)
      }
      if (annotationOwners.includes(parent.kind)) {
        add('Annotations', element ? 'Add owned SysML comment' : 'Add SysML comment', parent, 'comment', {}, point)
      }
    }
    if (writable(element)) {
      const container = byId(file.model, element.parentId)
      const entry = catalogue.find(candidate => candidate.kind === element.kind)
      const marker = (definition: SysmlElement) => definition.kind === 'metadata' && definition.isDef &&
        !definition.implicit && !definition.specializes && !definition.children?.length
      if (writable(container) && annotationOwners.includes(container.kind) && element.name) {
        add('Annotations', 'Add SysML comment about this element', container, 'comment', { about: element.id })
        if (marker(element)) {
          const type = typeReference(file, element)
          if (type) add('Annotations', 'Add metadata from this definition', container, 'metadata', { type })
        }
        for (const definition of file.model.elements.filter(definition =>
          marker(definition) && definition.id !== element.id && definition.parentId === container.id)) {
          const type = typeReference(file, definition)
          if (type) add('Annotations', `Apply metadata: ${definition.name}`, container, 'metadata', { type, about: element.id })
        }
      }
      if (!element.isDef && element.name && element.spans.name.end > element.spans.name.start &&
          writable(container) && connectionOwners.includes(container.kind)) {
        if (element.kind === 'part' && allowsCreation(container, 'requirement', false)) {
          add('Requirements', 'Create requirement satisfied by this part', container, 'requirement', { linkTo: element.id })
        }
        if (element.kind === 'requirement' && allowsCreation(container, 'part', false)) {
          add('Requirements', 'Create satisfying part', container, 'part', { linkTo: element.id })
        }
        if (element.kind === 'action' && allowsCreation(container, 'part', false)) {
          add('Behavior', 'Create part allocated from this action', container, 'part', { linkTo: element.id, linkKind: 'allocation' })
        }
        if (element.kind === 'requirement' && container.kind === 'package') {
          add('Requirements', 'Create derived requirement', container, 'requirement', { linkTo: element.id, linkKind: 'derivation' })
        }
        if (['verification', 'verification case'].includes(element.kind) && allowsCreation(container, 'requirement', false) &&
            childrenOf(file.model, element.id).filter(child => child.kind === 'objective' && !child.isDef && !child.implicit).length === 1) {
          add('Requirements', 'Create requirement verified by this case', container, 'requirement', { linkTo: element.id, linkKind: 'verify' })
        }
      }
      if (element.isDef && entry && !entry.definitionOnly && writable(container) && allowsCreation(container, element.kind, false)) {
        const type = typeReference(file, element)
        if (type) add(entry.group, `Create typed ${entry.name ?? entry.kind}`, container, entry.kind, { type })
      }
    }
    return [...items, ...libraryItems]
  }
  return {
    addPart: create && writable(owner) && allowsCreation(owner, 'part', false)
      ? point => create({ parent: owner.id, kind: 'part', isDef: false }, point) : undefined,
    ownership,
    commands: element => {
      const items = creationCommands(element)
      const namedPart = actions?.namedPart
      if (create && namedPart && writable(byId(file.model, namedPart.owner))) {
        const command = { label: 'Add part', group: 'Structure', description: 'Name a part in System', run: namedPart.open }
        const index = items.findIndex(item => item.label === 'Add part' || item.label === 'Add child part')
        if (index < 0) items.unshift(command)
        else items[index] = command
      }
      if (element && !items.length) return [...creationCommands(), ...libraryCommands(element), ...relationshipCommands(undefined, true)]
      return [...items, ...libraryCommands(element), ...relationshipCommands(element, true)]
    },
    menu: ({ element, point, readOnly }) => {
      if (readOnly) return actions && element
        ? [...libraryCommands(element), { label: 'Show in Code', run: () => actions.showInCode(element) }] : []
      const items = creationCommands(element, element ? undefined : point)
      items.push(...libraryCommands(element), ...relationshipCommands(element))
      if (actions && element) {
        const owners = ownership?.choices(element.id)
        if (owners?.into.length && actions.choosePartOwner) {
          items.push({ group: 'Model organization', label: 'Move part into owner…', shortcut: 'Shift-drag',
            run: () => actions.choosePartOwner?.(element.id) })
        }
        if (owners?.out && ownership) {
          const target = owners.out
          items.push({ group: 'Model organization', label: 'Move part out one level',
            description: `Move to ${partOwnerName(target)}`, run: () => ownership.move(element.id, target.id) })
        }
        if (actions.moveToFile && writable(element) && canMoveToFile(element, file.name, moveFileOwners(file.model))) {
          items.push({ group: 'Model organization', label: 'Move to file…', run: () => actions.moveToFile?.(element.id) })
        }
        if (create && writable(element) && editCapabilities(element).doc && actions.openProperties) {
          items.push({ group: 'Annotations', label: 'Edit documentation in Properties',
            run: () => actions.openProperties?.(element.id) })
        }
        if (actions.openProperties) items.push({ label: 'Properties', run: () => actions.openProperties?.(element.id) })
        if (create && writable(element) && element.name !== '' && element.spans.name.end > element.spans.name.start) {
          items.push({ label: 'Rename…', run: () => actions.rename(element.id) })
        }
        items.push({ label: 'Show in Code', run: () => actions.showInCode(element) })
        if (create && writable(element) && element.kind !== 'root' && actions.deleteElement) {
          items.push({ label: 'Delete from model…', run: () => actions.deleteElement?.(element.id) })
        }
      }
      return items
    },
  }
}

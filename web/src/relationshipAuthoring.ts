import type { MenuItem } from './diagramAuthoring'
import type { FileResponse, SysmlElement } from './types'
import { connectionEndpoints } from './connectionEndpoints.ts'
import { byId, displayName } from './utils.ts'

const definitions = {
  connection: 'Connection between parts',
  interface: 'Interface between ports',
  flow: 'Typed flow',
  message: 'Message',
  succession: 'Linear succession',
  dependency: 'Dependency',
  allocation: 'Allocation',
  binding: 'Attribute binding',
  satisfy: 'Satisfaction link',
  verify: 'Verification link',
  derivation: 'Requirement derivation',
}

export type RelationshipKind = keyof typeof definitions
export const relationshipKinds = Object.keys(definitions) as RelationshipKind[]
export const relationshipLabel = (kind: RelationshipKind) => definitions[kind]

export type RelationshipStart = {
  kind: RelationshipKind
  owner: string
  source?: string
  target?: string
  edit?: SysmlElement
  portConnection?: boolean
}

const ownerKinds = ['root', 'package', 'part']
const allocationKinds = ['part', 'item', 'action', 'state', 'occurrence']
const relationshipKindsInModel = ['binding', 'connection', 'dependency', 'allocation', 'satisfy', 'verify', 'derivation',
  'flow', 'interface', 'message', 'succession', 'first']

const named = (element: SysmlElement) => !!element.name && element.spans.name.end > element.spans.name.start

export function messageEvents(file: FileResponse, owner: SysmlElement) {
  if (owner.implicit || (owner.file && owner.file !== file.name) || !['part', 'occurrence'].includes(owner.kind)) return []
  const participants = new Map(file.model.elements.filter(element => element.kind === 'part' &&
    element.parentId === owner.id && !element.implicit && !element.isDef && named(element))
    .map(element => [element.id, element]))
  const events = file.model.elements.flatMap(event => {
    const participant = participants.get(event.parentId)
    if (!participant || event.kind !== 'event occurrence' || event.implicit || event.isDef || !named(event)) return []
    return [{ event, participant, reference: event.qname, name: `${participant.name}.${event.name}` }]
  })
  const count = new Map<string, number>()
  for (const endpoint of events) count.set(endpoint.reference, (count.get(endpoint.reference) ?? 0) + 1)
  return events.filter(endpoint => count.get(endpoint.reference) === 1).sort((a, b) => a.name.localeCompare(b.name))
}

export function messagePayloads(file: FileResponse) {
  const items = [...file.model.elements, ...(file.model.external ?? [])]
    .filter(element => element.kind === 'item' && element.isDef && !element.implicit && named(element))
  const count = new Map<string, number>()
  for (const item of items) count.set(item.qname, (count.get(item.qname) ?? 0) + 1)
  return items.filter(item => count.get(item.qname) === 1).sort((a, b) => a.qname.localeCompare(b.qname))
}

export function editablePortChoices(file: FileResponse, owner: SysmlElement) {
  return connectionEndpoints(file, owner).flatMap(option => {
    const node = byId(file.model, option.partId)
    if (!node || node.parentId !== owner.id || node.kind !== 'part' || node.implicit || node.isDef ||
        (node.file && node.file !== file.name) || !option.portId) return []
    const port = byId(file.model, option.portId)
    return [{ ...option, nodeId: node.id, portId: option.portId, typeId: port?.typeId,
      conjugated: port?.type?.trim().startsWith('~') ?? false }]
  })
}

export function interfacePortChoices(file: FileResponse, owner: SysmlElement) {
  return editablePortChoices(file, owner).filter(option => {
    const type = byId(file.model, option.typeId)
    return type?.kind === 'port' && type.isDef
  })
}

export function interfacePortsMatch(from: ReturnType<typeof editablePortChoices>[number], to: ReturnType<typeof editablePortChoices>[number]) {
  return from.nodeId !== to.nodeId && from.typeId === to.typeId && from.conjugated !== to.conjugated
}

export function relationshipEditStart(file: FileResponse, relation: SysmlElement): RelationshipStart | undefined {
  if (!Object.hasOwn(definitions, relation.kind) || relation.isDef || relation.implicit ||
      (relation.file && relation.file !== file.name) || !file.model.elements.includes(relation) ||
      !relation.sourceId || !relation.targetId) return
  const kind = relation.kind as RelationshipKind
  const owner = byId(file.model, relation.parentId)
  if (!owner || owner.implicit || (owner.file && owner.file !== file.name)) return
  const start = { kind, owner: owner.id, source: relation.sourceId, target: relation.targetId, edit: relation }
  if (kind === 'flow') {
    return relation.typeId && relation.spans.name.end > relation.spans.name.start ? start : undefined
  }
  if (kind === 'message') {
    if (!named(relation) || relation.spans.bodyOpen >= 0 || !messagePayloads(file).some(item => item.id === relation.typeId)) return
    const events = messageEvents(file, owner)
    const source = events.find(endpoint => endpoint.event.id === relation.sourceId && endpoint.participant.id === relation.sourceNodeId)
    const target = events.find(endpoint => endpoint.event.id === relation.targetId && endpoint.participant.id === relation.targetNodeId)
    return source && target && source.participant !== target.participant ? start : undefined
  }
  if (kind === 'connection' || kind === 'interface') {
    if (kind === 'interface' && relation.type) return
    const source = byId(file.model, relation.sourceId), target = byId(file.model, relation.targetId)
    if (source?.kind === 'port' && target?.kind === 'port') {
      const candidates = kind === 'interface' ? interfacePortChoices(file, owner) : editablePortChoices(file, owner)
      const from = candidates.find(item => item.portId === source.id && item.nodeId === relation.sourceNodeId)
      const to = candidates.find(item => item.portId === target.id && item.nodeId === relation.targetNodeId)
      return from && to && (kind === 'connection' || interfacePortsMatch(from, to))
        ? { ...start, source: from.reference, target: to.reference, portConnection: true } : undefined
    }
  }
  if (relation.sourceOccurrenceId || relation.targetOccurrenceId ||
      (relation.sourceNodeId && relation.sourceNodeId !== relation.sourceId) ||
      (relation.targetNodeId && relation.targetNodeId !== relation.targetId)) return
  if (['binding', 'allocation', 'succession'].includes(kind) && relation.spans.name.start === relation.spans.name.end) return
  const source = eligibleRelationshipEndpoints(file, owner, kind, 'source').find(endpoint => endpoint.id === relation.sourceId)
  if (!source || !eligibleRelationshipEndpoints(file, owner, kind, 'target', source).some(endpoint => endpoint.id === relation.targetId)) return
  return start
}

export function eligibleRelationshipEndpoints(file: FileResponse, owner: SysmlElement, kind: RelationshipKind,
  role: 'source' | 'target', other?: SysmlElement): SysmlElement[] {
  const all = [...file.model.elements, ...(file.model.external ?? [])]
  const caseObjectives = new Map<string, number>()
  if (kind === 'verify' && role === 'source') {
    for (const element of file.model.elements) if (element.kind === 'objective' && !element.isDef && !element.implicit) {
      caseObjectives.set(element.parentId, (caseObjectives.get(element.parentId) ?? 0) + 1)
    }
  }
  const candidates = all.filter(element => {
    if (element.id === owner.id || element.id === other?.id || element.kind === 'root' || element.implicit ||
        !element.name || element.spans.name.end <= element.spans.name.start ||
        relationshipKindsInModel.includes(element.kind) && !element.isDef) return false
    switch (kind) {
      case 'dependency': return true
      case 'allocation': return !element.isDef && allocationKinds.includes(element.kind)
      case 'binding': return !element.isDef && element.kind === 'attribute' && element.parentId === owner.id &&
        (!element.file || element.file === file.name) && !!element.typeId && (!other || element.typeId === other.typeId)
      case 'connection': return !element.isDef && element.kind === 'part' && element.parentId === owner.id &&
        (!element.file || element.file === file.name)
      case 'flow': return false
      case 'message': return false
      case 'interface': return false
      case 'succession': return !element.isDef && element.kind === 'action' && element.parentId === owner.id &&
        (!element.file || element.file === file.name)
      case 'satisfy': return !element.isDef && element.kind === (role === 'source' ? 'part' : 'requirement')
      case 'verify': return !element.isDef && (role === 'target' ? element.kind === 'requirement'
        : (!element.file || element.file === file.name) && ['verification', 'verification case'].includes(element.kind) &&
          caseObjectives.get(element.id) === 1)
      case 'derivation': return owner.kind === 'package' && !element.isDef && element.kind === 'requirement' &&
        element.parentId === owner.id && (!element.file || element.file === file.name)
    }
  })
  const references = new Map<string, number>()
  for (const element of candidates) references.set(element.qname, (references.get(element.qname) ?? 0) + 1)
  return candidates.filter(element => references.get(element.qname) === 1).sort((a, b) => a.qname.localeCompare(b.qname))
}

export function relationshipOptions(elements: SysmlElement[]) {
  return elements.map(element => ({
    name: element.file ? `${displayName(element)} · ${element.file}` : displayName(element),
    reference: element.qname,
  }))
}

export function eligibleRetargetEndpoints(file: FileResponse, owner: SysmlElement, kind: RelationshipKind,
  role: 'source' | 'target', other?: SysmlElement, preserve?: string) {
  const choices = eligibleRelationshipEndpoints(file, owner, kind, role, other)
  if (kind !== 'satisfy' && kind !== 'verify') return choices
  // A dotted feature path would project on its enclosing usage. This editor
  // accepts declared endpoints directly, with port occurrences handled separately.
  return choices.filter(element => {
    if (element.id === preserve) return true
    for (let parent = byId(file.model, element.parentId); parent && parent.id !== owner.id && parent.kind !== 'root';
      parent = byId(file.model, parent.parentId)) {
      if (parent.kind !== 'package' && !parent.isDef) return false
    }
    return true
  })
}

export function relationshipCommands(file: FileResponse, scope: SysmlElement | undefined, selected: SysmlElement | undefined,
  open: (start: RelationshipStart) => void): MenuItem[] {
  const localOwner = byId(file.model, selected?.parentId)
  return relationshipKinds.flatMap(kind => {
    const writableOwner = (element: SysmlElement | undefined): element is SysmlElement =>
      !!element && (ownerKinds.includes(element.kind) || ['flow', 'succession'].includes(kind) && element.kind === 'action' ||
        kind === 'message' && element.kind === 'occurrence') &&
      !element.implicit && file.model.elements.includes(element)
    const owner = selected && writableOwner(localOwner) ? localOwner : scope
    if (!writableOwner(owner)) return []
    if (kind === 'flow') {
      if (selected && (selected.isDef || !['part', 'action'].includes(selected.kind))) return []
      const usages = file.model.elements.filter(element =>
        element.parentId === owner.id && ['part', 'action'].includes(element.kind) && !element.implicit && !element.isDef)
      if (usages.length < 2 || selected && !usages.includes(selected)) return []
      return [{ label: 'Add typed flow…', description: `In ${displayName(owner)}`,
        run: () => open({ kind, owner: owner.id, source: selected?.id }) }]
    }
    if (kind === 'message') {
      if (selected && (selected.isDef || selected.kind !== 'part')) return []
      const events = messageEvents(file, owner)
      if (new Set(events.map(endpoint => endpoint.participant.id)).size < 2 || !messagePayloads(file).length) return []
      const sources = selected && events.filter(endpoint => endpoint.participant.id === selected.id)
      if (sources && !sources.length) return []
      return [{ label: 'Add message…', description: `In ${displayName(owner)}`,
        run: () => open({ kind, owner: owner.id, source: sources && sources.length === 1 ? sources[0].event.id : undefined }) }]
    }
    if (kind === 'interface') {
      if (selected && (selected.isDef || selected.kind !== 'part')) return []
      const ports = interfacePortChoices(file, owner)
      const source = ports.find(from => (!selected || selected.id === from.nodeId) &&
        ports.some(to => interfacePortsMatch(from, to)))
      if (!source) return []
      return [{ label: 'Add interface between ports…', description: `In ${displayName(owner)}`,
        run: () => open({ kind, owner: owner.id, source: selected && source.reference, portConnection: true }) }]
    }
    if (kind === 'succession' && owner.kind !== 'action') return []
    const reverse = (kind === 'satisfy' || kind === 'verify') && selected?.kind === 'requirement'
    const selectedRole = reverse ? 'target' : 'source'
    const otherRole = reverse ? 'source' : 'target'
    const candidates = eligibleRelationshipEndpoints(file, owner, kind, selectedRole)
    if (selected && !candidates.some(element => element.id === selected.id)) return []
    const peers = eligibleRelationshipEndpoints(file, owner, kind, otherRole, selected)
    if (!candidates.length || !peers.length) return []
    if (!selected) {
      if (kind === 'binding') {
        const counts = new Map<string, number>()
        for (const candidate of candidates) {
          const type = candidate.typeId ?? ''
          counts.set(type, (counts.get(type) ?? 0) + 1)
        }
        if (![...counts.values()].some(count => count > 1)) return []
      } else if (candidates.length === 1 && peers.length === 1 && candidates[0].id === peers[0].id) {
        return []
      }
    }
    const label = kind === 'satisfy' && selected ? reverse ? 'Satisfied by…' : 'Satisfies requirement…'
      : kind === 'verify' && selected ? reverse ? 'Verified by…' : 'Verifies requirement…'
        : `Add ${relationshipLabel(kind).toLowerCase()}…`
    return [{ label, description: `In ${displayName(owner)}`, run: () => open({
      kind, owner: owner.id, source: reverse ? undefined : selected?.id, target: reverse ? selected?.id : undefined,
    }) }]
  })
}

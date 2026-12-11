import { sourceDifference } from './sourceChanges.ts'
import { sourceDeclarations } from './sourceNavigation.ts'
import type { FileResponse, SysmlElement } from './types'

export type DiagramChangeKind = 'added' | 'modified' | 'deleted'
export type DiagramChange = { id: string; label: string; kind: DiagramChangeKind; previousId?: string }
export type DiagramChangeMark = { kind: 'added' | 'modified'; draft?: boolean }
export type DiagramDraftProjection = { savedRevision: string; fileName: string } & (
  { state: 'checking' | 'unavailable' } | { state: 'ready'; file: FileResponse }
)

const authoredElements = (file: FileResponse) => file.model.elements.filter(element =>
  element.kind !== 'root' && !element.implicit && (!element.file || element.file === file.name),
)
const hasDeclaredName = (element: SysmlElement | undefined) => element && element.spans.name?.end > element.spans.name?.start
const unchangedId = (id: string | undefined) => id

const within = (id: string | undefined, owner: string) => id === owner || id?.startsWith(`${owner}::`)

function semanticProperties(element: SysmlElement, translate: (id: string | undefined) => string | undefined,
                            remapped?: string, moved = false) {
  const spelling = (text: string | undefined, ...ids: (string | undefined)[]) =>
    remapped && ids.some(id => within(id, remapped)) ? undefined : text
  // Moving an owner can qualify a descendant's type to avoid a new shadow.
  // Keep the resolved ID in the comparison, and retain unresolved spelling.
  const typeSpelling = (text: string | undefined, id: string | undefined) =>
    moved && remapped && within(element.id, remapped) && id ? undefined : spelling(text, id)
  // Source coordinates, child lists, and inherited documentation can change
  // without an edit to this declaration. A resolved reference into a remapped
  // subtree keeps its identity even when an edit rewrites its spelling.
  return JSON.stringify([
    element.kind, element.isDef, hasDeclaredName(element) ? element.name : undefined, element.shortName, translate(element.parentId),
    typeSpelling(element.type, element.typeId), element.type?.startsWith('~') ?? false, translate(element.typeId),
    typeSpelling(element.specializes, element.specializesId), translate(element.specializesId), element.redefines,
    element.doc, element.documentation?.map(doc => [doc.name, doc.shortName, doc.locale, doc.text]),
    element.annotation && [element.annotation.text, element.annotation.locale,
      element.annotation.targets?.map(target => [spelling(target.reference, target.id), translate(target.id)])],
    element.value, element.expression, element.constraintRole, element.negated, element.multiplicity,
    element.ordered, element.nonunique, element.direction,
    spelling(element.source, element.sourceId, element.sourceNodeId, element.sourcePortId, element.sourceOccurrenceId),
    spelling(element.target, element.targetId, element.targetNodeId, element.targetPortId, element.targetOccurrenceId),
    translate(element.sourceId), translate(element.targetId),
    translate(element.sourceNodeId), translate(element.targetNodeId),
    translate(element.sourcePortId), translate(element.targetPortId),
    translate(element.sourceOccurrenceId), translate(element.targetOccurrenceId),
    spelling(element.requirement, element.requirementId, element.targetNodeId), translate(element.requirementId),
    spelling(element.satisfier, element.satisfierId, element.sourceNodeId), translate(element.satisfierId),
  ])
}

function nameSubstitutions(before: string, after: string) {
  const token = /\/\/[^\n]*|\/\*[\s\S]*?\*\/|"(?:\\[^\n]|[^"\\\n])*"|'(?:\\[^\n]|[^'\\\n])*'|[\p{L}_$][\p{L}\p{Nd}_$]*|\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/gu
  const identifier = /^(?:[\p{L}_$]|')/u
  const oldTokens = before.matchAll(token), newTokens = after.matchAll(token)
  const changed: { before: Set<number>; after: Set<number> } = { before: new Set(), after: new Set() }
  let oldEnd = 0, newEnd = 0
  let oldName = '', newName = ''
  for (const old of oldTokens) {
    const next = newTokens.next().value
    if (!next || before.slice(oldEnd, old.index) !== after.slice(newEnd, next.index)) return undefined
    oldEnd = old.index + old[0].length
    newEnd = next.index + next[0].length
    if (old[0] === next[0]) continue
    if (!identifier.test(old[0]) || !identifier.test(next[0]) ||
        (oldName && (old[0] !== oldName || next[0] !== newName))) return undefined
    oldName = old[0]
    newName = next[0]
    changed.before.add(old.index)
    changed.after.add(next.index)
  }
  if (!newTokens.next().done || before.slice(oldEnd) !== after.slice(newEnd)) return undefined
  return changed
}

function findRename(before: FileResponse, after: FileResponse, prior: Map<string, SysmlElement>, current: SysmlElement[]) {
  const addedNames = new Map(current.filter(element => hasDeclaredName(element) && !prior.has(element.id))
    .map(element => [element.id, element]))
  if (!addedNames.size) return undefined
  const currentIds = new Set(current.map(element => element.id))
  const oldSource = before.content.replaceAll('\r\n', '\n'), newSource = after.content.replaceAll('\r\n', '\n')
  const diff = sourceDifference(oldSource, newSource)
  if (!diff) return undefined
  const removed = sourceDeclarations(before).filter(({ id }) => !currentIds.has(id) && hasDeclaredName(prior.get(id)))
  const added = sourceDeclarations(after).filter(({ id }) => addedNames.has(id))
  const old = removed.find(({ name }) => name.from <= diff.from && diff.to <= name.to)
  const next = added.find(({ name }) => name.from <= diff.from && diff.end <= name.to)
  // A file-wide rename can replace the same identifier at several disjoint
  // locations. Match only a unique authored declaration on each side.
  const substitutions = old && next ? undefined : nameSubstitutions(oldSource, newSource)
  const originals = old ? [old] : removed.filter(({ name }) => substitutions?.before.has(name.from))
  const replacements = next ? [next] : added.filter(({ name }) => substitutions?.after.has(name.from))
  if (originals.length !== 1 || replacements.length !== 1) return undefined
  const original = prior.get(originals[0].id)!, renamed = addedNames.get(replacements[0].id)!
  if (original.name === renamed.name || original.kind !== renamed.kind ||
      original.isDef !== renamed.isDef || original.parentId !== renamed.parentId) return undefined
  return { from: original.id, to: renamed.id }
}

function uniqueNamedParts(elements: Iterable<SysmlElement>) {
  const parts = new Map<string, SysmlElement | undefined>()
  for (const element of elements) {
    if (element.kind !== 'part' || element.isDef || element.declarationId || !hasDeclaredName(element) ||
        element.direction || element.redefines || element.specializes) continue
    // A name shared across owners can describe several distinct parts.
    parts.set(element.name, parts.has(element.name) ? undefined : element)
  }
  return parts
}

function findPartMove(before: FileResponse, after: FileResponse, prior: Map<string, SysmlElement>, current: SysmlElement[]) {
  const previous = uniqueNamedParts(prior.values()), next = uniqueNamedParts(current)
  const currentIds = new Set(current.map(element => element.id))
  const candidates: { from: string; to: string }[] = []
  for (const [name, old] of previous) {
    const moved = next.get(name)
    if (!old || !moved || currentIds.has(old.id) || prior.has(moved.id) ||
        old.parentId === moved.parentId || old.shortName !== moved.shortName) continue
    const oldOwner = prior.get(old.parentId), destination = prior.get(moved.parentId)
    const nested = destination?.kind === 'part' && destination.parentId === old.parentId
    const lifted = oldOwner?.kind === 'part' && oldOwner.parentId === moved.parentId
    if (nested || lifted) candidates.push({ from: old.id, to: moved.id })
  }
  if (!candidates.length) return undefined

  // The guarded move can qualify references inside the declaration. Its edit
  // response identifies the destination. For a plain source comparison,
  // require an identical declaration so unrelated replacements stay separate.
  if (after.projectEditToken && after.movedElementId) {
    return candidates.find(candidate => candidate.to === after.movedElementId)
  }
  const beforeSource = before.content.replaceAll('\r\n', '\n'), afterSource = after.content.replaceAll('\r\n', '\n')
  const oldDeclarations = new Map(sourceDeclarations(before).map(declaration => [declaration.id, declaration]))
  const newDeclarations = new Map(sourceDeclarations(after).map(declaration => [declaration.id, declaration]))
  const matches = candidates.filter(({ from, to }) => {
    const old = oldDeclarations.get(from), moved = newDeclarations.get(to)
    return old && moved && beforeSource.slice(old.from, old.to) === afterSource.slice(moved.from, moved.to)
  })
  return matches.length === 1 ? matches[0] : undefined
}

export function compareDiagramChanges(before: FileResponse, after: FileResponse): DiagramChange[] {
  if (before.name !== after.name || before.content === after.content) return []
  const prior = authoredElements(before), current = authoredElements(after)
  const previous = new Map(prior.map(element => [element.id, element]))
  const rename = findRename(before, after, previous, current)
  const move = rename ? undefined : findPartMove(before, after, previous, current)
  const remap = rename ?? move
  const translate = (id: string | undefined) => id && remap && within(id, remap.from) ? remap.to + id.slice(remap.from.length) : id
  const priorIDs = new Map(prior.map(element => [translate(element.id)!, element.id]))
  // Native declarations without an authored name can receive a different
  // generated ID when preceding lines move. Preserve an exact semantic match
  // before trying any position-derived IDs, including duplicate occurrences.
  const anonymousByMeaning = new Map<string, SysmlElement[]>()
  for (const element of prior.filter(element => !hasDeclaredName(element))) {
    const key = semanticProperties(element, translate, remap?.from, !!move)
    const matching = anonymousByMeaning.get(key) ?? []
    matching.push(element)
    anonymousByMeaning.set(key, matching)
  }
  const anonymousMatches = new Map<string, SysmlElement>()
  for (const element of current.filter(element => !hasDeclaredName(element))) {
    const candidates = anonymousByMeaning.get(semanticProperties(element, unchangedId, remap?.to, !!move))
    if (!candidates?.length) continue
    const sameId = candidates.findIndex(candidate => translate(candidate.id) === element.id)
    const old = sameId < 0 ? candidates.pop() : candidates.splice(sameId, 1)[0]
    if (!old) continue
    previous.delete(old.id)
    anonymousMatches.set(element.id, old)
  }
  const changes: DiagramChange[] = []
  for (const element of current) {
    const old = anonymousMatches.get(element.id) ?? previous.get(priorIDs.get(element.id) ?? element.id)
    const label = element.qname || element.name
    if (!old) changes.push({ id: element.id, label, kind: 'added' })
    else {
      previous.delete(old.id)
      if (semanticProperties(old, translate, remap?.from, !!move) !== semanticProperties(element, unchangedId, remap?.to, !!move)) {
        changes.push({ id: element.id, label, kind: 'modified', previousId: old.id })
      }
    }
  }
  for (const element of previous.values()) {
    changes.push({ id: element.id, label: element.qname || element.name, kind: 'deleted' })
  }
  return changes
}

export function diagramChangeMarks(saved: DiagramChange[], draft: DiagramChange[]) {
  const marks = new Map<string, DiagramChangeMark>()
  for (const change of saved) {
    if (change.kind !== 'deleted') marks.set(change.id, { kind: change.kind })
  }
  for (const change of draft) {
    // The canvas still represents saved definitions. A draft can mark the
    // saved counterpart of a modification, but cannot draw new declarations.
    if (change.kind === 'modified') marks.set(change.previousId ?? change.id, { kind: change.kind, draft: true })
  }
  return marks
}

export const diagramChangeSymbol = (kind: DiagramChangeKind) => ({ added: '+', modified: 'Δ', deleted: '−' })[kind]

export function diagramChangeDescription(mark: DiagramChangeMark, label: string) {
  return `${mark.kind === 'added' ? 'Added' : 'Modified'} ${mark.draft ? 'in the Code draft' : 'since the saved review baseline'}: ${label}`
}

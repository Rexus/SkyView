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
const hasDeclaredName = (element: SysmlElement) => element.spans.name?.end > element.spans.name?.start
const unchangedId = (id: string | undefined) => id

function semanticProperties(element: SysmlElement, translate: (id: string | undefined) => string | undefined) {
  // Source coordinates, child lists, and inherited documentation can change
  // without an edit to this declaration. Compare only its authored properties
  // and the resolved identities of its own references.
  return JSON.stringify([
    element.kind, element.isDef, hasDeclaredName(element) ? element.name : undefined, element.shortName, translate(element.parentId),
    element.type, translate(element.typeId), element.specializes, translate(element.specializesId), element.redefines,
    element.doc, element.documentation?.map(doc => [doc.name, doc.shortName, doc.locale, doc.text]),
    element.annotation && [element.annotation.text, element.annotation.locale,
      element.annotation.targets?.map(target => [target.reference, translate(target.id)])],
    element.value, element.expression, element.constraintRole, element.negated, element.multiplicity,
    element.ordered, element.nonunique, element.direction,
    element.source, translate(element.sourceId), element.target, translate(element.targetId),
    translate(element.sourceNodeId), translate(element.targetNodeId),
    translate(element.sourcePortId), translate(element.targetPortId),
    translate(element.sourceOccurrenceId), translate(element.targetOccurrenceId),
    element.requirement, translate(element.requirementId), element.satisfier, translate(element.satisfierId),
  ])
}

function isolatedRename(before: FileResponse, after: FileResponse) {
  const diff = sourceDifference(before.content.replaceAll('\r\n', '\n'), after.content.replaceAll('\r\n', '\n'))
  if (!diff) return undefined
  const old = sourceDeclarations(before).find(({ name }) => name.from <= diff.from && diff.to <= name.to)
  const next = sourceDeclarations(after).find(({ name }) => name.from <= diff.from && diff.end <= name.to)
  if (!old || !next || old.id === next.id) return undefined
  const original = before.model.elements.find(element => element.id === old.id)
  const renamed = after.model.elements.find(element => element.id === next.id)
  if (!original?.name || !renamed?.name || original.name === renamed.name || original.kind !== renamed.kind ||
      original.isDef !== renamed.isDef || original.parentId !== renamed.parentId ||
      !hasDeclaredName(original) || !hasDeclaredName(renamed)) return undefined
  return { from: old.id, to: next.id }
}

export function compareDiagramChanges(before: FileResponse, after: FileResponse): DiagramChange[] {
  if (before.name !== after.name || before.content === after.content) return []
  const prior = authoredElements(before), current = authoredElements(after)
  const previous = new Map(prior.map(element => [element.id, element]))
  const rename = isolatedRename(before, after)
  const translate = (id: string | undefined) => rename && id === rename.from ? rename.to
    : rename && id?.startsWith(`${rename.from}::`) ? rename.to + id.slice(rename.from.length) : id
  const priorIDs = new Map(prior.map(element => [translate(element.id)!, element.id]))
  // Native declarations without an authored name can receive a different
  // generated ID when preceding lines move. Preserve an exact semantic match
  // before trying any position-derived IDs, including duplicate occurrences.
  const anonymousByMeaning = new Map<string, SysmlElement[]>()
  for (const element of prior.filter(element => !hasDeclaredName(element))) {
    const key = semanticProperties(element, translate)
    const matching = anonymousByMeaning.get(key) ?? []
    matching.push(element)
    anonymousByMeaning.set(key, matching)
  }
  const anonymousMatches = new Map<string, SysmlElement>()
  for (const element of current.filter(element => !hasDeclaredName(element))) {
    const candidates = anonymousByMeaning.get(semanticProperties(element, unchangedId))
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
      if (semanticProperties(old, translate) !== semanticProperties(element, unchangedId)) {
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

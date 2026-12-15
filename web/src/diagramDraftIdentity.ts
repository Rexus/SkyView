import { compareDiagramChanges } from './diagramChanges.ts'
import type { FileResponse, SysmlElement } from './types'

export function draftDiagramIdentities(saved: FileResponse, draft: FileResponse) {
  const savedToDraft = new Map<string, string>()
  const draftToSaved = new Map<string, string>()
  const before = new Map(saved.model.elements.map(element => [element.id, element]))
  const after = new Map(draft.model.elements.map(element => [element.id, element]))
  const candidates = new Map<string, Set<string>>()
  const originals = new Map<string, Set<string>>()
  for (const { id, previousId } of compareDiagramChanges(saved, draft)) {
    if (!previousId || previousId === id || after.has(previousId) || before.has(id)) continue
    for (const element of before.values()) {
      if (element.id !== previousId && !element.id.startsWith(`${previousId}::`)) continue
      const target = after.get(id + element.id.slice(previousId.length))
      if (!target || before.has(target.id) || after.has(element.id) || element.implicit || target.implicit ||
          element.kind !== target.kind || element.isDef !== target.isDef ||
          (element.file && element.file !== saved.name) || (target.file && target.file !== draft.name)) continue
      const targets = candidates.get(element.id) ?? new Set<string>()
      targets.add(target.id)
      candidates.set(element.id, targets)
      const sources = originals.get(target.id) ?? new Set<string>()
      sources.add(element.id)
      originals.set(target.id, sources)
    }
  }
  for (const [from, targets] of candidates) {
    if (targets.size !== 1) continue
    const [to] = targets
    if (originals.get(to)?.size !== 1) continue
    savedToDraft.set(from, to)
    draftToSaved.set(to, from)
  }
  return { savedToDraft, draftToSaved }
}

type Connector = { source: string; target: string; sourceHandle?: string | null; targetHandle?: string | null;
  data?: { connection?: Pick<SysmlElement, 'kind' | 'sourceId' | 'targetId' | 'sourcePortId' | 'targetPortId' |
    'sourceOccurrenceId' | 'targetOccurrenceId' | 'satisfierId' | 'requirementId'> } }

export function sameDraftAttachments(saved: Connector, draft: Connector, aliases: ReadonlyMap<string, string>) {
  const id = (value: string) => aliases.get(value) ?? value
  const nativeId = (value?: string) => value && id(value)
  const handle = (value?: string | null) => {
    const suffix = value?.match(/(?:-generic)?-(?:in|out)$/)?.[0]
    return value && suffix ? id(value.slice(0, -suffix.length)) + suffix : value ?? undefined
  }
  const before = saved.data?.connection, after = draft.data?.connection
  if (before?.kind !== after?.kind || nativeId(before?.sourcePortId ?? before?.sourceOccurrenceId ?? before?.sourceId ?? before?.satisfierId) !==
      (after?.sourcePortId ?? after?.sourceOccurrenceId ?? after?.sourceId ?? after?.satisfierId) ||
      nativeId(before?.targetPortId ?? before?.targetOccurrenceId ?? before?.targetId ?? before?.requirementId) !==
      (after?.targetPortId ?? after?.targetOccurrenceId ?? after?.targetId ?? after?.requirementId)) return false
  return id(saved.source) === draft.source && id(saved.target) === draft.target &&
    handle(saved.sourceHandle) === (draft.sourceHandle ?? undefined) && handle(saved.targetHandle) === (draft.targetHandle ?? undefined)
}

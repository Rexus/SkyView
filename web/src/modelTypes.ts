import { visibleSymbols, type SourceIndex, type SourceSymbol } from './sourceIntelligence'
import { keywords } from './sourceLanguage'
import type { Span, SysmlElement, SysmlModel } from './types'

export type TypeCandidate = { name: string; reference: string }

const typeKinds: Record<string, string> = {
  enum: 'EnumerationDefinition',
  calc: 'CalculationDefinition',
  analysis: 'AnalysisCaseDefinition',
  verification: 'VerificationCaseDefinition',
  'event occurrence': 'OccurrenceDefinition',
}

function definitionKind(kind: string) {
  return typeKinds[kind] ?? kind.split(' ').map(word => word.charAt(0).toUpperCase() + word.slice(1)).join('') + 'Definition'
}

function compatible(kind: string, definition: string) {
  return definition === definitionKind(kind) ||
    kind === 'item' && definition === 'PartDefinition' ||
    kind === 'attribute' && ['DataType', 'EnumerationDefinition'].includes(definition)
}

export function referenceName(name: string) {
  if (/^[A-Za-z_][A-Za-z_0-9]*$/.test(name) && !keywords.has(name)) return name
  return "'" + name.replaceAll('\\', '\\\\').replaceAll("'", "\\'")
    .replaceAll('\n', '\\n').replaceAll('\t', '\\t').replaceAll('\b', '\\b').replaceAll('\f', '\\f') + "'"
}

const encoder = new TextEncoder()
const decoder = new TextDecoder()

export function typeText(element: SysmlElement, content?: string) {
  const span: Span | undefined = element.spans.type
  if (content && span && span.end > span.start) {
    return decoder.decode(encoder.encode(content).subarray(span.start, span.end))
  }
  return element.type ?? ''
}

export function modelTypes(model: SysmlModel, element: SysmlElement, content?: string,
  index?: SourceIndex, scalarLibrary?: SourceIndex): TypeCandidate[] {
  const entries = new Map<string, TypeCandidate>()
  const add = (name: string, reference: string) => {
    if (!entries.has(reference)) entries.set(reference, { name, reference })
  }
  const addSymbol = (symbol: SourceSymbol) => {
    if (symbol.qualifiedName && symbol.location && compatible(element.kind, symbol.kind)) {
      add(symbol.name, symbol.qualifiedName)
    }
  }
  if (index && content !== undefined) {
    const bytePosition = element.spans.type?.start || element.spans.name?.end || element.spans.decl?.start || 0
    const offset = decoder.decode(encoder.encode(content).subarray(0, bytePosition)).length
    visibleSymbols(index, offset).forEach(addSymbol)
  }
  const byId = new Map(model.elements.map(e => [e.id, e]))
  const local = model.elements.filter(candidate =>
    candidate.id !== element.id && candidate.isDef && candidate.name &&
    compatible(element.kind, definitionKind(candidate.kind)))
  local.sort((a, b) => Number(b.parentId === element.parentId) - Number(a.parentId === element.parentId))
  for (const candidate of local) {
    const segments: string[] = []
    for (let owner: SysmlElement | undefined = candidate; owner && owner.kind !== 'root'; owner = byId.get(owner.parentId)) {
      if (!owner.name) break
      segments.unshift(referenceName(owner.name))
    }
    if (segments.length) add(candidate.name, segments.join('::'))
  }
  if (element.kind === 'attribute') {
    scalarLibrary?.symbols.filter(symbol => symbol.qualifiedName?.startsWith('ScalarValues::')).forEach(addSymbol)
  }
  return [...entries.values()]
}

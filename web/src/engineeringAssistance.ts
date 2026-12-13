import { projectRequest, type MethodologySettings } from './projects'
import type { SysmlModel } from './types'
import { byId, isRelationship } from './utils'
import { relationshipEnds } from './viewSelection'

export const assistanceModes = {
  guided: 'Guided',
  tips: 'Tips',
  professional: 'Professional',
  custom: 'Custom',
} as const

export const assistanceDisciplines = {
  methodology: 'Methodology',
  requirements: 'Requirements',
  architecture: 'Architecture',
  syntax: 'SysML syntax',
  diagramming: 'Diagramming',
  traceability: 'Traceability',
  verification: 'Verification',
  'architecture-as-code': 'Architecture as Code',
  git: 'Git',
} as const

export type AssistanceMode = keyof typeof assistanceModes
export type AssistanceDiscipline = keyof typeof assistanceDisciplines
export type AssistanceLevel = 'guided' | 'tips' | 'off'
export type AssistancePreferences = {
  mode: AssistanceMode
  disciplines?: Partial<Record<AssistanceDiscipline, AssistanceLevel>>
}
export type AssistanceState = { settings: AssistancePreferences; revision: string }

export type EngineeringArtifact = {
  id: string
  name: string
  kind: string
  file: string
  line?: number
  view?: string
  qualifiedName?: string
}

type EngineeringAddress = { file: string; qualifiedName: string }
export type EngineeringSelection = EngineeringAddress & {
  namingCategory: 'packages' | 'definitions' | 'usages'
  related: EngineeringAddress[]
}

export function engineeringSelection(model: SysmlModel, file: string, selected: string): EngineeringSelection | undefined {
  const element = byId(model, selected)
  if (!element || element.implicit || !element.qname || !element.name) return
  const selection = { file: element.file || file, qualifiedName: element.qname }
  const related: EngineeringAddress[] = []
  const ids = new Set([element.id])
  for (const relationship of [...model.elements, ...(model.external ?? [])]) {
    if (!isRelationship(relationship) || relationship.negated || relationship.implicit) continue
    const [source, target] = relationshipEnds(relationship)
    const other = source === element.id ? target : target === element.id ? source : undefined
    if (!other || ids.has(other)) continue
    const peer = byId(model, other)
    if (!peer || peer.implicit || !peer.qname || !peer.name) continue
    ids.add(other)
    related.push({ file: peer.file || file, qualifiedName: peer.qname })
  }
  const namingCategory = element.kind === 'package' ? 'packages' : element.isDef ? 'definitions' : 'usages'
  return { ...selection, namingCategory, related }
}

export type EngineeringOverviewState = {
  profile: { id: string; available: boolean }
  state: 'ready' | 'partial' | 'pending'
  artifacts: EngineeringArtifact[]
  naming?: MethodologySettings['naming']
}

export function getAssistancePreferences(signal: AbortSignal) {
  return projectRequest<AssistanceState>('help/assistance', { signal, cache: 'no-store' })
}

export function saveAssistancePreferences(settings: AssistancePreferences, revision: string, signal: AbortSignal) {
  return projectRequest<AssistanceState>('help/assistance', {
    method: 'PUT',
    headers: { 'Content-Type': 'application/json', 'If-Match': revision },
    body: JSON.stringify(settings),
    signal,
  })
}

export function getEngineeringOverview(project: string, signal: AbortSignal) {
  return projectRequest<EngineeringOverviewState>(`projects/${encodeURIComponent(project)}/engineering-overview`, {
    signal, cache: 'no-store',
  })
}

export function guidanceLevel(settings: AssistancePreferences | undefined, discipline: AssistanceDiscipline): AssistanceLevel {
  if (!settings || settings.mode === 'professional') return 'off'
  if (settings.mode === 'custom') return settings.disciplines?.[discipline] ?? 'tips'
  return settings.mode
}

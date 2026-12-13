import type { SysmlElement } from './types'

export const coverageLabels = {
  represented: 'Represented',
  unrepresented: 'Unrepresented',
  omitted: 'Omitted',
  excluded: 'Excluded',
  unsupported: 'Unsupported',
  unknown: 'Unknown',
} as const

export type CoverageStatus = keyof typeof coverageLabels

export interface CoverageView {
  file: string
  id: string
  name: string
  status: 'represented' | 'omitted' | 'excluded'
}

export interface CoverageEntry {
  key: string
  name: string
  kind: 'element' | 'relationship'
  status: CoverageStatus
  views: CoverageView[]
}

export interface ViewCoverage {
  state: 'ready' | 'partial' | 'pending'
  reason?: string
  revision?: string
  entries: CoverageEntry[]
}

type CoveredElement = Pick<SysmlElement, 'file' | 'qname' | 'id' | 'declarationId'>

// Normalize only the path portion so the server's URL escaping and the browser's
// URL escaping agree without changing the native qualified name after the hash.
function coverageKey(key: string) {
  const hash = key.indexOf('#')
  if (!key.startsWith('file:') || hash < 0) return key
  return JSON.stringify([decodeURIComponent(key.slice(5, hash)), key.slice(hash + 1)])
}

export function hasCoverageGap(keys: ReadonlySet<string>, element: CoveredElement) {
  const key = element.declarationId ? element.id : element.file ? JSON.stringify([element.file, element.qname]) : element.qname
  return keys.has(key)
}

export function coverageGaps(report: ViewCoverage) {
  // An incomplete inventory still carries explicit saved-view omissions and
  // exclusions. Unconfirmed absences have status unknown.
  return new Set(report.entries.filter(entry =>
    entry.status === 'unrepresented' || entry.status === 'omitted' || entry.status === 'excluded',
  ).map(entry => coverageKey(entry.key)))
}

export function matchingCoverageEntries(entries: CoverageEntry[], search: string, status: CoverageStatus | 'all') {
  const query = search.trim().toLowerCase()
  return entries.filter(entry => (status === 'all' || entry.status === status) &&
    (!query || [entry.name, entry.kind, coverageLabels[entry.status], ...entry.views.flatMap(view => [view.name, view.file])]
      .some(value => value.toLowerCase().includes(query))))
}

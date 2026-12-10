import type { Tab } from './types'

export type RecentProjectLocation = { file: string; view?: string; scope?: string; mode: Tab }
const key = 'skyview-local-project-locations'
const modes: Tab[] = ['diagram', 'split', 'source', 'grid', 'requirements']

function locations(storage: Storage): [string, RecentProjectLocation][] {
  const raw = JSON.parse(storage.getItem(key) ?? '[]')
  if (!Array.isArray(raw)) return []
  return raw.filter(entry => Array.isArray(entry) && typeof entry[0] === 'string' &&
    typeof entry[1]?.file === 'string' && modes.includes(entry[1]?.mode) &&
    (entry[1].view === undefined || typeof entry[1].view === 'string') &&
    (entry[1].scope === undefined || typeof entry[1].scope === 'string'))
}

export function recentProjectLocation(project: string): RecentProjectLocation | undefined {
  try { return locations(sessionStorage).find(([id]) => id === project)?.[1] }
  catch { return undefined }
}

export function rememberProjectLocation(project: string, location: RecentProjectLocation) {
  try {
    const previous = locations(sessionStorage).filter(([id]) => id !== project).slice(0, 11)
    sessionStorage.setItem(key, JSON.stringify([[project, location], ...previous]))
  } catch { /* The workbench still opens from its URL when browser storage is unavailable. */ }
}

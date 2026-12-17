import { appPath } from './appPath'

export type ProjectInfo = {
  id: string
  readOnly?: boolean
  version: number
  workspaceId?: string
  name: string
  origin: { kind: string; repository?: string; ref?: string; commit?: string; directory?: string; example?: string }
  gitIgnoreWarnings?: { kind: 'saved-views' | 'layouts'; path: string; ruleFile: string; count: number }[]
}
export type WorkspaceInfo = { id: string; name: string; readOnly?: boolean }
export type ExampleInfo = { id: string; name: string; description?: string }
export type EngineeringTemplate = { id: string; name: string; description: string }
type EngineeringProject = { template?: string; rootPackage?: string; repositoryTemplate?: boolean }
export type EngineeringProjectPreview = {
  files: string[]
  profile: 'unrestricted'
  defaultView?: { file: string; id: string }
}
export type NamingTarget = 'packages' | 'definitions' | 'usages' | 'files' | 'directories'
export type NamingRule = {
  style: 'pascal-case' | 'camel-case' | 'kebab-case' | 'snake-case' | 'preserve'
  enforcement: 'advisory' | 'enforced'
}
export type MethodologySettings = {
  version: 1
  profile: string
  process?: string
  template?: string
  rootPackage?: string
  naming?: Partial<Record<NamingTarget, NamingRule>>
  dependencies?: { id: string; version: string; source: string; sha256: string }[]
}
export type ProjectMethodologyState = {
  settings: MethodologySettings
  revision: string
  profileAvailable: boolean
  realizationLibrary?: RealizationLibrary | null
}
export type RealizationDefinition = {
  name: string
  qualifiedName: string
  kind: 'metadata' | 'enumeration'
  support: string
  appliesTo?: string[]
  line: number
  column: number
}
export type RealizationLibrary = {
  path: string
  status: 'available' | 'missing' | 'unreadable' | 'source-mismatch' | 'unsupported-pin'
  definitions?: RealizationDefinition[]
}
export type LocalFolderRoots = { roots: string[]; localApprovals: boolean; approvalWarnings?: string[] | null }
export type LocalFolderListing = { path: string; folders: string[]; readOnly?: true }
export type LocalGitStatus = {
  branch: string; revision?: string; upstream?: string; ahead?: number; behind?: number;
  staged: number; modified: number; untracked: number; conflicts: number
  ignoredModelFiles?: { kind: 'saved-views' | 'layouts'; path: string; count: number }[]
}
export type RepositoryWorkspace = {
  status: LocalGitStatus | null
  statusScope?: 'model'
  currentSource?: 'local' | 'local-folder' | 'git-clone'
  location?: string
  repository?: string
  modelRoot?: string
  branches?: string[]
  remoteBranches?: string[]
  writable?: boolean
  writeBlocked?: string
  fetchAvailable?: boolean
  canPublish?: boolean
}
export type RepositoryAction = 'fetch' | 'pull' | 'push' | 'publish' | 'commit' | 'switch' | 'stage-model'

export class ProjectRequestError extends Error {
  constructor(message: string, readonly status: number) { super(message) }
}

export async function projectRequest<T>(path: string, init?: RequestInit): Promise<T> {
  const response = await fetch(appPath(`/api/${path}`), init)
  return readProjectResponse<T>(response)
}

async function readProjectResponse<T>(response: Response): Promise<T> {
  const data = await response.json().catch(() => undefined)
  if (!response.ok) throw new ProjectRequestError(data?.error || `Request failed (${response.status})`, response.status)
  if (data === undefined) throw new Error('SkyView returned an invalid response.')
  return data as T
}
export function createProject(name: string, example?: string, workspaceId?: string,
  startingPoint?: EngineeringProject & { practice?: 'requirements' | 'context' | 'architecture' | 'detailed-design' | 'verification' }) {
  return projectRequest<ProjectInfo>('projects', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, example, workspaceId, ...startingPoint }),
  })
}

export function listEngineeringTemplates(signal: AbortSignal) {
  return projectRequest<{ templates: EngineeringTemplate[] }>('project-templates', { signal, cache: 'no-store' })
}

export function previewEngineeringProject(engineering: EngineeringProject, signal: AbortSignal) {
  return projectRequest<EngineeringProjectPreview>('project-templates/preview', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(engineering), signal,
  })
}

export function getProjectMethodology(project: string, signal: AbortSignal) {
  return projectRequest<ProjectMethodologyState>(`projects/${encodeURIComponent(project)}/methodology`, { signal, cache: 'no-store' })
}

export function saveProjectMethodology(project: string, revision: string, settings: MethodologySettings, signal: AbortSignal) {
  return projectRequest<ProjectMethodologyState>(`projects/${encodeURIComponent(project)}/methodology`, {
    method: 'PUT', headers: { 'Content-Type': 'application/json', 'If-Match': revision }, body: JSON.stringify(settings), signal,
  })
}

export function listLocalFolderRoots(signal: AbortSignal) {
  return projectRequest<LocalFolderRoots>('local-folders', { signal, cache: 'no-store' })
}

export function listLocalFolders(root: string, path: string, signal: AbortSignal) {
  return projectRequest<LocalFolderListing>('local-folders?' + new URLSearchParams({ root, path }), { signal, cache: 'no-store' })
}

export function openLocalFolder(root: string, path: string, name: string, workspace?: string) {
  return projectRequest<ProjectInfo>('projects/local', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ root, path, name, workspace }),
  })
}

export async function getLocalGitStatus(project: string, signal: AbortSignal, refresh = false): Promise<RepositoryWorkspace> {
  const path = appPath(`/api/projects/${encodeURIComponent(project)}/git-status`)
  const timeout = AbortSignal.timeout(60_000)
  const read = AbortSignal.any([signal, timeout])
  try {
    let url = refresh ? `${path}?refresh=1` : path
    for (;;) {
      read.throwIfAborted()
      const response = await fetch(url, { signal: read, cache: 'no-store' })
      if (response.status !== 202 && response.status !== 429) return await readProjectResponse<RepositoryWorkspace>(response)
      // Only the first request can ask the server to bypass its completed status.
      url = path
      const seconds = Number(response.headers.get('Retry-After') ?? 1)
      const delay = Number.isFinite(seconds) ? Math.min(5_000, Math.max(250, seconds * 1_000)) : 1_000
      await new Promise<void>(resolve => {
        const timer = setTimeout(wake, delay)
        function wake() {
          clearTimeout(timer)
          read.removeEventListener('abort', wake)
          resolve()
        }
        read.addEventListener('abort', wake, { once: true })
        if (read.aborted) wake()
      })
    }
  } catch (error) {
    if (timeout.aborted && !signal.aborted) {
      throw new ProjectRequestError('Git status took too long. Refresh repository status to try again.', 504)
    }
    throw error
  }
}

export function updateRepository(project: string, action: RepositoryAction, fields: { branch?: string; message?: string } = {}) {
  return projectRequest<RepositoryWorkspace>(`projects/${encodeURIComponent(project)}/git/actions`, {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ action, ...fields }),
  })
}

export function cloneRepository(name: string, repository: string, ref: string, directory: string, workspaceId?: string) {
  return projectRequest<ProjectInfo>('projects/git/clone', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, repository, ref, directory, workspaceId }),
  })
}

export function repositoryDisplayOrigin(value?: string): string | undefined {
  if (!value) return undefined
  const address = value.trim()
  if (!/^[a-z][a-z\d+.-]*:\/\//i.test(address)) {
    const scp = /^(?:[\w.%+-]+@)?([\w.-]+):([^?#\s]+)$/.exec(address)
    return scp ? `${scp[1]}:${scp[2]}` : undefined
  }
  try {
    const url = new URL(address)
    if (!['https:', 'ssh:'].includes(url.protocol)) return undefined
    url.username = ''
    url.password = ''
    url.search = ''
    url.hash = ''
    return url.href
  } catch { return undefined }
}
export function importRepository(name: string, repository: string, ref: string, directory: string, workspaceId?: string) {
  return projectRequest<ProjectInfo>('projects/git', {
    method: 'POST', headers: { 'Content-Type': 'application/json' },
    body: JSON.stringify({ name, repository, ref, directory, workspaceId }),
  })
}
export function uploadProject(name: string, file: File, directory: string, workspaceId?: string) {
  const body = new FormData()
  body.set('name', name); body.set('file', file); body.set('directory', directory)
  if (workspaceId) body.set('workspaceId', workspaceId)
  return projectRequest<ProjectInfo>('projects/upload', { method: 'POST', body })
}

export function createWorkspace(name: string) {
  return projectRequest<WorkspaceInfo>('workspaces', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
  })
}

export function renameWorkspace(id: string, name: string) {
  return projectRequest<WorkspaceInfo>(`workspaces/${encodeURIComponent(id)}`, {
    method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name }),
  })
}

export function removeWorkspace(id: string) {
  return projectRequest<{ ok: boolean }>(`workspaces/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

export function updateProject(id: string, name: string, workspaceId: string) {
  return projectRequest<ProjectInfo>(`projects/${encodeURIComponent(id)}`, {
    method: 'PATCH', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, workspaceId }),
  })
}

export function removeProject(id: string) {
  return projectRequest<{ ok: boolean }>(`projects/${encodeURIComponent(id)}`, { method: 'DELETE' })
}

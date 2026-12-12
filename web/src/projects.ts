import { appPath } from './appPath'

export type ProjectInfo = {
  id: string
  readOnly?: boolean
  version: number
  workspaceId?: string
  name: string
  origin: { kind: string; repository?: string; ref?: string; commit?: string; directory?: string; example?: string }
}
export type WorkspaceInfo = { id: string; name: string; readOnly?: boolean }
export type ExampleInfo = { id: string; name: string; description?: string }
export type LocalFolderRoots = { roots: string[]; localApprovals: boolean; approvalWarnings?: string[] | null }
export type LocalFolderListing = { path: string; folders: string[]; readOnly?: true }
export type LocalGitStatus = {
  branch: string; revision?: string; upstream?: string; ahead?: number; behind?: number;
  staged: number; modified: number; untracked: number; conflicts: number
}
export type RepositoryWorkspace = {
  status: LocalGitStatus | null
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
  const data = await response.json().catch(() => undefined)
  if (!response.ok) throw new ProjectRequestError(data?.error || `Request failed (${response.status})`, response.status)
  if (data === undefined) throw new Error('SkyView returned an invalid response.')
  return data as T
}
export function createProject(name: string, example?: string, workspaceId?: string) {
  return projectRequest<ProjectInfo>('projects', {
    method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ name, example, workspaceId }),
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

export function getLocalGitStatus(project: string, signal: AbortSignal) {
  return projectRequest<RepositoryWorkspace>(`projects/${encodeURIComponent(project)}/git-status`, { signal, cache: 'no-store' })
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

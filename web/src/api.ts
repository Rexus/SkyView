import type {
  Diagnostic,
  FileInfo,
  FileResponse,
  LayoutFile,
  Revision,
} from './types'

import type { DiagramPortConnection } from './diagramConnections'
import type { SourceIndex, SourceLocation, SourceRenamePreview } from './sourceIntelligence'
import type { LayoutChoice } from './flowLayout'
import type { StandardsBundle } from './standards'
import type { ViewCoverage } from './viewCoverage'
import { appPath } from './appPath'

const selection = new URLSearchParams(location.search)
export const WORKSPACE_ID = selection.get('workspace') || 'default'
export const PROJECT_ID = selection.get('project') ?? (WORKSPACE_ID === 'default' ? 'workspace' : '')
export const EXAMPLE_PROJECT = PROJECT_ID.startsWith('example-')
const api = appPath('/api')
export const API_BASE = `${api}/projects/${encodeURIComponent(PROJECT_ID)}`
export const PALETTE_PREVIEW_HEADER = 'SkyView-Preview-Palette'
const PROJECTION_REVISION_HEADER = 'SkyView-Projection-Revision'

export function projectionHeaders(file: Pick<FileResponse, 'revision' | 'projectionRevision'>): Record<string, string> {
  const headers: Record<string, string> = { 'If-Match': file.revision }
  if (file.projectionRevision) headers[PROJECTION_REVISION_HEADER] = file.projectionRevision
  return headers
}

class ApiError extends Error {
  diagnostics?: unknown
  status: number

  constructor(message: string, status: number, diagnostics?: unknown) {
    super(message)
    this.status = status
    this.diagnostics = diagnostics
  }
}

async function request<T>(path: string, init?: RequestInit, received?: (response: Response, length: number) => void,
  cached?: { etag: string; value: T }): Promise<T> {
  if (!PROJECT_ID) throw new Error('Choose a project first')
  const res = await fetch(API_BASE + path, {
    ...init,
    headers: {
      'Content-Type': 'application/json',
      ...(cached && { 'If-None-Match': cached.etag }),
      ...(init?.headers ?? {}),
    },
  })
  if (res.status === 304 && cached && res.headers.get('ETag') === cached.etag) return cached.value
  const text = await res.text()
  const data = text ? JSON.parse(text) : {}
  if (!res.ok) {
    throw new ApiError(data.error ?? `HTTP ${res.status}`, res.status, data.diagnostics)
  }
  received?.(res, text.length)
  return data as T
}

export async function listFiles(signal?: AbortSignal): Promise<FileInfo[]> {
  return (await listProjectFiles(signal)).files
}

export type ProjectIndexProgress = {
  state: 'queued' | 'stale' | 'preparing' | 'ready' | 'unavailable'
  phase?: 'inventory' | 'queue' | 'native' | 'processing' | 'publication'
  failure?: { code: 'timeout' | 'unavailable'; message: string }
  completed: number
  total: number
}
type ProjectFiles = {
  files: FileInfo[]
  defaultView?: { file: string; id: string }
  sourceRevision?: string
  projectionRevision?: string
  sourceIndex?: ProjectIndexProgress
}

export async function listProjectFiles(signal?: AbortSignal, { observed = false }: { observed?: boolean } = {}): Promise<ProjectFiles> {
  if (!PROJECT_ID) return { files: [] }
  const project = await request<ProjectFiles>(observed ? '/files?observed=1' : '/files', { signal, cache: 'no-store' })
  return { ...project, files: project.files ?? [] }
}

export const retryProjectSourceIndex = () => request<void>('/source-index/retry', { method: 'POST' })

export type ProjectEntry = { name: string; kind: 'directory' | 'model' | 'file'; skyview?: boolean }

export async function listProjectTree(signal: AbortSignal, observed = false): Promise<ProjectEntry[]> {
  if (!PROJECT_ID) return []
  return (await request<{ entries: ProjectEntry[] }>(observed ? '/tree?observed=1' : '/tree', { signal, cache: 'no-store' })).entries
}

export const artifactDownload = (path: string) => API_BASE + '/artifact?' + new URLSearchParams({ path, download: '1' })

export function getFile(name: string, signal?: AbortSignal, projectionRevision?: string): Promise<FileResponse> {
  const headers = projectionRevision ? { [PROJECTION_REVISION_HEADER]: projectionRevision } : undefined
  return request<FileResponse>(`/files/${encodeURIComponent(name)}`, { signal, headers, cache: 'no-store' })
}

// A projection can include the entire project's declarations. Bound recent documents
// by count and estimated weight (two bytes per character of the response JSON).
const maxNavigationWeight = 24 << 20
const navigationFiles = new Map<string, { value: FileResponse; etag: string; weight: number }>()
const pendingFileReads = new Map<string, { hint: string; task: Promise<FileResponse> }>()

export function getFileForNavigation(name: string, hint = 'observed'): Promise<FileResponse> {
  const path = `/files/${encodeURIComponent(name)}`
  const key = API_BASE + path
  const pending = pendingFileReads.get(key)
  if (pending?.hint === hint) return pending.task
  const cached = navigationFiles.get(key)
  let etag = cached?.etag
  let weight = cached?.weight ?? 0
  const headers = { [PROJECTION_REVISION_HEADER]: hint }
  const task: Promise<FileResponse> = request<FileResponse>(path, { headers, cache: 'no-store' }, (response, length) => {
    etag = response.headers.get('ETag') ?? undefined
    weight = 2 * length
  }, cached).then(file => {
    // A newer navigation or an edit may have superseded this read.
    if (pendingFileReads.get(key)?.task !== task) return file
    navigationFiles.delete(key)
    if (etag && file.name === name && file.revision && file.projectionRevision && weight <= maxNavigationWeight) {
      navigationFiles.set(key, { value: file, etag, weight })
      let total = 0
      for (const entry of navigationFiles.values()) total += entry.weight
      for (const [oldest, entry] of navigationFiles) {
        if (navigationFiles.size <= 4 && total <= maxNavigationWeight) break
        navigationFiles.delete(oldest)
        total -= entry.weight
      }
    }
    return file
  }).finally(() => {
    if (pendingFileReads.get(key)?.task === task) pendingFileReads.delete(key)
  })
  pendingFileReads.set(key, { hint, task })
  return task
}

export function invalidateFileNavigationReads() {
  pendingFileReads.clear()
  navigationFiles.clear()
}

export async function getFileRevision(name: string, signal?: AbortSignal) {
  const response = await fetch(`${API_BASE}/files/${encodeURIComponent(name)}`, { method: 'HEAD', signal, cache: 'no-store' })
  if (response.status === 404) return null
  const revision = response.headers.get('SkyView-Source-Revision')
  if (!response.ok || !revision) throw new Error('Could not check the file on disk.')
  return revision
}

export function getViewCoverage(name: string, signal: AbortSignal) {
  return request<ViewCoverage>(`/files/${encodeURIComponent(name)}/view-coverage`, { signal, cache: 'no-store' })
}

export type CalculationResponse = { value?: number | boolean; evaluationError?: string }

export function evaluateCalculation(file: string, content: string | undefined, name: string, args: (number | boolean)[], signal: AbortSignal) {
  return request<CalculationResponse>(`/files/${encodeURIComponent(file)}/calculate`, {
    method: 'POST', body: JSON.stringify({ content, name, arguments: args }), signal,
  })
}


export async function getSourceIndex(name: string, content: string, signal: AbortSignal): Promise<SourceIndex> {
  let savedSnapshot: SourceIndex['savedSnapshot']
  const index = await retryNativeBusy(() => request<SourceIndex>(`/files/${encodeURIComponent(name)}/source-index`, {
    method: 'POST', body: JSON.stringify({ content }), signal,
  }, response => {
    const fileRevision = response.headers.get('SkyView-Source-Revision')
    const projectRevision = response.headers.get('SkyView-Project-Source-Revision')
    const standards = response.headers.get('SkyView-Source-Standards')
    if (fileRevision && projectRevision && standards) savedSnapshot = { fileRevision, projectRevision, standards }
  }), signal, 10 * 60_000)
  return savedSnapshot ? { ...index, savedSnapshot } : index
}

export interface LibraryCatalog {
  release: string
  specification: string
  specificationStatus: string
  commit: string
  bundle: StandardsBundle
  files: string[]
  error?: string
}

export async function getLibraryCatalog(signal: AbortSignal): Promise<LibraryCatalog> {
  const response = await fetch(`${PROJECT_ID ? API_BASE : api}/standards/libraries`, { signal })
  if (!response.ok) throw new Error('Standard libraries could not be loaded.')
  return response.json()
}

export function getLibrarySourceIndex(file: string, signal: AbortSignal): Promise<SourceIndex> {
  return retryNativeBusy(async () => {
    const response = await fetch(`${PROJECT_ID ? API_BASE : api}/standards/library-index?file=${encodeURIComponent(file)}`, { signal })
    const body = await response.json()
    if (!response.ok) throw new ApiError(body.error ?? 'Library references are unavailable.', response.status)
    return body
  }, signal)
}

async function retryNativeBusy<T>(load: () => Promise<T>, signal?: AbortSignal, retryMs = 120_000): Promise<T> {
  const retryUntil = Date.now() + retryMs
  for (;;) {
    signal?.throwIfAborted()
    try { return await load() }
    catch (error) {
      if (!(error instanceof ApiError) || error.status !== 429 || Date.now() >= retryUntil) throw error
      signal?.throwIfAborted()
      await new Promise<void>(resolve => {
        const timer = setTimeout(wake, 1000)
        function wake() {
          clearTimeout(timer)
          signal?.removeEventListener('abort', wake)
          resolve()
        }
        signal?.addEventListener('abort', wake, { once: true })
      })
    }
  }
}

export function previewSourceRename(file: string, revision: string, target: { line: number; column: number } | { id: string },
  name: string, signal: AbortSignal) {
  return retryNativeBusy(() => request<SourceRenamePreview>(`/files/${encodeURIComponent(file)}/rename-preview`, {
    method: 'POST', headers: { 'If-Match': revision }, body: JSON.stringify({ ...target, name }), signal,
  }), signal)
}

export function applySourceRename(file: string, token: string) {
  return request<FileResponse>(`/files/${encodeURIComponent(file)}/rename`, { method: 'POST', body: JSON.stringify({ token }) })
}

export function replaySourceRename(file: string, token: string, direction: 'undo' | 'redo') {
  return request<FileResponse>(`/files/${encodeURIComponent(file)}/rename-replay`, {
    method: 'POST', body: JSON.stringify({ token, direction }),
  })
}

export function replayProjectEdit(file: string, token: string, direction: 'undo' | 'redo') {
  return request<FileResponse>(`/files/${encodeURIComponent(file)}/project-edit/replay`, {
    method: 'POST', body: JSON.stringify({ token, direction }),
  })
}

export type MoveFileDestination = { file: string; ownerId?: string; newFile?: boolean; package?: string }
export type MoveFileOptions = {
  files: { file: string; owners: { id: string; name: string; qualifiedName: string }[] }[]
  folders: string[]
  fileName: string
  sourceOwner?: string
  suggestedPackage?: string
  suggestedFolder?: string
}
export type MoveFilePreview = {
  token: string
  sourceFile: string
  file: string
  oldQualifiedName: string
  newQualifiedName: string
  affectedFiles: string[]
  affectedViews: string[]
  referenceCount?: number
  movedElementId: string
}

export function getMoveFileOptions(file: string, id: string, signal: AbortSignal) {
  const query = new URLSearchParams({ id })
  return request<MoveFileOptions>(`/files/${encodeURIComponent(file)}/move-file-options?${query}`, { signal, cache: 'no-store' })
}

export function previewMoveFile(file: string, revision: string, id: string, destination: MoveFileDestination,
  signal: AbortSignal) {
  return retryNativeBusy(() => request<MoveFilePreview>(`/files/${encodeURIComponent(file)}/move-file-preview`, {
    method: 'POST', headers: { 'If-Match': revision }, body: JSON.stringify({ id, destination }), signal,
  }), signal, 240_000)
}

export function applyMoveFile(file: string, revision: string, token: string) {
  return request<FileResponse>(`/files/${encodeURIComponent(file)}/move-file-apply`, {
    method: 'POST', headers: { 'If-Match': revision }, body: JSON.stringify({ token }),
  })
}

export async function readReferenceSource(location: SourceLocation, signal: AbortSignal): Promise<string> {
  if (location.artifact) {
    return (await request<{ content: string }>('/artifact?' + new URLSearchParams({ path: location.file }), { signal })).content
  }
  if (!location.library) {
    const result = await request<{ content: string }>(`/files/${encodeURIComponent(location.file)}/readonly-source`, { signal })
    return result.content
  }
  const response = await fetch(`${PROJECT_ID ? API_BASE : api}/standards/library?file=${encodeURIComponent(location.file)}`, { signal })
  const result = await response.json() as { error?: string; content?: string }
  if (!response.ok || result.content === undefined) throw new Error(result.error ?? 'Library source is unavailable')
  return result.content
}

export function saveFile(name: string, content: string, revision?: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}`, {
    method: 'PUT',
    headers: revision ? { 'If-Match': revision } : undefined,
    body: JSON.stringify({ content }),
  })
}

export type NewFileOptions = { suggestedFile: string; suggestedPackage?: string }

export function getNewFileOptions(file: string | undefined, id: string | undefined, signal: AbortSignal) {
  const query = new URLSearchParams()
  if (file) {
    query.set('file', file)
    if (id) query.set('id', id)
  }
  return request<NewFileOptions>(`/files/new-options${query.size ? '?' + query.toString() : ''}`, { signal, cache: 'no-store' })
}

export function createFile(name: string, content?: string): Promise<FileResponse> {
  return request<FileResponse>('/files', {
    method: 'POST',
    body: JSON.stringify({ name, content }),
  })
}

export function deleteFile(name: string, revision: string): Promise<void> {
  return request<void>(`/files/${encodeURIComponent(name)}`, {
    method: 'DELETE', headers: { 'If-Match': revision },
  })
}

export interface ElementPatch {
  id: string
  name?: string
  type?: string
  multiplicity?: string
  doc?: string
  commentText?: string
  value?: string
}

export function patchElement(name: string, patch: ElementPatch, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/element`, {
    method: 'PATCH',
    headers: { 'If-Match': revision },
    body: JSON.stringify(patch),
  })
}

export interface NewElement {
  parent: string
  kind: string
  isDef: boolean
  targetId?: string
  linkTo?: string
  linkKind?: 'satisfy' | 'allocation' | 'derivation' | 'verify'
  about?: string
  commentText?: string
  name?: string
  withDefinition?: boolean
  type?: string
  doc?: string
  value?: string
}

export function addElement(name: string, element: NewElement, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/element`, {
    method: 'POST',
    headers: { 'If-Match': revision },
    body: JSON.stringify(element),
  })
}

export async function suggestElementName(file: string, content: string, offset: number, kind: string, isDef: boolean): Promise<string> {
  const result = await request<{ name: string }>(`/files/${encodeURIComponent(file)}/element-name`, {
    method: 'POST',
    body: JSON.stringify({ content, offset, kind, isDef }),
  })
  return result.name
}

export function deleteElement(name: string, id: string, revision: string): Promise<FileResponse> {
  return retryNativeBusy(() => request<FileResponse>(
    `/files/${encodeURIComponent(name)}/element?id=${encodeURIComponent(id)}`,
    { method: 'DELETE', headers: { 'If-Match': revision } },
  ))
}

export type ElementDeletionImpact = { ownedDeclarations: number; blockers: string[]; omittedEntries?: number }

export function getElementDeletionImpact(name: string, id: string, revision: string, signal: AbortSignal) {
  return retryNativeBusy(() => request<ElementDeletionImpact>(
    `/files/${encodeURIComponent(name)}/element/delete-impact?id=${encodeURIComponent(id)}`,
    { headers: { 'If-Match': revision }, signal },
  ), signal)
}

export interface NewConnection {
  parent: string
  name?: string
  source: string
  target: string
}

export function addConnection(name: string, conn: NewConnection, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/connection`, {
    method: 'POST',
    headers: { 'If-Match': revision },
    body: JSON.stringify(conn),
  })
}

export function addPortConnection(name: string, revision: string, connection: DiagramPortConnection): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/connection`, {
    method: 'POST',
    headers: { 'If-Match': revision },
    body: JSON.stringify(connection),
  })
}

export interface NewRelationship {
  kind: string
  parent: string
  sourceId: string
  targetId: string
  payloadId?: string
  sourceNodeId?: string
  targetNodeId?: string
  from?: DiagramPortConnection['from']
  to?: DiagramPortConnection['to']
}

export interface FlowEndpoint {
  id: string
  path: string
  nodeId: string
  payloadId: string
  payloadName: string
  direction: 'in' | 'out' | 'inout'
}

interface FlowEndpointSelection {
  endpoints: FlowEndpoint[]
  sourceId?: string
  targetId?: string
  payloadId?: string
}

export function getFlowEndpoints(name: string, revision: string, parent: string, relationship: string | undefined, signal: AbortSignal) {
  const query = new URLSearchParams({ parent })
  if (relationship) query.set('relationship', relationship)
  return request<FlowEndpointSelection>(`/files/${encodeURIComponent(name)}/flow-endpoints?${query}`, {
    headers: { 'If-Match': revision }, signal,
  })
}

export function addRelationship(name: string, relationship: NewRelationship, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/relationship`, {
    method: 'POST',
    headers: { 'If-Match': revision },
    body: JSON.stringify(relationship),
  })
}

export function retargetRelationship(name: string, id: string, relationship: NewRelationship, revision: string): Promise<FileResponse> {
  const { sourceId, targetId, from, to } = relationship
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/relationship`, {
    method: 'PATCH',
    headers: { 'If-Match': revision },
    body: JSON.stringify({ id, sourceId, targetId, from, to }),
  })
}

export function movePartOwner(name: string, id: string, parentId: string, revision: string): Promise<FileResponse> {
  return retryNativeBusy(() => request<FileResponse>(`/files/${encodeURIComponent(name)}/part-owner`, {
    method: 'PATCH', headers: { 'If-Match': revision }, body: JSON.stringify({ id, parentId }),
  }), undefined, 360_000)
}

export interface NewSatisfy {
  parent: string
  requirement: string
  satisfier: string
}

export function addSatisfy(name: string, link: NewSatisfy, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/satisfy`, {
    method: 'POST',
    headers: { 'If-Match': revision },
    body: JSON.stringify(link),
  })
}

const layoutWrites = new Map<string, Promise<void>>()

export const waitForModelLayout = (name: string) => layoutWrites.get(name) ?? Promise.resolve()

export async function getLayout(name: string): Promise<LayoutFile> {
  await waitForModelLayout(name).catch(() => {})
  return request<LayoutFile>(`/files/${encodeURIComponent(name)}/layout`)
}

function writeLayout(name: string, init: RequestInit): Promise<void> {
  const previous = layoutWrites.get(name) ?? Promise.resolve()
  const write = previous.catch(() => {}).then(() => request<void>(`/files/${encodeURIComponent(name)}/layout`, init))
  layoutWrites.set(name, write)
  const clear = () => { if (layoutWrites.get(name) === write) layoutWrites.delete(name) }
  void write.then(clear, clear)
  return write
}

export function rememberLayoutArrangement(name: string, scope: string, arrangement: LayoutChoice): Promise<void> {
  return writeLayout(name, {
    method: 'PATCH',
    body: JSON.stringify({ scope, arrangement: { ...arrangement, pattern: arrangement.pattern ?? 'flow' } }),
    keepalive: true,
  })
}

export function putLayout(name: string, layout: LayoutFile): Promise<void> {
  return writeLayout(name, {
    method: 'PUT',
    body: JSON.stringify(layout),
  })
}

export function getHistory(name: string, signal?: AbortSignal): Promise<Revision[]> {
  return request<{ revisions: Revision[] }>(`/files/${encodeURIComponent(name)}/history`, { signal }).then(
    (d) => d.revisions ?? [],
  )
}

export function restoreRevision(name: string, revision: string): Promise<FileResponse> {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/restore`, {
    method: 'POST',
    body: JSON.stringify({ revision }),
  })
}

export async function validateFile(name: string, content: string): Promise<Diagnostic[]> {
  const data = await request<{ diagnostics: Diagnostic[] }>(
    `/files/${encodeURIComponent(name)}/validate`,
    { method: 'POST', body: JSON.stringify({ content }) },
  )
  return data.diagnostics ?? []
}

export function inspectSourceDraft(name: string, content: string, revision: string, signal: AbortSignal, palette?: string) {
  return request<FileResponse>(`/files/${encodeURIComponent(name)}/validate`, {
    method: 'POST',
    headers: { 'If-Match': revision, ...(palette && { [PALETTE_PREVIEW_HEADER]: palette }) },
    body: JSON.stringify({ content, includeModel: true, includeDiagramNodes: true }),
    signal,
  })
}

export function downloadUrl(name: string): string {
  return `${API_BASE}/files/${encodeURIComponent(name)}/download`
}

export { ApiError }

export function validateNativeFile(name: string, content?: string, signal?: AbortSignal): Promise<import('./types').NativeValidation> {
  return request(`/files/${encodeURIComponent(name)}/validate-native`, {
    method: 'POST', body: JSON.stringify({ content }), signal,
  })
}

export interface ProjectPalette {
  revision: string
  colours: Record<string, string>
  keywords: Array<{ keyword: string; default: string; fill: string; stroke: string }>
}

export function getProjectPalette() {
  return request<ProjectPalette>('/palette')
}

export function saveProjectPalette(revision: string, colours: Record<string, string>) {
  return request<ProjectPalette>('/palette', {
    method: 'PUT', headers: { 'If-Match': revision }, body: JSON.stringify({ version: 1, colours }),
  })
}

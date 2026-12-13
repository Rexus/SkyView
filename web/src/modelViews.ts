import { useCallback, useEffect, useRef, useState } from 'react'
import { API_BASE } from './api'
import type { ViewConfig } from './sharedViews'

export interface ModelViews {
  config: ViewConfig
  etag: string
  draft?: ViewConfig
  draftError?: string
}

export async function loadModelViews(file: string, signal: AbortSignal, previous?: ModelViews): Promise<ModelViews> {
  const headers = previous?.etag ? { 'If-None-Match': previous.etag } : undefined
  const response = await fetch(viewPath(file), { signal, headers, cache: 'no-store' })
  if (response.status === 304 && previous?.etag && response.headers.get('ETag') === previous.etag) return previous
  if (response.status === 404) return previous?.etag === '' ? previous : { config: { version: 2, views: [] }, etag: '' }
  if (!response.ok) throw new Error('Saved views could not be loaded.')
  return { config: await response.json(), etag: response.headers.get('ETag') ?? '' }
}

export const viewPath = (file: string) => API_BASE + '/files/' + encodeURIComponent(file) + '/views'
const draftPath = (file: string) => API_BASE + '/files/' + encodeURIComponent(file) + '/view-draft'

async function loadDraft(file: string, signal: AbortSignal) {
  const response = await fetch(draftPath(file), { signal })
  if (response.status === 404) return
  if (!response.ok) throw new Error('Diagram autosave could not be loaded.')
  const draft: { base: string; config: ViewConfig } = await response.json()
  return { ...draft, etag: response.headers.get('ETag') ?? '' }
}

export function useModelViews(file?: string, recoverDraft = false, revision?: number) {
  const [state, setState] = useState<Record<string, { data?: ModelViews; draftTag?: string; error?: string }>>({})
  const latest = useRef(state)
  latest.current = state
  const [reload, setReload] = useState(0)
  const generations = useRef(new Map<string, number>())
  const draftRevisions = useRef(new Map<string, { base: string; etag: string }>())
  const pendingDrafts = useRef(new Map<string, Promise<void>>())
  const activeLoad = useRef<AbortController | null>(null)
  useEffect(() => {
    if (!file) return
    const request = new AbortController()
    activeLoad.current = request
    const generation = generations.current.get(file)
    const autosave = recoverDraft
      ? loadDraft(file, request.signal).then(draft => ({ draft, error: '' }))
        .catch(error => ({ draft: undefined, error: String(error.message ?? error) }))
      : undefined
    Promise.all([loadModelViews(file, request.signal), autosave]).then(([catalog, recovery]) => {
      if (request.signal.aborted || generations.current.get(file) !== generation) return
      const candidate = recovery?.draft
      const recovered = candidate?.base === catalog.etag ? candidate : undefined
      if (recoverDraft && draftRevisions.current.get(file)?.base !== catalog.etag) {
        draftRevisions.current.set(file, { base: catalog.etag, etag: recovered?.etag ?? '' })
      }
      const draftTag = recovered?.etag
      setState(current => {
        const previous = current[file]
        const saved = previous?.data
        const sameCatalog = Boolean(catalog.etag) && saved?.etag === catalog.etag
        const config = sameCatalog ? saved.config : catalog.config
        const sameDraft = sameCatalog && draftTag && draftTag === previous?.draftTag
        const draft = sameDraft ? saved?.draft : recovered?.config
        const draftError = recovery?.error
        if (saved && !previous?.error && saved.config === config && saved.draft === draft && saved.draftError === draftError) {
          return current
        }
        return { ...current, [file]: { data: { ...catalog, config, draft, draftError }, draftTag } }
      })
    }).catch(error => {
      if (!request.signal.aborted && generations.current.get(file) === generation) {
        setState(current => ({ ...current, [file]: { ...current[file], error: String(error.message ?? error) } }))
      }
    }).finally(() => {
      if (activeLoad.current === request) activeLoad.current = null
    })
    return () => {
      request.abort()
      if (activeLoad.current === request) activeLoad.current = null
    }
  }, [file, recoverDraft, revision, reload])
  const refreshSaved = useCallback(async (name: string, signal: AbortSignal, stillCurrent: () => boolean) => {
    const previous = latest.current[name]?.data
    const generation = generations.current.get(name)
    if (!previous || activeLoad.current || pendingDrafts.current.has(name) || !stillCurrent()) return
    const catalog = await loadModelViews(name, signal, previous)
    if (catalog.etag === previous.etag || signal.aborted || !stillCurrent() || activeLoad.current ||
        pendingDrafts.current.has(name) || generations.current.get(name) !== generation ||
        latest.current[name]?.data !== previous) return
    draftRevisions.current.set(name, { base: catalog.etag, etag: '' })
    setState(current => ({ ...current, [name]: { data: catalog } }))
    return catalog
  }, [])
  const autosave = useCallback((name: string, revision: string, base: string, config?: ViewConfig) => {
    const generation = generations.current.get(name)
    const previous = pendingDrafts.current.get(name)
    const task = (previous?.catch(() => {}) ?? Promise.resolve()).then(async () => {
      const current = draftRevisions.current.get(name)
      if (generations.current.get(name) !== generation || current && current.base !== base) return
      if (!config && !current?.etag) return
      const response = await fetch(draftPath(name), {
        method: config ? 'PUT' : 'DELETE',
        headers: { 'Content-Type': 'application/json', 'If-Match': revision,
          'If-View-Match': base, 'If-Draft-Match': current?.etag ?? '' },
        body: config ? JSON.stringify(config) : undefined,
      })
      if (generations.current.get(name) !== generation || !config && response.status === 404) return
      if (!response.ok) {
        const body = await response.json().catch(() => ({}))
        throw new Error(body.error || 'Diagram autosave could not be updated.')
      }
      draftRevisions.current.set(name, { base, etag: response.headers.get('ETag') ?? '' })
    })
    pendingDrafts.current.set(name, task)
    const release = () => {
      if (pendingDrafts.current.get(name) === task) pendingDrafts.current.delete(name)
    }
    void task.then(release, release)
    return task
  }, [])
  const waitForDrafts = useCallback(async () => {
    await Promise.allSettled(pendingDrafts.current.values())
  }, [])
  const invalidate = useCallback((name: string) => {
    generations.current.set(name, (generations.current.get(name) ?? 0) + 1)
    draftRevisions.current.delete(name)
    setState(current => {
      const next = { ...current }
      delete next[name]
      return next
    })
    setReload(current => current + 1)
  }, [])
  return {
    data: file ? state[file]?.data : undefined,
    error: file ? state[file]?.error : undefined,
    autosave,
    waitForDrafts,
    invalidate,
    refreshSaved,
    publish: (name: string, data: ModelViews) => {
      generations.current.set(name, (generations.current.get(name) ?? 0) + 1)
      draftRevisions.current.set(name, { base: data.etag, etag: '' })
      setState(current => ({ ...current, [name]: { data } }))
    },
  }
}

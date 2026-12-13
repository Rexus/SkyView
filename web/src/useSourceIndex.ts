import { useCallback, useEffect, useRef, useState } from 'react'
import type { SourceIndex } from './sourceIntelligence'

type Provider = (document: string, signal: AbortSignal) => Promise<SourceIndex>
type IndexRequest = { document: string; context: string }
type Running = IndexRequest & { controller: AbortController; result: Promise<SourceIndex | undefined> }
export type SavedSourceIndexIdentity = NonNullable<SourceIndex['savedSnapshot']> & { project: string; file: string; epoch: number }

const maxSavedEntries = 8
const maxSavedBytes = 8 << 20
const savedIndexes = new Map<string, { index: SourceIndex; bytes: number }>()
let savedBytes = 0

function forgetSavedIndex(key: string) {
  const entry = savedIndexes.get(key)
  if (!entry) return
  savedIndexes.delete(key)
  savedBytes -= entry.bytes
}

function rememberSavedIndex(key: string, identity: SavedSourceIndexIdentity, index: SourceIndex) {
  const proof = index.savedSnapshot
  if (!proof || proof.fileRevision !== identity.fileRevision || proof.projectRevision !== identity.projectRevision ||
      proof.standards !== identity.standards) return
  // Charge the serialized characters and room for the decoded records.
  const bytes = 2 * JSON.stringify(index).length + 96 * (index.symbols.length + index.sites.length + index.scopes.length)
  if (bytes > maxSavedBytes) return
  forgetSavedIndex(key)
  while (savedIndexes.size >= maxSavedEntries || savedBytes + bytes > maxSavedBytes) {
    forgetSavedIndex(savedIndexes.keys().next().value!)
  }
  savedIndexes.set(key, { index, bytes })
  savedBytes += bytes
}

export function useSourceIndex(document: string, saved: boolean, provider?: Provider, version?: string,
  identity?: SavedSourceIndexIdentity) {
  const cacheKey = identity?.project && identity.file && identity.fileRevision && identity.projectRevision && identity.standards
    ? JSON.stringify([identity.project, identity.file, identity.fileRevision, identity.projectRevision, identity.standards, identity.epoch])
    : undefined
  const context = JSON.stringify([version, cacheKey, Boolean(provider)])
  const active = useRef({ document, saved, provider, identity, cacheKey, context })
  active.current = { document, saved, provider, identity, cacheKey, context }
  const lastResult = useRef<(IndexRequest & { index: SourceIndex }) | undefined>(undefined)
  const [indexRevision, setIndexRevision] = useState(0)
  const [status, setStatus] = useState<IndexRequest & { error?: string }>()
  const pending = useRef<Running | undefined>(undefined)

  const latest = {
    get current() {
      const current = active.current
      if (!current.provider) return undefined
      if (lastResult.current?.context === current.context && lastResult.current.document === current.document) return lastResult.current
      const entry = current.saved && current.cacheKey ? savedIndexes.get(current.cacheKey) : undefined
      if (entry) return { document: current.document, index: entry.index }
      // Completions can use an unchanged prefix while the newly edited draft is waiting to be indexed.
      return lastResult.current?.context === current.context ? lastResult.current : undefined
    },
  }

  const abortIndex = useCallback(() => {
    pending.current?.controller.abort()
    pending.current = undefined
  }, [])

  const indexFor = useCallback((source: string, refresh = false): Promise<SourceIndex | undefined> => {
    const request = active.current
    if (!request.provider) return Promise.resolve(undefined)
    const key = request.saved && request.document === source ? request.cacheKey : undefined
    if (pending.current?.context === request.context && pending.current.document === source) return pending.current.result
    if (refresh) {
      lastResult.current = undefined
      if (key) forgetSavedIndex(key)
      setIndexRevision(revision => revision + 1)
    } else {
      if (lastResult.current?.context === request.context && lastResult.current.document === source) {
        return Promise.resolve(lastResult.current.index)
      }
      const entry = key ? savedIndexes.get(key) : undefined
      if (key && entry) {
        savedIndexes.delete(key)
        savedIndexes.set(key, entry)
        lastResult.current = { document: source, context: request.context, index: entry.index }
        return Promise.resolve(entry.index)
      }
    }
    abortIndex()
    const controller = new AbortController()
    const resultKey = { document: source, context: request.context }
    const currentRequest = () => !controller.signal.aborted && active.current.context === request.context && active.current.document === source
    setStatus(resultKey)
    const result = request.provider(source, controller.signal).then(index => {
      if (!currentRequest()) return undefined
      if (key && request.identity) rememberSavedIndex(key, request.identity, index)
      lastResult.current = { ...resultKey, index }
      setIndexRevision(revision => revision + 1)
      return index
    }).catch(error => {
      if (currentRequest()) setStatus({ ...resultKey, error: String(error.message ?? error) })
      throw error
    }).finally(() => {
      if (pending.current?.controller === controller) pending.current = undefined
    })
    pending.current = { ...resultKey, controller, result }
    return result
  }, [abortIndex])

  useEffect(() => {
    if (!active.current.provider) return
    if (latest.current?.document === document) {
      void indexFor(document)
      return abortIndex
    }
    const timer = window.setTimeout(() => { void indexFor(document).catch(() => {}) }, saved ? 0 : 1500)
    return () => {
      window.clearTimeout(timer)
      abortIndex()
    }
  }, [document, saved, context, indexFor, abortIndex])

  const waitForIndex = () => pending.current?.result.catch(() => undefined)
  const indexError = status?.context === context && status.document === document ? status.error : undefined
  const indexStatus = latest.current?.document === document ? 'ready' : indexError ? 'unavailable' : 'loading'
  return { latest, indexFor, waitForIndex, indexRevision, indexContext: context, indexStatus, indexError }
}

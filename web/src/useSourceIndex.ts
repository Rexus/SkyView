import { useCallback, useEffect, useRef } from 'react'
import type { SourceIndex } from './sourceIntelligence'

type Provider = (document: string, signal: AbortSignal) => Promise<SourceIndex>
type Running = { document: string; controller: AbortController; result: Promise<SourceIndex | undefined> }

export function useSourceIndex(document: string, saved: boolean, provider?: Provider, version?: string) {
  const latest = useRef<{ document: string; index: SourceIndex } | undefined>(undefined)
  const pending = useRef<Running | undefined>(undefined)
  const load = useRef(provider)
  load.current = provider

  const abortIndex = useCallback(() => {
    pending.current?.controller.abort()
    pending.current = undefined
  }, [])

  useEffect(() => {
    latest.current = undefined
    return abortIndex
  }, [version, abortIndex])

  const indexFor = useCallback((source: string): Promise<SourceIndex | undefined> => {
    if (!load.current) return Promise.resolve(undefined)
    if (latest.current?.document === source) return Promise.resolve(latest.current.index)
    if (pending.current?.document === source) return pending.current.result
    abortIndex()
    const controller = new AbortController()
    const result = load.current(source, controller.signal).then(index => {
      if (controller.signal.aborted) return undefined
      latest.current = { document: source, index }
      return index
    }).finally(() => {
      if (pending.current?.controller === controller) pending.current = undefined
    })
    pending.current = { document: source, controller, result }
    return result
  }, [abortIndex])

  useEffect(() => {
    if (!load.current) return
    const timer = window.setTimeout(() => { void indexFor(document).catch(() => {}) }, saved ? 250 : 1500)
    return () => {
      window.clearTimeout(timer)
      abortIndex()
    }
  }, [document, saved, version, indexFor, abortIndex])

  const waitForIndex = () => pending.current?.result.catch(() => undefined)
  return { latest, indexFor, waitForIndex }
}

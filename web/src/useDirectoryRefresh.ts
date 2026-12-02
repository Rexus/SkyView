import { useEffect } from 'react'

const refreshInterval = 10_000

// Refresh directory listings while the page is visible. Skip overlapping reads
// and leave the last successful listing in place if a background read fails.
export function useDirectoryRefresh(refresh: (signal: AbortSignal) => Promise<void>, enabled: boolean) {
  useEffect(() => {
    if (!enabled) return
    const request = new AbortController()
    let timer: number | undefined
    let pending = false
    const schedule = () => {
      window.clearTimeout(timer)
      if (!request.signal.aborted && !document.hidden) timer = window.setTimeout(update, refreshInterval)
    }
    const update = async () => {
      if (request.signal.aborted || document.hidden || pending) return
      window.clearTimeout(timer)
      pending = true
      try {
        await refresh(request.signal)
      } catch {
        // A temporary filesystem or connection error can recover on the next read.
      } finally {
        pending = false
        schedule()
      }
    }
    const visibilityChanged = () => {
      if (document.hidden) window.clearTimeout(timer)
      else void update()
    }
    schedule()
    document.addEventListener('visibilitychange', visibilityChanged)
    window.addEventListener('focus', update)
    return () => {
      request.abort()
      window.clearTimeout(timer)
      document.removeEventListener('visibilitychange', visibilityChanged)
      window.removeEventListener('focus', update)
    }
  }, [enabled, refresh])
}

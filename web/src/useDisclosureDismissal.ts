import { useCallback, useEffect, useRef, type KeyboardEvent } from 'react'

export function useDisclosureDismissal() {
  const ref = useRef<HTMLDetailsElement>(null)
  const close = useCallback((focusTrigger = false) => {
    const details = ref.current
    if (!details?.open) return
    details.open = false
    if (focusTrigger) details.querySelector('summary')?.focus()
  }, [])

  useEffect(() => {
    const closeOutside = (event: PointerEvent) => {
      if (!ref.current?.contains(event.target as Node)) close()
    }
    document.addEventListener('pointerdown', closeOutside, true)
    return () => document.removeEventListener('pointerdown', closeOutside, true)
  }, [close])

  const onKeyDown = (event: KeyboardEvent<HTMLDetailsElement>) => {
    if (event.key === 'Escape' && event.currentTarget.open) {
      event.stopPropagation()
      close(true)
    }
  }

  return { ref, close, onKeyDown }
}

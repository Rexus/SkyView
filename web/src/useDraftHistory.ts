import { useCallback, useState, type KeyboardEvent } from 'react'

type History<T> = {
  source: T
  draft: T
  undo: T[]
  redo: T[]
  group?: { field: string; time: number }
}

function startHistory<T>(source: T): History<T> {
  return { source, draft: source, undo: [], redo: [] }
}

export default function useDraftHistory<T>(source: T, disabled: boolean) {
  const [history, setHistory] = useState(() => startHistory(source))
  if (history.source !== source) setHistory(startHistory(source))

  const edit = useCallback((field: string, update: (draft: T) => T) => {
    if (disabled) return
    const time = Date.now()
    setHistory(current => {
      const draft = update(current.draft)
      if (draft === current.draft) return current
      const sameEdit = current.group?.field === field && time - current.group.time < 500
      const undo = sameEdit ? current.undo : [...current.undo.slice(-99), current.draft]
      return { ...current, draft, undo, redo: [], group: { field, time } }
    })
  }, [disabled])

  function finishEdit() {
    setHistory(current => current.group ? { ...current, group: undefined } : current)
  }

  function step(direction: 'undo' | 'redo') {
    const reverse = direction === 'undo' ? 'redo' : 'undo'
    setHistory(current => {
      const stack = current[direction]
      if (!stack.length) return current
      return {
        ...current,
        draft: stack[stack.length - 1],
        [direction]: stack.slice(0, -1),
        [reverse]: [...current[reverse], current.draft],
        group: undefined,
      }
    })
  }

  const onUndo = !disabled && history.undo.length ? () => step('undo') : undefined
  const onRedo = !disabled && history.redo.length ? () => step('redo') : undefined

  function onKeyDown(event: KeyboardEvent) {
    if (!(event.ctrlKey || event.metaKey) || event.altKey || event.nativeEvent.isComposing) return
    const key = event.key.toLowerCase()
    if (key !== 'z' && key !== 'y') return
    event.preventDefault()
    event.stopPropagation()
    if (key === 'y' || event.shiftKey) onRedo?.()
    else onUndo?.()
  }

  return { draft: history.draft, edit, finishEdit, onUndo, onRedo, onKeyDown }
}

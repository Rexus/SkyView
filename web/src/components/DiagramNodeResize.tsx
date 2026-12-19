import { useCallback, useEffect, useRef, useState, type MouseEvent, type PointerEvent } from 'react'
import { useReactFlow, type XYPosition } from '@xyflow/react'

export type NodeSize = { width: number; height: number }
export type NodeResizeLimits = { minWidth: number; minHeight: number; maxWidth?: number; maxHeight?: number }
export type NodeResizeControls = {
  limits: (key: string) => NodeResizeLimits | undefined
  onChange: (key: string, size: NodeSize) => void
}

const handles = [
  { axis: 'width', label: 'width' },
  { axis: 'height', label: 'height' },
  { axis: 'both', label: 'width and height' },
] as const
type ResizeAxis = typeof handles[number]['axis']
type ResizeGesture = {
  pointer: number
  handle: HTMLButtonElement
  axis: ResizeAxis
  start: XYPosition
  original: NodeSize
}

const bound = (value: number, min: number, max = Infinity) => Math.min(max, Math.max(min, value))
const stopPropagation = (event: MouseEvent) => event.stopPropagation()

/** An outline previews geometry without changing the saved view or reflowing ports mid-gesture. */
export default function DiagramNodeResize({ label, size, limits, onChange }: {
  label: string
  size: NodeSize
  limits: NodeResizeLimits
  onChange: (size: NodeSize) => void
}) {
  const { screenToFlowPosition } = useReactFlow()
  const gesture = useRef<ResizeGesture | undefined>(undefined)
  const [preview, setPreview] = useState<NodeSize>()

  const point = (event: PointerEvent<HTMLButtonElement>) =>
    screenToFlowPosition({ x: event.clientX, y: event.clientY }, { snapToGrid: false })

  const release = useCallback(() => {
    const active = gesture.current
    gesture.current = undefined
    if (active?.handle.hasPointerCapture(active.pointer)) active.handle.releasePointerCapture(active.pointer)
  }, [])

  useEffect(() => {
    const cancel = () => {
      if (!gesture.current) return
      release()
      setPreview(undefined)
    }
    const onEscape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || !gesture.current) return
      event.preventDefault()
      cancel()
    }
    document.addEventListener('keydown', onEscape, true)
    window.addEventListener('blur', cancel)
    return () => {
      document.removeEventListener('keydown', onEscape, true)
      window.removeEventListener('blur', cancel)
      release()
    }
  }, [release])

  const candidate = (event: PointerEvent<HTMLButtonElement>, active: ResizeGesture): NodeSize => {
    const position = point(event)
    const dx = Math.round(position.x - active.start.x)
    const dy = Math.round(position.y - active.start.y)
    return {
      width: active.axis === 'height' || !dx ? active.original.width :
        bound(active.original.width + dx, limits.minWidth, limits.maxWidth),
      height: active.axis === 'width' || !dy || (limits.maxHeight ?? Infinity) < limits.minHeight ? active.original.height :
        bound(active.original.height + dy, limits.minHeight, limits.maxHeight),
    }
  }

  const start = (event: PointerEvent<HTMLButtonElement>, axis: ResizeAxis) => {
    if (!event.isPrimary || event.button !== 0 || gesture.current) return
    event.preventDefault()
    event.stopPropagation()
    const handle = event.currentTarget
    handle.setPointerCapture(event.pointerId)
    gesture.current = { pointer: event.pointerId, handle, axis, start: point(event), original: size }
    setPreview(size)
  }

  const move = (event: PointerEvent<HTMLButtonElement>) => {
    const active = gesture.current
    if (active?.pointer !== event.pointerId) return
    event.stopPropagation()
    setPreview(candidate(event, active))
  }

  const finish = (event: PointerEvent<HTMLButtonElement>, commit: boolean) => {
    const active = gesture.current
    if (active?.pointer !== event.pointerId) return
    event.stopPropagation()
    const next = commit ? candidate(event, active) : undefined
    release()
    setPreview(undefined)
    if (next && (next.width !== active.original.width || next.height !== active.original.height)) onChange(next)
  }

  return <>
    {preview && <div className="diagram-node-resize-preview" aria-hidden="true" style={preview} />}
    {handles.map(({ axis, label: dimension }) => <button key={axis} type="button" className="diagram-node-resize-handle nodrag nopan"
      tabIndex={-1} data-axis={axis} aria-label={`Resize ${dimension} of ${label}`}
      title={`Drag to resize ${dimension}. For keyboard editing, use Width and Height in Layout properties.`}
      onPointerDown={event => start(event, axis)} onPointerMove={move}
      onPointerUp={event => finish(event, true)} onPointerCancel={event => finish(event, false)}
      onLostPointerCapture={event => finish(event, false)}
      onClick={stopPropagation} onDoubleClick={stopPropagation} />)}
  </>
}

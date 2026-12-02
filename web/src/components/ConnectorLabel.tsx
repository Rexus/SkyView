import { useEffect, useRef, useState } from 'react'
import { EdgeLabelRenderer, useReactFlow } from '@xyflow/react'
import { labelBounds, labelLeader, routeMidpoint } from '../relationshipLabels'
import type { RouteSegment } from '../sharedRouting'
import type { Point } from '../sharedViews'

export default function ConnectorLabel({ id, text, position, points, leader, selected, onChange }: {
  id: string
  text: string
  position: Point
  points?: Point[]
  leader?: RouteSegment
  selected?: boolean
  onChange?: (position: Point | null) => void
}) {
  const flow = useReactFlow()
  const drag = useRef<{ id: number; x: number; y: number } | undefined>(undefined)
  const suppressClick = useRef(false)
  const [preview, setPreview] = useState<{ position: Point; snapped: boolean }>()
  const cancel = () => { drag.current = undefined; setPreview(undefined) }
  const editable = !!onChange
  useEffect(() => { if (!editable) cancel() }, [editable])
  const offset = (start: { x: number; y: number }, x: number, y: number) => {
    const zoom = flow.getZoom()
    const next: Point = [position[0] + (x - start.x) / zoom, position[1] + (y - start.y) / zoom]
    if (points && points.length >= 2) {
      const center = routeMidpoint(points)
      if (Math.hypot(next[0] - center[0], next[1] - center[1]) <= Math.min(28, 12 / zoom)) {
        return { position: center, snapped: true }
      }
    }
    return { position: [Math.round(next[0]), Math.round(next[1])] as Point, snapped: false }
  }
  const [x, y] = preview?.position ?? position
  const bounds = labelBounds(text, [x, y])
  const line = preview && points ? labelLeader(points, bounds) : leader
  const label = <text className="relationship-label" x={x} y={y}>{text}</text>
  const directions: Record<string, Point> = { ArrowLeft: [-1, 0], ArrowRight: [1, 0], ArrowUp: [0, -1], ArrowDown: [0, 1] }
  return <>
    {line && <path className="relationship-label-leader" d={`M${line[0].join(' ')} L${line[1].join(' ')}`} />}
    {editable ? <EdgeLabelRenderer><svg className="diagram-relationship connector-label-layer">
      <g className="connector-label-editable nodrag nopan" data-id={id} role="button" tabIndex={selected ? 0 : -1}
      aria-label={`Move connector label ${text}`} data-snapped={preview?.snapped || undefined}
      onPointerDown={event => {
        if (event.button !== 0) return
        event.preventDefault()
        event.stopPropagation()
        suppressClick.current = false
        event.currentTarget.focus()
        event.currentTarget.setPointerCapture(event.pointerId)
        drag.current = { id: event.pointerId, x: event.clientX, y: event.clientY }
      }}
      onPointerMove={event => {
        const start = drag.current
        if (start?.id === event.pointerId && Math.hypot(event.clientX - start.x, event.clientY - start.y) >= 3) {
          setPreview(offset(start, event.clientX, event.clientY))
        }
      }}
      onPointerUp={event => {
        const start = drag.current
        if (start?.id !== event.pointerId) return
        if (Math.hypot(event.clientX - start.x, event.clientY - start.y) >= 3) {
          suppressClick.current = true
          const next = offset(start, event.clientX, event.clientY)
          onChange?.(next.snapped ? null : next.position)
        }
        cancel()
      }}
      onLostPointerCapture={cancel}
      onClick={event => { if (suppressClick.current) event.stopPropagation() }}
      onKeyDown={event => {
        const direction = directions[event.key]
        if (!onChange || (!direction && event.key !== 'Home')) return
        event.preventDefault()
        event.stopPropagation()
        if (!direction) { onChange(null); return }
        const step = event.shiftKey ? 12 : 3
        onChange([position[0] + step * direction[0], position[1] + step * direction[1]])
      }}>
      <rect {...bounds} fill="transparent" rx={2} />
      {label}
      </g>
    </svg></EdgeLabelRenderer> : label}
  </>
}

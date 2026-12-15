import { useCallback, useContext, useEffect, useMemo, useRef, useState } from 'react'
import {
  ReactFlow, Background, BackgroundVariant, MiniMap, Panel, ViewportPortal,
  getNodesBounds, useNodesInitialized, useReactFlow, useStore, useStoreApi,
  type Node, type Edge, type Connection, type ReactFlowProps, type ReactFlowInstance, type NodeProps, type NodePositionChange, type Rect,
} from '@xyflow/react'
import { Hand, Map as MapIcon, Maximize, Minus, MousePointer2, Plus } from 'lucide-react'
import SysmlNode, { GlyphNode, type SysmlNodeData } from './SysmlNode'
import NoteNode from './NoteNode'
import RelationshipEdge from './RelationshipEdge'
import { PROJECT_ID } from '../api'
import type { Point } from '../sharedViews'
import { snapPlacement, type PlacementGuide } from '../layoutGuides'
import type { RouteBox } from '../sharedRouting'
import type { ChangeConnectorLabel, ChangeConnectorRoute } from '../connectorRoutes'
import { elementDragType, partDragType, readElementDrag, type DropPosition } from '../elementDrag'
import type { DiagramCreation, MenuItem } from '../diagramAuthoring'
import { relationshipFromHandle, relationshipToHandle } from '../diagramConnections'
import { isPartOwnershipCandidate, partOwnerName, type PartOwnerChoices } from '../partOwnership'
import { isDirectRelationshipNode, relationshipLabel, type DirectRelationship, type RelationshipDrawing } from '../relationshipAuthoring'
import type { SysmlElement } from '../types'
import { ContextMenu } from './SourceSymbolMenu'
import type { NodeResizeControls } from './DiagramNodeResize'
import { DiagramChangeReviewButton, DiagramChangeReviewContext, DiagramChangeReviewPanel, DiagramDraftNotice } from './DiagramChangeReview'

function BoundaryNode({ data, selected }: NodeProps) {
  return <GlyphNode data={data as Partial<SysmlNodeData>} selected={selected} annotation />
}
const nodeTypes = { sysml: SysmlNode, note: NoteNode, boundary: BoundaryNode }
const edgeTypes = { relationship: RelationshipEdge }
const overviewMapKey = 'skyview-overview-map'
const minZoom = .0001
const maxZoom = 2.5
const reducesMotion = () => window.matchMedia?.('(prefers-reduced-motion: reduce)').matches ?? false
type PartOwnerDrag = { part: string; card: string; choices: PartOwnerChoices }
type RelationshipDrag = { key: string; node: string; choices: ReadonlyMap<string, DirectRelationship[]> }

function boundsEqual(a: Rect, b: Rect) {
  return a.x === b.x && a.y === b.y && a.width === b.width && a.height === b.height
}

function scopeFrame(bounds: Rect) {
  if (bounds.width <= 0 || bounds.height <= 0) return undefined
  return { x: bounds.x - 24, y: bounds.y - 28, width: bounds.width + 48, height: bounds.height + 52 }
}

function withRouteBounds(bounds: Rect, edges: Edge[]): Rect {
  if (!bounds.width || !bounds.height) return bounds
  let { x, y } = bounds
  let right = x + bounds.width, bottom = y + bounds.height
  for (const { data } of edges) {
    const geometry = data as { points?: Point[]; labelBounds?: Rect } | undefined
    for (const [u, v] of geometry?.points ?? []) {
      x = Math.min(x, u); y = Math.min(y, v)
      right = Math.max(right, u); bottom = Math.max(bottom, v)
    }
    const label = geometry?.labelBounds
    if (label) {
      x = Math.min(x, label.x); y = Math.min(y, label.y)
      right = Math.max(right, label.x + label.width); bottom = Math.max(bottom, label.y + label.height)
    }
  }
  return { x, y, width: right - x, height: bottom - y }
}

function CanvasTools({ title, frameBounds, fitRevision, split, hand, onHand, includeRoutes, onClearSelection, cancelDrag, cancelConnection }: {
  title?: string
  frameBounds?: Rect
  fitRevision: number
  split: boolean
  hand: boolean
  onHand: (hand: boolean) => void
  includeRoutes: boolean
  onClearSelection?: () => void
  cancelDrag: () => boolean
  cancelConnection: () => void
}) {
  const flow = useReactFlow()
  const store = useStoreApi()
  const measured = useNodesInitialized()
  const width = useStore(state => state.width)
  const height = useStore(state => state.height)
  useEffect(() => {
    const onEscape = (event: KeyboardEvent) => {
      const target = event.target
      if (event.key !== 'Escape' || event.defaultPrevented ||
          (target instanceof Element && target.closest('input, textarea, select, [contenteditable="true"]')) ||
          document.querySelector('[role="dialog"][aria-modal="true"]')) return
      if (cancelDrag()) return
      const state = store.getState()
      if (state.connection.inProgress || state.connectionClickStartHandle) {
        cancelConnection()
        state.cancelConnection()
        store.setState({ connectionClickStartHandle: null })
      } else if (hand) onHand(false)
      else {
        state.unselectNodesAndEdges()
        onClearSelection?.()
      }
    }
    document.addEventListener('keydown', onEscape)
    return () => document.removeEventListener('keydown', onEscape)
  }, [store, hand, onHand, onClearSelection, cancelDrag, cancelConnection])
  const caption = useRef<HTMLSpanElement>(null)
  const [map, setMap] = useState(() => window.sessionStorage.getItem(overviewMapKey) !== 'false')
  useEffect(() => {
    window.sessionStorage.setItem(overviewMapKey, String(map))
  }, [map])
  const bounds = useStore(state => {
    const cards = getNodesBounds(state.nodes.filter(node => !node.hidden),
      { nodeLookup: state.nodeLookup, nodeOrigin: state.nodeOrigin })
    return includeRoutes ? withRouteBounds(cards, state.edges) : cards
  }, boundsEqual)
  const contentFrame = scopeFrame(bounds)
  const frame = frameBounds ?? contentFrame
  const fit = useCallback(() => {
    // Layout can replace nodes between scheduling the fit and measuring the new cards.
    if (!flow.viewportInitialized || !store.getState().nodesInitialized) return false
    const visible = flow.getNodes().filter(node => !node.hidden)
    const cards = flow.getNodesBounds(visible)
    const rect = scopeFrame(includeRoutes ? withRouteBounds(cards, flow.getEdges()) : cards)
    if (!rect) return false
    const titleHeight = caption.current?.offsetHeight ?? 0
    void flow.fitBounds({ ...rect, y: rect.y - titleHeight, height: rect.height + titleHeight }, {
      padding: .08, duration: reducesMotion() ? 0 : 160,
    })
    return true
  }, [flow, store, includeRoutes])
  const fitRequest = [fitRevision, split].join(':')
  const fitKey = [fitRequest, width, height].join(':')
  const appliedFit = useRef<{ key: string; request: string } | undefined>(undefined)
  useEffect(() => {
    if (appliedFit.current?.key === fitKey || !flow.viewportInitialized || !measured || !width || !height) return
    const apply = () => {
      const state = store.getState()
      if (state.width !== width || state.height !== height || !fit()) return
      appliedFit.current = { key: fitKey, request: fitRequest }
    }
    // A sliding sidebar or dragged splitter reports a new size on every frame.
    // Fit the settled size once instead of restarting the zoom on every frame.
    if (appliedFit.current?.request === fitRequest && !reducesMotion()) {
      const pending = window.setTimeout(apply, 90)
      return () => window.clearTimeout(pending)
    }
    const pending = requestAnimationFrame(apply)
    return () => cancelAnimationFrame(pending)
  }, [fitKey, fitRequest, flow.viewportInitialized, measured, width, height, bounds, fit, store])
  return <>
    <Panel position="top-right" className="canvas-tools">
      <div role="group" aria-label="Diagram viewport tools">
        <button type="button" className="icon-button tooltip" aria-label="Select elements" data-tip="Select elements"
          aria-pressed={!hand} onClick={() => onHand(false)}><MousePointer2 size={15} /></button>
        <button type="button" className="icon-button tooltip" aria-label="Pan diagram" data-tip="Pan diagram"
          aria-pressed={hand} onClick={() => onHand(true)}><Hand size={15} /></button>
        <span className="tools-sep" aria-hidden="true" />
        <button type="button" className="icon-button tooltip" aria-label="Zoom in" data-tip="Zoom in"
          onClick={() => void flow.zoomIn({ duration: 110 })}><Plus size={15} /></button>
        <button type="button" className="icon-button tooltip" aria-label="Zoom out" data-tip="Zoom out"
          onClick={() => void flow.zoomOut({ duration: 110 })}><Minus size={15} /></button>
        <button type="button" className="icon-button tooltip" aria-label="Fit diagram to window" data-tip="Fit to window"
          onClick={() => fit()} disabled={!measured || !contentFrame}><Maximize size={15} /></button>
        <button type="button" className="icon-button tooltip" aria-label="Overview map" data-tip="Overview map"
          aria-pressed={map} onClick={() => setMap(value => !value)}><MapIcon size={15} /></button>
        <DiagramChangeReviewButton />
      </div>
      <DiagramDraftNotice />
      <DiagramChangeReviewPanel />
    </Panel>
    {title && frame && <ViewportPortal>
      <div aria-hidden="true" className="diagram-scope-frame" style={{ left: frame.x, top: frame.y, width: frame.width, height: frame.height }}>
        <span ref={caption}>{title}</span>
      </div>
    </ViewportPortal>}
    {map && <MiniMap pannable zoomable style={{ width: 130, height: 82 }}
      nodeColor={n => n.type === 'boundary' ? 'var(--border-strong)' : 'var(--accent-line)'}
      maskColor="var(--minimap-mask)" />}
  </>
}

/** One interactive canvas, viewport and scope frame for automatic and saved views. */
export default function DiagramCanvas<N extends Node = Node, E extends Edge = Edge>({
  frameTitle, frameBounds, fitRevision = 0, split = false, elementDrop, includeRoutes = false, onConnectorRouteChange,
  onConnectorLabelChange, onClearSelection, onElementsInView, creation, relationshipDrawing, nativeElement, emptyMessage, nodeResize, ...props
}: ReactFlowProps<N, E> & {
  frameTitle?: string
  frameBounds?: Rect
  fitRevision?: number
  includeRoutes?: boolean
  onConnectorRouteChange?: ChangeConnectorRoute
  onConnectorLabelChange?: ChangeConnectorLabel
  onClearSelection?: () => void
  onElementsInView?: (ids: ReadonlySet<string> | undefined) => void
  split?: boolean
  elementDrop?: { file: string; place: (id: string, position: DropPosition) => void }
  creation?: DiagramCreation
  relationshipDrawing?: RelationshipDrawing
  nativeElement?: (id: string) => SysmlElement | undefined
  emptyMessage?: string
  nodeResize?: NodeResizeControls
}) {
  const instance = useRef<ReactFlowInstance<N, E> | null>(null)
  const canvas = useRef<HTMLDivElement>(null)
  const marks = useContext(DiagramChangeReviewContext)?.marks
  const [hand, setHand] = useState(false)
  const [guides, setGuides] = useState<PlacementGuide[]>([])
  const [ownerDrag, setOwnerDrag] = useState<PartOwnerDrag>()
  const [ownerHover, setOwnerHover] = useState<string>()
  const relationshipDrag = useRef<RelationshipDrag | undefined>(undefined)
  const [relationshipTargets, setRelationshipTargets] = useState<RelationshipDrag>()
  const [menu, setMenu] = useState<{ x: number; y: number; items: MenuItem[]; focus: HTMLElement | SVGElement; label?: string }>()
  const dismissMenu = useCallback(() => setMenu(undefined), [])
  const canvasItem = '.react-flow__node, .react-flow__edge, .connector-label-editable, [data-diagram-port]'
  const openMenu = (target: Element, anchor: HTMLElement | SVGElement, x: number, y: number) => {
    const flow = instance.current
    if (!creation || !flow || hand) return false
    const nodeId = target.closest('.react-flow__node')?.getAttribute('data-id')
    const edgeId = target.closest('.react-flow__edge, .connector-label-editable')?.getAttribute('data-id')
    const edge = edgeId ? flow.getEdge(edgeId) : undefined
    const node = nodeId ? flow.getNode(nodeId)?.data as Partial<SysmlNodeData> | undefined : undefined
    const relation = edge?.data?.elementId
    const portId = target.closest('[data-diagram-port]')?.getAttribute('data-diagram-port')
    const port = portId && node?.glyph?.ports.some(item => item.id === portId) ? nativeElement?.(portId) : undefined
    if (portId && port?.kind !== 'port') return false
    const element = port ?? (nodeId ? node?.element : typeof relation === 'string' ? nativeElement?.(relation) : undefined)
    const nodeKey = port?.id ?? (typeof node?.viewKey === 'string' ? node.viewKey : undefined)
    const edgeKey = typeof edge?.data?.viewKey === 'string' ? edge.data.viewKey : undefined
    if ((nodeId || edgeId) && !element && !nodeKey && !edgeKey) return false
    const point = flow.screenToFlowPosition({ x, y }, { snapToGrid: false })
    const readOnly = !!port && (port.parentId !== node?.element?.id || !!node?.glyph?.declarationId)
    const items = creation.menu({ element, nodeKey, edgeKey, point, readOnly })
    if (!items.length) return false
    const focus = port && anchor.getAttribute('tabindex') === null
      ? target.closest<HTMLElement>('.react-flow__node')?.querySelector<HTMLElement>(
        `[data-diagram-port="${CSS.escape(port.id)}"][tabindex="0"]`) ?? anchor
      : anchor
    setMenu({ x, y, items, focus })
    return true
  }
  const reportedElements = useRef<ReadonlySet<string> | undefined>(undefined)
  useEffect(() => () => {
    reportedElements.current = undefined
    onElementsInView?.(undefined)
  }, [onElementsInView])
  useEffect(() => {
    if (!onElementsInView) return
    const cards = new Set<string>()
    const shown = new Set<string>()
    for (const node of props.nodes ?? []) {
      if (node.hidden || node.type !== 'sysml') continue
      const { element, glyph } = node.data as Partial<SysmlNodeData>
      if (!element || !glyph) continue
      cards.add(node.id)
      shown.add(element.id)
      for (const port of glyph.ports) shown.add(port.id)
    }
    for (const edge of props.edges ?? []) {
      if (!edge.hidden && typeof edge.data?.elementId === 'string' && cards.has(edge.source) && cards.has(edge.target)) {
        shown.add(edge.data.elementId)
      }
    }
    const previous = reportedElements.current
    if (previous?.size === shown.size && [...shown].every(id => previous.has(id))) return
    reportedElements.current = shown
    onElementsInView(shown)
  }, [onElementsInView, props.nodes, props.edges])
  const drag = useRef<{ initial: NodePositionChange[]; cancelled: boolean; ownership?: PartOwnerDrag } | undefined>(undefined)
  const connectionCancelled = useRef(false)
  const clearRelationshipDrag = () => {
    relationshipDrag.current = undefined
    setRelationshipTargets(undefined)
  }
  useEffect(() => {
    clearRelationshipDrag()
    setMenu(current => current?.label === 'Choose a relationship' ? undefined : current)
  }, [relationshipDrawing?.key, hand])
  const relationshipElement = (nodeId: string | null) => {
    const node = nodeId && instance.current?.getNode(nodeId)
    if (!node || node.type !== 'sysml' || node.hidden) return
    const { element, glyph } = node.data as Partial<SysmlNodeData>
    if (isDirectRelationshipNode(element) && glyph && !glyph.declarationId && (!element.file || element.file === relationshipDrawing?.file)) return element
  }
  const beginConnection = (params: { nodeId: string | null; handleId: string | null }) => {
    connectionCancelled.current = false
    clearRelationshipDrag()
    if (hand || params.handleId !== relationshipFromHandle || !params.nodeId || !relationshipDrawing) return
    const origin = relationshipElement(params.nodeId)
    if (!origin) return
    const drawing = { key: relationshipDrawing.key, node: params.nodeId, choices: relationshipDrawing.options(origin) }
    relationshipDrag.current = drawing
    setRelationshipTargets(drawing)
  }
  const directChoices = (connection: Connection | E) => {
    const drawing = relationshipDrag.current
    const target = relationshipElement(connection.target)
    return connection.sourceHandle === relationshipFromHandle && connection.targetHandle === relationshipToHandle &&
      drawing && drawing.node === connection.source && drawing.key === relationshipDrawing?.key && target
      ? drawing.choices.get(target.id) : undefined
  }
  const connect = (connection: Connection) => {
    if (connectionCancelled.current) return
    if (connection.sourceHandle !== relationshipFromHandle && connection.targetHandle !== relationshipToHandle) {
      props.onConnect?.(connection)
      return
    }
    const choices = directChoices(connection)
    if (!choices?.length || !relationshipDrawing) return
    const source = canvas.current?.querySelector<HTMLElement>(`.react-flow__node[data-id="${CSS.escape(connection.source)}"]`)
    const target = canvas.current?.querySelector<HTMLElement>(`.react-flow__node[data-id="${CSS.escape(connection.target)}"] .relationship-drop-handle`)
    const bounds = target?.getBoundingClientRect()
    if (!source || !bounds) return
    setMenu({ x: bounds.right, y: bounds.bottom, focus: source, label: 'Choose a relationship', items: choices.map(change => ({
      label: `Add ${relationshipLabel(change.kind).toLowerCase()}`,
      description: `${nativeElement?.(change.sourceId)?.qname ?? change.sourceId} ${change.kind === 'binding' ? '=' : '→'} ${nativeElement?.(change.targetId)?.qname ?? change.targetId}`,
      run: () => relationshipDrawing.create(change),
    })) })
  }
  const endOwnerDrag = () => { setOwnerDrag(undefined); setOwnerHover(undefined) }
  const ownerTarget = (event: MouseEvent | TouchEvent, moving: PartOwnerDrag) => {
    if (!('clientX' in event)) return
    const stack = document.elementsFromPoint(event.clientX, event.clientY).filter(item => canvas.current?.contains(item))
    if (moving.choices.out && stack.some(item => item.closest('[data-part-owner-out]'))) return moving.choices.out
    const card = stack.map(item => item.closest('.react-flow__node'))
      .find(item => item && item.getAttribute('data-id') !== moving.card)
    const nodeId = card?.getAttribute('data-id')
    if (!nodeId) return
    const { element, glyph } = (instance.current?.getNode(nodeId)?.data ?? {}) as Partial<SysmlNodeData>
    if (!element || glyph?.declarationId) return
    return moving.choices.into.find(owner => owner.id === element.id) ??
      (moving.choices.out?.id === element.id ? moving.choices.out : undefined)
  }
  const cancelDrag = () => {
    if (!drag.current || drag.current.cancelled) return false
    drag.current.cancelled = true
    setGuides([])
    endOwnerDrag()
    props.onNodesChange?.(drag.current.initial)
    return true
  }
  const guidedPosition = (node: N, dragged: N[], bypass: boolean) => {
    const flow = instance.current
    if (!flow || bypass || dragged.length !== 1 || (node.type !== 'sysml' && node.type !== 'boundary')) {
      return { node, guides: [] }
    }
    const boxFor = (item: N): RouteBox => ({
      ...item.position, width: item.measured?.width ?? item.width ?? 0, height: item.measured?.height ?? item.height ?? 0,
    })
    const moving = boxFor(node)
    if (!moving.width || !moving.height) return { node, guides: [] }
    const peers = flow.getNodes().filter(item => item.id !== node.id && item.parentId === node.parentId &&
      !item.hidden && (item.type === 'sysml' || item.type === 'boundary')).map(boxFor).filter(box => box.width && box.height)
    const parent = node.parentId ? flow.getNode(node.parentId) : undefined
    const parentBounds = parent ? flow.getNodesBounds([parent]) : undefined
    const result = snapPlacement(moving, peers, Math.min(26, 8 / flow.getZoom()),
      parentBounds && { ...parentBounds, x: 0, y: 0 })
    const absolute = ([x, y]: Point): Point => [x + (parentBounds?.x ?? 0), y + (parentBounds?.y ?? 0)]
    return { node: { ...node, position: result.position }, guides: result.guides.map(guide => ({
      ...guide, from: absolute(guide.from), to: absolute(guide.to),
    })) }
  }
  const applyPosition = (node: N, adjusted: N, dragging: boolean) => {
    if (adjusted.position.x !== node.position.x || adjusted.position.y !== node.position.y) {
      props.onNodesChange?.([{ id: node.id, type: 'position', position: adjusted.position, dragging }])
    }
  }
  const ownershipFile = creation?.ownership?.file
  const relationshipFile = relationshipDrawing?.file
  const drawTargets = relationshipTargets?.key === relationshipDrawing?.key ? relationshipTargets?.choices : undefined
  const nodes = useMemo(() => {
    const decorated = marks?.size || ownerDrag || ownershipFile || relationshipFile ? props.nodes?.map(node => {
      if (node.type !== 'sysml') return node
      const { element, glyph } = node.data as Partial<SysmlNodeData>
      const change = marks?.get(glyph?.declarationId ?? element?.id ?? node.id)
      const portChanges = marks?.size ? new Map((glyph?.ports ?? []).flatMap(port => {
        const change = marks.get(port.id)
        return change ? [[port.id, change] as const] : []
      })) : undefined
      const possibleOwner = element && !glyph?.declarationId && ownerDrag &&
        (ownerDrag.choices.out?.id === element.id || ownerDrag.choices.into.some(owner => owner.id === element.id))
      // ReactFlow otherwise captures Shift on the pane for marquee selection. Authorized cards keep their drag gesture.
      const ownerDraggable = ownershipFile && node.draggable !== false && !glyph?.declarationId &&
        isPartOwnershipCandidate(element) && (!element.file || element.file === ownershipFile)
      const relationshipHandle = !!relationshipFile && !hand && !!glyph && !glyph.declarationId &&
        isDirectRelationshipNode(element) && (!element.file || element.file === relationshipFile)
      const relationshipTarget = relationshipHandle && drawTargets?.has(element.id)
      if (!change && !portChanges?.size && !possibleOwner && !ownerDraggable && !relationshipHandle) return node
      return { ...node, data: { ...node.data, change, portChanges, relationshipHandle, relationshipTarget }, className: [node.className,
        ownerDraggable && 'nokey', possibleOwner && 'part-owner-candidate',
        possibleOwner && element.id === ownerHover && 'part-owner-hover',
      ].filter(Boolean).join(' ') }
    }) : props.nodes
    if (hand) return decorated?.map(node => ({ ...node, draggable: false, connectable: false, selectable: false }))
    if (!nodeResize || props.nodesDraggable === false) return decorated
    const selected = decorated?.filter(node => node.selected && !node.hidden)
    if (selected?.length !== 1) return decorated
    const [node] = selected
    const { viewKey, ownLock, inheritedLock } = node.data as Partial<SysmlNodeData>
    if (node.type !== 'sysml' || node.draggable === false || !viewKey || ownLock || inheritedLock) return decorated
    const limits = nodeResize.limits(viewKey)
    if (!limits) return decorated
    return decorated?.map(item => item.id === node.id
      ? { ...item, data: { ...item.data, resize: { limits, onChange: size => nodeResize.onChange(viewKey, size) } satisfies SysmlNodeData['resize'] } }
      : item)
  }, [hand, marks, nodeResize, ownerDrag, ownerHover, ownershipFile, relationshipFile, drawTargets, props.nodes, props.nodesDraggable])
  const edges = useMemo(() => props.edges?.map(edge => {
    if (edge.type !== 'relationship') return edge
    const change = typeof edge.data?.elementId === 'string' ? marks?.get(edge.data.elementId) : undefined
    const editing = onConnectorRouteChange && !hand && edge.data?.routeEditable !== false
    if (!change && !editing) return edge
    return { ...edge, data: { ...edge.data, change,
      ...(editing && { onRouteChange: onConnectorRouteChange, onLabelChange: onConnectorLabelChange }),
    } }
  }), [props.edges, marks, onConnectorRouteChange, onConnectorLabelChange, hand])
  return <div ref={canvas} className={'diagram-canvas' + (hand ? ' pan-mode' : '')} aria-label="Interactive SysML diagram" tabIndex={0}
    data-drawing-relationship={drawTargets ? true : undefined}
    onContextMenuCapture={event => {
      if (!(event.target instanceof Element) || event.target.closest('button, .react-flow__panel') ||
        !event.target.closest(`.react-flow__pane, ${canvasItem}`)) return
      if (openMenu(event.target, event.target.closest<HTMLElement | SVGElement>(canvasItem) ?? event.currentTarget,
        event.clientX, event.clientY)) {
        event.preventDefault()
        event.stopPropagation()
      }
    }}
    onKeyDown={event => {
      if (event.defaultPrevented || !(event.target instanceof HTMLElement || event.target instanceof SVGElement) ||
        !(event.key === 'ContextMenu' || event.shiftKey && event.key === 'F10')) return
      if (event.target !== event.currentTarget && !event.target.matches(canvasItem)) return
      const bounds = event.target.getBoundingClientRect()
      if (openMenu(event.target, event.target, bounds.left + Math.min(24, bounds.width / 2), bounds.top + Math.min(24, bounds.height / 2))) {
        event.preventDefault()
        event.stopPropagation()
      }
    }}
    onDragOver={event => {
      const types = event.dataTransfer.types
      if (!(elementDrop && types.includes(elementDragType) || creation?.addPart && types.includes(partDragType))) return
      event.preventDefault()
      event.dataTransfer.dropEffect = 'copy'
    }}
    onDrop={event => {
      const types = event.dataTransfer.types
      const newPart = creation?.addPart && types.includes(partDragType) ? creation.addPart : undefined
      if (!newPart && !(elementDrop && types.includes(elementDragType))) return
      event.preventDefault()
      event.stopPropagation()
      if (!instance.current) return
      const position = instance.current.screenToFlowPosition({ x: event.clientX, y: event.clientY }, { snapToGrid: false })
      if (newPart) { newPart(position); return }
      const item = readElementDrag(event.dataTransfer)
      if (item?.project !== PROJECT_ID || item.file !== elementDrop?.file) return
      elementDrop.place(item.id, position)
    }}>
    <ReactFlow<N, E> {...props} nodes={nodes} edges={edges}
      onNodesChange={changes => props.onNodesChange?.(drag.current?.ownership
        ? changes.filter(change => change.type !== 'position') : changes)}
      onInit={flow => { instance.current = flow; props.onInit?.(flow) }}
      onPaneClick={event => { props.onPaneClick?.(event); onClearSelection?.() }}
      onNodeClick={hand ? undefined : props.onNodeClick} onEdgeClick={hand ? undefined : props.onEdgeClick}
      onNodeDoubleClick={hand ? undefined : props.onNodeDoubleClick}
      zoomOnDoubleClick={false}
      onDoubleClick={event => {
        const flow = instance.current
        if (!flow || !(event.target as Element).classList?.contains('react-flow__pane')) return
        const { x, y, zoom } = flow.getViewport()
        const nextZoom = Math.max(minZoom, Math.min(maxZoom, zoom * (event.shiftKey ? .5 : 2)))
        if (nextZoom === zoom) return
        const anchor = flow.screenToFlowPosition({ x: event.clientX, y: event.clientY }, { snapToGrid: false })
        const scaleChange = zoom - nextZoom
        void flow.setViewport({ x: x + anchor.x * scaleChange, y: y + anchor.y * scaleChange, zoom: nextZoom },
          { duration: reducesMotion() ? 0 : 160 })
      }}
      onNodeDragStart={(event, node, dragged) => {
        const { element, glyph } = node.data as Partial<SysmlNodeData>
        const choices = event.shiftKey && dragged.length <= 1 && node.type === 'sysml' && element &&
          !glyph?.declarationId ? creation?.ownership?.choices(element.id) : undefined
        const ownership = choices && element ? { part: element.id, card: node.id, choices } : undefined
        drag.current = { initial: (dragged.length ? dragged : [node]).map(item => ({
          id: item.id, type: 'position', position: { ...item.position }, dragging: false,
        })), cancelled: false, ownership }
        if (ownership) { setOwnerDrag(ownership); return }
        props.onNodeDragStart?.(event, node, dragged)
      }}
      onNodeDrag={(event, node, dragged) => {
        if (drag.current?.cancelled) { props.onNodesChange?.(drag.current.initial); return }
        if (drag.current?.ownership) {
          setOwnerHover(ownerTarget(event, drag.current.ownership)?.id)
          return
        }
        const adjusted = guidedPosition(node, dragged, !!event.altKey)
        setGuides(adjusted.guides)
        applyPosition(node, adjusted.node, true)
        props.onNodeDrag?.(event, adjusted.node, dragged)
      }}
      onNodeDragStop={(event, node, dragged) => {
        const completed = drag.current
        drag.current = undefined
        if (completed?.cancelled) { props.onNodesChange?.(completed.initial); return }
        if (completed?.ownership) {
          const target = ownerTarget(event, completed.ownership)
          endOwnerDrag()
          props.onNodesChange?.(completed.initial)
          if (target) creation?.ownership?.move(completed.ownership.part, target.id)
          return
        }
        const adjusted = guidedPosition(node, dragged, !!event.altKey)
        setGuides([])
        applyPosition(node, adjusted.node, false)
        props.onNodeDragStop?.(event, adjusted.node, dragged.map(item => item.id === node.id ? adjusted.node : item))
      }}
      onConnectStart={(event, params) => { beginConnection(params); props.onConnectStart?.(event, params) }}
      onClickConnectStart={(event, params) => { beginConnection(params); props.onClickConnectStart?.(event, params) }}
      onConnectEnd={(event, params) => { clearRelationshipDrag(); props.onConnectEnd?.(event, params) }}
      onClickConnectEnd={(event, params) => { clearRelationshipDrag(); props.onClickConnectEnd?.(event, params) }}
      isValidConnection={connection => !hand && !connectionCancelled.current &&
        (connection.sourceHandle === relationshipFromHandle || connection.targetHandle === relationshipToHandle
          ? !!directChoices(connection)?.length : props.isValidConnection?.(connection) ?? true)}
      onConnect={connect}
      panOnDrag={hand ? true : [1, 2]} elementsSelectable={!hand}
      nodeTypes={nodeTypes} edgeTypes={edgeTypes}
      minZoom={minZoom} maxZoom={maxZoom} proOptions={{ hideAttribution: true }} deleteKeyCode={null}
      defaultEdgeOptions={{ type: 'smoothstep' }}>
      <Background variant={BackgroundVariant.Lines} gap={40} lineWidth={.65} color="var(--grid-line)" />
      {ownerDrag && <Panel position="bottom-left" className="part-owner-drop" role="status">
        {ownerDrag.choices.into.length > 0 ? <span>Drop onto a highlighted sibling part</span>
          : !ownerDrag.choices.out && <span>No eligible owner in this file</span>}
        {ownerDrag.choices.out && <span data-part-owner-out className={ownerHover === ownerDrag.choices.out.id ? 'active' : undefined}>
          Move out to {partOwnerName(ownerDrag.choices.out)}
        </span>}
      </Panel>}
      {emptyMessage && <div className="diagram-empty-message">{emptyMessage}</div>}
      {!!guides.length && <ViewportPortal><svg className="placement-guides" aria-hidden="true">
        {guides.map(({ kind, from: [x1, y1], to: [x2, y2] }, index) => {
          const dx = x1 === x2 ? 4 : 0, dy = y1 === y2 ? 4 : 0
          return <g key={index} className={kind}>
            <line x1={x1} y1={y1} x2={x2} y2={y2} vectorEffect="non-scaling-stroke" />
            {kind === 'spacing' && <>
              <line x1={x1 - dx} y1={y1 - dy} x2={x1 + dx} y2={y1 + dy} vectorEffect="non-scaling-stroke" />
              <line x1={x2 - dx} y1={y2 - dy} x2={x2 + dx} y2={y2 + dy} vectorEffect="non-scaling-stroke" />
            </>}
          </g>
        })}
      </svg></ViewportPortal>}
      <CanvasTools split={split} title={frameTitle} frameBounds={frameBounds} fitRevision={fitRevision} hand={hand} onHand={setHand} includeRoutes={includeRoutes}
        onClearSelection={onClearSelection} cancelDrag={cancelDrag} cancelConnection={() => { connectionCancelled.current = true; clearRelationshipDrag() }} />
    </ReactFlow>
    {menu && <ContextMenu target={menu} label={menu.label ?? 'Diagram actions'} onDismiss={dismissMenu} restoreFocus={() => menu.focus.focus()} />}
  </div>
}

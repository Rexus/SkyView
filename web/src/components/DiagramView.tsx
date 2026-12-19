import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import {
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
} from '@xyflow/react'
import { layoutArrangement, type LayoutChoice } from '../flowLayout'
import { canPlaceElement, type DropPosition } from '../elementDrag'
import { draftDiagramIdentities, sameDraftAttachments } from '../diagramDraftIdentity'
import { visibleOwner } from '../sourceNavigation'
import { isDiagramRelationship, isSavedRelationship, relationshipEnds, relationshipName } from '../viewSelection'
import { routeModelEdges } from '../modelDiagramRouting'
import { routeMidpoint } from '../relationshipLabels'
import { attachmentSide, clearConnector, samePoint, type RouteEdits } from '../connectorRoutes'
import { emptyMoves, stepMoves, type BoxPositions, type MoveHistoryActions, type PlacementHistory } from '../layoutMoveHistory'
import type { Point } from '../sharedViews'
import { Link2, ListChecks, Plus } from 'lucide-react'
import { API_BASE, PALETTE_PREVIEW_HEADER, getLayout, projectionHeaders, putLayout, rememberLayoutArrangement, type NewElement } from '../api'
import { diagramCreation, type DiagramAuthoring } from '../diagramAuthoring'
import type {
  DiagramMode,
  DiagramNote,
  FileResponse,
  LayoutFile,
  SysmlElement,
  SysmlModel,
} from '../types'
import {
  attributesOf,
  byId,
  childrenOf,
  cx,
  diagnosticsFor,
  displayName,
  diagramScopes,
  docFor,
  kindColor,
  portsOf,
} from '../utils'
import type { SysmlNodeData } from './SysmlNode'
import type { SceneNode } from '../diagramScene'
import DiagramCanvas from './DiagramCanvas'
import DiagramToolbar from './DiagramToolbar'
import { DiagramDraftNotice } from './DiagramChangeReview'
import { connectModelPorts, resolveDiagramPortConnection, type AddDiagramConnection } from '../diagramConnections'
import { directRelationshipTargets, type RelationshipDrawing } from '../relationshipAuthoring'
import { type NoteFlowNode } from './NoteNode'
import ToolbarButton from './ToolbarButton'
import { useViewCoverage, ViewCoveragePanel } from './ViewCoverage'
import { coverageGaps, hasCoverageGap } from '../viewCoverage'

type SysmlFlowNode = Node<SysmlNodeData, 'sysml'>
type DiagramFlowNode = SysmlFlowNode | NoteFlowNode



interface Props {
  readOnly?: boolean
  split?: boolean
  navigation?: ReactNode
  historyControls?: ReactNode
  propertiesControl?: ReactNode
  placementHistories?: Record<string, PlacementHistory>
  placementRevision?: number
  onPlacementHistoryChange: (file: string, scope: string, update: (history: PlacementHistory) => PlacementHistory) => void
  onPlacementActions: (actions: MoveHistoryActions | null) => void
  requestedScope?: { element: string }
  scopeStorageKey?: string
  onOpenElementDiagram?: (id: string) => void
  coverageControls?: {
    open: boolean
    highlight: boolean
    version: string
    onOpenChange: (open: boolean) => void
    onHighlight: (highlight: boolean) => void
    onOpenView: (file: string, view: string) => void
  }
  onElementsInView?: (ids: ReadonlySet<string> | undefined) => void
  paletteRevision?: string
  palettePreview?: string
  file: FileResponse
  draft?: FileResponse
  draftActive?: boolean
  selectedId: string | null
  onSelect: (id: string | null) => void
  onAddElement: (parent?: string) => void
  onAddConnection: AddDiagramConnection
  onNotice?: (message: string) => void
  onOpenAddConnection: (parent?: string, sourcePart?: string) => void
  authoring?: DiagramAuthoring
}

interface EdgeData {
  connection?: SysmlElement
  [key: string]: unknown
}

const NODE_W = 224
const NOTE_W = 220
const NOTE_H = 170
const LAYOUT_VERSION = 3
const compactArrangement: LayoutChoice = { pattern: 'flow' }

function isDiagramNode(el: SysmlElement): boolean {
  return !isSavedRelationship(el) && !['port', 'attribute', 'connection', 'flow', 'satisfy', 'dependency', 'message', 'succession', 'first', 'verify', 'constraint', 'entry', 'root'].includes(el.kind)
}

function populatedTopLevelPackage(model: SysmlModel): SysmlElement | undefined {
  const topLevel = childrenOf(model, model.rootId).filter(isDiagramNode)
  const [only] = topLevel
  if (topLevel.length === 1 && only.kind === 'package' && childrenOf(model, only.id).some(isDiagramNode)) {
    return only
  }
}

function estimateHeight(
  el: SysmlElement,
  ports: number,
  attributes: number,
  doc: string,
): number {
  const docLines = doc ? Math.min(3, Math.max(1, Math.ceil(doc.length / 42))) : 0
  const attrRows = Math.min(attributes, 4)
  return (
    58 +
    (el.type ? 22 : 0) +
    (doc ? 18 + docLines * 14 : 0) +
    (attributes > 0 ? 18 + attrRows * 18 + (attributes > 4 ? 14 : 0) : 0) +
    Math.max(ports, 1) * 23 +
    24
  )
}

function computeLayout(
  nodes: Array<{
    id: string
    element: SysmlElement
    ports: SysmlElement[]
    attributes: SysmlElement[]
    doc: string
    height?: number
    width?: number
  }>,
  edges: Edge[],
  mode: DiagramMode,
  arrangement: LayoutChoice,
): Record<string, { x: number; y: number }> {
  const sized = nodes.map(node => ({
    id: node.id,
    width: node.width ?? NODE_W,
    height: node.height ?? estimateHeight(node.element, node.ports.length, node.attributes.length, node.doc),
  }))
  const preferredDirection = mode === 'interconnection' ? 'LR' : 'TB'
  const gap = edges.some(edge => edge.label) ? 54 : 42
  const positions = layoutArrangement(sized, edges, arrangement, { gap, rankGap: gap + 24, preferredDirection })
  return Object.fromEntries(Object.entries(positions).map(([id, position]) => [
    id, { x: position.x + 48, y: position.y + 48 },
  ]))
}

function buildGraph(model: SysmlModel, scope: SysmlElement, mode: DiagramMode) {
  const wrapper = scope.kind === 'root' ? populatedTopLevelPackage(model) : undefined
  const members = childrenOf(model, scope.id)
  const contents = wrapper ? [...members, ...childrenOf(model, wrapper.id)] : members
  const nodeEls = contents.filter(isDiagramNode)
  const edgeEls: SysmlElement[] = []
  const container = wrapper ?? (isDiagramNode(scope) ? scope : undefined)

  if (mode === 'interconnection') {
    edgeEls.push(...contents.filter(element => isDiagramRelationship(model, element) ||
      scope.kind === 'action' && element.kind === 'succession' && !element.implicit && element.spans.bodyOpen < 0 &&
      element.spans.name.end > element.spans.name.start))
    const cases = new Set(nodeEls.filter(element => element.kind === 'verification' || element.kind === 'verification case')
      .map(element => element.id))
    edgeEls.push(...model.elements.filter(element => element.kind === 'verify' && element.sourceId && cases.has(element.sourceId)))
    for (const relationship of edgeEls.filter(edge => ['allocation', 'satisfy', 'verify'].includes(edge.kind))) {
      for (const id of relationshipEnds(relationship)) {
        const endpoint = id && (model.occurrences?.[id] ?? byId(model, id))
        if (endpoint && isDiagramNode(endpoint) && !nodeEls.some(node => node.id === id)) nodeEls.push(endpoint)
      }
    }
  } else if (container && !wrapper) {
    nodeEls.unshift(container)
  }

  const nodeIds = new Set(nodeEls.map((e) => e.id))
  const nodes = nodeEls.map((element) => {
    const ports = portsOf(model, element)
    const attributes = attributesOf(model, element)
    const doc = docFor(model, element)
    return {
      id: element.id,
      element,
      ports,
      attributes,
      doc,
      diagnostics: diagnosticsFor(model, element.id),
    }
  })
  const portsByNode = new Map(nodes.map((n) => [n.id, n.ports]))

  const edges: Array<Edge<EdgeData>> = []

  if (mode === 'interconnection') {
    for (const conn of edgeEls) {
      const [source, target] = relationshipEnds(conn, nodeIds)
      if (!source || !target || !nodeIds.has(source) || !nodeIds.has(target)) continue
      const sourcePort = byId(model, conn.sourcePortId ?? conn.sourceId)
      const targetPort = byId(model, conn.targetPortId ?? conn.targetId)
      const sourceMatch = sourcePort && (!conn.sourceDiagramIds?.length || conn.sourceDiagramIds[0] === source ||
        conn.sourceDiagramPortAlias === source)
        ? portsByNode.get(source)?.find((p) => p.id === sourcePort.id)
        : undefined
      const targetMatch = targetPort && (!conn.targetDiagramIds?.length || conn.targetDiagramIds[0] === target ||
        conn.targetDiagramPortAlias === target)
        ? portsByNode.get(target)?.find((p) => p.id === targetPort.id)
        : undefined
      const name = relationshipName(conn)
      const caption = conn.kind === 'flow' && conn.type
        ? [`«flow»`, name, `of ${conn.type}`].filter(Boolean).join(' ')
        : name
      const label = [caption, !sourceMatch && sourcePort?.kind === 'port' && conn.source,
        !targetMatch && targetPort?.kind === 'port' && conn.target].filter(Boolean).join(' · ')
      edges.push({
        id: conn.id,
        source,
        target,
        sourceHandle: sourceMatch ? `${sourceMatch.id}-out` : `${source}-generic-out`,
        targetHandle: targetMatch ? `${targetMatch.id}-in` : `${target}-generic-in`,
        type: 'relationship',
        label,
        data: { connection: conn, elementId: conn.id, kind: conn.kind },
      })
    }
  } else if (container) {
    for (const child of childrenOf(model, container.id)) {
      if (!nodeIds.has(child.id)) continue
      edges.push({
        id: `contain-${child.id}`,
        source: container.id,
        target: child.id,
        type: 'relationship',
        data: { kind: 'containment' },
      })
    }
  }

  return { nodes, edges }
}

export default function DiagramView({
  split,
  navigation,
  historyControls,
  propertiesControl,
  placementHistories,
  placementRevision,
  onPlacementHistoryChange,
  onPlacementActions,
  requestedScope,
  scopeStorageKey,
  onOpenElementDiagram,
  coverageControls,
  onElementsInView,
  paletteRevision, palettePreview, file,
  selectedId,
  onSelect,
  readOnly: projectReadOnly,
  draft,
  draftActive,
  onAddElement,
  onAddConnection,
  onOpenAddConnection,
  authoring,
  onNotice,
}: Props) {
  const liveModel = draftActive && draft?.diagramNodes ? draft : undefined
  const model = liveModel?.model ?? file.model
  const identities = useMemo(() => liveModel ? draftDiagramIdentities(file, liveModel) : undefined, [file, liveModel])
  const draftId = useCallback((id?: string | null) => id ? identities?.savedToDraft.get(id) ?? id : undefined, [identities])
  const selectedNodeId = draftId(selectedId)
  const readOnly = projectReadOnly || draftActive
  const coverageId = useId()
  const coverageButtonId = `${coverageId}-toggle`
  const focusCoverage = useRef(false)
  const { open: coverageOpen = false, highlight: highlightCoverage = false, version: coverageVersion = '' } = coverageControls ?? {}
  const coverage = useViewCoverage(file.name, `${file.revision}:${coverageVersion}`, coverageOpen)
  const gapKeys = useMemo(() => highlightCoverage && coverage?.report
    ? coverageGaps(coverage.report) : undefined, [coverage, highlightCoverage])
  const [savedGlyphs, setGlyphs] = useState<Record<string, SceneNode>>({})
  const glyphs = liveModel?.diagramNodes ?? savedGlyphs
  const [glyphError, setGlyphError] = useState('')
  const [glyphRevision, setGlyphRevision] = useState<string | SysmlModel>()
  const requestedGlyphRevision = file.projectionRevision ? file.revision + ':' + file.projectionRevision : file.model
  useEffect(() => {
    const stop = new AbortController()
    setGlyphError('')
    const headers = { ...projectionHeaders(file), ...(palettePreview && { [PALETTE_PREVIEW_HEADER]: palettePreview }) }
    const timer = setTimeout(() => {
      fetch(`${API_BASE}/files/${encodeURIComponent(file.name)}/diagram/nodes`, { signal: stop.signal, headers })
        .then(async response => { if (!response.ok) throw new Error((await response.json()).error || 'Could not draw model elements'); return response.json() })
        .then(value => { if (!stop.signal.aborted) { setGlyphs(value); setGlyphRevision(requestedGlyphRevision) } })
        .catch(error => { if (!stop.signal.aborted) { setGlyphError(error.message); setGlyphRevision(requestedGlyphRevision) } })
    }, palettePreview ? 100 : 0)
    return () => { clearTimeout(timer); stop.abort() }
  }, [file.name, requestedGlyphRevision, paletteRevision, palettePreview])
  const [projection, setProjection] = useState<{ scope: string; mode: DiagramMode }>()
  const [arrangementDraft, setArrangementDraft] = useState<{ scope: string; choice: LayoutChoice }>()
  const [selectedScope, setSelectedScope] = useState<string>()
  const rememberedScope = useMemo(() => {
    try { return scopeStorageKey ? localStorage.getItem(scopeStorageKey) : null }
    catch { return null }
  }, [scopeStorageKey])
  const savedPreferredScope = useMemo(() => populatedTopLevelPackage(file.model)?.id ?? file.model.rootId, [file.model])
  const draftPreferredScope = draftId(savedPreferredScope)
  const preferredScope = draftPreferredScope && byId(model, draftPreferredScope) ? draftPreferredScope : model.rootId
  const requestedDraftScope = draftId(requestedScope?.element)
  const rememberedDraftScope = draftId(rememberedScope)
  const scopes = useMemo(() => {
    const choices = diagramScopes(model)
    const root = byId(model, model.rootId)
    if (root) choices.unshift(root)
    const preferred = byId(model, preferredScope)
    if (preferred && !choices.some(item => item.id === preferred.id)) choices.push(preferred)
    for (const id of [requestedDraftScope, rememberedDraftScope]) {
      const element = byId(model, id)
      if (element && (element.kind === 'part' || element.kind === 'package') &&
        !choices.some(item => item.id === element.id)) choices.push(element)
    }
    return choices
  }, [model, preferredScope, rememberedDraftScope, requestedDraftScope])
  const scopeId = [draftId(selectedScope), requestedDraftScope, rememberedDraftScope].find(
    id => scopes.some(item => item.id === id),
  ) ?? preferredScope
  const scope = useMemo(() => byId(model, scopeId), [model, scopeId])
  const layoutScope = identities?.draftToSaved.get(scopeId) ?? scopeId
  const projectionKey = scopeStorageKey && `${scopeStorageKey}:projection:${layoutScope}`
  const rememberedProjection = useMemo(() => {
    try {
      const saved = projectionKey && localStorage.getItem(projectionKey)
      return saved === 'interconnection' || saved === 'containment' ? saved : undefined
    } catch { return undefined }
  }, [projectionKey])
  const defaultProjection = useMemo(() => {
    const savedScope = byId(file.model, layoutScope)
    const projectedScope = savedScope ?? byId(model, scopeId)
    if (!projectedScope) return 'containment'
    const projectedModel = savedScope ? file.model : model
    const children = childrenOf(projectedModel, projectedScope.id)
    return children.some(item => isDiagramRelationship(projectedModel, item) ||
      (projectedScope.kind === 'package' && isDiagramNode(item))) ? 'interconnection' : 'containment'
  }, [file.model, layoutScope, model, scopeId])
  const mode = projection?.scope === layoutScope ? projection.mode : rememberedProjection ?? defaultProjection
  const setMode = (mode: DiagramMode) => setProjection({ scope: layoutScope, mode })
  useEffect(() => {
    if (draftActive || !scopeStorageKey || !scopeId || (scopeId !== selectedScope && scopeId !== requestedScope?.element)) return
    try { localStorage.setItem(scopeStorageKey, scopeId) }
    catch { /* Browsing remains available when storage is blocked. */ }
  }, [draftActive, scopeStorageKey, scopeId, selectedScope, requestedScope])
  useEffect(() => {
    if (draftActive || !projectionKey || projection?.scope !== scopeId) return
    try { localStorage.setItem(projectionKey, projection.mode) }
    catch { /* Projection still works when storage is blocked. */ }
  }, [draftActive, projectionKey, scopeId, projection])
  const [layout, setLayout] = useState<LayoutFile>({})
  const [layoutLoaded, setLayoutLoaded] = useState(false)
  const [fitRevision, setFitRevision] = useState(0)
  const skipAuthorFit = useRef<string>(undefined)
  const [routeOverride, setRouteOverride] = useState<{ key: string; routes?: RouteEdits }>()
  const scopeKey = JSON.stringify([file.name, layoutScope, mode])
  const placement = placementHistories?.[scopeKey]
  const choices = layout.arrangements
  const appliedArrangement = choices && Object.hasOwn(choices, layoutScope) ? choices[layoutScope] : compactArrangement
  const arrangement = arrangementDraft?.scope === layoutScope ? arrangementDraft.choice : appliedArrangement
  useEffect(() => {
    if (draftActive) return
    setArrangementDraft(current => current?.scope === scopeId ? current : undefined)
  }, [draftActive, scopeId])
  useEffect(() => {
    if (draftActive) return
    setRouteOverride(current => current?.key === scopeKey ? current : undefined)
  }, [draftActive, scopeKey])
  useEffect(() => {
    if (layoutScope && layoutLoaded && glyphRevision === requestedGlyphRevision) {
      if (skipAuthorFit.current === file.revision) skipAuthorFit.current = undefined
      else setFitRevision(revision => revision + 1)
    }
  }, [scopeKey, layoutScope, layoutLoaded, glyphRevision, requestedGlyphRevision])
  const [nodes, setNodes, onNodesChange] = useNodesState<DiagramFlowNode>([])
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([])

  useEffect(() => {
    let cancelled = false
    setLayoutLoaded(false)
    setRouteOverride(undefined)
    getLayout(file.name)
      .then((l) => {
        if (!cancelled) {
          setLayout(l ?? {})
          setLayoutLoaded(true)
        }
      })
      .catch(() => {
        if (!cancelled) {
          setLayout({})
          setLayoutLoaded(true)
        }
      })
    return () => {
      cancelled = true
    }
  }, [file.name, placementRevision])

  const graph = useMemo(() => {
    if (!scope) return { nodes: [], edges: [] }
    const result = buildGraph(model, scope, mode)
    return {...result,nodes:result.nodes.map(node => ({...node,height:glyphs[node.id]?.height,width:glyphs[node.id]?.width}))}
  }, [model, scope, mode, glyphs])

  const persistNotes = useCallback(
    (notes: Record<string, DiagramNote>) => {
      const next: LayoutFile = { ...layout, notes }
      setLayout(next)
      putLayout(file.name, next).catch(() => {
        /* non-fatal: layout is a convenience */
      })
    },
    [file.name, layout],
  )

  const findNotePosition = useCallback(
    (targetId: string, allNodes: DiagramFlowNode[], notes: Record<string, DiagramNote>) => {
      const target = allNodes.find((n) => n.id === targetId)
      if (!target) return { x: 80, y: 80 }
      const nodeRects = allNodes
        .filter((n) => n.type === 'sysml')
        .map((n) => ({
          x: n.position.x,
          y: n.position.y,
          w: NODE_W,
          h: n.measured?.height ?? 220,
        }))
      const noteRects = Object.values(notes).map((n) => ({ x: n.x, y: n.y, w: NOTE_W, h: NOTE_H }))
      const overlaps = (a: { x: number; y: number; w: number; h: number }, b: { x: number; y: number; w: number; h: number }) =>
        a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y
      const candidates = [
        { x: target.position.x + NODE_W + 28, y: target.position.y },
        { x: target.position.x, y: target.position.y - NOTE_H - 28 },
        {
          x: target.position.x,
          y: target.position.y + (target.measured?.height ?? 220) + 28,
        },
        { x: target.position.x - NOTE_W - 28, y: target.position.y },
      ]
      for (const c of candidates) {
        const rect = { ...c, w: NOTE_W, h: NOTE_H }
        if (!nodeRects.some((r) => overlaps(rect, r)) && !noteRects.some((r) => overlaps(rect, r))) {
          return c
        }
      }
      return candidates[0]
    },
    [],
  )

  const onNoteChange = useCallback(
    (id: string, text: string) => {
      if (readOnly) return
      const note = layout.notes?.[id]
      if (!note) return
      persistNotes({ ...(layout.notes ?? {}), [id]: { ...note, text } })
    },
    [layout.notes, persistNotes, readOnly],
  )

  const onNoteDelete = useCallback(
    (id: string) => {
      if (readOnly) return
      const nextNotes = { ...(layout.notes ?? {}) }
      delete nextNotes[id]
      persistNotes(nextNotes)
    },
    [layout.notes, persistNotes, readOnly],
  )

  const scopeNoteTarget = mode === 'containment' && scope?.kind === 'root' ? scope.id : undefined
  const addNote = useCallback(() => {
    if (!scope) return
    const targetId =
      selectedId && graph.nodes.some((n) => n.id === selectedId)
        ? selectedId
        : scopeNoteTarget ?? graph.nodes[0]?.id ?? scope.id
    const existingNotes = layout.notes ?? {}
    const anchorId = targetId === scopeNoteTarget ? graph.nodes[0]?.id ?? targetId : targetId
    const position = findNotePosition(anchorId, nodes, existingNotes)
    const note: DiagramNote = {
      id: `note_${Date.now()}_${Math.random().toString(36).slice(2, 6)}`,
      targetId,
      text: 'Note',
      x: Math.round(position.x),
      y: Math.round(position.y),
    }
    persistNotes({ ...existingNotes, [note.id]: note })
  }, [
    scope,
    scopeNoteTarget,
    selectedId,
    graph.nodes,
    nodes,
    layout.notes,
    persistNotes,
    findNotePosition,
  ])

  const highlightedId = useMemo(
    () => visibleOwner(model, selectedNodeId, new Set(graph.nodes.map(node => node.id))),
    [model, selectedNodeId, graph.nodes],
  )

  const saved = layout.version === LAYOUT_VERSION && scope ? layout.scopes?.[layoutScope]?.[mode] : undefined
  const automaticPositions = useMemo(() => computeLayout(graph.nodes, graph.edges, mode, appliedArrangement),
    [graph, mode, appliedArrangement])
  const positions = useMemo(() => {
    if (!placement?.positions) return automaticPositions
    if (!identities) return { ...automaticPositions, ...placement.positions }
    const positioned = { ...automaticPositions }
    for (const node of graph.nodes) {
      const previous = placement.positions[identities.draftToSaved.get(node.id) ?? node.id]
      if (previous) positioned[node.id] = previous
    }
    return positioned
  }, [automaticPositions, graph.nodes, identities, placement?.positions])
  const layoutRoutes = routeOverride?.key === scopeKey ? routeOverride.routes : undefined
  const savedRoutes = layout.version === LAYOUT_VERSION && scope ? layout.routes?.[layoutScope]?.[mode] : undefined
  const layoutLabels = scope ? layout.connectorLabels?.[layoutScope]?.[mode] : undefined
  const { manualRoutes, connectorLabels } = useMemo(() => {
    if (!identities || (!layoutRoutes && !layoutLabels)) return { manualRoutes: layoutRoutes, connectorLabels: layoutLabels }
    const savedScope = byId(file.model, layoutScope)
    const previousEdges = savedScope ? new Map(buildGraph(file.model, savedScope, mode).edges.map(edge => [edge.id, edge])) : undefined
    const manualRoutes: RouteEdits = {}, connectorLabels: NonNullable<typeof layoutLabels> = {}
    for (const edge of graph.edges) {
      const previousTarget = edge.data?.kind === 'containment' && identities.draftToSaved.get(edge.target)
      const previousId = previousTarget ? `contain-${previousTarget}` : identities.draftToSaved.get(edge.id) ?? edge.id
      const previous = previousEdges?.get(previousId)
      if (!previous || !sameDraftAttachments(previous, edge, identities.savedToDraft)) continue
      if (layoutRoutes?.[previousId]) manualRoutes[edge.id] = layoutRoutes[previousId]
      if (layoutLabels?.[previousId]) connectorLabels[edge.id] = layoutLabels[previousId]
    }
    return { manualRoutes, connectorLabels }
  }, [file.model, graph.edges, identities, layoutLabels, layoutRoutes, layoutScope, mode])
  const visibleNotes = useMemo(() => {
    const ids = new Set(graph.nodes.map(node => node.id))
    return Object.values(layout.notes ?? {}).map(note => {
      const targetId = draftId(note.targetId)
      return targetId && targetId !== note.targetId ? { ...note, targetId } : note
    }).filter(note => note.targetId === scopeNoteTarget || ids.has(note.targetId))
  }, [draftId, graph.nodes, layout.notes, scopeNoteTarget])

  const routeBoxes = useMemo(() => {
    const boxes = graph.nodes.flatMap(node => {
      const glyph = glyphs[node.id], position = positions[node.id]
      return glyph && position ? [[node.id, { ...position, width: glyph.width, height: glyph.height, glyph }]] as const : []
    })
    return new Map(boxes)
  }, [graph.nodes, glyphs, positions])
  const annotations = useMemo(() => visibleNotes.map(note => ({ x: note.x, y: note.y, width: NOTE_W, height: NOTE_H })), [visibleNotes])
  const routedEdges = useMemo(() => routeModelEdges(graph.edges, routeBoxes, annotations, manualRoutes, connectorLabels),
    [graph.edges, routeBoxes, annotations, manualRoutes, connectorLabels])

  // Rebuild React Flow nodes whenever the graph or saved layout changes.
  useEffect(() => {
    if (!scope) {
      setNodes([])
      setEdges([])
      return
    }
    const genericSources = new Set<string>()
    const genericTargets = new Set<string>()
    for (const e of graph.edges) {
      if (String(e.sourceHandle ?? '').endsWith('-generic-out')) genericSources.add(e.source)
      if (String(e.targetHandle ?? '').endsWith('-generic-in')) genericTargets.add(e.target)
    }

    for (const note of visibleNotes) genericTargets.add(note.targetId)

    const rfNodes: SysmlFlowNode[] = graph.nodes.map((n) => ({
      id: n.id,
      type: 'sysml',
      position: positions[n.id] ?? { x: 0, y: 0 },
      data: {
        glyph: glyphs[n.id],
        element: n.element,
        ports: n.ports,
        attributes: n.attributes,
        doc: n.doc,
        diagnostics: n.diagnostics,
        selected: n.id === highlightedId,
        genericSource: genericSources.has(n.id),
        genericTarget: genericTargets.has(n.id),
      },
    }))

    const noteNodes: NoteFlowNode[] = visibleNotes.map((note) => ({
      id: note.id,
      type: 'note',
      position: { x: note.x, y: note.y },
      zIndex: 10,
      data: {
        note,
        targetName: note.targetId === scopeNoteTarget ? 'Entire model' : displayName(byId(model, note.targetId)),
        readOnly,
        onChange: onNoteChange,
        onDelete: onNoteDelete,
      },
    }))

    const noteEdges: Edge[] = visibleNotes.filter(note => note.targetId !== scopeNoteTarget).map((note) => ({
      id: `note-edge-${note.id}`,
      source: note.id,
      target: note.targetId,
      sourceHandle: `${note.id}-out`,
      targetHandle: `${note.targetId}-generic-in`,
      type: 'straight',
      style: {
        stroke: 'var(--warning)',
        strokeDasharray: '5 4',
        strokeWidth: 1.2,
        opacity: 0.8,
      },
      data: { note },
    }))

    setNodes([...rfNodes, ...noteNodes])
    setEdges([...routedEdges.map(edge => ({ ...edge, selected: edge.id === selectedNodeId })), ...noteEdges])
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [graph, visibleNotes, positions, routedEdges, scope?.id, scopeNoteTarget, selectedNodeId, highlightedId, onNoteChange, onNoteDelete, model, glyphs, readOnly])

  // Keep selection styling in sync without resetting positions.
  useEffect(() => {
    setNodes((current) =>
      current.map((n) => {
        if (n.type === 'note') return n
        return n.data.selected === (n.id === highlightedId)
          ? n
          : { ...n, data: { ...n.data, selected: n.id === highlightedId } }
      }),
    )
  }, [highlightedId, setNodes])

  const persistLayout = useCallback(
    (positions: BoxPositions, targetScope = scope?.id, routes?: RouteEdits) => {
      if (readOnly || !targetScope) return
      const baseScopes = layout.version === LAYOUT_VERSION ? layout.scopes ?? {} : {}
      const next: LayoutFile = {
        ...layout,
        version: LAYOUT_VERSION,
        ...(routes && { routes: { ...layout.routes,
          [targetScope]: { ...layout.routes?.[targetScope], [mode]: routes },
        } }),
        scopes: {
          ...baseScopes,
          [targetScope]: {
            ...(baseScopes[targetScope] ?? {}),
            [mode]: positions,
          },
        },
      }
      setLayout(next)
      putLayout(file.name, next).catch(() => onNotice?.('Could not save diagram placement.'))
    },
    [file.name, layout, mode, scope, onNotice, readOnly],
  )

  const recordPlacement = (changes: BoxPositions) => {
    const before: BoxPositions = {}
    const after: BoxPositions = {}
    for (const [id, point] of Object.entries(changes)) {
      const previous = positions[id]
      if (!previous || (previous.x === point.x && previous.y === point.y)) continue
      const next = { x: Math.round(point.x), y: Math.round(point.y) }
      if (previous.x === next.x && previous.y === next.y) continue
      before[id] = previous
      after[id] = next
    }
    if (!Object.keys(after).length) return
    const placed = { ...positions, ...after }
    const move = { before, after, order: performance.now() }
    onPlacementHistoryChange(file.name, scopeKey, current => ({
      ...stepMoves(current, move, 'record'), positions: placed,
    }))
    persistLayout(placed)
  }

  const undoPlacement = placement?.undo.at(-1)
  const redoPlacement = placement?.redo.at(-1)
  const replayPlacement = useCallback((step: 'undo' | 'redo') => {
    const move = step === 'undo' ? undoPlacement : redoPlacement
    if (readOnly || !layoutLoaded || !move) return
    const changes = step === 'undo' ? move.before : move.after
    const placed = { ...positions }
    for (const [id, point] of Object.entries(changes)) {
      if (Object.hasOwn(placed, id)) placed[id] = point
    }
    onPlacementHistoryChange(file.name, scopeKey, current => ({
      ...stepMoves(current, move, step), positions: placed,
    }))
    persistLayout(placed)
  }, [readOnly, layoutLoaded, undoPlacement, redoPlacement, positions, onPlacementHistoryChange, file.name, scopeKey, persistLayout])
  useEffect(() => {
    if (readOnly) {
      onPlacementActions(null)
      return
    }
    onPlacementActions({
      undoMove: layoutLoaded && undoPlacement ? () => replayPlacement('undo') : undefined,
      redoMove: layoutLoaded && redoPlacement ? () => replayPlacement('redo') : undefined,
      undoOrder: undoPlacement?.order,
      redoOrder: redoPlacement?.order,
    })
    return () => onPlacementActions(null)
  }, [readOnly, layoutLoaded, onPlacementActions, replayPlacement, undoPlacement, redoPlacement])

  const onNodeDragStop = (_event: unknown, node: DiagramFlowNode, dragged: DiagramFlowNode[]) => {
    if (node.type === 'note') {
      const note = layout.notes?.[node.id]
      if (!note) return
      persistNotes({
        ...(layout.notes ?? {}),
        [node.id]: {
          ...note,
          x: Math.round(node.position.x),
          y: Math.round(node.position.y),
        },
      })
      return
    }
    const moved = [...dragged, node].filter(item => item.type === 'sysml')
    recordPlacement(Object.fromEntries(moved.map(item => [item.id, item.position])))
  }

  const rerouteConnector = (id: string, points: Point[]) => {
    const edge = routedEdges.find(item => item.id === id)
    const before = edge?.data?.points as Point[] | undefined
    const movable = edge?.data?.movableAttachments as { source: boolean; target: boolean } | undefined
    const from = edge && routeBoxes.get(edge.source), to = edge && routeBoxes.get(edge.target)
    if (!before || !from || !to || !clearConnector(points, [...routeBoxes.values(), ...annotations]) ||
        (movable?.source ? !attachmentSide(points[0], from) : !samePoint(points[0], before[0])) ||
        (movable?.target ? !attachmentSide(points.at(-1)!, to) : !samePoint(points.at(-1), before.at(-1)))) {
      onNotice?.('The connector must stay clear of diagram boxes.')
      return
    }
    const routes = { ...manualRoutes, [id]: points }
    setRouteOverride({ key: scopeKey, routes })
    persistLayout(positions, scope?.id, routes)
  }

  const moveConnectorLabel = (id: string, position: Point | null) => {
    if (!scope) return
    const labels = { ...connectorLabels }
    if (position) {
      const points = routedEdges.find(edge => edge.id === id)?.data?.points as Point[] | undefined
      if (!points?.length) return
      const [x, y] = routeMidpoint(points)
      labels[id] = { offset: [position[0] - x, position[1] - y] }
    } else {
      if (!labels[id]) return
      delete labels[id]
    }
    const next = { ...layout, connectorLabels: { ...layout.connectorLabels,
      [scope.id]: { ...layout.connectorLabels?.[scope.id], [mode]: labels },
    } }
    setLayout(next)
    putLayout(file.name, next).catch(() => onNotice?.('Could not save the connector label position.'))
  }

  const autoLayout = () => {
    if (!scope || !layoutLoaded) return
    const target = scope.id
    setLayout(current => ({ ...current, arrangements: { ...current.arrangements, [target]: arrangement } }))
    setArrangementDraft(undefined)
    onPlacementHistoryChange(file.name, scopeKey, current => ({ ...current, positions: undefined }))
    setRouteOverride(undefined)
    setFitRevision(revision => revision + 1)
    rememberLayoutArrangement(file.name, target, arrangement).catch(() => {
      onNotice?.('Could not remember the arrangement. Select Auto layout to retry.')
    })
  }

  const placeElement = (id: string, point: DropPosition) => {
    if (!layoutLoaded) return
    const element = byId(model, id)
    if (!element || !canPlaceElement(element)) return
    const displayed = graph.nodes.some(node => node.id === id)
    const owner = displayed ? scope : scopes.find(candidate => candidate.id === element.parentId)
    if (!owner) {
      onNotice?.('Open a saved view to place this element alongside a different model scope.')
      return
    }
    if (displayed) {
      recordPlacement({ [id]: point })
    } else {
      const placed = { ...layout.scopes?.[owner.id]?.[mode], [id]: { x: Math.round(point.x), y: Math.round(point.y) } }
      onPlacementHistoryChange(file.name, JSON.stringify([file.name, owner.id, mode]), current => ({ ...current, positions: placed }))
      persistLayout(placed, owner.id)
    }
    if (owner.id !== scope?.id) {
      setSelectedScope(owner.id)
      setProjection({ scope: owner.id, mode })
    }
    onSelect(id)
  }

  const handleConnect = async (params: Connection) => {
    const created = await connectModelPorts(model, params, onAddConnection)
    if (created && mode !== 'interconnection') {
      setMode('interconnection')
      setFitRevision(revision => revision + 1)
    }
  }

  const create = (declaration: NewElement, point?: DropPosition) => {
    void authoring?.create?.(declaration, ({ file: result, element }) => {
      if (!isDiagramNode(element)) return undefined
      if (point && declaration.parent === scopeId) {
        const placed = { ...positions, [element.id]: { x: Math.round(point.x), y: Math.round(point.y) } }
        skipAuthorFit.current = result.revision
        onPlacementHistoryChange(file.name, scopeKey, current => ({ ...current, positions: placed, redo: [] }))
        persistLayout(placed)
      } else if (declaration.parent !== scopeId) {
        setSelectedScope(declaration.parent)
        setProjection({ scope: declaration.parent, mode })
      }
      return undefined
    })
  }
  const creation = diagramCreation({ file: liveModel ?? file, owner: scope, actions: readOnly ? undefined : authoring,
    openConnection: readOnly ? undefined : onOpenAddConnection,
    create: !readOnly && layoutLoaded && authoring?.create ? create : undefined })
  const relationshipDrawing: RelationshipDrawing | undefined = !readOnly && layoutLoaded && authoring?.drawRelationship ? {
    key: JSON.stringify([file.name, file.revision, scopeId, mode]), file: file.name,
    options: origin => directRelationshipTargets(file, scope, origin),
    create: change => {
      authoring.drawRelationship?.(change)
      if (mode !== 'interconnection') {
        setMode('interconnection')
        setFitRevision(revision => revision + 1)
      }
    },
  } : undefined
  const selectedNode = graph.nodes.some(node => node.id === selectedNodeId) ? byId(model, selectedNodeId) : undefined
  const coveredNodes = useMemo(() => gapKeys?.size ? nodes.map(node =>
    node.type === 'sysml' && hasCoverageGap(gapKeys, node.data.element)
      ? { ...node, className: cx(node.className, 'diagram-coverage-gap') } : node,
  ) : nodes, [nodes, gapKeys])
  const coveredEdges = useMemo(() => gapKeys?.size ? edges.map(edge => {
    const connection = (edge.data as EdgeData | undefined)?.connection
    return connection && hasCoverageGap(gapKeys, connection)
      ? { ...edge, className: cx(edge.className, 'diagram-coverage-gap') } : edge
  }) : edges, [edges, gapKeys])
  const coverageToggle = coverageControls && <ToolbarButton icon={ListChecks} label="View coverage" id={coverageButtonId}
    aria-pressed={coverageOpen} aria-controls={coverageOpen ? coverageId : undefined} onClick={() => {
      focusCoverage.current = !coverageOpen
      coverageControls.onOpenChange(!coverageOpen)
    }} />
  const coveragePanel = coverageOpen && coverageControls && <ViewCoveragePanel id={coverageId} snapshot={coverage}
    highlight={highlightCoverage} focusOnOpen={focusCoverage.current}
    onHighlight={coverageControls.onHighlight} onOpen={coverageControls.onOpenView}
    onClose={() => {
      coverageControls.onOpenChange(false)
      document.getElementById(coverageButtonId)?.focus()
    }} />

  if (!scope) {
    return (
      <>
        <DiagramToolbar navigation={navigation} historyControls={historyControls} propertiesControl={propertiesControl}
          contentControl={coverageToggle} />
        <div className="diagram-wrap">
          <DiagramDraftNotice />
          <div className="empty-state">
            <div className="icon-wrap">
              <Link2 size={22} />
            </div>
            <h2>Nothing to draw yet</h2>
            <p>Add a package or part with children to create a diagram scope.</p>
            {!readOnly && <button className="btn btn-primary" onClick={() => onAddElement()}>
              <Plus size={13} /> Add element
            </button>}
          </div>
          {coveragePanel}
        </div>
      </>
    )
  }

  return (
    <>
      <DiagramToolbar navigation={navigation} historyControls={historyControls} propertiesControl={propertiesControl}
        contentControl={coverageToggle}
        modelCommands={readOnly ? undefined : creation.commands(selectedNode)} canDragPart={!!creation.addPart}
        onAutoLayout={readOnly ? undefined : autoLayout}
        arrangement={readOnly ? undefined : { choice: arrangement, onChange: choice => setArrangementDraft({ scope: scopeId, choice }) }}
        autoLayoutDisabled={!layoutLoaded} scopeControls={<>
        <select className="select input-sm diagram-scope" aria-label="Model scope" value={scopeId} title={scope.qname}
          data-practice-target="lesson-model-scope"
          onChange={e => setSelectedScope(identities?.draftToSaved.get(e.target.value) ?? e.target.value)}>
          {scopes.map(item => <option key={item.id} value={item.id}>{item.kind === 'root' ? 'Entire model' : item.qname}</option>)}
        </select>
        <select className="select input-sm diagram-projection" aria-label="Diagram projection" value={mode}
          onChange={e => setMode(e.target.value as DiagramMode)}>
          <option value="interconnection">Interconnection</option>
          <option value="containment">Containment</option>
        </select>
      </>}>
          {!readOnly && <><button onClick={addNote} disabled={graph.nodes.length === 0}>Add note</button>
          {saved && <button onClick={() => {
            onPlacementHistoryChange(file.name, scopeKey, current => ({ ...current, positions: saved }))
            setRouteOverride({ key: scopeKey, routes: savedRoutes })
            setFitRevision(revision => revision + 1)
          }}>{savedRoutes && Object.keys(savedRoutes).length ? 'Restore saved positions and routes' : 'Restore saved positions'}</button>}</>}
      </DiagramToolbar>

      {!liveModel && glyphError && <p role="alert">{glyphError}</p>}
      {layoutLoaded && (liveModel || glyphRevision === requestedGlyphRevision) && routedEdges.some(edge => edge.data?.unrouted) && <p className="shared-render-status" role="status">
        No clear route was found for some connectors. Try moving the boxes apart.
      </p>}
      <div className="diagram-wrap">
            <DiagramCanvas onConnectorRouteChange={readOnly ? undefined : rerouteConnector} onConnectorLabelChange={readOnly ? undefined : moveConnectorLabel}
              onElementsInView={onElementsInView}
              elementDrop={readOnly ? undefined : { file: file.name, place: placeElement }} split={split}
              creation={creation} relationshipDrawing={relationshipDrawing} nativeElement={id => byId(model, id)}
              emptyMessage={!graph.nodes.length ? 'This scope has no drawable elements.' : undefined}
              frameTitle={scope.kind === 'root' ? 'Entire model' : displayName(scope)} fitRevision={fitRevision} includeRoutes
              nodes={coveredNodes}
              nodesDraggable={!readOnly && layoutLoaded && !authoring?.movingPart} nodesConnectable={!readOnly}
              edges={coveredEdges}
              onNodesChange={onNodesChange}
              onEdgesChange={onEdgesChange}
              onClearSelection={() => onSelect(null)}
              onNodeClick={(_, node) => onSelect(node.type === 'sysml' && !model.occurrences?.[node.id] ? node.id : null)}
              onNodeDoubleClick={(event, node) => {
                if (node.type !== 'sysml' || (event.target as Element).closest('button, .react-flow__handle')) return
                onOpenElementDiagram?.(model.occurrences?.[node.id]?.declarationId ?? node.id)
              }}
              onEdgeClick={(_, edge) => {
                const data = edge.data as EdgeData | undefined
                onSelect(data?.connection?.id ?? null)
              }}
              onNodeDragStop={readOnly ? undefined : onNodeDragStop}
              isValidConnection={params => !readOnly && !!resolveDiagramPortConnection(model, params)}
              onConnect={handleConnect}
            />
        {coveragePanel}
      </div>
    </>
  )
}

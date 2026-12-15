import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode, type SetStateAction } from 'react'
import { createPortal } from 'react-dom'
import { Boxes } from 'lucide-react'
import { addViewConnection, addViewElement, addViewMember, isDiagramRelationship, relationshipEnds, viewKeyFor, viewReference, type ViewMember } from '../viewSelection'
import { canPlaceElement, type DropPosition } from '../elementDrag'
import { API_BASE, PALETTE_PREVIEW_HEADER, projectionHeaders, type NewElement } from '../api'
import { compareDiagramChanges } from '../diagramChanges'
import { practiceLesson, selectedPracticeLesson } from '../blankProjectLesson'
import type { FileResponse, SysmlElement } from '../types'
import { ACTION_FLOW_PROJECTION, ACTION_FLOW_VIEW, actionFlowScopes } from '../actionFlow'
import { diagramCreation, type DiagramAuthoring, type DiagramCreation, type MenuItem, type PlaceRelationship } from '../diagramAuthoring'
import { includeViewRelationship, nodeRemovalReason, omitViewRelationship, removeViewElement } from '../viewContent'
import { byId } from '../utils'
import { boxKey, boxesOf, canvasBounds, descendants, interiorLocked, lockedParent, relationshipLayoutTarget } from '../sharedViews'
import type { Point, SharedView, ViewConfig } from '../sharedViews'
import { canEditSavedConnector, editSavedConnector, moveSavedLabel, resetSavedConnectorRoute } from '../savedDiagramRouting'
import { followRoute } from '../relationshipLabels'
import { autoLayout, moveBox, resetLayoutLock, resetPartLayout, resizeBox, resizeLimits } from '../sharedLayout'
import { fitCanvas, resizeCanvas } from '../savedCanvasGeometry'
import DiagramCanvas from './DiagramCanvas'
import type { NodeSize } from './DiagramNodeResize'
import type { DiagramScene } from '../diagramScene'
import { previewScene, relativePosition, sceneNodeId, themedDiagramSVG } from '../diagramScene'
import { useSavedDiagram } from '../useSavedDiagram'
import { connectModelPorts, resolveDiagramPortConnection, type AddDiagramConnection } from '../diagramConnections'
import { directRelationshipTargets, type RelationshipDrawing } from '../relationshipAuthoring'
import SharedSettings from './SharedSettings'
import DiagramToolbar from './DiagramToolbar'
import type { Connection, Node } from '@xyflow/react'
import RevertButton from './RevertButton'
import SaveButton from './SaveButton'
import ViewElementPicker from './ViewElementPicker'
import ViewRelationshipPicker from './ViewRelationshipPicker'
import ActionMenu from './ActionMenu'
import { useModelViews, type ModelViews } from '../modelViews'
import { discardLayouts, type LayoutDraft } from '../diagramTabs'

import { emptyMoves, sameLayout, stepMoves, type HistoryStep, type LayoutMove, type MoveHistoryActions, type ViewHistories } from '../layoutMoveHistory'

export interface CustomViewActions extends MoveHistoryActions {
 addElement?: (id: string) => void
}

function replaceView(config: ViewConfig, view: SharedView): ViewConfig {
 return { ...config, version: 2, views: config.views.some(item => item.id === view.id)
  ? config.views.map(item => item.id === view.id ? view : item)
  : [...config.views, view] }
}

function renamedDraftView(view: SharedView, saved: FileResponse, draft: FileResponse): SharedView {
 const changes = compareDiagramChanges(saved, draft).filter(change => change.previousId && change.previousId !== change.id)
 if (!changes.length) return view
 const savedElements = saved.model.elements
 const aliases = new Map<string, string>()
 for (const change of changes) {
  const before = byId(saved.model, change.previousId), after = byId(draft.model, change.id)
  if (!before || !after) continue
  for (const element of savedElements) {
   if (element.id !== before.id && !element.id.startsWith(`${before.id}::`)) continue
   const renamed = byId(draft.model, after.id + element.id.slice(before.id.length))
   if (!renamed) continue
   aliases.set(element.qname, renamed.qname)
   aliases.set(`file:${encodeURIComponent(element.file || saved.name)}#${element.qname}`,
    `file:${encodeURIComponent(renamed.file || draft.name)}#${renamed.qname}`)
   if (element.shortName && viewReference(saved.model, element) === element.shortName) {
    aliases.set(element.shortName, viewReference(draft.model, renamed))
   }
  }
 }
 const key = (value: string) => aliases.get(value) ?? value
 const parent = (value?: string) => value && key(value)
 const edge = (item: SharedView['edges'][number]) => ({ ...item, element: key(item.element), from: key(item.from), to: key(item.to) })
 return { ...view, subject: key(view.subject),
  nodes: view.nodes.map(item => ({ ...item, element: key(item.element), parent: parent(item.parent) })),
  boundaries: view.boundaries?.map(item => ({ ...item, parent: parent(item.parent) })),
  edges: view.edges.map(edge), omittedEdges: view.omittedEdges?.map(edge) }
}

type DraftViewScene = { key: string; file: FileResponse; view: SharedView; scene: DiagramScene }

interface Props { readOnly?: boolean; split?: boolean; historyControls?: ReactNode; propertiesControl?: ReactNode; initial?: ModelViews; selected?: string; onSelected?: (view: string | null, title?: string, replace?: boolean) => void; onSaved?: (catalog: ModelViews) => void; navigation?: (views?: SharedView[]) => ReactNode; paletteRevision?: string; palettePreview?: string; selectedId?: string | null; onOpenAddConnection?: (parent?: string, sourcePart?: string) => void; onAddConnection?: AddDiagramConnection; authoring?: DiagramAuthoring; file: FileResponse; onDirtyChange?: (value: boolean) => void; settingsHost?: HTMLElement | null; layoutSettingsVisible?: boolean; onOpenSettings?: () => void; onActions?: (actions: CustomViewActions | null) => void; onSelectElement?: (id: string | null) => void; onOpenElementDiagram?: (id: string) => void; onShowInSource?: (element: SysmlElement) => void; onElementsInView?: (ids: ReadonlySet<string> | undefined) => void; layoutDraft?: LayoutDraft; moveHistory?: ViewHistories; onMoveHistoryChange?: (update: (history: ViewHistories) => ViewHistories) => void; onLayoutChange?: (update: (config: ViewConfig) => ViewConfig) => void; onLayoutSaving?: (busy: boolean) => void
 draft?: FileResponse; draftActive?: boolean; onDraftRenderStatus?: (draft: FileResponse, state: 'checking' | 'ready' | 'unavailable') => void }
export default function CustomViews({ readOnly: projectReadOnly, split, historyControls, propertiesControl, initial, selected: controlled, onSelected, onSaved, navigation, paletteRevision, palettePreview, selectedId, file, draft, draftActive, onDraftRenderStatus, onDirtyChange, settingsHost, layoutSettingsVisible, onOpenSettings, onActions, onSelectElement, onOpenAddConnection, onAddConnection, authoring, onOpenElementDiagram, onShowInSource, onElementsInView, layoutDraft, moveHistory: sharedHistory, onMoveHistoryChange, onLayoutChange, onLayoutSaving }: Props) {
 const [localConfig, setLocalConfig] = useState<ViewConfig | null>(initial?.config ?? null)
 const [localSaved, setLocalSaved] = useState<ViewConfig | null>(initial?.config ?? null)
 const [localEtag, setLocalEtag] = useState(initial?.etag ?? '')
 const automatic = controlled === ACTION_FLOW_VIEW
 const readOnly = projectReadOnly || automatic || draftActive
 const [actionScope, setActionScope] = useState('')
 const [actionPreview, setActionPreview] = useState<{ key: string; config: ViewConfig }>()
 const actionScopes = actionFlowScopes(file.model)
 const activeAction = actionScopes.find(e => e.id === actionScope) ?? actionScopes[0]
 const draftActions = useMemo(() => draft ? actionFlowScopes(draft.model) : undefined, [draft])
 const activeDraftAction = draftActions?.find(item => item.id === actionScope) ?? draftActions?.[0]
 const offeredActions = draftActive ? draftActions ?? actionScopes : actionScopes
 const offeredAction = draftActive && draftActions ? activeDraftAction : activeAction
 const modelVersion = JSON.stringify([file.name, file.revision, file.projectionRevision])
 const unversionedModel = file.projectionRevision ? undefined : file.model
 const actionKey = JSON.stringify([modelVersion, activeAction?.qname])
 const editorConfig = onLayoutChange ? layoutDraft?.config ?? initial?.config ?? null : localConfig
 const config = automatic ? (actionPreview?.key === actionKey ? actionPreview.config : null) : editorConfig
 const saved = onLayoutChange ? layoutDraft?.base.config ?? initial?.config ?? null : localSaved
 const etag = onLayoutChange ? layoutDraft?.base.etag ?? initial?.etag ?? '' : localEtag
 const setConfig = (next: SetStateAction<ViewConfig | null>) => {
  if (onLayoutChange) onLayoutChange(current => (typeof next === 'function' ? next(current) : next) ?? current)
  else setLocalConfig(next)
 }
 const [localSelection, setLocalSelection] = useState('')
 const selected = automatic ? config?.views[0]?.id ?? ACTION_FLOW_VIEW : controlled ?? localSelection
 const setSelected: NonNullable<Props['onSelected']> = onSelected ?? ((id: string | null) => setLocalSelection(id ?? ''))
 const standalone = useModelViews(initial ? undefined : file.name)
 const [picked, setPicked] = useState<string[]>([])
 const [contentPicker, setContentPicker] = useState<'element' | 'relationship'>()
 const [inlineSettings, setInlineSettings] = useState(false)
 const [targetOverride, setTargetOverride] = useState<{ key: string; selection: typeof selectedId }>()
 const [error, setError] = useState('')
 const [svg, setSvg] = useState('')
 const [scene, setScene] = useState<DiagramScene | null>(null)
 const [draftScene, setDraftScene] = useState<DraftViewScene>()
 const [previewView, setPreviewView] = useState<SharedView | null>(null)
 const [rendered, setRendered] = useState<{ config: ViewConfig; modelVersion: string; unversionedModel?: FileResponse['model']; palette?: string } | null>(null)
 const paletteVersion = palettePreview ?? paletteRevision
 // Keep the canvas at its current size during a paint-only preview.
 const layoutReady = previewView?.id === selected && rendered?.config === config &&
  rendered.modelVersion === modelVersion && rendered.unversionedModel === unversionedModel
 const previewReady = layoutReady && rendered.palette === paletteVersion
 const [saving, setSaving] = useState(false)
 const savingNow = useRef(false)
 const [localHistory, setLocalHistory] = useState<ViewHistories>({})
 const moveHistory = sharedHistory ?? localHistory
 const setMoveHistory = onMoveHistoryChange ?? setLocalHistory
 const replayMove = useRef<(step: 'undo' | 'redo') => Promise<void>>(async () => {})
 const [scope, setScope] = useState('')
 const upload = useRef<HTMLInputElement>(null)
 const fitAfterPreview = useRef<string | undefined>(undefined)
 const [fitRevision, setFitRevision] = useState(0)
 const base = `${API_BASE}/files/${encodeURIComponent(file.name)}/views`
 const dirty = useMemo(() => !!editorConfig && editorConfig !== saved && JSON.stringify(editorConfig) !== JSON.stringify(saved), [editorConfig, saved])
 const view = config?.views.find(v => v.id === selected)
 const namedDraftConfig = automatic ? null : config
 const namedDraftView = automatic ? undefined : view
 const draftSceneKey = JSON.stringify([modelVersion, automatic ? ACTION_FLOW_VIEW : selected, automatic ? actionScope : null])
 const actionFlow = view?.projection === ACTION_FLOW_PROJECTION
 const canAuthor = !readOnly && !actionFlow
 const savedView = saved?.views.find(v => v.id === selected)
 const canReset = !!view && !!savedView && !sameLayout(view, savedView)
 const currentView = useRef(view)
 currentView.current = view
 const connectionPending = useRef(false)
 const toggleLockAction = useRef<(key: string) => void>(() => {})
 const toggleLock = useCallback((key: string) => toggleLockAction.current(key), [])
 useEffect(() => { onDirtyChange?.(dirty); return () => onDirtyChange?.(false) }, [dirty, onDirtyChange])
 useEffect(() => {
  const leave = (event: BeforeUnloadEvent) => { if (dirty) { event.preventDefault(); event.returnValue = '' } }
  window.addEventListener('beforeunload', leave)
  return () => window.removeEventListener('beforeunload', leave)
 }, [dirty])
 useEffect(() => {
  if (!standalone.data) return
  const { config, etag } = standalone.data
  setLocalConfig(config)
  setLocalSaved(config)
  setLocalEtag(etag)
  const requested = new URLSearchParams(location.search).get('view')
  setLocalSelection(config.views.find(item => item.id === requested)?.id ?? config.views[0]?.id ?? '')
 }, [standalone.data])
 useEffect(() => {
  setPicked([])
  setContentPicker(undefined)
  setTargetOverride(undefined)
  setError('')
 }, [selected])
 useEffect(() => {
  if (!automatic || !activeAction) return
  const stop = new AbortController()
  setError('')
  const query = new URLSearchParams({ scope: activeAction.qname })
  fetch(`${API_BASE}/files/${encodeURIComponent(file.name)}/diagram/action-flow?${query}`, {
   headers: projectionHeaders(file), signal: stop.signal,
  }).then(async response => {
   const data = await response.json()
   if (!response.ok) throw new Error(data.error)
   if (!stop.signal.aborted) {
    fitAfterPreview.current = data.id
    setActionPreview({ key: actionKey, config: { version: 2, views: [data] } })
   }
  }).catch(reason => { if (!stop.signal.aborted) setError(String(reason.message ?? reason)) })
  return () => stop.abort()
 }, [automatic, activeAction, actionKey])
 useEffect(() => {
  if (!config || !view) return
  const stop = new AbortController()
  if (previewView?.id !== selected) setSvg('')
  const headers = { 'Content-Type': 'application/json', ...projectionHeaders(file),
   ...(palettePreview && { [PALETTE_PREVIEW_HEADER]: palettePreview }) }
  const render = () => {
   previewScene(`${base}/preview?format=scene&view=${encodeURIComponent(selected)}`, JSON.stringify(config), headers,
    stop.signal, !automatic && !dirty && !palettePreview && !!file.projectionRevision)
    .then((drawing: DiagramScene) => {
     if (stop.signal.aborted) return
     setSvg(drawing.svg); setScene(drawing); setPreviewView(view); setError('')
     setRendered({ config, modelVersion, unversionedModel, palette: paletteVersion })
     if (fitAfterPreview.current === selected) {
      fitAfterPreview.current = undefined
      setFitRevision(revision => revision + 1)
     }
    })
    .catch(e => { if (!stop.signal.aborted) { setError(e.message); setSvg('') } })
  }
  // Open saved views immediately. Debounce only interactive layout and palette previews.
  const timer = !automatic && (dirty || palettePreview) ? setTimeout(render, 120) : undefined
  if (timer === undefined) render()
  return () => { clearTimeout(timer); stop.abort() }
 }, [automatic, base, config, dirty, selected, modelVersion, unversionedModel, palettePreview, paletteVersion, view])
 useEffect(() => {
  if (!draftActive) setDraftScene(undefined)
 }, [draftActive])
 useEffect(() => {
  if (!draftActive || !draft) return
  if (automatic ? !activeDraftAction : !namedDraftView) {
   onDraftRenderStatus?.(draft, 'unavailable')
   return
  }
  const stop = new AbortController()
  const headers = { 'Content-Type': 'application/json', ...projectionHeaders(file),
   ...(palettePreview && { [PALETTE_PREVIEW_HEADER]: palettePreview }) }
  onDraftRenderStatus?.(draft, 'checking')
  async function renderDraft(candidate: FileResponse) {
   let draftView: SharedView
   if (automatic && activeDraftAction) {
    const query = new URLSearchParams({ scope: activeDraftAction.qname })
    const response = await fetch(`${API_BASE}/files/${encodeURIComponent(file.name)}/diagram/action-flow?${query}`, {
     method: 'POST', headers, cache: 'no-store', signal: stop.signal, body: JSON.stringify({ content: candidate.content }),
    })
    if (!response.ok) throw new Error('Could not project the draft action flow')
    draftView = await response.json()
   } else if (namedDraftView) {
    draftView = renamedDraftView(namedDraftView, file, candidate)
   } else return
   const query = new URLSearchParams({ format: 'scene', view: draftView.id, draft: '1' })
   const draftConfig: ViewConfig = { version: 2, ...namedDraftConfig, views: [draftView] }
   const scene = await previewScene(`${base}/preview?${query}`, JSON.stringify({ content: candidate.content, config: draftConfig }),
    headers, stop.signal, false)
   if (stop.signal.aborted) return
   setDraftScene({ key: draftSceneKey, file: candidate, scene, view: draftView })
   onDraftRenderStatus?.(candidate, 'ready')
  }
  void renderDraft(draft).catch(() => {
   if (!stop.signal.aborted) onDraftRenderStatus?.(draft, 'unavailable')
  })
  return () => stop.abort()
 }, [automatic, activeDraftAction, base, draft, draftActive, draftSceneKey, file, namedDraftConfig, namedDraftView,
  onDraftRenderStatus, palettePreview, paletteVersion])
 const applyView = (next: SharedView, refit = false) => {
  if (refit) fitAfterPreview.current = next.id
  setConfig(current => current && (saved && sameLayout(next, savedView)
   ? discardLayouts(current, saved, new Set([next.id]))
   : replaceView(current, next)))
  setError('')
 }
 const change = (next: SharedView, refit = false) => {
  if (!view || currentView.current !== view || savingNow.current || connectionPending.current ||
      sameLayout(next, view)) return
  applyView(next, refit)
  rememberMove({ before: view, after: next, refit }, 'record')
 }
 toggleLockAction.current = key => {
  if (!view) return
  const next = structuredClone(view)
  const box = boxesOf(next).find(candidate => boxKey(candidate) === key)
  if (!box) return
  const layout = { ...box.layout }
  if (interiorLocked(layout)) { delete layout.positionLocked; delete layout.locked }
  else layout.positionLocked = true
  if (Object.keys(layout).length) box.layout = layout
  else delete box.layout
  next.presentation = true
  change(next)
 }
 const openSettings = () => { setInlineSettings(true); onOpenSettings?.() }
 const savedScene = previewView?.id === selected && rendered?.modelVersion === modelVersion &&
  rendered.unversionedModel === unversionedModel && (!actionFlow || previewView?.subject === view.subject)
  ? scene : null
 const liveScene = draftActive && draftScene?.key === draftSceneKey ? draftScene : undefined
 const currentScene = liveScene?.scene ?? savedScene
 const shownView = liveScene?.view ?? previewView
 const shownModel = liveScene?.file.model ?? file.model
 useEffect(() => {
  if (selectedId !== null || !currentScene) return
  setPicked(previous => {
   const local = previous.filter(key => key.startsWith('occurrence:') ||
    currentScene.nodes.some(node => node.key === key && (node.annotation || node.declarationId)))
   return local.length === previous.length ? previous : local
  })
 }, [currentScene, selectedId])
 const selectedRelationship = selectedId ? currentScene?.edges.find(edge => edge.elementId === selectedId) : undefined
 const selectedTarget = selectedRelationship ? relationshipLayoutTarget(selectedRelationship.key)
  : selectedId ? currentScene?.nodes.find(node => node.elementId === selectedId)?.key : picked.at(-1)
 const target = targetOverride && targetOverride.selection === selectedId ? targetOverride.key : selectedTarget
 const settingsTarget = target && view && (boxesOf(view).some(box => boxKey(box) === target) ||
  view.edges.some(edge => relationshipLayoutTarget(edge.element) === target)) ? target : ''
 const chooseSettingsTarget = (key: string) => setTargetOverride({ key, selection: selectedId })
 const graph = useSavedDiagram(currentScene, shownView ?? undefined, shownModel, picked, !!readOnly || saving || !previewReady,
  readOnly ? undefined : toggleLock, selectedId, layoutSettingsVisible || (!settingsHost && inlineSettings) ? settingsTarget : undefined,
  liveScene?.view ?? view)
 const glyphFor = (key: string) => currentScene?.nodes.find(node => node.key === key)
 const editGeometry = (edit: (active: SharedView, labels?: ReadonlyMap<string, string>) => SharedView) => {
  if (!view || readOnly || savingNow.current || connectionPending.current) return
  try {
   const labels = currentScene && new Map(currentScene.edges.map(edge => [edge.key, edge.label]))
   change(edit(view, labels ?? undefined))
  } catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)) }
 }
 const changeSize = (key: string, size: NodeSize) =>
  editGeometry((active, labels) => resizeBox(active, key, size, glyphFor(key), labels))
 const resetLayout = (key: string | undefined): MenuItem | undefined => {
  if (!key || !view || !canAuthor) return
  const glyph = glyphFor(key)
  if (byId(file.model, glyph?.declarationId ?? glyph?.elementId)?.kind !== 'part') return
  const locked = resetLayoutLock(view, key)
  return {
   label: 'Reset layout', disabled: locked || saving || !previewReady,
   description: locked ? 'Unlock the part, its containing group and its descendants first.' :
    'Restore this part’s box sizes and inner placements in the current view.',
   run: () => {
    if (locked || !previewReady || !currentScene) return
    const sizes = new Map(currentScene.nodes.flatMap(node => node.defaultWidth && node.defaultHeight ?
     [[node.key, { width: node.defaultWidth, height: node.defaultHeight }] as const] : []))
    editGeometry((active, labels) => resetPartLayout(active, key, sizes, labels))
   },
  }
 }
 const changePosition = (key: string, axis: 'x' | 'y', value: number) => editGeometry((active, labels) => {
  const box = boxesOf(active).find(candidate => boxKey(candidate) === key)
  if (!box) return active
  const delta = value - box[axis]
  return moveBox(active, key, axis === 'x' ? delta : 0, axis === 'y' ? delta : 0, labels)
 })
 const subject = file.model.elements.find(e => e.shortName === view?.subject || e.qname === view?.subject)
 const pick = (key: string, multiple: boolean) => {
  const next = multiple ? picked.includes(key) ? picked.filter(k => k !== key) : [...picked, key] : [key]
  setPicked(next)
  setTargetOverride(undefined)
  const nativeElement = (value: string) => currentScene?.nodes.find(node => node.key === value)?.elementId
  const primary = next.includes(key) ? nativeElement(key) : undefined
  const id = primary ?? next.map(nativeElement).filter(Boolean).at(-1)
  onSelectElement?.(byId(shownModel, id) ? id! : null)
 }
 const selectDiagramElement = (id: string | null) => {
  setPicked([])
  setTargetOverride(undefined)
  onSelectElement?.(id)
 }
 const placeElement = (id: string, position?: DropPosition) => {
  const active = currentView.current
  if (!active || !canAuthor || connectionPending.current || savingNow.current) return
  try {
   const next = addViewElement(active, file.model, id, position)
   const element = byId(file.model, id)!
   if (next !== active) change(next)
   setPicked([viewKeyFor(next, file.model, element)])
   setTargetOverride(undefined)
   onSelectElement?.(id)
  } catch (error) { setError(String(error)) }
 }
 const placeMember = (member: ViewMember) => {
  if (!view || !canAuthor || !previewReady) return
  try {
   if (!currentScene?.nodes.some(node => node.elementId === member.id)) {
    change(addViewMember({ ...view, presentation: true }, member.key))
    setPicked([member.key])
    onSelectElement?.(member.declarationId ? null : member.id)
   }
   setContentPicker(undefined)
  } catch (reason) { setError(String(reason)); setContentPicker(undefined) }
 }
 const placeRelationship = (relation: SysmlElement) => {
  if (!view || !currentScene || !canAuthor || !previewReady) return
  try {
   change(includeViewRelationship(view, currentScene, file.model, relation))
   selectDiagramElement(relation.id)
  } catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)) }
  setContentPicker(undefined)
 }
 const removeContent = (key: string, relationship: boolean) => {
  if (!view || !canAuthor || !previewReady) return
  try {
   change(relationship ? omitViewRelationship(view, key) : removeViewElement(view, key))
   selectDiagramElement(null)
  } catch (reason) { setError(reason instanceof Error ? reason.message : String(reason)) }
 }
 const create = (declaration: NewElement, position?: DropPosition) => {
  if (!view || !previewReady || connectionPending.current || savingNow.current) return
  const counterpart = declaration.linkTo && currentScene?.nodes.find(node => node.elementId === declaration.linkTo)
  if (counterpart && lockedParent(view, counterpart.key)) {
   setError('Unlock the group before creating an element and its relationship.')
   return
  }
  void authoring?.create?.(declaration, ({ file: result, element }) => {
   const before = currentView.current
   if (!before || before.id !== view.id || !canPlaceElement(element)) return
   let after = addViewElement(before, result.model, element.id, position)
   const relation = byId(result.model, result.addedRelationshipId)
   if (relation && counterpart && currentScene) {
    after = includeViewRelationship(after, currentScene, result.model, relation)
   }
   if (before === after) return
   setPicked([viewKeyFor(after, result.model, element)])
   setTargetOverride(undefined)
   setMoveHistory(history => ({ ...history, [before.id]: { ...history[before.id] ?? emptyMoves, redo: [] } }))
   return { before, after }
  })
 }
 const placeCreatedRelationship: PlaceRelationship = ({ file: result, element: relation }, exposeEndpoints) => {
   const before = currentView.current
   if (!view || !before || before.id !== view.id || before !== view || !currentScene || !isDiagramRelationship(result.model, relation)) return
   const selected = new Set(currentScene.nodes.flatMap(node => node.elementId ? [node.elementId] : []))
   if (!exposeEndpoints && !relationshipEnds(relation, selected).every(id => id && selected.has(id))) return
   const after = includeViewRelationship(before, currentScene, result.model, relation)
   if (before === after) return
   setMoveHistory(history => ({ ...history, [before.id]: { ...history[before.id] ?? emptyMoves, redo: [] } }))
   return { before, after }
 }
 const relationshipActions: DiagramAuthoring | undefined = authoring && {
  ...authoring,
  relationshipCommands: (owner, element) => authoring.relationshipCommands?.(owner, element,
   canAuthor && previewReady && currentScene ? placeCreatedRelationship : undefined) ?? [],
 }
 const nativeCreation = diagramCreation({ file, owner: subject, actions: relationshipActions, openConnection: onOpenAddConnection,
  create: previewReady && !saving && authoring?.create ? create : undefined })
 const relationshipDrawing: RelationshipDrawing | undefined = canAuthor && previewReady && !saving && view && currentScene && authoring?.drawRelationship ? {
  key: JSON.stringify([file.name, file.revision, view.id]), file: file.name,
  options: origin => {
   const targets = directRelationshipTargets(file, subject, origin)
   const keys = new Map(currentScene.nodes.filter(node => !node.declarationId).map(node => [node.elementId, node.key]))
   const from = keys.get(origin.id)
   for (const id of targets.keys()) {
    const to = keys.get(id)
    if (!from || !to || !canEditSavedConnector(view, from, to)) targets.delete(id)
   }
   return targets
  },
  create: change => authoring.drawRelationship?.(change, placeCreatedRelationship),
 } : undefined
 const contentCommands = (nodeKey?: string, edgeKey?: string): MenuItem[] => {
  if (!view) return []
  if (edgeKey) {
   const edge = view.edges.find(item => item.element === edgeKey)
   if (!edge) return []
   const locked = !canEditSavedConnector(view, edge.from, edge.to)
   return [{ label: 'Omit from this view', disabled: locked || !previewReady, description: locked ? 'Unlock the containing group first.' : undefined,
    run: () => removeContent(edgeKey, true) }]
  }
  if (nodeKey) {
   if (!view.nodes.some(node => node.element === nodeKey)) return []
   const description = nodeRemovalReason(view, nodeKey)
   return [{ label: 'Remove from this view', description, disabled: !!description || !previewReady, run: () => removeContent(nodeKey, false) }]
  }
  return [
   { label: 'Add existing element', disabled: !previewReady, run: () => setContentPicker('element') },
   { label: 'Add existing relationship', disabled: !previewReady, run: () => setContentPicker('relationship') },
  ]
 }
 const creation: DiagramCreation | undefined = !readOnly ? {
  addPart: canAuthor ? nativeCreation.addPart : undefined,
  ownership: canAuthor && previewReady && !saving ? nativeCreation.ownership : undefined,
  commands: nativeCreation.commands,
  menu: target => {
   const node = currentScene?.nodes.find(item => item.key === target.nodeKey)
   const inheritedEdge = currentScene?.edges.find(item => item.key === target.edgeKey)?.declarationId
   const declaration = byId(file.model, node?.declarationId ?? node?.elementId ?? inheritedEdge) ?? target.element
   const viewOnly = !!node?.declarationId || !!node?.annotation || !!inheritedEdge || !!declaration?.file && declaration.file !== file.name
   const native = !canAuthor ? [] : viewOnly ? declaration && onShowInSource ? [{ label: 'Show in Code', run: () => onShowInSource(declaration) }] : []
    : nativeCreation.menu(target)
   const key = target.nodeKey
   const edge = view?.edges.find(candidate => candidate.element === target.edgeKey)
   const layoutKey = edge ? relationshipLayoutTarget(edge.element)
    : key && view && boxesOf(view).some(box => boxKey(box) === key) ? key : undefined
   const settings: MenuItem[] = layoutKey
    ? [{ label: 'Layout properties', run: () => { chooseSettingsTarget(layoutKey); openSettings() } }] : []
   if (view && edge?.routeMoved) {
    const locked = !canEditSavedConnector(view, edge.from, edge.to)
    settings.push({
     label: 'Reset connector route', disabled: locked || !previewReady || saving || connectionPending.current,
     description: locked ? 'Unlock the containing group first.' : 'Return this connector to automatic routing.',
     run: () => { if (previewReady) editGeometry(active => resetSavedConnectorRoute(active, edge.element)) },
    })
   }
   const reset = resetLayout(layoutKey)
   return [...(canAuthor ? contentCommands(key, target.edgeKey) : []), ...settings, ...(reset ? [reset] : []), ...native]
  },
 } : undefined
 const latestMove = moveHistory[selected]?.undo.at(-1)
 const nextMove = moveHistory[selected]?.redo.at(-1)
 const moveHistoryBusy = saving
 useEffect(() => {
  onActions?.(view && !readOnly ? { addElement: canAuthor ? id => placeElement(id) : undefined, moveHistoryBusy,
   undoMove: latestMove ? () => replayMove.current('undo') : undefined,
   redoMove: nextMove ? () => replayMove.current('redo') : undefined,
   undoOrder: latestMove?.order, redoOrder: nextMove?.order } : null)
  return () => onActions?.(null)
 }, [view, file.model, onActions, onSelectElement, latestMove, nextMove, moveHistoryBusy, readOnly, canAuthor])

 const connect = async (params: Connection) => {
  if (!canAuthor || !view || !onAddConnection || !currentScene || connectionPending.current || savingNow.current) return
  if (!previewReady) {
   setError('Wait for the preview to update before connecting ports.')
   return
  }
  const from = currentScene.nodes.find(node => node.elementId === params.source)?.key
  const to = currentScene.nodes.find(node => node.elementId === params.target)?.key
  if (!from || !to) return
  connectionPending.current = true
  let created
  try {
   const staged = addViewConnection(view, '', from, to)
   created = await connectModelPorts(file.model, params, onAddConnection)
   const latest = currentView.current
   if (!created || !latest || latest.id !== view.id) return
   const reference = viewReference(file.model, created)
   connectionPending.current = false
   if (latest === view) {
    staged.edges[staged.edges.length - 1].element = reference
    applyView(staged)
    rememberMove({ before: latest, after: staged, refit: false }, 'record')
   } else {
    const next = addViewConnection(latest, reference, from, to)
    applyView(next)
    rememberMove({ before: latest, after: next, refit: false }, 'record')
   }
  } catch (error) {
   const message = error instanceof Error ? error.message : String(error)
   setError(created ? 'The connection is saved in SysML. ' + message : message)
  } finally { connectionPending.current = false }
 }
 const arrange = (key?: string) => {
  if (!view || savingNow.current || connectionPending.current) return
  try {
   const labels = currentScene && new Map(currentScene.edges.map(edge => [edge.key, edge.label]))
   const next = autoLayout(view, key, labels ?? undefined)
   if (JSON.stringify(next) === JSON.stringify(view)) {
    if (previewReady) setFitRevision(revision => revision + 1)
    else fitAfterPreview.current = selected
   } else change(next, true)
  } catch (error) { setError(String(error)) }
 }
 const writeViews = async (next: ViewConfig): Promise<ModelViews> => {
  const headers: Record<string, string> = { 'Content-Type': 'application/json', 'If-Match': file.revision }
  if (etag) headers['If-View-Match'] = etag
  else headers['If-None-Match'] = '*'
  const response = await fetch(base, { method: 'PUT', headers, body: JSON.stringify(next, null, 2) + '\n' })
  if (!response.ok) throw new Error((await response.json()).error)
  return { config: next, etag: response.headers.get('ETag') ?? '' }
 }
 const acceptSave = (catalog: ModelViews) => {
  if (!onLayoutChange) {
   setLocalConfig(catalog.config); setLocalSaved(catalog.config); setLocalEtag(catalog.etag)
  }
  onSaved?.(catalog)
 }
 const markSaving = (pending: boolean) => {
  savingNow.current = pending
  setSaving(pending)
  onLayoutSaving?.(pending)
 }
 const save = async () => {
  if (!dirty || !config || !previewReady || savingNow.current || connectionPending.current) return
  markSaving(true)
  try {
   acceptSave(await writeViews(config))
   setError('')
  }
  catch (e) { setError(e instanceof Error ? e.message : String(e)) }
  finally { markSaving(false) }
 }
 const rememberMove = (entry: LayoutMove, step: HistoryStep) => {
  const move = step === 'record' ? { ...entry, order: performance.now() } : entry
  setMoveHistory(history => ({ ...history, [selected]: stepMoves(history[selected] ?? emptyMoves, move, step) }))
 }
 replayMove.current = async step => {
  const entry = step === 'undo' ? latestMove : nextMove
  if (!entry || !view || savingNow.current || connectionPending.current) return
  const from = step === 'undo' ? entry.after : entry.before
  const next = step === 'undo' ? entry.before : entry.after
  if (!sameLayout(view, from)) {
   setError('This view has changed since that edit.')
   return
  }
  applyView(next, entry.refit)
  rememberMove(entry, step)
 }
 const rerouteConnector = (id: string, points: Point[]) => {
  if (!view || !currentScene || !previewReady || savingNow.current || connectionPending.current) return
  const edge = currentScene.edges.find(candidate => candidate.elementId === id)
  const index = view.edges.findIndex(candidate => candidate.element === edge?.key)
  if (index < 0) return
  try {
   const next = editSavedConnector(view, view.edges[index].element, points, new Map(currentScene.edges.map(item => [item.key, item.label])))
   change(next)
  } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
 }
 const moveConnectorLabel = (id: string, position: Point | null) => {
  if (!view || !currentScene || !previewReady || savingNow.current || connectionPending.current) return
  const edge = currentScene.edges.find(candidate => candidate.elementId === id)
  const route = view.edges.find(candidate => candidate.element === edge?.key)
  if (!edge || !route) return
  const stored = position && followRoute(position, edge.points, route.points)
  change(moveSavedLabel(view, edge.key, stored, new Map(currentScene.edges.map(item => [item.key, item.label]))))
 }
 const finishDrag = (node: Node, dragged: Node[]) => {
  if (!currentScene) return
  const original = currentScene.nodes.find(item => item.key === node.data.viewKey)
  if (!original) return
  const position = relativePosition(original, currentScene)
  const reset = (nodes: Node[]) => graph.onNodesChange(nodes.flatMap(draggedNode => {
   const before = currentScene.nodes.find(item => item.key === draggedNode.data.viewKey)
   return before ? [{ id: sceneNodeId(before), type: 'position', position: relativePosition(before, currentScene), dragging: false }] : []
  }))
  reset(dragged.filter(item => item.id !== node.id))
  try {
   if (view && previewReady && !savingNow.current && !connectionPending.current) {
    const dx = Math.round(node.position.x - position.x), dy = Math.round(node.position.y - position.y)
    const after = moveBox(view, original.key, dx, dy, new Map(currentScene.edges.map(item => [item.key, item.label])))
    if (after !== view) { change(after); return }
   }
  } catch (error) { setError(error instanceof Error ? error.message : String(error)) }
  reset([node])
 }
 const resetToSaved = () => {
  if (!savedView || !canReset || savingNow.current || connectionPending.current) return
  change(savedView, true)
  setPicked([])
  setTargetOverride(undefined)
 }
 const discardNewView = () => {
  if (!view || !saved || savedView || savingNow.current || connectionPending.current) return
  setConfig(current => current && discardLayouts(current, saved, new Set([selected])))
  setMoveHistory(({ [selected]: removed, ...remaining }) => remaining)
  setSelected(onLayoutChange ? null : saved.views[0]?.id ?? '', undefined, true)
 }
 const download = (text: string, name: string, type: string) => { const url = URL.createObjectURL(new Blob([text], { type })); const a = document.createElement('a'); a.href = url; a.download = name; a.click(); setTimeout(() => URL.revokeObjectURL(url), 1000) }
 const boundary = () => {
  if (!view || !picked.length || savingNow.current) return
  const next = structuredClone(view), members = boxesOf(next).filter(b => picked.includes(boxKey(b)))
  const parent = members[0]?.parent
  if (members.some(b => b.parent !== parent || b.layout?.positionLocked || lockedParent(next, boxKey(b)))) {
   setError('Choose elements with unlocked placement in the same group.'); return
  }
  const id = `boundary-${crypto.randomUUID()}`
  next.boundaries ??= []
  next.boundaries.push({ id, label: 'Boundary', kind: 'group', parent, x: 0, y: 0, width: 300, height: 200, layout: { pattern: 'flow' } })
  for (const member of members) member.parent = id
  try { change(autoLayout(next)); setPicked([id]); chooseSettingsTarget(id) } catch (e) { setError(String(e)) }
 }
 const scopes = useMemo(() => {
  if (selected !== '') return []
  const owners = new Set(file.model.elements.filter(canPlaceElement).map(e => e.parentId))
  return file.model.elements.filter(e => ['part', 'package'].includes(e.kind) && owners.has(e.id))
 }, [file.model, selected])
 const createSavedActionFlow = () => {
  if (!automatic || !view || !previewReady || projectReadOnly || draftActive) return
  const next = { ...view, id: `view-${crypto.randomUUID()}` }
  setConfig(current => replaceView(current ?? { version: 2, views: [] }, next))
  setSelected(next.id, next.title, true)
 }
 const sourceNode = currentScene?.nodes.find(node => node.key === picked.at(-1) || node.elementId === selectedId)
 const selectedSource = byId(shownModel, sourceNode?.declarationId ?? sourceNode?.elementId ??
  selectedRelationship?.declarationId ?? selectedRelationship?.elementId)
 const commandNode = selectedId === undefined ? sourceNode : currentScene?.nodes.find(node => node.elementId === selectedId)
 const commandTarget = !commandNode?.declarationId && !commandNode?.annotation ? byId(file.model, commandNode?.elementId) : undefined
 const createView = async () => {
  const owner = file.model.elements.find(e => e.id === scope) ?? scopes[0]
  if (!owner) return
  let glyphs: Record<string, import('../diagramScene').SceneNode>
  setSaving(true)
  onLayoutSaving?.(true)
  try {
   const response = await fetch(`${API_BASE}/files/${encodeURIComponent(file.name)}/diagram/nodes`, { headers: projectionHeaders(file) })
   if (!response.ok) throw new Error('Could not load native diagram elements.')
   glyphs = await response.json()
  } catch (e) { setError(String(e)); return }
  finally { setSaving(false); onLayoutSaving?.(false) }
  const nodes = file.model.elements.filter(e => e.parentId === owner.id && canPlaceElement(e))
  const key = (id: string) => { const e = file.model.elements.find(e => e.id === id); return e ? viewReference(file.model, e) : '' }
  const ids = new Set(nodes.map(n => n.id))
  const next: SharedView = { id: `view-${crypto.randomUUID()}`, title: `${owner.name} | Design`, owner: '.', subject: owner.shortName || owner.qname, width: 800, height: 600, presentation: true, layout: { pattern: 'flow', gap: 54 },
   nodes: nodes.map((n, i) => ({ element: key(n.id), x: 40 + i * 240, y: 80, width: glyphs[n.id]?.width || 224, height: glyphs[n.id]?.height || 160 })),
   edges: file.model.elements.filter(e => isDiagramRelationship(file.model, e)).flatMap(e => {
    const [from, to] = relationshipEnds(e, ids)
    return from && to && ids.has(from) && ids.has(to)
     ? [{ element: key(e.id), from: key(from), to: key(to), points: [], label: [0, 0] }] : []
   }) }
  try { const laidOut = autoLayout(next); setConfig(c => ({ version: 2, views: [...(c?.views ?? []), laidOut] })); setSelected(next.id, next.title, true); setPicked([]) } catch (e) { setError(String(e)) }
 }
 const settingsPanel = !readOnly && view && (settingsHost || inlineSettings) && <SharedSettings view={view} model={file.model}
  scene={currentScene} target={settingsTarget} onChange={change} onArrange={arrange} onResize={changeSize}
  resetLayout={resetLayout(settingsTarget)}
  onPosition={changePosition} onCanvasSize={size => editGeometry(active => resizeCanvas(active, size, currentScene))}
  onFitCanvas={() => editGeometry(active => fitCanvas(active, currentScene))} canvasReady={!saving}
  onClose={settingsHost ? undefined : () => setInlineSettings(false)} onTarget={chooseSettingsTarget} />
 const updatingPreview = !draftActive && view && !layoutReady && !error
 const newViewScope = scope || scopes[0]?.id || ''
 const lesson = selectedPracticeLesson()
 const lessonScope = lesson && (practiceLesson(lesson).viewScope ?? 'System')
 const practiceScopeReady = scopes.some(item => item.id === newViewScope && item.qname === lessonScope)
 return <section className="shared-views">
  <DiagramToolbar navigation={navigation?.(editorConfig?.views)} historyControls={historyControls} propertiesControl={propertiesControl}
   modelCommands={view && canAuthor ? creation?.commands(commandTarget) : undefined}
   canDragPart={!!creation?.addPart}
   contentControl={view && canAuthor && <ActionMenu label="View content" iconOnly trigger={<Boxes size={16} />}>
    {contentCommands().map(item => <button key={item.label} disabled={item.disabled} onClick={item.run}>{item.label}</button>)}
   </ActionMenu>}
   onAutoLayout={!readOnly && view ? () => arrange() : undefined}
   autoLayoutDisabled={saving} arrangement={!readOnly && view ? { choice: view.layout ?? {}, disabled: interiorLocked(view.layout),
    onChange: choice => change({ ...view, presentation: true, layout: { ...view.layout, ...choice } }) } : undefined}
   resetControl={!readOnly && view && <RevertButton label="Reset to last save" disabled={!canReset || saving} onClick={resetToSaved} />}
   saveControl={!readOnly && view && <SaveButton label="Save views" practiceTarget="save-view" disabled={!dirty || !previewReady} saving={saving}
    onClick={() => void save()} />}>
    {!readOnly && <>{view && <button onClick={openSettings} data-practice-target="layout-properties">Layout properties</button>}
    {view && <button disabled={!picked.length || saving} onClick={boundary}>Group selected elements</button>}
    {view && !historyControls && <button disabled={!latestMove || moveHistoryBusy} onClick={() => void replayMove.current('undo')}>Undo last move</button>}
    {view && !historyControls && <button disabled={!nextMove || moveHistoryBusy} onClick={() => void replayMove.current('redo')}>Redo last move</button>}</>}
    {view && <button disabled={!svg || !previewReady || draftActive} onClick={() => download(themedDiagramSVG(svg, document.documentElement.dataset.theme), selected + '.svg', 'image/svg+xml')}>Download SVG</button>}
    {shownView && onShowInSource && <button disabled={!selectedSource}
      onClick={() => selectedSource && onShowInSource(selectedSource)}>Show in Code</button>}
    {view && <button onClick={() => download(JSON.stringify(config, null, 2) + '\n', '.' + file.name.split('/').at(-1)!.replace(/\.sysml$/, '.views.json'), 'application/json')}>Download view definitions</button>}
    {!readOnly && <button disabled={saving} onClick={() => upload.current?.click()}>Import view file</button>}
    {!readOnly && view && !savedView && <button disabled={saving} onClick={discardNewView}>Discard new view</button>}
  </DiagramToolbar>
  {canAuthor && contentPicker === 'element' && <ViewElementPicker file={file}
   shown={new Set(currentScene?.nodes.flatMap(node => node.elementId ? [node.elementId] : []))}
   onAdd={placeMember} onClose={() => setContentPicker(undefined)} />}
  {canAuthor && contentPicker === 'relationship' && currentScene && <ViewRelationshipPicker model={file.model}
   scene={currentScene} onAdd={placeRelationship} onClose={() => setContentPicker(undefined)} />}
  <input ref={upload} hidden type="file" accept=".json" onChange={async e => { const f = e.target.files?.[0]; if (!f) return; try { const c = JSON.parse(await f.text()) as ViewConfig; if (!Array.isArray(c.views) || !c.views.length) throw new Error('View file must contain selected views.'); setConfig(c); setSelected(c.views[0].id, c.views[0].title); setPicked([]); setTargetOverride(undefined) } catch (err) { setError(String(err)) }; e.target.value = '' }} />
  {automatic && <div className="shared-create">
   <label htmlFor="action-flow-scope">Action scope</label>
   <select id="action-flow-scope" className="select" value={offeredAction?.id ?? ''} disabled={!offeredActions.length}
    onChange={event => setActionScope(event.target.value)}>
    {!offeredActions.length && <option value="">No action scopes</option>}
    {offeredActions.map(item => <option key={item.id} value={item.id}>{item.qname}</option>)}
   </select>
   {!projectReadOnly && !draftActive && <button className="btn btn-primary" disabled={!previewReady} onClick={createSavedActionFlow}>Create saved view</button>}
  </div>}
  {automatic && activeAction && !shownView && !error && <p className="shared-render-status" role="status">Preparing Action flow…</p>}
  {!readOnly && !automatic && config && selected === '' && <div className="shared-create">
   <label htmlFor="new-view-scope">Model scope</label>
   <select id="new-view-scope" className="select" value={newViewScope} onChange={e => setScope(e.target.value)}
    data-practice-target="view-scope" data-practice-scope-ready={practiceScopeReady || undefined}>
    {scopes.map(s => <option key={s.id} value={s.id}>{s.qname}</option>)}
   </select>
   <button className="btn btn-primary" disabled={!scopes.length || saving} onClick={createView} data-practice-target="create-view">Create view</button>
  </div>}

  {updatingPreview && !currentScene && <p className="shared-render-status" role="status">Updating preview…</p>}
  {currentScene?.edges.some(edge => edge.unrouted) && <p className="shared-render-status" role="status">
    No clear route was found for some connectors. Try moving the boxes apart.
  </p>}
  {!!currentScene?.diagnostics?.length && <details className="shared-render-status" aria-label="Presentation diagnostics">
   <summary>Presentation diagnostics ({currentScene.diagnostics.length})</summary>
   <ul>{currentScene.diagnostics.map(message => <li key={message}>{message}</li>)}</ul>
  </details>}
  {error && <p role="alert" className="shared-error">{error}</p>}
  <div className="shared-workbench">
   {updatingPreview && currentScene && <p className="shared-render-status shared-preview-progress" role="status">Updating preview…</p>}
   {currentScene && shownView && <DiagramCanvas onElementsInView={onElementsInView} nodesDraggable={!readOnly && !authoring?.movingPart} nodesConnectable={canAuthor} onConnectorRouteChange={readOnly ? undefined : rerouteConnector} onConnectorLabelChange={readOnly ? undefined : moveConnectorLabel} includeRoutes elementDrop={canAuthor ? { file: file.name, place: placeElement } : undefined} split={split} key={selected} frameTitle={shownView.title} fitRevision={fitRevision} nodes={graph.nodes} edges={graph.edges} onNodesChange={graph.onNodesChange} onEdgesChange={graph.onEdgesChange}
    creation={creation} relationshipDrawing={relationshipDrawing} nativeElement={id => byId(shownModel, id)}
    frameBounds={canvasBounds(shownView)}
    nodeResize={view && !readOnly && !saving && previewReady ? {
     limits: key => resizeLimits(view, key, glyphFor(key)),
     onChange: changeSize,
    } : undefined}
    onClearSelection={() => selectDiagramElement(null)}
    onNodeClick={(event, node) => pick(String(node.data.viewKey), event.shiftKey || event.ctrlKey || event.metaKey)}
    onNodeDoubleClick={(event, node) => {
     if (node.type !== 'sysml' || (event.target as Element).closest('button, .react-flow__handle')) return
     const declaration = byId(shownModel, currentScene.nodes.find(item => item.elementId === node.id)?.declarationId ??
      (liveScene ? node.id : undefined))
     if (declaration && onShowInSource) { onShowInSource(declaration); return }
     onOpenElementDiagram?.(node.id)
    }}
    onEdgeClick={(_, edge) => selectDiagramElement(edge.id)}
    onNodeDragStop={readOnly ? undefined : (_, node, dragged) => void finishDrag(node, dragged)}
    isValidConnection={params => {
     if (!view || !canAuthor || !previewReady || !resolveDiagramPortConnection(file.model, params)) return false
     const from = currentScene.nodes.find(node => node.elementId === params.source)?.key
     const to = currentScene.nodes.find(node => node.elementId === params.target)?.key
     return !!from && !!to && canEditSavedConnector(view, from, to)
    }}
    onConnect={params => void connect(params)}
   />}
   {settingsPanel && (settingsHost ? createPortal(settingsPanel, settingsHost) : settingsPanel)}
  </div>
  {!automatic && !view && selected && !error && <p className="shared-error" role="alert">This saved view is unavailable. Choose a different diagram view.</p>}
  {standalone.error && <p className="shared-error" role="alert">{standalone.error}</p>}
 </section>
}

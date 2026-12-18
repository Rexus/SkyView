import ProjectBar from './components/ProjectBar'
import StandardsVersion, { ProjectStandards, type StandardsIdentity } from './components/StandardsVersion'
import type { ReleaseUpdates } from './standards'
import BuildStatus from './components/BuildStatus'
import AboutDialog from './components/AboutDialog'
import AssistanceSettings from './components/AssistanceSettings'
import EngineeringOverview from './components/EngineeringOverview'
import BlankProjectLesson from './components/BlankProjectLesson'
import { practiceFile, practiceLesson, selectedPracticeLesson, type PracticeAuthoring } from './blankProjectLesson'
import { engineeringSelection } from './engineeringAssistance'
import { gettingStartedTopic, GuidedTour, OpenGuide, UserGuide, tourSteps, useGuidedTour } from './components/HelpCenter'
import { deploymentLabel, useAbout } from './about'
import { recentProjectLocation, rememberProjectLocation } from './recentProjects'
import { useDirectoryRefresh } from './useDirectoryRefresh'
import { PROJECT_ID, WORKSPACE_ID, EXAMPLE_PROJECT, getProjectPalette, type ProjectPalette } from './api'
import { getProjectMethodology, type RealizationDefinition, type RealizationLibrary } from './projects'
import KeywordPalette from './components/KeywordPalette'
import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties } from 'react'
import { createPortal } from 'react-dom'
import {
  CheckCheck,
  CircleAlert,
  CircleCheck,
  CircleHelp,
  Code2,
  Command,
  Download,
  FilePlus2,
  History,
  LayoutGrid,
  Link2,
  List,
  ListChecks,
  Loader2,
  Moon,
  Network,
  PanelLeftClose,
  PanelLeftOpen,
  Plus,
  Redo2,
  Sun,
  TriangleAlert,
  Columns2,
  Undo2,
  Upload,
  X,
} from 'lucide-react'
import {
  addConnection,
  addPortConnection,
  addElement,
  addRelationship,
  addSatisfy,
  ApiError,
  applyMoveFile,
  applySourceRename,
  createFile,
  deleteElement,
  deleteFile,
  downloadUrl,
  evaluateCalculation,
  getFile,
  getFileForNavigation,
  getFileRevision,
  getSourceIndex,
  inspectSourceDraft,
  invalidateFileNavigationReads,
  listFiles,
  listProjectFiles,
  movePartOwner,
  patchElement,
  previewMoveFile,
  previewSourceRename,
  readReferenceSource,
  replayProjectEdit,
  replaySourceRename,
  restoreRevision,
  retryProjectSourceIndex,
  retargetRelationship,
  suggestElementName,
  saveFile,
  validateFile,
  validateNativeFile,
  waitForModelLayout,
} from './api'
import type {
  ElementPatch,
  MoveFilePreview,
  NewConnection,
  NewElement,
  NewRelationship,
  NewSatisfy,
  ProjectIndexProgress,
} from './api'
import type { Diagnostic, FileInfo, FileResponse, SysmlElement, Tab, Toast } from './types'
import type { SavedDiagnosticFocus } from './sourceDiagnostics'
import {
  byId,
  cx,
  diagramScopes,
  displayName,
  isContainer,
  isRelationship,
  kindColor,
  plural,
  safeImportName,
} from './utils'
import Header from './components/Header'
import { BrandIntro } from './components/BrandMark'
import ActionMenu from './components/ActionMenu'
import { ProjectCalculationDialog, ProjectValidationDialog } from './components/AnalysisDialogs'
import EditHistory from './components/EditHistory'
import ToolbarButton from './components/ToolbarButton'
import WorkbenchSidebar, { type NavigatorPanel, type SettingsPage } from './components/WorkbenchSidebar'
import { useModelViews, type ModelViews } from './modelViews'
import { diagramDestinations, diagramTabKey, discardLayouts, layoutDirty, openModelTab, type DiagramTab, type LayoutDraft, type ModelTabs, type WorkbenchSession } from './diagramTabs'
import { ACTION_FLOW_VIEW } from './actionFlow'
import type { SharedView, ViewConfig } from './sharedViews'
import { emptyMoves, sameLayout, type MoveHistoryActions, type PlacementHistory, type ViewHistories } from './layoutMoveHistory'
import type { CustomViewActions } from './components/CustomViews'
import GridEditor from './components/GridEditor'
import DiagramView from './components/DiagramView'
import { DiagramChangeReviewContext, useDiagramChangeReview } from './components/DiagramChangeReview'
import type { AddDiagramConnection } from './diagramConnections'
import type { CreateDiagramElement, DiagramAuthoring, LibraryTypeRequest, PlaceRelationship, ViewPlacement } from './diagramAuthoring'
import LibraryTypeDialog from './components/LibraryTypeDialog'
import { relationshipCommands, relationshipEditStart, type RelationshipStart } from './relationshipAuthoring'
import RelationshipModal from './components/RelationshipModal'
import PartOwnerDialog from './components/PartOwnerDialog'
import { partOwnerChoices } from './partOwnership'
import MoveFileDialog from './components/MoveFileDialog'
import { canMoveToFile, moveFileOwners } from './moveFile'
import RequirementsView from './components/RequirementsView'
import SourceView from './components/SourceView'
import SourceRename from './components/SourceRename'
import SourceReferenceDocument from './components/SourceReferenceDocument'
import type { ReferenceSelection } from './components/SourceReferences'
import { VersionHistoryMenu, VersionHistoryModal } from './components/VersionHistory'
import type { SourceLocation } from './sourceIntelligence'
import ModelPanes from './components/ModelPanes'
import DiagramWorkspace from './components/DiagramWorkspace'
import DiagramTabs from './components/DiagramTabs'
import ElementDeletionDialog, { type ElementDeletionSelection } from './components/ElementDeletionDialog'
import UnsavedDot from './components/UnsavedDot'
import Modal from './components/Modal'
import Inspector, { type PropertiesPlacement } from './components/Inspector'
import CommandPalette, { type PaletteCommand } from './components/CommandPalette'
import Toasts from './components/Toasts'
import {
  AddConnectionModal,
  AddElementModal,
  AddSatisfyModal,
  ConfirmModal,
  HelpModal,
  ImportModal,
  NewFileModal,
  type ImportFile,
} from './components/modals'

type Theme = 'dark' | 'light'
type PropertiesVisibility = 'idle' | 'automatic' | 'open' | 'closed'

type Snapshot = {
  content: string
  selectedId: string | null
  order: number
  placement?: ViewPlacement
  replay?: { kind: 'rename' | 'project-edit'; token: string } | { kind: 'move-file'; token: string; sourceFile: string; createdFile?: string }
}

const MAX_UNDO = 50
const sidebarStorageKey = 'skyview-sidebar-visible'
const propertiesStorageKey = 'skyview-properties-placement'
const workbenchProject = JSON.stringify([WORKSPACE_ID, PROJECT_ID])
type SavedWorkbenchSession = WorkbenchSession & { projection?: { file: string; revision: string } }
const viewModes: Tab[] = ['diagram', 'split', 'source', 'grid', 'requirements']
const useMacShortcut = /Mac|iPhone|iPad|iPod/.test(navigator.platform)
const showsSource = (tab: Tab) => tab === 'source' || tab === 'split'
const showsDiagram = (tab: Tab) => tab === 'diagram' || tab === 'split'
const readProjectReference = async (file: string, signal: AbortSignal) => file.endsWith('.kerml')
  ? readReferenceSource({ file, library: false, line: 1, column: 1 }, signal)
  : (await getFile(file, signal)).content
const draftNames = (source: boolean, view: boolean) => source && view ? 'source and diagram changes'
  : source ? 'source edits' : 'diagram changes'

type ModalState =
  | { type: 'project-calculation' | 'project-validation'; name: string }
  | { type: 'new-file' }
  | { type: 'add-element'; parent?: string; kind?: string; isDef?: boolean }
  | { type: 'add-connection'; parent?: string; sourcePart?: string }
  | { type: 'add-relationship'; start: RelationshipStart; file: string; revision: string; place?: PlaceRelationship }
  | { type: 'move-part-owner'; id: string; file: string; revision: string }
  | { type: 'move-file'; id: string; file: string; revision: string; qualifiedName: string }
  | { type: 'rename-element'; id: string; name: string; qualifiedName: string; file: string; revision: string }
  | { type: 'add-satisfy'; requirement?: string; parent?: string }
  | ({ type: 'confirm-delete-element' } & ElementDeletionSelection)
  | { type: 'confirm-delete-file'; name: string; revision: string }
  | { type: 'confirm-open-file'; name: string; view: string | null; element?: string; newTab: boolean; showDiagram: boolean; edits: string }
  | { type: 'confirm-source-navigation'; target: SourceLocation }
  | { type: 'choose-part-diagram'; name: string; diagrams: SharedView[] }
  | { type: 'import'; files?: ImportFile[] }
  | { type: 'history' }
  | { type: 'add-library-type'; request: LibraryTypeRequest; revision: string; file: string }
  | { type: 'help' }
  | { type: 'engineering-overview' | 'assistance-settings' }
  | { type: 'about' }
  | null

export default function App() {
  const { about, unavailable: aboutUnavailable } = useAbout()
  const practiceWindow = selectedPracticeLesson()
  const [practiceAuthoring, setPracticeAuthoring] = useState<PracticeAuthoring>()
  const [guide, setGuide] = useState<string>()
  const openGuide = useCallback((topic = gettingStartedTopic) => setGuide(topic), [])
  const tour = useGuidedTour(about ? about.mode + '/' + about.account : undefined)
  const [standards, setStandards] = useState<StandardsIdentity | null>()
  const [standardsUpdates, setStandardsUpdates] = useState<ReleaseUpdates>()
  const projectSettings = useRef<{ openSettings: (trigger?: HTMLElement) => void; duplicateExample: () => void }>(null)
  const standardsProblem = standards === null ? 'Could not read the checker status. Check the SkyView server connection.'
    : standards?.state === 'unavailable' ? standards.error || 'Check the standards installation on the SkyView host.' : undefined
  const [waitForReferences, setWaitForReferences] = useState(() => localStorage.getItem('skyview-wait-for-reference-index') === 'true')
  useEffect(() => { localStorage.setItem('skyview-wait-for-reference-index', String(waitForReferences)) }, [waitForReferences])
  const [referenceDocument, setReferenceDocument] = useState<SourceLocation>()
  const [referenceSelection, setReferenceSelection] = useState<ReferenceSelection>()
  const [files, setFiles] = useState<FileInfo[]>([])
  const [projectSourceRevision, setProjectSourceRevision] = useState<string>()
  const [librarySnapshot, setLibrarySnapshot] = useState<{ revision: string; library: RealizationLibrary }>()
  const libraryRevision = projectSourceRevision ?? 'initial'
  useEffect(() => {
    if (!PROJECT_ID) return
    const request = new AbortController()
    void getProjectMethodology(PROJECT_ID, request.signal).then(result => {
      const library = result.realizationLibrary
      if (!request.signal.aborted) setLibrarySnapshot(library ? { revision: libraryRevision, library } : undefined)
    }).catch(() => {
      if (!request.signal.aborted) setLibrarySnapshot(undefined)
    })
    return () => request.abort()
  }, [libraryRevision])
  const realizationLibrary = librarySnapshot?.revision === libraryRevision ? librarySnapshot.library : undefined
  const [projectIndex, setProjectIndex] = useState<ProjectIndexProgress>()
  const [sourceIndexEpoch, setSourceIndexEpoch] = useState(0)
  const [file, setFile] = useState<FileResponse | null>(null)
  const [sourceDiskChange, setSourceDiskChange] = useState<{ file: FileResponse; kind: 'changed' | 'missing' }>()
  const diskChange = sourceDiskChange && sourceDiskChange.file === file ? sourceDiskChange.kind : undefined
  const fileUnavailable = diskChange === 'missing'
  const openDiskChange = useRef(diskChange)
  openDiskChange.current = diskChange
  const lastReferenceRevision = useRef<{ name: string; revision: string } | undefined>(undefined)
  useEffect(() => {
    const previous = lastReferenceRevision.current
    if (file && previous?.name === file.name && previous.revision !== file.revision) setReferenceSelection(undefined)
    lastReferenceRevision.current = file ?? undefined
  }, [file])
  const [loading, setLoading] = useState(true)
  const [openingFile, setOpeningFile] = useState<string>()
  const [session] = useState(() => {
    const saved = history.state?.skyviewWorkbench as SavedWorkbenchSession | undefined
    return saved?.project === workbenchProject && viewModes.includes(saved.mode) && Array.isArray(saved.tabs?.kept)
      ? saved : undefined
  })
  const [recentProject] = useState(() => {
    const route = new URLSearchParams(location.search)
    if (!PROJECT_ID || session || ['file', 'view', 'scope'].some(key => route.has(key))) return
    return recentProjectLocation(workbenchProject)
  })
  const initialLocalMode = useRef<boolean | undefined>(undefined)
  if (initialLocalMode.current === undefined && (about || aboutUnavailable)) {
    initialLocalMode.current = about?.mode === 'single-user'
  }
  const waitingForLocalMode = !!recentProject && initialLocalMode.current === undefined
  const workbenchLocation = initialLocalMode.current ? recentProject : undefined
  const startupFileList = useRef<ReturnType<typeof listProjectFiles> | undefined>(undefined)
  const [tab, setActiveTab] = useState<Tab>(session?.mode ?? 'diagram')
  const [sidebarTab, setSidebarTab] = useState<NavigatorPanel>('projects')
  const previousNavigator = useRef<Exclude<NavigatorPanel, 'properties'>>('projects')
  const openPanel = useCallback((panel: NavigatorPanel) => {
    if (panel !== 'properties') previousNavigator.current = panel
    setSidebarTab(panel)
  }, [])
  const closePropertiesTab = useCallback(() => {
    setSidebarTab(panel => panel === 'properties' ? previousNavigator.current : panel)
  }, [])
  const [sidebarVisible, setSidebarVisible] = useState(() => localStorage.getItem(sidebarStorageKey) !== 'false')
  const openProjectSettings = (trigger: HTMLElement) => {
    openPanel('projects')
    setSidebarVisible(true)
    projectSettings.current?.openSettings(trigger)
  }
  const sidebarLabel = sidebarVisible ? 'Hide sidebar' : 'Show sidebar'
  useEffect(() => {
    localStorage.setItem(sidebarStorageKey, String(sidebarVisible))
  }, [sidebarVisible])
  const toggleSidebar = useCallback(() => {
    if (document.getElementById('workbench-sidebar')?.contains(document.activeElement)) {
      document.getElementById('sidebar-toggle')?.focus()
    }
    setSidebarVisible(visible => !visible)
  }, [])
  const [settingsPage, setSettingsPage] = useState<SettingsPage>('colours')
  const [diagramView, setDiagramView] = useState<string | null>(() => new URLSearchParams(location.search).get('view'))
  const [scopeRequest, setScopeRequest] = useState<{ element: string }>()
  const [modelTabs, setModelTabs] = useState<ModelTabs>(session?.tabs ?? { kept: [] })
  const [diagramVisible, setDiagramVisible] = useState(false)
  const [diagramElementIds, setDiagramElementIds] = useState<ReadonlySet<string>>()
  const currentDiagramKey = diagramVisible && file ? diagramTabKey(file.name, diagramView, scopeRequest?.element) : null
  const scopeStorageKey = file && about?.account
    ? `skyview-model-scope:${JSON.stringify([about.mode, about.account, WORKSPACE_ID, PROJECT_ID, file.name])}`
    : undefined
  const openModelTabs = modelTabs.preview ? [...modelTabs.kept, modelTabs.preview] : modelTabs.kept
  const [layoutDrafts, setLayoutDrafts] = useState<Record<string, LayoutDraft>>({})
  const [layoutHistories, setLayoutHistories] = useState<Record<string, ViewHistories>>({})
  const [placementHistories, setPlacementHistories] = useState<Record<string, Record<string, PlacementHistory>>>({})
  const [placementRevision, setPlacementRevision] = useState(0)
  const updatePlacementHistory = useCallback((name: string, scope: string, update: (history: PlacementHistory) => PlacementHistory) => {
    setPlacementHistories(histories => {
      const scopes = histories[name] ?? {}
      return { ...histories, [name]: { ...scopes, [scope]: update(scopes[scope] ?? emptyMoves) } }
    })
  }, [])
  const [layoutSaving, setLayoutSaving] = useState(false)
  const [sourceEditorRevision, setSourceEditorRevision] = useState(0)
  const [coverageView, setCoverageView] = useState<{ file: string; open: boolean; highlight: boolean }>()
  const modelViews = useModelViews(file?.name, true, sourceEditorRevision)
  const invalidateModelViews = modelViews.invalidate
  const waitForViewDrafts = modelViews.waitForDrafts
  const refreshSavedViews = modelViews.refreshSaved
  const currentLayout = file ? layoutDrafts[file.name] : undefined
  const diagramChoices = currentLayout?.config.views ?? modelViews.data?.config.views
  useEffect(() => {
    if (!file || !diagramChoices) return
    const titles = new Map(diagramChoices.map(view => [view.id, view.title]))
    setModelTabs(tabs => {
      const updateTitle = (item: DiagramTab) => {
        const title = item.file === file.name && item.view ? titles.get(item.view) : undefined
        return title && title !== item.title ? { ...item, title } : item
      }
      const kept = tabs.kept.map(updateTitle)
      const preview = tabs.preview && updateTitle(tabs.preview)
      return preview !== tabs.preview || kept.some((item, index) => item !== tabs.kept[index]) ? { kept, preview } : tabs
    })
  }, [file?.name, diagramChoices, modelTabs])
  const updateLayouts = useCallback((update: (config: ViewConfig) => ViewConfig, revision = file?.revision) => {
    if (!file || !modelViews.data || !revision) return
    const { name } = file
    const catalog = modelViews.data
    setLayoutDrafts(drafts => {
      const base = drafts[name]?.base ?? catalog
      const config = update(drafts[name]?.config ?? base.config)
      const next = { ...drafts }
      if (JSON.stringify(config) === JSON.stringify(base.config)) delete next[name]
      else next[name] = { base, config, revision }
      return next
    })
  }, [file, modelViews.data])
  const applyAuthoredPlacement = useCallback((view: SharedView, revision: string) => {
    updateLayouts(config => ({ ...config, views: config.views.map(item => item.id === view.id ? view : item) }), revision)
  }, [updateLayouts])
  const acceptLayouts = (name: string, saved: ModelViews) => {
    modelViews.publish(name, saved)
    setLayoutDrafts(drafts => {
      const next = { ...drafts }
      delete next[name]
      return next
    })
    void refreshFiles()
  }
  const currentFile = useRef(file)
  currentFile.current = file
  const openSequence = useRef(0)
  const resumedView = useRef<{ file: string; view: string } | undefined>(undefined)
  const chooseDiagramView = useCallback((view: string | null, name = currentFile.current?.name,
    { scope, title, replaceKey, visible = true, newTab = false }: {
      scope?: string; title?: string; replaceKey?: string; visible?: boolean; newTab?: boolean
    } = {}) => {
    const key = name && visible ? diagramTabKey(name, view, scope) : null
    setDiagramView(view)
    setDiagramVisible(Boolean(key))
    setScopeRequest(scope ? { element: scope } : undefined)
    if (key && name) {
      const label = title || (view === '' ? 'New saved view' : view === ACTION_FLOW_VIEW ? 'Action flow'
        : view || name.split('/').at(-1) || name)
      setModelTabs(tabs => openModelTab(tabs, { key, file: name, view, scope, title: label }, newTab, replaceKey))
    }
    const page = new URL(location.href)
    if (name) page.searchParams.set('file', name)
    else page.searchParams.delete('file')
    if (view) page.searchParams.set('view', view)
    else page.searchParams.delete('view')
    if (scope) page.searchParams.set('scope', scope)
    else page.searchParams.delete('scope')
    history.replaceState(history.state, '', page)
  }, [])
  const keepModelTab = useCallback((item: DiagramTab) => {
    setModelTabs(tabs => openModelTab(tabs, item, true))
  }, [])
  useEffect(() => {
    if (loading || !file) return
    const saved: SavedWorkbenchSession = {
      project: workbenchProject, mode: tab, tabs: modelTabs, closedFile: diagramVisible ? undefined : file.name,
      projection: file.projectionRevision ? { file: file.name, revision: file.projectionRevision } : undefined,
    }
    history.replaceState({ ...history.state, skyviewWorkbench: saved }, '')
    if (about?.mode === 'single-user' && PROJECT_ID && (diagramVisible || !showsDiagram(tab))) {
      rememberProjectLocation(workbenchProject, {
        file: file.name, mode: tab, view: diagramView || undefined, scope: scopeRequest?.element,
      })
    }
  }, [about?.mode, loading, file?.name, file?.projectionRevision, tab, modelTabs, diagramVisible, diagramView, scopeRequest?.element])
  useEffect(() => {
    const restored = resumedView.current
    if (!restored || !diagramChoices || restored.file !== file?.name || restored.view !== diagramView) return
    resumedView.current = undefined
    if (!diagramChoices.some(item => item.id === restored.view)) {
      chooseDiagramView(null, restored.file, { replaceKey: currentDiagramKey ?? undefined })
    }
  }, [chooseDiagramView, currentDiagramKey, diagramChoices, diagramView, file?.name])
  const [settingsHost, setSettingsHost] = useState<HTMLDivElement | null>(null)
  const [workspaceHost, setWorkspaceHost] = useState<HTMLDivElement | null>(null)
  const [palette, setPalette] = useState<ProjectPalette | null>(null)
  const [paletteDraft, setPaletteDraft] = useState<ProjectPalette['colours']>()
  const palettePreview = useMemo(() => paletteDraft && JSON.stringify({ version: 1, colours: paletteDraft }), [paletteDraft])
  const [paletteError, setPaletteError] = useState('')
  const [paletteDirty, setPaletteDirty] = useState(false)
  useEffect(() => {
    if (!PROJECT_ID) return
    let active = true
    getProjectPalette().then(value => { if (active) setPalette(value) })
      .catch(error => { if (active) setPaletteError(String(error.message ?? error)) })
    return () => { active = false }
  }, [])
  useEffect(() => {
    if (!paletteDirty) return
    const protect = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = '' }
    window.addEventListener('beforeunload', protect)
    return () => window.removeEventListener('beforeunload', protect)
  }, [paletteDirty])
  const paletteVariables = useMemo(() => Object.fromEntries(palette?.keywords.map(
    entry => [`--keyword-${entry.keyword.replaceAll(' ', '-')}`, entry.stroke],
  ) ?? []) as CSSProperties, [palette])
  const [customActions, setCustomActions] = useState<CustomViewActions | null>(null)
  const [placementActions, setPlacementActions] = useState<MoveHistoryActions | null>(null)
  const openViewSettings = useCallback(() => {
    setSettingsPage('layout')
    openPanel('settings')
    setSidebarVisible(true)
  }, [openPanel])
  const [selectedId, setSelectedId] = useState<string | null>(null)
  const [relationshipEditor, setRelationshipEditor] = useState<{ file: string; revision: string; id: string }>()
  const [propertiesPlacement, setPropertiesPlacement] = useState<PropertiesPlacement>(() => {
    const saved = localStorage.getItem(propertiesStorageKey)
    return saved === 'right' || saved === 'bottom' || saved === 'floating' ? saved : 'left'
  })
  const [propertiesState, setPropertiesState] = useState<PropertiesVisibility>('idle')
  const [sourcePropertiesOpen, setSourcePropertiesOpen] = useState(false)
  const sidebarPropertiesDock = useRef<HTMLDivElement>(null)
  const workbenchSurface = useRef<HTMLDivElement>(null)
  const [propertiesMount] = useState(() => Object.assign(document.createElement('div'), { className: 'inspector-mount' }))
  const propertiesInSidebar = propertiesPlacement === 'left'
  useEffect(() => {
    localStorage.setItem(propertiesStorageKey, propertiesPlacement)
  }, [propertiesPlacement])
  useLayoutEffect(() => {
    // Move one portal container so a change of dock preserves the inspector's draft.
    const destination = propertiesInSidebar ? sidebarPropertiesDock.current : workbenchSurface.current
    const focused = document.activeElement
    if (!destination || propertiesMount.parentElement === destination) return
    destination.append(propertiesMount)
    if (focused instanceof window.HTMLElement && propertiesMount.contains(focused)) focused.focus()
  }, [propertiesInSidebar, propertiesMount])
  useLayoutEffect(() => () => propertiesMount.remove(), [propertiesMount])
  const [sourceFocus, setSourceFocus] = useState<{ id: string } | SavedDiagnosticFocus | null>(null)
  const [jumpLine, setJumpLine] = useState<number | null>(null)
  const [jumpColumn, setJumpColumn] = useState(1)
  const [jumpNonce, setJumpNonce] = useState(0)
  const selectElement = useCallback((id: string | null, showProperties = true) => {
    setSelectedId(id)
    setRelationshipEditor(current => current?.id === id ? current : undefined)
    setPropertiesState(state => {
      if (state === 'closed') return state
      if (!id) return 'idle'
      return state === 'open' ? state : showProperties ? 'automatic' : 'idle'
    })
    if (!id) setSourcePropertiesOpen(false)
    setSourceFocus(id ? { id } : null)
    setJumpLine(null)
  }, [])
  const selectFromSource = useCallback((id: string | null) => {
    setSelectedId(id)
    setRelationshipEditor(current => current?.id === id ? current : undefined)
    setSourceFocus(null)
    if (!id || activeDraft.current.tab === 'source') setPropertiesState(state => state === 'closed' ? state : 'idle')
    if (!id) setSourcePropertiesOpen(false)
  }, [])
  const [theme, setTheme] = useState<Theme>(() => {
    const saved = localStorage.getItem('skyview-workbench-theme')
    return saved === 'dark' ? 'dark' : 'light'
  })
  const [saving, setSaving] = useState(false)
  const [partOwnerPending, setPartOwnerPending] = useState(false)
  const [sourceDirty, setSourceDirty] = useState(false)
  const liveSplit = !EXAMPLE_PROJECT && !diskChange && tab === 'split'
  const splitDraftActive = liveSplit && sourceDirty
  const diagramChangeReview = useDiagramChangeReview(file, splitDraftActive, diagramView)
  const inspectSplitDraft = useCallback((name: string, content: string, revision: string, signal: AbortSignal) =>
    inspectSourceDraft(name, content, revision, signal, palettePreview), [palettePreview, palette?.revision])
  const sourceWasDirty = useRef(false)
  useEffect(() => {
    const preview = modelTabs.preview
    const startedSourceEdit = sourceDirty && !sourceWasDirty.current
    sourceWasDirty.current = sourceDirty
    if (preview && preview.key === currentDiagramKey && (startedSourceEdit || layoutDirty(currentLayout, preview.view))) {
      keepModelTab(preview)
    }
  }, [modelTabs.preview, currentDiagramKey, sourceDirty, currentLayout, keepModelTab])
  const viewDirty = Object.keys(layoutDrafts).length > 0
  const inspectorOpen = propertiesInSidebar ? sidebarTab === 'properties' : tab === 'source' ? sourcePropertiesOpen : propertiesState === 'open' ||
    (propertiesState === 'automatic' && propertiesPlacement !== 'floating')
  const inspectorVisible = inspectorOpen && (!propertiesInSidebar || sidebarVisible)
  const setInspectorOpen = (open: boolean) => {
    if (!open) setRelationshipEditor(undefined)
    if (propertiesInSidebar) {
      if (open) {
        openPanel('properties')
        setSidebarVisible(true)
      } else closePropertiesTab()
    } else if (tab === 'source') setSourcePropertiesOpen(open)
    else setPropertiesState(open ? 'open' : 'closed')
  }
  const moveInspector = (placement: PropertiesPlacement) => {
    setPropertiesPlacement(placement)
    if (placement === 'left') {
      openPanel('properties')
      setSidebarVisible(true)
    } else {
      closePropertiesTab()
      if (tab === 'source') setSourcePropertiesOpen(true)
      else setPropertiesState('open')
    }
  }
  const activeDraft = useRef({ tab, sourceDirty, viewDirty, saving: saving || layoutSaving, loading, selectedId, inspectorVisible })
  activeDraft.current = { tab, sourceDirty, viewDirty, saving: saving || layoutSaving, loading, selectedId, inspectorVisible }
  const activeDiagram = useRef({ view: diagramView, key: currentDiagramKey })
  activeDiagram.current = { view: diagramView, key: currentDiagramKey }
  useEffect(() => {
    if (!sourceDirty && !viewDirty && !saving && !layoutSaving) return
    const protect = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = '' }
    window.addEventListener('beforeunload', protect)
    return () => window.removeEventListener('beforeunload', protect)
  }, [sourceDirty, viewDirty, saving, layoutSaving])
  const setTab = useCallback((next: Tab) => {
    const current = activeDraft.current
    if (current.saving && current.tab !== next) return false
    if (current.sourceDirty && !showsSource(next)) {
      if (current.saving || !window.confirm('Discard unsaved source edits?')) return false
      setSourceDirty(false)
    }
    if (current.tab !== next) {
      setSourcePropertiesOpen(false)
      if (next === 'source') closePropertiesTab()
      setJumpLine(null)
      if (showsSource(next) && current.inspectorVisible && current.selectedId) setSourceFocus({ id: current.selectedId })
    }
    setActiveTab(next)
    return true
  }, [closePropertiesTab])
  const [toasts, setToasts] = useState<Toast[]>([])
  const [modal, setModal] = useState<ModalState>(null)
  const [paletteOpen, setPaletteOpen] = useState(false)
  const [dragActive, setDragActive] = useState(false)
  const [undoStack, setUndoStack] = useState<Snapshot[]>([])
  const [redoStack, setRedoStack] = useState<Snapshot[]>([])
  const dragDepth = useRef(0)
  const toastId = useRef(0)
  const [repositoryAvailable, setRepositoryAvailable] = useState(false)

  const pushToast = useCallback((kind: Toast['kind'], message: string) => {
    const id = ++toastId.current
    setToasts((current) => [...current, { id, kind, message }])
    window.setTimeout(() => {
      setToasts((current) => current.filter((t) => t.id !== id))
    }, 4500)
  }, [])
  const showDiagramNotice = useCallback((message: string) => pushToast('info', message), [pushToast])

  const checkedAutosaves = useRef(new Set<string>())
  useEffect(() => {
    const base = modelViews.data
    if (!file || !base || checkedAutosaves.current.has(file.name)) return
    checkedAutosaves.current.add(file.name)
    if (base.draftError) pushToast('error', base.draftError)
    const config = base.draft
    if (config) setLayoutDrafts(current => current[file.name] ? current : {
      ...current, [file.name]: { base, config, revision: file.revision, recovered: true },
    })
  }, [file, modelViews.data, pushToast])

  const lastDrafts = useRef<Record<string, LayoutDraft>>({})
  const autosaveLayout = modelViews.autosave
  useEffect(() => {
    const previous = lastDrafts.current
    lastDrafts.current = layoutDrafts
    for (const name of new Set([...Object.keys(previous), ...Object.keys(layoutDrafts)])) {
      const draft = layoutDrafts[name]
      if (draft === previous[name] || draft?.recovered) continue
      const state = draft ?? previous[name]
      void autosaveLayout(name, state.revision, state.base.etag, draft?.config).catch(error => {
        if (lastDrafts.current[name] === draft) pushToast('error', `Diagram autosave for ${name} failed. ${error.message}`)
      })
    }
  }, [layoutDrafts, autosaveLayout, pushToast])

  const fileListRequest = useRef(0)
  const observedFiles = useRef<FileInfo[]>([])
  const observedProjectRevision = useRef<string | undefined>(undefined)
  const observedProjectionRevision = useRef<string | undefined>(undefined)
  const pendingProjectionRefresh = useRef(false)
  const refreshFiles = useCallback(async (signal?: AbortSignal) => {
    const request = ++fileListRequest.current
    try {
      // Polling can reuse the watcher inventory. Refreshes after edits read disk directly.
      const { files: next, sourceRevision, projectionRevision, sourceIndex } = await listProjectFiles(signal, { observed: Boolean(signal) })
      if (signal?.aborted || request !== fileListRequest.current) return
      if (projectionRevision) {
        const opened = currentFile.current
        // The catalogue can finish before a slower file GET. Compare against
        // the open snapshot too, even if the last two polls agree.
        if (opened && projectionRevision !== opened.projectionRevision &&
            (opened.projectionRevision || projectionRevision !== observedProjectionRevision.current)) {
          pendingProjectionRefresh.current = true
        }
        observedProjectionRevision.current = projectionRevision
      }
      observedProjectRevision.current = sourceRevision
      const previousFiles = observedFiles.current
      observedFiles.current = next
      setProjectSourceRevision(sourceRevision)
      setProjectIndex(current => {
        if (!current || !sourceIndex) return sourceIndex
        return current.state === sourceIndex.state && current.phase === sourceIndex.phase &&
          current.completed === sourceIndex.completed && current.total === sourceIndex.total &&
          current.failure?.code === sourceIndex.failure?.code &&
          current.failure?.message === sourceIndex.failure?.message ? current : sourceIndex
      })
      setFiles(current => current.length === next.length && current.every((item, index) => {
        const other = next[index]
        return item.name === other.name && item.size === other.size && item.modified === other.modified
      }) ? current : next)
      const opened = currentFile.current
      if (!opened || EXAMPLE_PROJECT) return
      const navigation = openSequence.current
      const currentRequest = () => !signal?.aborted && request === fileListRequest.current &&
        navigation === openSequence.current && opened === currentFile.current
      const canRefreshProjection = () => {
        const { sourceDirty, viewDirty, saving, loading } = activeDraft.current
        return !sourceDirty && !viewDirty && !saving && !loading && !authoringPending.current
      }
      const listed = next.find(item => item.name === opened.name)
      const previous = previousFiles.find(item => item.name === opened.name)
      const metadataChanged = listed && previous && (listed.size !== previous.size || listed.modified !== previous.modified)
      const priorChange = openDiskChange.current
      let sourceOnDiskChanged = false
      // An observed catalogue can lag a rename or restore. Confirm the active path without building a projection.
      if (showsSource(activeDraft.current.tab) || metadataChanged ||
          (listed ? Boolean(priorChange) : priorChange !== 'missing')) {
        const revision = await getFileRevision(opened.name, signal)
        if (!currentRequest()) return
        sourceOnDiskChanged = revision !== opened.revision
        const kind = revision === null ? 'missing' : sourceOnDiskChanged ? 'changed' : undefined
        setSourceDiskChange(current => !kind ? undefined
          : current?.file === opened && current.kind === kind ? current : { file: opened, kind })
        if (revision === null || (sourceOnDiskChanged && showsSource(activeDraft.current.tab))) return
      } else if (priorChange === 'missing') {
        return
      }
      if (signal && !sourceOnDiskChanged && canRefreshProjection()) {
        const catalog = await refreshSavedViews(opened.name, signal, () => currentRequest() && canRefreshProjection())
          .catch(() => undefined)
        if (!currentRequest()) return
        const { view, key } = activeDiagram.current
        if (catalog && key && view && view !== ACTION_FLOW_VIEW && !catalog.config.views.some(item => item.id === view)) {
          chooseDiagramView(null, opened.name, { replaceKey: key })
        }
      }
      if ((!pendingProjectionRefresh.current && !sourceOnDiskChanged) || !canRefreshProjection()) return
      let refreshed: FileResponse
      try {
        refreshed = await getFile(opened.name, signal, projectionRevision)
      } catch (error) {
        if (currentRequest() && error instanceof ApiError && error.status === 404) {
          setSourceDiskChange({ file: opened, kind: 'missing' })
        }
        return
      }
      if (!currentRequest() || !canRefreshProjection()) return
      const sourceChanged = refreshed.revision !== opened.revision
      if (sourceChanged && showsSource(activeDraft.current.tab)) {
        setSourceDiskChange({ file: opened, kind: 'changed' })
        return
      }
      pendingProjectionRefresh.current = false
      if (!sourceChanged && refreshed.projectionRevision && refreshed.projectionRevision === opened.projectionRevision) return
      const selected = activeDraft.current.selectedId
      if (selected && !byId(refreshed.model, selected)) selectElement(null)
      setFile(refreshed)
      if (sourceChanged) {
        setUndoStack([])
        setRedoStack([])
        setSourceEditorRevision(value => value + 1)
      }
    } catch {
      /* the workspace may be briefly unavailable */
    }
  }, [chooseDiagramView, refreshSavedViews, selectElement])
  useDirectoryRefresh(refreshFiles, !!PROJECT_ID && (!EXAMPLE_PROJECT || showsSource(tab)))

  const reopenRepository = async () => {
    const url = new URL(location.href)
    const explicitFile = url.searchParams.get('file')
    if (explicitFile) {
      const currentFiles = await listFiles().catch(() => undefined)
      if (currentFiles && !currentFiles.some(file => file.name === explicitFile)) {
        for (const key of ['file', 'view', 'scope']) url.searchParams.delete(key)
        history.replaceState(null, '', url)
      }
    }
    // Reopen from the new branch so Code, diagrams, colours, history and the project tree all use the same revision.
    location.reload()
  }

  const retryIndex = async () => {
    try {
      await retryProjectSourceIndex()
      setSourceIndexEpoch(value => value + 1)
      await refreshFiles()
      pushToast('info', 'Source index check queued.')
      return true
    } catch (error) {
      pushToast('error', error instanceof Error ? error.message : String(error))
      return false
    }
  }

  const reloadOpenSource = async () => {
    const opened = currentFile.current
    const canReload = () => {
      const { sourceDirty, viewDirty, saving } = activeDraft.current
      return !sourceDirty && !viewDirty && !saving && openDiskChange.current === 'changed'
    }
    if (!opened || !canReload() || loading) return
    const request = ++openSequence.current
    try {
      const saved = await getFile(opened.name)
      if (request !== openSequence.current || opened !== currentFile.current || !canReload()) return
      const selected = activeDraft.current.selectedId
      if (selected && !byId(saved.model, selected)) selectElement(null)
      setFile(saved)
      setUndoStack([])
      setRedoStack([])
      setSourceEditorRevision(value => value + 1)
      setSourceDiskChange(undefined)
    } catch (error) {
      if (request !== openSequence.current || opened !== currentFile.current) return
      pushToast('error', error instanceof Error ? error.message : String(error))
      void refreshFiles()
    }
  }

  const invalidateEditedViews = useCallback((owners: string[] | undefined) => {
    if (!owners?.length) return
    for (const owner of owners) {
      invalidateModelViews(owner)
      checkedAutosaves.current.delete(owner)
    }
    setLayoutHistories(current => {
      const next = { ...current }
      for (const owner of owners) delete next[owner]
      return next
    })
  }, [invalidateModelViews])

  const invalidatePartOwnership = useCallback((name: string, owners?: string[]) => {
    invalidateFileNavigationReads()
    invalidateEditedViews(owners)
    setPlacementHistories(current => {
      const next = { ...current }
      for (const owner of [name, ...(owners ?? [])]) delete next[owner]
      return next
    })
    setPlacementRevision(current => current + 1)
  }, [invalidateEditedViews])

  const activateMovedFile = useCallback((result: FileResponse, priorFile: string, removedFile?: string) => {
    ++openSequence.current
    invalidatePartOwnership(priorFile, [result.name, ...(result.affectedViewFiles ?? [])])
    const moved = byId(result.model, result.movedElementId)
    const scope = moved && diagramScopes(result.model).find(element => element.id === moved.parentId)
    setFile(result)
    setSourceDirty(false)
    setSourceDiskChange(undefined)
    setSourceEditorRevision(revision => revision + 1)
    if (removedFile) setModelTabs(tabs => ({
      kept: tabs.kept.filter(item => item.file !== removedFile),
      preview: tabs.preview?.file === removedFile ? undefined : tabs.preview,
    }))
    chooseDiagramView(null, result.name, { scope: scope?.id, title: scope && displayName(scope) })
    selectElement(moved?.id ?? null)
  }, [chooseDiagramView, invalidatePartOwnership, selectElement])

  const recordUndo = useCallback((content: string, selected: string | null, details?: Pick<Snapshot, 'placement' | 'replay'>) => {
    const snapshot = { content, selectedId: selected, order: performance.now(), ...details }
    setUndoStack((current) => [...current.slice(-(MAX_UNDO - 1)), snapshot])
    setRedoStack([])
  }, [])

  const loadFile = useCallback(async (name: string, view: string | null = null, element?: string, newTab = false, showDiagram = false) => {
    const request = ++openSequence.current
    const existing = currentFile.current
    const changingModel = existing?.name !== name
    setLoading(changingModel)
    setOpeningFile(changingModel ? name : undefined)
    try {
      const doc = changingModel ? await getFileForNavigation(name, existing?.projectionRevision) : existing
      if (request !== openSequence.current) return false
      if (changingModel) {
        setFile(doc)
        setUndoStack([])
        setRedoStack([])
      }
      if (changingModel || element) selectElement(element ?? null)
      setJumpLine(null)
      if (changingModel) {
        setSourceDirty(false)
        setSourcePropertiesOpen(false)
      }
      const scope = view === null ? element : undefined
      chooseDiagramView(view, name, { scope, title: scope && doc ? displayName(byId(doc.model, scope)) : undefined, newTab })
      if (showDiagram && !showsDiagram(activeDraft.current.tab)) {
        setSourceDirty(false)
        setActiveTab('diagram')
      }
      return doc
    } catch (err) {
      if (request === openSequence.current) pushToast('error', err instanceof Error ? err.message : String(err))
      return false
    } finally {
      if (request === openSequence.current) {
        setOpeningFile(undefined)
        setLoading(false)
      }
    }
  }, [chooseDiagramView, pushToast, selectElement])

  const openSourceLocation = async (target: SourceLocation) => {
    const preview = modelTabs.preview
    const diagramToKeep = preview && target.file !== currentFile.current?.name && showsDiagram(activeDraft.current.tab) &&
      preview.key === currentDiagramKey && preview.view && preview.view !== ACTION_FLOW_VIEW ? preview : undefined
    if (!await loadFile(target.file)) return
    if (diagramToKeep) keepModelTab(diagramToKeep)
    if (activeDraft.current.tab !== 'split') closePropertiesTab()
    setActiveTab(tab => tab === 'split' ? 'split' : 'source')
    setSourceFocus(null)
    setJumpLine(target.line)
    setJumpColumn(target.column)
    setJumpNonce(n => n + 1)
  }

  const requestSourceLocation = (target: SourceLocation) => {
    if (target.artifact || target.library || target.file.endsWith('.kerml')) {
      setReferenceDocument(target)
      return
    }
    if (activeDraft.current.saving) return
    if (activeDraft.current.sourceDirty) {
      setModal({ type: 'confirm-source-navigation', target })
    } else {
      void openSourceLocation(target)
    }
  }

  useEffect(() => {
    const route = new URLSearchParams(location.search)
    const requested = route.get('file')
    const projection = session?.projection
    const hint = projection?.file === requested && typeof projection?.revision === 'string' &&
      /^[0-9a-f]{64}$/.test(projection.revision) ? projection.revision : undefined
    // The explicit route can open through the file GET while the catalogue is still loading.
    const requestedFile = requested && !waitingForLocalMode ? getFileForNavigation(requested, hint) : undefined
    const catalogRequest = fileListRequest.current
    const initialFiles = startupFileList.current ??= listProjectFiles(undefined, { observed: true })
    if (waitingForLocalMode) {
      void initialFiles.catch(() => {})
      return
    }
    let cancelled = false
    const startupRequest = openSequence.current
    const isCurrent = () => !cancelled && startupRequest === openSequence.current
    const pruneTabs = (available: (name: string) => boolean) => setModelTabs(tabs => ({
      kept: tabs.kept.filter(item => available(item.file)),
      preview: tabs.preview && available(tabs.preview.file) ? tabs.preview : undefined,
    }))
    const filesReady = initialFiles.then(result => {
      if (cancelled || catalogRequest !== fileListRequest.current) return result
      const { files, sourceRevision, projectionRevision, sourceIndex } = result
      setFiles(files)
      observedFiles.current = files
      if (!observedProjectRevision.current) {
        observedProjectRevision.current = sourceRevision
        setProjectSourceRevision(sourceRevision)
      }
      observedProjectionRevision.current ??= projectionRevision
      const opened = currentFile.current
      if (projectionRevision && opened && projectionRevision !== opened.projectionRevision) {
        pendingProjectionRefresh.current = true
      }
      setProjectIndex(sourceIndex)
      if (isCurrent()) {
        const modelNames = new Set(files.map(item => item.name))
        // The file GET decides whether the explicit route's saved tabs remain usable.
        pruneTabs(name => name === requested || modelNames.has(name))
      }
      return result
    })
    // Later catalogue refreshes can recover from an independent startup listing failure.
    if (requestedFile) void filesReady.catch(() => {})
    ;(async () => {
      try {
        const listing = requestedFile ? undefined : await filesReady
        if (!isCurrent()) return
        const restored = workbenchLocation && listing?.files.some(item => item.name === workbenchLocation.file)
          ? workbenchLocation : undefined
        const defaultView = listing?.defaultView
        const openingView = !session && !restored && !route.has('file') && !route.has('view') && !route.has('scope') &&
          defaultView && listing?.files.some(item => item.name === defaultView.file) ? defaultView : undefined
        const name = requested || restored?.file || openingView?.file || listing?.files[0]?.name
        if (!name) return
        const doc = await (requestedFile ?? getFileForNavigation(name, listing?.projectionRevision))
        if (!isCurrent()) return
        setFile(doc)
        const view = route.get('view') ?? restored?.view ?? openingView?.id ?? null
        const rememberedScope = restored?.scope && byId(doc.model, restored.scope) ? restored.scope : undefined
        const scope = !view ? route.get('scope') ?? rememberedScope : undefined
        if (restored) {
          setActiveTab(restored.mode)
          if (view && view !== ACTION_FLOW_VIEW) resumedView.current = { file: doc.name, view }
        }
        chooseDiagramView(view, doc.name, {
          scope, title: scope ? displayName(byId(doc.model, scope)) : undefined,
          visible: session?.closedFile !== doc.name || Boolean(view || scope),
        })
      } catch (err) {
        if (!isCurrent()) return
        if (requested && err instanceof ApiError && err.status === 404) {
          pruneTabs(name => name !== requested)
          pushToast('error', `Requested model ${requested} is not in this workspace`)
        } else {
          pushToast('error', err instanceof Error ? err.message : String(err))
        }
      } finally {
        if (isCurrent()) setLoading(false)
      }
    })()
    return () => {
      cancelled = true
    }
  }, [chooseDiagramView, pushToast, session, waitingForLocalMode, workbenchLocation])

  useEffect(() => {
    document.documentElement.dataset.theme = theme
    localStorage.setItem('skyview-workbench-theme', theme)
  }, [theme])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented) return
      const dialogOpen = Boolean(document.querySelector('[aria-modal="true"]'))
      if ((e.metaKey || e.ctrlKey) && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'k') {
        if (dialogOpen && !paletteOpen) return
        e.preventDefault()
        if (!e.repeat) setPaletteOpen(open => !open)
        return
      }
      if (dialogOpen) return
      const sidebarModifier = useMacShortcut ? e.metaKey && !e.ctrlKey : e.ctrlKey && !e.metaKey
      if (sidebarModifier && !e.altKey && !e.shiftKey && e.key.toLowerCase() === 'b') {
        e.preventDefault()
        if (!e.repeat) toggleSidebar()
        return
      }
      if (e.altKey && ['1', '2', '3', '4'].includes(e.key)) {
        e.preventDefault()
        const tabs: Tab[] = ['grid', 'diagram', 'requirements', 'source']
        setTab(tabs[Number(e.key) - 1])
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [paletteOpen, setTab, toggleSidebar])

  useEffect(() => {
    if (file && selectedId && !byId(file.model, selectedId)) {
      selectElement(null)
    }
  }, [file, selectedId, selectElement])

  const selectedElement = file && selectedId ? byId(file.model, selectedId) : undefined

  const parentFor = useCallback(
    (id?: string | null): string | undefined => {
      if (!file || !id) return undefined
      const el = byId(file.model, id)
      return el && (isContainer(el) || el.kind === 'part') ? el.id : undefined
    },
    [file],
  )

  const connectionParentFor = useCallback(
    (id?: string | null): string | undefined => {
      if (!file || !id) return undefined
      const el = byId(file.model, id)
      if (!el) return undefined
      if (el.kind === 'connection') return el.parentId
      return isContainer(el) ? el.id : el.parentId
    },
    [file],
  )

  const requestOpenFile = useCallback((name: string, view: string | null = null, element?: string, newTab = false, showDiagram = false) => {
    const sameFile = name === file?.name
    const key = diagramTabKey(name, view, view === null ? element : undefined)
    const switchToDiagram = showDiagram && !showsDiagram(activeDraft.current.tab)
    if (sameFile && key === currentDiagramKey && !loading && !switchToDiagram) {
      if (newTab && modelTabs.preview?.key === key) keepModelTab(modelTabs.preview)
      return
    }
    if (saving || layoutSaving) {
      pushToast('info', 'Wait for the current operation to finish before opening another file or view.')
      return
    }
    if (sourceDirty && (!sameFile || switchToDiagram)) {
      setModal({ type: 'confirm-open-file', name, view, element, newTab, showDiagram, edits: 'source edits' })
      return
    }
    void loadFile(name, view, element, newTab, showDiagram)
  }, [file?.name, currentDiagramKey, modelTabs.preview, keepModelTab, loading, saving, layoutSaving, sourceDirty, loadFile, pushToast])

  const openProjectFile = (file: string, line = 1) =>
    requestSourceLocation({ file, artifact: !file.endsWith('.sysml'), library: false, line, column: 1 })

  const openExternalDeclaration = (element: SysmlElement) => {
    if (!element.file || element.file === file?.name) return false
    requestSourceLocation({ file: element.file, library: false, line: element.line, column: element.col })
    return true
  }

  const selectRelatedElement = (id: string) => {
    const element = file && byId(file.model, id)
    if (!element || !openExternalDeclaration(element)) selectElement(id)
  }

  const openElementDiagram = (id: string) => {
    if (!file) return
    const element = byId(file.model, id)
    if (!element || !['part', 'package'].includes(element.kind)) return
    const related = diagramDestinations(file.model, diagramChoices ?? [], id)
    const choices = related.filter(view => diagramTabKey(file.name, view.id) !== currentDiagramKey)
    if (choices.length > 1) setModal({ type: 'choose-part-diagram', name: file.name, diagrams: choices })
    else if (choices[0]) requestOpenFile(file.name, choices[0].id, undefined, true)
    else {
      const type = byId(file.model, element.typeId)
      if (type?.file && type.file !== file.name) {
        requestOpenFile(type.file, null, type.id, true)
        return
      }
      if (related[0]) {
        requestOpenFile(file.name, related[0].id, undefined, true)
        return
      }
      const scopes = new Set(diagramScopes(file.model).map(item => item.id))
      const scope = [id, element.typeId, element.specializesId].find(candidate => candidate && scopes.has(candidate)) ?? id
      requestOpenFile(file.name, null, scope, true)
    }
  }

  const closeDiagrams = async (keys: string[]) => {
    if (saving || layoutSaving || loading) return
    const closing = new Set(keys)
    const remaining = openModelTabs.filter(item => !closing.has(item.key))
    const removed = openModelTabs.filter(item => closing.has(item.key))
    const closingActive = currentDiagramKey !== null && closing.has(currentDiagramKey)
    const previousIndex = openModelTabs.findIndex(item => item.key === currentDiagramKey)
    const next = closingActive ? remaining[Math.min(Math.max(0, previousIndex - 1), remaining.length - 1)] : undefined
    const sourceWillClose = closingActive && next?.file !== file?.name && sourceDirty
    const discardsView = removed.filter(item => layoutDirty(layoutDrafts[item.file], item.view))
    if ((sourceWillClose || discardsView.length) && !window.confirm('Discard unsaved ' + draftNames(sourceWillClose, discardsView.length > 0) + '?')) return
    if (next && !await loadFile(next.file, next.view, next.scope)) return
    if (closingActive && !next) {
      selectElement(null)
      setSourceDirty(false)
      chooseDiagramView(null, file?.name, { visible: false })
    }
    setModelTabs(tabs => ({
      kept: tabs.kept.filter(item => !closing.has(item.key)),
      preview: tabs.preview && !closing.has(tabs.preview.key) ? tabs.preview : undefined,
    }))
    setLayoutHistories(histories => {
      const left = { ...histories }
      for (const { file, view } of discardsView) {
        const stacks = view ? left[file]?.[view] : undefined
        if (!view || !stacks) continue
        const saved = layoutDrafts[file]?.base.config.views.find(item => item.id === view)
        let keep = stacks.undo.length
        while (keep && !sameLayout(stacks.undo[keep - 1].after, saved)) keep--
        const undo = stacks.undo.slice(0, keep)
        left[file] = { ...left[file], [view]: { ...stacks, ...emptyMoves, undo } }
      }
      return left
    })
    setLayoutDrafts(drafts => {
      const left = { ...drafts }
      for (const name of new Set(removed.map(item => item.file))) {
        const draft = left[name]
        if (!draft) continue
        const ids = new Set(removed.filter(item => item.file === name && item.view).map(item => item.view as string))
        if (!ids.size) continue
        const config = discardLayouts(draft.config, draft.base.config, ids)
        if (JSON.stringify(config) === JSON.stringify(draft.base.config)) delete left[name]
        else left[name] = { ...draft, config, recovered: false }
      }
      return left
    })
  }

  const sourceBusy = useCallback(() => {
    if (openDiskChange.current) {
      pushToast('info', 'Check the file on disk before changing the saved model.')
      return true
    }
    if (!activeDraft.current.sourceDirty && !activeDraft.current.saving) return false
    pushToast('info', 'Save or revert the source draft before changing the saved model.')
    return true
  }, [pushToast])

  const handleCreateFile = useCallback(
    async (name: string) => {
      if (activeDraft.current.sourceDirty || activeDraft.current.viewDirty || activeDraft.current.saving) {
        throw new Error('Save or revert the current drafts before opening a new model.')
      }
      const resp = await createFile(name)
      setFile(resp)
      selectElement(null)
      setSourceDirty(false)
      setUndoStack([])
      setRedoStack([])
      chooseDiagramView(null, resp.name)
      setActiveTab('diagram')
      openPanel('projects')
      await refreshFiles()
      pushToast('success', `Created ${name}`)
    },
    [chooseDiagramView, openPanel, pushToast, refreshFiles, selectElement],
  )

  const handleEngineeringPackagesApplied = (updated: FileResponse) => {
    const active = currentFile.current
    const { sourceDirty, viewDirty, saving, loading } = activeDraft.current
    if (active?.name === updated.name && !sourceDirty && !viewDirty && !saving && !loading) {
      setFile(updated)
      setSourceDiskChange(undefined)
      setUndoStack([])
      setRedoStack([])
      setSourceEditorRevision(value => value + 1)
    }
    void refreshFiles()
  }

  const confirmDeleteFile = useCallback(async (name: string, revision: string) => {
    if (file?.name !== name || file.revision !== revision || openDiskChange.current) {
      throw new Error('The saved source changed. Reopen the model before deleting it.')
    }
    await deleteFile(name, revision)
    setModelTabs(tabs => ({
      kept: tabs.kept.filter(item => item.file !== file.name),
      preview: tabs.preview?.file === file.name ? undefined : tabs.preview,
    }))
    setLayoutDrafts(drafts => { const next = { ...drafts }; delete next[file.name]; return next })
    setLayoutHistories(histories => { const next = { ...histories }; delete next[file.name]; return next })
    setPlacementHistories(histories => { const next = { ...histories }; delete next[file.name]; return next })
    checkedAutosaves.current.delete(file.name)
    ++fileListRequest.current
    const fs = await listFiles()
    setFiles(fs)
    if (fs.length > 0) {
      await loadFile(fs[0].name)
    } else {
      setFile(null)
      selectElement(null)
      setSourceDirty(false)
      setUndoStack([])
      setRedoStack([])
      chooseDiagramView(null, '')
    }
    pushToast('success', `Deleted ${file.name}`)
  }, [file, pushToast, chooseDiagramView, loadFile, selectElement])

  const authoringPending = useRef(false)
  const handlePatch = useCallback(
    async (id: string, patch: ElementPatch) => {
      if (!file || authoringPending.current || sourceBusy()) return false
      const before = byId(file.model, id)
      const oldContent = file.content
      const oldSelected = selectedId
      authoringPending.current = true
      setSaving(true)
      try {
        const resp = await patchElement(file.name, patch, file.revision)
        if (resp.revision !== file.revision) recordUndo(oldContent, oldSelected)
        setFile(resp)
        if (!byId(resp.model, id)) {
          if (patch.name && before) {
            const next = resp.model.elements.find(
              (e) => e.name === patch.name && e.parentId === before.parentId,
            )
            selectElement(next?.id ?? null)
          } else {
            selectElement(null)
          }
        }
        void refreshFiles()
        return true
      } catch (err) {
        pushToast('error', err instanceof Error ? err.message : String(err))
        return false
      } finally {
        authoringPending.current = false
        setSaving(false)
      }
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo, sourceBusy, selectElement],
  )

  const handleAddElement: CreateDiagramElement = async (declaration, place) => {
    const before = currentFile.current
    if (!before) return
    if (authoringPending.current || activeDraft.current.sourceDirty || activeDraft.current.saving) {
      throw new Error('Save or revert the source draft before changing the saved model.')
    }
    authoringPending.current = true
    setSaving(true)
    try {
      const result = await addElement(before.name, declaration, before.revision)
      const element = byId(result.model, result.addedElementId)
      const created = element ? { file: result, element } : undefined
      let placement: ViewPlacement | undefined
      if (created) try { placement = place?.(created) } catch (error) {
        pushToast('error', `The element is saved in SysML. ${error instanceof Error ? error.message : String(error)}`)
      }
      recordUndo(before.content, activeDraft.current.selectedId, { placement })
      if (placement) applyAuthoredPlacement(placement.after, result.revision)
      setFile(result)
      if (element && !declaration.targetId) selectElement(element.id)
      void refreshFiles()
      pushToast('success', element
        ? `Added ${displayName(element)}${result.addedRelationshipId ? ' and its relationship' : ''}` : 'Element added')
      return created
    } finally {
      authoringPending.current = false
      setSaving(false)
    }
  }
  const createFromDiagram: CreateDiagramElement = async (declaration, place) => {
    try { return await handleAddElement(declaration, place) }
    catch (error) { pushToast('error', error instanceof Error ? error.message : String(error)) }
  }

  const handleAddConnection = useCallback(
    async (conn: NewConnection) => {
      if (!file) return
      if (activeDraft.current.sourceDirty || activeDraft.current.saving) {
        throw new Error('Save or revert the source draft before changing the saved model.')
      }
      const oldContent = file.content
      const oldSelected = selectedId
      const resp = await addConnection(file.name, conn, file.revision)
      recordUndo(oldContent, oldSelected)
      setFile(resp)
      const created = byId(resp.model, resp.addedElementId)
      if (created) selectElement(created.id)
      await refreshFiles()
      pushToast('success', 'Connection added')
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo, selectElement],
  )

  const pendingConnection = useRef(false)
  const connectFromDiagram = useCallback<AddDiagramConnection>(async connection => {
    if (pendingConnection.current || sourceBusy()) return
    const before = currentFile.current
    if (!before) return
    pendingConnection.current = true
    setSaving(true)
    try {
      const result = await addPortConnection(before.name, before.revision, connection)
      recordUndo(before.content, selectedId)
      setFile(result)
      const created = byId(result.model, result.addedElementId)
      if (created) selectElement(created.id)
      void refreshFiles()
      pushToast('success', 'Connection saved in SysML')
      return created
    } catch (error) {
      pushToast('error', error instanceof Error ? error.message : String(error))
    } finally {
      pendingConnection.current = false
      setSaving(false)
    }
  }, [sourceBusy, recordUndo, selectedId, selectElement, refreshFiles, pushToast])

  const handleAddRelationship = async (change: NewRelationship, targetFile: string, revision: string,
    place?: PlaceRelationship, exposeEndpoints?: boolean) => {
    const before = currentFile.current
    if (!before || before.name !== targetFile || before.revision !== revision || sourceBusy() ||
        authoringPending.current || pendingConnection.current) {
      throw new Error('The active model changed. Reopen this relationship form before saving.')
    }
    authoringPending.current = true
    setSaving(true)
    try {
      const result = await addRelationship(before.name, change, before.revision)
      const created = byId(result.model, result.addedElementId)
      let placement: ViewPlacement | undefined
      if (created) try { placement = place?.({ file: result, element: created }, exposeEndpoints) } catch (reason) {
        pushToast('error', `Relationship saved in SysML. ${reason instanceof Error ? reason.message : String(reason)}`)
      }
      recordUndo(before.content, activeDraft.current.selectedId, { placement })
      if (placement) applyAuthoredPlacement(placement.after, result.revision)
      setFile(result)
      if (created) selectElement(created.id)
      void refreshFiles()
      pushToast('success', 'Relationship saved in SysML')
    } finally {
      authoringPending.current = false
      setSaving(false)
    }
  }

  const handleRetargetRelationship = async (change: NewRelationship, relation: SysmlElement, targetFile: string, revision: string) => {
    const before = currentFile.current
    if (!before || before.name !== targetFile || before.revision !== revision || sourceBusy() || layoutSaving ||
        authoringPending.current || pendingConnection.current) {
      throw new Error('The active model changed. Reopen this relationship form before saving.')
    }
    if (activeDraft.current.viewDirty) {
      throw new Error('Save or discard diagram edits before changing relationship endpoints.')
    }
    authoringPending.current = true
    setSaving(true)
    try {
      await waitForViewDrafts()
      const result = await retargetRelationship(before.name, relation.id, change, before.revision)
      if (result.revision === before.revision) return
      recordUndo(before.content, activeDraft.current.selectedId, result.projectEditToken
        ? { replay: { kind: 'project-edit', token: result.projectEditToken } } : undefined)
      invalidateEditedViews(result.affectedViewFiles)
      setFile(result)
      selectElement(relation.id)
      void refreshFiles()
      pushToast('success', result.affectedViewFiles?.length
        ? 'Relationship endpoints and saved diagrams updated' : 'Relationship endpoints saved in SysML')
    } finally {
      authoringPending.current = false
      setSaving(false)
    }
  }

  const handleMovePartOwner = async (id: string, parentId: string, targetFile: string, revision: string) => {
    const before = currentFile.current
    if (!before || before.name !== targetFile || before.revision !== revision || sourceBusy() || layoutSaving || loading ||
        authoringPending.current || pendingConnection.current) {
      throw new Error('The active model changed. Reopen the part before moving it.')
    }
    if (activeDraft.current.viewDirty) throw new Error('Save or discard diagram edits before moving the part to another owner.')
    const choices = partOwnerChoices(before, id)
    if (!choices || !(choices.out?.id === parentId || choices.into.some(owner => owner.id === parentId))) {
      throw new Error('Choose a sibling part or move out to the surrounding owner.')
    }
    authoringPending.current = true
    setSaving(true)
    setPartOwnerPending(true)
    try {
      await Promise.all([waitForViewDrafts(), waitForModelLayout(before.name)])
      const result = await movePartOwner(before.name, id, parentId, before.revision)
      if (result.revision === before.revision) return
      if (result.projectEditToken) recordUndo(before.content, id, {
        replay: { kind: 'project-edit', token: result.projectEditToken },
      })
      else { setUndoStack([]); setRedoStack([]) }
      invalidatePartOwnership(before.name, result.affectedViewFiles)
      setFile(result)
      selectElement(result.movedElementId ?? null)
      void refreshFiles()
      pushToast('success', 'Part ownership updated in SysML')
    } finally {
      authoringPending.current = false
      setSaving(false)
      setPartOwnerPending(false)
    }
  }

  const handleAddSatisfy = useCallback(
    async (link: NewSatisfy) => {
      if (!file) return
      if (activeDraft.current.sourceDirty || activeDraft.current.saving) {
        throw new Error('Save or revert the source draft before changing the saved model.')
      }
      const oldContent = file.content
      const oldSelected = selectedId
      const resp = await addSatisfy(file.name, link, file.revision)
      recordUndo(oldContent, oldSelected)
      setFile(resp)
      const created = [...resp.model.elements]
        .reverse()
        .find((e) => e.kind === 'satisfy' && e.parentId === link.parent)
      if (created) selectElement(created.id)
      await refreshFiles()
      pushToast('success', 'Satisfy link added')
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo, selectElement],
  )

  const confirmDeleteElement = useCallback(
    async (id: string) => {
      if (!file) return
      if (authoringPending.current || activeDraft.current.sourceDirty || activeDraft.current.saving) {
        throw new Error('Save or revert the source draft before changing the saved model.')
      }
      const target = byId(file.model, id)
      const deletingRelationship = !!target && isRelationship(target)
      if (deletingRelationship && activeDraft.current.viewDirty) {
        throw new Error('Save or discard diagram edits before deleting the relationship.')
      }
      const oldContent = file.content
      const oldSelected = selectedId
      authoringPending.current = true
      setSaving(true)
      try {
        if (deletingRelationship) await waitForViewDrafts()
        const resp = await deleteElement(file.name, id, file.revision)
        recordUndo(oldContent, oldSelected, resp.projectEditToken
          ? { replay: { kind: 'project-edit', token: resp.projectEditToken } } : undefined)
        invalidateEditedViews(resp.affectedViewFiles)
        setFile(resp)
        selectElement(null)
        await refreshFiles()
        pushToast('success', 'Element deleted')
      } finally {
        authoringPending.current = false
        setSaving(false)
      }
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo, selectElement, waitForViewDrafts, invalidateEditedViews],
  )

  const handleSaveSource = useCallback(
    async (content: string) => {
      if (!file || openDiskChange.current === 'missing') throw new Error('File unavailable on disk')
      const oldContent = file.content
      const oldSelected = selectedId
      setSaving(true)
      try {
        const resp = await saveFile(file.name, content, file.revision)
        recordUndo(oldContent, oldSelected)
        setFile(resp)
        void refreshFiles()
        const errors = resp.diagnostics.filter((d) => d.severity === 'error').length
        const warnings = resp.diagnostics.filter((d) => d.severity === 'warning').length
        if (errors) pushToast('error', `Saved with ${plural(errors, 'error')}`)
        else if (warnings) pushToast('info', `Saved with ${plural(warnings, 'warning')}`)
        else pushToast('success', 'Source saved')
      } catch (err) {
        pushToast('error', err instanceof Error ? err.message : String(err))
        void refreshFiles()
        throw err
      } finally {
        setSaving(false)
      }
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo],
  )

  const checkProjectRename = (name: string, revision: string) => {
    const before = currentFile.current
    if (!before || before.name !== name || before.revision !== revision ||
        activeDraft.current.sourceDirty || activeDraft.current.viewDirty || activeDraft.current.saving ||
        layoutSaving || authoringPending.current || pendingConnection.current) {
      throw new Error('Save or revert other edits before applying the project rename.')
    }
    return before
  }

  const applyProjectRename = async (name: string, revision: string, token: string, location?: { line: number; column: number }) => {
    const before = checkProjectRename(name, revision)
    authoringPending.current = true
    setSaving(true)
    try {
      const renamed = await applySourceRename(name, token)
      if (renamed.renameUndoToken) recordUndo(before.content, activeDraft.current.selectedId, {
        replay: { kind: 'rename', token: renamed.renameUndoToken },
      })
      else { setUndoStack([]); setRedoStack([]) }
      invalidateModelViews(name)
      setFile(renamed)
      selectElement(renamed.renamedElementId ?? null)
      if (location) {
        setJumpLine(location.line)
        setJumpColumn(location.column)
        setJumpNonce(nonce => nonce + 1)
      }
      setSourceEditorRevision(revision => revision + 1)
      void refreshFiles()
      pushToast('success', 'Renamed symbol across the project')
    } finally {
      authoringPending.current = false
      setSaving(false)
    }
  }

  const openProjectRename = (id: string) => {
    if (!file || EXAMPLE_PROJECT || sourceBusy()) return
    const element = file.model.elements.find(item => item.id === id && !item.implicit && (!item.file || item.file === file.name))
    if (!element || element.spans.name.end <= element.spans.name.start) return
    const { start, end } = element.spans.name
    const name = new TextDecoder().decode(new TextEncoder().encode(file.content).subarray(start, end))
    setModal({ type: 'rename-element', id, name, qualifiedName: element.qname, file: file.name, revision: file.revision })
  }

  const checkFileMove = (name: string, revision: string, id: string) => {
    const before = currentFile.current
    if (!before || before.name !== name || before.revision !== revision || loading ||
        !canMoveToFile(byId(before.model, id), name, moveFileOwners(before.model))) {
      throw new Error('The active model changed. Reopen Move to file to select a destination again.')
    }
    if (activeDraft.current.sourceDirty || activeDraft.current.viewDirty || activeDraft.current.saving ||
        paletteDirty || layoutSaving || authoringPending.current || pendingConnection.current) {
      throw new Error('Save or discard pending workbench edits before moving this declaration.')
    }
    return before
  }

  const openFileMove = (id: string, fromFile?: string) => {
    if (!file || EXAMPLE_PROJECT || !PROJECT_ID || PROJECT_ID === 'workspace') return
    const show = (source: FileResponse) => {
      const element = source.model.elements.find(item => item.id === id)
      if (canMoveToFile(element, source.name, moveFileOwners(source.model))) {
        setModal({ type: 'move-file', id, file: source.name, revision: source.revision, qualifiedName: element.qname })
      } else pushToast('info', 'This declaration is no longer available to move.')
    }
    if (fromFile && fromFile !== file.name) {
      if (activeDraft.current.sourceDirty || activeDraft.current.viewDirty || activeDraft.current.saving ||
          paletteDirty || layoutSaving || authoringPending.current || pendingConnection.current || loading) {
        pushToast('info', 'Save or discard pending workbench edits before moving this declaration.')
        return
      }
      void loadFile(fromFile, null, id).then(source => { if (source) show(source) })
    } else {
      try { checkFileMove(file.name, file.revision, id); show(file) }
      catch (error) { pushToast('info', error instanceof Error ? error.message : String(error)) }
    }
  }

  const saveFileMove = async (target: Extract<ModalState, { type: 'move-file' }>, plan: MoveFilePreview, createsFile: boolean) => {
    const before = checkFileMove(target.file, target.revision, target.id)
    authoringPending.current = true
    setSaving(true)
    try {
      const affected = new Set([before.name, plan.file, ...plan.affectedFiles])
      await Promise.all([waitForViewDrafts(), ...[...affected].map(waitForModelLayout)])
      const moved = await applyMoveFile(before.name, before.revision, plan.token)
      if (moved.projectEditToken) {
        recordUndo(before.content, target.id, {
          replay: { kind: 'move-file', token: moved.projectEditToken, sourceFile: before.name,
            createdFile: createsFile ? moved.name : undefined },
        })
      } else {
        setUndoStack([])
        setRedoStack([])
      }
      activateMovedFile(moved, before.name)
      void refreshFiles()
      pushToast('success', `Moved declaration to ${moved.name}`)
    } finally {
      authoringPending.current = false
      setSaving(false)
    }
  }

  const handleValidate = useCallback(
    async (content: string): Promise<import('./types').Diagnostic[]> => {
      if (!file) throw new Error('No model selected')
      return validateFile(file.name, content)
    },
    [file?.name],
  )

  const handleRestore = useCallback(
    async (revision: string) => {
      if (!file) return
      if (activeDraft.current.sourceDirty || activeDraft.current.saving) {
        throw new Error('Save or revert the source draft before changing the saved model.')
      }
      const oldContent = file.content
      const oldSelected = selectedId
      setSaving(true)
      try {
        const resp = await restoreRevision(file.name, revision)
        recordUndo(oldContent, oldSelected)
        setFile(resp)
        setSourceDirty(false)
        void refreshFiles()
        pushToast('success', 'Snapshot restored')
      } finally {
        setSaving(false)
      }
    },
    [file, selectedId, pushToast, refreshFiles, recordUndo],
  )

  const viewActions = !diskChange && showsDiagram(tab) && diagramVisible ? (diagramView === null ? placementActions : customActions) : null
  const undoSnapshot = undoStack.at(-1), redoSnapshot = redoStack.at(-1)
  const undoMove = !undoSnapshot || (viewActions?.undoOrder ?? 0) > undoSnapshot.order ? viewActions?.undoMove : undefined
  const redoMove = !redoSnapshot || (viewActions?.redoOrder ?? Infinity) < redoSnapshot.order ? viewActions?.redoMove : undefined
  const restoreSnapshot = useCallback(async (file: FileResponse, snapshot: Snapshot, direction: 'undo' | 'redo') => {
    if (!snapshot.replay) return saveFile(file.name, snapshot.content, file.revision)
    if (activeDraft.current.viewDirty) {
      throw new Error(`Save or discard diagram edits before you ${direction} this project edit.`)
    }
    const { kind, token } = snapshot.replay
    await waitForViewDrafts()
    if (kind === 'rename') {
      const result = await replaySourceRename(file.name, token, direction)
      invalidateModelViews(file.name)
      setSourceEditorRevision(revision => revision + 1)
      return result
    }
    await waitForModelLayout(file.name)
    const sourceFile = snapshot.replay.kind === 'move-file' ? snapshot.replay.sourceFile : file.name
    if (sourceFile !== file.name) await waitForModelLayout(sourceFile)
    const result = await replayProjectEdit(sourceFile, token, direction)
    if (kind === 'move-file') return result
    if (result.movedElementId) invalidatePartOwnership(file.name, result.affectedViewFiles)
    else invalidateEditedViews(result.affectedViewFiles)
    return result
  }, [invalidateEditedViews, invalidateModelViews, invalidatePartOwnership, waitForViewDrafts])
  const undo = useCallback(async () => {
    if (layoutSaving) return
    if (undoMove) { await undoMove(); return }
    if (!file || sourceBusy()) return
    const snapshot = undoStack[undoStack.length - 1]
    if (!snapshot) {
      pushToast('info', 'Nothing to undo')
      return
    }
    const current: Snapshot = { ...snapshot, content: file.content, selectedId }
    setSaving(true)
    try {
      const resp = await restoreSnapshot(file, snapshot, 'undo')
      if (snapshot.placement) applyAuthoredPlacement(snapshot.placement.before, resp.revision)
      setRedoStack((prev) => [...prev.slice(-(MAX_UNDO - 1)), current])
      setUndoStack((prev) => prev.slice(0, -1))
      if (snapshot.replay?.kind === 'move-file') activateMovedFile(resp, file.name, snapshot.replay.createdFile)
      else {
        setFile(resp)
        const selection = resp.movedElementId ?? snapshot.selectedId
        selectElement(selection && byId(resp.model, selection) ? selection : null)
      }
      void refreshFiles()
      pushToast('info', 'Undo')
    } catch (err) {
      pushToast('error', err instanceof Error ? err.message : String(err))
    } finally {
      setSaving(false)
    }
  }, [file, selectedId, undoStack, pushToast, refreshFiles, sourceBusy, layoutSaving, undoMove, selectElement, activateMovedFile, applyAuthoredPlacement, restoreSnapshot])

  const redo = useCallback(async () => {
    if (layoutSaving) return
    if (redoMove) { await redoMove(); return }
    if (!file || sourceBusy()) return
    const snapshot = redoStack[redoStack.length - 1]
    if (!snapshot) {
      pushToast('info', 'Nothing to redo')
      return
    }
    const current: Snapshot = { ...snapshot, content: file.content, selectedId }
    setSaving(true)
    try {
      const resp = await restoreSnapshot(file, snapshot, 'redo')
      if (snapshot.placement) applyAuthoredPlacement(snapshot.placement.after, resp.revision)
      setUndoStack((prev) => [...prev.slice(-(MAX_UNDO - 1)), current])
      setRedoStack((prev) => prev.slice(0, -1))
      if (snapshot.replay?.kind === 'move-file') activateMovedFile(resp, file.name)
      else {
        setFile(resp)
        const selection = resp.movedElementId ?? snapshot.selectedId
        selectElement(selection && byId(resp.model, selection) ? selection : null)
      }
      void refreshFiles()
      pushToast('info', 'Redo')
    } catch (err) {
      pushToast('error', err instanceof Error ? err.message : String(err))
    } finally {
      setSaving(false)
    }
  }, [file, selectedId, redoStack, pushToast, refreshFiles, sourceBusy, layoutSaving, redoMove, selectElement, activateMovedFile, applyAuthoredPlacement, restoreSnapshot])

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if (e.defaultPrevented || !(e.metaKey || e.ctrlKey)) return
      const target = e.target as HTMLElement | null
      if (
        target &&
        (target.closest('.cm-editor') ||
          target.tagName === 'INPUT' ||
          target.tagName === 'TEXTAREA' ||
          target.isContentEditable)
      ) {
        return
      }
      const key = e.key.toLowerCase()
      if (key === 'z' && !e.shiftKey) {
        e.preventDefault()
        void undo()
      } else if ((key === 'z' && e.shiftKey) || key === 'y') {
        e.preventDefault()
        void redo()
      }
    }
    window.addEventListener('keydown', onKey)
    return () => window.removeEventListener('keydown', onKey)
  }, [undo, redo])

  const handleShowInSource = useCallback((line: number, column = 1) => {
    if (activeDraft.current.sourceDirty) {
      pushToast('info', 'Save or revert the source draft to locate saved declarations.')
      return
    }
    if (!showsSource(activeDraft.current.tab) && !setTab('source')) return
    setSourceFocus(null)
    setJumpLine(line)
    setJumpColumn(column)
    setJumpNonce((n) => n + 1)
  }, [pushToast, setTab])

  const showDiagnosticInSource = (diagnostic: Diagnostic) => {
    if (!file) return
    if (activeDraft.current.sourceDirty) {
      pushToast('info', 'Save or revert the draft to open a saved issue. Use Validation in Code to check the current draft.')
      return
    }
    if (!showsSource(activeDraft.current.tab) && !setTab('source')) return
    setJumpLine(null)
    setSourceFocus({ file: file.name, revision: file.revision, diagnostic })
  }

  const showDeclaration = (element: SysmlElement) => {
    if (openExternalDeclaration(element)) return
    const span = element.spans?.decl
    if (element.implicit || !span || span.end <= span.start || sourceDirty) {
      handleShowInSource(element.line)
      return
    }
    if (!showsSource(tab) && !setTab('source')) return
    setJumpLine(null)
    setSourceFocus({ id: element.id })
  }

  const canOrganizeFiles = !!file && !diskChange && !!PROJECT_ID && PROJECT_ID !== 'workspace' && !EXAMPLE_PROJECT
  const openRealizationDefinition = (definition: RealizationDefinition) => {
    if (realizationLibrary?.status !== 'available') return
    setReferenceDocument({ file: realizationLibrary.path, library: false, line: definition.line, column: definition.column })
  }
  const diagramAuthoring: DiagramAuthoring = {
    realizationLibrary,
    openRealizationDefinition,
    create: !EXAMPLE_PROJECT && !sourceDirty && !saving && !layoutSaving ? createFromDiagram : undefined,
    namedPart: practiceAuthoring?.goal.kind === 'part' && file?.name === practiceFile
      ? { owner: practiceAuthoring.owner, open: () => openAddElement(practiceAuthoring.owner, 'part', false) } : undefined,
    deleteElement: !EXAMPLE_PROJECT && !sourceDirty && !saving && !layoutSaving ? id => openDeleteElement(id) : undefined,
    movePart: file && !EXAMPLE_PROJECT && !sourceDirty && !saving && !layoutSaving
      ? (id, parentId) => void handleMovePartOwner(id, parentId, file.name, file.revision).catch(error =>
        pushToast('error', error instanceof Error ? error.message : String(error))) : undefined,
    drawRelationship: file && !EXAMPLE_PROJECT && !sourceDirty && !saving && !layoutSaving
      ? (change, place) => void handleAddRelationship(change, file.name, file.revision, place).catch(error =>
        pushToast('error', error instanceof Error ? error.message : String(error))) : undefined,
    choosePartOwner: file ? id => setModal({ type: 'move-part-owner', id, file: file.name, revision: file.revision }) : undefined,
    moveToFile: canOrganizeFiles ? openFileMove : undefined,
    movingPart: partOwnerPending,
    relationshipCommands: (owner, element, place) => {
      if (!file) return []
      if (element && relationshipEditStart(file, element)) {
        return [{ label: 'Edit endpoints…', run: () => openRelationshipEdit(element.id) }]
      }
      return relationshipCommands(file, owner, element, start =>
        setModal({ type: 'add-relationship', start, file: file.name, revision: file.revision, place }))
    },
    openProperties: id => {
      selectElement(id)
      setInspectorOpen(true)
    },
    rename: openProjectRename,
    showInCode: element => {
      selectElement(element.id, false)
      showDeclaration(element)
    },
    chooseLibraryType: file && standards?.lockSHA256 && !standardsProblem && !EXAMPLE_PROJECT
      ? request => setModal({ type: 'add-library-type', request, revision: file.revision, file: file.name })
      : undefined,
  }

  const openRelationshipEdit = (id: string) => {
    if (!file || EXAMPLE_PROJECT || sourceBusy() || layoutSaving) return
    selectElement(id)
    setInspectorOpen(true)
    setRelationshipEditor({ id, file: file.name, revision: file.revision })
  }
  const selectedRelationshipEdit = file && selectedElement && relationshipEditStart(file, selectedElement)

  const handleDownload = useCallback(() => {
    if (!file) return
    const a = document.createElement('a')
    a.href = downloadUrl(file.name)
    a.download = file.name
    a.click()
  }, [file])

  const handleImported = useCallback(
    async (name: string) => {
      await refreshFiles()
      requestOpenFile(name)
      pushToast('success', `Imported ${name}`)
    },
    [requestOpenFile, pushToast, refreshFiles],
  )

  const readDroppedFiles = useCallback(
    async (list: FileList | File[]) => {
      const out: ImportFile[] = []
      for (const f of Array.from(list)) {
        if (!/\.sysml$/i.test(f.name)) {
          pushToast('error', `${f.name} is not a .sysml file`)
          continue
        }
        if (f.size > 16 * 1024 * 1024) {
          pushToast('error', `${f.name} is larger than 16 MiB`)
          continue
        }
        try {
          const content = await f.text()
          out.push({ name: safeImportName(f.name), content, size: f.size })
        } catch {
          pushToast('error', `Could not read ${f.name}`)
        }
      }
      if (out.length > 0) setModal({ type: 'import', files: out })
    },
    [pushToast],
  )

  const openAddElement = useCallback(
    (parent?: string, kind?: string, isDef?: boolean) => {
      if (EXAMPLE_PROJECT) return
      setModal({ type: 'add-element', parent: parentFor(parent), kind, isDef })
    },
    [parentFor],
  )

  const openAddConnection = useCallback(
    (parent?: string, sourcePart?: string) => {
      if (EXAMPLE_PROJECT) return
      setModal({ type: 'add-connection', parent: connectionParentFor(parent), sourcePart })
    },
    [connectionParentFor],
  )

  const openAddSatisfy = useCallback(
    (requirement?: string) => {
      if (EXAMPLE_PROJECT) return
      const req =
        requirement ??
        (selectedElement?.kind === 'requirement' ? selectedElement.id : undefined)
      setModal({ type: 'add-satisfy', requirement: req })
    },
    [selectedElement],
  )

  const openDeleteElement = useCallback(
    (id: string) => {
      if (!file || EXAMPLE_PROJECT) return
      const el = byId(file.model, id)
      if (!el) return
      setModal({ type: 'confirm-delete-element', id, name: displayName(el), file: file.name, revision: file.revision })
    },
    [file],
  )

  const commands = useMemo<PaletteCommand[]>(() => {
    const list: PaletteCommand[] = [
      {
        id: 'tab-grid',
        label: 'Go to Grid',
        group: 'Navigate',
        hint: 'Alt+1',
        icon: <LayoutGrid size={14} />,
        run: () => setTab('grid'),
      },
      {
        id: 'tab-diagram',
        label: 'Go to Diagram',
        group: 'Navigate',
        hint: 'Alt+2',
        icon: <Network size={14} />,
        run: () => setTab('diagram'),
      },
      {
        id: 'tab-requirements',
        label: 'Go to Requirements',
        group: 'Navigate',
        hint: 'Alt+3',
        icon: <ListChecks size={14} />,
        run: () => setTab('requirements'),
      },
      {
        id: 'tab-source',
        label: 'Go to Code',
        group: 'Navigate',
        hint: 'Alt+4',
        icon: <Code2 size={14} />,
        run: () => setTab('source'),
      },
      {
        id: 'undo',
        label: 'Undo',
        group: 'Edit',
        hint: useMacShortcut ? '⌘Z' : 'Ctrl+Z',
        icon: <Undo2 size={14} />,
        run: () => void undo(),
      },
      {
        id: 'redo',
        label: 'Redo',
        group: 'Edit',
        hint: useMacShortcut ? '⇧⌘Z' : 'Ctrl+Y',
        icon: <Redo2 size={14} />,
        run: () => void redo(),
      },
      {
        id: 'new-element',
        label: 'Add element…',
        group: 'Create',
        icon: <Plus size={14} />,
        run: () => openAddElement(selectedId ?? undefined),
      },
      {
        id: 'new-connection',
        label: 'Add connection…',
        group: 'Create',
        icon: <Link2 size={14} />,
        run: () => openAddConnection(selectedId ?? undefined),
      },
      {
        id: 'new-satisfy',
        label: 'Add satisfaction link…',
        group: 'Create',
        icon: <CheckCheck size={14} />,
        run: () => openAddSatisfy(),
      },
      {
        id: 'new-file',
        label: 'New model file…',
        group: 'Create',
        icon: <FilePlus2 size={14} />,
        run: () => setModal({ type: 'new-file' }),
      },
      {
        id: 'import-file',
        label: 'Import .sysml from desktop…',
        group: 'Create',
        icon: <Upload size={14} />,
        run: () => setModal({ type: 'import' }),
      },
      {
        id: 'history',
        label: 'Version history…',
        group: 'File',
        icon: <History size={14} />,
        run: () => setModal({ type: 'history' }),
      },
      {
        id: 'download',
        label: 'Download .sysml',
        group: 'File',
        icon: <Download size={14} />,
        run: handleDownload,
      },
      {
        id: 'theme',
        label: `Switch to ${theme === 'dark' ? 'light' : 'dark'} theme`,
        group: 'View',
        icon: theme === 'dark' ? <Sun size={14} /> : <Moon size={14} />,
        run: () => setTheme(theme === 'dark' ? 'light' : 'dark'),
      },
      {
        id: 'help',
        label: 'Keyboard shortcuts',
        group: 'View',
        icon: <CircleHelp size={14} />,
        run: () => setModal({ type: 'help' }),
      },
    ]
    if (!PROJECT_ID) return list.filter(command => command.group === 'View')
    if (diskChange) return list.filter(command => !['Edit', 'File'].includes(command.group) &&
      !['new-element', 'new-connection', 'new-satisfy'].includes(command.id))
    if (file) {
      const elements = file.model.elements.filter((e) => e.kind !== 'root').slice(0, 300)
      for (const el of elements) {
        list.push({
          id: `el-${el.id}`,
          label: displayName(el),
          hint: el.qname,
          group: 'Elements',
          icon: (
            <span
              className="kind-dot"
              style={{ background: kindColor(el), width: 8, height: 8, borderRadius: 2 }}
            />
          ),
          run: () => {
            selectElement(el.id)
            setTab('grid')
          },
        })
      }
    }
    return list
  }, [
    theme,
    file,
    diskChange,
    selectedId,
    selectElement,
    handleDownload,
    openAddElement,
    openAddConnection,
    openAddSatisfy,
    undo,
    redo,
  ])

  const errors = file?.diagnostics.filter((d) => d.severity === 'error').length ?? 0
  const warnings = file?.diagnostics.filter((d) => d.severity === 'warning').length ?? 0

  const historyControls = (
    <EditHistory
      onUndo={!diskChange && !saving && !layoutSaving && (undoMove ? !viewActions?.moveHistoryBusy : !!undoStack.length && !sourceDirty)
        ? () => void undo() : undefined}
      onRedo={!diskChange && !saving && !layoutSaving && (redoMove ? !viewActions?.moveHistoryBusy : !!redoStack.length && !sourceDirty)
        ? () => void redo() : undefined}
    />
  )
  const unavailableProjection = <div className="empty-state"><p>
    {fileUnavailable ? 'The model is unavailable at its original path.' : 'Reload the saved source to see its current model.'}
  </p></div>
  const propertiesControl = (
    <ToolbarButton id="properties-toggle" icon={List} label="Element properties" aria-controls="element-properties"
      aria-pressed={inspectorVisible && Boolean(selectedElement)} className={inspectorVisible && selectedElement ? 'active' : undefined}
      tip={inspectorVisible ? 'Hide element properties' : 'Show element properties'}
      disabled={Boolean(diskChange) || !selectedElement} onClick={() => setInspectorOpen(!inspectorVisible)} />
  )

  const tourStep = tour.step === null ? undefined : tourSteps[tour.step]
  const tourSaving = saving || layoutSaving
  const tourAction = (() => {
    switch (tourStep?.action) {
      case 'example':
        return PROJECT_ID === 'example-inverted-pendulum' ? undefined : {
          label: 'Open Inverted pendulum',
          disabled: tourSaving || sourceDirty || viewDirty || paletteDirty,
          run: () => {
            const url = new URL(location.href)
            url.search = '?workspace=examples&project=example-inverted-pendulum'
            url.hash = ''
            tour.onStep(1)
            location.assign(url)
          },
        }
      case 'diagram': return { label: 'Open Diagram', disabled: !file || tourSaving || sourceDirty, run: () => setTab('diagram') }
      case 'split': return { label: 'Open Split', disabled: !file || tourSaving, run: () => setTab('split') }
      case 'requirements': return { label: 'Open Requirements', disabled: !file || tourSaving || sourceDirty, run: () => setTab('requirements') }
      case 'settings': return { label: 'Open project settings', disabled: !PROJECT_ID, run: openProjectSettings }
      case 'duplicate': return EXAMPLE_PROJECT ? {
        label: 'Duplicate example',
        disabled: tourSaving,
        run: () => {
          openPanel('projects')
          setSidebarVisible(true)
          projectSettings.current?.duplicateExample()
        },
      } : undefined
    }
  })()

  return (
    <OpenGuide.Provider value={openGuide}>
    <div
      className="app"
      style={paletteVariables}
      onDragEnter={(e) => {
        if (!e.dataTransfer.types.includes('Files')) return
        e.preventDefault()
        if (!PROJECT_ID) return
        dragDepth.current++
        setDragActive(true)
      }}
      onDragOver={(e) => {
        if (!e.dataTransfer.types.includes('Files')) return
        e.preventDefault()
        e.dataTransfer.dropEffect = PROJECT_ID ? 'copy' : 'none'
      }}
      onDragLeave={(e) => {
        if (!e.dataTransfer.types.includes('Files')) return
        dragDepth.current--
        if (dragDepth.current <= 0) {
          dragDepth.current = 0
          setDragActive(false)
        }
      }}
      onDrop={(e) => {
        if (!e.dataTransfer.types.includes('Files')) return
        e.preventDefault()
        dragDepth.current = 0
        setDragActive(false)
        if (PROJECT_ID && !EXAMPLE_PROJECT) void readDroppedFiles(e.dataTransfer.files)
      }}
    >
      <Header
        workspaceHost={setWorkspaceHost}
        account={about?.account}
        build={about?.build}
        saving={saving || layoutSaving}
        sourceDirty={sourceDirty || viewDirty || paletteDirty}
        theme={theme}
        search={<CommandPalette open={paletteOpen} commands={commands} useMacShortcut={useMacShortcut}
          onOpen={() => setPaletteOpen(true)} onClose={() => setPaletteOpen(false)} />}
        diagnostics={file?.diagnostics ?? []}
        onToggleTheme={() => setTheme(theme === 'dark' ? 'light' : 'dark')}
        onOpenHelp={() => setModal({ type: 'help' })}
        onOpenGuide={openGuide}
        onOpenTour={about && !practiceWindow ? () => tour.onReplay() : undefined}
        onOpenEngineeringOverview={PROJECT_ID ? () => setModal({ type: 'engineering-overview' }) : undefined}
        onOpenAssistance={() => setModal({ type: 'assistance-settings' })}
        tourAutoShow={tour.autoShow}
        onOpenAbout={() => setModal({ type: 'about' })}
        onShowDiagnostic={showDiagnosticInSource}
      />

      {standardsProblem && <div className="standards-notice">
        <div role="alert">
          <TriangleAlert size={15} aria-hidden="true" />
          <strong>SysML checker unavailable</strong>
          <span>{standardsProblem}</span>
        </div>
        <button type="button" className="btn btn-xs" onClick={event => openProjectSettings(event.currentTarget)}>Project settings</button>
      </div>}

      <div className="shell">
        <WorkbenchSidebar
          hidden={!sidebarVisible} canDragElements={!EXAMPLE_PROJECT && !diskChange && diagramVisible && showsDiagram(tab)} panel={sidebarTab} onPanel={openPanel}
          diagramElementIds={diagramElementIds} onAddElement={!EXAMPLE_PROJECT && file && !diskChange && !sourceDirty && !saving && !layoutSaving ? openAddElement : undefined}
          onMoveToFile={canOrganizeFiles ? openFileMove : undefined}
          propertiesDock={propertiesInSidebar ? sidebarPropertiesDock : undefined}
          view={diagramView} catalog={modelViews.data} catalogError={modelViews.error}
          settingsPage={settingsPage} onSettingsPage={setSettingsPage}
          files={files} file={diskChange ? null : file} selectedId={selectedId} onSelect={id => selectElement(id, false)}
          onShowDiagnostic={showDiagnosticInSource}
          onOpenFile={requestOpenFile} layoutDrafts={layoutDrafts} sourceDirty={sourceDirty} paletteDirty={paletteDirty} settingsHost={setSettingsHost}
          repositoryAvailable={repositoryAvailable} projectWritesPending={sourceDirty || viewDirty || paletteDirty || saving || layoutSaving}
          onWorktreeChange={reopenRepository}
          onOpenDocument={openProjectFile}
          onEvaluateFile={name => setModal({ type: 'project-calculation', name })}
          onOpenDiagram={(name, view, scope, keep) => requestOpenFile(name, view, scope, keep, true)}
          onOpenLibrary={file => setReferenceDocument({ file, library: true, line: 1, column: 1 })}
          standardsVersion={standards?.lockSHA256}
          actions={!diskChange && showsDiagram(tab) ? customActions : null}
          colourSettings={EXAMPLE_PROJECT ? <p className="panel-help">Duplicate this example to edit project colours.</p> : palette ? <KeywordPalette palette={palette} onSave={value => {
            setPalette(value)
            void refreshFiles()
          }} onPreview={setPaletteDraft} onDirtyChange={setPaletteDirty} /> :
            paletteError ? <p className="panel-help" role="alert">{paletteError}</p> :
              PROJECT_ID ? <p className="panel-help">Loading project colours…</p> : null}
          projectBar={<ProjectBar ref={projectSettings} sourceDirty={sourceDirty || viewDirty || paletteDirty} saving={saving || layoutSaving} workspaceHost={workspaceHost}
            onRepositoryAvailable={setRepositoryAvailable}
            onEngineeringPackagesApplied={handleEngineeringPackagesApplied}
            onCheckSourceIndex={PROJECT_ID ? retryIndex : undefined}
            onValidateProject={file && !fileUnavailable ? () => setModal({ type: 'project-validation', name: file.name }) : undefined}
            projectStandards={<ProjectStandards projectId={PROJECT_ID} sourceBusy={EXAMPLE_PROJECT || sourceDirty || saving} onIdentity={setStandards} onUpdates={setStandardsUpdates}
              onSwitch={() => { setReferenceDocument(undefined); setReferenceSelection(undefined) }} />} />}
          modelActions={PROJECT_ID && !EXAMPLE_PROJECT && <>
            <button type="button" onClick={() => setModal({ type: 'new-file' })}>New model</button>
            <button type="button" onClick={() => setModal({ type: 'import' })}>Import SysML file</button>
            <button type="button" disabled={!file || Boolean(diskChange)} onClick={() => setModal({ type: 'history' })}>Version history</button>
            <button type="button" className="menu-destructive" disabled={!file || Boolean(diskChange)}
              onClick={() => file && setModal({ type: 'confirm-delete-file', name: file.name, revision: file.revision })}>Delete model</button>
          </>}
        />

        <main className="main">
          <div className="viewbar">
            <button id="sidebar-toggle" type="button" className="icon-button tooltip sidebar-toggle"
              aria-label={sidebarLabel} aria-expanded={sidebarVisible} aria-controls="workbench-sidebar"
              aria-keyshortcuts={useMacShortcut ? 'Meta+B' : 'Control+B'}
              data-tip={sidebarLabel + (useMacShortcut ? ' (Cmd+B)' : ' (Ctrl+B)')} onClick={toggleSidebar}>
              {sidebarVisible ? <PanelLeftClose size={16} aria-hidden="true" /> : <PanelLeftOpen size={16} aria-hidden="true" />}
            </button>
            {file && <>
              <button className={cx('tab', tab === 'diagram' && 'active')} aria-pressed={tab === 'diagram'} data-practice-target="diagram"
                aria-description={currentLayout ? 'Unsaved diagram changes' : undefined} onClick={() => setTab('diagram')}>
                <Network size={14} /> Diagram {currentLayout && <UnsavedDot />}
              </button>
              <button className={cx('tab', tab === 'split' && 'active')} aria-pressed={tab === 'split'}
                aria-description={sourceDirty || layoutDirty(currentLayout, diagramView) ? 'Unsaved changes in Split' : undefined}
                onClick={() => setTab('split')}>
                <Columns2 size={14} /> Split {(sourceDirty || layoutDirty(currentLayout, diagramView)) && <UnsavedDot />}
              </button>
              <button className={cx('tab', tab === 'source' && 'active')} aria-pressed={tab === 'source'}
                aria-description={sourceDirty ? 'Unsaved source edits' : undefined} onClick={() => setTab('source')}>
                <Code2 size={14} /> Code {sourceDirty && <UnsavedDot />}
              </button>
              <button className={cx('tab tooltip', tab === 'grid' && 'active')} aria-pressed={tab === 'grid'}
                data-tip="Compare and edit model fields" aria-description="Compare and edit model fields" onClick={() => setTab('grid')}>
                <LayoutGrid size={14} /> Grid
              </button>
              <button
                className={cx('tab', tab === 'requirements' && 'active')}
                aria-pressed={tab === 'requirements'}
                data-practice-target="requirements"
                onClick={() => setTab('requirements')}
              >
                <ListChecks size={14} /> Requirements
              </button>
            </>}
          </div>

          {file && <DiagramTabs tabs={openModelTabs} active={currentDiagramKey} preview={modelTabs.preview?.key}
            dirty={item => (sourceDirty && item.file === file.name) || layoutDirty(layoutDrafts[item.file], item.view)}
            onOpen={item => requestOpenFile(item.file, item.view, item.scope)}
            onKeep={keepModelTab} onClose={keys => void closeDiagrams(keys)} />}
          {openingFile && file && <div className="model-open-notice" role="status" title={openingFile}>
            <Loader2 size={14} className="spin" aria-hidden="true" /> Opening {openingFile.split('/').at(-1)}…
          </div>}
          {diskChange && <div className="source-disk-notice">
            <div role="status">
              <TriangleAlert size={15} aria-hidden="true" />
              <strong>{fileUnavailable ? 'File unavailable on disk' : 'File changed on disk'}</strong>
              {(sourceDirty || currentLayout) ? <span>Your unsaved edits are still open.</span> : fileUnavailable
                ? <span>Check Projects if the file was moved.</span> : null}
            </div>
            {fileUnavailable ? <button type="button" className="btn btn-xs" onClick={() => {
              openPanel('projects')
              setSidebarVisible(true)
            }}>Show Projects</button> : <button type="button" className="btn btn-xs" onClick={() => void reloadOpenSource()}
              disabled={sourceDirty || viewDirty || saving || layoutSaving || loading}
              title={sourceDirty || viewDirty ? 'Revert your unsaved changes before reloading' : undefined}>Reload file</button>}
          </div>}
          <div className="workbench-surface" ref={workbenchSurface} inert={Boolean(openingFile && file)}>
            <div className="workbench-view">
              {loading && !file ? (
                <div className="loading-screen" role="status">
                  <BrandIntro />
                  <div className="loading-message"><Loader2 size={14} className="spin" aria-hidden="true" />
                    {openingFile ? `Opening ${openingFile.split('/').at(-1)}…` : 'Loading the SysML workspace…'}
                  </div>
                </div>
              ) : !file ? (
                <div className="empty-state welcome-state">
                  <BrandIntro />
                  <h2>{PROJECT_ID ? 'No model loaded' : 'Choose or add a project'}</h2>
                  <p>{PROJECT_ID ? 'Create or import a SysML model in the selected project.' : 'Use the Projects panel to create a project or import an existing one into this workspace.'}</p>
                  {PROJECT_ID ? <div style={{ display: 'flex', gap: 8 }}>
                    <button className="btn btn-primary" onClick={() => setModal({ type: 'new-file' })}>
                      <FilePlus2 size={13} /> New model
                    </button>
                    <button className="btn" onClick={() => void refreshFiles()}>Refresh models</button>
                  </div> : (!sidebarVisible || sidebarTab !== 'projects') &&
                    <button className="btn btn-primary" onClick={() => { openPanel('projects'); setSidebarVisible(true) }}>Show Projects</button>}
                </div>
              ) : !diagramVisible && !showsDiagram(tab) ? (
                <div className="empty-state"><p>Open a model or view from Projects.</p></div>
              ) : diskChange && !showsSource(tab) ? unavailableProjection : tab === 'grid' ? (
                <GridEditor readOnly={EXAMPLE_PROJECT}
                  historyControls={historyControls}
                  propertiesControl={propertiesControl}
                  model={file.model}
                  source={file}
                  standardsVersion={standards?.lockSHA256}
                  selectedId={selectedId}
                  onSelect={selectElement}
                  onPatch={handlePatch}
                  onDelete={openDeleteElement}
                  onShowInSource={handleShowInSource}
                  onAddElement={(parent) => openAddElement(parent)}
                  onAddConnection={(parent) => openAddConnection(parent)}
                  onAddSatisfy={(requirement) => openAddSatisfy(requirement)}
                />
              ) : tab === 'requirements' ? (
                <RequirementsView readOnly={EXAMPLE_PROJECT}
                  historyControls={historyControls}
                  propertiesControl={propertiesControl}
                  key={file.name}
                  fileName={file.name}
                  model={file.model}
                  selectedId={selectedId}
                  onSelect={selectRelatedElement}
                  onPatch={handlePatch}
                  onAddRequirement={(parent) => openAddElement(
                    practiceAuthoring?.goal.kind === 'requirement' && file.name === practiceFile ? practiceAuthoring.owner : parent,
                    'requirement', true)}
                  onAddSatisfy={(requirement) => openAddSatisfy(requirement)}
                  onDelete={openDeleteElement}
                  onShowInSource={handleShowInSource}
                />
              ) : (
                <ModelPanes
                  source={diagramVisible && showsSource(tab) && (
                    <SourceView readOnly={EXAMPLE_PROJECT}
                      key={`${PROJECT_ID}:${file.name}:${sourceEditorRevision}`}
                      file={file} diagramDraft={diagramChangeReview.readyDraft}
                      propertiesControl={tab === 'source' ? propertiesControl : undefined}
                      linkedElement={sourceFocus && 'id' in sourceFocus ? sourceFocus : undefined}
                      diagnosticFocus={sourceFocus && 'diagnostic' in sourceFocus ? sourceFocus : undefined}
                      onCaretElement={selectFromSource}
                      diagramVisible={tab === 'split'}
                      jumpLine={jumpLine}
                      jumpColumn={jumpColumn}
                      jumpNonce={jumpNonce}
                      saving={saving}
                      onSave={handleSaveSource}
                      diskChange={diskChange}
                      onValidate={handleValidate}
                      onInspectDraft={liveSplit ? inspectSplitDraft : undefined}
                      onDraftProjectionChange={liveSplit ? diagramChangeReview.updateDraft : undefined}
                      onNativeValidate={fileUnavailable ? undefined : content => validateNativeFile(file.name, content)}
                      onIndexSource={!fileUnavailable && standards?.lockSHA256 ? (content, signal) => getSourceIndex(file.name, content, signal) : undefined}
                      realizationLibrary={realizationLibrary?.status === 'available' && realizationLibrary.definitions
                        ? { path: realizationLibrary.path, definitions: realizationLibrary.definitions } : undefined}
                      onSuggestName={fileUnavailable ? undefined : (content, offset, kind, definition) => suggestElementName(file.name, content, offset, kind, definition)}
                      onEvaluateCalculation={fileUnavailable ? undefined : (content, name, args, signal) => evaluateCalculation(file.name, content, name, args, signal)}
                      referencesPending={!fileUnavailable && standards === undefined}
                      waitForReferences={waitForReferences} onWaitForReferences={setWaitForReferences}
                      onPreviewRename={EXAMPLE_PROJECT || diskChange ? undefined : (line, column, name, signal) => {
                        checkProjectRename(file.name, file.revision)
                        return previewSourceRename(file.name, file.revision, { line, column }, name, signal)
                      }}
                      onApplyRename={(token, line, column) => applyProjectRename(file.name, file.revision, token, { line, column })}
                      sourceIndexVersion={`${file.revision}:${standards?.lockSHA256 ?? ''}:${projectSourceRevision ?? ''}`}
                      sourceIndexIdentity={projectSourceRevision && standards?.state === 'verified' ? {
                        project: workbenchProject,
                        projectRevision: projectSourceRevision,
                        standards: standards.lockSHA256,
                        epoch: sourceIndexEpoch,
                      } : undefined}
                      projectIndex={projectIndex}
                      onRetryProjectIndex={retryIndex}
                      onOpenSource={requestSourceLocation}
                      referenceSelection={referenceSelection}
                      onReferenceSelection={setReferenceSelection}
                      onReadReferenceSource={readProjectReference}
                      onAssistNotice={message => pushToast('info', message)}
                      onDirtyChange={setSourceDirty}
                      versionHistory={!EXAMPLE_PROJECT && !diskChange && <VersionHistoryMenu fileName={file.name} sourceDirty={sourceDirty}
                        saving={saving || layoutSaving} onRestore={handleRestore} />}
                    />
                  )}
                  diagram={showsDiagram(tab) && (diskChange ? unavailableProjection : (
                    <DiagramChangeReviewContext.Provider value={EXAMPLE_PROJECT ? undefined : diagramChangeReview}>
                    <DiagramWorkspace readOnly={EXAMPLE_PROJECT}
                      key={JSON.stringify([file.name, sourceEditorRevision])} file={file} historyControls={historyControls} view={diagramView} split={tab === 'split'}
                      draft={diagramChangeReview.candidate} draftActive={splitDraftActive} onDraftRenderStatus={diagramChangeReview.updateDrawing}
                      propertiesControl={propertiesControl}
                      catalog={modelViews.data} catalogError={modelViews.error} layoutDraft={currentLayout}
                      empty={!diagramVisible} onElementsInView={setDiagramElementIds}
                      onOpen={view => requestOpenFile(file.name, view)}
                      onSelected={(view, title, replace) => chooseDiagramView(view, file.name, { title, replaceKey: replace ? currentDiagramKey ?? undefined : undefined })}
                      moveHistory={layoutHistories[file.name]}
                      onMoveHistoryChange={update => setLayoutHistories(current =>
                        ({ ...current, [file.name]: update(current[file.name] ?? {}) }))}
                      onSaved={catalog => acceptLayouts(file.name, catalog)} onLayoutChange={updateLayouts} onLayoutSaving={setLayoutSaving}
                      paletteRevision={palette?.revision} palettePreview={palettePreview} settingsHost={settingsHost}
                      layoutSettingsVisible={sidebarVisible && sidebarTab === 'settings' && settingsPage === 'layout'}
                      onOpenSettings={openViewSettings} onActions={setCustomActions} selectedId={selectedId} onSelectElement={selectElement}
                      onShowInSource={element => {
                        if (openExternalDeclaration(element)) return
                        if (splitDraftActive && diagramChangeReview.readyDraft &&
                            byId(diagramChangeReview.readyDraft.model, element.id) && !element.implicit) {
                          selectElement(element.id, false)
                        } else handleShowInSource(element.line, element.col)
                      }}
                      onOpenElementDiagram={openElementDiagram} authoring={diagramAuthoring}
                      onAddConnection={connectFromDiagram} onOpenAddConnection={openAddConnection}>
                      {navigation => <DiagramView readOnly={EXAMPLE_PROJECT} key={currentDiagramKey} historyControls={historyControls} propertiesControl={propertiesControl} onNotice={showDiagramNotice} split={tab === 'split'} navigation={navigation} requestedScope={scopeRequest} scopeStorageKey={scopeStorageKey} onOpenElementDiagram={openElementDiagram}
                        coverageControls={{
                          open: coverageView?.file === file.name && coverageView.open,
                          highlight: coverageView?.file === file.name && coverageView.highlight,
                          version: `${workbenchProject}:${projectSourceRevision ?? ''}:${sourceIndexEpoch}`,
                          onOpenChange: open => setCoverageView(current => ({ file: file.name, open,
                            highlight: current?.file === file.name && current.highlight })),
                          onHighlight: highlight => setCoverageView({ file: file.name, open: true, highlight }),
                          onOpenView: (name, view) => requestOpenFile(name, view, undefined, true, true),
                        }}
                        placementHistories={placementHistories[file.name]} placementRevision={placementRevision}
                        onPlacementHistoryChange={updatePlacementHistory} onPlacementActions={setPlacementActions}
                        paletteRevision={palette?.revision} palettePreview={palettePreview} file={file}
                        draft={diagramChangeReview.frame} draftActive={splitDraftActive} selectedId={selectedId} onSelect={selectElement}
                        onAddElement={openAddElement} onAddConnection={connectFromDiagram} onElementsInView={setDiagramElementIds}
                        onOpenAddConnection={openAddConnection} authoring={diagramAuthoring} />}
                    </DiagramWorkspace>
                    </DiagramChangeReviewContext.Provider>
                  ))}
                />
              )}
            </div>
          </div>
        </main>
      </div>

      {referenceDocument && createPortal(<SourceReferenceDocument key={`${referenceDocument.library}:${referenceDocument.artifact}:${referenceDocument.file}`}
        location={referenceDocument} read={readReferenceSource} onNavigate={requestSourceLocation}
        onClose={() => setReferenceDocument(undefined)} />, document.body)}
      {file && !diskChange && selectedElement && (propertiesInSidebar || inspectorOpen) && createPortal(<Inspector
        key={JSON.stringify([PROJECT_ID, file.name])}
        model={file.model}
        element={selectedElement}
        source={file}
        standardsVersion={standards?.lockSHA256}
        placement={propertiesPlacement}
        onPlacementChange={moveInspector}
        onClose={() => {
          setInspectorOpen(false)
          const target = propertiesInSidebar ? `navigator-${previousNavigator.current}` : 'properties-toggle'
          document.getElementById(target)?.focus()
        }}
        onPatch={handlePatch}
        onCreateCaseMember={EXAMPLE_PROJECT ? undefined : async member => { await handleAddElement(member) }}
        onDelete={openDeleteElement}
        onRename={() => openProjectRename(selectedElement.id)}
        canStartRelationshipEdit={!sourceDirty && !saving && !layoutSaving}
        relationshipEditorOpen={inspectorVisible && relationshipEditor?.file === file.name &&
          relationshipEditor.revision === file.revision && relationshipEditor.id === selectedElement.id}
        onRelationshipEditorOpenChange={open => open ? openRelationshipEdit(selectedElement.id) : setRelationshipEditor(undefined)}
        renderRelationshipEditor={selectedRelationshipEdit && !EXAMPLE_PROJECT
          ? close => <RelationshipModal inline file={file} start={selectedRelationshipEdit} onClose={close}
            onCreate={change => handleRetargetRelationship(change, selectedElement, file.name, file.revision)} />
          : undefined}
        onShowInSource={() => showDeclaration(selectedElement)}
        onShowDiagnostic={showDiagnosticInSource}
        onSelect={selectRelatedElement}
        readOnly={EXAMPLE_PROJECT || (!!selectedElement.file && selectedElement.file !== file.name)}
        onOpenProjectFile={PROJECT_ID !== "workspace" ? openProjectFile : undefined}
        realizationLibrary={realizationLibrary}
        onOpenRealizationDefinition={openRealizationDefinition}
      />, propertiesMount)}

      <footer className="statusbar">
        <div className="model-status">
          {partOwnerPending && <span role="status">Checking part ownership…</span>}
          <StandardsVersion info={standards} updates={standardsUpdates} onOpen={PROJECT_ID ? openProjectSettings : undefined} />
          {file && !diskChange && <span className="status-diagnostics">
            {errors > 0 && <span className="status-error" role="img" aria-label={plural(errors, 'error')} title={plural(errors, 'error')}>
              <CircleAlert size={13} aria-hidden="true" />{errors}
            </span>}
            {warnings > 0 && <span className="status-warning" role="img" aria-label={plural(warnings, 'warning')} title={plural(warnings, 'warning')}>
              <TriangleAlert size={13} aria-hidden="true" />{warnings}
            </span>}
            {!errors && !warnings && <span role="img" aria-label="No projection errors or warnings" title="No projection errors or warnings">
              <CircleCheck size={13} aria-hidden="true" />
            </span>}
          </span>}
        </div>
        <div className="app-status">
          <BuildStatus build={about?.build} unavailable={aboutUnavailable} onOpenAbout={() => setModal({ type: 'about' })} />
        </div>
      </footer>

      {dragActive && (
        <div className="drop-overlay">
          <div className="drop-card">
            <Upload size={34} />
            <div style={{ fontWeight: 650, fontSize: 16 }}>Drop .sysml files to import</div>
            <div style={{ fontSize: 12, color: 'var(--text-dim)' }}>
              They will be added to the selected project and opened in SkyView.
            </div>
          </div>
        </div>
      )}

      <Toasts
        toasts={toasts}
        onDismiss={(id) => setToasts((current) => current.filter((t) => t.id !== id))}
      />

      {modal?.type === 'new-file' && (
        <NewFileModal sourceFile={fileUnavailable ? undefined : (!sourceDirty && selectedElement?.file) || file?.name}
          sourceElementId={!sourceDirty && !fileUnavailable ? selectedElement?.id : undefined}
          onClose={() => setModal(null)} onCreate={handleCreateFile} />
      )}
      {modal?.type === 'import' && (
        <ImportModal
          initialFiles={modal.files}
          onClose={() => setModal(null)}
          onImported={handleImported}
        />
      )}
      {modal?.type === 'add-element' && file && (
        <AddElementModal
          model={file.model}
          defaultParent={modal.parent}
          defaultKind={modal.kind}
          defaultIsDef={modal.isDef}
          practice={file.name === practiceFile && practiceAuthoring && modal.kind === practiceAuthoring.goal.kind &&
            modal.parent === practiceAuthoring.owner ? practiceAuthoring : undefined}
          onClose={() => setModal(null)}
          onCreate={handleAddElement}
        />
      )}
      {modal?.type === 'add-connection' && file && (
        <AddConnectionModal
          file={file}
          defaultParent={modal.parent}
          defaultSourcePart={modal.sourcePart}
          onClose={() => setModal(null)}
          onCreate={handleAddConnection}
        />
      )}
      {modal?.type === 'add-relationship' && file && (
        <RelationshipModal file={file} start={modal.start} offerViewExposure={!!modal.place} onClose={() => setModal(null)}
          onCreate={(change, exposeEndpoints) => handleAddRelationship(change, modal.file, modal.revision, modal.place, exposeEndpoints)} />
      )}
      {modal?.type === 'move-part-owner' && file?.name === modal.file && file.revision === modal.revision && (() => {
        const part = byId(file.model, modal.id)
        const choices = partOwnerChoices(file, modal.id)
        return part && choices?.into.length ? <PartOwnerDialog part={part} owners={choices.into} onClose={() => setModal(null)}
          onMove={parentId => handleMovePartOwner(part.id, parentId, modal.file, modal.revision)} /> : null
      })()}
      {modal?.type === 'move-file' && createPortal(<MoveFileDialog key={`${modal.file}:${modal.id}`}
        sourceFile={modal.file} elementId={modal.id} qualifiedName={modal.qualifiedName}
        preview={(destination, signal) => {
          checkFileMove(modal.file, modal.revision, modal.id)
          return previewMoveFile(modal.file, modal.revision, modal.id, destination, signal)
        }} apply={(plan, createsFile) => saveFileMove(modal, plan, createsFile)} onClose={() => setModal(null)} />, document.body)}
      {modal?.type === 'rename-element' && file?.name === modal.file && file.revision === modal.revision && createPortal(
        <SourceRename originalName={modal.name} qualifiedName={modal.qualifiedName}
          preview={(name, signal) => {
            checkProjectRename(modal.file, modal.revision)
            return previewSourceRename(modal.file, modal.revision, { id: modal.id }, name, signal)
          }}
          apply={token => applyProjectRename(modal.file, modal.revision, token)}
          onClose={() => setModal(null)} />, document.body,
      )}
      {modal?.type === 'add-satisfy' && file && (
        <AddSatisfyModal
          model={file.model}
          defaultRequirement={modal.requirement}
          defaultParent={modal.parent}
          onClose={() => setModal(null)}
          onCreate={handleAddSatisfy}
        />
      )}
      {modal?.type === 'confirm-delete-element' && (
        <ElementDeletionDialog
          key={`${modal.file}:${modal.revision}:${modal.id}`}
          selection={modal}
          onClose={() => setModal(null)}
          onDelete={() => {
            if (file?.name !== modal.file || file.revision !== modal.revision) {
              return Promise.reject(new Error('Source changed. Reopen this dialog to check deletion again.'))
            }
            return confirmDeleteElement(modal.id)
          }}
        />
      )}
      {modal?.type === 'confirm-delete-file' && (
        <ConfirmModal
          title="Delete model file"
          message={`Delete “${modal.name}”? The file, its saved layouts and its version history will be removed. This cannot be undone.`}
          confirmLabel="Delete file"
          onClose={() => setModal(null)}
          onConfirm={() => confirmDeleteFile(modal.name, modal.revision)}
        />
      )}
      {modal?.type === 'choose-part-diagram' && (
        <Modal title="Open a diagram" onClose={() => setModal(null)}>
          {modal.diagrams.map((view, index) => <button type="button" key={view.id} className={cx('btn', index === 0 && 'primary-focus')}
            onClick={() => { setModal(null); requestOpenFile(modal.name, view.id, undefined, true) }}>{view.title}</button>)}
        </Modal>
      )}
      {modal?.type === 'confirm-open-file' && (
        <ConfirmModal
          title="Discard unsaved changes?"
          message={`Opening this selection will discard unsaved ${modal.edits} in “${file?.name ?? modal.name}”.`}
          confirmLabel="Discard and open"
          danger={false}
          onClose={() => setModal(null)}
          onConfirm={async () => {
            await loadFile(modal.name, modal.view, modal.element, modal.newTab, modal.showDiagram)
          }}
        />
      )}
      {modal?.type === 'history' && file && (
        <VersionHistoryModal
          key={file.name}
          fileName={file.name}
          sourceDirty={sourceDirty}
          saving={saving || layoutSaving}
          onClose={() => setModal(null)}
          onRestore={handleRestore}
        />
      )}
      {modal?.type === 'confirm-source-navigation' && (
        <ConfirmModal title="Discard unsaved source edits?"
          message={`Opening “${modal.target.file}” will discard unsaved source edits in “${file?.name}”.`}
          confirmLabel="Discard and open" danger={false} onClose={() => setModal(null)}
          onConfirm={() => openSourceLocation(modal.target)} />
      )}
      {modal?.type === 'project-calculation' && <ProjectCalculationDialog key={modal.name} file={modal.name}
        loadModel={getFile} onClose={() => setModal(null)}
        evaluate={(name, args, signal) => evaluateCalculation(modal.name, undefined, name, args, signal)} />}
      {modal?.type === 'project-validation' && <ProjectValidationDialog onClose={() => setModal(null)}
        validate={signal => validateNativeFile(modal.name, undefined, signal)} />}
      {modal?.type === 'add-library-type' && file?.name === modal.file && file.revision === modal.revision && standards?.lockSHA256
        && <LibraryTypeDialog request={modal.request} file={file} standardsVersion={standards.lockSHA256}
          onClose={() => setModal(null)} />}
      {modal?.type === 'help' && <HelpModal onClose={() => setModal(null)} />}
      {modal?.type === 'assistance-settings' && <AssistanceSettings onClose={() => setModal(null)} />}
      {modal?.type === 'engineering-overview' && <EngineeringOverview project={PROJECT_ID}
        currentFile={fileUnavailable ? undefined : selectedElement?.file || file?.name}
        currentLine={!sourceDirty ? selectedElement?.line : undefined} currentView={diagramView}
        selection={file && selectedElement && !sourceDirty && !fileUnavailable
          ? engineeringSelection(file.model, file.name, selectedElement.id) : undefined}
        onViewModel={artifact => {
          setModal(null)
          requestOpenFile(artifact.file, null, artifact.qualifiedName, true, true)
        }}
        onClose={() => setModal(null)} onOpen={artifact => {
          setModal(null)
          if (artifact.view) requestOpenFile(artifact.file, artifact.view, undefined, true, true)
          else openProjectFile(artifact.file, artifact.line)
        }} />}
      {tour.visible && !practiceWindow && <GuidedTour step={tour.step} action={tourAction} onStep={tour.onStep} onClose={tour.onClose}
        onOptOut={tour.onOptOut} returnToGettingStarted={tour.returnToGettingStarted}
        savingPreference={tour.savingPreference} preferenceError={tour.preferenceError} />}
      {practiceWindow && about && <BlankProjectLesson key={about.mode + '/' + about.account} name={practiceWindow} account={about.mode + '/' + about.account}
        file={file} views={modelViews.data} activeView={diagramView} diagramVisible={diagramVisible && showsDiagram(tab)}
        requirementsVisible={tab === 'requirements'}
        activeViewTitle={(currentLayout?.config.views ?? modelViews.data?.config.views)?.find(view => view.id === diagramView)?.title}
        layoutSettingsVisible={sidebarVisible && sidebarTab === 'settings' && settingsPage === 'layout'}
        propertiesElement={inspectorVisible ? selectedElement?.id : undefined}
        busy={saving || layoutSaving || loading} pending={sourceDirty || viewDirty || paletteDirty} changed={Boolean(diskChange)}
        elementsInView={diagramElementIds} onGuide={() => openGuide(practiceLesson(practiceWindow).topic)}
        onOpenModel={() => requestOpenFile(practiceFile, null, undefined, false, true)}
        onAuthoring={setPracticeAuthoring} onAddElement={(owner, kind) => openAddElement(owner, kind, false)} onViewSettings={openViewSettings} />}
      {modal?.type === 'about' && <AboutDialog about={about} standards={standards} projectId={PROJECT_ID}
        modelRevision={file?.revision} onClose={() => setModal(null)} />}
      {guide && <UserGuide key={guide} initialTopic={guide} onClose={() => setGuide(undefined)}
        onStartTour={about && !practiceWindow ? () => { setGuide(undefined); tour.onReplay(true) } : undefined}
        version={about ? `SkyView ${about.build.version} · ${deploymentLabel(about.mode)}` : undefined} />}
    </div>
    </OpenGuide.Provider>
  )
}

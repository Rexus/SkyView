import { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import CodeMirror, { ExternalChange } from '@uiw/react-codemirror'
import { redo, redoDepth, undo, undoDepth } from '@codemirror/commands'
import { linter, lintGutter, lintKeymap, setDiagnostics } from '@codemirror/lint'
import { search } from '@codemirror/search'
import { clearEditedDiagnostics, editorDiagnostics, editorLocation, normalizeSource, savedDiagnosticRange, type SavedDiagnosticFocus } from '../sourceDiagnostics'
import { Decoration, EditorView, keymap, WidgetType, type Command, type DecorationSet, type ViewUpdate } from '@codemirror/view'
import { StateEffect, StateField } from '@codemirror/state'
import type { Diagnostic as EditorDiagnostic } from '@codemirror/lint'
import DiagnosticOverview from './DiagnosticOverview'
import { setSavedSource, sourceChangeGutter, unsavedSourceLines } from '../sourceChanges'
import { declarationAt, sourceBreadcrumbs, sourceDeclarations } from '../sourceNavigation'
import { foldedRanges, unfoldAll, unfoldEffect } from '@codemirror/language'
import { foldAllSource, sourceFoldState } from '../sourceLanguage'
import { languageExtensions } from '../sourceEditorTheme'
import { refreshSourceSymbols, sourceIntelligence, type EditorActions, type SourceIndex, type SourceLocation, type SourceRenamePreview, type SourceRenameTarget, type SourceSymbolMenuTarget } from '../sourceIntelligence'
import { useSourceIndex, type SavedSourceIndexIdentity } from '../useSourceIndex'
import SourceReferences, { type ReferenceSelection } from './SourceReferences'
import SourceRename from './SourceRename'
import { CalculationDialog, modelCalculationNames } from './AnalysisDialogs'
import type { CalculationResponse, ProjectIndexProgress } from '../api'
import type { DiagramDraftProjection } from '../diagramChanges'
import SourceSymbolMenu from './SourceSymbolMenu'
import ActionMenu from './ActionMenu'
import { ContextHelp } from './HelpCenter'
import EditHistory from './EditHistory'
import RevertButton from './RevertButton'
import SaveButton from './SaveButton'
import ToolbarButton from './ToolbarButton'
import {
  Check,
  CheckCircle2,
  ChevronRight,
  Calculator,
  CircleAlert,
  ChevronsDownUp,
  ChevronsUpDown,
  Database,
  FileCheck,
  FolderCheck,
  Info,
  ListChecks,
  Loader2,
  TriangleAlert,
  XCircle,
} from 'lucide-react'
import type { Diagnostic, FileResponse, NativeValidation } from '../types'
import { cx, plural } from '../utils'

interface Props {
  readOnly?: boolean
  file: FileResponse
  diagramDraft?: FileResponse
  linkedElement?: { id: string } | null
  diagnosticFocus?: SavedDiagnosticFocus
  onCaretElement: (id: string | null) => void
  diagramVisible: boolean
  jumpLine: number | null
  jumpColumn?: number
  jumpNonce: number
  saving: boolean
  onSave: (content: string) => Promise<void>
  diskChange?: 'changed' | 'missing'
  onValidate: (content: string) => Promise<Diagnostic[]>
  onInspectDraft?: (name: string, content: string, revision: string, signal: AbortSignal) => Promise<FileResponse>
  onDraftProjectionChange?: (draft?: DiagramDraftProjection) => void
  onNativeValidate?: (content: string) => Promise<NativeValidation>
  onEvaluateCalculation?: (content: string, name: string, args: (number | boolean)[], signal: AbortSignal) => Promise<CalculationResponse>
  onIndexSource?: (content: string, signal: AbortSignal) => Promise<SourceIndex>
  onSuggestName?: EditorActions['suggestName']
  realizationLibrary?: EditorActions['realizationLibrary']
  referencesPending?: boolean
  waitForReferences?: boolean
  onWaitForReferences?: (wait: boolean) => void
  onPreviewRename?: (line: number, column: number, name: string, signal: AbortSignal) => Promise<SourceRenamePreview>
  onApplyRename?: (token: string, line: number, column: number) => Promise<void>
  sourceIndexVersion?: string
  sourceIndexIdentity?: Omit<SavedSourceIndexIdentity, 'file' | 'fileRevision'>
  projectIndex?: ProjectIndexProgress
  onRetryProjectIndex?: () => Promise<boolean>
  onOpenSource?: (location: SourceLocation) => void
  referenceSelection?: ReferenceSelection
  onReferenceSelection?: (selection?: ReferenceSelection) => void
  onReadReferenceSource?: (file: string, signal: AbortSignal) => Promise<string>
  onAssistNotice?: (message: string) => void
  onDirtyChange: (dirty: boolean) => void
  propertiesControl?: ReactNode
  versionHistory?: ReactNode
}

const linkDeclaration = StateEffect.define<{ from: number; to: number } | null>()
const linkedLine = Decoration.line({ class: 'cm-linked-declaration' })
const linkedRange = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(value, transaction) {
    if (transaction.docChanged || transaction.selection) value = Decoration.none
    for (const effect of transaction.effects) {
      if (!effect.is(linkDeclaration)) continue
      if (!effect.value) {
        value = Decoration.none
        continue
      }
      const { from, to } = effect.value
      const doc = transaction.newDoc
      const first = doc.lineAt(from).number
      const last = doc.lineAt(to - 1).number
      const lines = []
      for (let line = first; line <= last; line++) lines.push(linkedLine.range(doc.line(line).from))
      value = Decoration.set(lines)
    }
    return value
  },
  provide: field => EditorView.decorations.from(field),
})
const emptyDiagnostics: Diagnostic[] = []

const projectValidationIndicators = {
  pending: { icon: ListChecks, description: 'Project validation needed' },
  checking: { icon: Loader2, description: 'Validating project…' },
  passed: { icon: CheckCircle2, description: 'Project validation passed' },
  warnings: { icon: TriangleAlert, description: 'Project validation passed with warnings' },
  failed: { icon: XCircle, description: 'Project validation found issues' },
  unavailable: { icon: CircleAlert, description: 'Project validation unavailable' },
}

const projectIndexPhaseLabels = {
  inventory: 'Finding project model files…',
  queue: 'Waiting for the SysML checker…',
  native: 'Indexing references with the SysML checker…',
  processing: 'Preparing reference links…',
  publication: 'Saving the reference index…',
}

class ReferenceWidget extends WidgetType {
  constructor(private host: HTMLElement) { super() }
  eq(other: ReferenceWidget) { return this.host === other.host }
  toDOM() { return this.host }
}

const setReferencePeek = StateEffect.define<{ at: number; host: HTMLElement } | null>()
const referencePeekField = StateField.define<DecorationSet>({
  create: () => Decoration.none,
  update(previous, transaction) {
    if (transaction.docChanged) previous = Decoration.none
    for (const effect of transaction.effects) {
      if (!effect.is(setReferencePeek)) continue
      const peek = effect.value
      return !peek ? Decoration.none : Decoration.set([
        Decoration.widget({ widget: new ReferenceWidget(peek.host), block: true, side: 1 }).range(peek.at),
      ])
    }
    return previous
  },
  provide: field => EditorView.decorations.from(field),
})

function revealSource(view: EditorView, from: number, to = from) {
  const effects: StateEffect<unknown>[] = [EditorView.scrollIntoView(from, { y: 'center', x: 'nearest' })]
  foldedRanges(view.state).between(from, to, (start, end) => {
    if (start < (to === from ? to + 1 : to) && end > from) effects.push(unfoldEffect.of({ from: start, to: end }))
  })
  return effects
}

export default function SourceView({
  readOnly,
  file,
  diagramDraft,
  linkedElement,
  diagnosticFocus,
  onCaretElement,
  diagramVisible,
  jumpLine,
  jumpColumn = 1,
  jumpNonce,
  saving,
  onSave,
  diskChange,
  onValidate,
  onInspectDraft,
  onDraftProjectionChange,
  onNativeValidate,
  onEvaluateCalculation,
  onIndexSource,
  onSuggestName,
  realizationLibrary,
  referencesPending,
  waitForReferences,
  onWaitForReferences,
  onPreviewRename,
  onApplyRename,
  sourceIndexVersion,
  sourceIndexIdentity,
  projectIndex,
  onRetryProjectIndex,
  onOpenSource,
  referenceSelection,
  onReferenceSelection,
  onReadReferenceSource,
  onAssistNotice,
  onDirtyChange,
  propertiesControl,
  versionHistory,
}: Props) {
  const [draft, setDraft] = useState(() => normalizeSource(file.content))
  const [dirty, setDirty] = useState(false)
  const [validating, setValidating] = useState(false)
  const [checked, setChecked] = useState<{
    source: string; projection: string | FileResponse['model']; diagnostics: Diagnostic[]
  } | null>(null)
  const [validationError, setValidationError] = useState('')
  const [validationEpoch, setValidationEpoch] = useState(0)
  const [native, setNative] = useState<{ source: string; result: NativeValidation } | null>(null)
  const [nativeBusy, setNativeBusy] = useState(false)
  const [nativeError, setNativeError] = useState('')
  const nativeGeneration = useRef(0)
  useEffect(() => {
    nativeGeneration.current++
    setNative(null)
    setNativeError('')
    setNativeBusy(false)
    return () => { nativeGeneration.current++ }
  }, [draft, file.name, file.revision, sourceIndexVersion])
  const nativeCheck = async () => {
    if (!onNativeValidate) return
    const generation = ++nativeGeneration.current
    const source = draftRef.current
    setNative(null)
    setNativeError('')
    setNativeBusy(true)
    try {
      await waitForIndex()
      if (generation !== nativeGeneration.current) return
      const result = await onNativeValidate(source)
      if (generation === nativeGeneration.current && source === draftRef.current) setNative({ source, result })
    } catch (err) {
      if (generation === nativeGeneration.current) setNativeError(err instanceof Error ? err.message : String(err))
    } finally {
      if (generation === nativeGeneration.current) setNativeBusy(false)
    }
  }
  const validateRef = useRef(onValidate)
  const manualValidation = useRef(false)
  validateRef.current = onValidate
  const layoutRef = useRef<HTMLDivElement>(null)
  const viewRef = useRef<EditorView | null>(null)
  const [editor, setEditor] = useState<EditorView | null>(null)
  useLayoutEffect(() => {
    const layout = layoutRef.current
    const gutter = editor?.scrollDOM.querySelector<HTMLElement>('.cm-gutters')
    if (!layout || !gutter) return
    const alignFoldingControls = () => {
      const width = gutter.getBoundingClientRect().width
      if (width) layout.style.setProperty('--source-gutter-width', `${width}px`)
    }
    alignFoldingControls()
    if (typeof ResizeObserver === 'undefined') return
    const observer = new ResizeObserver(alignFoldingControls)
    observer.observe(gutter, { box: 'border-box' })
    return () => observer.disconnect()
  }, [editor])
  const [caret, setCaret] = useState(0)
  const [foldState, setFoldState] = useState<ReturnType<typeof sourceFoldState>>('none')
  const [overviewGeometry, setOverviewGeometry] = useState(0)
  const declarations = useMemo(() => sourceDeclarations(file), [file])
  const savedSource = useMemo(() => normalizeSource(file.content), [file.content])
  const sourceIsSaved = draft === savedSource
  const draftDeclarations = useMemo(() => diagramDraft ? sourceDeclarations(diagramDraft) : [], [diagramDraft])
  const linkedDeclarations = sourceIsSaved ? declarations : diagramDraft?.content === draft ? draftDeclarations : undefined
  const fileUnavailable = diskChange === 'missing'
  const savedIndexIdentity = sourceIndexIdentity && !diskChange && projectIndex?.state !== 'unavailable' && projectIndex?.state !== 'stale'
    ? { ...sourceIndexIdentity, file: file.name, fileRevision: file.revision }
    : undefined
  const { latest, indexFor, waitForIndex, indexRevision, indexContext, indexStatus, indexError } = useSourceIndex(
    draft, sourceIsSaved, onIndexSource, sourceIndexVersion, savedIndexIdentity)
  const [editorOpened, setEditorOpened] = useState(false)
  const [indexNoticeVisible, setIndexNoticeVisible] = useState(false)
  const [projectRetrying, setProjectRetrying] = useState(false)
  const [retrySavedDocument, setRetrySavedDocument] = useState<string>()
  const projectRecovery = useRef(false)
  const indexLoading = referencesPending || (!!onIndexSource && indexStatus === 'loading')
  const indexUnavailable = !!onIndexSource && indexStatus === 'unavailable'
  const preparingEditor = Boolean(waitForReferences && !editorOpened && (indexLoading || indexUnavailable))
  const showIndexNotice = indexUnavailable || (indexLoading && (waitForReferences || indexNoticeVisible))
  const projectIndexFailed = projectIndex?.state === 'unavailable'
  const projectIndexPending = projectIndex?.state === 'preparing' || projectIndex?.state === 'queued' ||
    projectIndex?.state === 'stale'
  const projectPhase = projectIndex?.phase ?? (projectIndex?.state === 'queued' ? 'queue' : undefined)
  const showProjectIndex = sourceIsSaved && (projectIndexPending || projectIndexFailed)
  const showProjectFailure = sourceIsSaved && projectIndexFailed
  const indexFailed = indexUnavailable || showProjectFailure
  const retryProjectAvailable = !!onRetryProjectIndex && sourceIsSaved && indexFailed
  const indexNoticeTitle = showProjectFailure ? 'Project indexing unavailable'
    : indexUnavailable ? (sourceIsSaved ? 'Reference index unavailable' : 'Draft reference links unavailable')
    : referencesPending ? 'Checking project standards…'
    : (showProjectIndex && projectPhase && projectIndexPhaseLabels[projectPhase]) ||
      (showIndexNotice ? 'Indexing references…' : 'Preparing project indexes…')
  useEffect(() => {
    if (!indexLoading) {
      setIndexNoticeVisible(false)
      return
    }
    const timer = window.setTimeout(() => setIndexNoticeVisible(true), 250)
    return () => window.clearTimeout(timer)
  }, [indexLoading])
  useEffect(() => { if (!preparingEditor) setEditorOpened(true) }, [preparingEditor])
  useEffect(() => {
    if (!sourceIsSaved) projectRecovery.current = false
    else if (projectIndexPending || projectIndexFailed) projectRecovery.current = true
    else if (projectIndex?.state === 'ready' && !indexLoading && projectRecovery.current) {
      projectRecovery.current = false
      if (indexUnavailable) void indexFor(draft, true).catch(() => {})
    }
  }, [sourceIsSaved, projectIndexPending, projectIndexFailed, projectIndex?.state, indexLoading, indexUnavailable, indexFor, draft])
  useEffect(() => {
    if (retrySavedDocument === undefined) return
    setRetrySavedDocument(undefined)
    if (retrySavedDocument === draft && sourceIsSaved && indexUnavailable) void indexFor(draft, true).catch(() => {})
  }, [retrySavedDocument, draft, sourceIsSaved, indexUnavailable, indexFor])
  const retryReferences = () => { void indexFor(draft, true).catch(() => {}) }
  const retryProject = async () => {
    if (projectRetrying || !onRetryProjectIndex) return
    setProjectRetrying(true)
    try {
      if (await onRetryProjectIndex() && indexUnavailable) setRetrySavedDocument(draft)
    } finally { setProjectRetrying(false) }
  }
  const indexed = latest.current?.document === draft ? latest.current.index : undefined
  const [evaluatingCalculation, setEvaluatingCalculation] = useState(false)
  const calculations = indexed?.symbols.filter(symbol => symbol.kind === 'CalculationDefinition' && symbol.location?.file === file.name)
    .map(symbol => symbol.qualifiedName ?? symbol.name) ?? (draft === savedSource ? modelCalculationNames(file) : [])
  const breadcrumbTrail = useMemo(() => sourceBreadcrumbs(file, declarations, indexed, sourceIsSaved),
    [file, declarations, indexed, sourceIsSaved])
  const breadcrumbs = breadcrumbTrail(caret)
  const [peek, setPeek] = useState<ReferenceSelection>()
  const [peekHost] = useState(() => document.createElement('div'))
  const [renameTarget, setRenameTarget] = useState<SourceRenameTarget>()
  const [symbolMenu, setSymbolMenu] = useState<SourceSymbolMenuTarget>()
  const closeSymbolMenu = useCallback(() => setSymbolMenu(undefined), [])
  useEffect(closeSymbolMenu, [draft, sourceIndexVersion, closeSymbolMenu])
  useEffect(() => {
    setRenameTarget(undefined)
    setPeek(undefined)
    editor?.dispatch({ effects: setReferencePeek.of(null) })
  }, [file.revision, sourceIndexVersion, editor])
  useEffect(() => { editor?.dispatch({ effects: refreshSourceSymbols.of(null) }) }, [editor, indexRevision, indexContext])
  const openLocation = (location: SourceLocation, view: EditorView) => {
    if (!location.library && location.file === file.name) {
      jumpTo(view, location.line, location.column)
    } else {
      onOpenSource?.(location)
    }
  }
  const closePeek = (view: EditorView) => {
    setPeek(undefined)
    view.dispatch({ effects: setReferencePeek.of(null) })
  }
  const closePeekFromEditor = useRef<(view: EditorView) => boolean>(() => false)
  closePeekFromEditor.current = view => {
    if (!peek) return false
    closePeek(view)
    return true
  }
  const intelligence = useRef<EditorActions>(null!)
  intelligence.current = {
    file: file.name,
    get latest() { return latest.current },
    indexFor,
    suggestName: readOnly ? undefined : onSuggestName,
    realizationLibrary,
    navigate: openLocation,
    references: (result, mode, from, view) => {
      if (mode === 'references') {
        closePeek(view)
        onReferenceSelection?.({ result, selected: -1 })
        return
      }
      const nearest = result.sites.findIndex(site => site.file === file.name && site.from >= from)
      setPeek({ result, selected: result.sites.length ? Math.max(0, nearest) : -1 })
      view.dispatch({ effects: [
        ...revealSource(view, from),
        setReferencePeek.of({ at: view.state.doc.lineAt(from).to, host: peekHost }),
      ] })
    },
    rename: onPreviewRename && onApplyRename ? (symbol, line, column) => setRenameTarget({ symbol, line, column }) : undefined,
    openSymbolMenu: setSymbolMenu,
    renameBlocked: draft !== savedSource
      ? 'Undo a manually typed rename before using Rename symbol. Save other draft edits first.'
      : saving ? 'Wait for the file to finish saving.' : undefined,
    notice: message => onAssistNotice?.(message),
  }
  const dirtyRef = useRef(dirty)
  const draftRef = useRef(draft)
  const savePending = useRef(false)
  const saveRef = useRef<() => void>(() => {})
  const navigation = useRef({ draft, linkedDeclarations, onCaretElement })
  navigation.current = { draft, linkedDeclarations, onCaretElement }
  const handleEditorUpdate = useCallback((update: ViewUpdate) => {
    if (update.selectionSet || update.docChanged) setCaret(update.state.selection.main.head)
    if (update.docChanged || foldedRanges(update.startState) !== foldedRanges(update.state)) {
      setFoldState(sourceFoldState(update.state))
    }
    if (update.heightChanged) setOverviewGeometry(value => value + 1)
    const link = navigation.current
    if (!update.selectionSet || update.docChanged || !link.linkedDeclarations || draftRef.current !== link.draft) return
    if (update.transactions.some(transaction => transaction.effects.some(effect => effect.is(linkDeclaration)))) return
    link.onCaretElement(declarationAt(link.linkedDeclarations, update.state.selection.main.head))
  }, [])

  dirtyRef.current = dirty
  draftRef.current = draft
  saveRef.current = () => {
    if (dirtyRef.current && !saving) void save()
  }

  useEffect(() => {
    if (!dirty) {
      setDraft(normalizeSource(file.content))
    }
  }, [file.content, file.revision, dirty])

  useEffect(() => {
    onDirtyChange(dirty)
  }, [dirty, onDirtyChange])

  useEffect(() => {
    if (editor) editor.dispatch({ effects: setSavedSource.of(savedSource) })
  }, [editor, savedSource])

  // Every result belongs to an exact draft. Edits, file switches and unmounts
  // invalidate the old request, including requests that finish out of order.
  const draftRevision = onDraftProjectionChange && onInspectDraft && !sourceIsSaved ? file.revision : undefined
  const validationProjection = file.projectionRevision ?? file.model
  useEffect(() => {
    const manual = manualValidation.current
    manualValidation.current = false
    setValidationError('')
    setChecked(null)
    if (fileUnavailable || (sourceIsSaved && !manual)) {
      // The file response already includes the projection diagnostics for this saved source.
      onDraftProjectionChange?.(undefined)
      setValidating(false)
      return
    }
    let cancelled = false
    const request = new AbortController()
    if (draftRevision) onDraftProjectionChange?.({ fileName: file.name, savedRevision: draftRevision, state: 'checking' })
    setValidating(true)
    const view = viewRef.current
    if (view) view.dispatch(setDiagnostics(view.state, []))
    const timer = setTimeout(async () => {
      try {
        if (draftRevision && onInspectDraft) {
          const projection = await onInspectDraft(file.name, draft, draftRevision, request.signal)
          if (cancelled || draftRef.current !== draft) return
          const diagnostics = projection.diagnostics ?? []
          setChecked({ source: draft, projection: validationProjection, diagnostics })
          onDraftProjectionChange?.(!projection.diagramNodes || diagnostics.some(diagnostic => diagnostic.severity === 'error')
            ? { fileName: file.name, savedRevision: draftRevision, state: 'unavailable' }
            : { fileName: file.name, savedRevision: draftRevision, state: 'ready', file: projection })
          return
        }
        const diagnostics = await validateRef.current(draft)
        if (!cancelled) setChecked({ source: draft, projection: validationProjection, diagnostics })
      } catch (err) {
        if (!cancelled && draftRef.current === draft) {
          setValidationError(err instanceof Error ? err.message : String(err))
          if (draftRevision) onDraftProjectionChange?.({ fileName: file.name, savedRevision: draftRevision, state: 'unavailable' })
        }
      } finally {
        if (!cancelled) setValidating(false)
      }
    }, manual ? 0 : 500)
    return () => {
      cancelled = true
      clearTimeout(timer)
      request.abort()
    }
  }, [draft, sourceIsSaved, fileUnavailable, validationEpoch, validationProjection, draftRevision, onInspectDraft, onDraftProjectionChange, file.name])

  useEffect(() => {
    if (!editor) return
    const selected = linkedDeclarations?.find(item => item.id === linkedElement?.id)
    if (selected && editor.state.doc.toString() === draft) {
      editor.dispatch({
        selection: { anchor: selected.name.from },
        effects: [...revealSource(editor, selected.from, selected.to), linkDeclaration.of(selected)],
      })
    } else {
      editor.dispatch({ effects: linkDeclaration.of(null) })
    }
  }, [editor, linkedDeclarations, linkedElement, draft])

  useEffect(() => {
    if (!jumpLine || !editor) return
    jumpTo(editor, jumpLine, jumpColumn)
  }, [jumpLine, jumpColumn, jumpNonce, file.name, editor])

  useEffect(() => {
    if (!editor || !diagnosticFocus || diagnosticFocus.file !== file.name ||
      diagnosticFocus.revision !== file.revision || draft !== savedSource ||
      editor.state.doc.toString() !== savedSource) return
    const { from, to } = savedDiagnosticRange(file.content, diagnosticFocus.diagnostic)
    jumpToRange(editor, from, to)
  }, [editor, diagnosticFocus, file.name, file.revision, file.content, draft, savedSource])

  const save = async () => {
    if (!dirty || saving || savePending.current || fileUnavailable) return
    savePending.current = true
    try {
      const source = draftRef.current
      await onSave(source)
      if (draftRef.current === source) setDirty(false)
    } catch {
      /* parent reports the error */
    } finally {
      savePending.current = false
    }
  }

  const validate = () => {
    manualValidation.current = true
    setValidationEpoch(epoch => epoch + 1)
  }

  const extensions = useMemo(
    () => [
      ...languageExtensions,
      // Keep the search state when the React adapter reconfigures after an editor update.
      search(),
      sourceIntelligence(() => intelligence.current),
      linkedRange,
      referencePeekField,
      unsavedSourceLines,
      sourceChangeGutter,
      linter(null),
      lintGutter({ hoverTime: 300 }),
      clearEditedDiagnostics,
      keymap.of(lintKeymap),
      keymap.of([
        { key: 'Escape', run: view => closePeekFromEditor.current(view) },
        {
          key: 'Mod-s',
          run: () => {
            saveRef.current()
            return true
          },
        },
      ]),
    ],
    [],
  )

  const diagnostics = checked?.source === draft && checked.projection === validationProjection ? checked.diagnostics
    : sourceIsSaved ? file.diagnostics ?? emptyDiagnostics : emptyDiagnostics
  const activeNative = native?.source === draft ? native.result : null
  const nativeWarnings = activeNative?.status === 'passed' && activeNative.diagnostics.some(issue => issue.severity === 'warning')
  const projectValidationState = nativeBusy ? 'checking'
    : nativeError || !onNativeValidate ? 'unavailable'
    : nativeWarnings ? 'warnings'
    : activeNative?.status ?? 'pending'
  const { icon: ValidationIcon, description: validationDescription } = projectValidationIndicators[projectValidationState]
  const currentFileDiagnostics = useMemo(() =>
    activeNative?.diagnostics.filter(issue => issue.file === file.name) ?? emptyDiagnostics,
  [activeNative, file.name])
  const markers = useMemo(() => editorDiagnostics(draft, diagnostics), [draft, diagnostics])
  const overviewMarkers = useMemo(() => currentFileDiagnostics.length
    ? editorDiagnostics(draft, [...diagnostics, ...currentFileDiagnostics])
    : markers, [draft, diagnostics, currentFileDiagnostics, markers])
  useEffect(() => {
    if (editor && editor.state.doc.toString() === draft) editor.dispatch(setDiagnostics(editor.state, overviewMarkers))
  }, [editor, draft, overviewMarkers])
  const errors = diagnostics.filter((d) => d.severity === 'error').length
  const warnings = diagnostics.filter((d) => d.severity === 'warning').length

  const jump = (marker?: EditorDiagnostic) => {
    const view = viewRef.current
    if (!view || !marker) return
    jumpToRange(view, marker.from, marker.to)
  }

  const runEditorCommand = (command: Command) => {
    if (!editor) return
    command(editor)
    editor.focus()
  }

  return (
    <div className="source-layout" ref={layoutRef}>
      <div className="source-toolbar">
        <div className="source-toolbar-main">
          <div className="source-toolbar-actions">
            <div className="source-fold-controls" role="group" aria-label="Code folding">
              <ToolbarButton icon={ChevronsUpDown} label="Unfold all" disabled={foldState === 'none' || foldState === 'expanded'}
                onClick={() => runEditorCommand(unfoldAll)} />
              <ToolbarButton icon={ChevronsDownUp} label="Fold all" disabled={foldState === 'none' || foldState === 'folded'}
                onClick={() => runEditorCommand(foldAllSource)} />
            </div>
            {!readOnly && <EditHistory label="Code edit history"
              onUndo={editor && !saving && !fileUnavailable && undoDepth(editor.state) > 0 ? () => runEditorCommand(undo) : undefined}
              onRedo={editor && !saving && !fileUnavailable && redoDepth(editor.state) > 0 ? () => runEditorCommand(redo) : undefined}>
              <RevertButton disabled={!dirty || saving} onClick={() => {
                if (editor && editor.state.doc.toString() !== savedSource) {
                  editor.dispatch({
                    changes: { from: 0, to: editor.state.doc.length, insert: savedSource },
                    annotations: ExternalChange.of(true),
                  })
                }
                setDraft(savedSource)
                setDirty(false)
              }} />
              <SaveButton disabled={!dirty || fileUnavailable} saving={saving} onClick={() => void save()} />
            </EditHistory>}
            <ActionMenu label="Validation" description={validationDescription} iconOnly restoreFocus
              className={`validation-menu validation-${projectValidationState}`}
              trigger={<ValidationIcon size={15} aria-hidden="true" />}>
              <button type="button" aria-label="Check current file" disabled={fileUnavailable} onClick={validate}>
                <FileCheck size={15} aria-hidden="true" />
                <span>Check current file<small>Runs automatically as you type.</small></span>
              </button>
              <button type="button" aria-label="Validate project" onClick={() => void nativeCheck()} disabled={nativeBusy || !onNativeValidate}>
                <FolderCheck size={15} aria-hidden="true" />
                <span>{nativeBusy ? 'Validating project…' : 'Validate project'}<small>Checks all project files with the official SysML checker.</small></span>
              </button>
              {onWaitForReferences && <button type="button" aria-label="Wait for reference index"
                aria-pressed={Boolean(waitForReferences)}
                onClick={() => onWaitForReferences(!waitForReferences)}>
                <Database size={15} aria-hidden="true" />
                <span>Wait for reference index<small>Applies when opening Code or Split.</small></span>
                {waitForReferences && <Check size={15} aria-hidden="true" className="validation-option-check" />}
              </button>}
            </ActionMenu>
            {!!calculations.length && onEvaluateCalculation && <ToolbarButton icon={Calculator} label="Evaluate calculation"
              onClick={() => setEvaluatingCalculation(true)} />}
            {propertiesControl}
          </div>
          <div className="source-toolbar-status">
            {dirty ? (
              <span className="source-draft-status">{diagramVisible && !diskChange ? 'Diagram shows saved source' : 'Unsaved changes'}</span>
            ) : readOnly ? <span className="badge badge-muted">Read only</span> : !diskChange && (
              <span className="badge badge-success source-sync-status"><CheckCircle2 size={10} /> synced</span>
            )}
            <span className="source-line-count">{plural(draft.split('\n').length, 'line')}</span>
          </div>
        </div>
        {versionHistory && <div className="source-toolbar-history">{versionHistory}</div>}
        <ContextHelp label="Code" topic="use-the-code-toolbar" />
      </div>

      {!fileUnavailable && (showIndexNotice || showProjectIndex) &&
      <div className="source-index-notice" data-unavailable={indexFailed || undefined}>
        <div role="status">
          {indexFailed ? <TriangleAlert size={15} aria-hidden="true" />
            : <Loader2 size={15} className="spin" aria-hidden="true" />}
          <strong>{indexNoticeTitle}</strong>
          {showProjectFailure && projectIndex.failure ? <span>{projectIndex.failure.message}</span>
            : indexUnavailable && indexError && <span>{indexError}</span>}
          {showProjectIndex && projectIndexPending && projectIndex.total > 0 && (!projectPhase || projectIndex.completed > 0) &&
            <span>{projectIndex.completed} of {projectIndex.total} model files prepared</span>}
        </div>
        {(retryProjectAvailable || indexUnavailable || preparingEditor) && <div className="source-index-actions">
          {retryProjectAvailable
            ? <button type="button" className="btn btn-xs" onClick={() => void retryProject()}
              disabled={projectRetrying}>Retry project indexing</button>
            : indexUnavailable && <button type="button" className="btn btn-xs" onClick={retryReferences}>Retry</button>}
          {preparingEditor && <button type="button" className="btn btn-xs" onClick={() => setEditorOpened(true)}>Open Code now</button>}
        </div>}
      </div>}

      <nav className="source-breadcrumbs" aria-label="Code location" aria-hidden={!breadcrumbs.length || undefined}>
        {breadcrumbs.map(({ id, name, path, line, column }, index) => <span className="source-crumb" key={id}>
          {index > 0 && <ChevronRight size={11} aria-hidden="true" />}
          <button className="source-crumb-link" type="button" title={path ?? name}
            aria-current={index === breadcrumbs.length - 1 ? 'location' : undefined}
            onClick={() => { if (editor) jumpTo(editor, line, column) }}>{name}</button>
        </span>)}
      </nav>

      <div className={cx('source-workarea', referenceSelection && 'with-references')}>
      <div className="source-editor" data-preparing={preparingEditor || undefined}
        inert={preparingEditor || undefined} aria-hidden={preparingEditor || undefined}>
        <CodeMirror
          value={draft}
          height="100%"
          readOnly={saving || readOnly || fileUnavailable}
          onUpdate={handleEditorUpdate}
          theme="none"
          extensions={extensions}
          basicSetup={{
            lineNumbers: true,
            foldGutter: true,
            highlightActiveLine: true,
            highlightActiveLineGutter: true,
            bracketMatching: false,
            closeBrackets: true,
            autocompletion: false,
            searchKeymap: true,
          }}
          onChange={(value) => {
            if (value !== draftRef.current) {
              draftRef.current = value
              if (value !== savedSource) onDraftProjectionChange?.({ fileName: file.name, savedRevision: file.revision, state: 'checking' })
              else onDraftProjectionChange?.(undefined)
              setPeek(undefined)
              onReferenceSelection?.(undefined)
            }
            setDraft(value)
            setDirty(value !== normalizeSource(file.content))
          }}
          onCreateEditor={(view) => {
            viewRef.current = view
            setEditor(view)
            setFoldState(sourceFoldState(view.state))
          }}
        />
        <DiagnosticOverview editor={editor} diagnostics={overviewMarkers} geometry={overviewGeometry} onJump={jump} />
      </div>
      {!preparingEditor && referenceSelection && <SourceReferences selection={referenceSelection} file={file.name} draft={draft} keyboard={!peek}
        onPick={index => {
          if (!editor) return
          const site = referenceSelection.result.sites[index]
          onReferenceSelection?.({ ...referenceSelection, selected: index })
          openLocation({ file: site.file, library: false, line: site.line, column: site.column }, editor)
        }}
        onClose={() => { onReferenceSelection?.(undefined); editor?.focus() }} />}
      </div>

      <div className="diag-panel">
        {(nativeBusy || nativeError || native?.source === draft) && <div className="diag-panel-head" role="status" aria-live="polite" data-testid="native-status">
          <Info size={13} />
          <span>{nativeBusy ? 'Checking project with the official SysML pilot…'
            : nativeError ? `Project validation unavailable: ${nativeError}`
            : native?.source === draft ? native.result.status === 'unavailable'
              ? `Project validation unavailable: ${native.result.error ?? 'Checker did not complete'}`
              : `Official release ${native.result.release.release}: ${native.result.status === 'passed' ? 'passed' : 'issues found'} · ${plural(native.result.filesChecked, 'file')} in this snapshot${native.result.libraryDiagnostics?.length ? ` · ${plural(native.result.libraryDiagnostics.length, 'official library issue')}` : ''}`
            : 'Native SysML validation: not checked for this draft.'}</span>
          {native?.source === draft && native.result.status !== 'unavailable' &&
            <span className="mono" title={`${native.result.release.releaseContents}. Snapshot ${native.result.sourceSHA256}`}>
              {native.result.sourceSHA256.slice(0, 8)}
            </span>}
        </div>}
        {native?.source === draft && (native.result.libraryDiagnostics ?? []).map((d, i) => (
          <div className="diag-item" key={`library-${i}`}>
            <Info size={12} />
            <span className="where">{d.file}:{d.line}</span>
            <span>{d.message}</span><span className="badge badge-muted">Official library</span>
          </div>
        ))}
        {native?.source === draft && native.result.diagnostics.map((d, i) => (
          <button className="diag-item" key={`native-${i}`} type="button" disabled={d.file !== file.name}
            onClick={() => jump(editorDiagnostics(draft, [d])[0])}>
            <span className={`diag-icon ${d.severity}`}>{d.severity === 'error' ? <XCircle size={12} /> : <Info size={12} />}</span>
            <span className="where">{d.file}:{d.line}</span>
            <span>{d.message}</span>
            <span className="badge badge-muted">{d.source || 'Official pilot'}</span>
          </button>
        ))}
        <div className="diag-panel-head" role="status" aria-live="polite" data-testid="projection-status">
          {validationError || errors > 0 ? (
            <XCircle size={13} className="diag-icon error" />
          ) : warnings > 0 ? (
            <TriangleAlert size={13} className="diag-icon warning" />
          ) : (
            <CheckCircle2 size={13} style={{ color: 'var(--success)' }} />
          )}
          <span>
            {validating
              ? 'Checking current source…'
              : validationError
              ? `Validation unavailable: ${validationError}`
              : diagnostics.length === 0
              ? 'No issues found by SkyView’s partial parser.'
              : `Current file: ${plural(errors, 'error')}, ${plural(warnings, 'warning')}`}
          </span>
          {diagnostics.length > 0 && (
            <span style={{ marginLeft: 'auto', color: 'var(--text-dim)' }}>click a row to jump</span>
          )}
        </div>
        {diagnostics.map((d, i) => (
          <button key={i} type="button" className="diag-item" onClick={() => jump(markers[i])} title={markers[i]?.message}>
            <span className={`diag-icon ${d.severity}`}>
              {d.severity === 'error' ? (
                <XCircle size={12} />
              ) : d.severity === 'warning' ? (
                <TriangleAlert size={12} />
              ) : (
                <Info size={12} />
              )}
            </span>
            <span className="where">
              {editorLocation(draft, markers[i]?.from ?? 0)}
            </span>
            <span style={{ flex: 1 }}>{d.message}{d.hint && <span className="diag-hint">Next step: {d.hint}</span>}</span>
            <CircleAlert size={11} style={{ color: 'var(--text-dim)' }} />
          </button>
        ))}
      </div>
      {symbolMenu && <SourceSymbolMenu target={symbolMenu} onDismiss={closeSymbolMenu} />}
      {evaluatingCalculation && onEvaluateCalculation && createPortal(<CalculationDialog file={file.name} names={calculations}
        evaluate={(name, args, signal) => onEvaluateCalculation(draft, name, args, signal)}
        onClose={() => setEvaluatingCalculation(false)} />, document.body)}
      {renameTarget && onPreviewRename && onApplyRename && createPortal(
        <SourceRename originalName={renameTarget.symbol.name} qualifiedName={renameTarget.symbol.qualifiedName}
          preview={(name, signal) => onPreviewRename(renameTarget.line, renameTarget.column, name, signal)}
          apply={token => onApplyRename(token, renameTarget.line, renameTarget.column)}
          onClose={() => setRenameTarget(undefined)} />, document.body,
      )}
      {peek && editor && createPortal(<SourceReferences selection={peek} file={file.name} draft={draft} peek keyboard
        read={onReadReferenceSource}
        onPick={(index, open) => {
          if (!open) {
            setPeek({ ...peek, selected: index })
            return
          }
          const site = peek.result.sites[index]
          closePeek(editor)
          openLocation({ file: site.file, library: false, line: site.line, column: site.column }, editor)
        }}
        onClose={() => { closePeek(editor); editor.focus() }} />, peekHost)}
    </div>
  )
}

function jumpTo(view: EditorView, lineNumber: number, column: number) {
  const line = view.state.doc.line(Math.max(1, Math.min(lineNumber, view.state.doc.lines)))
  const anchor = Math.min(line.to, line.from + Math.max(0, column - 1))
  jumpToRange(view, anchor, anchor)
}

function jumpToRange(view: EditorView, from: number, to: number) {
  view.dispatch({ selection: { anchor: from, head: to }, effects: revealSource(view, from, to) })
  view.focus()
}

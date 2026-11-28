import { useCallback, useEffect, useMemo, useRef, useState, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import CodeMirror from '@uiw/react-codemirror'
import { redo, redoDepth, undo, undoDepth } from '@codemirror/commands'
import { linter, lintGutter, lintKeymap, setDiagnostics } from '@codemirror/lint'
import { clearEditedDiagnostics, editorDiagnostics, editorLocation, normalizeSource } from '../sourceDiagnostics'
import { Decoration, EditorView, keymap, type Command, type DecorationSet, type ViewUpdate } from '@codemirror/view'
import { StateEffect, StateField } from '@codemirror/state'
import type { Diagnostic as EditorDiagnostic } from '@codemirror/lint'
import DiagnosticOverview from './DiagnosticOverview'
import UnsavedDot from './UnsavedDot'
import { setSavedSource, unsavedSourceLines } from '../sourceChanges'
import { declarationAt, sourceDeclarations } from '../sourceNavigation'
import { foldedRanges, HighlightStyle, syntaxHighlighting, unfoldAll, unfoldEffect } from '@codemirror/language'
import { foldAllSource, sysmlFolding, sysmlLanguage } from '../sourceLanguage'
import { sourceIntelligence, type EditorActions, type SourceIndex, type SourceLocation, type SourceSite, type SourceSymbol } from '../sourceIntelligence'
import { useSourceIndex } from '../useSourceIndex'
import Modal from './Modal'
import SourceReferenceDocument from './SourceReferenceDocument'
import { tags } from '@lezer/highlight'
import {
  CheckCircle2,
  CircleAlert,
  ChevronsDownUp,
  ChevronsUpDown,
  Code2,
  Info,
  PanelRight,
  Redo2,
  RotateCcw,
  Save,
  TriangleAlert,
  Undo2,
  XCircle,
} from 'lucide-react'
import type { Diagnostic, FileResponse, NativeValidation } from '../types'
import { cx, plural } from '../utils'

interface Props {
  file: FileResponse
  linkedElement?: { id: string } | null
  onCaretElement: (id: string | null) => void
  diagramVisible: boolean
  propertiesAvailable: boolean
  propertiesOpen: boolean
  onToggleProperties: () => void
  jumpLine: number | null
  jumpColumn?: number
  jumpNonce: number
  saving: boolean
  onSave: (content: string) => Promise<void>
  onValidate: (content: string) => Promise<Diagnostic[]>
  onNativeValidate?: (content: string) => Promise<NativeValidation>
  onIndexSource?: (content: string, signal: AbortSignal) => Promise<SourceIndex>
  sourceIndexVersion?: string
  onReadSource?: (location: SourceLocation, signal: AbortSignal) => Promise<string>
  onOpenSource?: (location: SourceLocation) => void
  onAssistNotice?: (message: string) => void
  onDirtyChange: (dirty: boolean) => void
  versionHistory?: ReactNode
}

const highlightStyle = HighlightStyle.define([
  { tag: tags.keyword, color: 'var(--syntax-keyword)', fontWeight: '600' },
  { tag: tags.modifier, color: 'var(--syntax-modifier)' },
  { tag: tags.controlKeyword, color: 'var(--syntax-control)', fontWeight: '600' },
  { tag: tags.namespace, color: 'var(--syntax-namespace)' },
  { tag: tags.definition(tags.typeName), color: 'var(--syntax-type)', fontWeight: '600' },
  { tag: tags.typeName, color: 'var(--syntax-type)' },
  { tag: tags.propertyName, color: 'var(--syntax-property)' },
  { tag: tags.labelName, color: 'var(--syntax-label)' },
  { tag: tags.string, color: 'var(--syntax-string)' },
  { tag: tags.number, color: 'var(--syntax-number)' },
  { tag: tags.bool, color: 'var(--syntax-number)' },
  { tag: tags.comment, color: 'var(--syntax-comment)', fontStyle: 'italic' },
  { tag: tags.variableName, color: 'var(--syntax-name)' },
  { tag: tags.operator, color: 'var(--syntax-operator)' },
  { tag: tags.bracket, color: 'var(--text-muted)' },
])

const cmTheme = EditorView.theme(
  {
    '&': { backgroundColor: 'transparent', color: 'var(--text)', height: '100%' },
    '.cm-content': { caretColor: 'var(--accent)' },
    '.cm-scroller': { overflow: 'auto' },
    '.cm-gutters': {
      backgroundColor: 'var(--source-surface)',
      color: 'var(--text-dim)',
      borderRight: '1px solid var(--border)',
    },
    '.cm-activeLine': {
      backgroundColor: 'color-mix(in srgb, var(--accent-soft) 45%, transparent)',
    },
    '.cm-activeLineGutter': { backgroundColor: 'var(--bg-hover)', color: 'var(--text)' },
    '.cm-selectionBackground, .cm-content ::selection': {
      backgroundColor: 'var(--accent-soft) !important',
    },
    '.cm-cursor': { borderLeftColor: 'var(--accent)' },
    '.cm-foldPlaceholder': {
      backgroundColor: 'var(--bg-hover)',
      border: '1px solid var(--border)',
      color: 'var(--text-muted)',
    },
    '.cm-tooltip': {
      backgroundColor: 'var(--bg-elev)',
      border: '1px solid var(--border-strong)',
      color: 'var(--text)',
    },
    '.cm-tooltip-autocomplete ul li[aria-selected]': {
      backgroundColor: 'var(--accent-soft)',
      color: 'var(--text)',
    },
  },
  { dark: false },
)
const languageExtensions = [sysmlLanguage, sysmlFolding, syntaxHighlighting(highlightStyle), cmTheme]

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

function revealSource(view: EditorView, from: number, to = from) {
  const effects: StateEffect<unknown>[] = [EditorView.scrollIntoView(from, { y: 'center', x: 'nearest' })]
  foldedRanges(view.state).between(from, to, (start, end) => {
    if (start < (to === from ? to + 1 : to) && end > from) effects.push(unfoldEffect.of({ from: start, to: end }))
  })
  return effects
}

export default function SourceView({
  file,
  linkedElement,
  onCaretElement,
  diagramVisible,
  propertiesAvailable,
  propertiesOpen,
  onToggleProperties,
  jumpLine,
  jumpColumn = 1,
  jumpNonce,
  saving,
  onSave,
  onValidate,
  onNativeValidate,
  onIndexSource,
  sourceIndexVersion,
  onReadSource,
  onOpenSource,
  onAssistNotice,
  onDirtyChange,
  versionHistory,
}: Props) {
  const [draft, setDraft] = useState(() => normalizeSource(file.content))
  const [dirty, setDirty] = useState(false)
  const [validating, setValidating] = useState(true)
  const [checked, setChecked] = useState<{ source: string; diagnostics: Diagnostic[] } | null>(null)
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
  }, [draft, file.name, file.revision])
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
  const viewRef = useRef<EditorView | null>(null)
  const [editor, setEditor] = useState<EditorView | null>(null)
  const [overviewGeometry, setOverviewGeometry] = useState(0)
  const declarations = useMemo(() => sourceDeclarations(file), [file])
  const savedSource = useMemo(() => normalizeSource(file.content), [file.content])
  const { latest, indexFor, waitForIndex } = useSourceIndex(draft, draft === savedSource, onIndexSource, sourceIndexVersion)
  const [referenceDocument, setReferenceDocument] = useState<SourceLocation>()
  const [referenceList, setReferenceList] = useState<{ symbol: SourceSymbol; sites: SourceSite[]; truncated: boolean }>()
  const openLocation = (location: SourceLocation, view: EditorView) => {
    setReferenceList(undefined)
    if (!location.library && location.file === file.name) {
      jumpTo(view, location.line, location.column)
    } else if (location.library || location.file.endsWith('.kerml')) {
      setReferenceDocument(location)
    } else {
      onOpenSource?.(location)
    }
  }
  const intelligence = useRef<EditorActions>(null!)
  intelligence.current = {
    file: file.name,
    get latest() { return latest.current },
    indexFor,
    navigate: openLocation,
    references: (symbol, sites, truncated) => setReferenceList({ symbol, sites, truncated }),
    notice: message => onAssistNotice?.(message),
  }
  const dirtyRef = useRef(dirty)
  const draftRef = useRef(draft)
  const saveRef = useRef<() => void>(() => {})
  const navigation = useRef({ savedSource, declarations, onCaretElement })
  navigation.current = { savedSource, declarations, onCaretElement }
  const handleEditorUpdate = useCallback((update: ViewUpdate) => {
    if (update.heightChanged) setOverviewGeometry(value => value + 1)
    const link = navigation.current
    if (!update.selectionSet || update.docChanged || draftRef.current !== link.savedSource) return
    if (update.transactions.some(transaction => transaction.effects.some(effect => effect.is(linkDeclaration)))) return
    link.onCaretElement(declarationAt(link.declarations, update.state.selection.main.head))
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
  useEffect(() => {
    let cancelled = false
    setValidating(true)
    setValidationError('')
    setChecked(null)
    const view = viewRef.current
    if (view) view.dispatch(setDiagnostics(view.state, []))
    const delay = manualValidation.current ? 0 : 500
    manualValidation.current = false
    const timer = setTimeout(async () => {
      try {
        const diagnostics = await validateRef.current(draft)
        if (!cancelled) setChecked({ source: draft, diagnostics })
      } catch (err) {
        if (!cancelled) setValidationError(err instanceof Error ? err.message : String(err))
      } finally {
        if (!cancelled) setValidating(false)
      }
    }, delay)
    return () => { cancelled = true; clearTimeout(timer) }
  }, [draft, validationEpoch])

  useEffect(() => {
    if (!editor) return
    const selected = draft === savedSource ? declarations.find(item => item.id === linkedElement?.id) : undefined
    if (selected && editor.state.doc.toString() === savedSource) {
      editor.dispatch({
        selection: { anchor: selected.name.from },
        effects: [...revealSource(editor, selected.from, selected.to), linkDeclaration.of(selected)],
      })
    } else {
      editor.dispatch({ effects: linkDeclaration.of(null) })
    }
  }, [editor, declarations, linkedElement, draft, savedSource])

  useEffect(() => {
    if (!jumpLine || !editor) return
    jumpTo(editor, jumpLine, jumpColumn)
  }, [jumpLine, jumpColumn, jumpNonce, file.name, editor])

  const save = async () => {
    if (!dirty || saving) return
    try {
      const source = draftRef.current
      await onSave(source)
      if (draftRef.current === source) setDirty(false)
    } catch {
      /* parent reports the error */
    }
  }

  const validate = () => {
    manualValidation.current = true
    setValidationEpoch(epoch => epoch + 1)
  }

  const extensions = useMemo(
    () => [
      ...languageExtensions,
      sourceIntelligence(() => intelligence.current),
      linkedRange,
      unsavedSourceLines,
      linter(null),
      lintGutter({ hoverTime: 300 }),
      clearEditedDiagnostics,
      keymap.of(lintKeymap),
      keymap.of([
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

  const diagnostics = checked?.source === draft ? checked.diagnostics : emptyDiagnostics
  const activeNative = native?.source === draft ? native.result : null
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
    view.dispatch({
      selection: { anchor: marker.from, head: marker.to },
      effects: revealSource(view, marker.from),
    })
    view.focus()
  }

  const runEditorCommand = (command: Command) => {
    if (!editor) return
    command(editor)
    editor.focus()
  }

  return (
    <div className="source-layout">
      <div className="source-toolbar">
        <div className="source-document">
          <span className="section-title"><Code2 size={13} /> Source</span>
          <span className="badge badge-muted mono source-file" title={file.name}>
            {file.name}{dirty && <UnsavedDot label="Unsaved source edits" />}
          </span>
          {dirty ? (
            <span className="source-draft-status">{diagramVisible ? 'Diagram shows saved source' : 'Unsaved changes'}</span>
          ) : (
            <span className="badge badge-success source-sync-status"><CheckCircle2 size={10} /> synced</span>
          )}
          <span className="source-line-count">{plural(draft.split('\n').length, 'line')}</span>
        </div>
        <div className="source-toolbar-actions">
          <div className="view-history" role="group" aria-label="Source edit history">
            <button type="button" className="icon-button tooltip" aria-label="Undo" data-tip="Undo"
              disabled={!editor || saving || undoDepth(editor.state) === 0} onClick={() => runEditorCommand(undo)}>
              <Undo2 size={15} aria-hidden="true" />
            </button>
            <button type="button" className="icon-button tooltip" aria-label="Redo" data-tip="Redo"
              disabled={!editor || saving || redoDepth(editor.state) === 0} onClick={() => runEditorCommand(redo)}>
              <Redo2 size={15} aria-hidden="true" />
            </button>
            <button type="button" className="btn btn-sm" disabled={!dirty || saving} onClick={() => {
              setDraft(normalizeSource(file.content))
              setDirty(false)
            }}><RotateCcw size={13} /> Revert</button>
            <button type="button" className="btn btn-sm btn-primary" onClick={() => void save()} disabled={!dirty || saving}>
              <Save size={13} /> {saving ? 'Saving…' : 'Save'}
            </button>
          </div>
          <div className="source-toolbar-group" role="group" aria-label="Validation">
            <button type="button" className="btn btn-sm" onClick={validate}>
              <Info size={13} /> {validating ? 'Checking…' : 'Quick check'}
            </button>
            <button type="button" className="btn btn-sm" onClick={() => void nativeCheck()} disabled={nativeBusy || !onNativeValidate}
              title="Check the complete project and this draft with the pinned official SysML pilot">
              <CheckCircle2 size={13} /> {nativeBusy ? 'Native check…' : 'Native check'}
            </button>
          </div>
          <div className="source-toolbar-group" role="group" aria-label="Code folding">
            <button type="button" className="icon-button tooltip" aria-label="Fold all" data-tip="Fold all"
              disabled={!editor} onClick={() => runEditorCommand(foldAllSource)}>
              <ChevronsDownUp size={15} aria-hidden="true" />
            </button>
            <button type="button" className="icon-button tooltip" aria-label="Unfold all" data-tip="Unfold all"
              disabled={!editor} onClick={() => runEditorCommand(unfoldAll)}>
              <ChevronsUpDown size={15} aria-hidden="true" />
            </button>
          </div>
          {versionHistory}
          <button id="properties-toggle" type="button" className="icon-button tooltip" aria-label="Element properties"
            aria-controls="element-properties" aria-pressed={propertiesOpen}
            data-tip={propertiesOpen ? 'Hide element properties' : 'Show element properties'}
            onClick={onToggleProperties} disabled={!propertiesAvailable && !propertiesOpen}>
            <PanelRight size={15} aria-hidden="true" />
          </button>
        </div>
      </div>

      <div className="source-editor">
        <CodeMirror
          value={draft}
          height="100%"
          readOnly={saving}
          onUpdate={handleEditorUpdate}
          theme="none"
          extensions={extensions}
          basicSetup={{
            lineNumbers: true,
            foldGutter: true,
            highlightActiveLine: true,
            highlightActiveLineGutter: true,
            bracketMatching: true,
            closeBrackets: true,
            autocompletion: false,
            searchKeymap: true,
          }}
          onChange={(value) => {
            setDraft(value)
            setDirty(value !== normalizeSource(file.content))
          }}
          onCreateEditor={(view) => {
            viewRef.current = view
            setEditor(view)
          }}
        />
        <DiagnosticOverview editor={editor} diagnostics={overviewMarkers} geometry={overviewGeometry} onJump={jump} />
      </div>

      <div className="diag-panel">
        <div className="diag-panel-head" role="status" aria-live="polite" data-testid="native-status">
          <Info size={13} />
          <span>{nativeBusy ? 'Checking project with the official SysML pilot…'
            : nativeError ? `Native check unavailable: ${nativeError}`
            : native?.source === draft ? native.result.status === 'unavailable'
              ? `Native check unavailable: ${native.result.error ?? 'Checker did not complete'}`
              : `Official release ${native.result.release.release}: ${native.result.status === 'passed' ? 'passed' : 'issues found'} · ${plural(native.result.filesChecked, 'file')} in this snapshot${native.result.libraryDiagnostics?.length ? ` · ${plural(native.result.libraryDiagnostics.length, 'official library issue')}` : ''}`
            : 'Native SysML validation: not checked for this draft.'}</span>
          {native?.source === draft && native.result.status !== 'unavailable' &&
            <span className="mono" title={`${native.result.release.releaseContents}. Snapshot ${native.result.sourceSHA256}`}>
              {native.result.sourceSHA256.slice(0, 8)}
            </span>}
        </div>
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
              : `Quick check: ${plural(errors, 'error')}, ${plural(warnings, 'warning')}`}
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
            <span style={{ flex: 1 }}>{d.message}{d.hint && <span className="diag-hint">Suggested fix: {d.hint}</span>}</span>
            <CircleAlert size={11} style={{ color: 'var(--text-dim)' }} />
          </button>
        ))}
      </div>
      {referenceDocument && onReadSource && createPortal(
        <SourceReferenceDocument location={referenceDocument} read={onReadSource} extensions={languageExtensions}
          onClose={() => setReferenceDocument(undefined)} />, document.body,
      )}
      {referenceList && createPortal(
        <Modal title="Find references" subtitle={referenceList.symbol.qualifiedName ?? referenceList.symbol.name}
          onClose={() => setReferenceList(undefined)}>
          {referenceList.sites.length === 0 && <p>No references in the indexed project files.</p>}
          {referenceList.truncated && <p>The project index reached its size limit. More references may exist.</p>}
          <ul className="source-reference-list">
            {referenceList.sites.map(site => <li key={`${site.file}:${site.from}`}>
              <button type="button" className="btn btn-sm" onClick={() => {
                if (editor) openLocation({ file: site.file, library: false, line: site.line, column: site.column }, editor)
              }}>{site.file}:{site.line}:{site.column}</button>
            </li>)}
          </ul>
        </Modal>, document.body,
      )}
    </div>
  )
}

function jumpTo(view: EditorView, lineNumber: number, column: number) {
  const line = view.state.doc.line(Math.max(1, Math.min(lineNumber, view.state.doc.lines)))
  const anchor = Math.min(line.to, line.from + Math.max(0, column - 1))
  view.dispatch({ selection: { anchor }, effects: revealSource(view, anchor) })
  view.focus()
}

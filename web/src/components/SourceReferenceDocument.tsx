import { useCallback, useEffect, useMemo, useRef, useState } from 'react'
import CodeMirror from '@uiw/react-codemirror'
import { EditorView } from '@codemirror/view'
import { refreshSourceSymbols, sourceIntelligence, type EditorActions, type SourceLocation } from '../sourceIntelligence'
import { languageExtensions, sourceEditorTheme } from '../sourceEditorTheme'
import { getLibrarySourceIndex } from '../api'
import { useSourceIndex } from '../useSourceIndex'
import { normalizeSource } from '../sourceDiagnostics'
import Modal from './Modal'

export default function SourceReferenceDocument({ location, read, onNavigate, onClose }: {
  location: SourceLocation
  read: (location: SourceLocation, signal: AbortSignal) => Promise<string>
  onNavigate: (location: SourceLocation) => void
  onClose: () => void
}) {
  const [content, setContent] = useState<string>()
  const [error, setError] = useState('')
  const [notice, setNotice] = useState('')
  const [editor, setEditor] = useState<EditorView>()
  const { file, library, line, column, artifact } = location
  const metadata = file.endsWith('.json')
  useEffect(() => {
    const request = new AbortController()
    read({ file, library, artifact, line: 1, column: 1 }, request.signal).then(text => {
      if (!request.signal.aborted) setContent(normalizeSource(text))
    }).catch(failure => {
      if (!request.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    })
    return () => request.abort()
  }, [file, library, artifact, read])
  const loadIndex = useCallback((_document: string, signal: AbortSignal) => getLibrarySourceIndex(file, signal), [file])
  const indexing = library && !metadata && content !== undefined
  const { latest, indexFor, indexRevision, indexStatus, indexError } = useSourceIndex(content ?? '', true, indexing ? loadIndex : undefined, file)
  const actions = useRef<EditorActions>(null!)
  actions.current = { file, get latest() { return latest.current }, indexFor, notice: setNotice,
    navigate: target => { setNotice(''); onNavigate(target) } }
  const extensions = useMemo(() => metadata || (artifact && !file.endsWith('.kerml')) ? [sourceEditorTheme]
    : [...languageExtensions, ...(library ? sourceIntelligence(() => actions.current) : [])], [library, metadata, artifact, file])
  useEffect(() => { editor?.dispatch({ effects: refreshSourceSymbols.of(null) }) }, [editor, indexRevision])
  useEffect(() => {
    if (!editor) return
    const target = editor.state.doc.line(Math.max(1, Math.min(line, editor.state.doc.lines)))
    const anchor = Math.min(target.to, target.from + Math.max(0, column - 1))
    editor.dispatch({ selection: { anchor }, effects: EditorView.scrollIntoView(anchor, { y: 'center' }) })
  }, [editor, line, column])

  return <Modal title={file.split('/').at(-1) ?? file} wide onClose={onClose}
    subtitle={`${file} · Read only`}>
    {error ? <p role="alert">{error}</p> : content === undefined ? <p role="status">Loading source…</p> :
      <div className="source-editor source-reference-editor">
        <CodeMirror value={content} theme="none" height="100%" readOnly extensions={extensions}
          basicSetup={{ autocompletion: false, highlightActiveLine: true, foldGutter: !metadata, bracketMatching: metadata }}
          onCreateEditor={setEditor} />
      </div>}
    {indexing && indexStatus === 'loading' && <p className="explorer-message" role="status">Indexing references…</p>}
    {indexing && indexStatus === 'unavailable' && <button className="btn btn-sm" title={indexError}
      onClick={() => void indexFor(content).catch(() => {})}>Retry reference links</button>}
    {notice && <p role="status">{notice}</p>}
  </Modal>
}

import { useEffect, useState } from 'react'
import CodeMirror from '@uiw/react-codemirror'
import type { Extension } from '@codemirror/state'
import { EditorView } from '@codemirror/view'
import type { SourceLocation } from '../sourceIntelligence'
import Modal from './Modal'

export default function SourceReferenceDocument({ location, read, extensions, onClose }: {
  location: SourceLocation
  read: (location: SourceLocation, signal: AbortSignal) => Promise<string>
  extensions: Extension[]
  onClose: () => void
}) {
  const [content, setContent] = useState<string>()
  const [error, setError] = useState('')
  useEffect(() => {
    const request = new AbortController()
    read(location, request.signal).then(text => {
      if (!request.signal.aborted) setContent(text)
    }).catch(failure => {
      if (!request.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    })
    return () => request.abort()
  }, [location, read])

  return <Modal title={location.file.split('/').at(-1) ?? location.file} wide onClose={onClose}
    subtitle={location.library ? 'Official standard library · Read only' : 'Project KerML source · Read only'}>
    {error ? <p role="alert">{error}</p> : content === undefined ? <p role="status">Loading source…</p> :
      <div className="source-editor source-reference-editor">
        <CodeMirror value={content} theme="none" height="100%" readOnly extensions={extensions}
          basicSetup={{ autocompletion: false, highlightActiveLine: true, foldGutter: true }}
          onCreateEditor={view => {
            const line = view.state.doc.line(Math.max(1, Math.min(location.line, view.state.doc.lines)))
            const anchor = Math.min(line.to, line.from + Math.max(0, location.column - 1))
            view.dispatch({ selection: { anchor }, effects: EditorView.scrollIntoView(anchor, { y: 'center' }) })
          }} />
      </div>}
  </Modal>
}

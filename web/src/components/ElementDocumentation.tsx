import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { defaultKeymap } from '@codemirror/commands'
import { EditorView, keymap } from '@codemirror/view'
import CodeMirror, { ExternalChange } from '@uiw/react-codemirror'
import { renderDocumentation } from '../documentationMarkdown'

const editorExtensions = [
  keymap.of(defaultKeymap),
  EditorView.lineWrapping,
  EditorView.contentAttributes.of({ 'aria-label': 'Documentation Markdown', spellcheck: 'false' }),
]

export function DocumentationPreview({ value }: { value: string }) {
  return <div className="element-doc-preview" dangerouslySetInnerHTML={{ __html: renderDocumentation(value) }} />
}

export default function ElementDocumentation({ value, onChange, disabled = false, actions }: {
  value: string
  onChange?: (value: string) => void
  disabled?: boolean
  actions?: ReactNode
}) {
  const [mode, setMode] = useState<'code' | 'preview'>('preview')
  const [editor, setEditor] = useState<EditorView>()
  const initialValue = useRef(value)
  const editing = mode === 'code'
  const canEdit = !!onChange && !disabled

  useLayoutEffect(() => {
    if (!editor || value === editor.state.doc.toString()) return
    // Undo and redo must reach the editor immediately, even during the wrapper's typing delay.
    editor.dispatch({
      changes: { from: 0, to: editor.state.doc.length, insert: value },
      annotations: ExternalChange.of(true),
    })
  }, [editor, value])

  return (
    <section className="field element-doc" aria-label="Documentation">
      <div className="element-doc-header">
        <span className="field-label">Documentation</span>
        <div className="element-doc-actions">
          {actions}
          <div className="segmented" role="group" aria-label="Documentation view">
            <button type="button" aria-pressed={editing} className={editing ? 'active' : ''}
              onClick={() => { setMode('code'); editor?.requestMeasure() }}>Code</button>
            <button type="button" aria-pressed={!editing} className={!editing ? 'active' : ''}
              onClick={() => setMode('preview')}>Preview</button>
          </div>
        </div>
      </div>
      <div hidden={!editing}>
        {(editing || editor) && <CodeMirror className="element-doc-editor" value={initialValue.current}
          placeholder="Write Markdown…" readOnly={!canEdit} theme="none" basicSetup={false}
          extensions={editorExtensions} onCreateEditor={setEditor} onChange={onChange} />}
      </div>
      {!editing && (value.trim() ? <DocumentationPreview value={value} />
        : <p className="element-doc-preview element-doc-empty">No documentation</p>)}
    </section>
  )
}

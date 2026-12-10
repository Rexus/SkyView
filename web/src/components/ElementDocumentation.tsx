import { useLayoutEffect, useRef, useState, type ReactNode } from 'react'
import { defaultKeymap } from '@codemirror/commands'
import { EditorView, keymap } from '@codemirror/view'
import CodeMirror, { ExternalChange } from '@uiw/react-codemirror'
import { renderDocumentation } from '../documentationMarkdown'

function textExtensions(label: string) {
  return [
    keymap.of(defaultKeymap),
    EditorView.lineWrapping,
    EditorView.contentAttributes.of({ 'aria-label': label + ' Markdown', spellcheck: 'false' }),
  ]
}
const documentationExtensions = textExtensions('Documentation')
const commentExtensions = textExtensions('Comment text')

export function DocumentationPreview({ value, onOpenProjectFile }: {
  value: string
  onOpenProjectFile?: (file: string, line?: number) => void
}) {
  return <div className="element-doc-preview" dangerouslySetInnerHTML={{ __html: renderDocumentation(value) }}
    onClick={onOpenProjectFile && (event => {
      if (!(event.target instanceof Element)) return
      const href = event.target.closest('a')?.getAttribute('href')
      if (!href || /^(?:[a-z][a-z\d+.-]*:|[\/#])/i.test(href)) return
      const [relative, anchor] = href.split('#')
      let file: string
      try { file = decodeURIComponent(relative).replace(/^\.\//, '') } catch { return }
      if (!file || /[\\:?]/.test(file) || file.split('/').some(segment => !segment || segment === '..' || segment === '.')) return
      const line = /^L([1-9]\d*)$/.exec(anchor ?? '')
      event.preventDefault()
      onOpenProjectFile(file, line ? Number(line[1]) : undefined)
    })} />
}

export default function ElementDocumentation({ value, onChange, disabled = false, actions, onOpenProjectFile, comment = false }: {
  value: string
  onChange?: (value: string) => void
  disabled?: boolean
  actions?: ReactNode
  onOpenProjectFile?: (file: string, line?: number) => void
  comment?: boolean
}) {
  const [mode, setMode] = useState<'code' | 'preview'>('preview')
  const [editor, setEditor] = useState<EditorView>()
  const initialValue = useRef(value)
  const editing = mode === 'code'
  const canEdit = !!onChange && !disabled
  const label = comment ? 'Comment text' : 'Documentation'

  useLayoutEffect(() => {
    if (!editor || value === editor.state.doc.toString()) return
    // Undo and redo must reach the editor immediately, even during the wrapper's typing delay.
    editor.dispatch({
      changes: { from: 0, to: editor.state.doc.length, insert: value },
      annotations: ExternalChange.of(true),
    })
  }, [editor, value])

  return (
    <section className="field element-doc" aria-label={label}>
      <div className="element-doc-header">
        <span className="field-label">{label}</span>
        <div className="element-doc-actions">
          {actions}
          <div className="segmented" role="group" aria-label={label + ' view'}>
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
          extensions={comment ? commentExtensions : documentationExtensions} onCreateEditor={setEditor} onChange={onChange} />}
      </div>
      {!editing && (value.trim() ? <DocumentationPreview value={value} onOpenProjectFile={onOpenProjectFile} />
        : <p className="element-doc-preview element-doc-empty">{comment ? 'No comment text' : 'No documentation'}</p>)}
    </section>
  )
}

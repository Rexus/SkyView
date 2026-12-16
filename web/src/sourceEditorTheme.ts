import { bracketMatching, HighlightStyle, syntaxHighlighting, syntaxTree, syntaxTreeAvailable } from '@codemirror/language'
import { EditorView, tooltips } from '@codemirror/view'
import { tags } from '@lezer/highlight'
import { sysmlBraceMatching, sysmlFolding, sysmlLanguage } from './sourceLanguage'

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
  { tag: tags.docComment, color: 'var(--syntax-documentation)' },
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
    '.cm-content .cm-matchingBracket': {
      backgroundColor: 'var(--accent-soft)',
      boxShadow: 'inset 0 0 0 1px var(--accent)',
      color: 'var(--text)',
    },
    '.cm-content .cm-nonmatchingBracket': {
      backgroundColor: 'var(--danger-soft)',
      boxShadow: 'inset 0 0 0 1px var(--danger)',
      color: 'var(--danger)',
    },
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
    '.cm-panels:has(> .cm-search)': { borderColor: 'var(--border)' },
    '.cm-panel.cm-search': {
      display: 'flex',
      flexWrap: 'wrap',
      alignItems: 'center',
      columnGap: '6px',
      paddingBlock: '4px',
      paddingInline: '8px 40px',
      background: 'var(--bg-panel-2)',
      color: 'var(--text)',
      font: '500 11.5px/1.3 var(--font-sans)',
      // CodeMirror inserts a break before its replacement controls.
      '& > br': { flexBasis: '100%', height: 0 },
      '& > input, & > button, & > label': { margin: '2px 0' },
      '& > .cm-textfield, & > button': {
        boxSizing: 'border-box',
        height: '27px',
        border: '1px solid var(--border)',
        borderRadius: 'var(--radius-sm)',
        color: 'var(--text)',
        font: 'inherit',
      },
      '& > .cm-textfield': {
        width: '11rem',
        minWidth: 0,
        maxWidth: '100%',
        padding: '0 8px',
        background: 'var(--bg-input)',
      },
      '& > button': {
        padding: '0 9px',
        background: 'var(--bg-panel)',
        cursor: 'pointer',
      },
      '& > button:hover': { background: 'var(--bg-hover)', borderColor: 'var(--border-strong)' },
      '& > label': {
        display: 'inline-flex',
        alignItems: 'center',
        gap: '4px',
        font: 'inherit',
        whiteSpace: 'nowrap',
      },
      '& > label input': { margin: 0, accentColor: 'var(--accent)' },
      '& .cm-textfield:focus-visible, & button:focus-visible, & input[type="checkbox"]:focus-visible': {
        outline: '2px solid var(--focus)',
        outlineOffset: '2px',
      },
      '& > button[name="close"]': {
        top: '6px',
        right: 'auto',
        insetInlineEnd: '6px',
        width: '27px',
        margin: 0,
        padding: 0,
        fontSize: '16px',
        background: 'var(--bg-panel)',
      },
      '& > button[name="close"]:hover': { background: 'var(--bg-hover)' },
    },
  },
  { dark: false },
)
export const sourceEditorTheme = cmTheme
export const languageExtensions = [
  sysmlLanguage, sysmlFolding, sysmlBraceMatching, bracketMatching({ brackets: '()[]' }),
  syntaxHighlighting(highlightStyle), sourceEditorTheme,
  // Syntax parsing follows the viewport independently of the reference index.
  EditorView.editorAttributes.of(({ state, viewport }) => ({
    'data-syntax-ready': String(syntaxTree(state).length >= viewport.to && syntaxTreeAvailable(state, viewport.to)),
  })),
  tooltips({ tooltipSpace: view => view.scrollDOM.getBoundingClientRect() }),
]

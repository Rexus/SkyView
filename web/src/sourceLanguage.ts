import { foldEffect, foldedRanges, foldService, StreamLanguage, syntaxTree, syntaxTreeAvailable } from '@codemirror/language'
import type { EditorState, Text } from '@codemirror/state'
import type { EditorView } from '@codemirror/view'
import { tags } from '@lezer/highlight'

export const keywords = new Set([
  'package', 'part', 'port', 'attribute', 'requirement', 'connection', 'satisfy',
  'doc', 'import', 'private', 'public', 'protected', 'def', 'specializes',
  'specialises', 'connect', 'to', 'by', 'ref', 'in', 'out', 'inout', 'action',
  'state', 'item', 'enum', 'interface', 'allocation', 'flow', 'constraint',
  'calc', 'case', 'analysis', 'verification', 'view', 'rendering', 'concern',
  'metadata', 'abstract', 'readonly', 'derived', 'end', 'individual', 'snapshot',
  'timeslice', 'nonunique', 'ordered', 'constant', 'alias', 'dependency', 'comment',
  'accept', 'all', 'assert', 'assign', 'assume', 'binding', 'default', 'else', 'exhibit',
  'first', 'fork', 'from', 'if', 'include', 'join', 'merge', 'message', 'objective',
  'occurrence', 'perform', 'redefines', 'require', 'return', 'send', 'subsets',
  'subject', 'then', 'transition', 'until', 'variant', 'variation', 'verify', 'while',
])

const builtinTypes = new Set([
  'String', 'Integer', 'Boolean', 'Real', 'Natural', 'Complex', 'Rational',
  'Number', 'Anything', 'Positive', 'Negative', 'UnlimitedNatural', 'ScalarValues',
])

const declarationKinds = new Set([
  'action', 'allocation', 'analysis', 'attribute', 'calc', 'case', 'concern', 'connection',
  'constraint', 'enum', 'interface', 'item', 'metadata', 'occurrence', 'package', 'part',
  'port', 'rendering', 'requirement', 'state', 'view',
])
const modifiers = new Set(['abstract', 'constant', 'derived', 'end', 'in', 'individual', 'inout',
  'nonunique', 'ordered', 'out', 'private', 'protected', 'public', 'readonly', 'ref', 'variation'])
const controls = new Set(['accept', 'assign', 'else', 'first', 'fork', 'if', 'join', 'merge',
  'perform', 'return', 'send', 'then', 'transition', 'until', 'while'])
const references = new Set(['redefines', 'specializes', 'specialises', 'subsets'])

export const sysmlLanguage = StreamLanguage.define({
  startState: () => ({ inComment: false, nextName: '', path: '', shortName: false }),
  mergeTokens: false,
  tokenTable: {
    blockOpen: tags.brace, blockClose: tags.brace, namespace: tags.namespace,
    definitionName: tags.definition(tags.typeName), propertyName: tags.propertyName,
    control: tags.controlKeyword, modifier: tags.modifier, constant: tags.bool,
    shortName: tags.labelName,
  },
  token(stream, state) {
    if (!state.inComment) {
      if (stream.eatSpace()) return null
      if (stream.match('//')) {
        stream.skipToEnd()
        return 'comment'
      }
      state.inComment = Boolean(stream.match('/*'))
    }
    if (state.inComment) {
      while (!stream.eol()) {
        if (stream.match('*/')) {
          state.inComment = false
          break
        }
        stream.next()
      }
      return 'comment'
    }
    if (stream.match(/"(?:[^"\\]|\\.)*"?/)) return 'string'
    if (stream.match(/\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/)) return 'number'
    if (stream.match(/'(?:[^'\\]|\\.)*'?|[A-Za-z_$][A-Za-z0-9_$]*/)) {
      const word = stream.current()
      if (state.shortName) return 'shortName'
      if (word === 'true' || word === 'false') return 'constant'
      if (word === 'def') { state.nextName = 'definitionName'; return 'keyword' }
      if (word === 'import') { state.path = 'namespace'; return 'keyword' }
      if (modifiers.has(word)) return 'modifier'
      if (controls.has(word)) { state.path = ''; return 'control' }
      if (references.has(word)) { state.path = 'typeName'; return 'keyword' }
      if (declarationKinds.has(word)) {
        state.path = ''
        state.nextName = word === 'package' ? 'namespace' :
          word === 'attribute' || word === 'port' ? 'propertyName' : 'variableName'
        return 'keyword'
      }
      if (keywords.has(word)) { state.path = ''; return 'keyword' }
      const style = state.nextName || (stream.match(/\s*::/, false) ? 'namespace' : state.path) ||
        (builtinTypes.has(word) ? 'typeName' : 'variableName')
      state.nextName = ''
      return style
    }
    if (stream.match(/:>>|:>/) || stream.match(/:(?![:=])/)) {
      state.path = 'typeName'
      state.nextName = ''
      return 'operator'
    }
    if (stream.match(/::|\*\*|->|=>|:=|==|!=|<=|>=|&&|\|\||\.\.|[=+*/!&|^-]/)) {
      if (stream.current() !== '::' && stream.current() !== '*') state.path = ''
      return 'operator'
    }
    switch (stream.next()) {
      case '<': state.shortName = Boolean(state.nextName); return 'operator'
      case '>': state.shortName = false; return 'operator'
      case '{': state.path = state.nextName = ''; return 'blockOpen'
      case '}': state.path = state.nextName = ''; return 'blockClose'
      case ';': state.path = state.nextName = ''; return 'punctuation'
      default: return null
    }
  },
})

type FoldRange = { from: number; to: number }
const documentFolds = new WeakMap<Text, Map<number, FoldRange>>()

function sourceFoldRanges(state: EditorState) {
  const { doc } = state
  let ranges = documentFolds.get(doc)
  if (!ranges) {
    ranges = new Map()
    // A package can close beyond CodeMirror's parsed viewport. Index the complete
    // token stream once for this buffer so its fold control is available immediately.
    const tree = syntaxTreeAvailable(state) ? syntaxTree(state) : sysmlLanguage.parser.parse(doc.toString())
    const openings: number[] = []
    for (const token = tree.cursor(); token.next();) {
      if (token.name === 'blockOpen') openings.push(token.to)
      if (token.name !== 'blockClose') continue
      const from = openings.pop()
      if (from === undefined) continue
      const line = doc.lineAt(from)
      if (token.from > line.to) ranges.set(line.from, { from, to: token.from })
    }
    documentFolds.set(doc, ranges)
  }
  return ranges
}

export const sysmlFolding = foldService.of((state, lineStart) => sourceFoldRanges(state).get(lineStart) ?? null)

export function sourceFoldState(state: EditorState) {
  const ranges = sourceFoldRanges(state)
  if (!ranges.size) return 'none'
  return foldedRanges(state).size >= ranges.size ? 'folded' : 'expanded'
}

export function foldAllSource(view: EditorView): boolean {
  const ranges = [...sourceFoldRanges(view.state).values()].sort((a, b) => a.from - b.from)
  if (!ranges.length) return false
  view.dispatch({ effects: ranges.map(range => foldEffect.of(range)) })
  return true
}

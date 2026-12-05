import { foldEffect, foldedRanges, foldService, StreamLanguage, syntaxTree, syntaxTreeAvailable, type StringStream } from '@codemirror/language'
import type { EditorState, Text } from '@codemirror/state'
import { Decoration, ViewPlugin, type EditorView, type ViewUpdate } from '@codemirror/view'
import { tags } from '@lezer/highlight'

export const keywords = new Set([
  'package', 'part', 'port', 'attribute', 'requirement', 'connection', 'satisfy',
  'doc', 'import', 'private', 'public', 'protected', 'def', 'specializes',
  'specialises', 'connect', 'to', 'by', 'ref', 'in', 'out', 'inout', 'action',
  'state', 'item', 'enum', 'interface', 'allocation', 'allocate', 'flow', 'constraint',
  'calc', 'case', 'analysis', 'verification', 'view', 'rendering', 'concern',
  'metadata', 'abstract', 'readonly', 'derived', 'end', 'individual', 'snapshot',
  'timeslice', 'nonunique', 'ordered', 'constant', 'alias', 'dependency', 'comment',
  'accept', 'all', 'assert', 'assign', 'assume', 'bind', 'binding', 'default', 'else', 'exhibit',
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

type DocumentationHeader = 'start' | 'shortName' | 'shortNameEnd' | 'name' | 'localeClause' | 'localeString' | 'body'
type SourceState = {
  blockText: 'comment' | 'documentationBody' | null
  documentationHeader: DocumentationHeader | null
  nextName: string
  path: string
  shortName: boolean
}

const annotationName = /'(?:[^'\\]|\\.)*'|[A-Za-z_][A-Za-z0-9_]*/

// SysML 2.0 §8.2.2.4.2 permits an optional identification and locale before a
// documentation body. Resume ordinary tokenization when a draft breaks that sequence.
function documentationHeaderToken(stream: StringStream, state: SourceState) {
  const phase = state.documentationHeader
  if (phase === 'start' && stream.match('<')) {
    state.documentationHeader = 'shortName'
    return 'operator'
  }
  if (phase === 'shortNameEnd' && stream.match('>')) {
    state.documentationHeader = 'name'
    return 'operator'
  }
  const canHaveName = phase === 'start' || phase === 'name'
  if ((canHaveName || phase === 'localeClause') && stream.match(/locale\b/)) {
    state.documentationHeader = 'localeString'
    return 'keyword'
  }
  if (canHaveName || phase === 'shortName') {
    const match = stream.match(annotationName, false)
    const name = Array.isArray(match) ? match[0] : ''
    if (name && !keywords.has(name) && name !== 'locale' && name !== 'true' && name !== 'false') {
      stream.match(annotationName)
      state.documentationHeader = phase === 'shortName' ? 'shortNameEnd' : 'localeClause'
      return phase === 'shortName' ? 'shortName' : 'variableName'
    }
  }
  if (phase === 'localeString' && stream.match(/"(?:[^"\\]|\\.)*"/)) {
    state.documentationHeader = 'body'
    return 'string'
  }
  state.documentationHeader = null
  return null
}

export const sysmlLanguage = StreamLanguage.define<SourceState>({
  startState: () => ({
    blockText: null, documentationHeader: null, nextName: '', path: '', shortName: false,
  }),
  mergeTokens: false,
  tokenTable: {
    blockOpen: tags.brace, blockClose: tags.brace, namespace: tags.namespace,
    definitionName: tags.definition(tags.typeName), propertyName: tags.propertyName,
    control: tags.controlKeyword, modifier: tags.modifier, constant: tags.bool,
    shortName: tags.labelName, documentationBody: tags.docComment,
  },
  token(stream, state) {
    if (!state.blockText) {
      if (stream.eatSpace()) return null
      if (stream.match('//*')) {
        state.blockText = 'comment'
      } else if (stream.match('//')) {
        stream.skipToEnd()
        return 'comment'
      } else if (stream.match('/*')) {
        const phase = state.documentationHeader
        state.blockText = phase === 'start' || phase === 'name' || phase === 'localeClause' || phase === 'body'
          ? 'documentationBody' : 'comment'
        state.documentationHeader = null
      }
    }
    if (state.blockText) {
      const style = state.blockText
      while (!stream.eol()) {
        if (stream.match('*/')) {
          state.blockText = null
          break
        }
        stream.next()
      }
      return style
    }
    if (state.documentationHeader) {
      const style = documentationHeaderToken(stream, state)
      if (style) return style
    }
    if (stream.match(/"(?:[^"\\]|\\.)*"?/)) return 'string'
    if (stream.match(/\d+(?:\.\d+)?(?:[eE][+-]?\d+)?/)) return 'number'
    if (stream.match(/'(?:[^'\\]|\\.)*'?|[A-Za-z_$][A-Za-z0-9_$]*/)) {
      const word = stream.current()
      if (state.shortName) return 'shortName'
      if (word === 'doc') {
        state.documentationHeader = 'start'
        state.path = state.nextName = ''
        return 'keyword'
      }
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
type SourceBlocks = { folds: Map<number, FoldRange>; braces: Map<number, number | null> }
const documentBlocks = new WeakMap<Text, SourceBlocks>()

function sourceBlocks(state: EditorState): SourceBlocks {
  const { doc } = state
  const cached = documentBlocks.get(doc)
  if (cached) return cached
  const folds = new Map<number, FoldRange>()
  const braces = new Map<number, number | null>()
  // A package can close beyond CodeMirror's parsed viewport. Index the complete
  // token stream once per buffer for both folding and matching.
  const tree = syntaxTreeAvailable(state) ? syntaxTree(state) : sysmlLanguage.parser.parse(doc.toString())
  const openings: number[] = []
  for (const token = tree.cursor(); token.next();) {
    if (token.name === 'blockOpen') {
      openings.push(token.from)
      braces.set(token.from, null)
    }
    if (token.name !== 'blockClose') continue
    const opening = openings.pop()
    braces.set(token.from, opening ?? null)
    if (opening === undefined) continue
    braces.set(opening, token.from)
    const from = opening + 1
    const line = doc.lineAt(from)
    if (token.from > line.to) folds.set(line.from, { from, to: token.from })
  }
  const blocks = { folds, braces }
  documentBlocks.set(doc, blocks)
  return blocks
}

export const sysmlFolding = foldService.of((state, lineStart) => sourceBlocks(state).folds.get(lineStart) ?? null)

const matchingBrace = Decoration.mark({ class: 'cm-matchingBracket' })
const unmatchedBrace = Decoration.mark({ class: 'cm-nonmatchingBracket' })

function braceDecorations(state: EditorState) {
  const { from, to } = state.selection.main
  if (to - from > 1) return Decoration.none
  const { braces } = sourceBlocks(state)
  const position = from === to && braces.has(from - 1) ? from - 1 : from
  const partner = braces.get(position)
  if (partner === undefined) return Decoration.none
  if (partner === null) return Decoration.set(unmatchedBrace.range(position, position + 1))
  return Decoration.set([matchingBrace.range(position, position + 1), matchingBrace.range(partner, partner + 1)], true)
}

export const sysmlBraceMatching = ViewPlugin.fromClass(class {
  decorations

  constructor(view: EditorView) {
    this.decorations = braceDecorations(view.state)
  }

  update(update: ViewUpdate) {
    if (update.docChanged || update.selectionSet) this.decorations = braceDecorations(update.state)
  }
}, { decorations: plugin => plugin.decorations })

export function sourceFoldState(state: EditorState) {
  const foldable = sourceBlocks(state).folds.size
  const folded = foldedRanges(state).size
  if (!folded) return foldable ? 'expanded' : 'none'
  return folded >= foldable ? 'folded' : 'partial'
}

export function foldAllSource(view: EditorView): boolean {
  const ranges = [...sourceBlocks(view.state).folds.values()].sort((a, b) => a.from - b.from)
  if (!ranges.length) return false
  view.dispatch({ effects: ranges.map(range => foldEffect.of(range)) })
  return true
}

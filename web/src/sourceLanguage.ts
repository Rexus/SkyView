import { foldEffect, foldedRanges, foldService, StreamLanguage, syntaxTree, syntaxTreeAvailable } from '@codemirror/language'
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

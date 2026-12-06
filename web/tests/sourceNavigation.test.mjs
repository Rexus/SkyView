import test from 'node:test'
import assert from 'node:assert/strict'
import { ensureSyntaxTree, foldable } from '@codemirror/language'
import { EditorState } from '@codemirror/state'
import { highlightTree, tagHighlighter, tags } from '@lezer/highlight'
import { declarationAt, sourceDeclarations } from '../src/sourceNavigation.ts'
import { sysmlFolding, sysmlLanguage } from '../src/sourceLanguage.ts'

test('linked declarations use the most specific UTF-8 span after CRLF normalization', () => {
  const content = "package 'Étude' {\r\n  part 'Cart 🚀' { attribute position; }\r\n}"
  const span = (start, end) => ({
    start: Buffer.byteLength(content.slice(0, start)),
    end: Buffer.byteLength(content.slice(0, end)),
  })
  const element = (id, kind, start, end, name) => ({
    id, kind,
    spans: { decl: span(start, end), name: span(content.indexOf(name), content.indexOf(name) + name.length) },
  })
  const declarations = sourceDeclarations({ content, model: { elements: [
    element('package', 'package', 0, content.length, "'Étude'"),
    element('cart', 'part', content.indexOf('part ', 1), content.indexOf(';') + 3, "'Cart 🚀'"),
    element('position', 'attribute', content.indexOf('attribute'), content.indexOf(';') + 1, 'position'),
  ] } })
  const normalized = content.replaceAll('\r\n', '\n')
  assert.equal(declarationAt(declarations, normalized.indexOf('position')), 'position')
  assert.equal(declarationAt(declarations, normalized.indexOf("'Cart")), 'cart')
  const cartName = declarations.find(item => item.id === 'cart').name
  assert.equal(normalized.slice(cartName.from, cartName.to), "'Cart 🚀'")
  assert.equal(declarationAt(declarations, normalized.length), null)
})

test('source folds match nested braces while ignoring comments and quoted text', () => {
  const doc = [
    "package 'Example {' {",
    '  // }',
    '  part component {',
    '    doc /* {',
    '      } } */',
    `    attribute label = "{";`,
    '  }',
    '  part leaf;',
    '}',
    'part unfinished {',
  ].join('\n')
  const state = EditorState.create({ doc, extensions: [sysmlLanguage, sysmlFolding] })
  const at = line => foldable(state, state.doc.line(line).from, state.doc.line(line).to)
  assert.deepEqual(at(1), { from: state.doc.line(1).to, to: state.doc.line(9).from })
  assert.deepEqual(at(3), { from: state.doc.line(3).to, to: state.doc.line(7).to - 1 })
  for (const line of [2, 4, 6, 8, 10]) assert.equal(at(line), null)
  const edited = state.update({ changes: { from: state.doc.length, insert: '\n  part newChild;\n}' } }).state
  assert.deepEqual(foldable(edited, edited.doc.line(10).from, edited.doc.line(10).to), {
    from: edited.doc.line(10).to, to: edited.doc.line(12).from,
  })
})

const documentationHighlighter = tagHighlighter([
  { tag: tags.docComment, class: 'documentation' },
  { tag: tags.comment, class: 'comment' },
  { tag: tags.keyword, class: 'keyword' },
  { tag: tags.string, class: 'string' },
])

function sourceHighlights(state) {
  const tree = ensureSyntaxTree(state, state.doc.length)
  assert.ok(tree)
  const highlights = []
  highlightTree(tree, documentationHighlighter, (from, to, style) => {
    highlights.push({ text: state.sliceDoc(from, to), style })
  })
  return highlights
}

test('native documentation gets its own highlight and stops at the closing delimiter', () => {
  const doc = [
    'package Example {',
    '  doc /* brief */ /* regular */',
    "  private doc <'MAIN'> 'Primary notes' locale \"en_US\"",
    '    /* first line with {',
    '       second line with } */',
    '  doc <SHORT> /* short name only */',
    '  doc Guide /* long name only */',
    '  doc locale "sv" /* locale only */',
    '  // doc /* ignored in a line note */',
    '  //* doc',
    '      ignored in a multiline note */',
    '  comment Note /* named comment */',
    '  attribute text = "doc /* in a string */";',
    '  part Nested {',
    "    part 'doc'; /* after a quoted name */",
    '  }',
    '}',
  ].join('\n')
  const state = EditorState.create({ doc, extensions: sysmlLanguage })
  const highlights = sourceHighlights(state)
  assert.deepEqual(highlights.filter(item => item.style === 'documentation').map(item => item.text), [
    '/* brief */',
    '/* first line with {',
    '       second line with } */',
    '/* short name only */',
    '/* long name only */',
    '/* locale only */',
  ])
  for (const [text, style] of [
    ['doc', 'keyword'],
    ['"en_US"', 'string'],
    ['/* regular */', 'comment'],
    ['// doc /* ignored in a line note */', 'comment'],
    ['      ignored in a multiline note */', 'comment'],
    ['/* named comment */', 'comment'],
    ['"doc /* in a string */"', 'string'],
    ['/* after a quoted name */', 'comment'],
    ['part', 'keyword'],
  ]) {
    assert.ok(highlights.some(item => item.text === text && item.style === style), text)
  }
  assert.equal(state.doc.toString(), doc)
})

test('documentation retokenizes after edits and recovers at adjacent declarations', () => {
  const doc = [
    'package Example {',
    '  doc Broken locale',
    '  /* regular while the locale is incomplete */',
    '  doc Missing',
    '  part Next; /* regular after the declaration */',
    '  part Owner {',
    '    doc Waiting',
    '  }',
    '  /* regular outside Owner */',
    '}',
  ].join('\n')
  const state = EditorState.create({ doc, extensions: sysmlLanguage })
  const documentation = state => sourceHighlights(state).filter(item => item.style === 'documentation')
  assert.deepEqual(documentation(state), [])

  const localeEnd = doc.indexOf('locale') + 'locale'.length
  const completed = state.update({ changes: { from: localeEnd, insert: ' "en"' } }).state
  assert.deepEqual(documentation(completed), [{ text: '/* regular while the locale is incomplete */', style: 'documentation' }])

  const keyword = doc.indexOf('doc Broken')
  const changed = completed.update({ changes: { from: keyword, to: keyword + 3, insert: 'comment' } }).state
  assert.deepEqual(documentation(changed), [])
  assert.ok(sourceHighlights(changed).some(item => item.text === '/* regular outside Owner */' && item.style === 'comment'))
})

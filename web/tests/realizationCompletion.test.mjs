import assert from 'node:assert/strict'
import test from 'node:test'
import { CompletionContext } from '@codemirror/autocomplete'
import { ensureSyntaxTree } from '@codemirror/language'
import { EditorState } from '@codemirror/state'
import { completeSource } from '../src/sourceIntelligence.ts'
import { sysmlLanguage } from '../src/sourceLanguage.ts'

const path = 'models/libraries/SkyViewAaC.sysml'
const implementation = 'SkyViewAaC::Core::Implementation'
const language = 'SkyViewAaC::Core::ImplementationLanguage'
const library = { path, definitions: [
  { name: 'Implementation', qualifiedName: implementation, kind: 'metadata', support: 'Adapter input' },
  { name: 'ImplementationLanguage', qualifiedName: language, kind: 'enumeration', support: 'Language choices' },
] }

const nativeSymbol = (id, name, qualifiedName, kind, file) => ({
  id, name, qualifiedName, kind, location: { file, library: false, line: 1, column: 1 },
})
const symbols = [
  nativeSymbol(1, 'Implementation', implementation, 'MetadataDefinition', path),
  nativeSymbol(2, 'ImplementationLanguage', language, 'EnumerationDefinition', path),
  nativeSymbol(3, 'LocalMarker', 'Example::LocalMarker', 'MetadataDefinition', 'Example.sysml'),
  nativeSymbol(4, 'Core', 'SkyViewAaC::Core', 'Package', path),
  nativeSymbol(5, 'go', `${language}::go`, 'EnumerationUsage', path),
  nativeSymbol(6, 'OtherMarker', 'Example::OtherMarker', 'MetadataDefinition', 'Example.sysml'),
]

function completion(text, { catalog, indexSymbols = symbols, visible = [2, 3], indexPrefix = '' } = {}) {
  const source = `package Example {\n  ${text}`
  const state = EditorState.create({ doc: source, extensions: [sysmlLanguage] })
  ensureSyntaxTree(state, source.length, 100)
  const index = { symbols: indexSymbols, sites: [], scopes: [{ from: 0, to: source.length, symbols: visible }] }
  const result = completeSource(new CompletionContext(state, source.length, false), {
    file: 'Example.sysml', latest: { document: indexPrefix + source, index }, realizationLibrary: catalog,
    indexFor: () => assert.fail('completion must reuse index facts'), navigate: () => {}, notice: () => {},
  })
  return { source, result, options: result?.options ?? [] }
}

test('annotation completion uses the exact opted-in native definition and replaces any qualified prefix', () => {
  for (const reference of ['@', '@Imp', '@Core::Imp', '@SkyViewAaC::Co', '@SkyViewAaC::Core::', '@ SkyViewAaC :: Core :: Imp']) {
    const { source, result, options } = completion(reference, { catalog: library })
    const choice = options.find(option => option.label === 'Implementation')
    assert.equal(choice?.detail, 'Adapter input', reference)
    assert.equal(choice.apply, implementation, reference)
    assert.match(source.slice(0, result.from) + choice.apply,
      /@\s*SkyViewAaC::Core::Implementation$/, reference)
    assert.ok(!options.some(option => option.label === 'ImplementationLanguage'), reference)
  }
  assert.deepEqual(completion('@', { catalog: library }).options.map(option => option.label), ['Implementation', 'LocalMarker'])
  assert.deepEqual(completion('@Loc').options.map(option => option.apply), ['LocalMarker'])
  assert.deepEqual(completion('@Example::Loc').options.map(option => option.apply), ['Example::LocalMarker'])
  assert.deepEqual(completion('@', { catalog: library, indexPrefix: 'changed ' }).options.map(option => option.label), ['Implementation'])
})

test('annotation completion keeps ordinary visible metadata and rejects misleading library symbols', () => {
  const wrongPath = nativeSymbol(7, 'Implementation', implementation, 'MetadataDefinition', 'Foreign.sysml')
  const wrongKind = nativeSymbol(8, 'Implementation', implementation, 'PartDefinition', path)
  const wrongLibrary = { ...symbols[0], location: { ...symbols[0].location, library: true } }
  assert.deepEqual(completion('@', { visible: [1, 3] }).options.map(option => option.apply), ['Implementation', 'LocalMarker'])
  for (const indexSymbols of [[wrongPath, ...symbols.slice(1)], [wrongKind, ...symbols.slice(1)],
    [wrongLibrary, ...symbols.slice(1)], [...symbols, wrongPath]]) {
    assert.deepEqual(completion('@', { catalog: library, indexSymbols }).options.map(option => option.label), ['LocalMarker'])
  }
  const shadow = nativeSymbol(9, 'LocalMarker', 'Example::Inner::LocalMarker', 'PartDefinition', 'Example.sysml')
  assert.deepEqual(completion('@Loc', { indexSymbols: [...symbols, shadow], visible: [9, 3] }).options, [])
})

test('enumerations keep normal type and member completion without offering metadata in comments', () => {
  for (const text of ['attribute language : Impl', 'attribute language : SkyViewAaC::Core::Impl']) {
    const option = completion(text, { catalog: library }).options.find(candidate => candidate.label === 'ImplementationLanguage')
    assert.equal(option?.detail, 'Language choices')
  }
  const { options } = completion('attribute language = ImplementationLanguage::g', { catalog: library })
  assert.ok(options.some(option => option.label === 'go'))
  for (const text of ['// @Imp', 'doc /* @Imp', 'attribute text = "@Imp', "part 'quoted @Imp"]) {
    assert.deepEqual(completion(text, { catalog: library }).options, [], text)
  }
})

import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import test from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Grid type suggestions save a qualified type once and preserve free typing and cancellation', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/', pretendToBeVisual: true })
  const globals = new Map()
  for (const key of ['window', 'document', 'navigator', 'HTMLElement', 'Node', 'Element', 'location', 'history']) {
    globals.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  const previousAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  const originalFetch = globalThis.fetch
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const directory = await mkdtemp(fileURLToPath(new URL('./.grid-types-', import.meta.url)))
  let root, act
  try {
    const output = directory + '/grid.mjs'
    await build({
      entryPoints: {
        grid: fileURLToPath(new URL('../src/components/GridEditor.tsx', import.meta.url)),
        typeReference: fileURLToPath(new URL('../src/components/TypeReferenceField.tsx', import.meta.url)),
      },
      outdir: directory, outExtension: { '.js': '.mjs' },
      bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
    })
    const react = await import('react')
    act = react.act
    const { createRoot } = await import('react-dom/client')
    const { default: GridEditor } = await import(pathToFileURL(output).href)
    const element = (id, name, kind, parentId, attributes = {}) => ({
      id, name, kind, parentId, qname: id, spans: { name: { start: 0, end: 1 } }, ...attributes,
    })
    const model = { rootId: 'root', diagnostics: [], elements: [
      element('root', 'root', 'root', ''),
      element('Plant', 'Plant', 'package', 'root'),
      element('Plant::drive', 'drive', 'part', 'Plant', { type: 'OldType' }),
      element('Plant::Motor', 'Motor', 'part', 'Plant', { isDef: true }),
      element('Plant::MotorPort', 'MotorPort', 'port', 'Plant', { isDef: true }),
    ] }
    const patches = []
    const host = document.querySelector('#root')
    root = createRoot(host)
    await act(async () => root.render(react.createElement(GridEditor, {
      model, onSelect: () => {}, onPatch: async (id, patch) => { patches.push({ id, patch }) },
    })))
    const begin = async () => {
      await act(async () => host.querySelector('[aria-label="Edit type for drive"]').click())
      return host.querySelector('input[role="combobox"]')
    }
    const options = () => [...document.querySelectorAll('[role="option"]')]
    const enterText = (input, value) => act(async () => {
      Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value)
      input.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    const press = (input, key) => act(async () => input.dispatchEvent(
      new dom.window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true })))

    let input = await begin()
    assert.equal(input.value, 'OldType')
    assert.equal(document.activeElement, input)
    assert.deepEqual(options().map(option => option.title), ['Plant::Motor'])
    await enterText(input, 'Mot')
    await press(input, 'Escape')
    assert.equal(patches.length, 0)
    assert.equal(host.querySelector('input[role="combobox"]'), null)

    input = await begin()
    await enterText(input, 'Mot')
    await press(input, 'ArrowDown')
    await press(input, 'Enter')
    assert.deepEqual(patches, [{ id: 'Plant::drive', patch: { id: 'Plant::drive', type: 'Plant::Motor' } }])
    assert.equal(options().length, 0)

    input = await begin()
    await act(async () => options()[0].click())
    assert.equal(patches.length, 2)
    assert.equal(patches[1].patch.type, 'Plant::Motor')

    input = await begin()
    await enterText(input, "Imported::'Motor type'")
    assert.equal(options().length, 0)
    await act(async () => input.blur())
    assert.equal(patches.length, 3)
    assert.equal(patches[2].patch.type, "Imported::'Motor type'")

    const { default: TypeReferenceField } = await import(pathToFileURL(directory + '/typeReference.mjs').href)
    const attribute = element('Plant::setting', 'setting', 'attribute', 'Plant')
    const library = 'Kernel Libraries/ScalarValues.kerml'
    const index = (name, qualifiedName, file, library = false) => ({
      symbols: [{ id: 1, name, qualifiedName, kind: 'DataType', location: { file, library } }],
      scopes: [{ from: 0, to: 100, symbols: [1] }], sites: [], truncated: false,
    })
    let edition = 'First'
    const responses = []
    globalThis.fetch = async (url, init) => {
      if (url.endsWith('/standards/libraries')) return Response.json({ files: [library] })
      const standard = url.includes('/standards/library-index?')
      const content = standard ? edition : JSON.parse(init.body).content
      const name = standard ? content + 'Number' : content + 'Value'
      const response = Response.json(index(name, (standard ? 'ScalarValues::' : 'Visible::') + name,
        standard ? library : 'Model.sysml', standard))
      if (edition === 'Second') await new Promise(resolve => responses.push(resolve))
      return response
    }
    const renderTypes = content => act(async () => root.render(react.createElement(TypeReferenceField, {
      model, element: attribute, source: { name: 'Model.sysml', content, revision: content },
      standardsVersion: edition, value: '', onChange: () => {},
    })))
    await renderTypes('First')
    await act(async () => host.querySelector('input[role="combobox"]').focus())
    assert.deepEqual(options().map(option => option.title), [
      'Visible::FirstValue — Model.sysml', 'ScalarValues::FirstNumber — ' + library,
    ])
    edition = 'Second'
    await renderTypes('Second')
    assert.equal(options().length, 0, 'previous source and library types disappear while the new lookup runs')
    assert.equal(responses.length, 2, 'both indexes are refreshed after the standards bundle changes')
    await act(async () => responses.forEach(resolve => resolve()))
    assert.deepEqual(options().map(option => option.title), [
      'Visible::SecondValue — Model.sysml', 'ScalarValues::SecondNumber — ' + library,
    ])
  } finally {
    if (root) await act(async () => root.unmount())
    dom.window.close()
    await rm(directory, { recursive: true, force: true })
    globalThis.IS_REACT_ACT_ENVIRONMENT = previousAct
    globalThis.fetch = originalFetch
    for (const [key, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else delete globalThis[key]
    }
  }
})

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
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const directory = await mkdtemp(fileURLToPath(new URL('./.grid-types-', import.meta.url)))
  let root, act
  try {
    const output = directory + '/grid.mjs'
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/GridEditor.tsx', import.meta.url))],
      outfile: output, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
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
  } finally {
    if (root) await act(async () => root.unmount())
    dom.window.close()
    await rm(directory, { recursive: true, force: true })
    globalThis.IS_REACT_ACT_ENVIRONMENT = previousAct
    for (const [key, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else delete globalThis[key]
    }
  }
})

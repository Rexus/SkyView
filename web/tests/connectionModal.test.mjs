import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import test from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Add connection completes both endpoints in the selected native scope', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/', pretendToBeVisual: true })
  const globals = new Map()
  for (const key of ['window', 'document', 'navigator', 'HTMLElement', 'Node', 'Element', 'location', 'history']) {
    globals.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  const oldAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const temp = await mkdtemp(fileURLToPath(new URL('./.connection-modal-', import.meta.url)))
  let root, act
  try {
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/modals.tsx', import.meta.url))],
      outfile: `${temp}/modals.mjs`, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
    })
    const react = await import('react')
    act = react.act
    const { createRoot } = await import('react-dom/client')
    const { AddConnectionModal } = await import(pathToFileURL(`${temp}/modals.mjs`).href)
    const element = (id, name, kind, parentId, attributes = {}) =>
      ({ id, name, kind, parentId, qname: id, spans: { bodyOpen: -1 }, ...attributes })
    const file = {
      name: 'Plant.sysml', content: '', model: { rootId: 'root', elements: [
        element('root', 'root', 'root', ''),
        element('Plant', 'Plant', 'package', 'root'),
        element('Plant::ControllerType', 'ControllerType', 'part', 'Plant', { isDef: true, spans: { bodyOpen: 40 } }),
        element('Plant::ControllerType::command', 'command', 'port', 'Plant::ControllerType'),
        element('Plant::controller', 'controller', 'part', 'Plant', { typeId: 'Plant::ControllerType' }),
        element('Plant::drive motor', 'drive motor', 'part', 'Plant'),
        element('Plant::drive motor::signal', 'signal', 'port', 'Plant::drive motor'),
        element('Other', 'Other', 'package', 'root'),
        element('Other::external', 'external', 'port', 'Other'),
      ] },
    }
    const host = document.querySelector('#root')
    root = createRoot(host)
    let submitted, closed = false
    await act(async () => root.render(react.createElement(AddConnectionModal, {
      file, onCreate: async request => { submitted = request }, onClose: () => { closed = true },
    })))
    const field = label => host.querySelector(`input[id="${[...host.querySelectorAll('label')].find(item => item.textContent === label).htmlFor}"]`)
    const source = field('Source feature'), target = field('Target feature')
    const select = host.querySelector('select')
    const options = () => [...host.querySelectorAll('[role="option"]')]
    const type = async (input, value) => act(async () => {
      Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value)
      input.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    const press = async (input, key) => act(async () => {
      input.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key, bubbles: true, cancelable: true }))
    })
    assert.equal(select.value, 'Plant')
    await act(async () => source.focus())
    assert.ok(options().some(option => option.title === 'controller.command'))
    assert.ok(options().every(option => !option.title.includes('external') && !option.title.includes('ControllerType')))
    await type(source, 'comm')
    assert.deepEqual(options().map(option => option.title), ['controller.command'])
    await press(source, 'ArrowDown')
    await press(source, 'Enter')
    assert.equal(source.value, 'controller.command')
    await act(async () => target.focus())
    await type(target, 'signal')
    assert.deepEqual(options().map(option => option.title), ["'drive motor'.signal"])
    await press(target, 'Escape')
    assert.equal(closed, false, 'Escape closes the suggestions first')
    await press(target, 'ArrowDown')
    await act(async () => options()[0].click())
    assert.equal(target.value, "'drive motor'.signal")
    await act(async () => [...host.querySelectorAll('button')].find(button => button.textContent.includes('Create connection')).click())
    assert.deepEqual(submitted, { parent: 'Plant', name: '', source: 'controller.command', target: "'drive motor'.signal" })
    await act(async () => {
      select.value = 'Other'
      select.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
      source.focus()
    })
    assert.equal(source.value, '')
    assert.equal(target.value, '')
    assert.deepEqual(options().map(option => option.title), ['external'])
  } finally {
    if (root) await act(async () => root.unmount())
    dom.window.close()
    await rm(temp, { recursive: true, force: true })
    globalThis.IS_REACT_ACT_ENVIRONMENT = oldAct
    for (const [key, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else delete globalThis[key]
    }
  }
})

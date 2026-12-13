import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import test from 'node:test'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Properties uses one edit history across fields and the rendered Markdown draft', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/', pretendToBeVisual: true })
  const globals = new Map()
  for (const key of ['window', 'Window', 'document', 'navigator', 'location', 'HTMLElement', 'Element', 'Node', 'Text', 'MutationObserver']) {
    globals.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  const rect = () => ({ x: 0, y: 0, top: 0, left: 0, bottom: 20, right: 300, width: 300, height: 20 })
  dom.window.Range.prototype.getBoundingClientRect = rect
  dom.window.Range.prototype.getClientRects = () => [rect()]
  const temp = await mkdtemp(fileURLToPath(new URL('./.inspector-', import.meta.url)))
  const oldAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root
  try {
    const outfile = temp + '/Inspector.mjs'
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/Inspector.tsx', import.meta.url))],
      bundle: true, packages: 'external', platform: 'node', format: 'esm', jsx: 'automatic', outfile, loader: { '.css': 'empty' },
    })
    const { createElement, act } = await import('react')
    const { createRoot } = await import('react-dom/client')
    const { EditorView } = await import('@codemirror/view')
    const { default: Inspector } = await import(pathToFileURL(outfile).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    const element = { id: 'demo::speed', kind: 'attribute', name: 'speed', qname: 'demo::speed',
      line: 1, spans: { name: { start: 10, end: 15 }, type: { start: 18, end: 25 } },
      type: 'Integer', value: '1', doc: '**First draft**' }
    const namespace = { id: 'demo', kind: 'package', name: 'demo' }
    const typeDefinition = { id: 'demo::Measure', kind: 'attribute', isDef: true, name: 'Measured value', parentId: 'demo' }
    const unrelated = { id: 'demo::Other', kind: 'part', isDef: true, name: 'Measure motor', parentId: 'demo' }
    let submitted
    let showInCode = false
    let renameRequested = false
    const render = async (selection = element) => act(async () => root.render(createElement(Inspector, {
      element: selection, model: { elements: [selection, namespace, typeDefinition, unrelated], diagnostics: [] },
      onClose() {}, onSelect() {}, onDelete() {}, onShowInSource() { showInCode = true },
      onRename() { renameRequested = true },
      async onPatch(id, patch) { submitted = { id, patch } },
    })))
    await render()
    const button = label => [...host.querySelectorAll('button')].find(b => (b.getAttribute('aria-label') ?? b.textContent.trim()) === label)
    const toolbar = host.querySelector('[aria-label="Element actions"]')
    assert.deepEqual([...toolbar.querySelectorAll('button')].map(b => b.getAttribute('aria-label')),
      ['Undo', 'Redo', 'Revert', 'Save', 'Show in Code'])
    assert.equal(button('Revert').disabled, true)
    assert.equal(host.querySelector('.inspector-footer button'), button('Delete element'))
    assert.equal(host.querySelector('.element-doc button[aria-label="Undo"]'), null)
    await act(async () => button('Show in Code').click())
    assert.equal(showInCode, true)
    const field = label => {
      const found = [...host.querySelectorAll('label')].find(node => node.textContent.trim() === label)
      return found.querySelector('input') ?? document.getElementById(found.htmlFor)
    }
    const setField = (label, value) => act(async () => {
      const input = field(label)
      Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, value)
      input.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    assert.equal(host.querySelector('.element-doc strong').textContent, 'First draft')
    assert.equal(field('Name').readOnly, true)
    await act(async () => button('Rename symbol…').click())
    assert.equal(renameRequested, true)
    await setField('Type', 'Real')
    assert.equal(button('Rename symbol…').disabled, true, 'save or discard the element draft before renaming')
    await setField('Value', '2')
    await act(async () => button('Code').click())
    const editor = EditorView.findFromDOM(host.querySelector('.element-doc-editor .cm-editor'))
    assert.equal(editor.state.doc.toString(), element.doc)
    const draft = '# Updated\n\n* A list item\n\n<a href="javascript:void(0)">literal HTML</a>\n\n' +
      '[unsupported](javascript:void(0))\n\n![Image label](https://example.com/image.png)\n\n' +
      '```bash\necho \'yes\'\n```\n\n```sysml\npart pump;\n```\n\n```unknown\n<em>plain code</em>\n```'
    await act(async () => {
      editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: draft } })
    })
    await act(async () => button('Preview').click())
    assert.equal(host.querySelector('.element-doc h1').textContent, 'Updated')
    assert.equal(host.querySelector('.element-doc li').textContent, 'A list item')
    assert.equal(host.querySelector('.element-doc img'), null)
    assert.equal(host.querySelector('.element-doc a[href^="javascript:"]'), null)
    assert.equal(host.querySelector('.element-doc a').textContent, 'Image label')
    assert.equal(host.querySelector('.language-bash .hljs-string').textContent, "'yes'")
    assert.equal(host.querySelector('.language-sysml .tok-keyword').textContent, 'part')
    assert.equal(host.querySelector('.language-unknown').textContent.trim(), '<em>plain code</em>')
    assert.equal(host.querySelector('.language-unknown em'), null)
    assert.equal(submitted, undefined)
    assert.equal(button('Undo').disabled, false)
    const click = label => act(async () => button(label).click())
    await click('Revert')
    assert.deepEqual(['Name', 'Type', 'Value'].map(label => field(label).value), ['speed', 'Integer', '1'])
    assert.equal(editor.state.doc.toString(), element.doc)
    assert.equal(button('Save').disabled, true)
    assert.equal(button('Revert').disabled, true)
    assert.equal(submitted, undefined, 'Revert only changes the Properties draft')
    await click('Undo')
    assert.deepEqual(['Name', 'Type', 'Value'].map(label => field(label).value), ['speed', 'Real', '2'])
    assert.equal(host.querySelector('.element-doc h1').textContent, 'Updated')
    await click('Undo')
    assert.equal(button('Preview').getAttribute('aria-pressed'), 'true')
    assert.equal(host.querySelector('.element-doc strong').textContent, 'First draft')
    assert.equal(editor.state.doc.toString(), element.doc)
    const press = (target, { shiftKey = false } = {}) => act(async () => {
      target.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'z', ctrlKey: true, shiftKey, bubbles: true, cancelable: true }))
    })
    await press(button('Preview'))
    assert.equal(field('Value').value, '1')
    await click('Undo')
    assert.equal(field('Type').value, 'Integer')
    assert.equal(field('Name').value, 'speed')
    assert.equal(button('Save').disabled, true)
    await press(field('Name'), { shiftKey: true })
    assert.equal(field('Type').value, 'Real')
    await click('Redo')
    await click('Redo')
    assert.equal(host.querySelector('.element-doc h1').textContent, 'Updated')
    assert.equal(editor.state.doc.toString(), draft)
    await click('Undo')
    await setField('Value', '3')
    assert.equal(button('Redo').disabled, true, 'a fresh edit invalidates the redo branch')
    await click('Undo')
    assert.equal(field('Value').value, '2')
    await click('Code')
    await act(async () => {
      editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: draft } })
    })
    await click('Preview')
    assert.equal(button('Save').textContent.trim(), '')
    await act(async () => button('Save').click())
    assert.deepEqual(submitted, { id: element.id, patch: { id: element.id, type: 'Real', value: '2', doc: draft } })
    await act(async () => button('Code').click())
    assert.equal(editor.state.doc.toString(), draft)
    await render({ ...element, id: 'demo::size', name: 'size', doc: 'Another element' })
    assert.equal(field('Name').value, 'size')
    assert.equal(button('Undo').disabled, true)
    assert.equal(button('Redo').disabled, true)
    await setField('Type', 'Meas')
    const options = host.querySelectorAll('[role="listbox"][aria-label="Type suggestions"] [role="option"]')
    assert.equal(options.length, 1, 'only compatible declarations are suggested')
    assert.match(options[0].textContent, /demo::'Measured value'/)
    for (const key of ['ArrowDown', 'Enter']) {
      await act(async () => field('Type').dispatchEvent(new dom.window.KeyboardEvent('keydown',
        { key, bubbles: true, cancelable: true })))
    }
    assert.equal(field('Type').value, "demo::'Measured value'")
    assert.equal(field('Type').getAttribute('aria-expanded'), 'false')
  } finally {
    const { act } = await import('react')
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

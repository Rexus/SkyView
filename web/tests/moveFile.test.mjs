import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import test from 'node:test'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

const file = 'models/Starting.sysml'
const revision = 'source-revision'
const id = 'Starting::cart'
const fixture = {
  files: [
    { file: 'models/Destination.sysml', owners: [{ id: '', name: 'File root', qualifiedName: '' },
      { id: 'Destination', name: 'Destination', qualifiedName: 'Destination' }] },
    { file: 'Other.sysml', owners: [{ id: '', name: 'File root', qualifiedName: '' }] },
  ],
  folders: ['.', 'models', 'models/physical'], fileName: 'Cart.sysml', sourceOwner: 'Starting',
  suggestedPackage: 'CartModel', suggestedFolder: 'models/physical',
}

test('Move to file previews existing and new destinations and changes source only after confirmation', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'https://localhost/?project=cart', pretendToBeVisual: true })
  const names = ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'location']
  const saved = new Map(names.map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const name of names) Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  const previousFetch = globalThis.fetch
  const previousAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const calls = []
  const source = `/api/projects/cart/files/${encodeURIComponent(file)}`
  let rejectApply = false
  let rejectOptions = false
  const response = (data, status = 200) => ({ status, ok: status < 400, text: async () => JSON.stringify(data) })
  globalThis.fetch = async (url, request = {}) => {
    if (url === '/api/help') return response('')
    calls.push({ url, request })
    if (url === `${source}/move-file-options?id=Starting%3A%3Acart`) {
      return rejectOptions ? response({ error: 'The project is on a read-only mount.' }, 403) : response(fixture)
    }
    if (url === `${source}/move-file-preview`) {
      const { id: element, destination } = JSON.parse(request.body)
      assert.equal(element, id)
      assert.equal(request.headers['If-Match'], revision)
      return response({
        token: 'reviewed-plan', sourceFile: file, file: destination.file, oldQualifiedName: id,
        newQualifiedName: destination.newFile ? 'Physical::cart' : 'Destination::cart', movedElementId: 'target',
        affectedFiles: [file, destination.file, 'References.sysml'], affectedViews: ['Views.sysml'], referenceCount: 2,
      })
    }
    if (url === `${source}/move-file-apply`) {
      assert.equal(request.headers['If-Match'], revision)
      assert.deepEqual(JSON.parse(request.body), { token: 'reviewed-plan' })
      if (rejectApply) return response({ error: 'The saved source changed.' }, 409)
      return response({ name: 'models/physical/Custom.sysml', movedElementId: 'target', projectEditToken: 'undo-id' })
    }
    assert.fail(`unexpected request ${url}`)
  }

  const temporary = await mkdtemp(fileURLToPath(new URL('./.move-file-', import.meta.url)))
  let root, act
  try {
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/MoveFileDialog.tsx', import.meta.url)),
        fileURLToPath(new URL('../src/api.ts', import.meta.url)), fileURLToPath(new URL('../src/components/Sidebar.tsx', import.meta.url)),
        fileURLToPath(new URL('../src/components/ProjectMap.tsx', import.meta.url))],
      outdir: temporary, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
      outExtension: { '.js': '.mjs' }, loader: { '.css': 'empty' },
    })
    const React = await import('react')
    act = React.act
    const { createRoot } = await import('react-dom/client')
    const { default: MoveFileDialog } = await import(pathToFileURL(`${temporary}/components/MoveFileDialog.mjs`).href)
    const { default: Sidebar } = await import(pathToFileURL(`${temporary}/components/Sidebar.mjs`).href)
    const { default: ProjectMap } = await import(pathToFileURL(`${temporary}/components/ProjectMap.mjs`).href)
    const { previewMoveFile, applyMoveFile } = await import(pathToFileURL(`${temporary}/api.mjs`).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    let activePlan, createsFile, result, closed = 0
    const onClose = () => { closed++; root.render(null) }
    const props = {
      sourceFile: file, elementId: id, qualifiedName: id,
      preview: (destination, signal) => previewMoveFile(file, revision, id, destination, signal),
      apply: async (plan, creates) => { activePlan = plan; createsFile = creates; result = await applyMoveFile(file, revision, plan.token) },
      onClose,
    }
    const render = async (theme = 'light') => act(async () => {
      document.documentElement.dataset.theme = theme
      root.render(React.createElement(MoveFileDialog, { ...props }))
    })
    const dialog = () => host.querySelector('[role=dialog]')
    const byLabel = label => {
      const item = [...dialog().querySelectorAll('label')].find(item => (item.htmlFor ? item.textContent : item.firstChild.textContent).trim() === label)
      assert.ok(item, `missing label ${label}`)
      return item.htmlFor ? document.getElementById(item.htmlFor) : item.querySelector('input,select')
    }
    const set = async (label, value) => act(async () => {
      const field = byLabel(label)
      if (field.tagName === 'SELECT') field.value = value
      else Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(field, value)
      field.dispatchEvent(new dom.window.Event(field.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
    })
    const button = name => [...dialog().querySelectorAll('button')].find(item => item.textContent.trim() === name)
    const click = async name => {
      const item = button(name)
      assert.ok(item, `missing button ${name}`)
      await act(async () => { item.focus(); item.click() })
    }
    const last = () => JSON.parse(calls.at(-1).request.body)

    await render()
    assert.equal(button('Preview move').disabled, true, 'requires an explicit destination')
    assert.equal(byLabel('Destination file').value, '', 'the first file must not look selected before it is chosen')
    assert.match(dialog().textContent, /Current file.*Starting\.sysml/s)
    await set('Find a destination file', 'Destination')
    assert.deepEqual([...byLabel('Destination file').options].filter(option => !option.hidden).map(option => option.value), ['models/Destination.sysml'])
    assert.equal(byLabel('Destination file').value, '')
    await set('Destination file', 'models/Destination.sysml')
    assert.equal(byLabel('Destination owner').disabled, false, 'choosing the first result must enable its owner')
    await set('Destination owner', 'Destination')
    await click('Preview move')
    assert.deepEqual(last().destination, { file: 'models/Destination.sysml', ownerId: 'Destination' })
    assert.match(dialog().querySelector('[aria-label="Move preview"]').textContent, /Destination::cart.*2 references.*References\.sysml.*Views\.sysml/s)
    assert.equal(document.activeElement, button('Move and save'))
    assert.equal(activePlan, undefined, 'preview does not apply the transaction')
    await click('Cancel')
    assert.equal(closed, 1)
    assert.equal(activePlan, undefined, 'cancel leaves the project unchanged')

    await render('dark')
    await click('Create new file')
    assert.equal(byLabel('New file name').value, 'Cart.sysml')
    assert.equal(byLabel('Destination folder').value, 'models/physical')
    assert.equal(byLabel('New package name').value, 'CartModel')
    await set('Destination folder', 'models/physical')
    await set('New file name', 'Custom')
    await set('New package name', 'Physical')
    await click('Preview move')
    assert.deepEqual(last().destination, { file: 'models/physical/Custom.sysml', package: 'Physical', newFile: true })
    rejectApply = true
    await click('Move and save')
    assert.match(dialog().querySelector('[role=alert]').textContent, /saved source changed/)
    assert.equal(button('Move and save'), undefined, 'an expired transaction requires a fresh preview')
    assert.equal(closed, 1)
    rejectApply = false
    await click('Preview move')
    await click('Move and save')
    assert.equal(result.name, 'models/physical/Custom.sysml')
    assert.equal(result.projectEditToken, 'undo-id')
    assert.equal(createsFile, true, 'undo can discard tabs for the newly created file')
    assert.equal(closed, 2)

    rejectOptions = true
    await render()
    assert.match(dialog().querySelector('[role=alert]').textContent, /read-only/)
    assert.equal(button('Preview move').disabled, true)
    await click('Cancel')

    const elements = [{ id: 'root', kind: 'root', name: '', qname: '', children: ['Starting'], parentId: '' },
      { id: 'Starting', kind: 'package', name: 'Starting', qname: 'Starting', children: [id], parentId: 'root' },
      { id, kind: 'part', name: 'cart', qname: id, parentId: 'Starting', file, spans: { name: { start: 17, end: 21 } } }]
    const model = { rootId: 'root', rootName: '', elements, diagnostics: [] }
    const moved = []
    const move = (...args) => { moved.push(args) }
    const open = async (part, label, name) => {
      await act(async () => {
        part.focus()
        part.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'F10', shiftKey: true, bubbles: true, cancelable: true }))
      })
      const menu = document.querySelector(`[aria-label="${label}"]`)
      assert.ok(menu, 'the focused part has a keyboard context menu')
      const command = [...menu.querySelectorAll('button')].find(item => item.textContent.trim() === name)
      await act(async () => command.click())
      assert.equal(document.activeElement, part, 'the invoked menu restores focus to its triggering part')
    }
    await act(async () => root.render(React.createElement(Sidebar, { model, fileKey: file, onSelect: () => {}, onMoveToFile: move })))
    const row = host.querySelector(`[title="${id}"]`)
    await open(row, 'Model element actions', 'Move to file…')
    assert.deepEqual(moved, [[id]])

    globalThis.fetch = async url => {
      if (new URL(url, location.href).pathname.endsWith('/tree')) return Response.json({ entries: [{ kind: 'model', name: file }] })
      assert.fail(`unexpected navigation request ${url}`)
    }
    await act(async () => root.render(React.createElement(ProjectMap, { files: [{ name: file }], file: { name: file, model },
      view: null, views: { config: { views: [] } }, onOpen: () => {}, onMoveToFile: move })))
    const parts = [...host.querySelectorAll('summary')].find(item => item.textContent.trim() === 'Parts')
    await act(async () => parts.click())
    await open(host.querySelector(`[title="${id}"]`), 'Part actions', 'Move to file…')
    assert.deepEqual(moved, [[id], [id, file]])
  } finally {
    if (root) await act(async () => root.unmount())
    globalThis.fetch = previousFetch
    globalThis.IS_REACT_ACT_ENVIRONMENT = previousAct
    for (const [name, descriptor] of saved) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else delete globalThis[name]
    }
    dom.window.close()
    await rm(temporary, { recursive: true, force: true })
  }
})

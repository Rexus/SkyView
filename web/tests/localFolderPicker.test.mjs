import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('local folders browse approved locations, ignore stale answers and open only a confirmed path', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost', pretendToBeVisual: true })
  const names = ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'location']
  const saved = new Map(names.map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const name of names) Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  const previousFetch = globalThis.fetch
  const previousAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let catalog = { roots: [], localApprovals: true }
  const calls = []
  const opened = []
  let finishOldRequest
  const response = (data, ok = true) => ({ ok, status: ok ? 200 : 404, json: async () => data })
  globalThis.fetch = async (input, init) => {
    const url = new URL(input, 'http://localhost')
    assert.equal(url.pathname, '/api/local-folders')
    const root = url.searchParams.get('root')
    const path = url.searchParams.get('path')
    calls.push({ root, path, signal: init.signal })
    if (!root) return response(catalog)
    if (root === 'studio') return new Promise(resolve => { finishOldRequest = resolve })
    if (path === '.') return response({ path, folders: ['Archive files', 'Teams & Tests'] })
    if (path === 'Teams & Tests' || path === '/srv/approved/Teams & Tests') {
      return response({ path: 'Teams & Tests', folders: ['Teams & Tests/model files'] })
    }
    if (path === 'Teams & Tests/model files') return response({ path, folders: [], readOnly: true })
    return response({ error: 'The folder is unavailable or cannot be opened' }, false)
  }
  const temp = await mkdtemp(fileURLToPath(new URL('./.folder-picker-', import.meta.url)))
  let mounted, act
  try {
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/LocalFolderPicker.tsx', import.meta.url))],
      outdir: temp, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
      outExtension: { '.js': '.mjs' }, loader: { '.css': 'empty' },
    })
    const React = await import('react')
    act = React.act
    const { createRoot } = await import('react-dom/client')
    const { default: LocalFolderPicker } = await import(pathToFileURL(`${temp}/LocalFolderPicker.mjs`).href)
    const host = document.querySelector('#root')
    mounted = createRoot(host)
    const render = async (readOnly = false) => act(async () => mounted.render(React.createElement(LocalFolderPicker, {
      disabled: false, readOnly, onOpen: (...args) => opened.push(args),
    })))
    const button = name => [...host.querySelectorAll('button')].find(item =>
      (item.getAttribute('aria-label') ?? item.textContent.trim()) === name)
    const click = async name => act(async () => {
      const item = button(name)
      assert.ok(item, `missing button ${name}`)
      item.focus()
      item.click()
    })
    const enterPath = async path => {
      const input = host.querySelector('.local-folder-address input')
      await act(async () => {
        input.focus()
        Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype, 'value').set.call(input, path)
        input.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
      })
      assert.equal(button('Open folder').disabled, true, 'manual input must be confirmed by browsing')
      await act(async () => {
        const enter = new dom.window.KeyboardEvent('keydown', { bubbles: true, cancelable: true, key: 'Enter' })
        input.dispatchEvent(enter)
        assert.equal(enter.defaultPrevented, true, 'Enter is path navigation, not project registration')
      })
    }

    await render()
    assert.match(host.textContent, /No approved locations yet/)
    assert.equal(button('Open folder').disabled, true)
    assert.match(host.querySelector('details[open] code').textContent, /skyview local-folder authorize/)
    catalog = { roots: ['archive', 'studio'], localApprovals: true, approvalWarnings: ['An approval is unavailable.'] }
    await click('Refresh approved locations')
    assert.equal(calls.filter(item => !item.root).length, 2)
    assert.match(host.textContent, /An approval is unavailable/)
    await click('studio')
    assert.match(host.querySelector('[role="status"]').textContent, /Loading folder/)
    const stale = calls.at(-1)
    assert.equal(stale.root, 'studio')
    assert.equal(button('Open folder').disabled, true)
    await click('Locations')
    assert.equal(document.activeElement, button('studio'))
    await click('archive')
    assert.equal(stale.signal.aborted, true)
    await act(async () => finishOldRequest(response({ path: '.', folders: ['STALE'] })))
    assert.equal(button('STALE'), undefined)
    assert.equal(button('Parent folder').disabled, true)
    assert.equal(document.activeElement, button('Archive files'))
    await act(async () => document.activeElement.dispatchEvent(new dom.window.KeyboardEvent('keydown', {
      key: 'End', bubbles: true, cancelable: true,
    })))
    assert.equal(document.activeElement, button('Teams & Tests'))
    assert.equal(button('Archive files').tabIndex, -1)
    assert.equal(button('Teams & Tests').tabIndex, 0)
    await click('Teams & Tests')
    await click('model files')
    assert.match(host.textContent, /No subfolders/)
    assert.match(host.textContent, /mounted read-only/)
    assert.equal(button('Open folder').disabled, false, 'a read-only mount can still open for inspection')
    assert.equal(host.querySelector('[aria-current="location"]').textContent, 'model files')
    await click('Parent folder')
    assert.equal(document.activeElement, button('model files'))
    assert.equal(host.querySelector('[aria-current="location"]').textContent, 'Teams & Tests')
    await enterPath('/srv/approved/Teams & Tests')
    assert.equal(calls.at(-1).path, '/srv/approved/Teams & Tests')
    assert.equal(host.querySelector('.local-folder-address input').value, 'Teams & Tests')
    assert.deepEqual(opened, [])
    await enterPath('absent')
    assert.match(host.querySelector('[role="alert"]').textContent, /folder is unavailable/)
    assert.equal(button('Open folder').disabled, true)
    await click('archive')
    assert.equal(host.querySelector('[role="alert"]'), null)
    await click('Teams & Tests')
    await render(true)
    assert.match(host.textContent, /Choose a writable workspace/)
    assert.equal(button('Open folder').disabled, true)
    await render()
    await click('Open folder')
    assert.deepEqual(opened, [['archive', 'Teams & Tests', '']])

    catalog = { roots: [], localApprovals: true }
    await click('Refresh approved locations')
    assert.match(host.querySelector('[role="alert"]').textContent, /no longer approved/)
    assert.equal(button('Open folder').disabled, true)
  } finally {
    if (mounted) await act(async () => mounted.unmount())
    globalThis.fetch = previousFetch
    globalThis.IS_REACT_ACT_ENVIRONMENT = previousAct
    for (const [name, descriptor] of saved) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else delete globalThis[name]
    }
    dom.window.close()
    await rm(temp, { recursive: true, force: true })
  }
})

import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import test from 'node:test'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('engineering packages preview without writing and apply only the approved selection', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost', pretendToBeVisual: true })
  const temp = await mkdtemp(fileURLToPath(new URL('./.engineering-packages-', import.meta.url)))
  const globals = new Map(['window', 'document', 'navigator', 'HTMLElement', 'Element', 'location', 'fetch', 'IS_REACT_ACT_ENVIRONMENT']
    .map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const name of ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'location']) {
    Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  }
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root, act
  try {
    const component = fileURLToPath(new URL('../src/components/EngineeringPackages.tsx', import.meta.url))
    const output = `${temp}/EngineeringPackages.mjs`
    await build({ entryPoints: [component], outfile: output, bundle: true, packages: 'external',
      platform: 'node', format: 'esm', jsx: 'automatic', loader: { '.css': 'empty' } })
    const React = await import('react')
    act = React.act
    const { createRoot } = await import('react-dom/client')
    const { default: EngineeringPackages } = await import(pathToFileURL(output).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    const base = '/api/projects/local-plant/files'
    const file = 'models/Plant.sysml'
    const path = `${base}/models%2FPlant.sysml/engineering-packages`
    const operations = []
    const replies = []
    const onApplied = reply => replies.push(reply)
    let revision = 'original'
    let status = 200
    globalThis.fetch = async (url, init = {}) => {
      if (url === base) return Response.json({ files: [{ name: file }] })
      assert.equal(url, path)
      if (init.method) {
        operations.push({ method: init.method, revision: init.headers['If-Match'], body: JSON.parse(init.body) })
        if (init.method === 'POST') return Response.json({ previewRevision: 'verified', additions: [
          { qualifiedName: 'Plant::Functional', source: 'package Functional;' },
        ] })
        if (status === 409) return Response.json({ error: 'The saved model changed.' }, { status })
        revision = 'saved'
        return Response.json({ name: file, revision })
      }
      return Response.json({ revision, owners: [{ id: 'Plant', qualifiedName: 'Plant', members: ['Operational'], packages: ['Operational'] }],
        packages: [{ concern: 'Operational', name: 'Operational', guide: 'Capture the boundary.' },
          { concern: 'Functional', name: 'Functional', guide: 'Capture behavior.' }] })
    }
    const show = disabled => act(async () => root.render(React.createElement(EngineeringPackages, {
      project: 'local-plant', disabled, onApplied,
    })))
    const button = name => [...host.querySelectorAll('button')].find(item => item.textContent.trim() === name)
    const click = name => act(async () => button(name).click())
    await show(false)
    await click('Add engineering packages')
    assert.equal(host.querySelector('select').value, file)
    assert.equal(host.querySelector('input[type=checkbox]').disabled, true, 'already authored packages are excluded')
    await act(async () => host.querySelectorAll('input[type=checkbox]')[1].click())
    await click('Preview package additions')
    assert.match(document.activeElement.textContent, /Package additions in/)
    assert.deepEqual(operations, [{ method: 'POST', revision: 'original', body: {
      owner: 'Plant', packages: [{ concern: 'Functional', name: 'Functional' }],
    } }])
    await show(true)
    assert.equal(button('Apply package additions').disabled, true)
    assert.deepEqual(replies, [])
    await show(false)
    status = 409
    await click('Apply package additions')
    assert.match(host.querySelector('[role=alert]').textContent, /saved model changed/)
    assert.equal(button('Apply package additions'), undefined)
    assert.deepEqual(replies, [])
    status = 200
    await click('Preview package additions')
    await click('Apply package additions')
    assert.deepEqual(operations.at(-1), { ...operations[0], method: 'PUT', body: {
      ...operations[0].body, previewRevision: 'verified',
    } })
    assert.deepEqual(replies, [{ name: file, revision: 'saved' }])
    assert.match(host.textContent, /Added one package/)
  } finally {
    if (root) await act(async () => root.unmount())
    for (const [name, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, name, descriptor)
      else delete globalThis[name]
    }
    dom.window.close()
    await rm(temp, { recursive: true, force: true })
  }
})

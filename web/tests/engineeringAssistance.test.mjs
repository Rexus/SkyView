import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import test from 'node:test'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('assistance settings save explicitly and engineering guidance opens actual saved artifacts', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost', pretendToBeVisual: true })
  const temp = await mkdtemp(fileURLToPath(new URL('./.engineering-assistance-', import.meta.url)))
  const globals = new Map(['window', 'document', 'navigator', 'HTMLElement', 'Element', 'location', 'fetch', 'IS_REACT_ACT_ENVIRONMENT']
    .map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const name of ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'location']) {
    Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  }
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root, act
  try {
    const components = ['AssistanceSettings', 'EngineeringOverview']
    await build({
      entryPoints: {
        ...Object.fromEntries(components.map(name => [name, fileURLToPath(new URL(`../src/components/${name}.tsx`, import.meta.url))])),
        engineeringAssistance: fileURLToPath(new URL('../src/engineeringAssistance.ts', import.meta.url)),
      },
      outdir: temp, bundle: true, packages: 'external', platform: 'node', format: 'esm', jsx: 'automatic',
      outExtension: { '.js': '.mjs' }, loader: { '.css': 'empty' },
    })
    const React = await import('react')
    act = React.act
    const { createRoot } = await import('react-dom/client')
    const [AssistanceSettings, EngineeringOverview] = await Promise.all(components.map(async name =>
      (await import(pathToFileURL(`${temp}/${name}.mjs`).href)).default))
    const { engineeringSelection } = await import(pathToFileURL(`${temp}/engineeringAssistance.mjs`).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    const opened = []
    let remote = { settings: { mode: 'tips' }, revision: 'default' }
    let stale = false
    let profile = { id: 'unrestricted', available: true }
    const writes = []
    const artifacts = [
      { id: 'named-req', name: 'Supply request', qualifiedName: 'Needs::supplyRequest', kind: 'requirement', file: 'models/Needs.sysml', line: 12 },
      { id: 'unrelated', name: 'Unrelated test', qualifiedName: 'Needs::unrelated', kind: 'verification', file: 'models/Needs.sysml', line: 20 },
      { id: 'test-case', name: 'Flow test', qualifiedName: 'Validation::flowTest', kind: 'verification', file: 'models/Validation.sysml', line: 9 },
      { id: 'saved-overall', name: 'System overall', kind: 'view', file: 'models/Plant.sysml', view: 'system-overall' },
    ]
    const viewOpened = []
    const [requirement, unrelated, linked] = artifacts.slice(0, 3).map(artifact => ({
      ...artifact, id: artifact.qualifiedName, qname: artifact.qualifiedName,
    }))
    const selection = engineeringSelection({
      elements: [requirement, unrelated, { kind: 'verify', sourceId: linked.id, targetId: requirement.id },
        { kind: 'satisfy', negated: true, sourceId: unrelated.id, targetId: requirement.id }],
      external: [linked],
    }, requirement.file, requirement.id)
    assert.deepEqual(selection.related, [{ file: linked.file, qualifiedName: linked.qname }])
    globalThis.fetch = async (path, init = {}) => {
      if (path === '/api/help/assistance') {
        if (init.method === 'PUT') {
          writes.push({ revision: init.headers['If-Match'], body: JSON.parse(init.body) })
          assert.equal(init.headers['If-Match'], remote.revision)
          if (stale) {
            remote = { settings: { mode: 'professional' }, revision: 'elsewhere' }
            return Response.json({ error: 'Assistance settings changed.' }, { status: 409 })
          }
          remote = { settings: JSON.parse(init.body), revision: 'saved' }
        }
        return Response.json(remote)
      }
      assert.equal(path, '/api/projects/local-plant/engineering-overview')
      return Response.json({ profile, state: 'ready', artifacts, naming: { usages: { style: 'camel-case', enforcement: 'advisory' } } })
    }

    const show = (name, Component, props) => act(async () => root.render(React.createElement(Component, {
      key: name, onClose: () => {}, ...props,
    })))
    const choose = (label, value) => act(async () => {
      const field = [...host.querySelectorAll('label')].find(item => item.querySelector('.field-label')?.textContent === label)
      const select = field.querySelector('select')
      select.value = value
      select.dispatchEvent(new window.Event('change', { bubbles: true }))
    })
    const button = name => [...host.querySelectorAll('button')].find(item => (item.getAttribute('aria-label') || item.textContent.trim()) === name)
    const click = name => act(async () => button(name).click())
    const openOverview = (key, activeSelection = selection) => show(key, EngineeringOverview, {
      project: 'local-plant', currentFile: 'models/Needs.sysml', currentLine: 12,
      selection: activeSelection, onViewModel: artifact => viewOpened.push(artifact),
      onOpen: artifact => opened.push(artifact),
    })

    await show('settings', AssistanceSettings)
    assert.equal(host.querySelector('h2').textContent, 'Assistance settings')
    assert.equal(host.querySelector('select').value, 'tips')
    assert.ok(button('Apply assistance settings').disabled)
    await choose('Assistance mode', 'custom')
    await choose('Requirements', 'guided')
    await choose('Git', 'off')
    assert.deepEqual(writes, [])
    await click('Apply assistance settings')
    assert.deepEqual(writes, [{ revision: 'default', body: { mode: 'custom', disciplines: { requirements: 'guided', git: 'off' } } }])
    assert.match(host.textContent, /Assistance settings saved/)

    await openOverview('overview-guided')
    assert.match(host.textContent, /Unrestricted SysML/)
    assert.match(host.textContent, /Working with Supply request/)
    assert.match(host.textContent, /recommends names like pressureSensor/)
    assert.equal(button('Review Unrelated test'), undefined)
    await click('Review Flow test')
    await click('Open Flow test in Model diagram')
    await click('Open System overall in models/Plant.sysml')
    assert.deepEqual(opened, [artifacts[2], artifacts[3]])
    assert.deepEqual(viewOpened, [artifacts[2]])
    await openOverview('overview-no-relation', { ...selection, related: [] })
    assert.equal(button('Review Flow test'), undefined)
    assert.ok(button('Open Flow test in models/Validation.sysml'))
    assert.equal(writes.length, 1)

    await show('settings-stale', AssistanceSettings)
    await choose('Assistance mode', 'guided')
    stale = true
    await click('Apply assistance settings')
    assert.equal(writes[1].revision, 'saved')
    assert.match(host.querySelector('[role=alert]').textContent, /settings changed/)
    assert.ok(button('Apply assistance settings').disabled)
    assert.equal(document.activeElement, button('Reload assistance settings'))
    await click('Reload assistance settings')
    assert.equal(host.querySelector('select').value, 'professional')
    assert.equal(writes.length, 2)

    await openOverview('overview-professional')
    assert.equal(host.querySelector('[aria-label="Contextual guidance"]'), null)
    await click('Open Supply request in models/Needs.sysml')
    assert.deepEqual(opened.at(-1), artifacts[0])
    assert.equal(writes.length, 2)

    profile = { id: 'sysmod-derived', available: false }
    remote = { settings: { mode: 'guided' }, revision: 'external' }
    await openOverview('overview-unavailable-profile')
    assert.match(host.textContent, /methodology profile is unavailable/)
    assert.equal(host.querySelector('[aria-label="Contextual guidance"]'), null)
    assert.ok(button('Open System overall in models/Plant.sysml'))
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

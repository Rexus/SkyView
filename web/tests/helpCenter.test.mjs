import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('embedded guide topics, contextual links and replayable tour agree', async () => {
  const dom = new JSDOM('<base href="/tools/skyview/"><div id="root"></div>', { url: 'http://localhost/tools/skyview/' })
  const temp = await mkdtemp(fileURLToPath(new URL('./.help-', import.meta.url)))
  const globals = ['window', 'document', 'HTMLElement', 'Element', 'localStorage', 'sessionStorage', 'fetch', 'IS_REACT_ACT_ENVIRONMENT']
  const previous = globals.map(key => [key, Object.getOwnPropertyDescriptor(globalThis, key)])
  for (const key of globals.slice(0, -2)) {
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] ?? dom.window })
  }
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root
  try {
    await build({
      stdin: { contents: "export * from '../src/components/HelpCenter'; export * from '../src/documentationMarkdown'",
        resolveDir: fileURLToPath(new URL('.', import.meta.url)), loader: 'ts' },
      outfile: temp + '/help.mjs', bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
    })
    const { helpTopics, helpLink, renderDocumentation, tourSteps, OpenGuide, GuidedTour, UserGuide, useGuidedTour } =
      await import(pathToFileURL(temp + '/help.mjs').href)
    const { createElement, act, useState } = await import('react')
    const { createRoot } = await import('react-dom/client')
    const read = name => readFile(new URL('../../docs/help/' + name, import.meta.url), 'utf8')
    const core = await read('README.md')
    const hosted = await read('hosted.md')
    const files = { 'README.md': core, 'hosted.md': hosted }
    const topics = helpTopics(core + '\n\n' + hosted)
    const ids = new Set(topics.map(topic => topic.id))
    assert.equal(ids.size, topics.length, 'topic IDs must be unique')
    for (const [file, contents] of Object.entries(files)) {
      const rendered = JSDOM.fragment(renderDocumentation(contents))
      for (const link of rendered.querySelectorAll('a[href]')) {
        const href = link.getAttribute('href')
        if (href.startsWith('https://')) continue
        const topic = helpLink(href)
        const destination = href.split('#')[0].replace(/^\.\//, '') || file
        assert.ok(topic && files[destination] && helpTopics(files[destination]).some(entry => entry.id === topic), href)
      }
      assert.equal(rendered.querySelectorAll('img').length, 0)
    }
    const src = fileURLToPath(new URL('../src/components/', import.meta.url))
    for (const file of ['DiagramToolbar', 'Inspector', 'LocalFolderPicker', 'ProjectBar', 'GitProjectForm', 'SourceView', 'TypeReferenceField', 'modals']) {
      const code = await readFile(src + file + '.tsx', 'utf8')
      for (const [, topic] of code.matchAll(/(?:topic|helpTopic)="([a-z0-9-]+)"/g)) assert.ok(ids.has(topic), topic)
    }
    for (const step of tourSteps) assert.ok(helpTopics(core).some(topic => topic.id === step.topic), step.title)
    const unsafe = JSDOM.fragment(renderDocumentation('<script>alert(1)</script> [bad](javascript:alert(1))'))
    assert.equal(unsafe.querySelectorAll('script, a').length, 0)

    let reads = 0
    let account = 'single-user/local'
    const preferences = new Map()
    const writes = []
    let writeAttempts = 0
    let rejectNextSave = false
    globalThis.fetch = async (path, request) => {
      if (path === '/tools/skyview/api/help/tour') {
        if (request?.method === 'PUT') {
          writeAttempts++
          if (rejectNextSave) {
            rejectNextSave = false
            return new Response(null, { status: 500 })
          }
          const { enabled } = JSON.parse(request.body)
          writes.push({ account, enabled })
          preferences.set(account, { enabled, revision: String(writes.length) })
        }
        return Response.json(preferences.get(account) ?? { enabled: true, revision: '' })
      }
      assert.equal(path, '/tools/skyview/api/help')
      reads++
      return new Response(core, { headers: { 'Content-Type': 'text/plain' } })
    }
    function Example() {
      const tour = useGuidedTour(account)
      const [guide, setGuide] = useState()
      return createElement(OpenGuide.Provider, { value: setGuide },
        createElement('button', { onClick: () => tour.onReplay() }, 'Replay'),
        createElement('button', { onClick: () => setGuide('getting-started') }, 'Open handbook'),
        createElement('button', { onClick: () => tour.autoShow.setEnabled(true) }, 'Enable automatic tour'),
        tour.visible && createElement(GuidedTour, {
          ...tour, action: { label: 'Open example', run: () => tour.onStep(1) },
        }),
        guide && createElement(UserGuide, { key: guide, initialTopic: guide, version: 'SkyView test build',
          onStartTour: () => { setGuide(undefined); tour.onReplay(true) }, onClose: () => setGuide(undefined) }))
    }
    const host = document.querySelector('#root')
    root = createRoot(host)
    const click = async label => {
      const button = [...host.querySelectorAll('button')].find(item => item.textContent === label)
      assert.ok(button, label)
      await act(async () => button.click())
    }
    const remount = async ({ freshWindow = false } = {}) => {
      await act(async () => root.unmount())
      if (freshWindow) window.sessionStorage.clear()
      root = createRoot(host)
      await act(async () => root.render(createElement(Example)))
    }
    await act(async () => root.render(createElement(Example)))
    assert.match(host.textContent, /Explore SkyView/)
    await click('Skip')
    assert.doesNotMatch(host.textContent, /Explore SkyView/)
    await remount()
    assert.ok(!host.querySelector('.guided-tour'), 'Skip persists after refresh')
    await remount({ freshWindow: true })
    assert.ok(!host.querySelector('.guided-tour'), 'Skip persists beyond the original browser session')
    assert.deepEqual(writes, [{ account, enabled: false }], 'Skip saves the account preference')
    await click('Replay')
    assert.match(host.textContent, /Choose a practice project/)
    await click('Open example')
    assert.match(host.textContent, /Explore the system/)
    await click('Back')
    await click('Read guide')
    assert.match(host.querySelector('article').textContent, /Open a project/)
    assert.match(host.querySelector('[role=dialog]').textContent, /SkyView test build/)
    const link = host.querySelector('article a[href="#work-with-git"]')
    await act(async () => link.click())
    assert.match(host.querySelector('article h3').textContent, /Work with Git/)
    await act(async () => window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' })))
    assert.equal(host.querySelector('[role=dialog]'), null)
    await click('Read guide')
    assert.equal(reads, 1, 'reuses the built-in guide while navigating')
    await remount()
    assert.match(host.textContent, /Choose a practice project/, 'resumes across project navigation')
    await act(async () => host.querySelector('.guided-tour-heading h2').dispatchEvent(
      new window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))
    assert.equal(host.querySelector('.guided-tour'), null)
    assert.deepEqual(writes, [{ account, enabled: false }], 'manual replay and Escape leave automatic tours off')

    await click('Enable automatic tour')
    assert.match(host.textContent, /Choose a practice project/)
    await remount({ freshWindow: true })
    assert.match(host.textContent, /Explore SkyView/, 'explicit re-enable resumes automatic onboarding in new windows')
    const finishFrom = async step => {
      for (let i = step + 1; i < tourSteps.length; i++) await click('Next')
      await click('Finish')
    }
    const beforeReplay = writeAttempts
    await click('Open handbook')
    assert.equal(host.querySelector('article h3').textContent, 'Getting started')
    const figure = host.querySelector('article figure img')
    assert.equal(figure.getAttribute('src'), '/tools/skyview/help/beta-1-workbench.jpg')
    assert.match(figure.alt, /diagram.*SysML source/)
    await click('Open guided tour')
    assert.equal(host.querySelector('[role=dialog]'), null)
    await click('Open example')
    await remount()
    assert.match(host.textContent, /Explore the system/, 'manual tour keeps its step after navigation')
    await click('Read guide')
    assert.equal(host.querySelector('article h3').textContent, 'Navigate the model')
    await act(async () => window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' })))
    await click('Back to Getting started')
    assert.equal(host.querySelector('article h3').textContent, 'Getting started')
    await act(async () => window.dispatchEvent(new window.KeyboardEvent('keydown', { key: 'Escape' })))
    await finishFrom(1)
    await remount()
    assert.ok(!host.querySelector('.guided-tour'), 'manual Finish dismisses the tour in the current window')
    await click('Replay')
    await remount()
    await finishFrom(0)
    assert.equal(writeAttempts, beforeReplay, 'manual Finish never sends a preference write')
    assert.equal(preferences.get(account).enabled, true)
    await remount({ freshWindow: true })
    assert.match(host.textContent, /Explore SkyView/, 'manual Finish preserves automatic onboarding in new windows')

    await click('Start guided tour')
    await finishFrom(0)
    await remount({ freshWindow: true })
    assert.ok(!host.querySelector('.guided-tour'), 'Finish prevents automatic replay in a fresh window')
    assert.deepEqual(writes, [{ account, enabled: false }, { account, enabled: true }, { account, enabled: false }])

    const originalAccount = account
    account = 'multi-user/alice'
    await remount()
    assert.match(host.textContent, /Explore SkyView/, 'a different account retains its own preference')
    rejectNextSave = true
    await click('Skip')
    assert.match(host.querySelector('.guided-tour [role=status]').textContent, /Could not save your tour preference/)
    await click('Skip')
    assert.ok(!host.querySelector('.guided-tour'), 'the tour stays actionable until the choice can be saved')
    account = originalAccount
    await remount()
    assert.equal(host.querySelector('.guided-tour'), null)
  } finally {
    if (root) {
      const { act } = await import('react')
      await act(async () => root.unmount())
    }
    for (const [key, descriptor] of previous) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else delete globalThis[key]
    }
    dom.window.close()
    await rm(temp, { recursive: true, force: true })
  }
})

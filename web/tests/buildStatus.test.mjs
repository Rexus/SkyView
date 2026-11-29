import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import test from 'node:test'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('footer distinguishes publisher, version, model revision and hosting in its report', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/' })
  const temp = await mkdtemp(fileURLToPath(new URL('./.build-status-', import.meta.url)))
  const globals = new Map(['window', 'document', 'navigator', 'fetch', 'IS_REACT_ACT_ENVIRONMENT']
    .map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const key of ['window', 'document', 'navigator']) {
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root
  try {
    const components = ['BuildStatus', 'ProjectCredits']
    await build({ entryPoints: components.map(name =>
      fileURLToPath(new URL(`../src/components/${name}.tsx`, import.meta.url))),
      outdir: temp, outExtension: { '.js': '.mjs' }, bundle: true, packages: 'external',
      platform: 'node', format: 'esm', jsx: 'automatic' })
    const { act, createElement, Fragment, useState } = await import('react')
    const { createRoot } = await import('react-dom/client')
    const [{ default: BuildStatus }, { default: ProjectCredits }] = await Promise.all(components.map(name =>
      import(pathToFileURL(`${temp}/${name}.mjs`).href)))
    function Workbench(props) {
      const [credits, setCredits] = useState(false)
      return createElement(Fragment, null,
        createElement(BuildStatus, { ...props, onOpenCredits: () => setCredits(true) }),
        credits && createElement(ProjectCredits, { onClose: () => setCredits(false) }),
      )
    }
    const host = document.querySelector('#root')
    root = createRoot(host)

    const buildInfo = {
      version: 'v0.2.0-beta.1', tag: 'v0.2.0-beta.1', official: true, channel: 'beta',
      revision: 'a'.repeat(40), sourceState: 'clean', executableSHA256: 'b'.repeat(64),
      platform: 'linux/amd64', goVersion: 'go1.24.0', repository: 'https://github.com/Rexus/SkyView',
      copyright: '© Example Creator', license: 'MIT',
    }
    const props = { about: { mode: 'multi-user', account: 'private-user', build: buildInfo },
      unavailable: false, modelRevision: 'c'.repeat(16),
      standards: { release: { release: '2026-04', specification: 'SysML 2.0', releaseCommit: 'release-sha' },
        lockSHA256: 'lock-hash', adapterSHA256: 'adapter-hash', state: 'verified' } }
    let copied
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: {
      async writeText(value) { copied = value },
    } })
    let creditsStatus = 200
    let creditRequests = 0
    globalThis.fetch = async path => {
      assert.equal(path, '/CREDITS.md')
      creditRequests++
      return new Response('# SkyView credits\n\n## Project creators\n\n- Example Creator\n', { status: creditsStatus })
    }
    await act(async () => root.render(createElement(Workbench, props)))
    assert.match(host.textContent, /Official beta/)
    assert.match(host.textContent, /Hosted multi-user/)
    const attribution = host.querySelector('.build-copyright')
    const version = host.querySelector('summary')
    assert.equal(attribution.href, buildInfo.repository)
    assert.equal(attribution.textContent.trim(), '© SkyView')
    assert.equal(attribution.title, 'SkyView on GitHub')
    assert.equal(version.firstElementChild.textContent, buildInfo.version)
    assert.equal(version.querySelector('.badge-info').textContent, 'Preview')
    assert.match(version.getAttribute('aria-label'), /Official beta/)
    await act(async () => version.click())
    assert.equal(host.querySelector('details').open, true)
    assert.match(host.querySelector('.build-status-panel').textContent, new RegExp(props.modelRevision))
    const license = host.querySelector('.build-attribution a')
    assert.equal(license.textContent, 'MIT License')
    assert.equal(license.pathname, '/LICENSE')
    const creditsButton = host.querySelector('.build-attribution button')
    assert.equal(creditsButton.textContent.trim(), 'Project credits')
    assert.doesNotMatch(host.textContent, /Example Creator/)
    assert.equal(creditRequests, 0, 'credits are loaded when requested')
    const copyButton = host.querySelector('.build-status-panel > button')
    const pointerDown = target => target.dispatchEvent(new dom.window.MouseEvent('pointerdown', { bubbles: true }))
    await act(async () => pointerDown(copyButton))
    assert.equal(version.parentElement.open, true, 'clicking inside keeps the menu open')
    await act(async () => copyButton.click())
    const report = JSON.parse(copied)
    assert.equal(report.build.revision, buildInfo.revision)
    assert.equal(report.build.copyright, '© SkyView')
    assert.equal(report.modelRevision, props.modelRevision)
    assert.equal(report.sysml.lockSHA256, 'lock-hash')
    assert.equal(report.deployment, 'multi-user')
    assert.doesNotMatch(copied, /private-user/)
    await act(async () => pointerDown(document.body))
    assert.equal(version.parentElement.open, false, 'clicking elsewhere dismisses the menu')

    await act(async () => version.click())
    await act(async () => copyButton.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))
    assert.equal(version.parentElement.open, false)
    assert.equal(document.activeElement, version)
    await act(async () => version.click())
    await act(async () => creditsButton.click())
    assert.equal(version.parentElement.open, false)
    const dialog = host.querySelector('[role="dialog"]')
    assert.equal(dialog.querySelector('h2').id, dialog.getAttribute('aria-labelledby'))
    assert.equal(dialog.querySelector('li').textContent, 'Example Creator')
    assert.equal(creditRequests, 1)
    await act(async () => dialog.querySelector('button[aria-label="Close"]').click())
    assert.equal(host.querySelector('[role="dialog"]'), null)
    assert.equal(document.activeElement, version)
    assert.doesNotMatch(host.textContent, /Example Creator/)
    assert.equal(dom.window.location.href, 'http://localhost/')

    creditsStatus = 503
    await act(async () => version.click())
    await act(async () => creditsButton.click())
    assert.match(host.querySelector('[role="alert"]').textContent, /could not be loaded/)
    await act(async () => dom.window.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Escape' })))
    assert.equal(host.querySelector('[role="dialog"]'), null)

    await act(async () => root.render(createElement(Workbench, {
      ...props, about: { ...props.about, mode: 'single-user',
        build: { ...buildInfo, tag: undefined, official: false, revision: undefined, sourceState: 'unknown' } },
    })))
    assert.match(host.textContent, /Unofficial build/)
    assert.match(host.textContent, /Local single-user/)
    assert.match(host.textContent, /Unknown/)
    assert.doesNotMatch(host.textContent, /Official beta/)
    assert.equal(version.querySelector('.badge-danger').textContent, 'Unofficial')
    assert.match(version.getAttribute('aria-label'), /Unofficial build · beta base/)

    await act(async () => root.render(createElement(Workbench, {
      ...props, about: { ...props.about,
        build: { ...buildInfo, version: 'v0.2.0', tag: 'v0.2.0', channel: 'stable' } },
    })))
    assert.equal(version.querySelector('.badge-success').textContent, 'Official')
    assert.match(version.getAttribute('aria-label'), /Official release/)
  } finally {
    if (root) {
      const { act } = await import('react')
      await act(async () => root.unmount())
    }
    dom.window.close()
    await rm(temp, { recursive: true, force: true })
    for (const [key, descriptor] of globals) {
      if (descriptor) Object.defineProperty(globalThis, key, descriptor)
      else delete globalThis[key]
    }
  }
})

import assert from 'node:assert/strict'
import { mkdtemp, readFile, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import test from 'node:test'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Help and the footer open the same About dialog with deployment-scoped, secret-free metadata', async () => {
  const dom = new JSDOM('<base href="/tools/skyview/"><div id="root"></div>', { url: 'http://localhost/tools/skyview/project?view=local#selected' })
  const temp = await mkdtemp(fileURLToPath(new URL('./.build-status-', import.meta.url)))
  const globals = new Map(['window', 'document', 'navigator', 'Element', 'fetch', 'IS_REACT_ACT_ENVIRONMENT']
    .map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const key of ['window', 'document', 'navigator', 'Element']) {
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let root
  try {
    const components = ['BuildStatus', 'AboutDialog', 'Header']
    await build({ entryPoints: components.map(name =>
      fileURLToPath(new URL(`../src/components/${name}.tsx`, import.meta.url))),
      outdir: temp, outExtension: { '.js': '.mjs' }, bundle: true, packages: 'external',
      platform: 'node', format: 'esm', jsx: 'automatic' })
    const { act, createElement, Fragment, useState } = await import('react')
    const { createRoot } = await import('react-dom/client')
    const modules = await Promise.all(components.map(name => import(pathToFileURL(`${temp}/${name}.mjs`).href)))
    const [BuildStatus, AboutDialog, Header] = modules.map(module => module.default)
    function Workbench(props) {
      const [about, setAbout] = useState(false)
      const onOpenAbout = () => setAbout(true)
      return createElement(Fragment, null,
        createElement(Header, { diagnostics: [], theme: 'light', onOpenAbout }),
        createElement(BuildStatus, { build: props.about?.build, unavailable: !props.about, onOpenAbout }),
        about && createElement(AboutDialog, { ...props, onClose: () => setAbout(false) }),
      )
    }
    const host = document.querySelector('#root')
    root = createRoot(host)
    const lock = 'a'.repeat(64)
    const buildInfo = {
      version: 'v0.6.0', tag: 'v0.6.0', official: true, channel: 'stable',
      revision: 'b'.repeat(40), sourceState: 'clean', executableSHA256: 'c'.repeat(64),
      builtAt: '2026-12-01T10:00:00Z', validationLockSHA256: lock,
      platform: 'linux/amd64', goVersion: 'go1.25.0', repository: 'https://github.com/Rexus/SkyView', license: 'MIT', copyright: '© SkyView',
    }
    const props = { about: { mode: 'multi-user', account: 'private-user', build: buildInfo, imageDigest: 'sha256:' + 'd'.repeat(64) },
      modelRevision: 'c'.repeat(16),
      standards: { release: { release: '2026-04', specification: 'SysML 2.0 / KerML 1.0', releaseCommit: 'release-sha' },
        bundle: { release: '2026-04', editions: [{ name: 'SysML', version: '2.0', url: 'https://www.omg.org/spec/SysML/2.0' },
          { name: 'KerML', version: '1.0', url: 'https://www.omg.org/spec/KerML/1.0' }] },
        lockSHA256: lock, adapterSHA256: 'adapter-hash', state: 'verified', error: '/private/path' } }
    let copied
    Object.defineProperty(navigator, 'clipboard', { configurable: true, value: {
      async writeText(value) { copied = value },
    } })
    const credits = await readFile(new URL('../../CREDITS.md', import.meta.url), 'utf8')
    globalThis.fetch = async path => {
      assert.equal(path, '/tools/skyview/CREDITS.md')
      return new Response(credits, { headers: { 'Content-Type': 'text/plain' } })
    }
    const render = value => act(async () => root.render(createElement(Workbench, value)))
    const click = element => act(async () => element.click())
    const dismiss = () => act(async () => window.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Escape' })))
    const dialog = () => host.querySelector('[role="dialog"]')
    await render(props)
    const home = host.querySelector('a.brand')
    assert.equal(home.href, 'http://localhost/tools/skyview/')
    assert.equal(home.title, 'Home')
    const version = host.querySelector('.build-status-summary')
    assert.equal(version.querySelector('.badge-success').textContent, 'Official')
    version.focus()
    await click(version)
    assert.equal(dialog().querySelector('h2').textContent, 'About SkyView')
    assert.equal(dialog().querySelector('.about-identity h3').textContent, 'SkyView')
    assert.match(dialog().querySelector('.about-identity').textContent, /© SkyView/)
    assert.match(dialog().textContent, /Hosted multi-user/)
    assert.match(dialog().textContent, /Tested scope passed/)
    assert.equal(dialog().querySelector('a.badge-success[href$="sysml-validation.json"]').textContent, 'Tested scope passed')
    assert.equal(dialog().querySelector('a[href$="performance-baseline.json"]').origin, 'https://github.com')
    assert.match(dialog().textContent, /not checked by this app/)
    assert.equal(dialog().querySelector('a[href$="SHA256SUMS"]').href, buildInfo.repository + '/releases/download/v0.6.0/SHA256SUMS')
    const projectLinks = dialog().querySelector('.modal-head nav[aria-label="Project links"]')
    assert.deepEqual([...projectLinks.querySelectorAll('a')].map(link => link.textContent),
      ['MIT license', 'Repository', 'Release notes', 'Verify release artifacts'])
    assert.equal(projectLinks.querySelector('a[href$="/LICENSE"]').pathname, '/tools/skyview/LICENSE')
    const contributors = dialog().querySelector('section[aria-labelledby="about-contributors-heading"]')
    assert.equal(contributors.querySelector('h3').textContent, 'Contributors')
    assert.equal(contributors.querySelector('.element-doc-preview > p').textContent, 'Founders')
    assert.equal(contributors.querySelector('a[href$="/frieren14"]').textContent, '@frieren14')
    assert.equal(contributors.querySelector('a[href$="/Rexus"]').textContent, '@Rexus')
    await click([...dialog().querySelectorAll('button')].find(button => button.textContent === 'Copy diagnostic report'))
    assert.equal(JSON.parse(copied).build.revision, buildInfo.revision)
    assert.equal(JSON.parse(copied).modelRevision, props.modelRevision)
    assert.doesNotMatch(copied, /private-user|private\/path/)
    await dismiss()
    assert.equal(document.activeElement, version)

    await click(host.querySelector('summary[aria-label="Help"]'))
    await click([...host.querySelectorAll('.header-help button')].find(button => button.textContent === 'About SkyView'))
    assert.match(dialog().textContent, /Tested scope passed/)
    await dismiss()
    await render({ ...props, about: { ...props.about, build: { ...buildInfo, channel: 'beta' } },
      standards: { ...props.standards, lockSHA256: 'different' } })
    assert.equal(version.querySelector('.badge-info').textContent, 'Preview')
    await click(version)
    assert.match(dialog().textContent, /Validation report for the release bundle/)
    assert.doesNotMatch(dialog().textContent, /Tested scope passed/)
    await dismiss()
    await render({ ...props, about: null })
    await click(version)
    assert.match(dialog().textContent, /Version unavailable/)
    assert.match(dialog().textContent, /Release-bound validation evidence unavailable/)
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

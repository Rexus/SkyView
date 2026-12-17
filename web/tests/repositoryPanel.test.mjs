import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('repository controls keep operations explicit, project-scoped, and safe for drafts', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'https://localhost/?project=local-cart', pretendToBeVisual: true })
  const names = ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'location']
  const saved = new Map(names.map(name => [name, Object.getOwnPropertyDescriptor(globalThis, name)]))
  for (const name of names) Object.defineProperty(globalThis, name, { configurable: true, value: dom.window[name] })
  const previousFetch = globalThis.fetch
  const previousAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  let state = {
    status: { branch: 'main', revision: '4afe738', upstream: 'origin/main', ahead: 1, behind: 0, staged: 0, modified: 1, untracked: 1, conflicts: 0 },
    currentSource: 'git-clone', location: '/srv/workspace/cart', modelRoot: 'architecture',
    repository: 'https://name:secret@git.example/cart.git?token=private#hidden',
    branches: ['main', 'design'], remoteBranches: ['origin/main', 'origin/design', 'origin/alternate'], writable: true,
  }
  const actions = []
  const reads = []
  const nextStatusResponses = []
  let worktreeChanges = 0
  globalThis.fetch = async (path, request) => {
    if (request.method === 'POST') {
      assert.equal(path, '/api/projects/local-cart/git/actions')
      const body = JSON.parse(request.body)
      actions.push(body)
      if (body.action === 'stage-model') state = { ...state, status: { ...state.status, staged: 1, modified: 0, ignoredModelFiles: undefined } }
      if (body.action === 'commit') state = { ...state, status: { ...state.status, staged: 0, ahead: 2 } }
      if (body.action === 'pull') return { ok: false, status: 409, json: async () => ({ error: 'Branches diverged. Resolve in Git before retrying.' }) }
      if (body.action === 'switch') state = { ...state, status: { ...state.status, branch: body.branch, upstream: undefined } }
    } else {
      assert.match(path, /^\/api\/projects\/local-cart\/git-status(?:\?refresh=1)?$/)
      reads.push(path)
      const next = nextStatusResponses.shift()
      if (next) return next
    }
    return { ok: true, status: 200, json: async () => state }
  }

  const temporary = await mkdtemp(fileURLToPath(new URL('./.git-panel-', import.meta.url)))
  let root, act
  try {
    await build({
      entryPoints: [fileURLToPath(new URL('../src/components/RepositoryPanel.tsx', import.meta.url))],
      outdir: temporary, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic',
      outExtension: { '.js': '.mjs' }, loader: { '.css': 'empty' },
    })
    const React = await import('react')
    act = React.act
    const { createRoot } = await import('react-dom/client')
    const { default: RepositoryPanel } = await import(pathToFileURL(`${temporary}/RepositoryPanel.mjs`).href)
    const host = document.querySelector('#root')
    root = createRoot(host)
    const render = async (draftsPending = false, visible = true) => act(async () => root.render(React.createElement(RepositoryPanel, {
      visible, draftsPending, onWorktreeChange: async () => { worktreeChanges++ },
    })))
    const button = name => [...host.querySelectorAll('button')].find(item =>
      (item.getAttribute('aria-label') ?? item.textContent.trim()) === name)
    const click = async name => act(async () => {
      const control = button(name)
      assert.ok(control, `missing button ${name}`)
      const menu = control.closest('details')
      if (menu && !menu.open) menu.querySelector('summary').click()
      control.focus()
      control.click()
    })
    const gitMenu = () => host.querySelector('summary[aria-label="Git actions"]')
    const dialog = () => host.querySelector('[role=dialog]')

    await render()
    assert.match(host.textContent, /Managed clone/)
    assert.match(host.textContent, /architecture/)
    assert.match(host.textContent, /1 ahead · 0 behind/)
    assert.match(host.textContent, /1 modified · 1 untracked/)
    assert.doesNotMatch(host.textContent, /Model directory ·/)
    assert.match(host.textContent, /https:\/\/git.example\/cart.git/)
    assert.doesNotMatch(host.innerHTML, /secret|token=|private#hidden/)
    assert.ok(button('Commit staged changes…').disabled)

    const ignoredWarning = () => host.querySelector('.ignored-model-files')
    assert.equal(ignoredWarning(), null)
    state = {
      ...state, statusScope: 'model',
      status: { ...state.status, ignoredModelFiles: [
        { kind: 'saved-views', path: 'models/.Cart.views.json', count: 2 },
        { kind: 'layouts', path: '.skyview/layouts/models/Cart.layout.json', count: 1 },
      ] },
    }
    await click('Refresh repository status')
    const warning = ignoredWarning()
    const summary = warning.querySelector('summary')
    assert.equal(warning.open, false)
    assert.equal(summary.textContent, 'Ignored SkyView files')
    summary.focus()
    assert.equal(document.activeElement, summary)
    const panShortcut = event => { if (event.key === ' ') event.preventDefault() }
    document.addEventListener('keydown', panShortcut, { once: true })
    assert.equal(summary.dispatchEvent(new window.KeyboardEvent('keydown', { key: ' ', bubbles: true, cancelable: true })), true,
      'the canvas shortcut does not consume disclosure activation')
    document.removeEventListener('keydown', panShortcut)
    summary.click()
    assert.equal(warning.open, true)
    assert.match(warning.textContent, /2 saved view files.*1 layout file/s)
    assert.deepEqual([...warning.querySelectorAll('code')].map(code => code.textContent),
      state.status.ignoredModelFiles.map(file => file.path))
    assert.match(host.textContent, /Model directory · 1 modified · 1 untracked/)
    assert.match(host.textContent, /origin\/main · 1 ahead · 0 behind/)
    assert.equal(button('Stage model files').disabled, false, 'ignored files do not block Git actions')

    await render(true)
    assert.equal(gitMenu().getAttribute('aria-disabled'), 'true')
    assert.match(host.textContent, /Save or discard workbench changes/)
    await render()
    await click('Stage model files')
    assert.deepEqual(actions, [{ action: 'stage-model' }])
    assert.match(host.textContent, /Model directory · 1 staged/)
    assert.equal(ignoredWarning(), null, 'a successful update without findings clears the previous warning')
    await click('Commit staged changes…')
    let field = dialog().querySelector('textarea')
    assert.equal(document.activeElement, field)
    await act(async () => {
      Object.getOwnPropertyDescriptor(dom.window.HTMLTextAreaElement.prototype, 'value').set.call(field, '🚀'.repeat(1001))
      field.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    assert.ok(button('Commit staged changes').disabled, 'commit length is counted in UTF-8 bytes')
    assert.match(dialog().querySelector('[role=alert]').textContent, /4,000 UTF-8 bytes/)
    await act(async () => {
      Object.getOwnPropertyDescriptor(dom.window.HTMLTextAreaElement.prototype, 'value').set.call(field, 'Model update')
      field.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    await click('Commit staged changes')
    assert.deepEqual(actions.at(-1), { action: 'commit', message: 'Model update' })
    assert.equal(dialog(), null)

    await click('Push…')
    assert.match(dialog().textContent, /origin\/main/)
    assert.equal(actions.length, 2, 'opening a confirmation never pushes')
    await click('Cancel')
    assert.equal(actions.length, 2)
    assert.equal(document.activeElement, gitMenu(), 'closing confirmation returns focus to Git actions')
    await click('Pull (fast-forward)…')
    await click('Pull (fast-forward)')
    assert.match(dialog().querySelector('[role=alert]').textContent, /Branches diverged/)
    assert.equal(worktreeChanges, 0)
    await click('Cancel')

    await click('Switch branch…')
    field = dialog().querySelector('select')
    assert.equal(document.activeElement, field)
    assert.ok([...field.options].some(option => option.value === 'origin/alternate'))
    assert.ok(![...field.options].some(option => option.value === 'origin/design'), 'a local branch takes precedence over its remote namesake')
    await act(async () => {
      field.value = 'design'
      field.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    await click('Switch branch')
    assert.deepEqual(actions.at(-1), { action: 'switch', branch: 'design' })
    assert.equal(worktreeChanges, 1)

    const ordinaryStatusPath = '/api/projects/local-cart/git-status'
    const pendingResponse = status => ({ status, headers: new Headers({ 'Retry-After': '0' }) })
    const errorResponse = (status, error) => ({ ok: false, status, json: async () => ({ error }) })
    const beforeSlowRead = reads.length
    nextStatusResponses.push(pendingResponse(202), pendingResponse(429))
    await click('Refresh repository status')
    assert.match(host.textContent, /Reading Git status/)
    assert.equal(gitMenu().getAttribute('aria-disabled'), 'true')
    assert.ok(button('Refresh repository status').disabled)
    await act(async () => window.dispatchEvent(new window.Event('focus')))
    assert.equal(reads.length, beforeSlowRead + 1, 'focus does not duplicate a pending read')
    await act(async () => {
      const deadline = Date.now() + 1500
      while (reads.length < beforeSlowRead + 3 && Date.now() < deadline) {
        await new Promise(resolve => setTimeout(resolve, 25))
      }
    })
    assert.deepEqual(reads.slice(beforeSlowRead), [`${ordinaryStatusPath}?refresh=1`, ordinaryStatusPath, ordinaryStatusPath])
    assert.doesNotMatch(host.textContent, /Reading Git status/)
    assert.match(host.textContent, /design/)

    nextStatusResponses.push(errorResponse(504, 'Git status took too long. Refresh repository status to try again.'))
    await click('Refresh repository status')
    assert.match(host.querySelector('[role=alert]').textContent, /took too long/)
    nextStatusResponses.push(errorResponse(503, 'Git could not read this checkout.'))
    await click('Refresh repository status')
    assert.match(host.querySelector('[role=alert]').textContent, /could not read this checkout/)
    await click('Refresh repository status')
    assert.equal(host.querySelector('[role=alert]'), null)

    nextStatusResponses.push(pendingResponse(202))
    await click('Refresh repository status')
    const beforeHide = reads.length
    await render(false, false)
    await act(async () => new Promise(resolve => setTimeout(resolve, 300)))
    assert.equal(reads.length, beforeHide, 'leaving the panel cancels this client’s pending read')
    await render()

    state = { ...state, writable: false, writeBlocked: 'Mounted read-only.' }
    await click('Refresh repository status')
    assert.match(host.textContent, /Mounted read-only/)
    assert.equal(gitMenu(), null)

    state = { ...state, status: { ...state.status, staged: 0, modified: 0, untracked: 0, conflicts: 0 } }
    await click('Refresh repository status')
    assert.match(host.textContent, /Model directory clean/)
    assert.doesNotMatch(host.textContent, /Working tree clean/)
    state = { ...state, statusScope: undefined }
    await click('Refresh repository status')
    assert.match(host.textContent, /Working tree clean/)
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

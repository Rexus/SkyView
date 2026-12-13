import assert from 'node:assert/strict'
import { lstat, mkdir, mkdtemp, readFile, readdir, realpath, rename, unlink, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { parseArgs } from 'node:util'
import { chromium } from 'playwright'

const prefix = 'skyview-missing-active-file-'
const project = 'missing-active-file-fixture'
const projectId = `local-${project}`
const model = 'Availability.sysml'
const moved = 'AvailabilityMoved.sysml'
const other = 'Spare.sysml'
const source = 'package Availability { part system; requirement remainsVisible; }\n'
const changed = source.replace('part system;', 'part system; part diskOnly;')
const sidecar = '.Availability.views.json'
const view = 'overview'
const fixtureFiles = new Map([
  [model, source],
  [other, 'package Spare { part backup; }\n'],
  [sidecar, JSON.stringify({ version: 2, views: [{
    id: view, title: 'System overview', owner: '.', subject: 'Availability',
    presentation: true, width: 440, height: 300,
    nodes: [{ element: 'Availability::system', x: 65, y: 80, width: 210, height: 115 }], edges: [],
  }] }) + '\n'],
])
const { values: args } = parseArgs({ options: {
  prepare: { type: 'boolean' }, base: { type: 'string' }, fixture: { type: 'string' },
  workspace: { type: 'string' }, out: { type: 'string' },
} })

async function prepare() {
  const root = await mkdtemp(join(await realpath(tmpdir()), prefix))
  const fixture = join(root, 'fixture'), workspace = join(root, 'workspace')
  await Promise.all([mkdir(fixture, { mode: 0o700 }), mkdir(workspace, { mode: 0o700 })])
  for (const [name, content] of fixtureFiles) await writeFile(join(fixture, name), content, { flag: 'wx', mode: 0o600 })
  console.log(JSON.stringify({ fixture, workspace, project, projectId }))
}

async function verifyTarget() {
  assert.ok(args.base && args.fixture && args.workspace && args.out, 'Replay requires --base, --fixture, --workspace and --out')
  const base = new URL(args.base)
  assert.equal(base.href, `http://127.0.0.1:${base.port}/`, 'Use a bare HTTP IPv4 loopback endpoint')
  assert.ok(Number(base.port) >= 1024 && !['5173', '8080', '8081', '8082'].includes(base.port), 'Use a dedicated ephemeral port')
  const [fixture, workspace, temporary] = await Promise.all([realpath(args.fixture), realpath(args.workspace), realpath(tmpdir())])
  const root = dirname(fixture)
  assert.ok(relative(temporary, root) === basename(root) && basename(root).startsWith(prefix), 'Use a prepared disposable fixture')
  assert.equal(fixture, join(root, 'fixture'))
  assert.equal(workspace, join(root, 'workspace'))
  assert.equal((await lstat(fixture)).mode & 0o077, 0, 'Use a fixture private to the isolated runner')
  assert.deepEqual((await readdir(fixture)).sort(), [...fixtureFiles.keys()].sort())
  for (const [name, content] of fixtureFiles) {
    const path = join(fixture, name)
    assert.ok((await lstat(path)).isFile(), `${name} must be a regular file`)
    assert.equal(await readFile(path, 'utf8'), content, `${name} differs from a fresh fixture`)
  }
  await assert.rejects(lstat(resolve(args.out)), { code: 'ENOENT' })
  const api = async path => {
    const response = await fetch(new URL(path, base), { redirect: 'error', signal: AbortSignal.timeout(10_000) })
    assert.ok(response.ok, `${path} returned HTTP ${response.status}`)
    return response.json()
  }
  assert.equal((await api('/api/health')).workspace, workspace, 'The endpoint does not serve the disposable workspace')
  const registered = (await api('/api/projects')).projects.find(item => item.id === projectId)
  assert.equal(registered?.name, project)
  assert.equal(registered.origin.kind, 'local')
  const registration = await api(`/api/projects/${projectId}/git-status`)
  assert.equal(registration.currentSource, 'local')
  assert.equal(registration.location, fixture, 'The project is not backed by the disposable fixture')
  const { build } = await api('/api/about')
  return { base, fixture, build }
}

async function verifyMissingActiveFile(page, { base, fixture }, report) {
  const originalPath = join(fixture, model), movedPath = join(fixture, moved)
  const address = new URL(base)
  address.search = new URLSearchParams({ project: projectId, file: model, view })
  const fileURL = new URL(`/api/projects/${projectId}/files/${model}`, base).href
  const current = page.locator('.source-disk-notice').filter({ hasText: 'File unavailable on disk' })
  const unavailable = current.getByRole('status').getByText('File unavailable on disk', { exact: true })
  const control = name => page.getByRole('button', { name, exact: true })
  const diagram = page.getByLabel('Interactive SysML diagram')
  const card = diagram.locator('[data-native-id="Availability::system"]')
  const editor = page.locator('.source-editor .cm-content')
  const save = page.locator('.source-toolbar').getByRole('button', { name: 'Save', exact: true })
  const viewPicker = page.getByLabel('Diagram view', { exact: true })
  const row = name => page.getByRole('button', { name, exact: true }).and(page.locator('.project-model-file'))
  const activeHead = request => request.method() === 'HEAD' && request.url() === fileURL
  const nextHead = status => page.waitForResponse(item => activeHead(item.request()) && item.status() === status, { timeout: 40_000 })
  const refresh = () => page.evaluate(() => window.dispatchEvent(new Event('focus')))
  const waitForSave = () => page.waitForFunction(() => document.querySelector('.source-toolbar button[aria-label="Save"]:enabled'))
  const routeIsOriginal = () => {
    const currentURL = new URL(page.url())
    assert.equal(currentURL.searchParams.get('file'), model)
    assert.equal(currentURL.searchParams.get('view'), view)
  }
  const selectMode = async mode => {
    const button = page.locator('.viewbar').getByRole('button', { name: new RegExp('^' + mode + '(?:\\s|$)') })
    await button.click()
    assert.equal(await button.getAttribute('aria-pressed'), 'true')
  }
  await page.addInitScript(() => localStorage.setItem('skyview-wait-for-reference-index', 'false'))
  await page.goto(address.href)
  await control('Close guided tour').click()
  await card.waitFor()
  await row(model).waitFor()
  assert.equal(await viewPicker.inputValue(), `view:${view}`)
  assert.equal(await unavailable.count(), 0)
  routeIsOriginal()

  let mutation
  try {
    report.step = 'rename and authoritative confirmation'
    const releaseHead = Promise.withResolvers()
    const holdHead = route => activeHead(route.request()) ? releaseHead.promise.then(() => route.continue()) : route.fallback()
    await page.route(fileURL, holdHead)
    try {
      await assert.rejects(lstat(movedPath), { code: 'ENOENT' })
      const request = page.waitForRequest(activeHead, { timeout: 40_000 })
      await rename(originalPath, movedPath)
      mutation = 'renamed'
      await refresh()
      await request
      assert.equal(await unavailable.count(), 0, 'an unresolved file check must not announce removal')
      const rejected = nextHead(404)
      releaseHead.resolve()
      await rejected
      await unavailable.waitFor()
    } finally {
      releaseHead.resolve()
      await page.unroute(fileURL, holdHead)
    }
    assert.equal(await readFile(movedPath, 'utf8'), source)
    await current.getByRole('button', { name: 'Show Projects', exact: true }).click()
    await row(moved).waitFor()
    await row(model).waitFor({ state: 'detached' })
    report.renameConfirmedByHead = true

    report.step = 'missing warning across views'
    report.modes = []
    for (const mode of ['Diagram', 'Grid', 'Requirements', 'Code', 'Split']) {
      await selectMode(mode)
      await unavailable.waitFor()
      await current.getByRole('button', { name: 'Show Projects', exact: true }).waitFor()
      await card.waitFor({ state: 'hidden' })
      assert.equal(await page.locator('.grid-wrap, .requirements-workbench').count(), 0, 'a stale model must not remain editable')
      routeIsOriginal()
      report.modes.push(mode)
    }

    report.step = 'restore the original saved view'
    await rename(movedPath, originalPath)
    mutation = undefined
    await refresh()
    await unavailable.waitFor({ state: 'hidden', timeout: 40_000 })
    await card.waitFor()
    assert.equal(await viewPicker.inputValue(), `view:${view}`)
    routeIsOriginal()
    report.savedViewRestored = true

    report.step = 'delete the active model while its Code draft is open'
    await editor.waitFor()
    const draft = source.replace('part system;', 'part system; part draftOnly;')
    await editor.press('Control+a')
    await page.keyboard.insertText(draft)
    await page.waitForFunction(() => document.querySelector('.source-editor .cm-content')?.textContent.includes('part draftOnly;'))
    await waitForSave()
    await unlink(originalPath)
    mutation = 'deleted'
    await refresh()
    await unavailable.waitFor({ timeout: 40_000 })
    await card.waitFor({ state: 'hidden' })
    assert.equal(await save.isEnabled(), false, 'the unavailable file must disable Save')
    const textBeforeTyping = await editor.textContent()
    assert.match(textBeforeTyping, /part draftOnly;/)
    await editor.press('End')
    await page.keyboard.type('blockedEdit')
    assert.equal(await editor.textContent(), textBeforeTyping, 'the missing-file editor must reject typing')
    routeIsOriginal()
    await assert.rejects(lstat(originalPath), { code: 'ENOENT' })
    report.draftPreservedWhileMissing = true

    report.step = 'a different file restored at the same path does not replace the draft'
    await writeFile(originalPath, changed, { flag: 'wx', mode: 0o600 })
    mutation = 'changed'
    await refresh()
    const changedNotice = page.locator('.source-disk-notice').filter({ hasText: 'File changed on disk' })
    await changedNotice.getByRole('status').getByText('File changed on disk', { exact: true }).waitFor({ timeout: 40_000 })
    assert.equal(await changedNotice.getByRole('button', { name: 'Reload file', exact: true }).isEnabled(), false)
    assert.match(await editor.textContent(), /part draftOnly;/)
    assert.doesNotMatch(await editor.textContent(), /part diskOnly;/)
    assert.equal(await readFile(originalPath, 'utf8'), changed)
    routeIsOriginal()
    report.differentRestoreRemainsGuarded = true

    report.step = 'restore the file without replacing its open draft'
    await writeFile(originalPath, source, 'utf8')
    mutation = undefined
    await refresh()
    await changedNotice.waitFor({ state: 'hidden', timeout: 40_000 })
    await unavailable.waitFor({ state: 'hidden', timeout: 40_000 })
    await card.waitFor()
    await waitForSave()
    assert.match(await editor.textContent(), /part draftOnly;/)
    assert.equal(await viewPicker.inputValue(), `view:${view}`)
    routeIsOriginal()
    report.draftPreservedAfterRestore = true

    report.step = 'select another file explicitly'
    await row(other).click()
    const confirmation = page.getByRole('dialog', { name: 'Discard unsaved changes?', exact: true })
    await confirmation.waitFor()
    routeIsOriginal()
    await confirmation.getByRole('button', { name: 'Discard and open', exact: true }).click()
    await page.waitForURL(url => url.searchParams.get('file') === other)
    await page.waitForFunction(() => document.querySelector('.source-editor .cm-content')?.textContent.includes('part backup;'))
    report.explicitSelectionOnly = true
    for (const [name, content] of fixtureFiles) assert.equal(await readFile(join(fixture, name), 'utf8'), content)
  } finally {
    if (mutation === 'renamed') {
      await assert.rejects(lstat(originalPath), { code: 'ENOENT' })
      await rename(movedPath, originalPath)
    }
    if (mutation === 'deleted') await writeFile(originalPath, source, { flag: 'wx', mode: 0o600 })
    if (mutation === 'changed') {
      assert.equal(await readFile(originalPath, 'utf8'), changed)
      await writeFile(originalPath, source, 'utf8')
    }
  }
}

async function run() {
  const target = await verifyTarget()
  const { revision, sourceState, executableSHA256 } = target.build
  const report = { revision, sourceState, executableSHA256, passed: false, browserErrors: [] }
  let browser
  try {
    browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] })
    const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, locale: 'en-US', reducedMotion: 'reduce' })
    await page.route('**/*', route => new URL(route.request().url()).origin === target.base.origin ? route.continue() : route.abort())
    page.on('pageerror', error => report.browserErrors.push(error.message))
    await verifyMissingActiveFile(page, target, report)
    assert.deepEqual(report.browserErrors, [])
    report.passed = true
  } catch (error) {
    report.error = error.message
    throw error
  } finally {
    try { await browser?.close() } finally {
      if (report.passed) delete report.step
      await writeFile(resolve(args.out), JSON.stringify(report, null, 2) + '\n', { flag: 'wx' })
    }
  }
}

if (args.prepare) await prepare()
else await run()

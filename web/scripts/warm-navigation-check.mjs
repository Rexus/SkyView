import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { lstat, mkdir, mkdtemp, readFile, realpath, utimes, writeFile } from 'node:fs/promises'
import { availableParallelism, tmpdir } from 'node:os'
import { basename, dirname, join, relative, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { parseArgs } from 'node:util'
import { chromium } from 'playwright'

const projectName = 'warm-navigation-fixture'
const projectId = `local-${projectName}`
const projectEndpoint = `/api/projects/${projectId}`
const prefix = 'skyview-warm-navigation-'
const reader = 'Reader.sysml', replica = 'Replica.sysml', shared = 'Shared.sysml'
const fixtureTime = new Date('2025-01-01T00:00:00Z')
const sources = new Map([
  [reader, `package WarmReader {
    private import WarmShared::*;
    part live : Probe;
    part spare : Probe;
    dependency handoff from live to spare;
}
`],
  [replica, 'package WarmReplica { private import WarmShared::*; part standby : Probe; }\n'],
  [shared, 'package WarmShared { port def Signal; part def Probe { port alpha : Signal; } }\n'],
])
for (let i = 1; i <= 37; i++) {
  const name = `WarmFixture${String(i).padStart(2, '0')}`
  const parts = Array.from({ length: 10 }, (_, j) => `part element${j + 1};`).join(' ')
  sources.set(`${name}.sysml`, `package ${name} { ${parts} }\n`)
}
const live = 'WarmReader::live', spare = 'WarmReader::spare'
const layouts = [
  { id: 'overview', title: 'Overview', x: 70, y: 120, peerX: 450, peerY: 120,
    points: [[270, 196], [450, 196]], label: [360, 185] },
  { id: 'detail', title: 'Detail', x: 120, y: 80, peerX: 460, peerY: 240,
    points: [[320, 155], [380, 155], [380, 315], [460, 315]], label: [395, 230] },
]
const config = {
  version: 2,
  views: layouts.map(({ id, title, x, y, peerX, peerY, points, label }) => ({
    id, title, subject: 'WarmReader', owner: '.', presentation: true, width: 750, height: 480,
    nodes: [{ element: live, x, y, width: 200, height: 150 },
      { element: spare, x: peerX, y: peerY, width: 200, height: 150 }],
    edges: [{ element: 'WarmReader::handoff', from: live, to: spare, points, label }],
  })),
}
const fixtureFiles = new Map([...sources, ['.Reader.views.json', JSON.stringify(config) + '\n']])
const sha256 = content => createHash('sha256').update(content).digest('hex')
const fixtureSHA256 = sha256(JSON.stringify([...fixtureFiles].map(([name, text]) => [name, sha256(text)])))
const { values: args } = parseArgs({ options: {
  prepare: { type: 'boolean' }, base: { type: 'string' }, fixture: { type: 'string' },
  workspace: { type: 'string' }, mode: { type: 'string' }, out: { type: 'string' }, baseline: { type: 'string' },
} })

async function prepare() {
  const root = await mkdtemp(join(await realpath(tmpdir()), prefix))
  const fixture = join(root, 'fixture'), workspace = join(root, 'workspace')
  await Promise.all([mkdir(fixture, { mode: 0o700 }), mkdir(workspace, { mode: 0o700 })])
  for (const [name, content] of fixtureFiles) {
    const file = join(fixture, name)
    await writeFile(file, content, { flag: 'wx', mode: 0o600 })
    await utimes(file, fixtureTime, fixtureTime)
  }
  console.log(JSON.stringify({ fixture, workspace, project: projectName, projectId }))
}

async function eventually(check, timeout, message) {
  const deadline = performance.now() + timeout
  do {
    const result = await check()
    if (result) return result
    await delay(150)
  } while (performance.now() < deadline)
  assert.fail(message)
}

async function getJSON(base, path, signal) {
  const timeout = AbortSignal.timeout(15_000)
  const response = await fetch(new URL(path, base), {
    redirect: 'error', signal: signal ? AbortSignal.any([signal, timeout]) : timeout,
  })
  assert.ok(response.ok, `${path} returned HTTP ${response.status}`)
  return response.json()
}

async function verifyTarget() {
  assert.ok(args.base && args.fixture && args.workspace && args.out, 'Replay requires --base, --fixture, --workspace and --out')
  assert.ok(['baseline', 'candidate'].includes(args.mode), 'Choose --mode baseline or candidate')
  assert.equal(Boolean(args.baseline), args.mode === 'candidate', 'Candidate comparison needs --baseline <report>')
  const base = new URL(args.base)
  assert.equal(base.href, `http://127.0.0.1:${base.port}/`, 'Use a bare HTTP IPv4 loopback endpoint')
  assert.ok(Number(base.port) >= 1024 && !['5173', '8080', '8081', '8082'].includes(base.port), 'Use a dedicated ephemeral port')
  const fixture = await realpath(args.fixture), workspace = await realpath(args.workspace)
  const root = dirname(fixture), temporary = await realpath(tmpdir())
  assert.ok(relative(temporary, root) === basename(root) && basename(root).startsWith(prefix), 'Use a fixture prepared by this script')
  assert.equal(fixture, join(root, 'fixture'))
  assert.equal(workspace, join(root, 'workspace'))
  for (const [name, content] of fixtureFiles) {
    const path = join(fixture, name)
    assert.ok((await lstat(path)).isFile(), `${name} must be a regular fixture file`)
    assert.equal(await readFile(path, 'utf8'), content, `${name} differs from a fresh fixture`)
  }
  await assertRegistration(base, workspace, fixture)
  return { base, fixture, workspace }
}

async function assertRegistration(base, workspace, fixture) {
  const health = await getJSON(base, '/api/health')
  assert.equal(health.workspace, workspace, 'The endpoint does not serve the disposable workspace')
  const { projects } = await getJSON(base, '/api/projects')
  const registered = projects.find(item => item.id === projectId)
  assert.equal(registered?.name, projectName, 'The disposable fixture is missing from the project catalog')
  assert.equal(registered.origin.kind, 'local', 'The catalog must list the fixture as a directly configured local project')
  const state = await getJSON(base, `${projectEndpoint}/git-status`)
  assert.equal(state.currentSource, 'local', 'The fixture must be registered with -project')
  assert.equal(state.location, fixture, 'The project is not backed by the disposable fixture')
}

const filesEndpoint = `${projectEndpoint}/files`

function indexSnapshot(data) {
  const index = data.sourceIndex
  if (!index) return null
  const { state, completed, total, nativeRuns = 0, indexedFiles = 0, watchEvents = 0, watching = false } = index
  return { state, completed, total, nativeRuns, indexedFiles, watchEvents, watching, revision: data.sourceRevision }
}

const readyIndex = index => index?.state === 'ready' && index.completed === sources.size && index.total === sources.size && index.revision
const rounded = value => Math.round(value * 1000) / 1000
const now = () => performance.now()

function collectRequests(page, base, report) {
  const pending = new Map()
  page.on('request', request => {
    const url = new URL(request.url())
    if (url.origin !== base.origin) return
    const document = request.isNavigationRequest() && request.frame() === page.mainFrame()
    if (!document && !url.pathname.startsWith('/api/')) return
    const view = url.searchParams.get('view')
    const route = document ? 'document' : url.pathname + (view ? `?view=${view}` : '')
    const row = { operation: report.operation, route, method: request.method(), startMs: rounded(now() - report.started) }
    if (row.method === 'GET' && url.pathname.startsWith(filesEndpoint + '/') && url.pathname.endsWith('/views') &&
        request.headers()['if-none-match']) row.savedCatalogueCheck = true
    report.requests.push(row)
    pending.set(request, row)
  })
  page.on('response', response => {
    const row = pending.get(response.request())
    if (!row) return
    row.status = response.status()
    const headers = response.headers()
    row.serverTiming = headers['server-timing'] || undefined
    if (row.serverTiming) row.serverTimingMs = Object.fromEntries(
      Array.from(row.serverTiming.matchAll(/([\w-]+);dur=([\d.]+)/g), ([, key, ms]) => [key, Number(ms)]),
    )
    if (row.route === filesEndpoint) {
      row.fileInventory = /\bfiles;(?:dur=[\d.]+;)?desc="(observed|fresh)"/.exec(row.serverTiming ?? '')?.[1]
    }
    if (row.savedCatalogueCheck && row.status === 304) {
      row.catalogueReceiptMatched = headers.etag === response.request().headers()['if-none-match']
      // There is no body to consume. Retain the request to observe any failure event.
      row.endMs = rounded(now() - report.started)
    }
    // The workbench ignores the body for a missing optional autosave. Chromium
    // can omit requestfinished in that case, although the request is settled.
    if (row.status === 404 && row.method === 'GET' && row.route.endsWith('/view-draft')) {
      row.endMs = rounded(now() - report.started)
      pending.delete(response.request())
    }
  })
  function finish(request, failed) {
    const row = pending.get(request)
    if (!row) return
    row.endMs = rounded(now() - report.started)
    if (failed) row.error = request.failure()?.errorText ?? 'Request failed'
    pending.delete(request)
  }
  page.on('requestfinished', request => finish(request, false))
  page.on('requestfailed', request => finish(request, true))
}

function fileRequests(rows) {
  // Directory/catalog polls, disk revision HEADs and Git status are routine while idle.
  return rows.filter(row => row.method !== 'HEAD' && row.route.startsWith(filesEndpoint + '/'))
}

async function waitForSettled(report) {
  const start = now() - report.started
  const deadline = now() + 30_000
  do {
    const rows = fileRequests(report.requests.filter(row => row.operation === report.operation))
    const latest = Math.max(start, ...rows.map(row => row.endMs ?? row.startMs))
    const lastReferenceRequests = new Map(rows.filter(row => row.route.endsWith('/source-index')).map(row => [row.route, row]))
    const retryPending = [...lastReferenceRequests.values()].some(row => row.status === 429 && !row.error)
    if (!retryPending && rows.every(row => row.endMs !== undefined) && now() - report.started - latest >= 1200) return true
    await delay(150)
  } while (now() < deadline)
  if (args.mode === 'candidate') assert.fail(`${report.operation} did not settle`)
  return false
}

function requestCounts(rows) {
  const files = fileRequests(rows)
  const models = files.filter(row => !row.savedCatalogueCheck)
  const catalogues = files.filter(row => row.savedCatalogueCheck)
  const serverTimingMs = {}
  for (const row of models) {
    for (const [phase, ms] of Object.entries(row.serverTimingMs ?? {})) {
      serverTimingMs[phase] = rounded((serverTimingMs[phase] ?? 0) + ms)
    }
  }
  return {
    requests: rows.length, documents: rows.filter(row => row.route === 'document').length,
    modelRequests: models.length, scenePreviews: models.filter(row => row.route.includes('/views/preview')).length,
    savedCatalogueChecks: catalogues.length,
    savedCatalogueConfirmations: catalogues.filter(row => row.status === 304 && row.catalogueReceiptMatched && !row.error).length,
    savedCatalogueResponses: catalogues.filter(row => row.status === 200).length,
    savedCatalogueFailures: catalogues.filter(row => row.error || (row.status !== undefined && row.status >= 400)).length,
    observedFileLists: rows.filter(row => row.fileInventory === 'observed').length,
    freshFileLists: rows.filter(row => row.fileInventory === 'fresh').length,
    referenceRequests: models.filter(row => row.route.endsWith('/source-index')).length,
    validationRequests: models.filter(row => row.route.endsWith('/validate')).length,
    busy: rows.filter(row => row.status === 429).length, cancelled: rows.filter(row => row.error).length,
    serverTimingMs,
  }
}

async function measure(report, name, action, { settle = true, references } = {}) {
  report.operation = name
  const started = now()
  const referenceObservation = references?.(started)
  await action()
  const visibleMs = rounded(now() - started)
  const observed = await referenceObservation
  if (observed?.error) throw observed.error
  const settled = settle ? await waitForSettled(report) : null
  report.steps[name] = { visibleMs, referenceReadyMs: observed?.ms, settled, settledMs: settled ? rounded(now() - started) : null,
    ...requestCounts(report.requests.filter(row => row.operation === name)) }
}

async function observeReferences(page, file, title, started, previousDocument) {
  try {
    await page.waitForFunction(({ file, title, previousDocument }) => {
      if (performance.timeOrigin === previousDocument || new URL(location.href).searchParams.get('file') !== file) return false
      const editor = document.querySelector('.source-editor:not([inert]) .cm-content')
      if (!editor?.textContent.includes(`package ${title}`)) return false
      const links = new Map()
      for (const fragment of editor.querySelectorAll('.cm-source-import[data-source-import]')) {
        const key = fragment.dataset.sourceImport
        links.set(key, (links.get(key) ?? '') + fragment.textContent)
      }
      return [...links.values()].includes('WarmShared')
    }, { file, title, previousDocument }, { timeout: 30_000 })
    return { ms: rounded(now() - started) }
  } catch (error) {
    if (error.name === 'TimeoutError') return { ms: null }
    return { error }
  }
}

function readerPort(page, port) {
  return page.getByLabel('Interactive SysML diagram')
    .locator(`[data-native-id="${live}"] rect[data-diagram-port="WarmShared::Probe::${port}"]`).first()
}

async function expectLayout(page, layout, port = 'alpha') {
  await readerPort(page, port).waitFor()
  await page.waitForFunction(({ id, x, y }) => {
    const card = document.querySelector(`.react-flow__node[data-id="${id}"]`)
    if (!card) return false
    const matrix = new DOMMatrixReadOnly(getComputedStyle(card).transform)
    return matrix.e === x && matrix.f === y
  }, { id: live, x: layout.x, y: layout.y })
  await page.locator('.react-flow__edge[data-id="WarmReader::handoff"] .relationship-line').waitFor({ state: 'attached' })
}

async function verifyExplicitReload(page, base, report, picker, sourceContains) {
  report.operation = 'explicit reload with delayed file list'
  const layout = layouts[1]
  const prior = await page.evaluate(id => {
    const url = new URL(location.href)
    url.searchParams.set('view', id)
    history.replaceState(history.state, '', url)
    return history.state?.skyviewWorkbench?.projection
  }, layout.id)
  assert.equal(prior?.file, reader, 'Reload must start from the saved projection for Reader')
  assert.match(prior.revision, /^[0-9a-f]{64}$/)

  const isListURL = url => url.origin === base.origin && url.pathname === filesEndpoint
  const fileEndpoint = `${filesEndpoint}/${encodeURIComponent(reader)}`
  const listGate = Promise.withResolvers()
  const heldRequests = new Set()
  const holdList = async route => {
    const request = route.request()
    if (request.method() === 'GET') {
      heldRequests.add(request)
      await listGate.promise
    }
    await route.continue()
  }
  await page.route(isListURL, holdList)
  try {
    const [listRequest, fileRequest] = await Promise.all([
      page.waitForRequest(request => {
        const url = new URL(request.url())
        return request.method() === 'GET' && isListURL(url) && url.searchParams.get('observed') === '1'
      }),
      page.waitForRequest(request => {
        const url = new URL(request.url())
        return request.method() === 'GET' && url.origin === base.origin && url.pathname === fileEndpoint
      }),
      page.reload({ waitUntil: 'domcontentloaded' }),
    ])
    assert.equal((await fileRequest.allHeaders())['skyview-projection-revision'], prior.revision,
      'Explicit reload must reuse the confirmed projection revision')
    await Promise.all([expectLayout(page, layout), sourceContains(/package WarmReader/)])
    assert.ok(heldRequests.has(listRequest), 'The startup file list must still be held when Split renders')
    assert.equal(await picker.inputValue(), `view:${layout.id}`)

    const listing = page.waitForResponse(response => response.request() === listRequest)
    listGate.resolve()
    const response = await listing
    assert.ok(response.ok(), `The released file list failed with HTTP ${response.status()}`)
    const { files } = await response.json()
    assert.ok([reader, replica].every(name => files.some(file => file.name === name)), 'The released list must include both fixture files')
    await waitForSettled(report)
    await Promise.all([expectLayout(page, layout), sourceContains(/package WarmReader/)])
    assert.equal(await picker.inputValue(), `view:${layout.id}`)
    const currentURL = new URL(page.url())
    assert.equal(currentURL.searchParams.get('file'), reader)
    assert.equal(currentURL.searchParams.get('view'), layout.id)
    report.explicitReload = { file: reader, view: layout.id, renderedBeforeList: true, projectionReused: true, listedFiles: files.length }
  } finally {
    listGate.resolve()
    await page.unroute(isListURL, holdList)
  }
}

async function replaceSource(fixture, name, old, updated) {
  const file = join(fixture, name), stat = await lstat(file)
  assert.ok(stat.isFile(), `${name} is no longer a regular fixture file`)
  assert.equal(await readFile(file, 'utf8'), old, `${name} was changed outside this replay`)
  await writeFile(file, updated, 'utf8')
  return { file, stat }
}

async function replay(page, target, report) {
  const { base, fixture, workspace } = target
  collectRequests(page, base, report)
  const readIndex = async signal => indexSnapshot(await getJSON(base, filesEndpoint, signal))
  const started = now()
  report.indexInitial = await readIndex()
  const address = new URL(base)
  address.search = new URLSearchParams({ project: projectId, file: reader, view: layouts[0].id })
  const picker = page.getByLabel('Diagram view', { exact: true })
  const editor = page.locator('.source-editor:not([inert]) .cm-content')
  const sourceContains = text => editor.getByText(text).first().waitFor()
  await page.addInitScript(() => localStorage.setItem('skyview-wait-for-reference-index', 'false'))
  const stopBackground = new AbortController()
  const background = readyIndex(report.indexInitial)
    ? Promise.resolve({ index: report.indexInitial, ms: 0 })
    : eventually(async () => {
      const snapshot = await readIndex(stopBackground.signal)
      return readyIndex(snapshot) && { index: snapshot, ms: rounded(now() - started) }
    }, 180_000, 'The pinned project index did not reach ready').catch(error => ({ error }))
  try {
    await measure(report, 'initial open', async () => {
      await page.goto(address.href, { waitUntil: 'domcontentloaded' })
      await expectLayout(page, layouts[0])
    }, { settle: false })
    await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
    const result = await background
    if (result.error) throw result.error
    report.backgroundReadyAfterStartMs = result.ms
    report.indexBefore = result.index
  } finally {
    stopBackground.abort()
  }
  report.operation = 'enter Split after index is ready'
  const splitReferences = observeReferences(page, reader, 'WarmReader', now())
  await page.getByRole('button', { name: 'Split', exact: true }).click()
  await sourceContains(/package WarmReader/)
  const split = await splitReferences
  if (split.error) throw split.error
  report.initialSplitReferenceReadyMs = split.ms
  await waitForSettled(report)

  const beforeReload = await page.evaluate(() => performance.timeOrigin)
  await measure(report, 'warm reload', async () => {
    await page.reload({ waitUntil: 'domcontentloaded' })
    await Promise.all([expectLayout(page, layouts[0]), sourceContains(/package WarmReader/)])
  }, { references: start => observeReferences(page, reader, 'WarmReader', start, beforeReload) })
  const doc = await page.evaluate(() => performance.timeOrigin)
  const choose = layout => picker.selectOption(`view:${layout.id}`)
  for (const layout of [layouts[1], layouts[0]]) {
    await measure(report, `saved view ${layout.id}`, async () => {
      await choose(layout)
      await expectLayout(page, layout)
    })
  }
  for (const [name, title] of [[replica, 'WarmReplica'], [reader, 'WarmReader']]) {
    await measure(report, `open ${name}`, async () => {
      await page.locator(`button.project-model-file[title="${name}"]`).click()
      await sourceContains(new RegExp(`package ${title}`))
      await page.getByLabel('Interactive SysML diagram').locator(`[data-native-id^="${title}"]`).first().waitFor()
      await page.waitForURL(url => url.searchParams.get('file') === name)
    }, { references: start => observeReferences(page, name, title, start) })
  }
  await measure(report, 'return to saved view', async () => {
    await choose(layouts[0])
    await expectLayout(page, layouts[0])
  })
  assert.equal(await page.evaluate(() => performance.timeOrigin), doc, 'model and view switches must stay in the document')
  await measure(report, 'idle across directory polls', async () => {
    await delay(21_000)
    if (args.mode === 'candidate') {
      const observedChecks = report.requests.filter(row => row.operation === report.operation && row.savedCatalogueCheck)
      await eventually(() => observedChecks.every(row => row.endMs !== undefined), 3000, 'idle saved-catalogue checks did not settle')
    }
  }, { settle: false })
  report.indexAfterUnchangedNavigation = await readIndex()
  report.unchangedDelta = {
    nativeRuns: report.indexAfterUnchangedNavigation.nativeRuns - report.indexBefore.nativeRuns,
    indexedFiles: report.indexAfterUnchangedNavigation.indexedFiles - report.indexBefore.indexedFiles,
  }
  if (args.mode === 'candidate') {
    assert.deepEqual(report.unchangedDelta, { nativeRuns: 0, indexedFiles: 0 }, 'unchanged navigation reindexed the project')
    assert.ok(Number.isFinite(report.steps['warm reload'].referenceReadyMs), 'warm reload must supply resolved references')
    assert.ok(Number.isFinite(report.steps[`open ${reader}`].referenceReadyMs), 'returning to the file must preserve resolved references')
    assert.equal(report.steps[`open ${reader}`].referenceRequests, 0, 'returning to an unchanged file must reuse its verified index')
    assert.equal(report.requests.filter(row => row.operation !== 'initial open' && row.route.endsWith('/validate')).length, 0,
      'unchanged navigation sent an independent validation request for saved source')
    const idle = report.steps['idle across directory polls']
    assert.equal(idle.modelRequests, 0, 'model, scene or index requests continued without edits')
    assert.ok(idle.savedCatalogueChecks >= 1 && idle.savedCatalogueChecks <= 3,
      'expected one to three bounded saved-catalogue checks across 21 seconds')
    assert.equal(idle.savedCatalogueResponses, 0, 'idle checks downloaded the unchanged saved catalogue')
    assert.equal(idle.savedCatalogueFailures, 0, 'idle saved-catalogue checks failed or were cancelled')
    assert.equal(idle.savedCatalogueConfirmations, idle.savedCatalogueChecks,
      'idle checks must confirm the known saved catalogue with HTTP 304')
    await verifyExplicitReload(page, base, report, picker, sourceContains)
    report.operation = 'restore saved view after delayed reload'
    await choose(layouts[0])
    await expectLayout(page, layouts[0])
    await waitForSettled(report)
  }

  await assertRegistration(base, workspace, fixture)
  report.operation = 'external sibling edit'
  const old = sources.get(shared), changed = old.replace('port alpha', 'port omega')
  assert.equal(Buffer.byteLength(changed), Buffer.byteLength(old))
  const beforeSibling = report.indexAfterUnchangedNavigation
  assert.ok(readyIndex(beforeSibling), 'The settled project must have a reusable reference index before the sibling edit')
  report.siblingEdit = { observedFromDiskEdit: true }
  const editAt = now()
  // Observe the canvas while the watcher and native index run. Keep the
  // existing combined 120-second index and 22-second display observation window.
  const visibility = readerPort(page, 'omega').waitFor({ timeout: 142_000 }).then(
    () => ({ ms: rounded(now() - editAt) }),
    error => error.name === 'TimeoutError' ? { ms: null } : { error },
  )
  const edited = await replaceSource(fixture, shared, old, changed)
  await utimes(edited.file, edited.stat.atime, edited.stat.mtime)
  assert.equal((await lstat(edited.file)).mtimeMs, edited.stat.mtimeMs)
  const updated = await eventually(async () => {
    const snapshot = await readIndex()
    return readyIndex(snapshot) && snapshot.revision !== beforeSibling.revision && snapshot
  }, 120_000, 'Background indexing did not observe the external sibling edit')
  report.indexAfterSiblingEdit = updated
  report.siblingIndexReadyMs = rounded(now() - editAt)
  report.siblingDelta = {
    nativeRuns: updated.nativeRuns - beforeSibling.nativeRuns,
    indexedFiles: updated.indexedFiles - beforeSibling.indexedFiles,
  }
  assert.ok(updated.watching && updated.watchEvents > beforeSibling.watchEvents, 'the filesystem watcher did not see the change')
  assert.equal(await readFile(join(fixture, reader), 'utf8'), sources.get(reader), 'the sibling edit changed the active source')
  const observed = await Promise.race([visibility, delay(22_000, { ms: null }, { ref: false })])
  if (observed?.error) throw observed.error
  report.siblingEdit.automatic = observed.ms !== null
  report.siblingEdit.visibleMs = observed.ms
  if (report.siblingEdit.automatic) await waitForSettled(report)
  report.siblingEdit.sceneRefreshes = report.requests.filter(row => row.operation === report.operation && row.status === 200 &&
    row.route.includes('/views/preview')).length
  if (args.mode === 'candidate') {
    assert.ok(report.siblingDelta.nativeRuns > 0 && report.siblingDelta.indexedFiles > 0 &&
      report.siblingDelta.indexedFiles < sources.size, 'the sibling edit must index a subset of the prepared 40-file project')
    assert.ok(report.siblingEdit.automatic, 'the saved view did not refresh after the sibling edit')
    assert.equal(report.siblingEdit.sceneRefreshes, 1, 'the sibling edit must refresh the visible saved scene once')
  }
  await measure(report, 'show edited sibling on a different saved view', async () => {
    await choose(layouts[1])
    await expectLayout(page, layouts[1], 'omega')
  })

  await assertRegistration(base, workspace, fixture)
  report.operation = 'dirty source and external change'
  const source = sources.get(reader)
  await page.getByRole('button', { name: 'Code', exact: true }).click()
  await sourceContains(/package WarmReader/)
  await editor.press('Control+a')
  await page.keyboard.insertText(source.replace('part spare', 'part draftMarker;\n    part spare'))
  await sourceContains(/draftMarker/)
  const onDisk = source.replace('part spare', 'part diskMarker;\n    part spare')
  await replaceSource(fixture, reader, source, onDisk)
  const banner = page.locator('.source-disk-notice')
  await banner.getByText('File changed on disk', { exact: true }).waitFor({ timeout: 40_000 })
  assert.equal(await banner.getByRole('button', { name: 'Reload file', exact: true }).isEnabled(), false)
  assert.match(await editor.textContent(), /draftMarker/)
  assert.doesNotMatch(await editor.textContent(), /diskMarker/)
  const save = page.getByRole('button', { name: 'Save', exact: true })
  const [rejected] = await Promise.all([
    page.waitForResponse(item => item.request().method() === 'PUT' && new URL(item.url()).pathname === `${filesEndpoint}/${reader}`),
    save.click(),
  ])
  assert.equal(rejected.status(), 409, 'an external edit must reject a stale save')
  assert.match(await editor.textContent(), /draftMarker/)
  assert.equal(await readFile(join(fixture, reader), 'utf8'), onDisk, 'the stale save overwrote the external edit')
  await page.getByRole('button', { name: 'Revert', exact: true }).click()
  await banner.getByRole('button', { name: 'Reload file', exact: true }).click()
  await sourceContains(/diskMarker/)
  await banner.waitFor({ state: 'hidden' })
  report.dirtySource = { rejectedSaveStatus: rejected.status(), draftRetained: true, explicitReload: true }
}

async function run() {
  const target = await verifyTarget()
  const about = await getJSON(target.base, '/api/about')
  const build = Object.fromEntries(['version', 'tag', 'revision', 'sourceState', 'official', 'goVersion', 'executableSHA256']
    .map(key => [key, about.build[key]]))
  if (args.mode === 'baseline') {
    assert.equal(build.version?.replace(/^v/, ''), '0.15.0', 'The baseline must use v0.15.0')
    assert.equal(build.official, true, 'The baseline must be the official release')
  }
  const identity = await getJSON(target.base, `${projectEndpoint}/standards`)
  assert.equal(identity.state, 'verified', 'The replay requires the verified pinned native checker')
  const standards = Object.fromEntries(['bundle', 'lockSHA256', 'adapterSHA256', 'runtimeSHA256'].map(key => [key, identity[key]]))
  const environment = { arch: process.arch, platform: process.platform, node: process.version, availableParallelism: availableParallelism() }
  const baseline = args.baseline && JSON.parse(await readFile(args.baseline, 'utf8'))
  if (baseline) {
    assert.equal(baseline.schema, 1)
    assert.equal(baseline.mode, 'baseline')
    assert.equal(baseline.passed, true)
    assert.equal(baseline.fixtureSHA256, fixtureSHA256)
    assert.deepEqual(baseline.standards, standards)
    for (const key of Object.keys(environment)) assert.equal(baseline.environment[key], environment[key], `Mismatched ${key}`)
  }
  const out = resolve(args.out)
  await writeFile(out, '', { flag: 'wx', mode: 0o600 })
  const report = { schema: 1, mode: args.mode, fixtureSHA256, files: sources.size, environment, build, standards,
    steps: {}, requests: [], browserErrors: [], started: now() }
  let browser
  try {
    browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] })
    environment.chromium = browser.version()
    if (baseline) assert.equal(baseline.environment.chromium, environment.chromium, 'Mismatched Chromium build')
    const page = await browser.newPage({ viewport: { width: 1600, height: 900 }, locale: 'en-US', reducedMotion: 'reduce' })
    page.on('pageerror', error => report.browserErrors.push(error.message))
    await replay(page, target, report)
    assert.deepEqual(report.browserErrors, [])
    if (baseline) report.comparison = {
      baselineBuild: baseline.build,
      steps: Object.fromEntries(Object.entries(report.steps).map(([name, result]) => {
        const previous = baseline.steps[name]
        assert.ok(previous, `Baseline is missing ${name}`)
        const commonTimings = Object.entries(result.serverTimingMs).filter(([key]) => key in previous.serverTimingMs)
        return [name, {
          visibleDeltaMs: rounded(result.visibleMs - previous.visibleMs),
          referenceReadyDeltaMs: Number.isFinite(result.referenceReadyMs) && Number.isFinite(previous.referenceReadyMs)
            ? rounded(result.referenceReadyMs - previous.referenceReadyMs) : null,
          modelRequestDelta: result.modelRequests - previous.modelRequests,
          scenePreviewDelta: result.scenePreviews - previous.scenePreviews,
          serverTimingDeltaMs: Object.fromEntries(commonTimings.map(([key, ms]) => [key, rounded(ms - previous.serverTimingMs[key])])),
        }]
      })),
      baselineSiblingEdit: baseline.siblingEdit,
      baselineSiblingDelta: baseline.siblingDelta ?? (baseline.indexAfterSiblingEdit && baseline.indexAfterUnchangedNavigation && {
        nativeRuns: baseline.indexAfterSiblingEdit.nativeRuns - baseline.indexAfterUnchangedNavigation.nativeRuns,
        indexedFiles: baseline.indexAfterSiblingEdit.indexedFiles - baseline.indexAfterUnchangedNavigation.indexedFiles,
      }),
      siblingVisibleDeltaMs: baseline.siblingEdit?.observedFromDiskEdit === true &&
        Number.isFinite(baseline.siblingEdit.visibleMs) && Number.isFinite(report.siblingEdit.visibleMs)
        ? rounded(report.siblingEdit.visibleMs - baseline.siblingEdit.visibleMs) : null,
      baselineUnchangedDelta: baseline.unchangedDelta,
    }
    report.passed = true
  } catch (error) {
    report.passed = false
    report.failedOperation = report.operation ?? 'setup'
    report.error = error.message
    throw error
  } finally {
    try { await browser?.close() } finally {
      delete report.started
      delete report.operation
      await writeFile(out, JSON.stringify(report, null, 2) + '\n')
    }
  }
}

if (args.prepare) await prepare()
else await run()

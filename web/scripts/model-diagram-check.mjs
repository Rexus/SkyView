import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyFirstModelDiagram(page, base) {
  const project = await page.request.post(new URL('/api/projects', base).href, {
    data: { name: 'Model diagram navigation fixture' },
  })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const files = new URL(`/api/projects/${id}/files`, base).href
  const sources = {
    'FixtureTypes.sysml': 'package FixtureTypes { use case def Operation; }',
    'Operations.sysml': `package Operations {
      use case retrieve : FixtureTypes::Operation;
      use case confirm : FixtureTypes::Operation;
      dependency sequence from retrieve to confirm;
    }`,
    'Overview.sysml': 'package Overview { package Subsystem { part worker; } } package Other { part client; }',
    'Standalone.sysml': 'part standalone;',
  }
  for (const [name, content] of Object.entries(sources)) {
    const response = await page.request.post(files, { data: { name, content } })
    assert.equal(response.status(), 201, await response.text())
  }

  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: 'Standalone.sysml' })
  const inventory = `${files}?observed=1`
  const heldInventory = Promise.withResolvers()
  const releaseInventory = Promise.withResolvers()
  const holdInventory = async route => {
    heldInventory.resolve()
    const response = await route.fetch()
    await releaseInventory.promise
    await route.fulfill({ response })
  }
  await page.route(inventory, holdInventory)
  await page.addInitScript(() => localStorage.setItem('skyview-wait-for-reference-index', 'true'))
  const model = name => page.locator('.project-model').filter({ has: page.getByRole('button', { name, exact: true }) })
  const view = page.getByLabel('Diagram view', { exact: true })
  const scope = page.getByLabel('Model scope')
  const projection = page.getByLabel('Diagram projection')
  const diagram = page.getByLabel('Interactive SysML diagram')
  const frame = diagram.locator('.diagram-scope-frame span')
  const cards = diagram.locator('.react-flow__node')
  const assertDiagram = async (id, title, mode, elements) => {
    await frame.getByText(title, { exact: true }).waitFor()
    for (const element of elements) await diagram.locator(`.react-flow__node[data-id="${element}"]`).waitFor()
    assert.equal(await scope.inputValue(), id)
    assert.equal(await projection.inputValue(), mode)
    assert.deepEqual(await cards.evaluateAll(nodes => nodes.map(node => node.dataset.id).sort()), elements.toSorted())
  }
  const openFile = name => model(name).getByRole('button', { name, exact: true }).click()
  const useCases = ['Operations::retrieve', 'Operations::confirm']
  const operations = model('Operations.sysml')
  const automatic = operations.getByRole('button', { name: 'Model diagram', exact: true })
  const standaloneParts = model('Standalone.sysml').getByText('Parts', { exact: true })
  const fullSourceReads = []
  const trackInactiveReads = request => {
    if (request.method() === 'GET' && request.url() === `${files}/Standalone.sysml`) {
      fullSourceReads.push({ projection: request.headers()['skyview-projection-revision'], cached: !!request.headers()['if-none-match'] })
    }
  }
  try {
    await page.goto(address.href)
    await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
    await heldInventory.promise
    await assertDiagram('root', 'Entire model', 'containment', ['standalone'])
    await standaloneParts.waitFor()
    page.on('request', trackInactiveReads)
    await operations.getByRole('button', { name: 'Expand Operations.sysml', exact: true }).click()
    await automatic.click()
    await operations.locator('button[data-active="true"][title="Operations.sysml"]').waitFor()
    await assertDiagram('Operations', 'Operations', 'interconnection', useCases)
    const summaryCheck = page.waitForResponse(response => response.url() === `${files}/Standalone.sysml` &&
      ['GET', 'HEAD'].includes(response.request().method()))
    releaseInventory.resolve()
    const checked = await summaryCheck
    assert.equal(checked.request().method(), 'HEAD', 'late inventory should confirm the inactive file without rebuilding its projection')
    assert.equal(checked.status(), 200)
    await standaloneParts.waitFor()
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    assert.deepEqual(fullSourceReads, [], 'leaving an opened model should reuse its compact tree summary')
  } finally {
    releaseInventory.resolve()
    page.off('request', trackInactiveReads)
    await page.unroute(inventory, holdInventory)
  }

  assert.equal(await scope.inputValue(), 'Operations', 'first-open diagram should use the file’s sole package scope')
  assert.equal(await projection.inputValue(), 'interconnection')
  assert.equal(await view.inputValue(), 'model')
  assert.equal(await automatic.getAttribute('aria-current'), 'page')
  await assertDiagram('Operations', 'Operations', 'interconnection', useCases)
  await operations.getByRole('button', { name: 'Operations', exact: true }).click()
  await assertDiagram('Operations', 'Operations', 'interconnection', useCases)
  assert.equal(await view.inputValue(), 'model')
  assert.equal(await automatic.getAttribute('aria-current'), 'page')

  const indexURL = `${files}/Operations.sysml/source-index`
  const releaseIndex = Promise.withResolvers()
  await page.route(indexURL, async route => {
    await releaseIndex.promise
    await route.continue()
  }, { times: 1 })
  const indexing = page.waitForRequest(indexURL)
  try {
    await page.getByRole('button', { name: 'Split', exact: true }).click()
    await indexing
    await page.locator('.source-index-notice').waitFor()
    await openFile('FixtureTypes.sysml')
    await assertDiagram('FixtureTypes', 'FixtureTypes', 'interconnection', ['FixtureTypes::Operation'])
    await page.getByRole('button', { name: 'Diagram', exact: true }).click()
  } finally {
    releaseIndex.resolve()
  }
  await page.waitForFunction(async ({ files, count }) => {
    const { sourceIndex } = await (await fetch(files)).json()
    return sourceIndex?.state === 'ready' && sourceIndex.completed === count
  }, { files, count: Object.keys(sources).length }, { polling: 500, timeout: 45_000 })

  await openFile('Overview.sysml')
  await assertDiagram('root', 'Entire model', 'containment', ['Overview', 'Other'])
  const overview = model('Overview.sysml')
  await overview.getByRole('button', { name: 'Expand Overview', exact: true }).click()
  await overview.getByRole('button', { name: 'Subsystem', exact: true }).click()
  await assertDiagram('Overview::Subsystem', 'Subsystem', 'interconnection', ['Overview::Subsystem::worker'])
  await overview.getByRole('button', { name: 'Overview', exact: true }).click()
  await assertDiagram('Overview', 'Overview', 'interconnection', ['Overview::Subsystem'])

  await openFile('Operations.sysml')
  await assertDiagram('Operations', 'Operations', 'interconnection', useCases)
  await projection.selectOption('containment')
  await assertDiagram('Operations', 'Operations', 'containment', ['Operations', ...useCases])
  await openFile('Overview.sysml')
  await openFile('Operations.sysml')
  await assertDiagram('Operations', 'Operations', 'containment', ['Operations', ...useCases])
  await scope.selectOption('root')
  const entireFile = ['Operations', ...useCases]
  const assertLine = async id => {
    const path = diagram.locator(`.react-flow__edge[data-id="${id}"] .relationship-line`)
    await path.waitFor({ state: 'attached' })
    assert.match(await path.getAttribute('d'), /^M.+L/, `${id} has a projected route`)
  }
  await assertDiagram('root', 'Entire model', 'containment', entireFile)
  for (const id of useCases) await assertLine(`contain-${id}`)
  await page.reload()
  await assertDiagram('root', 'Entire model', 'containment', entireFile)
  await projection.selectOption('interconnection')
  await assertDiagram('root', 'Entire model', 'interconnection', entireFile)
  await assertLine('Operations::sequence')
  await projection.selectOption('containment')

  const navigationState = () => page.evaluate(project => {
    const select = label => document.querySelector(`select[aria-label="${label}"]`)?.value
    const canvas = document.querySelector('[aria-label="Interactive SysML diagram"]')
    return {
      route: location.search,
      activeFile: document.querySelector('.project-model-file[data-active="true"]')?.title,
      openingFile: document.querySelector('.model-open-notice')?.title,
      inert: document.querySelector('.workbench-surface')?.inert,
      scope: select('Model scope'),
      projection: select('Diagram projection'),
      view: select('Diagram view'),
      tabs: history.state?.skyviewWorkbench?.tabs,
      rememberedScopes: Object.fromEntries(Object.keys(localStorage)
        .filter(key => key.startsWith('skyview-model-scope:') && key.includes(project))
        .map(key => [key, localStorage.getItem(key)])),
      frames: [...(canvas?.querySelectorAll('.diagram-scope-frame span') ?? [])].map(frame => {
        const { x, y, width, height } = frame.getBoundingClientRect()
        return { title: frame.textContent, x, y, width, height }
      }),
      cards: [...(canvas?.querySelectorAll('.react-flow__node') ?? [])].map(node => node.dataset.id),
    }
  }, id).catch(error => ({ captureError: error.message }))

  // A file read already in flight must not replace a later selection.
  const beforeRush = await navigationState()
  const requested = Promise.withResolvers()
  const release = Promise.withResolvers()
  await page.route(`${files}/Standalone.sysml`, async route => {
    const response = await route.fetch()
    requested.resolve()
    await release.promise
    await route.fulfill({ response })
  }, { times: 1 })
  await openFile('Standalone.sysml')
  await requested.promise
  let lateFile, failedWhileHeld, whileHeld
  try {
    await openFile('Overview.sysml')
    await assertDiagram('Overview', 'Overview', 'interconnection', ['Overview::Subsystem'])
  } catch (error) {
    failedWhileHeld = error
  } finally {
    whileHeld = await navigationState()
    lateFile = page.waitForResponse(response => response.url() === `${files}/Standalone.sysml`)
    release.resolve()
  }
  let releaseStatus, releaseFailure
  try {
    releaseStatus = (await lateFile).status()
    if (!failedWhileHeld) await assertDiagram('Overview', 'Overview', 'interconnection', ['Overview::Subsystem'])
  } catch (error) {
    releaseFailure = error
  }
  if (failedWhileHeld || releaseFailure) {
    const afterRelease = await navigationState()
    const phase = failedWhileHeld ? 'before' : 'after'
    throw new Error(`Latest model diagram was incorrect ${phase} releasing an earlier file response. ` +
      JSON.stringify({ beforeRush, whileHeld, afterRelease, releaseStatus }), { cause: failedWhileHeld ?? releaseFailure })
  }

  // An inactive expanded model is refreshed when its inventory stamp changes.
  await operations.getByRole('button', { name: 'Operations', exact: true }).waitFor()
  const operationsURL = `${files}/Operations.sysml`
  const before = await (await page.request.get(operationsURL)).json()
  const update = await page.request.put(operationsURL, {
    data: { content: sources['Operations.sysml'].replace('package Operations', 'package UpdatedOperations') },
    headers: { 'If-Match': before.revision },
  })
  assert.ok(update.ok(), await update.text())
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  await operations.getByRole('button', { name: 'UpdatedOperations', exact: true }).waitFor()
  const changed = await update.json()
  const reset = await page.request.put(operationsURL, {
    data: { content: sources['Operations.sysml'] }, headers: { 'If-Match': changed.revision },
  })
  assert.ok(reset.ok(), await reset.text())
  for (const [name, content] of Object.entries(sources)) {
    const response = await page.request.get(`${files}/${name}`)
    assert.equal((await response.json()).content, content, `${name} keeps its native source`)
  }
}

export async function verifyModelDiagramRelationships(page, base) {
  const project = await page.request.post(new URL('/api/projects', base).href, {
    data: { name: 'Model diagram cross-file relationships' },
  })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const files = new URL(`/api/projects/${id}/files`, base).href
  const model = `${files}/Assembly.sysml`
  const sources = {
    'Needs.sysml': `package Needs {
    requirement stabilize;
    requirement report;
    requirement unrelated;
}`,
    'Placement.sysml': 'package Placement { part rack; part unusedRack; }',
    'Assembly.sysml': `package Assembly {
    part def Rig;
    part rig : Rig;
    part runtime;
    satisfy Needs::stabilize by rig;
    verification benchCheck {
        subject unit : Rig;
        objective {
            verify Needs::report;
        }
    }
    allocation deploy allocate runtime to Placement::rack;
}`,
  }
  for (const [name, content] of Object.entries(sources)) {
    const response = await page.request.post(files, { data: { name, content } })
    assert.equal(response.status(), 201, await response.text())
  }

  const native = await page.request.get(model)
  assert.ok(native.ok(), await native.text())
  const file = await native.json()
  const pairs = [
    { kind: 'satisfy', from: 'Assembly::rig', to: 'Needs::stabilize', statement: 'satisfy Needs::stabilize by rig;' },
    { kind: 'verify', from: 'Assembly::benchCheck', to: 'Needs::report', statement: 'verify Needs::report;' },
    { kind: 'allocation', from: 'Assembly::runtime', to: 'Placement::rack', statement: 'allocation deploy allocate runtime to Placement::rack;' },
  ]
  const relationships = pairs.map(pair => {
    const declarations = file.model.elements.filter(element => element.kind === pair.kind && !element.implicit)
    assert.equal(declarations.length, 1, pair.kind)
    const relation = declarations[0]
    assert.deepEqual([relation.sourceId, relation.targetId], [pair.from, pair.to], pair.kind)
    return { ...pair, id: relation.id }
  })

  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: 'Assembly.sysml' })
  await page.goto(address.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  const diagram = page.getByLabel('Interactive SysML diagram')
  const card = key => diagram.locator(`.react-flow__node[data-id="${key}"]`)
  const edge = key => diagram.locator(`.react-flow__edge[data-id="${key}"]`)
  const view = page.getByLabel('Diagram view', { exact: true })

  const showSource = async (item, filename, content) => {
    await item.press('Shift+F10')
    await page.getByRole('menuitem', { name: 'Show in Code', exact: true }).click()
    await page.locator(`.project-model button[data-active="true"][title="${filename}"]`).waitFor()
    await page.locator('.cm-activeLine.cm-line').filter({ hasText: content }).waitFor()
  }
  const openAssemblyDiagram = async () => {
    await page.locator('.project-model').getByRole('button', { name: 'Assembly.sysml', exact: true }).click()
    await page.getByRole('button', { name: 'Diagram', exact: true }).click()
    await edge(relationships[0].id).waitFor({ state: 'attached' })
  }

  await diagram.locator('.diagram-scope-frame span').getByText('Assembly', { exact: true }).waitFor()
  assert.equal(await view.inputValue(), 'model')
  assert.equal(await page.getByLabel('Diagram projection').inputValue(), 'interconnection')
  for (const { id, kind, from, to } of relationships) {
    await card(from).locator('.node-glyph svg').waitFor()
    await card(to).locator('.node-glyph svg').getByText(to.split('::').at(-1), { exact: true }).waitFor()
    const connector = edge(id)
    const path = connector.locator(`g.diagram-relationship[data-kind="${kind}"] path.relationship-line`)
    await path.waitFor({ state: 'attached' })
    assert.equal(await connector.getAttribute('aria-label'), `Edge from ${from} to ${to}`)
    const [drawing, stroke, arrow] = await path.evaluate(path => {
      const style = getComputedStyle(path)
      return [path.getAttribute('d'), style.stroke, style.markerEnd]
    })
    assert.match(drawing, /^M.* L/)
    assert.notEqual(stroke, 'none')
    assert.match(arrow, /^url\(.+-dependency["']?\)$/)
  }
  for (const unrelated of ['Needs::unrelated', 'Placement::unusedRack']) assert.equal(await card(unrelated).count(), 0)

  await showSource(card('Needs::stabilize'), 'Needs.sysml', 'requirement stabilize;')
  await openAssemblyDiagram()
  await showSource(card('Needs::report'), 'Needs.sysml', 'requirement report;')
  for (const relation of relationships) {
    await openAssemblyDiagram()
    await showSource(edge(relation.id), 'Assembly.sysml', relation.statement)
  }

  const saved = { id: 'release-links', title: 'Release links', owner: '.', subject: 'Assembly',
    width: 900, height: 560, presentation: true, nodes: [], edges: [] }
  for (const [index, relation] of relationships.entries()) {
    const y = 55 + index * 155
    saved.nodes.push({ element: relation.from, x: 100, y, width: 220, height: 105 },
      { element: relation.to, x: 550, y, width: 220, height: 105 })
    saved.edges.push({ element: relation.id, from: relation.from, to: relation.to,
      points: [[320, y + 50], [550, y + 50]], label: [435, y + 44] })
  }
  const published = await page.request.put(`${model}/views`, {
    data: { version: 2, views: [saved] }, headers: { 'If-Match': file.revision },
  })
  assert.ok(published.ok(), await published.text())
  await page.reload()
  await page.getByRole('button', { name: 'Diagram', exact: true }).click()
  await view.selectOption({ label: saved.title })
  await page.getByLabel('Diagram actions', { exact: true }).click()
  const [download] = await Promise.all([
    page.waitForEvent('download'),
    page.getByRole('button', { name: 'Download SVG', exact: true }).click(),
  ])
  assert.equal(download.suggestedFilename(), `${saved.id}.svg`)
  const exported = await readFile(await download.path(), 'utf8')
  const exportedEdges = await page.evaluate(svg => {
    const drawing = new DOMParser().parseFromString(svg, 'image/svg+xml')
    return [...drawing.querySelectorAll('g.diagram-relationship[data-relation]')].map(edge => [
      edge.getAttribute('data-relation'), edge.getAttribute('data-kind'),
      edge.getAttribute('data-from'), edge.getAttribute('data-to'),
    ])
  }, exported)
  assert.deepEqual(exportedEdges, relationships.map(({ id, kind, from, to }) => [id, kind, from, to]))
  await page.getByRole('button', { name: 'Split', exact: true }).click()
  await showSource(card('Needs::stabilize'), 'Needs.sysml', 'requirement stabilize;')
  assert.equal(await page.getByRole('button', { name: 'Split', exact: true }).getAttribute('aria-pressed'), 'true')
  const originTab = page.getByRole('group', { name: 'Open model tabs', exact: true })
    .getByRole('button', { name: saved.title, exact: true })
  await originTab.click()
  await card('Needs::stabilize').waitFor()
  assert.equal(await view.inputValue(), `view:${saved.id}`, 'returning from foreign source reopens the same saved diagram')
  await assertAuthoringNativeValidation(page, model, Object.keys(sources))
  for (const [name, content] of Object.entries(sources)) {
    assert.equal(await (await page.request.get(`${files}/${name}/download`)).text(), content)
  }
}

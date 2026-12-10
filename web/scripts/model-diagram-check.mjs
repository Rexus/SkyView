import assert from 'node:assert/strict'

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
  await page.addInitScript(() => localStorage.setItem('skyview-wait-for-reference-index', 'true'))
  await page.goto(address.href)
  await page.getByRole('button', { name: 'Skip', exact: true }).click()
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
  await assertDiagram('root', 'Entire model', 'containment', ['standalone'])
  let inactiveSourceReads = 0
  const trackInactiveReads = request => {
    if (request.method() === 'GET' && request.url() === `${files}/Standalone.sysml`) inactiveSourceReads++
  }
  page.on('request', trackInactiveReads)
  try {
    await operations.getByRole('button', { name: 'Expand Operations.sysml', exact: true }).click()
    await automatic.click()
    await operations.locator('button[data-active="true"][title="Operations.sysml"]').waitFor()
    await assertDiagram('Operations', 'Operations', 'interconnection', useCases)
    await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
    assert.equal(inactiveSourceReads, 0, 'leaving an opened model should reuse its compact tree summary')
  } finally {
    page.off('request', trackInactiveReads)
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
  await assertDiagram('root', 'Entire model', 'containment', ['Operations'])
  await page.reload()
  await assertDiagram('root', 'Entire model', 'containment', ['Operations'])

  // A file read already in flight must not replace a later selection.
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
  const lateFile = page.waitForResponse(response => response.url() === `${files}/Standalone.sysml`)
  try {
    await openFile('Overview.sysml')
    await assertDiagram('Overview', 'Overview', 'interconnection', ['Overview::Subsystem'])
  } finally {
    release.resolve()
  }
  await lateFile
  await assertDiagram('Overview', 'Overview', 'interconnection', ['Overview::Subsystem'])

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

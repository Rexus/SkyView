import assert from 'node:assert/strict'

const sourceFile = 'IndexConsumer.sysml'
const typesFile = 'IndexTypes.sysml'
const packageName = 'IndexFixtureTypes'
const source = `package IndexConsumer {
    private import ${packageName}::*;
    part probe : IndexedPeer;
}
`
const types = `package ${packageName} { part def IndexedPeer; }`
const importOffset = source.indexOf(packageName)
const emptyIndex = { symbols: [], sites: [], scopes: [], truncated: false }
const index = {
  ...emptyIndex,
  symbols: [{ id: 1, name: packageName, kind: 'Package', location: { file: typesFile, line: 1, column: 9, library: false } }],
  sites: [{ file: sourceFile, from: importOffset, to: importOffset + packageName.length, line: 2, column: 20,
    symbol: 1, isImport: true, declaration: false }],
}

export async function verifySourceIndexRetry(page, base, view) {
  const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: `Reference index ${view} fixture` } })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const projectURL = new URL(`/api/projects/${id}`, base).href
  const files = `${projectURL}/files`
  const filesURL = new URL(files)
  const isListingURL = url => url.origin === filesURL.origin && url.pathname === filesURL.pathname &&
    (url.search === '' || url.search === '?observed=1')
  for (const [name, content] of [[sourceFile, source], [typesFile, types]]) {
    const response = await page.request.post(files, { data: { name, content } })
    assert.equal(response.status(), 201, await response.text())
  }

  const indexURL = `${files}/${sourceFile}/source-index`
  const retryURL = `${projectURL}/source-index/retry`
  const ready = { state: 'ready', completed: 2, total: 2 }
  const shouldWait = view === 'Split'
  let progress = shouldWait ? { state: 'queued', phase: 'queue', completed: 0, total: 2 } : ready
  let retries = 0
  const releaseFailure = Promise.withResolvers()
  const releaseSuccess = Promise.withResolvers()
  await page.route(isListingURL, async route => {
    if (route.request().method() !== 'GET') return route.fallback()
    const response = await route.fetch()
    const projectFiles = await response.json()
    // Both attempts index the same saved source revision.
    await route.fulfill({ response, json: { ...projectFiles, sourceRevision: 'retry-fixture', sourceIndex: progress } })
  })
  await page.route(retryURL, async route => {
    retries++
    const response = await route.fetch()
    progress = { state: 'preparing', phase: 'native', completed: 0, total: 2 }
    await route.fulfill({ response })
  })
  await page.route(indexURL, async route => {
    if (retries === 0) {
      await releaseFailure.promise
      await route.fulfill({ status: 503, json: { error: 'The native checker reached its indexing time limit.' } })
      return
    }
    await releaseSuccess.promise
    progress = ready
    await route.fulfill({ json: index })
  })
  await page.route(`${files}/${typesFile}/source-index`, route => route.fulfill({ json: emptyIndex }))

  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: sourceFile })
  await page.addInitScript(wait => localStorage.setItem('skyview-wait-for-reference-index', String(wait)), shouldWait)
  const [initialListing] = await Promise.all([
    page.waitForResponse(response => response.request().method() === 'GET' && isListingURL(new URL(response.url()))),
    page.goto(address.href),
  ])
  assert.ok(initialListing.ok(), `Fixture file listing returned ${initialListing.status()}`)
  const { sourceIndex } = await initialListing.json()
  assert.deepEqual(sourceIndex, progress, 'the initial listing supplies the controlled index state')
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  const tab = page.getByRole('button', { name: view, exact: true })
  const notice = page.locator('.source-index-notice')
  const editor = page.locator('.source-editor .cm-content')
  const link = editor.locator('.cm-source-import').filter({ hasText: packageName })

  try {
    const initialRequest = page.waitForRequest(indexURL)
    await tab.click()
    await initialRequest
    if (shouldWait) {
      await notice.getByText('Waiting for the SysML checker…', { exact: true }).waitFor()
      await page.locator('.source-editor[inert]').waitFor({ state: 'attached' })
      await page.getByLabel('Interactive SysML diagram').waitFor()
      await notice.getByRole('button', { name: 'Open Code now', exact: true }).click()
    }
    await page.locator('.source-editor:not([inert]) .cm-content').waitFor()
    const originalEditor = await editor.elementHandle()
    const originalURL = page.url()
    assert.equal(await link.count(), 0)
    releaseFailure.resolve()
    await notice.getByText('The native checker reached its indexing time limit.', { exact: true }).waitFor()
    await page.locator('.source-editor:not([inert]) .cm-content').waitFor()
    assert.equal(await editor.getAttribute('contenteditable'), 'true')
    assert.match(await editor.textContent(), /part probe : IndexedPeer;/)

    const retried = page.waitForResponse(retryURL)
    const requestedAgain = page.waitForRequest(indexURL)
    await notice.getByRole('button', { name: 'Retry project indexing', exact: true }).click()
    assert.equal((await retried).status(), 202)
    await requestedAgain
    await notice.getByText('Indexing references with the SysML checker…', { exact: true }).waitFor()
    assert.doesNotMatch(await notice.textContent(), /0 of 2 model files prepared/)
    releaseSuccess.resolve()
    await link.waitFor()
    assert.equal(retries, 1, 'one Retry restores navigation')
    assert.equal(page.url(), originalURL, 'Retry stays in the source file')
    assert.equal(await originalEditor.evaluate(element => element.isConnected), true, 'Retry keeps the existing editor')
    assert.equal(await tab.getAttribute('aria-pressed'), 'true')

    await link.click()
    await editor.getByText(/part def IndexedPeer/).waitFor()
    for (const [name, content] of [[sourceFile, source], [typesFile, types]]) {
      const response = await page.request.get(`${files}/${name}`)
      assert.equal((await response.json()).content, content, `${name} remains unchanged`)
    }
  } finally {
    releaseFailure.resolve()
    releaseSuccess.resolve()
  }
}

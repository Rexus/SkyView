import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { setTimeout as delay } from 'node:timers/promises'

const name = 'ChangeReview.sysml'
const rig = 'ChangeReview::rig'
const alpha = `${rig}::alpha`
const beta = `${rig}::beta`
const gamma = `${rig}::gamma`
const receiver = `${rig}::receiver`
const source = `package ChangeReview {
    part def Device;
    port def Link;
    part rig {
        part alpha;
        part beta;
        dependency route from alpha to beta;
    }
}
`
const draft = source.replace('part alpha;', 'part alpha : Device { port ingress : Link; }\n        part gamma;')
 .replace('dependency route from alpha to beta;', 'dependency route from alpha to gamma;\n        dependency extra from gamma to beta;')
const renamed = source.replaceAll('alpha', 'receiver')
const deleted = source.replace('        part beta;\n        dependency route from alpha to beta;\n', '')

async function savedText(page, url) {
 const response = await page.request.get(url)
 assert.ok(response.ok(), await response.text())
 return response.text()
}

async function verifyNativeSave(page, base, files, model) {
 const starter = await savedText(page, `${files}/System.sysml/download`)
 const standards = await (await page.request.get(new URL('/api/standards', base).href)).json()
 const deadline = Date.now() + 60_000
 let report
 do {
  const response = await page.request.post(`${model}/validate-native`, { data: {}, timeout: 155_000 })
  assert.ok(response.ok(), await response.text())
  report = await response.json()
  if (report.status !== 'unavailable' || report.error !== 'native checker is busy; retry shortly') break
  await delay(500)
 } while (Date.now() < deadline)
 assert.equal(report.status, 'passed', report.error ?? JSON.stringify(report.diagnostics))
 assert.equal(report.identity.state, 'verified')
 assert.equal(report.identity.lockSHA256, standards.lockSHA256)
 assert.equal(report.filesChecked, 2)
 assert.equal(report.sourceSHA256, createHash('sha256').update(`${name}\0${draft}\0System.sysml\0${starter}\0`).digest('hex'))
}

export async function verifyDiagramChangeReview(page, base) {
 const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Diagram change review fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${new URL(`/api/projects/${id}/files`, base).href}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const model = `${files}/${name}`
 const view = await page.request.put(`${model}/views`, { headers: { 'If-Match': revision }, data: { version: 2, views: [{
  id: 'review', title: 'Review layout', owner: '.', subject: rig, presentation: true, width: 900, height: 520,
  nodes: [{ element: alpha, x: 90, y: 120, width: 260, height: 190 }, { element: beta, x: 490, y: 120, width: 260, height: 190 }],
  edges: [],
 }] } })
 assert.ok(view.ok(), await view.text())
 const readLayout = () => Promise.all([savedText(page, `${model}/layout`), savedText(page, `${model}/views`)])
 const originalLayout = await readLayout()
 const originalSVG = await savedText(page, `${model}/views/review`)
 const writes = []
 page.on('request', request => {
  if (request.method() === 'PUT' && [model, `${model}/layout`, `${model}/views`, `${model}/view-draft`].includes(request.url())) writes.push(request)
 })

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await page.getByLabel('Diagram projection').selectOption('interconnection')
 await page.getByRole('button', { name: 'Split', exact: true }).click()
 const diagram = page.getByLabel('Interactive SysML diagram')
 await diagram.locator(`[data-native-id="${alpha}"]`).waitFor()
 const toggle = diagram.getByRole('button', { name: 'Review diagram changes', exact: true })
 const editor = page.locator('.source-editor:not([data-preparing]) .cm-content')
 const code = page.getByRole('region', { name: 'Model source' })
 const isFirefox = page.context().browser()?.browserType().name() === 'firefox'
 const typeSource = async text => {
  await editor.waitFor()
  if (isFirefox) {
   // Use one paste transaction on the live editor when Firefox's keyboard insertion varies.
   await editor.evaluate((content, value) => {
    const view = content.cmTile.root.view
    view.focus()
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: value }, userEvent: 'input.paste' })
   }, text)
  } else {
   await editor.press('Control+a')
   await page.keyboard.insertText(text)
  }
  assert.equal(await editor.evaluate(content => content.cmTile.root.view.state.doc.toString()), text, 'CodeMirror contains the intended draft')
 }
 const node = id => diagram.locator(`[data-native-id="${id}"]`)
 const invalid = draft.replace('part gamma;', 'part gamma {')
 const invalidStatus = diagram.getByText('Showing the last valid diagram. The current Code draft cannot be rendered.', { exact: true })
 const updating = diagram.getByText('Updating diagram from Code…', { exact: true })
 const draftResponse = content => page.waitForResponse(response => response.url() === `${model}/validate` &&
  response.request().postDataJSON()?.content === content)

 const [initialResponse] = await Promise.all([
  page.waitForResponse(response => response.url() === `${model}/validate` && response.request().method() === 'POST'),
  typeSource(draft),
 ])
 assert.deepEqual(initialResponse.request().postDataJSON(), { content: draft, includeModel: true, includeDiagramNodes: true })
 assert.ok(initialResponse.ok(), await initialResponse.text())
 const initialProjection = await initialResponse.json()
 assert.equal(initialProjection.content, draft)
 assert.equal(initialProjection.diagramNodes?.[gamma]?.elementId, gamma,
  `missing gamma glyph in the first Code projection: ${JSON.stringify(initialProjection.diagnostics)}`)
 await node(gamma).waitFor()
 await node(alpha).locator('[aria-label="Port ingress"]').waitFor()
 await diagram.locator(`.react-flow__edge[data-id="${rig}::extra"] .relationship-line`).waitFor({ state: 'attached' })
 await diagram.getByRole('status').filter({ hasText: 'Save or revert Code edits to edit the diagram.' }).waitFor()
 for (const name of ['Zoom in', 'Select elements']) {
  const tool = diagram.getByRole('button', { name, exact: true })
  await tool.waitFor()
  assert.ok(await tool.isEnabled(), `${name} remains available in the Code draft preview`)
 }
 await typeSource(invalid)
 await invalidStatus.waitFor()
 assert.equal(await node(gamma).count(), 1, 'a malformed draft retains the last valid diagram')
 const restored = draftResponse(draft)
 await code.getByRole('button', { name: 'Undo', exact: true }).click()
 const restoredResult = await (await restored).json()
 assert.ok(!(restoredResult.diagnostics ?? []).some(diagnostic => diagnostic.severity === 'error'))
 await invalidStatus.waitFor({ state: 'hidden' })
 await updating.waitFor({ state: 'hidden' })
 await node(gamma).waitFor()
 const invalidRedo = draftResponse(invalid)
 await code.getByRole('button', { name: 'Redo', exact: true }).click()
 assert.ok((await (await invalidRedo).json()).diagnostics.some(diagnostic => diagnostic.severity === 'error'))
 await invalidStatus.waitFor()

 const obsolete = source.replace('part beta;', 'part beta;\n        part obsolete;')
 const newest = draft.replaceAll('gamma', 'delta')
 const hold = Promise.withResolvers()
 const arrived = Promise.withResolvers()
 const completed = Promise.withResolvers()
 const validationURL = `${model}/validate`
 const delayedProjection = async route => {
  const request = route.request()
  if (request.method() !== 'POST' || request.postDataJSON()?.content !== obsolete || !request.postDataJSON().includeModel) {
   await route.continue()
   return
  }
  try {
   const response = await route.fetch()
   arrived.resolve({ request, response })
   await hold.promise
   await route.fulfill({ response })
   completed.resolve()
  } catch (error) {
   arrived.resolve({ error })
   completed.resolve(error)
  }
 }
 await page.route(validationURL, delayedProjection)
 try {
  await Promise.all([
   page.waitForRequest(request => request.url() === validationURL && request.postDataJSON()?.content === obsolete),
   typeSource(obsolete),
  ])
  const { request, response, error } = await arrived.promise
  assert.ifError(error)
  assert.ok(response.ok(), await response.text())
  assert.equal((await request.allHeaders())['if-match'], revision)
  await updating.waitFor()
  await typeSource(newest)
  await node(`${rig}::delta`).waitFor()
  hold.resolve()
  const interrupted = await completed.promise
  if (interrupted) assert.ok(request.failure(), `old projection could not finish: ${interrupted}`)
  await page.evaluate(() => new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve))))
  assert.equal(await node(`${rig}::obsolete`).count(), 0, 'an older response cannot replace the newest diagram')
  await node(`${rig}::delta`).waitFor()
 } finally {
  hold.resolve()
  await page.unroute(validationURL, delayedProjection)
 }
 await code.getByRole('button', { name: 'Revert', exact: true }).click()
 await node(`${rig}::delta`).waitFor({ state: 'detached' })

 await views.selectOption({ label: 'Review layout' })
 const card = diagram.locator(`[data-view-key="${alpha}"]`)
 await card.waitFor()
 const geometry = (box = card) => box.evaluate(element => {
  const { style } = element.closest('.react-flow__node')
  return [style.transform, style.width, style.height]
 })
 const originalGeometry = await geometry()
 await typeSource(draft)
 const savedPort = card.locator('[aria-label="Port ingress"]')
 await savedPort.waitFor()
 assert.deepEqual(await geometry(), originalGeometry, 'live saved-view rendering preserves the selected card geometry')
 assert.equal(await node(gamma).count(), 0, 'live preview preserves explicit saved-view membership')

 await typeSource(renamed)
 const renamedCard = diagram.locator(`[data-view-key="${receiver}"]`)
 await renamedCard.waitFor()
 assert.deepEqual(await geometry(renamedCard), originalGeometry, 'the unique renamed member keeps its saved position and size in the preview')
 assert.equal(await card.count(), 0)
 await node(beta).waitFor()

 await typeSource(deleted)
 await node(beta).waitFor({ state: 'detached' })
 await card.waitFor()
 assert.equal(await renamedCard.count(), 0, 'the newest draft replaces the transient rename')
 assert.deepEqual(await geometry(), originalGeometry, 'deleting another member preserves the surviving card geometry')
 await updating.waitFor({ state: 'hidden' })
 assert.equal(await invalidStatus.count(), 0, 'a valid deletion renders the remaining saved view')
 assert.equal(await views.inputValue(), 'view:review', 'the saved view stays selected during draft edits')
 assert.equal(await savedText(page, `${model}/views/review`), originalSVG, 'ordinary SVG export uses the saved model')
 assert.equal(await savedText(page, `${model}/download`), source, 'live preview does not save the source')
 assert.deepEqual(await readLayout(), originalLayout, 'live preview does not change either layout')
 assert.deepEqual(writes, [], 'rendering drafts issues no source or layout writes')
 await code.getByRole('button', { name: 'Revert', exact: true }).click()
 await node(beta).waitFor()
 await savedPort.waitFor({ state: 'detached' })

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await toggle.press('Enter')
 const review = diagram.getByRole('region', { name: 'Diagram change review' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()

 await typeSource(renamed)
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor()
 const draftRename = diagram.getByRole('img', { name: `Modified in the Code draft: ${receiver}`, exact: true })
 await draftRename.waitFor()
 await node(receiver).waitFor()
 assert.equal(await diagram.getByRole('img', { name: 'Modified in the Code draft: route', exact: true }).count(), 0)
 await code.getByRole('button', { name: 'Revert', exact: true }).click()
 await draftRename.waitFor({ state: 'hidden' })
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor({ state: 'hidden' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'revert leaves the saved source intact')

 await typeSource(draft)
 await review.getByText('Unsaved Code changes (5)', { exact: true }).waitFor()
 await diagram.getByRole('img', { name: `Modified in the Code draft: ${alpha}`, exact: true }).waitFor()
 await diagram.getByRole('img', { name: 'Modified in the Code draft: route', exact: true }).waitFor()
 await node(gamma).waitFor()
 await diagram.getByRole('img', { name: `Added in the Code draft: ${gamma}`, exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'review never saves the draft')

 const allowSave = Promise.withResolvers()
 const pauseSave = async route => {
  if (route.request().method() === 'PUT') await allowSave.promise
  await route.continue()
 }
 await page.route(model, pauseSave)
 const isSave = request => request.url() === model && request.method() === 'PUT'
 try {
  const [request] = await Promise.all([
   page.waitForRequest(isSave),
   code.getByRole('button', { name: 'Save', exact: true }).evaluate(button => { button.click(); button.click() }),
  ])
  assert.equal((await request.allHeaders())['if-match'], revision)
  assert.deepEqual(request.postDataJSON(), { content: draft })
  await editor.press('Control+s')
  const response = page.waitForResponse(item => isSave(item.request()))
  allowSave.resolve()
  assert.equal((await response).status(), 200)
 } finally {
  allowSave.resolve()
  await page.unroute(model, pauseSave)
 }
 await review.getByText('Saved since review baseline (5)', { exact: true }).waitFor()
 assert.equal(writes.length, 1, 'overlapping save actions publish one source write')
 assert.equal(await savedText(page, `${model}/download`), draft)
 assert.deepEqual(await readLayout(), originalLayout)
 await verifyNativeSave(page, base, files, model)
 const reopenedContext = await page.context().browser().newContext({
  viewport: page.viewportSize() ?? undefined, reducedMotion: 'reduce',
 })
 try {
  await reopenedContext.route('**/*', route => new URL(route.request().url()).origin === base.origin ? route.continue() : route.abort())
  const reopened = await reopenedContext.newPage()
  const savedAddress = new URL(address)
  savedAddress.searchParams.set('view', 'review')
  await reopened.goto(savedAddress.href)
  const reopenedDiagram = reopened.getByLabel('Interactive SysML diagram')
  const reopenedCard = reopenedDiagram.locator(`[data-view-key="${alpha}"]`)
  await reopenedCard.locator('[aria-label="Port ingress"]').waitFor()
  assert.deepEqual(await geometry(reopenedCard), originalGeometry, 'the saved view reopens with the same geometry')
  assert.equal(await reopenedDiagram.locator(`[data-native-id="${gamma}"]`).count(), 0)
 } finally {
  await reopenedContext.close()
 }
 await diagram.getByRole('img', { name: `Added since the saved review baseline: ${rig}::gamma`, exact: true }).waitFor()
 const modifiedPart = diagram.getByRole('img', { name: `Modified since the saved review baseline: ${alpha}`, exact: true })
 const addedPort = diagram.getByRole('img', { name: 'Added since the saved review baseline: ingress', exact: true })
 const addedEdge = diagram.getByRole('img', { name: 'Added since the saved review baseline: extra', exact: true })
 await modifiedPart.waitFor()
 await addedPort.waitFor()
 await addedEdge.waitFor()
 const theme = page.locator('html')
 const previousTheme = await theme.getAttribute('data-theme')
 await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
 assert.notEqual(await theme.getAttribute('data-theme'), previousTheme)
 await modifiedPart.waitFor()
 await addedPort.waitFor()
 await addedEdge.waitFor()

 await views.selectOption({ label: 'Review layout' })
 await card.waitFor()
 assert.deepEqual(await geometry(), originalGeometry)
 await modifiedPart.waitFor()
 const svg = await (await page.request.get(`${model}/views/review`)).text()
 const presentation = await (await page.request.get(`${model}/views`)).text()
 assert.match(svg, /<svg\b/)
 assert.doesNotMatch(svg, /diagram-change|since the saved review baseline/)
 await toggle.press('Enter')
 await review.waitFor({ state: 'hidden' })
 await modifiedPart.waitFor({ state: 'hidden' })
 assert.equal(await (await page.request.get(`${model}/views/review`)).text(), svg, 'browser change overlays stay out of SVG')
 assert.equal(await (await page.request.get(`${model}/views`)).text(), presentation, 'review never persists decoration in the view')
 await toggle.press('Enter')
 await modifiedPart.waitFor()

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'undo restores the saved source exactly')
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Redo', exact: true }).click()
 await review.getByText('Saved since review baseline (5)', { exact: true }).waitFor()
 assert.equal(await savedText(page, `${model}/download`), draft, 'redo restores the submitted source exactly')
 assert.deepEqual(await readLayout(), originalLayout)
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()

 await views.selectOption({ label: 'Review layout' })
 await card.waitFor()
 await card.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Remove from this view', exact: true }).click()
 await card.waitFor({ state: 'detached' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 await review.getByRole('button', { name: 'Reset saved review baseline', exact: true }).click()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'presentation-only edits stay out of source review')

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await typeSource(deleted)
 await review.getByText('Unsaved Code changes (2)', { exact: true }).waitFor()
 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (2)', { exact: true }).click()
 await review.getByText(`Deleted ${beta}`, { exact: true }).waitFor()
 await review.getByText(`Deleted ${rig}::route`, { exact: true }).waitFor()
 assert.equal(await diagram.locator(`[data-native-id="${beta}"]`).count(), 0, 'review never restores a deleted node')
 assert.equal(await diagram.getByText('route', { exact: true }).count(), 0, 'review never restores a deleted edge')
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)

 await typeSource(renamed)
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor()
 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (1)', { exact: true }).waitFor()
 await page.reload()
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await node(receiver).waitFor()
 await toggle.press('Enter')
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), renamed, 'reload uses the current saved source as its new review baseline')
}

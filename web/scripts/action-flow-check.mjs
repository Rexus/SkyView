import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

export async function verifyActionFlowJourney(page, base) {
 const source = await readFile(new URL('../../internal/views/testdata/action-flow/SequentialActions.sysml', import.meta.url), 'utf8')
 const name = 'SequentialActions.sysml'
 const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Action flow fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = new URL(`/api/projects/${id}/files`, base).href
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()

 const view = page.getByLabel('Diagram view', { exact: true })
 const scope = page.getByLabel('Action scope', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const action = 'SequentialActions::ExplicitOrder'
 const inline = 'SequentialActions::InlineOrder'
 const inspect = diagram.locator(`.react-flow__node[data-id="${action}::inspect"]`)
 const connector = diagram.locator(`.react-flow__edge[data-id="${action}::continueWork"] path.relationship-line`)
 const openDiagram = () => page.getByRole('button', { name: 'Diagram', exact: true }).click()
 const showInCode = async text => {
  await page.getByLabel('Diagram actions', { exact: true }).click()
  await page.getByRole('button', { name: 'Show in Code', exact: true }).click()
  await page.locator('.cm-activeLine.cm-line').filter({ hasText: text }).waitFor()
 }

 await view.selectOption({ label: 'Action flow' })
 await scope.selectOption({ label: inline })
 await diagram.locator(`.react-flow__node[data-id="${inline}::inspect"]`).waitFor()
 assert.equal(await diagram.locator('.react-flow__edge').count(), 3)
 await scope.selectOption({ label: 'SequentialActions::Unordered' })
 await page.getByRole('alert').filter({ hasText: 'no explicit sequence' }).waitFor()
 assert.equal(await diagram.count(), 0)
 await scope.selectOption({ label: action })
 await inspect.waitFor()
 await connector.waitFor({ state: 'attached' })
 assert.equal(await diagram.locator('.react-flow__node').count(), 4)
 assert.equal(await diagram.locator('.react-flow__edge').count(), 3)
 assert.ok(await connector.evaluate(path => path.getTotalLength() > 0 && getComputedStyle(path).markerEnd !== 'none'))

 for (const step of ['inspect', 'archive']) {
  await diagram.locator(`.react-flow__node[data-id="${action}::${step}"] .native-diagram-node`).click()
  await showInCode(`action ${step};`)
  await openDiagram()
 }
 for (const [relation, statement] of [
  ['begin', 'succession begin first start then inspect;'],
  ['continueWork', 'succession continueWork first inspect then archive;'],
  ['finish', 'succession finish first archive then done;'],
 ]) {
  const line = diagram.locator(`.react-flow__edge[data-id="${action}::${relation}"] path.relationship-line`)
  await line.waitFor({ state: 'attached' })
  const point = await line.evaluate(path => {
   const at = path.getPointAtLength(path.getTotalLength() / 2)
   const position = new DOMPoint(at.x, at.y).matrixTransform(path.getScreenCTM())
   return { x: position.x, y: position.y }
  })
  await page.mouse.click(point.x, point.y)
  await showInCode(statement)
  await openDiagram()
 }

 await page.getByRole('button', { name: 'Create saved view', exact: true }).click()
 const save = page.getByRole('button', { name: 'Save views', exact: true })
 await save.click()
 const modelURL = `${files}/${name}`
 const firstSave = await (await page.request.get(`${modelURL}/views`)).json()
 const saved = firstSave.views[0]
 assert.equal(saved.projection, 'action-flow')

 const position = () => inspect.evaluate(node => node.style.transform)
 const originalPosition = await position()
 const box = await inspect.boundingBox()
 await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
 await page.mouse.down()
 await page.mouse.move(box.x + box.width / 2 + 72, box.y + box.height / 2, { steps: 7 })
 await page.mouse.up()
 const undo = page.getByRole('button', { name: 'Undo', exact: true })
 const redo = page.getByRole('button', { name: 'Redo', exact: true })
 const waitForPosition = matching => page.waitForFunction(({ id, original, matching }) => {
  const node = document.querySelector(`.react-flow__node[data-id="${id}"]`)
  return node && (node.style.transform === original) === matching
 }, { id: `${action}::inspect`, original: originalPosition, matching })
 await undo.click()
 await waitForPosition(true)
 await redo.click()
 await waitForPosition(false)

 const lock = inspect.getByRole('button', { name: 'Lock layout for inspect', exact: true })
 await lock.click()
 assert.equal(await lock.getAttribute('aria-pressed'), 'true')
 await undo.click()
 assert.equal(await lock.getAttribute('aria-pressed'), 'false')
 await redo.click()
 assert.equal(await lock.getAttribute('aria-pressed'), 'true')
 await save.click()
 await page.reload()
 await lock.waitFor()
 assert.equal(await lock.getAttribute('aria-pressed'), 'true')
 const svg = await page.request.get(`${modelURL}/views/${saved.id}`)
 assert.equal(svg.status(), 200)
 const exported = await svg.text()
 assert.match(exported, /data-kind="succession"/)
 assert.equal((await (await page.request.get(modelURL)).json()).content, source)
 assert.notEqual(await position(), originalPosition)
 const archive = await page.request.get(new URL(`/api/projects/${id}/export`, base).href)
 assert.equal(archive.status(), 200)
 const imported = await page.request.post(new URL('/api/projects/upload', base).href, {
  multipart: { name: 'Imported Action flow', file: { name: 'action-flow.zip', mimeType: 'application/zip', buffer: await archive.body() } },
 })
 assert.equal(imported.status(), 201, await imported.text())
 const copy = await imported.json()
 const copiedSVG = await page.request.get(new URL(`/api/projects/${copy.id}/files/${name}/views/${saved.id}`, base).href)
 assert.equal(copiedSVG.status(), 200)
 assert.equal(await copiedSVG.text(), exported)

 await page.getByRole('button', { name: 'Code', exact: true }).click()
 const editor = page.locator('.source-editor .cm-content[contenteditable="true"]')
 await editor.press('Control+a')
 await page.keyboard.insertText(source.replace('succession finish', 'succession closeOut'))
 const sourceSaved = page.waitForResponse(response => response.url() === modelURL && response.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save', exact: true }).click()
 assert.ok((await sourceSaved).ok())
 await openDiagram()
 await page.getByRole('alert').filter({ hasText: 'stale Action flow succession' }).waitFor()
 assert.equal(await diagram.count(), 0)
 await view.selectOption({ label: 'Action flow' })
 await diagram.locator(`.react-flow__edge[data-id="${action}::closeOut"]`).waitFor({ state: 'attached' })

 const example = new URL(base)
 example.search = new URLSearchParams({ workspace: 'examples', project: 'example-inspection-drone', file: 'models/InspectionDrone.sysml' })
 await page.goto(example.href)
 await view.selectOption({ label: 'Action flow' })
 await scope.selectOption({ label: 'InspectionDrone::Mission::nominalMission' })
 await diagram.locator('.react-flow__node[data-id$="::uploadPlan"]').waitFor()
 assert.equal(await page.getByRole('button', { name: 'Create saved view', exact: true }).count(), 0)
}

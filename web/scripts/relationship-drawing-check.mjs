import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyRelationshipDrawing(page, base) {
 const name = 'DirectRelationships.sysml'
 const subject = 'DirectRelationships'
 const sender = `${subject}::sender`, receiver = `${subject}::receiver`, obligation = `${subject}::obligation`
 const source = `package DirectRelationships {
    part sender;
    part receiver;
    requirement obligation;
}
`
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Direct relationship fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`, model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = { id: 'release-layout', title: 'Release layout', subject, owner: '.', presentation: true,
  width: 900, height: 500, edges: [], nodes: [
   { element: sender, x: 90, y: 120, width: 185, height: 100 },
   { element: receiver, x: 420, y: 120, width: 185, height: 100 },
   { element: obligation, x: 420, y: 290, width: 185, height: 100 },
  ] }
 const layout = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
 })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const menu = page.getByRole('menu', { name: 'Choose a relationship', exact: true })
 const path = diagram.locator('.react-flow__connection-path')
 const card = element => diagram.locator(`[data-native-id="${element}"]`)
 const handle = (element, direction) => card(element).locator(`[data-handleid="draw-relationship-${direction}"]`)
 const edge = kind => diagram.locator(`.diagram-relationship[data-kind="${kind}"] .relationship-line`)
 const point = async element => {
  await element.waitFor()
  const { x, y, width, height } = await element.boundingBox()
  return { x: x + width / 2, y: y + height / 2 }
 }
 const preview = async (from, to) => {
  await diagram.focus()
  await card(from).hover()
  const start = await point(handle(from, 'out'))
  await page.mouse.move(start.x, start.y)
  await page.mouse.down()
  await page.mouse.move(start.x + 15, start.y + 12, { steps: 4 })
  await path.waitFor()
  const destination = handle(to, 'in').and(diagram.locator('[data-compatible="true"]'))
  const end = await point(destination)
  await page.mouse.move(end.x, end.y, { steps: 10 })
  await diagram.locator('.react-flow__connection.valid').waitFor({ state: 'attached' })
 }
 const finish = async label => {
  await page.mouse.up()
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
   menu.getByRole('menuitem', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  const result = await response.json()
  return result.model.elements.find(item => item.id === result.addedElementId)
 }
 const replay = async label => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === model && item.request().method() === 'PUT'),
   page.locator('.diagram-toolbar').getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return response.json()
 }

 await views.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption(subject)
 try {
  await preview(sender, receiver)
  await page.keyboard.press('Escape')
  await path.waitFor({ state: 'detached' })
  await page.mouse.up()
  assert.equal(await menu.count(), 0)
  const cancelled = await (await page.request.get(model)).json()
  assert.equal(cancelled.revision, revision)
  assert.equal(cancelled.content, source)

  await preview(sender, receiver)
  const dependency = await finish('Add dependency')
  assert.deepEqual([dependency.kind, dependency.sourceId, dependency.targetId], ['dependency', sender, receiver])
  await edge('dependency').waitFor({ state: 'attached' })

  await views.selectOption({ label: view.title })
  const beforeSatisfaction = await (await page.request.get(model)).json()
  await preview(obligation, receiver)
  const satisfies = await finish('Add satisfaction link')
  assert.deepEqual([satisfies.kind, satisfies.satisfierId, satisfies.requirementId], ['satisfy', receiver, obligation])
  await edge('satisfy').waitFor({ state: 'attached' })
  const restored = await replay('Undo')
  assert.equal(restored.content, beforeSatisfaction.content)
  await edge('satisfy').waitFor({ state: 'detached' })
  const repeated = await replay('Redo')
  assert.ok(repeated.model.elements.some(item => item.id === satisfies.id))
  await edge('satisfy').waitFor({ state: 'attached' })
  const [savedView] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
   page.getByRole('button', { name: 'Save views', exact: true }).click(),
  ])
  assert.ok(savedView.ok(), await savedView.text())
  await page.reload()
  await edge('satisfy').waitFor({ state: 'attached' })
  const svg = await page.request.get(`${model}/views/${view.id}`)
  assert.ok(svg.ok(), await svg.text())
  assert.match(await svg.text(), /data-kind="satisfy"/)
  await assertAuthoringNativeValidation(page, model, [name])
 } finally {
  await page.mouse.up()
 }
}

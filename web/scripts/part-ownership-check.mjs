import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

export async function verifyPartOwnership(page, base) {
 const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Part ownership fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = new URL(`/api/projects/${id}/files`, base).href
 const model = `${files}/Assembly.sysml`, consumer = `${files}/Tracking.sysml`
 const source = `package Assembly {
    part def Sensor;
    part housing;
    part controller : Sensor {
        doc /* Keep this controller documentation. */
        part sensor : Sensor;
    }
}
`
 const references = 'package Tracking { alias activeController for Assembly::controller; }\n'
 for (const [name, content] of [['Assembly.sysml', source], ['Tracking.sysml', references]]) {
  const uploaded = await page.request.post(files, { data: { name, content } })
  assert.equal(uploaded.status(), 201, await uploaded.text())
 }
 const top = 'Assembly', controller = `${top}::controller`, housing = `${top}::housing`, nested = `${housing}::controller`
 const view = { id: 'release-layout', title: 'Release layout', subject: top, owner: '.', presentation: true,
  width: 900, height: 515, boundaries: [{ id: 'review', label: 'Review group', x: 25, y: 40, width: 420, height: 320 }],
  nodes: [
   { element: controller, parent: 'review', x: 75, y: 100, width: 230, height: 125 },
   { element: housing, x: 555, y: 100, width: 230, height: 125 },
  ], edges: [] }
 const privatePosition = { x: 280, y: 260 }
 const seedRevision = (await (await page.request.get(model)).json()).revision
 const layout = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': seedRevision },
 })
 assert.ok(layout.ok(), await layout.text())
 const modelLayout = await page.request.put(`${model}/layout`, {
  data: { version: 3, scopes: { [top]: { interconnection: { [controller]: privatePosition } } } },
 })
 assert.ok(modelLayout.ok(), await modelLayout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: 'Assembly.sysml' })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const viewPicker = page.getByLabel('Diagram view', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const readyToolbar = diagramAuthoringToolbar(page)
 const card = key => diagram.locator(`.react-flow__node[data-id="${key}"]`)
 const savedView = () => viewPicker.selectOption({ label: view.title })
 await savedView()

 const text = async path => {
  const response = await page.request.get(path)
  assert.ok(response.ok(), await response.text())
  return response.text()
 }
 const snapshot = () => Promise.all([`${model}/download`, `${consumer}/download`, `${model}/views`, `${model}/layout`].map(text))
 const menu = async (target, command) => {
  await readyToolbar.waitFor()
  await target.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Model organization', exact: true }).press('ArrowRight')
  return page.getByRole('menuitem', { name: command, exact: true })
 }
 const center = async target => {
  const box = await target.boundingBox()
  assert.ok(box, 'expected a visible drag target')
  return { x: box.x + box.width / 2, y: box.y + box.height / 2 }
 }
 const drag = async (from, finish, shifted = false) => {
  await from.waitFor()
  const point = await center(from)
  if (shifted) await page.keyboard.down('Shift')
  await page.mouse.move(point.x, point.y)
  await page.mouse.down()
  try {
   await page.mouse.move(point.x + 14, point.y + 9, { steps: 3 })
   const end = await finish(point)
   await page.mouse.move(end.x, end.y, { steps: 10 })
  } finally {
   await page.mouse.up()
   if (shifted) await page.keyboard.up('Shift')
  }
 }
 const editPath = `${model}/part-owner`
 const waitEdit = () => page.waitForResponse(item => item.url() === editPath && item.request().method() === 'PATCH' &&
  item.status() !== 429, { timeout: 510_000 })
 const indexed = () => page.waitForFunction(async path => {
  const { sourceIndex } = await (await fetch(path)).json()
  return sourceIndex?.state === 'ready'
 }, files, { timeout: 180_000, polling: 500 })

 // A regular drag adjusts diagram coordinates only.
 await drag(card(controller), point => ({ x: point.x + 45, y: point.y + 48 }))
 const save = page.getByRole('button', { name: 'Save views', exact: true })
 const [saved] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'), save.click(),
 ])
 assert.ok(saved.ok(), await saved.text())
 const before = await snapshot()
 assert.deepEqual(before.slice(0, 2), [source, references])
 const geometry = JSON.parse(before[2]).views[0]
 assert.notEqual(geometry.nodes[0].x, view.nodes[0].x)

 const into = await menu(card(controller), 'Move part into owner…')
 await into.press('Enter')
 const picker = page.getByRole('dialog', { name: 'Move part into owner', exact: true })
 const owner = picker.getByRole('combobox', { name: 'New owner', exact: true })
 await owner.fill('housing')
 await owner.press('ArrowDown')
 await owner.press('Enter')
 assert.equal(await owner.inputValue(), housing)
 assert.equal(await picker.getByRole('button', { name: 'Move part', exact: true }).isEnabled(), true)
 await picker.getByRole('button', { name: 'Cancel', exact: true }).click()

 await indexed()
 let retries = 0
 await page.route(editPath, async route => {
  retries++
  await route.fulfill({ status: 429, headers: { 'Retry-After': '1' }, json: { error: 'Native checker is busy.' } })
 }, { times: 1 })
 const [nestedResponse] = await Promise.all([
  waitEdit(),
  (async () => {
   await drag(card(controller), async () => {
    await card(housing).and(diagram.locator('.part-owner-candidate')).waitFor()
    return center(card(housing))
   }, true)
   await page.getByText('Checking part ownership…', { exact: true }).waitFor()
  })(),
 ])
 assert.ok(nestedResponse.ok(), await nestedResponse.text())
 assert.equal(retries, 1, 'a busy checker should retry the explicit move')
 assert.deepEqual(nestedResponse.request().postDataJSON(), { id: controller, parentId: housing })
 assert.equal(nestedResponse.request().headers()['if-match'], seedRevision)
 const moved = await nestedResponse.json()
 assert.equal(moved.movedElementId, nested)
 assert.ok(moved.projectEditToken)
 assert.ok(moved.affectedViewFiles.includes('Assembly.sysml'))
 assert.equal(moved.model.elements.find(item => item.id === nested).parentId, housing)
 assert.ok(moved.model.elements.some(item => item.id === `${nested}::sensor`))
 await card(nested).waitFor()
 const inside = await snapshot()
 assert.match(inside[1], /for Assembly::housing::controller;/)
 assert.match(inside[0], /Keep this controller documentation\./)
 assert.deepEqual(JSON.parse(inside[2]).views[0], { ...geometry,
  nodes: geometry.nodes.map(node => node.element === controller ? { ...node, element: nested } : node),
 })
 assert.deepEqual(JSON.parse(inside[3]).scopes[housing].interconnection[nested], privatePosition)

 const replay = async (label, movedId, expected) => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/project-edit/replay` && item.request().method() === 'POST'),
   page.locator('.diagram-toolbar').getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  assert.equal((await response.json()).movedElementId, movedId)
  await card(movedId).waitFor()
  assert.deepEqual(await snapshot(), expected)
 }
 await replay('Undo', controller, before)
 await replay('Redo', nested, inside)

 const out = await menu(card(nested), 'Move part out one level')
 await out.waitFor()
 await page.keyboard.press('Escape')
 await page.keyboard.press('Escape')
 await indexed()
 const [liftedResponse] = await Promise.all([
  waitEdit(),
  drag(card(nested), async () => {
   const destination = diagram.getByText('Move out to Assembly', { exact: true })
   await destination.waitFor()
   return center(destination)
  }, true),
 ])
 assert.ok(liftedResponse.ok(), await liftedResponse.text())
 assert.deepEqual(liftedResponse.request().postDataJSON(), { id: nested, parentId: top })
 const lifted = await liftedResponse.json()
 assert.equal(lifted.movedElementId, controller)
 assert.equal(lifted.model.elements.find(item => item.id === controller).parentId, top)
 await card(controller).waitFor()
 const final = await snapshot()
 assert.equal(final[1], references)
 assert.deepEqual(JSON.parse(final[2]).views[0], geometry)
 assert.deepEqual(JSON.parse(final[3]).scopes[top].interconnection[controller], privatePosition)
 await page.reload()
 await savedView()
 await card(controller).waitFor()
 assert.equal(await card(nested).count(), 0)
 assert.deepEqual(await snapshot(), final)
 await assertAuthoringNativeValidation(page, model, ['Assembly.sysml', 'Tracking.sysml'])
}

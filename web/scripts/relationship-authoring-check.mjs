import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyRelationshipAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Graphical relationship fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/Assembly.sysml`
 const source = 'package Assembly {\n    part rig { part controller; part backup; }\n}\n'
 for (const [name, content] of [['Assembly.sysml', source], ['Needs.sysml', 'package Needs { requirement ready; }\n']]) {
  const created = await page.request.post(files, { data: { name, content } })
  assert.equal(created.status(), 201, await created.text())
 }
 const part = 'Assembly::rig::controller'
 const backup = 'Assembly::rig::backup'
 const requirement = 'Needs::ready'
 const view = {
  id: 'release-evidence', title: 'Release evidence', owner: '.', subject: 'Assembly::rig',
  width: 900, height: 540, presentation: true,
  nodes: [
   { element: part, x: 120, y: 145, width: 225, height: 125 },
   { element: requirement, x: 520, y: 145, width: 225, height: 125 },
   { element: backup, x: 120, y: 320, width: 225, height: 125 },
  ],
  edges: [],
 }
 const { revision } = await (await page.request.get(model)).json()
 const layout = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
 })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: 'Assembly.sysml' })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Skip', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const node = diagram.locator(`[data-view-key="${part}"]`)
 await node.waitFor()

 await node.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Delete from model…', exact: true }).click()
 const deletion = page.getByRole('dialog', { name: 'Delete element', exact: true })
 await deletion.getByText('Release evidence', { exact: false }).waitFor()
 assert.equal(await deletion.getByRole('button', { name: 'Delete element', exact: true }).isEnabled(), false)
 await deletion.getByRole('button', { name: 'Cancel', exact: true }).click()

 const openSatisfaction = async () => {
  const focusable = diagram.locator('.react-flow__node').filter({ has: page.locator(`[data-view-key="${part}"]`) })
  await focusable.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Satisfies requirement…', exact: true }).click()
 }
 await openSatisfaction()
 const dialog = page.getByRole('dialog', { name: 'Add satisfaction link', exact: true })
 assert.equal(await dialog.getByRole('combobox', { name: 'Satisfied by', exact: true }).inputValue(), part)
 const target = dialog.getByRole('combobox', { name: 'Requirement', exact: true })
 await target.fill('Needs')
 await target.press('ArrowDown')
 await target.press('Enter')
 assert.equal(await target.inputValue(), requirement)
 const [created] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
  dialog.getByRole('button', { name: 'Create relationship', exact: true }).click(),
 ])
 assert.ok(created.ok(), await created.text())
 const authored = await created.json()
 const relation = authored.model.elements.find(item => item.id === authored.addedElementId)
 assert.deepEqual([relation.kind, relation.parentId, relation.satisfierId, relation.requirementId],
  ['satisfy', 'Assembly::rig', part, requirement])
 const savedSource = await (await page.request.get(`${model}/download`)).text()
 assert.match(savedSource, /satisfy Needs::ready by controller;/)
 const line = diagram.locator('path.relationship-line')
 const assertConnector = async () => {
  await line.waitFor({ state: 'attached' })
  assert.match(await line.getAttribute('d'), /^M.* L/)
  assert.notEqual(await line.evaluate(path => getComputedStyle(path).stroke), 'none')
 }
 await assertConnector()
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 await page.reload()
 await assertConnector()

 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 assert.match(await svg.text(), /satisfy/i)
 const edge = diagram.locator(`.react-flow__edge[data-id="${relation.id}"]`)
 const editEndpoints = async () => {
  await edge.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Edit endpoints…', exact: true }).click()
  return page.getByRole('dialog', { name: 'Edit relationship endpoints', exact: true })
 }
 const setSatisfier = async editor => {
  const field = editor.getByRole('combobox', { name: 'Satisfied by', exact: true })
  await field.fill('backup')
  await field.press('ArrowDown')
  await field.press('Enter')
  assert.equal(await field.inputValue(), backup)
 }
 const saveEndpoints = editor => editor.getByRole('button', { name: 'Apply endpoints', exact: true }).click()

 let retarget = await editEndpoints()
 await setSatisfier(retarget)
 await saveEndpoints(retarget)
 await retarget.getByRole('alert').filter({ hasText: /omit.*view|remove.*view/i }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), savedSource, 'blocked retarget does not change source')
 await retarget.getByRole('button', { name: 'Cancel', exact: true }).click()
 await edge.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Omit from this view', exact: true }).click()
 await edge.waitFor({ state: 'detached' })
 const [omitted] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(omitted.ok(), await omitted.text())

 await page.getByRole('button', { name: 'Grid', exact: true }).click()
 await page.getByRole('row').filter({ hasText: 'Needs::ready by controller' }).click()
 const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
 if (!await properties.isVisible()) await page.getByRole('button', { name: 'Element properties', exact: true }).click()
 await properties.getByRole('button', { name: 'Edit endpoints…', exact: true }).click()
 retarget = page.getByRole('dialog', { name: 'Edit relationship endpoints', exact: true })
 await setSatisfier(retarget)
 const [retargeted] = await Promise.all([
  page.waitForResponse(item => item.url().startsWith(`${model}/relationship`) && item.request().method() === 'PATCH'),
  saveEndpoints(retarget),
 ])
 assert.ok(retargeted.ok(), await retargeted.text())
 const changed = await retargeted.json()
 assert.equal(changed.model.elements.find(item => item.id === relation.id).satisfierId, backup)
 assert.equal(changed.content, savedSource.replace('satisfy Needs::ready by controller;', 'satisfy Needs::ready by backup;'))
 const [undone] = await Promise.all([
  page.waitForResponse(item => item.url() === model && item.request().method() === 'PUT'),
  page.getByRole('group', { name: 'Grid controls', exact: true }).getByRole('button', { name: 'Undo', exact: true }).click(),
 ])
 assert.ok(undone.ok(), await undone.text())
 assert.equal(await (await page.request.get(`${model}/download`)).text(), savedSource, 'one undo restores the exact source')

 await assertAuthoringNativeValidation(page, model, ['Assembly.sysml', 'Needs.sysml'])
}

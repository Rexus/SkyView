import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'Message.sysml'
const subject = 'MessageTransfer::scenario'
const sender = `${subject}::sender`
const receiver = `${subject}::receiver`
const source = `package MessageTransfer {
    item def Command;
    occurrence scenario {
        part sender { event occurrence sent; }
        part receiver { event occurrence arrived; event occurrence queued; }
    }
}
`

export async function verifyMessageAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Message authoring fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const url = `${model}/relationship`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = {
  id: 'testing-messages', title: 'Scenario messages', owner: '.', subject,
  width: 900, height: 525, presentation: true,
  nodes: [
   { element: sender, x: 110, y: 120, width: 240, height: 145 },
   { element: receiver, x: 520, y: 240, width: 240, height: 145 },
  ],
  edges: [],
 }
 const layout = await page.request.put(`${model}/views`, { data: { version: 2, views: [view] }, headers: { 'If-Match': revision } })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const readyToolbar = diagramAuthoringToolbar(page)
 const relationshipCommand = async (target, command) => {
  await readyToolbar.waitFor()
  await target.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('ArrowRight')
  await page.getByRole('menuitem', { name: command, exact: true }).click()
 }
 const choose = async (dialog, label, query) => {
  const field = dialog.getByRole('combobox', { name: label, exact: true })
  await field.fill(query)
  await dialog.getByRole('option', { name: new RegExp(query) }).click()
 }
 const submit = async (dialog, label, method) => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === url && item.request().method() === method),
   dialog.getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return response.json()
 }

 await views.selectOption({ label: view.title })
 const participant = diagram.locator('.react-flow__node').filter({ has: page.locator(`[data-view-key="${sender}"]`) })
 await relationshipCommand(participant, 'Add message…')
 const dialog = page.getByRole('dialog', { name: 'Add message', exact: true })
 assert.match(await dialog.getByRole('combobox', { name: 'Sender event' }).inputValue(), /sender::sent$/)
 await choose(dialog, 'Payload item definition', 'Command')
 const targetField = dialog.getByRole('combobox', { name: 'Receiver event', exact: true })
 await targetField.fill('sent')
 assert.equal(await dialog.getByRole('option', { name: /sent/ }).count(), 0)
 assert.equal(await dialog.getByRole('button', { name: 'Create relationship', exact: true }).isEnabled(), false)
 await choose(dialog, 'Receiver event', 'arrived')
 const authored = await submit(dialog, 'Create relationship', 'POST')
 const relation = authored.model.elements.find(item => item.id === authored.addedElementId)
 assert.deepEqual([relation.kind, relation.typeId, relation.sourceId, relation.targetId, relation.sourceNodeId, relation.targetNodeId],
  ['message', 'MessageTransfer::Command', `${sender}::sent`, `${receiver}::arrived`, sender, receiver])
 assert.match(authored.content, /message myMessage1 of MessageTransfer::Command from sender\.sent to receiver\.arrived;/)
 const relationshipEdge = diagram.locator(`.react-flow__edge[data-id="${relation.id}"]`)
 const edge = relationshipEdge.locator('.diagram-relationship[data-kind="message"] .relationship-line')
 await edge.waitForFunction(path => /^url\(.+-dependency["']?\)$/.test(getComputedStyle(path).markerEnd),
  undefined, { timeout: 30_000 })
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 await relationshipCommand(relationshipEdge, 'Edit endpoints…')
 const editor = page.getByRole('complementary', { name: 'Element properties', exact: true })
  .getByRole('region', { name: 'Edit relationship endpoints', exact: true })
 assert.equal(await editor.getByRole('combobox', { name: 'Payload item definition' }).isDisabled(), true)
 await choose(editor, 'Receiver event', 'queued')
 const amended = await submit(editor, 'Apply endpoints', 'PATCH')
 const updated = amended.model.elements.find(item => item.id === relation.id)
 assert.equal(updated?.typeId, relation.typeId)
 assert.equal(updated?.targetId, `${receiver}::queued`)
 assert.equal(amended.content, authored.content.replace('to receiver.arrived;', 'to receiver.queued;'))
 await page.reload()
 await edge.waitFor({ state: 'attached' })
 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 const exported = await svg.text()
 assert.match(exported, /data-kind="message"/)
 assert.match(exported, /of MessageTransfer::Command/)

 await views.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption(subject)
 await page.getByLabel('Diagram projection', { exact: true }).selectOption('interconnection')
 await edge.waitFor({ state: 'attached' })
 await assertAuthoringNativeValidation(page, model, [name])
}

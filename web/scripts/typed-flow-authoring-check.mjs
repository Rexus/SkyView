import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'TypedFlow.sysml'
const subject = 'TypedTransfer::rig'
const from = `${subject}::sender`
const to = `${subject}::receiver`
const source = `package TypedTransfer {
    item def Telemetry;
    item def Command;
    port def Transmit {
        out item sample : Telemetry;
    }
    port def Receive {
        in item incoming : Telemetry;
        in item backup : Telemetry;
        in item invalidPayload : Command;
    }
    part rig {
        part sender { port link : Transmit; }
        part receiver { port link : Receive; }
    }
}
`

export async function verifyTypedFlowAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Typed flow authoring fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = {
  id: 'typed-flow', title: 'Typed flow layout', owner: '.', subject,
  width: 900, height: 525, presentation: true,
  nodes: [
   { element: from, x: 110, y: 120, width: 240, height: 145 },
   { element: to, x: 520, y: 240, width: 240, height: 145 },
  ],
  edges: [],
 }
 const layout = await page.request.put(`${model}/views`, { data: { version: 2, views: [view] }, headers: { 'If-Match': revision } })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const readyToolbar = diagramAuthoringToolbar(page)
 const node = diagram.locator(`[data-view-key="${from}"]`)
 await readyToolbar.waitFor()
 await node.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
 await page.getByRole('menuitem', { name: 'Add typed flow…', exact: true }).click()

 const dialog = page.getByRole('dialog', { name: /typed flow/i })
 const sourceField = dialog.getByRole('combobox', { name: 'Source', exact: true })
 await sourceField.fill('sample')
 await dialog.getByRole('option', { name: /sample/i }).waitFor()
 await sourceField.press('ArrowDown')
 await sourceField.press('Enter')
 const targetField = dialog.getByRole('combobox', { name: 'Target', exact: true })
 await targetField.fill('invalidPayload')
 assert.equal(await dialog.getByRole('option', { name: /invalidPayload/i }).count(), 0)
 assert.equal(await dialog.getByRole('button', { name: 'Create relationship', exact: true }).isEnabled(), false)
 await targetField.fill('incoming')
 await dialog.getByRole('option', { name: /incoming/i }).waitFor()
 await targetField.press('ArrowDown')
 await targetField.press('Enter')
 const [authoring] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
  dialog.getByRole('button', { name: 'Create relationship', exact: true }).click(),
 ])
 assert.ok(authoring.ok(), await authoring.text())
 const result = await authoring.json()
 const relation = result.model.elements.find(item => item.id === result.addedElementId)
 assert.deepEqual([relation.kind, relation.parentId, relation.sourceNodeId, relation.targetNodeId], ['flow', subject, from, to])
 assert.deepEqual([relation.sourcePortId, relation.targetPortId], [`${from}::link`, `${to}::link`])
 assert.match(result.content, /flow\s+[\w]+\s+of\s+(?:TypedTransfer::)?Telemetry\s+from\s+sender\.link\.sample\s+to\s+receiver\.link\.incoming;/)
 const relationship = diagram.locator(`.react-flow__edge[data-id="${relation.id}"]`)
 const edge = relationship.locator('.diagram-relationship[data-kind="flow"] .relationship-line')
 await edge.waitForFunction(path => /^url\(.+-flow["']?\)$/.test(getComputedStyle(path).markerEnd),
  undefined, { timeout: 30_000 })
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 await readyToolbar.waitFor()
 await relationship.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('ArrowRight')
 await page.getByRole('menuitem', { name: 'Edit endpoints…', exact: true }).click()
 const editor = page.getByRole('complementary', { name: 'Element properties', exact: true })
  .getByRole('region', { name: 'Edit relationship endpoints', exact: true })
 const newTarget = editor.getByRole('combobox', { name: 'Target', exact: true })
 await newTarget.fill('backup')
 await editor.getByRole('option', { name: /backup/i }).click()
 const [edited] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'PATCH'),
  editor.getByRole('button', { name: 'Apply endpoints', exact: true }).click(),
 ])
 assert.ok(edited.ok(), await edited.text())
 const updated = await edited.json()
 const updatedRelation = updated.model.elements.find(item => item.id === relation.id)
 assert.equal(updatedRelation?.typeId, relation.typeId)
 assert.equal(updatedRelation?.targetPortId, relation.targetPortId)
 assert.equal(updated.content, result.content.replace('to receiver.link.incoming;', 'to receiver.link.backup;'))
 await page.reload()
 await edge.waitFor({ state: 'attached' })
 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 const exported = await svg.text()
 assert.match(exported, /data-kind="flow"/)
 assert.match(exported, /of TypedTransfer::Telemetry/)
 await assertAuthoringNativeValidation(page, model, [name])
}

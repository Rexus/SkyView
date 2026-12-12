import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'CoreRelationships.sysml'
const rig = 'CoreRelationships::rig'
const send = `${rig}::sender`
const receive = `${rig}::receiver`
const sequence = 'CoreRelationships::Execute'
const prepare = `${sequence}::prepare`
const finish = `${sequence}::finish`
const source = `package CoreRelationships {
    item def Sample;
    port def Channel { out item sample : Sample; }
    part rig {
        part sender { port output : Channel; }
        part receiver { port input : ~Channel; port incompatible : Channel; }
    }
    action def Execute {
        action prepare;
        action finish;
        comment reviewNote about finish /* Review the output. */
    }
}
`

export async function verifyInterfaceAndSuccession(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Core relationship fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = { id: 'wiring', title: 'Interface wiring', owner: '.', subject: rig, presentation: true,
  width: 900, height: 525, nodes: [
   { element: send, x: 110, y: 170, width: 235, height: 160 },
   { element: receive, x: 530, y: 170, width: 235, height: 160 },
  ], edges: [] }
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
 const readyToolbar = diagramAuthoringToolbar(page)
 const relationships = async (target, label) => {
  await readyToolbar.waitFor()
  await target.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('ArrowRight')
  await page.getByRole('menuitem', { name: label, exact: true }).click()
 }
 const select = async (dialog, label, query) => {
  const field = dialog.getByRole('combobox', { name: label, exact: true })
  await field.fill(query)
  await dialog.getByRole('option', { name: new RegExp(query) }).click()
 }
 const addRelationship = async dialog => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
   dialog.getByRole('button', { name: 'Create relationship', exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  const result = await response.json()
  return { content: result.content, relation: result.model.elements.find(item => item.id === result.addedElementId) }
 }

 await views.selectOption({ label: view.title })
 await relationships(diagram.locator('.react-flow__node').filter({ has: page.locator(`[data-view-key="${send}"]`) }),
  'Add interface between ports…')
 const interconnect = page.getByRole('dialog', { name: /interface/i })
 const targetPort = interconnect.getByRole('combobox', { name: 'Target port', exact: true })
 await targetPort.fill('incompatible')
 assert.equal(await interconnect.getByRole('option', { name: /incompatible/ }).count(), 0)
 await select(interconnect, 'Target port', 'input')
 const inter = await addRelationship(interconnect)
 assert.deepEqual([inter.relation.kind, inter.relation.sourceId, inter.relation.targetId],
  ['interface', `${send}::output`, `${receive}::input`])
 assert.match(inter.content, /interface \w+ connect sender\.output to receiver\.input;/)
 await diagram.locator('.diagram-relationship[data-kind="interface"] .relationship-line').waitFor({ state: 'attached' })
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 assert.match(await svg.text(), /data-kind="interface"/)

 await views.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption(sequence)
 await page.getByLabel('Diagram projection', { exact: true }).selectOption({ label: 'Containment' })
 await relationships(diagram.locator(`.react-flow__node[data-id="${prepare}"]`), 'Add linear succession…')
 const order = page.getByRole('dialog', { name: 'Add linear succession', exact: true })
 await select(order, 'Target', 'finish')
 const authored = await addRelationship(order)
 assert.deepEqual([authored.relation.kind, authored.relation.parentId, authored.relation.sourceId, authored.relation.targetId],
  ['succession', sequence, prepare, finish])
 assert.match(authored.content, /succession \w+ first prepare then finish;/)
 await views.selectOption({ label: 'Action flow' })
 await diagram.locator('.diagram-relationship[data-kind="succession"] .relationship-line').waitFor({ state: 'attached' })
 await assertAuthoringNativeValidation(page, model, [name])
}

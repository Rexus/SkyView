import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'AnnotationModel.sysml'
const subject = 'AnnotationProbe'
const part = `${subject}::controller`
const source = `package ${subject} {\n    part controller;\n}\n`

export async function verifyAnnotationAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Source annotation fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = {
  id: 'annotations', title: 'Annotation layout', owner: '.', subject,
  width: 900, height: 525, presentation: true,
  nodes: [{ element: part, x: 180, y: 170, width: 240, height: 145 }], edges: [],
 }
 const layout = await page.request.put(`${model}/views`, { data: { version: 2, views: [view] }, headers: { 'If-Match': revision } })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const controller = diagram.locator(`[data-view-key="${part}"]`)
 await controller.waitFor()
 await diagram.getByRole('button', { name: 'Review diagram changes', exact: true }).press('Enter')
 const review = diagram.getByRole('region', { name: 'Diagram change review' })
 const readyToolbar = diagramAuthoringToolbar(page)
 const openAnnotations = async openMenu => {
  await readyToolbar.waitFor()
  await openMenu()
  await page.getByRole('menuitem', { name: 'Annotations', exact: true }).press('ArrowRight')
 }
 const create = async label => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
   page.getByRole('menuitem', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  const result = await response.json()
  return result.model.elements.find(item => item.id === result.addedElementId)
 }
 await openAnnotations(() => controller.click({ button: 'right' }))
 const comment = await create('Add SysML comment about this element')
 assert.equal(comment.kind, 'comment')
 assert.deepEqual(comment.annotation.targets.map(target => target.id), [part])
 const card = diagram.locator(`[data-view-key="${comment.id}"]`)
 await card.waitFor()
 await review.getByRole('button', { name: 'Reset saved review baseline', exact: true }).click()
 await card.click()
 const toggleProperties = page.getByRole('button', { name: 'Element properties', exact: true })
 const properties = page.locator('.inspector')
 if (!await properties.isVisible()) await toggleProperties.click()
 const commentEditor = properties.getByLabel('Comment text', { exact: true })
 await commentEditor.getByRole('button', { name: 'Code', exact: true }).click()
 await commentEditor.getByLabel('Comment text Markdown', { exact: true }).fill('Confirm the controller handoff.')
 const [edited] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'PATCH'),
  properties.getByRole('button', { name: 'Save', exact: true }).click(),
 ])
 assert.ok(edited.ok(), await edited.text())
 const updated = (await edited.json()).model.elements.find(item => item.id === comment.id)
 assert.equal(updated.annotation.text, 'Confirm the controller handoff.')
 assert.deepEqual(updated.annotation.targets.map(target => target.id), [part])
 await review.getByText('Saved since review baseline (1)', { exact: true }).waitFor()
 await card.locator('[aria-label^="Modified since the saved review baseline"]').waitFor()

 const pane = diagram.locator('.react-flow__pane')
 await openAnnotations(() => pane.click({ button: 'right', position: { x: 35, y: 140 } }))
 const marker = await create('Add metadata definition')
 assert.equal(marker.kind, 'metadata')
 assert.equal(marker.isDef, true)
 await diagram.locator(`[data-view-key="${marker.id}"]`).waitFor()
 const controllerNode = diagram.locator('.react-flow__node').filter({ has: page.locator(`[data-view-key="${part}"]`) })
 await openAnnotations(() => controllerNode.press('Shift+F10'))
 const applied = await create(`Apply metadata: ${marker.name}`)
 assert.equal(applied.kind, 'metadata')
 assert.equal(applied.typeId, marker.id)
 assert.deepEqual(applied.annotation.targets.map(target => target.id), [part])
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 await page.reload()
 await card.waitFor()
 const savedSource = await (await page.request.get(`${model}/download`)).text()
 assert.match(savedSource, /comment\s+\w+\s+about\s+controller\s+\/\*\s*Confirm the controller handoff\./)
 assert.match(savedSource, /metadata\s+\w+\s*:\s*(?:AnnotationProbe::)?\w+\s+about\s+controller;/)
 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 assert.ok((await svg.text()).includes(comment.name), 'the saved SVG retains the native comment')
 await assertAuthoringNativeValidation(page, model, [name])
}

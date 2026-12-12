import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

export async function verifyRelationshipAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Graphical relationship fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/Assembly.sysml`
 const needs = `${files}/Needs.sysml`
 const source = 'package Assembly {\n    part rig { part controller; part backup; }\n}\n'
 for (const [name, content] of [['Assembly.sysml', source], ['Needs.sysml', 'package Needs { requirement ready; }\n']]) {
  const created = await page.request.post(files, { data: { name, content } })
  assert.equal(created.status(), 201, await created.text())
 }
 const part = 'Assembly::rig::controller'
 const backup = 'Assembly::rig::backup'
 const requirement = 'Needs::ready'
 const requirementViewKey = `file:Needs.sysml#${requirement}`
 const view = {
  id: 'release-evidence', title: 'Release evidence', owner: '.', subject: 'Assembly::rig',
  width: 900, height: 540, presentation: true,
  nodes: [
   { element: part, x: 120, y: 145, width: 225, height: 125 },
   { element: requirementViewKey, x: 520, y: 145, width: 225, height: 125 },
   { element: backup, x: 120, y: 320, width: 225, height: 125 },
  ],
  edges: [],
 }
 const { revision } = await (await page.request.get(model)).json()
 const layout = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [{ ...view, nodes: view.nodes.filter(box => box.element !== requirementViewKey) }] },
  headers: { 'If-Match': revision },
 })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: 'Assembly.sysml' })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const viewPicker = page.getByLabel('Diagram view', { exact: true })
 await viewPicker.selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const readyToolbar = diagramAuthoringToolbar(page)
 const node = diagram.locator(`[data-view-key="${part}"]`)
 await node.waitFor()
 const requirementNode = diagram.locator(`[data-view-key="${requirementViewKey}"]`)
 assert.equal(await requirementNode.count(), 0)

 await readyToolbar.waitFor()
 await node.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Delete from model…', exact: true }).click()
 const deletion = page.getByRole('dialog', { name: 'Delete element', exact: true })
 await deletion.getByText('Release evidence', { exact: false }).waitFor()
 assert.equal(await deletion.getByRole('button', { name: 'Delete element', exact: true }).isEnabled(), false)
 await deletion.getByRole('button', { name: 'Cancel', exact: true }).click()

 const openSatisfaction = async () => {
  const focusable = diagram.locator('.react-flow__node').filter({ has: page.locator(`[data-view-key="${part}"]`) })
  await readyToolbar.waitFor()
  await focusable.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Satisfies requirement…', exact: true }).click()
 }
 await openSatisfaction()
 const dialog = page.getByRole('dialog', { name: 'Add satisfaction link', exact: true })
 assert.equal(await dialog.getByRole('combobox', { name: 'Satisfied by', exact: true }).inputValue(), part)
 const target = dialog.getByRole('combobox', { name: 'Requirement', exact: true })
 await target.fill('Needs')
 await dialog.getByRole('option').filter({ hasText: 'Needs.sysml' }).waitFor()
 await target.press('ArrowDown')
 await target.press('Enter')
 assert.equal(await target.inputValue(), requirement)
 const exposure = dialog.getByRole('checkbox', { name: 'Show missing endpoints in this view', exact: true })
 assert.equal(await exposure.isChecked(), false)
 await exposure.press('Space')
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
 await requirementNode.waitFor()
 const replayCreation = async label => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === model && item.request().method() === 'PUT'),
   page.locator('.diagram-toolbar').getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return response.json()
 }
 assert.equal((await replayCreation('Undo')).content, source)
 await line.waitFor({ state: 'detached' })
 await requirementNode.waitFor({ state: 'detached' })
 assert.equal((await replayCreation('Redo')).content, savedSource)
 await assertConnector()
 await requirementNode.waitFor()
 const [savedView] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(savedView.ok(), await savedView.text())
 const persistedView = await page.request.get(`${model}/views`)
 assert.ok(persistedView.ok(), await persistedView.text())
 assert.ok((await persistedView.json()).views[0].nodes.some(box => box.element === requirementViewKey))
 await page.reload()
 await assertConnector()
 await requirementNode.waitFor()

 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 const diagramSVG = await svg.text()
 assert.match(diagramSVG, /data-kind="satisfy"/)
 assert.ok(diagramSVG.includes(`data-model="${requirementViewKey}"`))
 assert.ok(diagramSVG.includes(`data-to="${requirementViewKey}"`))
 const edge = diagram.locator(`.react-flow__edge[data-id="${relation.id}"]`)
 const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
 const endpointEditor = properties.getByRole('region', { name: 'Edit relationship endpoints', exact: true })
 const editEndpointsFromContext = async () => {
  await readyToolbar.waitFor()
  await edge.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Edit endpoints…', exact: true }).press('Enter')
  await endpointEditor.waitFor()
  assert.equal(await page.getByRole('dialog', { name: 'Edit relationship endpoints', exact: true }).count(), 0)
  return endpointEditor
 }
 const editEndpointsInProperties = async () => {
  const point = await line.evaluate(path => {
   const midpoint = path.getPointAtLength(path.getTotalLength() / 2).matrixTransform(path.getScreenCTM())
   return { x: midpoint.x, y: midpoint.y }
  })
  await page.mouse.click(point.x, point.y)
  if (!await properties.isVisible()) await page.getByRole('button', { name: 'Element properties', exact: true }).click()
  await properties.getByRole('button', { name: 'Edit endpoints…', exact: true }).press('Enter')
  return endpointEditor
 }
 const setSatisfier = async editor => {
  const field = editor.getByRole('combobox', { name: 'Satisfied by', exact: true })
  await field.fill('backup')
  await field.press('ArrowDown')
  await field.press('Enter')
  assert.equal(await field.inputValue(), backup)
 }
 const saveEndpoints = editor => editor.getByRole('button', { name: 'Apply endpoints', exact: true }).click()
 const selection = async file => {
  const response = await page.request.get(`${file}/views`)
  assert.ok(response.ok())
  return response.text()
 }
 const readSource = async () => (await page.request.get(`${model}/download`)).text()
 const snapshot = async () => Promise.all([readSource(), selection(model), selection(needs)])
 const updateViews = async (file, config) => {
  const { revision: currentRevision } = await (await page.request.get(file)).json()
  const response = await page.request.put(`${file}/views`, { data: config, headers: { 'If-Match': currentRevision } })
  assert.ok(response.ok(), await response.text())
 }
 const replay = async (direction, expected, toolbar = '.diagram-toolbar') => {
  const button = page.locator(toolbar).getByRole('button', { name: direction === 'undo' ? 'Undo' : 'Redo', exact: true })
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/project-edit/replay` && item.request().method() === 'POST'),
   button.click(),
  ])
  assert.ok(response.ok(), await response.text())
  assert.equal(response.request().postDataJSON().direction, direction)
  assert.deepEqual((await response.json()).affectedViewFiles.sort(), ['Assembly.sysml', 'Needs.sysml'])
  assert.deepEqual(await snapshot(), expected, `one ${direction} restores source and both saved view files exactly`)
 }
 const exportViews = async () => {
  const output = []
  for (const address of [`${model}/views/${view.id}`, `${needs}/views/second-evidence`]) {
   const response = await page.request.get(address)
   assert.ok(response.ok(), await response.text())
   output.push(await response.text())
  }
  return output
 }
 const drawsSatisfaction = svg => /<g\b[^>]*\bdata-kind="satisfy"/.test(svg)

 const primary = JSON.parse(await selection(model))
 const savedEdge = primary.views[0].edges[0]
 const manualEdge = {
  ...savedEdge, routeMoved: true, labelMoved: true,
  points: [[345, 225], [402, 225], [402, 198], [520, 198]], label: [425, 235],
 }
 const second = { ...view, id: 'second-evidence', title: 'Second saved diagram', subject: 'Needs',
  nodes: view.nodes.filter(node => node.element !== backup), edges: [manualEdge] }
 await updateViews(needs, { version: 2, views: [second] })
 const blockedBaseline = await snapshot()

 let retarget = await editEndpointsFromContext()
 await setSatisfier(retarget)
 await saveEndpoints(retarget)
 await retarget.getByRole('alert').filter({ hasText: 'Second saved diagram' }).waitFor()
 assert.deepEqual(await snapshot(), blockedBaseline, 'one incompatible saved view blocks the entire retarget')
 await retarget.getByRole('button', { name: 'Cancel', exact: true }).press('Escape')
 await retarget.waitFor({ state: 'detached' })

 await updateViews(needs, { version: 2, views: [{ ...second, nodes: view.nodes }] })
 const retargetBaseline = await snapshot()
 const originalSVGs = await exportViews()
 const originalRoute = await line.getAttribute('d')
 retarget = await editEndpointsInProperties()
 await setSatisfier(retarget)
 await retarget.getByRole('button', { name: 'Cancel', exact: true }).press('Enter')
 await retarget.waitFor({ state: 'detached' })
 assert.deepEqual(await snapshot(), retargetBaseline, 'canceling an endpoint draft leaves source and saved diagrams unchanged')
 retarget = await editEndpointsInProperties()
 assert.equal(await page.getByRole('dialog', { name: 'Edit relationship endpoints', exact: true }).count(), 0)
 await setSatisfier(retarget)
 const [retargeted] = await Promise.all([
  page.waitForResponse(item => item.url().startsWith(`${model}/relationship`) && item.request().method() === 'PATCH'),
  saveEndpoints(retarget),
 ])
 assert.ok(retargeted.ok(), await retargeted.text())
 const changed = await retargeted.json()
 assert.equal(changed.model.elements.find(item => item.id === relation.id).satisfierId, backup)
 assert.equal(changed.content, savedSource.replace('satisfy Needs::ready by controller;', 'satisfy Needs::ready by backup;'))
 assert.ok(changed.projectEditToken)
 assert.deepEqual(changed.affectedViewFiles.sort(), ['Assembly.sysml', 'Needs.sysml'])
 await assertConnector()
 await page.waitForFunction(previous => {
  const route = document.querySelector('.react-flow__edge path.relationship-line')?.getAttribute('d')
  return route && route !== previous
 }, originalRoute)
 const retargetedRoute = await line.getAttribute('d')
 const retargetResult = await snapshot()
 assert.equal(JSON.parse(retargetResult[1]).views[0].edges[0].from, backup)
 const changedManual = JSON.parse(retargetResult[2]).views[0].edges[0]
 assert.equal(changedManual.from, backup)
 assert.equal(changedManual.to, requirementViewKey)
 assert.deepEqual(changedManual.points, [[345, 382.5], [402, 382.5], [402, 198], [520, 198]])
 assert.deepEqual(changedManual.label, [408, 296.75])
 assert.equal(changedManual.routeMoved && changedManual.labelMoved, true)
 const retargetSVGs = await exportViews()
 assert.ok(retargetSVGs.every((svg, index) => drawsSatisfaction(svg) && svg !== originalSVGs[index]))
 await replay('undo', retargetBaseline)
 await page.waitForFunction(expected => document.querySelector('.react-flow__edge path.relationship-line')?.getAttribute('d') === expected, originalRoute)
 assert.deepEqual(await exportViews(), originalSVGs)
 await replay('redo', retargetResult)
 await page.waitForFunction(expected => document.querySelector('.react-flow__edge path.relationship-line')?.getAttribute('d') === expected, retargetedRoute)
 assert.deepEqual(await exportViews(), retargetSVGs)
 await page.reload()
 await assertConnector()
 assert.deepEqual(await exportViews(), retargetSVGs, 'reopened diagrams export the retargeted layouts')
 await assertAuthoringNativeValidation(page, model, ['Assembly.sysml', 'Needs.sysml'])

 await readyToolbar.waitFor()
 await edge.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Omit from this view', exact: true }).click()
 await edge.waitFor({ state: 'detached' })
 const [omitted] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
  page.getByRole('button', { name: 'Save views', exact: true }).click(),
 ])
 assert.ok(omitted.ok(), await omitted.text())
 const secondOmission = JSON.parse(retargetResult[2])
 secondOmission.views[0].omittedEdges = secondOmission.views[0].edges
 secondOmission.views[0].edges = []
 await updateViews(needs, secondOmission)
 const deleteBaseline = await snapshot()
 assert.ok(deleteBaseline.slice(1).every(bytes => JSON.parse(bytes).views[0].omittedEdges.length === 1))
 const omittedSVGs = await exportViews()
 assert.ok(omittedSVGs.every(svg => !drawsSatisfaction(svg)))

 await page.getByRole('button', { name: 'Grid', exact: true }).click()
 const relationshipRow = page.getByRole('row').filter({ hasText: 'Needs::ready by backup' })
 await relationshipRow.hover()
 await relationshipRow.getByRole('button', { name: 'Delete element', exact: true }).click()
 const confirmDelete = page.getByRole('dialog', { name: 'Delete element', exact: true })
 await confirmDelete.getByText('This also clears 2 saved-view omissions for this relationship.', { exact: true }).waitFor()
 const [deleted] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/element?id=${encodeURIComponent(relation.id)}` && item.request().method() === 'DELETE'),
  confirmDelete.getByRole('button', { name: 'Delete element', exact: true }).click(),
 ])
 assert.ok(deleted.ok(), await deleted.text())
 const removed = await deleted.json()
 assert.ok(removed.projectEditToken)
 assert.deepEqual(removed.affectedViewFiles.sort(), ['Assembly.sysml', 'Needs.sysml'])
 assert.ok(!removed.model.elements.some(item => item.id === relation.id))
 await relationshipRow.waitFor({ state: 'detached' })
 const deleteResult = await snapshot()
 assert.ok(deleteResult.slice(1).every(bytes => !JSON.parse(bytes).views[0].omittedEdges?.length))
 await replay('undo', deleteBaseline, '.grid-toolbar')
 await relationshipRow.waitFor()
 assert.deepEqual(await exportViews(), omittedSVGs, 'undo restores the originally omitted presentation')
 await replay('redo', deleteResult, '.grid-toolbar')
 await relationshipRow.waitFor({ state: 'detached' })
 await page.reload()
 await page.getByRole('button', { name: 'Diagram', exact: true }).click()
 await viewPicker.selectOption({ label: view.title })
 await node.waitFor()
 await edge.waitFor({ state: 'detached' })
 assert.deepEqual(await snapshot(), deleteResult)
 assert.ok((await exportViews()).every(svg => !drawsSatisfaction(svg)), 'reopened SVGs omit the deleted relationship')
}

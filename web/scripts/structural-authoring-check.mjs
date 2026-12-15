import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'StructuralAuthoring.sysml'
const subject = 'StructureProbe::rig'
const device = `${subject}::device`
const source = `package StructureProbe {
    port def Signal;
    part def Device;
    part rig {
        part device : Device;
    }
}
`

export async function verifyStructuralAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Structural authoring fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const model = `${files}/${name}`
 const original = {
  id: 'structure', title: 'Rig structure', owner: '.', subject, presentation: true, width: 900, height: 520,
  nodes: [{ element: device, x: 120, y: 120, width: 300, height: 250 }],
  edges: [],
 }
 const { revision } = await (await page.request.get(model)).json()
 const view = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [original] }, headers: { 'If-Match': revision },
 })
 assert.ok(view.ok(), await view.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: 'StructureProbe' })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const toolbar = page.getByLabel('Add model element', { exact: true })
 const readyToolbar = diagramAuthoringToolbar(page)
 const openCreationMenu = async (group = 'Structure') => {
  await readyToolbar.waitFor()
  await readyToolbar.press('Enter')
  const category = readyToolbar.locator('..').getByText(group, { exact: true })
  if (await category.getAttribute('aria-expanded') !== 'true') await category.press('Enter')
 }
 const openCanvasCategory = async (group = 'Structure') => {
  const category = page.getByRole('menuitem', { name: group, exact: true })
  await category.press('ArrowRight')
  await category.and(page.locator('[aria-expanded="true"]')).waitFor()
 }
 const sourceText = async () => (await page.request.get(`${model}/download`)).text()
 const author = async (control, method = 'POST') => {
  const [result] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === method),
   control.click(),
  ])
  assert.ok(result.ok(), await result.text())
  return result.json()
 }
 const assertCreated = (result, kind, isDef, parentId) => {
  const added = result.model.elements.find(item => item.id === result.addedElementId)
  assert.ok(added, 'creation returns the native declaration')
  assert.deepEqual([added.kind, added.isDef, added.parentId], [kind, isDef, parentId])
  return added
 }

 await openCreationMenu()
 const item = assertCreated(await author(page.getByRole('button', { name: 'Add item definition', exact: true })),
  'item', true, 'StructureProbe')
 assert.equal(item.name, 'myItemDef1')
 const definition = diagram.locator('.react-flow__node[data-id="StructureProbe::Device"]')
 await readyToolbar.waitFor()
 await definition.focus()
 await definition.press('Shift+F10')
 await openCanvasCategory()
 const typed = assertCreated(await author(page.getByRole('menuitem', { name: 'Create typed part', exact: true })),
  'part', false, 'StructureProbe')
 assert.equal(typed.typeId, 'StructureProbe::Device')
 await readyToolbar.waitFor()
 await diagram.locator('.react-flow__pane').click({ button: 'right', position: { x: 16, y: 16 } })
 await openCanvasCategory('Requirements')
 const requirement = assertCreated(await author(page.getByRole('menuitem', { name: 'Add requirement', exact: true })),
  'requirement', false, 'StructureProbe')
 assert.equal(requirement.name, 'myRequirement1')

 await views.selectOption({ label: original.title })
 const card = diagram.locator(`[data-view-key="${device}"]`)
 await card.waitFor()
 const theme = page.getByRole('button', { name: 'Toggle theme', exact: true })
 if (await page.locator('html').getAttribute('data-theme') !== 'dark') await theme.click()
 assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark')
 await readyToolbar.waitFor()
 await card.click({ button: 'right' })
 await openCanvasCategory()
 const attribute = assertCreated(await author(page.getByRole('menuitem', { name: 'Add attribute', exact: true })),
  'attribute', false, device)
 await card.getByText(attribute.name, { exact: false }).waitFor()
 await readyToolbar.waitFor()
 await card.click({ button: 'right' })
 await openCanvasCategory()
 const port = assertCreated(await author(page.getByRole('menuitem', { name: 'Add port', exact: true })),
  'port', false, device)
 await card.getByText(port.name, { exact: false }).waitFor()
 const unedited = await sourceText()
 const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
 const toggleProperties = page.getByRole('button', { name: 'Element properties', exact: true })
 if (!await properties.isVisible()) await toggleProperties.click()
 const type = properties.getByLabel('Type', { exact: true })
 await type.fill('Signal')
 const compatible = page.getByRole('option').filter({ hasText: /Signal/ }).first()
 await compatible.waitFor()
 await compatible.click()
 await properties.getByRole('textbox', { name: 'Multiplicity', exact: true }).fill('0..*')
 const doc = properties.getByLabel('Documentation', { exact: true })
 await doc.getByRole('button', { name: 'Code', exact: true }).click()
 await doc.getByLabel('Documentation Markdown').fill('Routes through the fixture.')
 await doc.getByRole('button', { name: 'Preview', exact: true }).click()
 await doc.getByRole('paragraph').filter({ hasText: 'Routes through the fixture.' }).waitFor()
 await author(properties.getByRole('button', { name: 'Save', exact: true }), 'PATCH')
 const edited = await sourceText()
 const declaration = /port myPort1\b[^;{}]*/.exec(edited)?.[0]
 assert.ok(declaration)
 assert.match(declaration, /\bSignal\b/)
 assert.match(declaration, /\[0\.\.\*\]/)
 assert.match(edited, /doc \/\*\s*Routes through the fixture\.\s*\*\//)

 const diagramTools = page.locator('.diagram-toolbar')
 const undo = diagramTools.getByRole('button', { name: 'Undo', exact: true })
 const redo = diagramTools.getByRole('button', { name: 'Redo', exact: true })
 const restore = async (button, expected, projectEdit = false) => {
  const response = page.waitForResponse(item => item.url() === (projectEdit ? `${model}/project-edit/replay` : model) &&
   item.request().method() === (projectEdit ? 'POST' : 'PUT'))
  await button.click()
  assert.ok((await response).ok())
  assert.equal(await sourceText(), expected)
 }
 await restore(undo, unedited)
 await restore(redo, edited)
 await card.getByText('Signal', { exact: false }).waitFor()

 // The toolbar uses the saved view's creation transaction, including placement.
 await openCreationMenu()
 const savedItem = assertCreated(await author(page.getByRole('button', { name: 'Add item', exact: true })),
  'item', false, subject)
 const itemCard = diagram.locator(`[data-view-key="${savedItem.id}"]`)
 await itemCard.waitFor()
 const saveViews = page.getByRole('button', { name: 'Save views', exact: true })
 const saveLayout = async () => {
  const response = page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT')
  await saveViews.click()
  assert.ok((await response).ok())
 }
 await saveLayout()
 await page.reload()
 await itemCard.waitFor()
 const beforeOmit = await sourceText()
 await readyToolbar.waitFor()
 await itemCard.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Remove from this view', exact: true }).click()
 await itemCard.waitFor({ state: 'detached' })
 await saveLayout()
 assert.equal(await sourceText(), beforeOmit, 'view removal changes only presentation')

 const elementPicker = page.getByRole('dialog', { name: 'Add existing element', exact: true })
 await page.getByLabel('View content', { exact: true }).press('Enter')
 await page.getByRole('button', { name: 'Add existing element', exact: true }).click()
 await elementPicker.waitFor()
 await page.keyboard.press('Escape')
 await elementPicker.waitFor({ state: 'hidden' })
 await readyToolbar.waitFor()
 await diagram.locator('.react-flow__pane').click({ button: 'right', position: { x: 16, y: 16 } })
 await page.getByRole('menuitem', { name: 'Add existing element', exact: true }).click()
 await elementPicker.getByLabel('Filter elements').fill(savedItem.name)
 const savedItemOption = elementPicker.getByRole('option').filter({ hasText: savedItem.qname })
 await elementPicker.getByLabel('Elements', { exact: true }).selectOption(await savedItemOption.getAttribute('value'))
 await elementPicker.getByRole('button', { name: 'Add to view', exact: true }).click()
 const exposedItemCard = diagram.locator('.react-flow__node').filter({ has: page.getByText(savedItem.name, { exact: true }) })
 await exposedItemCard.waitFor()
 assert.equal(await sourceText(), beforeOmit, 'exposing an existing declaration preserves SysML')
 await readyToolbar.waitFor()
 await exposedItemCard.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Remove from this view', exact: true }).click()
 await exposedItemCard.waitFor({ state: 'detached' })

 await readyToolbar.waitFor()
 await card.click({ button: 'right' })
 await openCanvasCategory('Requirements')
 const compound = await author(page.getByRole('menuitem', { name: 'Create requirement satisfied by this part', exact: true }))
 const linked = assertCreated(compound, 'requirement', false, subject)
 const satisfies = compound.model.elements.find(item => item.id === compound.addedRelationshipId)
 assert.deepEqual([satisfies?.sourceId, satisfies?.targetId], [device, linked.id])
 const linkedCard = diagram.locator(`[data-view-key="${linked.id}"]`)
 const linkedEdge = diagram.locator(`.react-flow__edge[data-id="${compound.addedRelationshipId}"]`)
 await linkedCard.waitFor()
 await linkedEdge.waitFor({ state: 'attached' })
 assert.notEqual(await linkedEdge.locator('.relationship-line').evaluate(path => getComputedStyle(path).stroke), 'none')
 await restore(undo, beforeOmit)
 await linkedCard.waitFor({ state: 'detached' })
 await linkedEdge.waitFor({ state: 'detached' })
 await restore(redo, compound.content)
 await linkedEdge.waitFor({ state: 'attached' })
 await saveLayout()
 const compoundConfig = await (await page.request.get(`${model}/views`)).json()
 const compoundView = compoundConfig.views.find(view => view.id === original.id)
 assert.deepEqual(compoundView.nodes.filter(node =>
  node.element === linked.id || node.element.endsWith('#' + linked.id)).map(node => node.element), [linked.id])
 assert.equal(compoundView.edges.filter(edge => edge.from === device && edge.to === linked.id).length, 1)
 await page.reload()
 await linkedCard.waitFor()
 await linkedEdge.waitFor({ state: 'attached' })

 const openRelationshipDeletion = async (edge, relationship) => {
  const impactURL = `${model}/element/delete-impact?id=${encodeURIComponent(relationship)}`
  await readyToolbar.waitFor()
  await edge.press('Shift+F10')
  const [preview] = await Promise.all([
   page.waitForResponse(item => item.url() === impactURL && item.request().method() === 'GET'),
   page.getByRole('menuitem', { name: 'Delete from model…', exact: true }).click(),
  ])
  assert.ok(preview.ok(), await preview.text())
  return {
   impact: await preview.json(),
   dialog: page.getByRole('dialog', { name: 'Delete element', exact: true }),
  }
 }
 const blocked = await openRelationshipDeletion(linkedEdge, satisfies.id)
 assert.equal(blocked.impact.ownedDeclarations, 0)
 assert.ok(blocked.impact.blockers.some(reason => reason.includes(original.title)))
 await blocked.dialog.getByRole('list', { name: 'Resolve before deleting' }).waitFor()
 assert.equal(await blocked.dialog.getByRole('button', { name: 'Delete element', exact: true }).isEnabled(), false)
 await blocked.dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
 assert.equal(await sourceText(), compound.content)

 const retainedLayout = await (await page.request.get(`${model}/views`)).text()

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption(subject)
 await page.getByLabel('Diagram projection').selectOption({ label: 'Interconnection' })
 await linkedEdge.waitFor({ state: 'attached' })
 await readyToolbar.waitFor()
 await diagram.locator('.react-flow__pane').click({ button: 'right', position: { x: 16, y: 16 } })
 await openCanvasCategory('Requirements')
 const localRequirement = await author(page.getByRole('menuitem', { name: 'Add requirement', exact: true }))
 const ready = assertCreated(localRequirement, 'requirement', false, subject)
 const localRequirementCard = diagram.locator(`[data-view-key="${ready.id}"]`)
 await localRequirementCard.waitFor()
 await readyToolbar.waitFor()
 await localRequirementCard.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
 await page.getByRole('menuitem', { name: 'Satisfied by…', exact: true }).click()
 const existingLinkDialog = page.getByRole('dialog', { name: 'Add satisfaction link', exact: true })
 assert.equal(await existingLinkDialog.getByRole('combobox', { name: 'Requirement', exact: true }).inputValue(), ready.qname)
 const existingSource = existingLinkDialog.getByRole('combobox', { name: 'Satisfied by', exact: true })
 await existingSource.fill('device')
 await existingSource.press('ArrowDown')
 await existingSource.press('Enter')
 assert.equal(await existingSource.inputValue(), device)
 const [attachedExisting] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
  existingLinkDialog.getByRole('button', { name: 'Create relationship', exact: true }).click(),
 ])
 assert.ok(attachedExisting.ok(), await attachedExisting.text())
 const withExisting = await attachedExisting.json()
 const existing = withExisting.model.elements.find(element => element.id === withExisting.addedElementId)
 assert.deepEqual([existing.kind, existing.parentId, existing.satisfierId, existing.requirementId],
  ['satisfy', subject, device, ready.id])
 const existingEdge = diagram.locator(`.react-flow__edge[data-id="${existing.id}"]`)
 await existingEdge.waitFor({ state: 'attached' })
 await assertAuthoringNativeValidation(page, model, [name])

 const allowed = await openRelationshipDeletion(existingEdge, existing.id)
 assert.deepEqual(allowed.impact, { ownedDeclarations: 0, blockers: [] })
 const [removedRelationship] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/element?id=${encodeURIComponent(existing.id)}` &&
   item.request().method() === 'DELETE'),
  allowed.dialog.getByRole('button', { name: 'Delete element', exact: true }).click(),
 ])
 assert.ok(removedRelationship.ok(), await removedRelationship.text())
 const removed = await removedRelationship.json()
 assert.ok(!removed.model.elements.some(element => element.id === existing.id))
 assert.ok(removed.model.elements.some(element => element.id === satisfies.id))
 assert.ok(removed.model.elements.some(element => element.id === linked.id))
 assert.equal(await sourceText(), localRequirement.content,
  'deleting the relationship removes exactly its own declaration')
 assert.equal(await (await page.request.get(`${model}/views`)).text(), retainedLayout)
 await existingEdge.waitFor({ state: 'detached' })
 await assertAuthoringNativeValidation(page, model, [name])
 await restore(undo, withExisting.content, true)
 await existingEdge.waitFor({ state: 'attached' })
 assert.equal(await (await page.request.get(`${model}/views`)).text(), retainedLayout)

 await page.getByLabel('Diagram projection').selectOption({ label: 'Containment' })
 await diagram.locator(`.react-flow__node[data-id="${savedItem.id}"]`).click()
 if (!await properties.isVisible()) await toggleProperties.click()
 const deleting = page.waitForResponse(item => item.url().startsWith(`${model}/element?id=`) &&
  item.request().method() === 'DELETE')
 await properties.getByRole('button', { name: 'Delete element', exact: true }).click()
 await page.getByRole('dialog').getByRole('button', { name: 'Delete element', exact: true }).click()
 assert.ok((await deleting).ok())
 assert.doesNotMatch(await sourceText(), new RegExp(`\\bitem ${savedItem.name}\\b`))
 await restore(undo, withExisting.content)

 await readyToolbar.waitFor()
 const drop = page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST')
 await toolbar.dragTo(diagram.locator('.react-flow__pane'), { targetPosition: { x: 40, y: 120 } })
 const dropped = await drop
 assert.ok(dropped.ok(), await dropped.text())
 const droppedPart = assertCreated(await dropped.json(), 'part', false, subject)
 const droppedCard = diagram.locator(`.react-flow__node[data-id="${droppedPart.id}"]`)
 await droppedCard.waitFor()
 await page.getByRole('button', { name: 'Split', exact: true }).click()
 await droppedCard.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Show in Code', exact: true }).click()
 const code = page.getByRole('region', { name: 'Model source' })
 await code.locator('.cm-activeLine.cm-line').filter({ hasText: `part ${droppedPart.name};` }).waitFor()

 const example = new URL(base)
 example.search = new URLSearchParams({
  workspace: 'examples', project: 'example-inverted-pendulum', file: 'models/InvertedPendulum.sysml',
 })
 await page.goto(example.href)
 await views.selectOption({ label: 'System overall' })
 await diagram.locator('.native-diagram-node:not(.annotation)').first().waitFor()
 assert.equal(await toolbar.count(), 0, 'read-only examples omit the creation palette')
}

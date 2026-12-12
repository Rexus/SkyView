import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

const name = 'Derivation.sysml'
const subject = 'Design'
const original = `${subject}::systemGoal`
const derived = `${subject}::moduleGoal`
const refined = `${subject}::refinedGoal`
const source = `package Design {
    requirement systemGoal;
    requirement moduleGoal;
    requirement refinedGoal;
    requirement def GoalDefinition;
}
`

export async function verifyDerivationAuthoring(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Requirement derivation fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const relationship = `${model}/relationship`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()

 const request = { kind: 'derivation', parent: subject, sourceId: original, targetId: derived }
 const missingRevision = await page.request.post(relationship, { data: request })
 assert.equal(missingRevision.status(), 409)
 const definitionEnd = await page.request.post(relationship, {
  data: { ...request, targetId: `${subject}::GoalDefinition` }, headers: { 'If-Match': revision },
 })
 assert.equal(definitionEnd.status(), 422)
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const picker = page.getByLabel('Diagram view', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const edge = diagram.locator('.diagram-relationship[data-kind="derivation"] .relationship-line')
 const readyToolbar = diagramAuthoringToolbar(page)
 const relationshipCommand = async (target, command) => {
  await readyToolbar.waitFor()
  await target.press('Shift+F10')
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('ArrowRight')
  await page.getByRole('menuitem', { name: command, exact: true }).click()
 }
 const chooseDerived = async (dialog, query) => {
  await dialog.getByRole('combobox', { name: 'Derived requirement', exact: true }).fill(query)
  await dialog.getByRole('option', { name: new RegExp(query) }).click()
 }
 const submit = async (dialog, label, method) => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === relationship && item.request().method() === method),
   dialog.getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return response.json()
 }

 await picker.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption(subject)
 await page.getByLabel('Diagram projection', { exact: true }).selectOption('interconnection')
 const originalNode = diagram.locator(`.react-flow__node[data-id="${original}"]`)
 await readyToolbar.waitFor()
 await originalNode.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Requirements', exact: true }).press('ArrowRight')
 const [compoundResponse] = await Promise.all([
  page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
  page.getByRole('menuitem', { name: 'Create derived requirement', exact: true }).click(),
 ])
 assert.ok(compoundResponse.ok(), await compoundResponse.text())
 const compound = await compoundResponse.json()
 const compoundEdge = compound.model.elements.find(item => item.id === compound.addedRelationshipId)
 assert.deepEqual([compoundEdge.kind, compoundEdge.sourceId, compoundEdge.targetId], ['derivation', original, compound.addedElementId])
 await edge.waitFor({ state: 'attached' })
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await edge.waitFor({ state: 'detached' })
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)
 await relationshipCommand(originalNode, 'Add requirement derivation…')
 const dialog = page.getByRole('dialog', { name: 'Add requirement derivation', exact: true })
 assert.equal(await dialog.getByRole('combobox', { name: 'Original requirement' }).inputValue(), original)
 await chooseDerived(dialog, 'moduleGoal')
 const authored = await submit(dialog, 'Create relationship', 'POST')
 const relation = authored.model.elements.find(item => item.id === authored.addedElementId)
 assert.deepEqual([relation.kind, relation.sourceId, relation.targetId], ['derivation', original, derived])
 assert.match(authored.content, /end #RequirementDerivation::OriginalRequirementMetadata ::> systemGoal;/)
 assert.match(authored.content, /end #RequirementDerivation::DerivedRequirementMetadata ::> moduleGoal;/)
 const relationshipEdge = diagram.locator(`.react-flow__edge[data-id="${relation.id}"]`)
 await relationshipEdge.locator('.diagram-relationship[data-kind="derivation"] .relationship-line')
  .waitForFunction(path => getComputedStyle(path).markerEnd === 'none', undefined, { timeout: 30_000 })

 await relationshipCommand(relationshipEdge, 'Edit endpoints…')
 const editor = page.getByRole('complementary', { name: 'Element properties', exact: true })
  .getByRole('region', { name: 'Edit relationship endpoints', exact: true })
 await chooseDerived(editor, 'refinedGoal')
 const amended = await submit(editor, 'Apply endpoints', 'PATCH')
 const updated = amended.model.elements.find(item => item.id === relation.id)
 assert.deepEqual([updated.sourceId, updated.targetId, updated.typeId], [original, refined, relation.typeId])
 assert.equal(amended.content, authored.content.replace('::> moduleGoal;', '::> refinedGoal;'))

 const view = {
  id: 'requirements-closure', title: 'Requirements closure', owner: '.', subject,
  width: 620, height: 260, presentation: true,
  nodes: [
   { element: original, x: 40, y: 80, width: 200, height: 100 },
   { element: refined, x: 380, y: 80, width: 200, height: 100 },
  ],
  edges: [{ element: relation.id, from: original, to: refined, points: [[240, 130], [380, 130]], label: [310, 120] }],
 }
 const saved = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': amended.revision },
 })
 assert.ok(saved.ok(), await saved.text())
 const reversed = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [{ ...view, edges: [{ ...view.edges[0], from: refined, to: original }] }] },
  headers: { 'If-Match': amended.revision },
 })
 assert.equal(reversed.status(), 422)
 await page.reload()
 await picker.selectOption({ label: view.title })
 await edge.waitFor({ state: 'attached' })
 const svg = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(svg.ok(), await svg.text())
 const exported = await svg.text()
 assert.match(exported, /data-kind="derivation"/)
 assert.match(exported, /«derivation» myDerivation1/)
 await assertAuthoringNativeValidation(page, model, [name])
}

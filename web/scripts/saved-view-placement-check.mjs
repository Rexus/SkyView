import assert from 'node:assert/strict'
import { readFile } from 'node:fs/promises'

export async function verifySavedViewPlacement(page, base) {
 const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Multi-file placement fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = new URL(`/api/projects/${id}/files`, base).href
 const active = 'model/Placement.sysml'
 const sources = new Map()
 for (const name of [active, 'model/types/Equipment.sysml', 'model/types/Inventory.sysml']) {
  const content = await readFile(new URL(`../../internal/sysml/testdata/saved-view-placement/${name}`, import.meta.url), 'utf8')
  sources.set(name, content)
  const response = await page.request.post(files, { data: { name, content } })
  assert.equal(response.status(), 201, await response.text())
 }
 const model = `${files}/${encodeURIComponent(active)}`
 const { revision } = await (await page.request.get(model)).json()
 const layout = { version: 2, views: [{
  id: 'placement', title: 'Placement review', subject: 'Placement', owner: '.', presentation: true, width: 900, height: 390,
  nodes: [{ element: 'Placement::clusterA', x: 30, y: 80, width: 220, height: 120 }], edges: [],
 }] }
 const initial = await page.request.put(`${model}/views`, { data: layout, headers: { 'If-Match': revision } })
 assert.equal(initial.status(), 200, await initial.text())
 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: active })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const diagram = page.getByLabel('Interactive SysML diagram')
 const allocation = name => diagram.locator(`.react-flow__edge[data-id="Placement::${name}"]`)
 await allocation('primary').locator('[data-kind="allocation"] path.relationship-line').waitFor({ state: 'attached' })
 await allocation('secondary').waitFor({ state: 'attached' })
 await allocation('redundant').waitFor({ state: 'attached' })
 assert.ok(await allocation('primary').locator('path.relationship-line').evaluate(path => getComputedStyle(path).markerEnd !== 'none'))

 const view = page.getByLabel('Diagram view', { exact: true })
 await view.selectOption({ label: 'Placement review' })
 await diagram.locator('.react-flow__node[data-id="Placement::clusterA"]').waitFor()
 const startPicker = async (label, query) => {
  await page.getByLabel('View content', { exact: true }).click()
  await page.getByRole('button', { name: label, exact: true }).click()
  const picker = page.getByRole('dialog', { name: label })
  await picker.getByRole('textbox').fill(query)
  return picker
 }
 const addService = async cluster => {
  const picker = await startPicker('Add existing element', `Placement::${cluster}`)
  await picker.getByLabel('Elements', { exact: true }).selectOption({ value: `file:model%2FPlacement.sysml#Placement::${cluster}` })
  await picker.getByRole('button', { name: 'Browse members' }).click()
  const member = picker.getByRole('option', { name: new RegExp(`Placement::${cluster}::service`) })
  await member.waitFor({ state: 'attached' })
  const key = await member.getAttribute('value')
  await picker.getByLabel('Elements', { exact: true }).selectOption(key)
  await picker.getByRole('button', { name: 'Add to view' }).click()
  return key
 }
 const left = await addService('clusterA')
 const leftCard = diagram.locator(`[data-view-key="${left}"]`)
 await leftCard.waitFor()
 const right = await addService('clusterB')
 const rightCard = diagram.locator(`[data-view-key="${right}"]`)
 await rightCard.waitFor()
 assert.notEqual(left, right)

 const addAllocation = async button => {
  const picker = await startPicker('Add existing relationship', 'primary')
  await picker.getByLabel('Relationships', { exact: true }).selectOption('Placement::primary')
  await picker.getByRole('button', { name: button, exact: true }).click()
  await allocation('primary').waitFor({ state: 'attached' })
 }
 await addAllocation('Add endpoints and relationship')
 await page.getByRole('button', { name: 'Fit diagram to window' }).click()
 const line = allocation('primary').locator('path.relationship-line')
 const point = await line.evaluate(path => {
  const at = path.getPointAtLength(path.getTotalLength() * .28)
  const point = new DOMPoint(at.x, at.y).matrixTransform(path.getScreenCTM())
  return { x: point.x, y: point.y }
 })
 await page.mouse.click(point.x, point.y, { button: 'right' })
 await page.getByRole('menuitem', { name: 'Omit from this view' }).click()
 await allocation('primary').waitFor({ state: 'detached' })
 await page.getByRole('button', { name: 'Undo', exact: true }).click()
 await allocation('primary').waitFor({ state: 'attached' })
 await page.getByRole('button', { name: 'Redo', exact: true }).click()
 await allocation('primary').waitFor({ state: 'detached' })
 const save = page.getByRole('button', { name: 'Save views', exact: true })
 await save.click()
 await page.reload()
 await rightCard.waitFor()
 assert.equal(await allocation('primary').count(), 0)
 await addAllocation('Add to view')

 await leftCard.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Remove from this view' }).click()
 await leftCard.waitFor({ state: 'detached' })
 await allocation('primary').waitFor({ state: 'detached' })
 await rightCard.waitFor()
 await page.getByRole('button', { name: 'Undo', exact: true }).click()
 await leftCard.waitFor()
 await allocation('primary').waitFor({ state: 'attached' })
 await save.click()
 const saved = await page.request.get(`${model}/views/placement`)
 assert.equal(saved.status(), 200, await saved.text())
 assert.match(await saved.text(), /data-kind="allocation"/)
 for (const [name, content] of sources) {
  assert.equal(await (await page.request.get(`${files}/${encodeURIComponent(name)}/download`)).text(), content)
 }
 await rightCard.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Show in Code' }).click()
 await page.locator('.cm-activeLine.cm-line').filter({ hasText: 'part service : Service;' }).waitFor()
}

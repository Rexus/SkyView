import assert from 'node:assert/strict'

const name = 'Compartments.sysml'
const subject = 'Compartments::assembly'
const sender = `${subject}::sender`
const receiver = `${subject}::receiver`
const connection = `${subject}::telemetry`
const source = `package Compartments {
    port def Signal;
    part assembly {
        part sender {
            doc /* Sender documents its own operating limits and describes the conditions under which it can deliver a signal. */
            attribute senderLimit : ScalarValues::Integer;
            port output : Signal;
        }
        part receiver {
            doc /* Receiver documents its own capacity. */
            attribute receiverLimit : ScalarValues::Integer;
            port input : Signal;
        }
        connection telemetry connect sender.output to receiver.input;
    }
}
`

export async function verifyCompartmentVisibility(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Compartment visibility fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const model = `${files}/${name}`
 const { revision } = await (await page.request.get(model)).json()
 const view = {
  id: 'compartments', title: 'Compartment visibility', owner: '.', subject, presentation: true,
  width: 940, height: 480,
  nodes: [
   { element: sender, x: 60, y: 120, width: 300, height: 220 },
   { element: receiver, x: 520, y: 120, width: 300, height: 220 },
  ],
  edges: [{ element: connection, from: sender, to: receiver, points: [[360, 185], [520, 185]], label: [440, 175] }],
 }
 const control = { ...view, id: 'control', title: 'Automatic compartments' }
 const imported = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view, control] }, headers: { 'If-Match': revision },
 })
 assert.equal(imported.status(), 200, await imported.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const left = diagram.locator(`[data-view-key="${sender}"]`)
 const right = diagram.locator(`[data-view-key="${receiver}"]`)
 const leftDoc = left.locator('svg text').filter({ hasText: /Sender documents/ })
 const rightDoc = right.locator('svg text').filter({ hasText: /Receiver documents/ })
 const leftAttribute = left.locator('svg text').filter({ hasText: /senderLimit/ })
 const rightAttribute = right.locator('svg text').filter({ hasText: /receiverLimit/ })
 const leftPort = left.locator('.diagram-card-port').first()
 const rightPort = right.locator('.diagram-card-port').first()
 const edge = diagram.locator(`.react-flow__edge[data-id="${connection}"] [data-kind="connection"] .relationship-line`)
 const fallback = diagram.locator('.relationship-label').filter({ hasText: /sender[.:]+output/ })
 await leftDoc.waitFor()
 await rightDoc.waitFor()
 await leftAttribute.waitFor()
 await rightAttribute.waitFor()
 await leftPort.waitFor()
 await rightPort.waitFor()
 await edge.waitFor({ state: 'attached' })

 await page.getByLabel('Diagram actions', { exact: true }).click()
 await page.getByRole('button', { name: 'Layout properties', exact: true }).click()
 const layout = page.getByLabel('Layout properties', { exact: true })
 const target = layout.getByLabel('Settings target')
 const settings = layout.getByRole('group', { name: 'Compartments' })
 const documentation = settings.getByRole('combobox', { name: 'Documentation', exact: true })
 const attributes = settings.getByRole('combobox', { name: 'Attributes', exact: true })
 const ports = settings.getByRole('combobox', { name: 'Ports', exact: true })
 await target.selectOption('')
 assert.equal(await documentation.inputValue(), 'auto')
 await documentation.press('End')
 assert.equal(await documentation.inputValue(), 'hide', 'keyboard can change the view default')
 await leftDoc.waitFor({ state: 'detached' })
 await rightDoc.waitFor({ state: 'detached' })
 await attributes.selectOption('hide')
 await leftAttribute.waitFor({ state: 'detached' })
 await rightAttribute.waitFor({ state: 'detached' })

 await target.selectOption(sender)
 assert.equal(await documentation.inputValue(), '', 'node starts by inheriting')
 await documentation.selectOption('show')
 await leftDoc.waitFor()
 await attributes.selectOption('show')
 await leftAttribute.waitFor()
 assert.equal(await rightDoc.count(), 0)
 assert.equal(await rightAttribute.count(), 0)
 const height = layout.getByRole('spinbutton', { name: 'Height', exact: true })
 for (const size of [260, 205]) {
  await height.fill(String(size))
  await height.press('Enter')
  await page.waitForFunction(({ sender, size }) =>
   document.querySelector(`[data-view-key="${sender}"]`)?.style.height === `${size}px`, { sender, size })
  await leftDoc.waitFor()
  await leftAttribute.waitFor()
  assert.equal(await rightDoc.count(), 0)
 }

 await ports.selectOption('hide')
 await leftPort.waitFor({ state: 'detached' })
 await rightPort.waitFor()
 await edge.waitFor({ state: 'attached' })
 await fallback.waitFor()
 assert.match(await fallback.textContent(), /telemetry/)
 const undo = page.getByRole('button', { name: 'Undo', exact: true })
 const redo = page.getByRole('button', { name: 'Redo', exact: true })
 await undo.click()
 await leftPort.waitFor()
 await fallback.waitFor({ state: 'detached' })
 await redo.click()
 await leftPort.waitFor({ state: 'detached' })
 await fallback.waitFor()

 await documentation.selectOption('')
 await leftDoc.waitFor({ state: 'detached' })
 assert.equal(await documentation.inputValue(), '')
 const lock = layout.getByLabel('Lock placement', { exact: true })
 await lock.check()
 assert.ok(await documentation.isDisabled())
 await target.selectOption('')
 assert.ok(await documentation.isDisabled(), 'view defaults respect a locked node that inherits them')
 await target.selectOption(sender)
 await lock.uncheck()
 assert.ok(await documentation.isEnabled())
 await documentation.selectOption('show')
 await leftDoc.waitFor()

 const theme = page.getByRole('button', { name: 'Toggle theme', exact: true })
 if (await page.locator('html').getAttribute('data-theme') !== 'dark') await theme.click()
 assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark')
 await leftDoc.waitFor()
 await leftAttribute.waitFor()
 assert.equal(await rightDoc.count(), 0)
 assert.equal(await leftPort.count(), 0)
 const saved = page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save views', exact: true }).click()
 assert.ok((await saved).ok())
 const config = await (await page.request.get(`${model}/views`)).json()
 const changed = config.views.find(item => item.id === view.id)
 assert.deepEqual(changed.compartments, { documentation: 'hide', attributes: 'hide' })
 assert.deepEqual(changed.nodes[0].compartments, { documentation: 'show', attributes: 'show', ports: 'hide' })
 assert.equal(changed.nodes[0].height, 205)
 assert.deepEqual(config.views.find(item => item.id === control.id), control)
 const svg = await (await page.request.get(`${model}/views/${view.id}`)).text()
 assert.match(svg, /Sender documents/)
 assert.match(svg, /senderLimit/)
 assert.doesNotMatch(svg, /Receiver documents|receiverLimit/)
 assert.match(svg, /data-kind="connection"/)
 assert.match(svg, /sender[.:]+output/)
 await page.reload()
 await leftDoc.waitFor()
 await leftAttribute.waitFor()
 await fallback.waitFor()
 assert.equal(await rightDoc.count(), 0)
 assert.equal(await leftPort.count(), 0)

 const example = new URL(base)
 example.search = new URLSearchParams({ workspace: 'examples', project: 'example-inverted-pendulum', file: 'models/InvertedPendulum.sysml' })
 await page.goto(example.href)
 await views.selectOption({ label: 'System overall' })
 await diagram.locator('.native-diagram-node:not(.annotation)').first().waitFor()
 await page.getByLabel('Diagram actions', { exact: true }).click()
 assert.equal(await page.getByRole('button', { name: 'Layout properties', exact: true }).count(), 0,
  'read-only views do not offer layout settings')
}

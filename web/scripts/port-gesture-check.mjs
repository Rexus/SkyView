import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'
import { diagramAuthoringToolbar } from './diagram-authoring-toolbar.mjs'

export async function verifyPortGestureAuthoring(page, base) {
 const name = 'PortGesture.sysml'
 const subject = 'PortGesture::rig'
 const sender = `${subject}::sender`
 const receiver = `${subject}::receiver`
 const monitor = `${subject}::monitor`
 const monitoring = `${subject}::monitoring`
 const output = `${sender}::output`
 const input = `${receiver}::input`
 const observer = 'PortGesture::Receiver::observer'
 const source = `package PortGesture {
    item def Sample;
    port def Channel { inout item sample : Sample; }
    part def Receiver { port observer : Channel; }
    part rig {
        part sender { port output : Channel; }
        part receiver : Receiver { port input : Channel; }
        part monitor;
        dependency monitoring from monitor to receiver;
    }
}
`
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Port gesture fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = {
  id: 'port-wiring', title: 'Port wiring', owner: '.', subject,
  width: 900, height: 525, presentation: true,
  nodes: [
   { element: sender, x: 110, y: 170, width: 235, height: 160 },
   { element: receiver, x: 530, y: 170, width: 235, height: 160 },
   { element: monitor, x: 530, y: 380, width: 235, height: 100 },
  ],
  edges: [
   { element: monitoring, from: monitor, to: receiver, points: [[647, 380], [647, 330]], label: [674, 355] },
  ],
 }
 const layout = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
 })
 assert.ok(layout.ok(), await layout.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 await diagramAuthoringToolbar(page).waitFor()
 const card = element => diagram.locator(`[data-view-key="${element}"]`)
 const monitorCard = card(monitor)
 const relationshipSource = monitorCard.locator('[data-handleid="draw-relationship-out"]')
 const relationshipTarget = monitorCard.locator('[data-handleid="draw-relationship-in"]')
 const nativeDependency = diagram.locator(`.react-flow__edge[data-id="${monitoring}"] .relationship-line`)
 await nativeDependency.waitFor({ state: 'attached' })
 await relationshipSource.waitFor({ state: 'attached' })
 await relationshipTarget.waitFor({ state: 'attached' })
 for (const [element, port] of [[sender, output], [receiver, input], [receiver, observer]]) {
  await card(element).locator(`rect.diagram-card-port[data-diagram-port="${port}"]`).first().waitFor()
 }
 await page.getByLabel('Diagram view', { exact: true }).hover()
 assert.equal(await monitorCard.locator('[data-diagram-port]').count(), 0, 'a dependency does not give its card a port')
 assert.equal(await relationshipSource.evaluate(handle => getComputedStyle(handle).opacity), '0',
  'an idle authoring handle must not resemble a port')
 assert.equal(await relationshipTarget.evaluate(handle => getComputedStyle(handle).opacity), '0',
  'a destination handle should only appear during a compatible drag')
 await monitorCard.hover()
 assert.equal(await relationshipSource.evaluate(handle => getComputedStyle(handle).opacity), '1',
  'hover exposes the element relationship affordance')
 assert.equal(await relationshipTarget.evaluate(handle => getComputedStyle(handle).opacity), '0',
  'hover alone must not show a destination handle')

 const exported = await page.request.get(`${model}/views/${view.id}`)
 assert.ok(exported.ok(), await exported.text())
 const diagramSVG = await exported.text()
 assert.doesNotMatch(diagramSVG, /draw-relationship-(?:in|out)|data-relationship-handle|relationship-drag-handle/)
 const exportedPorts = await page.evaluate(svg => {
  const document = new DOMParser().parseFromString(svg, 'image/svg+xml')
  const ports = Array.from(document.querySelectorAll('rect[data-diagram-port]'), port => port.getAttribute('data-diagram-port'))
  return [...new Set(ports)].sort()
 }, diagramSVG)
 assert.deepEqual(exportedPorts, [input, observer, output].sort(), 'SVG retains declared and inherited port glyphs')
 assert.ok(diagramSVG.includes(`data-relation="${monitoring}" data-kind="dependency"`), 'SVG retains the native dependency')

 const sourceHandle = card(sender).locator(`[data-handleid="${output}-out"].connectable`)
 const targetHandle = card(receiver).locator(`[data-handleid="${input}-in"].connectable`)
 const portBounds = handle => handle.evaluate(element => {
  const { x, y, width, height } = element.getBoundingClientRect()
  const owner = element.closest('.native-diagram-node').getBoundingClientRect()
  return { x, y, width, height, left: x - owner.x, top: y - owner.y }
 })
 for (const [side, handle] of [['right source', sourceHandle], ['left target', targetHandle]]) {
  await page.getByLabel('Diagram view', { exact: true }).hover()
  const idle = await portBounds(handle)
  const point = { x: idle.x + idle.width / 2, y: idle.y + idle.height / 2 }
  await page.mouse.move(point.x, point.y)
  await handle.evaluate(async element => {
   await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
   await Promise.allSettled(element.getAnimations().map(animation => animation.finished))
  })
  const hovered = await portBounds(handle)
  for (const metric of ['left', 'top', 'width', 'height']) {
   assert.ok(Math.abs(hovered[metric] - idle[metric]) <= 0.5,
    `${side} port ${metric} changed on hover: ${idle[metric]} → ${hovered[metric]}`)
  }
  assert.ok(await handle.evaluate((element, { x, y }) => document.elementFromPoint(x, y) === element, point),
   `${side} port must still be the hit target at its idle center`)
 }
 const menu = page.getByRole('menu', { name: 'Diagram actions' })
 const verifyLocalPort = async () => {
  await menu.getByRole('menuitem', { name: 'Rename…', exact: true }).click()
  const rename = page.getByRole('dialog', { name: 'Rename symbol', exact: true })
  assert.equal(await rename.getByRole('textbox', { name: 'New name', exact: true }).inputValue(), 'output')
  await rename.getByRole('button', { name: 'Cancel', exact: true }).click()
 }
 await sourceHandle.click({ button: 'right' })
 await verifyLocalPort()
 await sourceHandle.press('Shift+F10')
 await verifyLocalPort()
 await card(sender).locator(`text[data-diagram-port="${output}"]`).click({ button: 'right' })
 await verifyLocalPort()
 const inheritedHandle = card(receiver).locator(`[data-handleid="${observer}-out"]`)
 await inheritedHandle.click({ button: 'right' })
 await menu.getByRole('menuitem', { name: 'Show in Code', exact: true }).waitFor()
 assert.equal(await menu.getByRole('menuitem').count(), 1, 'inherited port must only offer source navigation on the usage')
 await page.keyboard.press('Escape')
 await card(sender).click({ button: 'right' })
 await menu.getByRole('menuitem', { name: 'Remove from this view', exact: true }).waitFor()
 await page.keyboard.press('Escape')
 const preview = diagram.locator('path.react-flow__connection-path')
 const connector = diagram.locator('.diagram-relationship[data-kind="connection"] .relationship-line')
 const connectURL = `${model}/connection`
 const isPortWrite = request => request.url() === connectURL && request.method() === 'POST'
 const writes = []
 const watch = request => { if (isPortWrite(request)) writes.push(request.postDataJSON()) }
 page.on('request', watch)

 const centerOf = async locator => {
  await locator.waitFor({ state: 'visible' })
  const bounds = await locator.boundingBox()
  assert.ok(bounds, 'native port handle should be visible')
  return { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 }
 }
 const from = await centerOf(sourceHandle)
 const to = await centerOf(targetHandle)
 const between = { x: (from.x + to.x) / 2, y: (from.y + to.y) / 2 + 25 }
 const startDrag = async () => {
  await page.mouse.move(from.x, from.y)
  await page.mouse.down()
  await page.mouse.move(between.x, between.y, { steps: 6 })
  await preview.waitFor({ state: 'visible' })
  const startPath = await preview.getAttribute('d')
  assert.match(startPath, /^M/)
  await page.mouse.move(to.x, to.y, { steps: 6 })
  assert.notEqual(await preview.getAttribute('d'), startPath, 'preview should follow the pointer')
  await diagram.locator('.react-flow__connection.valid').waitFor({ state: 'attached' })
 }
 try {
  await startDrag()
  await page.keyboard.press('Escape')
  await preview.waitFor({ state: 'detached' })
  await page.mouse.move(between.x, between.y, { steps: 3 })
  await page.mouse.move(to.x, to.y, { steps: 3 })
  await page.mouse.up()
  assert.equal(await preview.count(), 0, 'cancelled preview should stay gone')
  assert.equal(await connector.count(), 0)
  const cancelled = await page.request.get(model)
  assert.ok(cancelled.ok(), await cancelled.text())
  const unchanged = await cancelled.json()
  assert.equal(unchanged.revision, revision)
  assert.equal(unchanged.content, source)
  assert.equal(writes.length, 0, 'cancelled drop should not send any source write')

  await startDrag()
  const [response] = await Promise.all([
   page.waitForResponse(item => isPortWrite(item.request())),
   page.mouse.up(),
  ])
  assert.ok(response.ok(), await response.text())
  const saved = await response.json()
  assert.deepEqual(writes, [{ from: { nodeId: sender, portId: output }, to: { nodeId: receiver, portId: input } }])
  const authored = saved.model.elements.filter(element => element.kind === 'connection')
  assert.equal(authored.length, 1)
  const [connection] = authored
  assert.deepEqual([connection.id, connection.parentId, connection.sourceNodeId, connection.sourceId,
   connection.targetNodeId, connection.targetId], [saved.addedElementId, subject, sender, output, receiver, input])
  assert.match(saved.content, /connection\s+\w+\s+connect sender\.output to receiver\.input;/)
  await connector.waitFor({ state: 'attached' })
  assert.equal(await connector.count(), 1)
  await assertAuthoringNativeValidation(page, model, [name])
 } finally {
  await page.mouse.up()
  page.off('request', watch)
 }
}

import assert from 'node:assert/strict'
import { verifyGraphicalLayout } from './layout-properties-check.mjs'

const source = `package ResizeFixture {
    port def Signal;
    part def Device {
        port link : Signal;
    }
    part rig {
        part wide : Device {
            doc /* The controller remains inside the test enclosure. */
        }
        part peer : Device;
        connection telemetry connect wide.link to peer.link;
    }
}
`
const scope = 'ResizeFixture::rig'
const wide = `${scope}::wide`
const peer = `${scope}::peer`
const telemetry = `${scope}::telemetry`
const name = 'ResizeFixture.sysml'
const initialWidth = 600
const initialHeight = 142

export async function verifyLayoutResize(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Layout resize fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const model = `${files}/${name}`
 const { revision } = await (await page.request.get(model)).json()
 const original = {
  id: 'geometry', title: 'Geometry review', owner: '.', subject: scope, presentation: true, width: 1160, height: 440,
  boundaries: [{ id: 'enclosure', label: 'Test enclosure', kind: 'group', x: 28, y: 30, width: 1080, height: 335 }],
  nodes: [
   { element: wide, parent: 'enclosure', x: 56, y: 92, width: initialWidth, height: initialHeight, detail: true },
   { element: peer, parent: 'enclosure', x: 810, y: 92, width: 240, height: initialHeight, detail: true },
  ],
  edges: [{ element: telemetry, from: wide, to: peer, points: [[656, 160], [810, 160]], label: [735, 142] }],
 }
 const linked = await page.request.put(`${model}/views`, { data: { version: 2, views: [original] }, headers: { 'If-Match': revision } })
 assert.equal(linked.status(), 200, await linked.text())
 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption({ label: original.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const card = diagram.locator(`[data-view-key="${wide}"]`)
 const peerCard = diagram.locator(`[data-view-key="${peer}"]`)
 const handles = diagram.locator('.diagram-node-resize-handle')
 const handle = card.getByRole('button', { name: 'Resize width and height of wide', exact: true })
 const preview = card.locator('.diagram-node-resize-preview')
 const line = diagram.locator(`.react-flow__edge[data-id="${telemetry}"] path.relationship-line`)
 const originalLine = await line.getAttribute('d')
 assert.equal(await handles.count(), 0, 'unselected model elements have no resize controls')
 await card.click()
 await handle.waitFor()
 assert.equal(await handles.count(), 3)
 await peerCard.click({ modifiers: ['Shift'] })
 await handle.waitFor({ state: 'detached' })
 await card.click()
 await handle.waitFor()
 await page.getByRole('button', { name: 'Pan diagram', exact: true }).click()
 await handle.waitFor({ state: 'detached' })
 await page.getByRole('button', { name: 'Select elements', exact: true }).click()
 await handle.waitFor()

 const undo = page.getByRole('button', { name: 'Undo', exact: true })
 const redo = page.getByRole('button', { name: 'Redo', exact: true })
 const dimensions = selector => selector.evaluate(node => ({ width: parseFloat(node.style.width), height: parseFloat(node.style.height) }))
 const waitForDimensions = ({ width, height }) => page.waitForFunction(({ wide, width, height }) => {
  const node = document.querySelector(`[data-view-key="${wide}"]`)
  return node?.style.width === `${width}px` && node.style.height === `${height}px`
 }, { wide, width, height })
 const startDrag = async (deltaWidth, deltaHeight) => {
  await handle.hover()
  const { x, y, width, height } = await handle.boundingBox()
  const zoom = (await card.boundingBox()).width / initialWidth
  await page.mouse.move(x + width / 2, y + height / 2)
  await page.mouse.down()
  await page.mouse.move(x + width / 2 + deltaWidth * zoom, y + height / 2 + deltaHeight * zoom, { steps: 6 })
  await preview.waitFor()
  return dimensions(preview)
 }
 await page.getByRole('button', { name: 'Zoom out', exact: true }).click()
 const start = { width: initialWidth, height: initialHeight }
 const cancelled = await startDrag(54, 27)
 assert.notDeepEqual(cancelled, start)
 assert.deepEqual(await dimensions(card), start, 'pointer movement is only a preview')
 await page.keyboard.press('Escape')
 await preview.waitFor({ state: 'detached' })
 await page.mouse.up()
 assert.deepEqual(await dimensions(card), start)
 assert.ok(await undo.isDisabled(), 'cancelled resize does not enter undo history')
 const minimum = await startDrag(-590, -130)
 assert.ok(minimum.width > 10 && minimum.height > 12, 'visible glyph content keeps a minimum size')
 await page.keyboard.press('Escape')
 await preview.waitFor({ state: 'detached' })
 await page.mouse.up()

 const changed = await startDrag(54, 27)
 assert.ok(Math.abs(changed.width - 654) <= 1 && Math.abs(changed.height - 169) <= 1, 'screen movement is converted at the current zoom')
 await page.mouse.up()
 await waitForDimensions(changed)
 await line.waitFor({ state: 'attached' })
 assert.notEqual(await line.getAttribute('d'), originalLine, 'the connector follows the resized node')
 assert.deepEqual(await dimensions(peerCard), { width: 240, height: initialHeight })
 await undo.click()
 await waitForDimensions(start)
 await redo.click()
 await waitForDimensions(changed)
 const lock = card.getByRole('button', { name: 'Lock layout for wide', exact: true })
 await lock.click()
 await handle.waitFor({ state: 'detached' })
 await undo.click()
 await handle.waitFor()
 const enclosingLock = diagram.getByRole('button', { name: 'Lock layout for Test enclosure', exact: true })
 await enclosingLock.click()
 await handle.waitFor({ state: 'detached' })
 await undo.click()
 await handle.waitFor()

 await undo.click()
 await waitForDimensions(start)
 await card.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Layout properties', exact: true }).click()
 const layout = page.getByLabel('Layout properties', { exact: true })
 const width = layout.getByRole('spinbutton', { name: 'Width', exact: true })
 const height = layout.getByRole('spinbutton', { name: 'Height', exact: true })
 await width.fill(String(changed.width))
 await width.press('Enter')
 await waitForDimensions({ width: changed.width, height: initialHeight })
 await height.fill(String(changed.height))
 await height.press('Enter')
 await waitForDimensions(changed)

 const saved = page.waitForResponse(response => response.url() === `${model}/views` && response.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save views', exact: true }).click()
 assert.ok((await saved).ok())
 const config = await (await page.request.get(`${model}/views`)).json()
 const expected = config.views[0]
 assert.deepEqual(expected.nodes.find(node => node.element === wide), { ...original.nodes[0], ...changed })
 assert.deepEqual(expected.nodes.find(node => node.element === peer), original.nodes[1])
 const svg = await page.request.get(`${model}/views/${original.id}`)
 assert.equal(svg.status(), 200)
 const exported = await svg.text()
 assert.match(exported, /data-kind="connection"/)
 assert.doesNotMatch(exported, /diagram-node-resize/)
 const exportedOutline = await page.evaluate(({ exported, wide }) => {
  const document = new DOMParser().parseFromString(exported, 'image/svg+xml')
  const outline = document.querySelector(`[data-model="${wide}"] .diagram-card-outline`)
  return { width: Number(outline?.getAttribute('width')), height: Number(outline?.getAttribute('height')) }
 }, { exported, wide })
 const onScreenOutline = await card.locator('.diagram-card-outline').evaluate(outline =>
  ({ width: Number(outline.getAttribute('width')), height: Number(outline.getAttribute('height')) }))
 assert.deepEqual(exportedOutline, onScreenOutline)
 await page.reload()
 await waitForDimensions(changed)

 const archive = await page.request.get(`${projects}/${id}/export`)
 assert.equal(archive.status(), 200)
 const imported = await page.request.post(`${projects}/upload`, {
  multipart: { name: 'Imported layout resize', file: { name: 'resize.zip', mimeType: 'application/zip', buffer: await archive.body() } },
 })
 assert.equal(imported.status(), 201, await imported.text())
 const copy = await imported.json()
 const copiedModel = `${projects}/${copy.id}/files/${name}`
 assert.deepEqual(await (await page.request.get(`${copiedModel}/views`)).json(), config)
 assert.equal(await (await page.request.get(`${copiedModel}/views/${original.id}`)).text(), exported)
 assert.equal(await (await page.request.get(`${copiedModel}/download`)).text(), source)
 await verifyGraphicalLayout(page, model, expected)

 const example = new URL(base)
 example.search = new URLSearchParams({ workspace: 'examples', project: 'example-inverted-pendulum', file: 'models/InvertedPendulum.sysml' })
 await page.goto(example.href)
 await views.selectOption({ label: 'System overall' })
 const exampleCard = diagram.locator('.native-diagram-node:not(.annotation)').first()
 await exampleCard.click()
 assert.equal(await handles.count(), 0, 'read-only views have no resize controls')
}

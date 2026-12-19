import assert from 'node:assert/strict'
import { verifyGraphicalLayout } from './layout-properties-check.mjs'

const source = `package ResizeFixture {
    port def Signal;
    part def Device {
        port link : Signal;
        port input : Signal;
        port output : Signal;
        port monitor : Signal;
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
 assert.ok(minimum.width > 10 && minimum.height >= 138, 'the resize preview keeps room for all four port rows')
 assert.equal(await card.locator('svg text[data-diagram-port]').count(), 4, 'each port has its own labelled row')
 assert.equal(await card.locator('.react-flow__handle[data-diagram-port]').count(), 8, 'both sides use the same four rows')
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
 await exampleCard.click({ button: 'right' })
 assert.equal(await page.getByRole('menuitem', { name: 'Reset layout', exact: true }).count(), 0)
}

// Use semantic nesting with a two-level saved layout, rather than a presentation
// boundary, so resize checks exercise the same parent glyph as the workbench.
export async function verifyNestedLayoutResize(page, base) {
 const source = `package NestedLayout {
    port def Signal;
    part def Device { port signal : Signal; }
    part plant {
        part enclosure {
            part module {
                part transmitter : Device;
                part receiver : Device;
                connection telemetry connect transmitter.signal to receiver.signal;
            }
        }
        part sibling;
    }
}
`
 const subject = 'NestedLayout::plant'
 const enclosure = subject + '::enclosure'
 const module = enclosure + '::module'
 const transmitter = module + '::transmitter'
 const receiver = module + '::receiver'
 const sibling = subject + '::sibling'
 const telemetry = module + '::telemetry'
 const name = 'NestedLayout.sysml'
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Nested layout fixture' } })
 if (!project.ok()) assert.fail(await project.text())
 const { id } = await project.json()
 const files = projects + '/' + id + '/files'
 const created = await page.request.post(files, { data: { name, content: source } })
 if (!created.ok()) assert.fail(await created.text())
 const model = files + '/' + name
 const { revision } = await created.json()
 const original = {
  id: 'nested-layout', title: 'Nested layout review', owner: '.', subject, presentation: true, width: 1180, height: 610,
  nodes: [
   { element: enclosure, x: 40, y: 45, width: 790, height: 460 },
   { element: module, parent: enclosure, x: 80, y: 155, width: 595, height: 265, layout: { pattern: 'horizontal' } },
   { element: transmitter, parent: module, x: 120, y: 235, width: 160, height: 88 },
   { element: receiver, parent: module, x: 480, y: 260, width: 140, height: 90 },
   { element: sibling, x: 900, y: 60, width: 190, height: 120 },
  ],
  edges: [{ element: telemetry, from: transmitter, to: receiver, points: [[280, 276], [480, 276]], label: [382, 257] }],
 }
 const config = { version: 2, views: [original] }
 const linked = await page.request.put(model + '/views', { data: config, headers: { 'If-Match': revision } })
 if (!linked.ok()) assert.fail(await linked.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name, view: original.id })
 await page.goto(address.href)
 const tour = page.getByRole('button', { name: 'Close guided tour', exact: true })
 if (await tour.isVisible()) await tour.click()
 const viewSelector = page.getByLabel('Diagram view', { exact: true })
 await viewSelector.locator('option:checked').filter({ hasText: original.title }).waitFor({ state: 'attached' })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const card = key => diagram.locator('[data-view-key="' + key + '"]')
 const frame = card(enclosure)
 const inner = card(module)
 const dims = card => card.evaluate(node => ({ width: parseFloat(node.style.width), height: parseFloat(node.style.height) }))
 const atSize = (target, width, height) => page.waitForFunction(({ target, width, height }) => {
  const box = document.querySelector('[data-view-key="' + target + '"]')
  return box?.style.width === width + 'px' && box?.style.height === height + 'px'
 }, { target, width, height })
 await atSize(enclosure, 790, 460)
 const undo = page.getByRole('button', { name: 'Undo', exact: true })
 const redo = page.getByRole('button', { name: 'Redo', exact: true })
 const clickHeader = options => frame.click({ position: { x: 20, y: 15 }, ...options })
 await clickHeader()
 const handle = frame.getByRole('button', { name: 'Resize width and height of enclosure', exact: true })
 await handle.waitFor()
 await page.getByRole('button', { name: 'Zoom out', exact: true }).click()
 const preview = frame.locator('.diagram-node-resize-preview')
 const dragBelowMinimum = async () => {
  await handle.hover()
  const { x, y, width, height } = await handle.boundingBox()
  const zoom = (await frame.boundingBox()).width / 790
  const cx = x + width / 2, cy = y + height / 2
  await page.mouse.move(cx, cy)
  await page.mouse.down()
  await page.mouse.move(cx - zoom * 300, cy - zoom * 230, { steps: 8 })
  await preview.waitFor()
  assert.deepEqual(await dims(preview), { width: 659, height: 399 })
  assert.deepEqual(await dims(frame), { width: 790, height: 460 }, 'the live outline cannot overlap the inner part')
 }
 await dragBelowMinimum()
 await page.keyboard.press('Escape')
 await page.mouse.up()
 await preview.waitFor({ state: 'detached' })
 assert.equal(await undo.isDisabled(), true)
 await dragBelowMinimum()
 await page.mouse.up()
 await atSize(enclosure, 659, 399)
 await undo.click()
 await atSize(enclosure, 790, 460)

 await clickHeader({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Layout properties', exact: true }).click()
 const layout = page.getByLabel('Layout properties', { exact: true })
 const width = layout.getByRole('spinbutton', { name: 'Width', exact: true })
 const height = layout.getByRole('spinbutton', { name: 'Height', exact: true })
 assert.equal(await width.getAttribute('min'), '659')
 assert.equal(await height.getAttribute('min'), '399')
 for (const [field, smaller, message] of [[width, '658', 'Minimum 659.'], [height, '398', 'Minimum 399.']]) {
  await field.fill(smaller)
  await field.press('Enter')
  assert.equal(await field.getAttribute('aria-invalid'), 'true', 'numeric editing refuses the same clipped size')
  const alert = layout.getByRole('alert').filter({ hasText: message })
  await alert.waitFor()
  assert.equal(await field.getAttribute('aria-describedby'), await alert.getAttribute('id'))
 }
 await atSize(enclosure, 790, 460)
 await width.fill('700')
 await width.press('Enter')
 await atSize(enclosure, 700, 460)
 await height.fill('410')
 await height.press('Enter')
 await atSize(enclosure, 700, 410)
 assert.deepEqual(await dims(inner), { width: 595, height: 265 })

 const reset = layout.getByRole('button', { name: 'Reset layout', exact: true })
 const lock = inner.getByRole('button', { name: 'Lock layout for module', exact: true })
 await lock.click()
 assert.equal(await reset.isDisabled(), true, 'a placement lock protects the subtree')
 await undo.click()
 await page.waitForFunction(() => {
  const action = [...document.querySelectorAll('.shared-settings button')].find(button => button.textContent === 'Reset layout')
  return action && !action.disabled
 })
 await clickHeader({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Reset layout', exact: true }).click()
 await page.waitForFunction(keys => keys.every(key => document.querySelector('[data-view-key="' + key + '"]')?.style.width === '224px'),
  [transmitter, receiver])
 const resetSize = await dims(frame)
 assert.ok(resetSize.width < 700 && resetSize.height < 410)
 await undo.click()
 await atSize(enclosure, 700, 410)
 assert.deepEqual(await dims(inner), { width: 595, height: 265 })
 await redo.click()
 await atSize(enclosure, resetSize.width, resetSize.height)

 const published = page.waitForResponse(response => response.url() === model + '/views' && response.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save views', exact: true }).click()
 assert.ok((await published).ok())
 const data = await (await page.request.get(model + '/views')).json()
 const changed = data.views.find(view => view.id === original.id)
 const byKey = new Map(changed.nodes.map(n => [n.element, n]))
 const outer = byKey.get(enclosure)
 assert.deepEqual([outer.x, outer.y], [40, 45])
 assert.deepEqual(byKey.get(sibling), original.nodes.at(-1))
 for (const key of [module, transmitter, receiver]) {
  const child = byKey.get(key), container = byKey.get(child.parent)
  assert.ok(child.x >= container.x + 24 && child.y >= container.y + 24)
  assert.ok(child.x + child.width + 24 <= container.x + container.width)
  assert.ok(child.y + child.height + 24 <= container.y + container.height)
 }
 assert.deepEqual(changed.edges.map(({ element, from, to }) => ({ element, from, to })), [{ element: telemetry, from: transmitter, to: receiver }])
 assert.equal(await (await page.request.get(model + '/download')).text(), source)

 const svg = await (await page.request.get(model + '/views/' + original.id)).text()
 assert.doesNotMatch(svg, /diagram-node-resize/)
 for (const key of [enclosure, module, transmitter, receiver]) {
  const geometry = await page.evaluate(({ svg, key }) => {
   const doc = new DOMParser().parseFromString(svg, 'image/svg+xml')
   const outline = doc.querySelector('[data-model="' + key + '"] .diagram-card-outline')
   return [outline?.getAttribute('width'), outline?.getAttribute('height')]
  }, { svg, key })
  const live = await card(key).locator('.diagram-card-outline').evaluate(outline =>
   [outline.getAttribute('width'), outline.getAttribute('height')])
  assert.deepEqual(geometry, live, 'saved SVG matches the actual nested browser outline for ' + key)
 }
 await page.reload()
 await atSize(enclosure, resetSize.width, resetSize.height)
 assert.deepEqual(await (await page.request.get(model + '/views')).json(), data)
}

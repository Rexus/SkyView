import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyRelationshipDrawing(page, base) {
 const name = 'DirectRelationships.sysml'
 const subject = 'DirectRelationships'
 const sender = `${subject}::sender`, receiver = `${subject}::receiver`, obligation = `${subject}::obligation`
 const rig = `${subject}::rig`, controller = `${rig}::controller`, actuator = `${rig}::actuator`
 const source = `package DirectRelationships {
    port def Signal;
    part sender;
    part receiver;
    requirement obligation;
    part rig {
        part controller { port output : Signal; }
        part actuator;
    }
}
`
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Direct relationship fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`, model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = { id: 'release-layout', title: 'Release layout', subject, owner: '.', presentation: true,
  width: 900, height: 655, edges: [], nodes: [
   { element: sender, x: 90, y: 120, width: 185, height: 100 },
   { element: receiver, x: 420, y: 120, width: 185, height: 100 },
   { element: obligation, x: 420, y: 290, width: 185, height: 100 },
   { element: rig, x: 90, y: 425, width: 665, height: 185 },
   { element: controller, parent: rig, x: 128, y: 485, width: 210, height: 100 },
   { element: actuator, parent: rig, x: 473, y: 485, width: 185, height: 100 },
  ] }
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
 const menu = page.getByRole('menu', { name: 'Choose a relationship', exact: true })
 const path = diagram.locator('.react-flow__connection-path')
 const card = element => diagram.locator(`[data-native-id="${element}"]`)
 const handle = (element, direction) => card(element).locator(`[data-handleid="draw-relationship-${direction}"]`)
 const edge = kind => diagram.locator(`.diagram-relationship[data-kind="${kind}"] .relationship-line`)
 const bounds = async element => {
  const deadline = Date.now() + 10_000
  do {
   const box = await element.evaluate(handle => {
    const card = handle.closest('.native-diagram-node')
    if (!card?.offsetWidth) return
    const frame = card.getBoundingClientRect()
    const rect = handle.getBoundingClientRect()
    const scale = frame.width / card.offsetWidth
    if (!Number.isFinite(scale) || scale <= 0 || !rect.width || !rect.height) return
    return {
     point: { x: (rect.left + rect.right) / 2, y: (rect.top + rect.bottom) / 2 },
     relative: { x: (rect.left - frame.left) / scale, y: (rect.top - frame.top) / scale,
      width: rect.width / scale, height: rect.height / scale },
    }
   }, null, { timeout: Math.max(1, deadline - Date.now()) })
   if (box) return box
   await delay(16)
  } while (Date.now() < deadline)
  assert.fail('relationship handle never acquired visible card geometry')
 }
 const assertStationary = async (target, before, state) => {
  await target.evaluate(async element => {
   await new Promise(resolve => requestAnimationFrame(() => requestAnimationFrame(resolve)))
   await Promise.allSettled(element.getAnimations().map(animation => animation.finished))
  })
  const actual = await bounds(target)
  for (const key of ['x', 'y', 'width', 'height']) {
   assert.ok(Math.abs(actual.relative[key] - before.relative[key]) <= 0.5,
    `relationship handle ${key} moved during ${state}: ${before.relative[key]} → ${actual.relative[key]}`)
  }
 }
 const preview = async (from, to, compatible = true) => {
  await diagram.focus()
  await page.mouse.move(1, 1)
  const origin = handle(from, 'out')
  const idle = await bounds(origin)
  await card(from).evaluate(element => element.closest('.react-flow__node').focus({ preventScroll: true }))
  await assertStationary(origin, idle, 'focus')
  await card(from).hover()
  const { point: start } = await bounds(origin)
  await page.mouse.move(start.x, start.y)
  await assertStationary(origin, idle, 'hover')
  assert.equal(await origin.evaluate((element, { x, y }) =>
   document.elementFromPoint(x, y)?.closest('[data-relationship-handle]') === element, start), true,
   'the idle anchor remains the live target instead of a lock or port control')
  await page.mouse.down()
  await page.mouse.move(start.x + 15, start.y + 12, { steps: 4 })
  await path.waitFor()
  await assertStationary(origin, idle, 'drag initiation')
  const destination = handle(to, 'in')
  const destinationBounds = await bounds(destination)
  const { point: end } = destinationBounds
  await page.mouse.move(end.x, end.y, { steps: 10 })
  await assertStationary(destination, destinationBounds, 'drop target hover')
  const valid = diagram.locator('.react-flow__connection.valid')
  if (compatible) {
   assert.equal(await destination.getAttribute('data-compatible'), 'true')
   await valid.waitFor({ state: 'attached' })
  } else {
   assert.equal(await destination.getAttribute('data-compatible'), null)
   assert.equal(await valid.count(), 0, 'a visible part with a different owner is not a direct target')
  }
 }
 const finish = async label => {
  await page.mouse.up()
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
   menu.getByRole('menuitem', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  const result = await response.json()
  return result.model.elements.find(item => item.id === result.addedElementId)
 }
 const replay = async label => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === model && item.request().method() === 'PUT'),
   page.locator('.diagram-toolbar').getByRole('button', { name: label, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return response.json()
 }

 await views.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption(subject)
 try {
  const initialViews = await (await page.request.get(`${model}/views`)).text()
  await preview(sender, receiver)
  await page.keyboard.press('Escape')
  await path.waitFor({ state: 'detached' })
  await page.mouse.up()
  assert.equal(await menu.count(), 0)
  const cancelled = await (await page.request.get(model)).json()
  assert.equal(cancelled.revision, revision)
  assert.equal(cancelled.content, source)
  assert.equal(await (await page.request.get(`${model}/views`)).text(), initialViews)

  await preview(sender, receiver)
  const dependency = await finish('Add dependency')
  assert.deepEqual([dependency.kind, dependency.sourceId, dependency.targetId], ['dependency', sender, receiver])
  await edge('dependency').waitFor({ state: 'attached' })

  await views.selectOption({ label: view.title })
  await handle(controller, 'out').waitFor()
  const viewport = diagram.locator('.react-flow__viewport')
  const scale = await viewport.evaluate(element => new DOMMatrixReadOnly(getComputedStyle(element).transform).a)
  await diagram.getByRole('button', { name: 'Zoom out', exact: true }).click()
  const settled = await viewport.evaluate(async element => {
   let previous = ''
   let stableFrames = 0
   for (let frame = 0; frame < 60 && stableFrames < 3; frame++) {
    await new Promise(resolve => requestAnimationFrame(resolve))
    const transform = getComputedStyle(element).transform
    stableFrames = transform === previous ? stableFrames + 1 : 0
    previous = transform
   }
   return stableFrames >= 3
  })
  assert.ok(settled, 'the viewport settles after zooming')
  assert.ok(await viewport.evaluate(element => new DOMMatrixReadOnly(getComputedStyle(element).transform).a) < scale,
   'nested pointer interaction runs at a different zoom')
  const beforeInvalid = await (await page.request.get(model)).json()
  await preview(controller, receiver, false)
  await page.mouse.up()
  await path.waitFor({ state: 'detached' })
  assert.equal(await menu.count(), 0)
  assert.equal((await (await page.request.get(model)).json()).revision, beforeInvalid.revision)
  assert.equal(await (await page.request.get(`${model}/views`)).text(), initialViews)

  await preview(controller, actuator)
  const nested = await finish('Add dependency')
  assert.deepEqual([nested.kind, nested.parentId, nested.sourceId, nested.targetId],
   ['dependency', rig, controller, actuator])
  await diagram.locator(`.react-flow__edge[data-id="${nested.id}"] .relationship-line`).waitFor({ state: 'attached' })
  const beforeSatisfaction = await (await page.request.get(model)).json()
  await preview(obligation, receiver)
  const satisfies = await finish('Add satisfaction link')
  assert.deepEqual([satisfies.kind, satisfies.satisfierId, satisfies.requirementId], ['satisfy', receiver, obligation])
  await edge('satisfy').waitFor({ state: 'attached' })
  const restored = await replay('Undo')
  assert.equal(restored.content, beforeSatisfaction.content)
  await edge('satisfy').waitFor({ state: 'detached' })
  const repeated = await replay('Redo')
  assert.ok(repeated.model.elements.some(item => item.id === satisfies.id))
  await edge('satisfy').waitFor({ state: 'attached' })
  const [savedView] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
   page.getByRole('button', { name: 'Save views', exact: true }).click(),
  ])
  assert.ok(savedView.ok(), await savedView.text())
  await page.reload()
  await edge('satisfy').waitFor({ state: 'attached' })
  const svg = await page.request.get(`${model}/views/${view.id}`)
  assert.ok(svg.ok(), await svg.text())
  const markup = await svg.text()
  assert.match(markup, /data-kind="satisfy"/)
  assert.doesNotMatch(markup, /draw-relationship-(?:in|out)|data-relationship-handle|relationship-drag-handle/)
  await assertAuthoringNativeValidation(page, model, [name])
 } finally {
  await page.mouse.up()
 }
}

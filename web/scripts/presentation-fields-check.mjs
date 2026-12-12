import assert from 'node:assert/strict'

const name = 'PresentationFields.sysml'
const subject = 'PresentationFields::assembly'
const sender = `${subject}::sender`
const receiver = `${subject}::receiver`
const flow = `${subject}::telemetry`
const frame = 'flow-enclosure'
const source = `package PresentationFields {
    item def Sample;
    port def Signal { inout item value : Sample; }
    part def Device { port io : Signal; }
    part assembly {
        part sender : Device;
        part receiver : Device;
        flow telemetry from sender.io.value to receiver.io.value;
    }
}
`
const importedCaption = 'Imported carrier note'
const importedLabel = 'Imported receiver annotation'
const caption = 'Observed <sample> & routing'
const annotation = 'Presentation <note> & context'

export async function verifyPresentationFields(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Presentation fields fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const model = `${files}/${name}`
 const { revision } = await (await page.request.get(model)).json()
 const view = {
  id: 'presentation-fields', title: 'Presentation fields', owner: '.', subject, presentation: true,
  width: 940, height: 480,
  boundaries: [{ id: frame, label: 'Flow enclosure', x: 25, y: 35, width: 830, height: 380 }],
  nodes: [
   { element: sender, parent: frame, x: 60, y: 120, width: 300, height: 220, shape: 'cylinder' },
   { element: receiver, parent: frame, x: 520, y: 120, width: 300, height: 220, shape: 'hexagon',
    labels: [{ text: importedLabel, x: 32, y: 175, size: 12 }] },
  ],
  edges: [{ element: flow, from: sender, to: receiver, points: [[360, 185], [520, 185]], label: [440, 175], caption: importedCaption }],
 }
 const imported = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
 })
 assert.equal(imported.status(), 200, await imported.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const left = diagram.locator(`[data-view-key="${sender}"]`)
 const right = diagram.locator(`[data-view-key="${receiver}"]`)
 const leftOutline = left.locator('.diagram-card-outline')
 const rightOutline = right.locator('.diagram-card-outline')
 const flowGroup = diagram.locator(`.react-flow__edge[data-id="${flow}"] [data-kind="flow"]`)
 const edgeLine = flowGroup.locator('.relationship-line')
 const edgeText = text => diagram.locator('.relationship-label').filter({ hasText: text })
 const leftAnnotation = left.locator('.diagram-presentation-label').filter({ hasText: annotation })
 const rightAnnotation = right.locator('.diagram-presentation-label').filter({ hasText: importedLabel })
 await edgeLine.waitFor({ state: 'attached' })
 await flowGroup.locator('marker .relationship-arrow').waitFor({ state: 'attached' })
 await edgeText(importedCaption).waitFor()
 assert.match(await edgeText(importedCaption).textContent(), /telemetry/)
 await rightAnnotation.waitFor()
 await leftOutline.waitFor()
 await rightOutline.waitFor()
 const nativeLine = await edgeLine.getAttribute('d')
 const diagnostics = page.locator('details[aria-label="Presentation diagnostics"]')
 const shapeNotice = shape => diagnostics.locator('li').filter({ hasText: new RegExp(`shape.*${shape}|${shape}.*shape`, 'i') })
 await diagnostics.locator('summary').click()
 await shapeNotice('cylinder').waitFor()
 await shapeNotice('hexagon').waitFor()

 await page.getByLabel('Diagram actions', { exact: true }).click()
 await page.getByRole('button', { name: 'Layout properties', exact: true }).click()
 const layout = page.getByLabel('Layout properties', { exact: true })
 const target = layout.getByLabel('Settings target')
 const edgeTarget = await target.locator('optgroup[label="Relationships"] > option').first().getAttribute('value')
 assert.ok(edgeTarget, 'native flow is available as a relationship layout target')
 const edit = async (control, value) => {
  await control.fill(String(value))
  await control.press('Enter')
 }
 const undo = page.getByRole('button', { name: 'Undo', exact: true })
 const redo = page.getByRole('button', { name: 'Redo', exact: true })
 await target.selectOption(edgeTarget)
 const captionField = layout.getByRole('textbox', { name: 'Presentation caption', exact: true })
 assert.equal(await captionField.inputValue(), importedCaption)
 await edit(captionField, caption)
 await edgeText(caption).waitFor()
 assert.match(await edgeText(caption).textContent(), /telemetry/)
 assert.equal(await edgeLine.getAttribute('d'), nativeLine, 'caption leaves the native route intact')
 await undo.click()
 await edgeText(importedCaption).waitFor()
 await redo.click()
 await edgeText(caption).waitFor()

 await target.selectOption(frame)
 await layout.getByLabel('Lock contents', { exact: true }).check()
 await target.selectOption(edgeTarget)
 assert.ok(await captionField.isDisabled(), 'a locked interior protects relationship presentation')
 await target.selectOption(frame)
 await layout.getByLabel('Lock contents', { exact: true }).uncheck()
 await target.selectOption(sender)
 const labels = layout.getByRole('group', { name: 'Presentation labels' })
 const addLabel = labels.getByRole('button', { name: 'Add label', exact: true })
 const useNative = layout.getByRole('button', { name: 'Use native outline', exact: true })
 const placementLock = layout.getByLabel('Lock placement', { exact: true })
 await placementLock.check()
 assert.ok(await addLabel.isDisabled(), 'a locked card protects its annotations')
 assert.ok(await useNative.isDisabled(), 'a locked card protects imported presentation fields')
 await placementLock.uncheck()
 await useNative.click()
 await shapeNotice('cylinder').waitFor({ state: 'detached' })
 await shapeNotice('hexagon').waitFor()
 await leftOutline.waitFor()
 assert.equal(await edgeLine.getAttribute('d'), nativeLine)

 await addLabel.click()
 const label = labels.getByRole('group', { name: 'Label 1', exact: true })
 const text = label.getByRole('textbox', { name: 'Text', exact: true })
 await edit(text, annotation)
 await leftAnnotation.waitFor()
 await undo.click()
 await leftAnnotation.waitFor({ state: 'detached' })
 await redo.click()
 await leftAnnotation.waitFor()
 await edit(label.getByRole('spinbutton', { name: 'Label X', exact: true }), 40)
 await edit(label.getByRole('spinbutton', { name: 'Label Y', exact: true }), 180)
 await edit(label.getByRole('spinbutton', { name: 'Font size', exact: true }), 14)
 await leftAnnotation.and(left.locator('[x="40"][y="180"][font-size="14"]')).waitFor()

 const theme = page.getByRole('button', { name: 'Toggle theme', exact: true })
 if (await page.locator('html').getAttribute('data-theme') !== 'dark') await theme.click()
 assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark')
 await leftAnnotation.waitFor()
 await rightAnnotation.waitFor()
 await edgeText(caption).waitFor()
 const saved = page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save views', exact: true }).click()
 assert.ok((await saved).ok())
 const changed = (await (await page.request.get(`${model}/views`)).json()).views.find(item => item.id === view.id)
 assert.deepEqual(changed.nodes[0].labels, [{ text: annotation, x: 40, y: 180, size: 14 }])
 assert.ok(!changed.nodes[0].shape || changed.nodes[0].shape === 'rectangle')
 assert.deepEqual(changed.nodes[1], view.nodes[1])
 assert.deepEqual(changed.edges[0], { ...view.edges[0], caption })
 const output = await page.request.get(`${model}/views/${view.id}`)
 assert.equal(output.status(), 200)
 const svg = await output.text()
 const rendered = await page.evaluate(({ svg, sender, receiver, flow }) => {
  const drawing = new DOMParser().parseFromString(svg, 'image/svg+xml')
  const annotationFor = key => drawing.querySelector(`[data-model="${key}"] .diagram-presentation-label`)
  const left = annotationFor(sender)
  const edge = drawing.querySelector(`[data-relation="${flow}"]`)
  return {
   sender: left?.textContent,
   size: ['x', 'y', 'font-size'].map(attribute => left?.getAttribute(attribute)),
   receiver: annotationFor(receiver)?.textContent,
   caption: edge?.querySelector('.relationship-label')?.textContent,
   kind: edge?.getAttribute('data-kind'),
   from: edge?.getAttribute('data-from'),
   to: edge?.getAttribute('data-to'),
  }
 }, { svg, sender, receiver, flow })
 assert.equal(rendered.sender, annotation)
 assert.deepEqual(rendered.size, ['40', '180', '14'])
 assert.equal(rendered.receiver, importedLabel)
 assert.ok(rendered.caption?.includes(caption) && rendered.caption.includes('telemetry'))
 assert.deepEqual([rendered.kind, rendered.from, rendered.to], ['flow', sender, receiver])
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)
 await page.reload()
 await leftAnnotation.waitFor()
 await rightAnnotation.waitFor()
 await edgeText(caption).waitFor()
 await diagnostics.locator('summary').click()
 await shapeNotice('hexagon').waitFor()
 assert.equal(await shapeNotice('cylinder').count(), 0)
}

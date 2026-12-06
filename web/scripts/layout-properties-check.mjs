import assert from 'node:assert/strict'

export async function verifyGraphicalLayout(page, model, base) {
 const viewId = base.id
 const layout = page.getByLabel('Layout properties', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const frame = diagram.locator('.diagram-scope-frame')
 const waitForFrame = (width, height) => page.waitForFunction(({ width, height }) => {
  const frame = document.querySelector('.diagram-scope-frame')
  return frame?.style.width === `${width}px` && frame.style.height === `${height}px`
 }, { width, height })
 const enterNumber = async (label, number) => {
  const input = layout.getByRole('spinbutton', { name: label, exact: true })
  await input.fill(String(number))
  await input.press('Enter')
 }
 if (!await layout.isVisible()) {
  await page.getByLabel('Diagram actions', { exact: true }).click()
  await page.getByRole('button', { name: 'Layout properties', exact: true }).click()
 }
 const target = layout.getByLabel('Settings target')
 await target.selectOption('enclosure')
 const theme = page.getByRole('button', { name: 'Toggle theme', exact: true })
 const initialTheme = await page.locator('html').getAttribute('data-theme')
 if (initialTheme !== 'dark') await theme.click()
 assert.equal(await page.locator('html').getAttribute('data-theme'), 'dark')
 await enterNumber('X', 58)
 await enterNumber('Y', 60)
 await layout.getByLabel('Boundary kind').selectOption('tier')
 await target.selectOption('')
 await enterNumber('Canvas width', 1800)
 await enterNumber('Canvas height', 1120)
 await waitForFrame(1800, 1120)
 const updatingPreview = page.getByText('Updating preview…', { exact: true })
 await updatingPreview.waitFor({ state: 'hidden' })

 const viewport = diagram.locator('.react-flow__viewport')
 const transform = await viewport.evaluate(node => node.style.transform)
 const canvas = await diagram.boundingBox()
 assert.ok(canvas, 'the diagram viewport is visible before updating the canvas bounds')
 const preview = url => url.href.startsWith(`${model}/views/preview?`)
 let resumePreview
 const pending = new Promise(resolve => { resumePreview = resolve })
 const pausePreview = async route => {
  await pending
  await route.continue()
 }
 await page.route(preview, pausePreview, { times: 1 })
 try {
  await layout.getByRole('button', { name: 'Fit canvas to contents', exact: true }).click()
  await updatingPreview.waitFor()
  assert.deepEqual(await diagram.boundingBox(), canvas, 'updating the preview leaves the viewport bounds unchanged')
 } finally {
  resumePreview()
  await waitForFrame(1128, 383)
 }
 assert.equal(await viewport.evaluate(node => node.style.transform), transform)
 assert.equal(await frame.evaluate(node => node.style.left), '34px')
 await page.getByRole('button', { name: 'Undo', exact: true }).click()
 await waitForFrame(1800, 1120)
 await page.getByRole('button', { name: 'Redo', exact: true }).click()
 await waitForFrame(1128, 383)
 await page.getByRole('button', { name: 'Undo', exact: true }).click()
 await waitForFrame(1800, 1120)
 await enterNumber('Canvas width', 200)
 await page.getByRole('alert').filter({ hasText: 'would clip diagram contents' }).waitFor()
 assert.equal(await layout.getByRole('spinbutton', { name: 'Canvas width', exact: true }).inputValue(), '1800')
 if (initialTheme !== 'dark') await theme.click()
 const response = page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT')
 await page.getByRole('button', { name: 'Save views', exact: true }).click()
 assert.ok((await response).ok())
 const saved = (await (await page.request.get(`${model}/views`)).json()).views.find(view => view.id === viewId)
 assert.deepEqual(saved.boundaries[0], { ...base.boundaries[0], x: 58, y: 60, kind: 'tier' })
 assert.deepEqual(saved.nodes, base.nodes.map(node => ({ ...node, x: node.x + 30, y: node.y + 30 })))
 const svg = await (await page.request.get(`${model}/views/${viewId}`)).text()
 assert.match(svg, /viewBox="0 0 1800 1120"/)
 assert.match(svg, /data-boundary-kind="tier"/)
 await page.reload()
 await waitForFrame(1800, 1120)
}

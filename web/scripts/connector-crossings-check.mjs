import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { tmpdir } from 'node:os'
import { join } from 'node:path'
import { promisify } from 'node:util'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyConnectorCrossings(page, base, binary) {
 const name = 'ConnectorCrossings.sysml'
 const subject = 'ConnectorCrossings'
 const west = `${subject}::west`, east = `${subject}::east`
 const north = `${subject}::north`, south = `${subject}::south`
 const across = `${subject}::across`, down = `${subject}::down`
 const source = `package ConnectorCrossings {
    part west;
    part east;
    part north;
    part south;
    dependency across from west to east;
    dependency down from north to south;
}
`
 const view = {
  id: 'crossings', title: 'Independent routes', owner: '.', subject, presentation: true, width: 1000, height: 720,
  boundaries: [
   { id: 'outer', label: 'Outer group', x: 40, y: 60, width: 920, height: 620 },
   { id: 'inner', label: 'Inner group', parent: 'outer', x: 70, y: 252, width: 860, height: 196 },
  ],
  nodes: [
   { element: west, parent: 'inner', x: 100, y: 290, width: 160, height: 100 },
   { element: east, parent: 'inner', x: 740, y: 290, width: 160, height: 100 },
   { element: north, parent: 'outer', x: 410, y: 105, width: 180, height: 100 },
   { element: south, parent: 'outer', x: 410, y: 520, width: 180, height: 100 },
  ],
  edges: [
   { element: across, from: west, to: east, points: [[260, 340], [740, 340]], label: [340, 327], routeMoved: true },
   { element: down, from: north, to: south, points: [[500, 205], [500, 520]], label: [535, 244], routeMoved: true },
  ],
 }
 const config = { version: 2, views: [view] }
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Connector crossing fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`, model = `${files}/${name}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const saved = await page.request.put(`${model}/views`, { data: config, headers: { 'If-Match': revision } })
 assert.ok(saved.ok(), await saved.text())
 const exportURL = `${model}/views/${view.id}`
 const endpoint = await page.request.get(exportURL)
 assert.ok(endpoint.ok(), await endpoint.text())
 const canonicalSVG = await endpoint.text()
 assert.match(canonicalSVG, /data-boundary="inner"[^>]+data-parent="outer"/)
 assert.match(canonicalSVG, /<circle cx="500" cy="340" r="4\.5" fill="black"\/>/)

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name, view: view.id })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const edge = id => diagram.locator(`.react-flow__edge[data-id="${id}"] .diagram-relationship[data-kind="dependency"]`)
 const assertCrossing = async () => {
  const horizontal = edge(across).locator('path.relationship-line[mask]')
  const vertical = edge(down).locator('path.relationship-line')
  await horizontal.waitFor({ state: 'attached' })
  await vertical.waitFor({ state: 'attached' })
  const geometry = await horizontal.evaluate(line => {
   const mask = line.closest('.diagram-relationship').querySelector('mask')
   return {
    path: line.getAttribute('d'), maskResolves: line.getAttribute('mask') === `url(#${mask.id})`,
    circles: Array.from(mask.querySelectorAll('circle'), circle => [circle.cx.baseVal.value, circle.cy.baseVal.value, circle.r.baseVal.value]),
   }
  })
  assert.deepEqual(geometry, { path: 'M260 340 L740 340', maskResolves: true, circles: [[500, 340, 4.5]] })
  assert.equal(await vertical.getAttribute('d'), 'M500 205 L500 520')
  assert.equal(await vertical.getAttribute('mask'), null, 'the perpendicular connector must stay continuous')
  await diagram.locator('.react-flow__node[data-id="annotation:inner"]').waitFor()
 }

 await views.selectOption('model')
 await page.getByLabel('Model scope', { exact: true }).selectOption({ label: subject })
 await page.getByLabel('Diagram projection', { exact: true }).selectOption('interconnection')
 for (const id of [across, down]) await edge(id).locator('path.relationship-line').waitFor({ state: 'attached' })
 await views.selectOption({ label: view.title })
 await assertCrossing()

 const fit = diagram.getByRole('button', { name: 'Fit diagram to window', exact: true })
 const themeToggle = page.getByRole('button', { name: 'Toggle theme', exact: true })
 for (const theme of ['light', 'dark']) {
  if (await page.locator('html').getAttribute('data-theme') !== theme) await themeToggle.click()
  assert.equal(await page.locator('html').getAttribute('data-theme'), theme)
  for (const mode of ['Diagram', 'Split']) {
   await page.getByRole('button', { name: mode, exact: true }).click()
   await fit.click()
   await assertCrossing()
   const canvas = await diagram.locator('.react-flow').boundingBox()
   const frame = await diagram.locator('.react-flow__node[data-id="annotation:outer"]').boundingBox()
   assert.ok(canvas && frame && frame.x >= canvas.x && frame.y >= canvas.y &&
    frame.x + frame.width <= canvas.x + canvas.width && frame.y + frame.height <= canvas.y + canvas.height,
   'Fit diagram must keep the nested groups and enclosed crossing within the canvas')
  }
  await page.getByLabel('Diagram actions', { exact: true }).click()
  const [download] = await Promise.all([
   page.waitForEvent('download'),
   page.getByRole('button', { name: 'Download SVG', exact: true }).click(),
  ])
  assert.equal(download.suggestedFilename(), `${view.id}.svg`)
  const exported = await readFile(await download.path(), 'utf8')
  assert.equal(exported, canonicalSVG.replace('data-theme="light"', `data-theme="${theme}"`))
 }

 await page.reload()
 await assertCrossing()
 assert.equal(await (await page.request.get(exportURL)).text(), canonicalSVG, 'reopening must produce identical SVG')
 const reopened = await (await page.request.get(model)).json()
 assert.equal(reopened.content, source, 'view and theme changes must leave the native source unchanged')
 assert.equal(reopened.revision, revision)
 const layout = await (await page.request.get(`${model}/views`)).text()
 assert.deepEqual(JSON.parse(layout).views[0], view, 'presentation actions must preserve the stored geometry')
 await assertAuthoringNativeValidation(page, model, [name])

 const scratch = await mkdtemp(join(tmpdir(), 'skyview-crossing-export-'))
 try {
  const input = join(scratch, name), sidecar = join(scratch, '.ConnectorCrossings.views.json'), output = join(scratch, 'crossings.svg')
  await writeFile(input, source)
  await writeFile(sidecar, layout)
  await promisify(execFile)(binary, ['render', '-in', input, '-views', sidecar, '-view', view.id, '-out', output])
  assert.equal(await readFile(output, 'utf8'), canonicalSVG, 'the offline renderer must draw the same crossing')
 } finally {
  await rm(scratch, { recursive: true, force: true })
 }
}

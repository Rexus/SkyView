import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

const declaration = 'Definitions.sysml'
const consumer = 'Assembly.sysml'
const original = 'Definitions::Sensor'
const renamed = 'Definitions::Probe'
const source = 'package Definitions { part def Sensor; }\n'
const consumingSource = 'package Assembly { part sensor : Definitions::Sensor; }\n'

export async function verifyPropertiesProjectRename(page, base) {
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Project rename fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`
 const model = `${files}/${declaration}`
 for (const [name, content] of [[declaration, source], [consumer, consumingSource]]) {
  const created = await page.request.post(files, { data: { name, content } })
  assert.equal(created.status(), 201, await created.text())
 }
 const { revision } = await (await page.request.get(model)).json()
 const view = { id: 'sensor-layout', title: 'Sensor layout', owner: '.', subject: 'Definitions', presentation: true,
  width: 800, height: 480, nodes: [{ element: original, x: 110, y: 120, width: 240, height: 145 }], edges: [] }
 const written = await page.request.put(`${model}/views`, {
  data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
 })
 assert.ok(written.ok(), await written.text())
 const initialLayout = await (await page.request.get(`${model}/views`)).text()
 const readSources = async () => Promise.all([model, `${files}/${consumer}`].map(async url => (await page.request.get(`${url}/download`)).text()))

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: declaration })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 await page.getByLabel('Diagram view', { exact: true }).selectOption({ label: view.title })
 const diagram = page.getByLabel('Interactive SysML diagram')
 const card = key => diagram.locator(`[data-view-key="${key}"]`)
 await card(original).click()
 const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
 if (!await properties.isVisible()) await page.getByRole('button', { name: 'Element properties', exact: true }).click()
 await properties.getByRole('button', { name: 'Rename symbol…', exact: true }).click()
 const dialog = page.getByRole('dialog', { name: 'Rename symbol', exact: true })
 await dialog.getByLabel('New name').fill('Probe')
 await dialog.getByRole('button', { name: 'Cancel', exact: true }).click()
 assert.deepEqual(await readSources(), [source, consumingSource])

 await page.waitForFunction(async path => {
  const fileList = await fetch(path)
  const { sourceIndex } = await fileList.json()
  return sourceIndex?.state === 'ready'
 }, files, { timeout: 120000, polling: 500 })
 const previewURL = `${model}/rename-preview`
 let previewRetried = false
 await page.route(previewURL, async route => {
  previewRetried = true
  await route.fulfill({ status: 429, headers: { 'Retry-After': '1' },
   json: { error: 'Native checker is busy. Retry shortly.' } })
 }, { times: 1 })
 await properties.getByRole('button', { name: 'Rename symbol…', exact: true }).click()
 await dialog.getByLabel('New name').fill('Probe')
 const [preview] = await Promise.all([
  page.waitForResponse(resp => resp.url() === previewURL && resp.request().method() === 'POST' && resp.status() !== 429,
   { timeout: 155000 }),
  dialog.getByRole('button', { name: 'Preview changes', exact: true }).click(),
 ])
 assert.ok(previewRetried, 'preview should retry the busy checker')
 assert.ok(preview.ok(), await preview.text())
 await dialog.getByText('2 changes in 2 files.', { exact: true }).waitFor()
 assert.deepEqual(await readSources(), [source, consumingSource], 'preview should leave both files untouched')
 await dialog.getByRole('button', { name: 'Apply and save', exact: true }).click()
 await card(renamed).waitFor()
 assert.deepEqual(await readSources(), [source.replace('Sensor', 'Probe'), consumingSource.replace('Sensor', 'Probe')])
 const updatedLayout = (await (await page.request.get(`${model}/views`)).json()).views[0]
 assert.deepEqual(updatedLayout.nodes[0], { ...view.nodes[0], element: renamed })
 const svg = await (await page.request.get(`${model}/views/${view.id}`)).text()
 assert.match(svg, /Probe/)

 const toolbar = page.locator('.diagram-toolbar')
 const replay = async direction => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === `${model}/rename-replay` && item.request().method() === 'POST'),
   toolbar.getByRole('button', { name: direction, exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
 }
 await replay('Undo')
 await card(original).waitFor()
 assert.deepEqual(await readSources(), [source, consumingSource])
 assert.equal(await (await page.request.get(`${model}/views`)).text(), initialLayout)
 await replay('Redo')
 await card(renamed).waitFor()
 assert.deepEqual(await readSources(), [source.replace('Sensor', 'Probe'), consumingSource.replace('Sensor', 'Probe')])
 await assertAuthoringNativeValidation(page, model, [declaration, consumer])
}

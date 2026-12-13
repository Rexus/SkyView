import assert from 'node:assert/strict'
import { assertAuthoringNativeValidation } from './authoring-native-check.mjs'

export async function verifyRealizationLibrary(page, base) {
  const projects = new URL('/api/projects', base).href
  const clone = await page.request.post(projects, {
    data: { name: 'SkyViewAaC assistance fixture', example: 'architecture-storefront' },
  })
  assert.equal(clone.status(), 201, await clone.text())
  const { id, defaultView } = await clone.json()
  assert.equal(defaultView?.id, 'system-overall')
  const files = `${projects}/${id}/files`
  const methodology = await page.request.get(`${projects}/${id}/methodology`)
  assert.ok(methodology.ok(), await methodology.text())
  const { realizationLibrary } = await methodology.json()
  const implementation = realizationLibrary?.definitions.find(item => item.qualifiedName === 'SkyViewAaC::Core::Implementation')
  assert.equal(realizationLibrary?.status, 'available')
  assert.ok(implementation?.appliesTo.includes('PartUsage'))
  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: defaultView.file, view: defaultView.id })
  const libraryLoaded = page.waitForResponse(response => response.url() === `${projects}/${id}/methodology` && response.ok())
  await page.goto(address.href)
  await libraryLoaded
  const tour = page.getByRole('button', { name: 'Close guided tour', exact: true })
  await tour.waitFor({ timeout: 3000 }).catch(() => undefined)
  if (await tour.isVisible()) await tour.press('Enter')
  const diagram = page.getByLabel('Interactive SysML diagram')
  const gatewaySelector = '[data-view-key="Storefront::StorefrontSystem::gateway"]'
  const gateway = diagram.locator(gatewaySelector)
  const index = async () => (await (await page.request.get(files)).json()).sourceIndex
  await page.waitForFunction(async url => (await (await fetch(url)).json()).sourceIndex?.state === 'ready', files,
    { timeout: 160_000, polling: 500 })
  const runs = (await index()).nativeRuns
  await gateway.click()
  const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
  if (!await properties.isVisible()) await page.getByRole('button', { name: 'Element properties', exact: true }).press('Enter')
  await properties.getByText('SkyViewAaC library', { exact: true }).press('Enter')
  await properties.getByRole('button', { name: 'Core::Implementation', exact: true }).press('Enter')
  const definition = page.getByRole('dialog', { name: 'SkyViewAaC.sysml', exact: true })
  await definition.locator('.cm-activeLine').filter({ hasText: /metadata def Implementation\s*\{/ }).waitFor()
  await definition.getByRole('button', { name: 'Close', exact: true }).press('Escape')
  await definition.waitFor({ state: 'hidden' })
  await diagram.locator('.react-flow__node').filter({ has: page.locator(gatewaySelector) }).press('Shift+F10')
  await page.getByRole('menuitem', { name: 'SkyViewAaC library', exact: true }).click()
  await page.getByRole('menuitem', { name: 'Open Core::Implementation definition', exact: true }).press('Enter')
  await definition.waitFor()
  await definition.getByRole('button', { name: 'Close', exact: true }).click()
  assert.equal((await index()).nativeRuns, runs, 'browse-only library assistance should reuse the project index')

  const file = 'models/LibraryCheck.sysml'
  const source = 'package LibraryCheck {\n    part def Candidate {\n        \n    }\n}\n'
  const added = await page.request.post(files, { data: { name: file, content: source } })
  assert.equal(added.status(), 201, await added.text())
  address.search = new URLSearchParams({ project: id, file })
  await page.goto(address.href)
  if (await tour.isVisible()) await tour.press('Enter')
  await page.getByRole('button', { name: 'Code', exact: true }).press('Enter')
  const editor = page.locator('.source-editor:not([data-preparing]) .cm-content')
  await editor.waitFor()
  await page.locator('.source-index-notice').waitFor({ state: 'hidden', timeout: 160_000 })
  await editor.press('Control+Home')
  await editor.press('ArrowDown')
  await editor.press('ArrowDown')
  await editor.press('End')
  await page.keyboard.insertText('@Imp')
  await editor.press('Control+Space')
  await page.locator('.cm-completionLabel').filter({ hasText: /^Implementation$/ }).waitFor()
  // CodeMirror ignores input for the first 75 ms after opening the completion list.
  await page.waitForTimeout(100)
  await editor.press('Tab')
  await editor.locator('.cm-line').filter({ hasText: '@SkyViewAaC::Core::Implementation' }).waitFor()
  await page.keyboard.insertText(` {
            'language' = SkyViewAaC::Core::ImplementationLanguage::go;
            module = "library_check";
            sourcePath = "src/library_check";
        }`)
  const model = `${files}/${encodeURIComponent(file)}`
  const [saved] = await Promise.all([
    page.waitForResponse(response => response.url() === model && response.request().method() === 'PUT'),
    page.getByRole('button', { name: 'Save', exact: true }).first().press('Enter'),
  ])
  assert.ok(saved.ok(), await saved.text())
  assert.match(await (await page.request.get(`${model}/download`)).text(), /@SkyViewAaC::Core::Implementation\s*\{/)
  await assertAuthoringNativeValidation(page, model, [file, realizationLibrary.path])
}

import assert from 'node:assert/strict'
import { execFile } from 'node:child_process'
import { mkdir, readFile, writeFile } from 'node:fs/promises'
import { dirname, join } from 'node:path'
import { promisify } from 'node:util'

const primary = 'picker-primary'
const secondary = 'picker-secondary'
const nested = 'Vehicle Team/Cart Design'
const modelFile = 'model/CartDesign.sysml'
const approvedLater = 'picker-live-approved'
const liveProject = 'Live Cart'
const requestedName = 'Cart design review'
const tabsInOrder = ['New project', 'Local', 'Git', 'Upload']

const postTo = path => response => new URL(response.url()).pathname === path && response.request().method() === 'POST'
const button = (container, name) => container.getByRole('button', { name, exact: true })

async function assertFocus(control) {
 await control.evaluate(element => {
  if (element !== document.activeElement) throw new Error('Expected focus on the active control')
 })
}

async function assertFitsDialog(dialog) {
 assert.equal(await dialog.evaluate(element => {
  const { left, right } = element.getBoundingClientRect()
  return left >= 0 && right <= window.innerWidth && element.scrollWidth <= element.clientWidth
 }), true,
  'the dialog must fit a narrow viewport without horizontal scrolling')
}

async function browseFolders(page, local) {
 await button(local, 'Browse…').press('Enter')
 const chooser = page.getByRole('dialog', { name: 'Browse folders', exact: true })
 await chooser.waitFor()
 assert.equal(await chooser.getAttribute('aria-modal'), 'true')
 await page.waitForFunction(() => {
  const active = document.activeElement?.closest('[role="dialog"]')
  const title = active && document.getElementById(active.getAttribute('aria-labelledby'))
  return title?.textContent === 'Browse folders'
 })
 return chooser
}

async function finishBrowsing(chooser, local, action = 'Select folder') {
 await button(chooser, action).press('Enter')
 await chooser.waitFor({ state: 'hidden' })
 await assertFocus(button(local, 'Browse…'))
}

async function assertOpenedLocalProject(page, base, expectedName, expectedFile) {
 await page.waitForURL(url => /^local-folder-[a-f0-9]{24}$/.test(url.searchParams.get('project') ?? ''))
 const id = new URL(page.url()).searchParams.get('project')
 const catalog = await page.request.get(new URL('/api/projects', base).href)
 assert.equal(catalog.status(), 200)
 const project = (await catalog.json()).projects.find(item => item.id === id)
 assert.deepEqual([project?.name, project?.origin.kind], [expectedName, 'local-folder'])
 const files = await page.request.get(new URL(`/api/projects/${id}/files`, base).href)
 assert.equal(files.status(), 200)
 assert.ok((await files.json()).files.some(file => file.name === expectedFile), `missing ${expectedFile} in ${expectedName}`)
 return id
}

export async function prepareLocalFolderPickerFixture(workspace, fixtureDirectory) {
 const folder = join(workspace, '.picker-fixture')
 const primaryFolder = join(folder, primary)
 const secondaryFolder = join(folder, secondary)
 await mkdir(join(primaryFolder, nested, 'model'), { recursive: true })
 await mkdir(join(primaryFolder, 'Archive'), { recursive: true })
 await mkdir(secondaryFolder, { recursive: true })
 const writableModel = join(primaryFolder, nested, modelFile)
 await writeFile(writableModel, 'package CartDesign { part cart; }\n')
 const approvalFolder = join(fixtureDirectory, 'approved-later')
 await mkdir(join(approvalFolder, liveProject, 'model'), { recursive: true })
 await writeFile(join(approvalFolder, liveProject, 'model', 'ApprovedCart.sysml'), 'package ApprovedCart { part cart; }\n')
 return {
  args: ['-project-root', `${primary}=${primaryFolder}`, '-project-root', `${secondary}=${secondaryFolder}`, '-local-folder-approvals'],
  approvalFolder, writableModel,
 }
}

export async function verifyLiveFolderApproval(page, base, { binary, workspace, approvalFolder }) {
 await page.goto(base.href)
 const closeTour = page.getByRole('button', { name: 'Close guided tour', exact: true })
 if (await closeTour.isVisible()) await closeTour.click()
 await page.getByRole('button', { name: 'Add project', exact: true }).click()
 const dialog = page.getByRole('dialog', { name: 'Add project', exact: true })
 await dialog.getByRole('tab', { name: 'Local', exact: true }).press('Enter')
 const local = dialog.getByRole('tabpanel', { name: 'Local', exact: true })
 const chooser = await browseFolders(page, local)
 const locations = chooser.getByRole('list', { name: 'Approved locations', exact: true })
 await locations.getByRole('button', { name: primary, exact: true }).waitFor()
 const later = locations.getByRole('button', { name: approvedLater, exact: true })
 assert.equal(await later.count(), 0)
 await chooser.getByText('Authorize a server location', { exact: true }).waitFor()

 await promisify(execFile)(binary, [
  'local-folder', 'authorize', '-workspace', workspace, '-name', approvedLater, '-directory', approvalFolder,
 ])
 assert.equal(await later.count(), 0, 'the browser retains the open location list before refresh')
 await button(chooser, 'Refresh approved locations').press('Enter')
 await later.press('Enter')
 await chooser.getByRole('list', { name: 'Subfolders', exact: true })
  .getByRole('button', { name: liveProject, exact: true }).press('Enter')
 await chooser.getByRole('navigation', { name: 'Folder location' }).getByText(liveProject, { exact: true }).waitFor()
 await finishBrowsing(chooser, local)
 const [response] = await Promise.all([
  page.waitForResponse(postTo('/api/projects/local')),
  button(local, 'Open folder').press('Enter'),
 ])
 assert.equal(response.status(), 201, 'the server registers the approved folder')
 assert.deepEqual(response.request().postDataJSON(), { root: approvedLater, path: liveProject, name: '' })
 await assertOpenedLocalProject(page, base, liveProject, 'model/ApprovedCart.sysml')
}

export async function verifyEngineeringProjectTemplate(page, base) {
 await page.goto(base.href)
 const closeTour = button(page, 'Close guided tour')
 if (await closeTour.isVisible()) await closeTour.click()
 await button(page, 'Add project').press('Enter')
 const dialog = page.getByRole('dialog', { name: 'Add project', exact: true })
 const form = dialog.getByRole('tabpanel', { name: 'New project', exact: true })
 const startingPoint = form.getByRole('combobox', { name: 'Starting point', exact: true })
 const choices = startingPoint.locator('optgroup[label="Engineering templates"] option')
 await choices.first().waitFor({ state: 'attached' })
 assert.deepEqual((await choices.evaluateAll(options => options.map(option => option.value))).sort(),
  ['template:cyber-physical', 'template:guided-mbse', 'template:professional-mbse', 'template:software-architecture'])
 const projectURL = new URL('/api/projects', base).href
 const projectIDs = async () => {
  const response = await page.request.get(projectURL)
  assert.ok(response.ok(), await response.text())
  return (await response.json()).projects.map(project => project.id).sort()
 }
 const before = await projectIDs()
 await startingPoint.selectOption('template:guided-mbse')
 const packageName = form.getByRole('textbox', { name: 'Root package (optional)', exact: true })
 const preview = button(form, 'Preview files')
 const previewPath = '/api/project-templates/preview'
 await packageName.fill('123')
 const [refused] = await Promise.all([page.waitForResponse(postTo(previewPath)), preview.press('Enter')])
 assert.ok(refused.status() >= 400 && refused.status() < 500, 'the server rejects an invalid package name')
 await form.getByRole('alert').waitFor()
 await packageName.fill('FlightControl')
 const [reviewed] = await Promise.all([page.waitForResponse(postTo(previewPath)), preview.press('Enter')])
 assert.ok(reviewed.ok(), await reviewed.text())
 assert.deepEqual(reviewed.request().postDataJSON(), { template: 'guided-mbse', rootPackage: 'FlightControl' })
 const files = form.getByRole('list', { name: 'Files to create', exact: true })
 await files.getByText('models/FlightControl.sysml', { exact: true }).waitFor()
 assert.deepEqual(await projectIDs(), before, 'preview does not change the project catalogue')
 await startingPoint.selectOption('template:software-architecture')
 await files.waitFor({ state: 'hidden' })
 await form.getByRole('textbox', { name: 'Project name', exact: true }).fill('Flight controls template')
 const [created] = await Promise.all([page.waitForResponse(postTo('/api/projects')), button(form, 'Create project').press('Enter')])
 assert.equal(created.status(), 201)
 assert.deepEqual(created.request().postDataJSON(), { name: 'Flight controls template', template: 'software-architecture', rootPackage: 'FlightControl' })
 await page.waitForURL(url => !before.includes(url.searchParams.get('project')) && url.searchParams.has('project'))
 const project = new URL(page.url()).searchParams.get('project')
 const modelURL = new URL(`/api/projects/${project}/files/models%2FFlightControl.sysml`, base).href
 const source = await page.request.get(modelURL)
 assert.ok(source.ok(), await source.text())
 const initialSource = (await source.json()).content
 assert.match(initialSource, /\bpackage FlightControl\b/)
 const initialView = await (await page.request.get(`${modelURL}/views`)).text()
 await page.getByLabel('Project actions', { exact: true }).press('Enter')
 await page.getByRole('button', { name: 'Project settings', exact: true, disabled: false }).press('Enter')
 const settings = page.getByRole('region', { name: 'Project settings', exact: true })
 await settings.getByText('Naming conventions', { exact: true }).click()
 await settings.getByRole('combobox', { name: 'Model file names', exact: true }).selectOption('snake-case')
 await button(settings, 'Preview methodology').press('Enter')
 await button(settings, 'Apply methodology settings').press('Enter')
 await settings.getByText('Methodology settings saved.', { exact: true }).waitFor()
 assert.deepEqual((await (await page.request.get(new URL(`/api/projects/${project}/methodology`, base).href)).json()).settings.naming.files,
  { style: 'snake-case', enforcement: 'advisory' })
 await button(settings, 'Add engineering packages').press('Enter')
 await settings.getByRole('checkbox', { name: 'Analysis', exact: true }).check()
 await button(settings, 'Preview package additions').press('Enter')
 await settings.getByText('FlightControl::Analysis', { exact: true }).waitFor()
 assert.equal((await (await page.request.get(modelURL)).json()).content, initialSource)
 await button(settings, 'Apply package additions').press('Enter')
 await settings.getByText('Added one package in models/FlightControl.sysml.', { exact: true }).waitFor()
 assert.match((await (await page.request.get(modelURL)).json()).content, /\bpackage Analysis\b/)
 assert.equal(await (await page.request.get(`${modelURL}/views`)).text(), initialView)
}

export async function verifyLocalFolderPicker(page, base, { writableModel }) {
 await page.goto(base.href)
 const closeTour = page.getByRole('button', { name: 'Close guided tour', exact: true })
 if (await closeTour.isVisible()) await closeTour.click()
 const addProject = button(page, 'Add project')
 const dialog = page.getByRole('dialog', { name: 'Add project', exact: true })
 const localFolder = dialog.getByRole('tab', { name: 'Local', exact: true })
 const local = dialog.getByRole('tabpanel', { name: 'Local', exact: true })
 const open = button(local, 'Open folder')
 const name = local.getByRole('textbox', { name: 'Project name', exact: true })
 const directory = local.getByRole('textbox', { name: 'Project directory', exact: true })
 const desktop = page.viewportSize()
 const registrations = []
 const registered = request => {
  if (new URL(request.url()).pathname === '/api/projects/local' && request.method() === 'POST') {
   registrations.push(request.postDataJSON())
  }
 }
 page.on('request', registered)
 try {
  for (const theme of ['light', 'dark']) {
   const html = page.locator('html')
   if (await html.getAttribute('data-theme') !== theme) await button(page, 'Toggle theme').press('Enter')
   await page.waitForFunction(value => document.documentElement.dataset.theme === value, theme)
   await addProject.click()
   for (const size of [desktop, { width: 430, height: 760 }].filter(Boolean)) {
    await page.setViewportSize(size)
    const tabs = dialog.getByRole('tablist', { name: 'Add a project', exact: true })
    assert.deepEqual((await tabs.getByRole('tab').allTextContents()).map(text => text.trim()), tabsInOrder)
    await assertFitsDialog(dialog)
   }
   await dialog.getByRole('tab', { selected: true }).press('Home')
   const firstTab = dialog.getByRole('tab', { name: 'New project', selected: true })
   await assertFocus(firstTab)
   await firstTab.press('ArrowRight')
   assert.equal(await localFolder.getAttribute('aria-selected'), 'true')
   await assertFocus(localFolder)
   assert.equal(await local.getAttribute('id'), await localFolder.getAttribute('aria-controls'))
   assert.equal(await local.getByRole('list', { name: 'Approved locations', exact: true }).count(), 0)
   assert.equal(await open.isEnabled(), false)
   const chooser = await browseFolders(page, local)
   await assertFitsDialog(chooser)
   await finishBrowsing(chooser, local, 'Cancel')
   assert.equal(await directory.inputValue(), '')
   assert.equal(registrations.length, 0, 'opening and cancelling Browse must not register a project')
   await button(dialog, 'Close').press('Enter')
   await dialog.waitFor({ state: 'hidden' })
  }

  await addProject.click()
  await localFolder.press('Enter')
  await name.fill(requestedName)
  assert.equal(await open.isEnabled(), false)
  const chooser = await browseFolders(page, local)
  const locations = chooser.getByRole('list', { name: 'Approved locations', exact: true })
  const outerDialog = page.getByRole('dialog', { name: 'Add project', exact: true, includeHidden: true })
  assert.equal(await outerDialog.evaluate(element => Boolean(element.closest('[inert]'))), true,
   'Add project must be inert while the separate modal has focus')
  const secondLocation = locations.getByRole('button', { name: secondary, exact: true })
  await secondLocation.press('Enter')
  await chooser.getByText('No subfolders', { exact: true }).waitFor()
  await button(chooser, 'Locations').press('Enter')
  await assertFocus(secondLocation)
  await secondLocation.press('Home')
  const firstLocation = locations.getByRole('button', { name: primary, exact: true })
  await assertFocus(firstLocation)
  await firstLocation.press('Enter')
  const subfolders = chooser.getByRole('list', { name: 'Subfolders', exact: true })
  const archive = subfolders.getByRole('button', { name: 'Archive', exact: true })
  await archive.waitFor()
  await archive.press('ArrowDown')
  const team = subfolders.getByRole('button', { name: 'Vehicle Team', exact: true })
  await assertFocus(team)
  await team.press('Enter')
  const design = subfolders.getByRole('button', { name: 'Cart Design', exact: true })
  await design.click()
  assert.equal(await design.getAttribute('aria-pressed'), 'true')
  await design.dblclick()
  const breadcrumbs = chooser.getByRole('navigation', { name: 'Folder location' })
  await breadcrumbs.getByText('Cart Design', { exact: true }).waitFor()
  assert.equal(await button(chooser, 'Select folder').isEnabled(), true)
  const added = subfolders.getByRole('button', { name: 'Added later', exact: true })
  assert.equal(await added.count(), 0)
  await mkdir(join(dirname(dirname(writableModel)), 'Added later'))
  await button(chooser, 'Refresh folder').click()
  await added.waitFor()

  const path = chooser.getByRole('textbox', { name: 'Server folder path', exact: true })
  await path.fill('Unavailable folder')
  const select = button(chooser, 'Select folder')
  assert.equal(await select.isEnabled(), false)
  await path.press('Enter')
  await chooser.getByText('The folder is unavailable or cannot be opened', { exact: true }).waitFor()
  assert.equal(await select.isEnabled(), false)
  assert.equal(registrations.length, 0)
  await button(chooser, 'Parent folder').press('Enter')
  await subfolders.getByRole('button', { name: 'Cart Design', exact: true }).waitFor()
  await path.fill(nested)
  await path.press('Enter')
  await breadcrumbs.getByText('Cart Design', { exact: true }).waitFor()
  assert.equal(await select.isEnabled(), true)
  await button(chooser, 'Parent folder').press('Enter')
  await design.click()
  assert.equal(await design.getAttribute('aria-pressed'), 'true')
  await finishBrowsing(chooser, local)
  assert.ok((await directory.inputValue()).includes(nested), 'the parent must display the selected server directory')
  const selectedDirectory = await directory.inputValue()
  assert.equal(await name.inputValue(), requestedName)
  assert.equal(registrations.length, 0, 'Select folder must not register a project')

  const cancelled = await browseFolders(page, local)
  await button(cancelled, 'Locations').press('Enter')
  await cancelled.getByRole('list', { name: 'Approved locations', exact: true }).getByRole('button', { name: secondary, exact: true }).press('Enter')
  await cancelled.getByText('No subfolders', { exact: true }).waitFor()
  await page.keyboard.press('Escape')
  await cancelled.waitFor({ state: 'hidden' })
  await assertFocus(button(local, 'Browse…'))
  assert.equal(await directory.inputValue(), selectedDirectory, 'cancelled browsing preserves the last selected directory')
  assert.equal(registrations.length, 0)
  if (desktop) await page.setViewportSize(desktop)

  const [response] = await Promise.all([
   page.waitForResponse(postTo('/api/projects/local')),
   open.press('Enter'),
  ])
  assert.equal(response.status(), 201, 'the server registers the selected folder')
  assert.deepEqual(registrations, [{ root: primary, path: nested, name: requestedName }])
  const id = await assertOpenedLocalProject(page, base, requestedName, modelFile)
  const model = new URL(`/api/projects/${id}/files/${encodeURIComponent(modelFile)}`, base).href
  const { revision, content } = await (await page.request.get(model)).json()
  const changed = content.replace('part cart;', 'part cart; part controller;')
  assert.notEqual(changed, content)
  const saved = await page.request.put(model, { data: { content: changed }, headers: { 'If-Match': revision } })
  assert.ok(saved.ok(), await saved.text())
  assert.equal(await readFile(writableModel, 'utf8'), changed, 'save must update the original folder file')
  const before = (await (await page.request.get(`${model}/history`)).json()).revisions
  assert.ok(before.length > 0)

  await addProject.click()
  await localFolder.press('Enter')
  await name.fill('Attempted rename while reopening')
  const recent = await browseFolders(page, local)
  await recent.getByRole('list', { name: 'Recent folders' }).getByRole('button', { name: `${primary} / ${nested}`, exact: true }).click()
  await recent.getByRole('navigation', { name: 'Folder location' }).getByText('Cart Design', { exact: true }).waitFor()
  await finishBrowsing(recent, local)
  assert.equal(registrations.length, 1, 'selecting a recent folder must wait for Open folder')
  const [reopened] = await Promise.all([
   page.waitForResponse(postTo('/api/projects/local')),
   open.press('Enter'),
  ])
  assert.equal(reopened.status(), 200, 'a recent folder must reuse its existing registration')
  const reopenedProject = await reopened.json()
  assert.equal(reopenedProject.id, id)
  assert.equal(reopenedProject.name, requestedName, 'a name entered during reopening must not rename an existing project')
  await dialog.waitFor({ state: 'hidden' })
  assert.deepEqual((await (await page.request.get(`${model}/history`)).json()).revisions, before)
  assert.equal(await readFile(writableModel, 'utf8'), changed)
 } finally {
  page.off('request', registered)
 }
 await verifyUnavailableLocalMode(page, base, addProject, dialog, localFolder, local)
 await verifyProjectTemplatesAndUpload(page, base, addProject, dialog)
}

async function verifyUnavailableLocalMode(page, base, addProject, dialog, localFolder, local) {
 const catalog = new URL('/api/projects', base).href
 const unavailable = async route => {
  if (route.request().method() !== 'GET') return route.fallback()
  const response = await route.fetch()
  await route.fulfill({ response, json: { ...await response.json(), localFolders: false } })
 }
 await page.route(catalog, unavailable)
 try {
  const refreshed = page.waitForResponse(response => response.url() === catalog && response.request().method() === 'GET')
  await page.evaluate(() => window.dispatchEvent(new Event('focus')))
  assert.equal((await (await refreshed).json()).localFolders, false)
  await addProject.click()
  await localFolder.press('Enter')
  await local.getByText(/Local folders are unavailable in this session/).waitFor()
  assert.equal(await button(local, 'Browse…').isEnabled(), false)
  assert.equal(await button(local, 'Open folder').isEnabled(), false)
  const help = button(local, 'Help for Project directory')
  await help.press('Enter')
  await local.getByRole('region', { name: 'Project directory help' }).getByRole('button', { name: 'Read in user guide' }).waitFor()
  await button(dialog, 'Close').press('Enter')
  await dialog.waitFor({ state: 'hidden' })
 } finally {
  await page.unroute(catalog, unavailable)
 }
}

async function verifyProjectTemplatesAndUpload(page, base, addProject, dialog) {
 const catalog = new URL('/api/projects', base).href
 const submit = async (control, path) => {
  const previous = new URL(page.url()).searchParams.get('project')
  const [response] = await Promise.all([page.waitForResponse(postTo(path)), control.press('Enter')])
  assert.equal(response.status(), 201, `POST ${path} failed`)
  await page.waitForURL(url => url.searchParams.has('project') && url.searchParams.get('project') !== previous)
  const current = new URL(page.url()).searchParams.get('project')
  const listing = await page.request.get(catalog)
  assert.ok(listing.ok(), `Project catalog returned HTTP ${listing.status()}`)
  const project = (await listing.json()).projects.find(entry => entry.id === current)
  assert.ok(project, `Opened project ${current} is missing from the catalog`)
  return { project, body: path === '/api/projects' ? response.request().postDataJSON() : undefined }
 }
 const projectModel = (id, name) => new URL(`/api/projects/${id}/files/${encodeURIComponent(name)}`, base).href
 const openTab = async tab => {
  await addProject.click()
  await dialog.getByRole('tab', { name: tab, exact: true }).press('Enter')
  return dialog.getByRole('tabpanel', { name: tab, exact: true })
 }
 const startingPoint = panel => panel.getByRole('combobox', { name: /^Starting point\b/ })
 const title = panel => panel.getByRole('textbox', { name: 'Project name', exact: true })
 const blank = await openTab('New project')
 assert.equal(await startingPoint(blank).inputValue(), '')
 assert.equal(await startingPoint(blank).locator('option', { hasText: 'Blank project' }).count(), 1)
 await title(blank).fill('Blank capture project')
 const createdBlank = await submit(button(blank, 'Create project'), '/api/projects')
 assert.deepEqual(createdBlank.body, { name: 'Blank capture project' })
 assert.equal(createdBlank.project.origin.kind, 'new')
 assert.ok((await page.request.get(projectModel(createdBlank.project.id, 'System.sysml'))).ok())

 const copy = await openTab('New project')
 const example = 'Starter system', starter = 'models/example-model.sysml'
 const originalURL = projectModel('example-starter', starter)
 const originals = await page.request.get(originalURL)
 assert.ok(originals.ok(), await originals.text())
 const { content: originalSource } = await originals.json()
 const catalogue = await page.request.get(new URL('/api/examples', base).href)
 assert.ok(catalogue.ok())
 const examples = (await catalogue.json()).examples
 await startingPoint(copy).selectOption({ label: example })
 assert.equal((await startingPoint(copy).locator('option[value=""]').textContent()).trim(), 'Blank project')
 const exampleOptions = startingPoint(copy).locator('optgroup[label="Bundled examples"] option')
 assert.deepEqual((await exampleOptions.allTextContents()).map(text => text.trim()).sort(), examples.map(item => item.name).sort())
 await title(copy).fill('Independent starter copy')
 const copied = await submit(button(copy, 'Create project'), '/api/projects')
 assert.deepEqual(copied.body, { name: 'Independent starter copy', example: 'starter' })
 assert.equal(copied.project.origin.example, 'starter')
 assert.notEqual(copied.project.id, 'example-starter')
 const copiedURL = projectModel(copied.project.id, starter)
 const { content, revision } = await (await page.request.get(copiedURL)).json()
 assert.equal(content, originalSource)
 const edited = `${content.trimEnd()}\npackage CaptureCopyOnly;\n`
 const updated = await page.request.put(copiedURL, { data: { content: edited }, headers: { 'If-Match': revision } })
 assert.ok(updated.ok(), await updated.text())
 assert.equal((await (await page.request.get(originalURL)).json()).content, originalSource)

 const upload = await openTab('Upload')
 const file = upload.getByLabel('ZIP archive', { exact: true })
 assert.equal(await file.getAttribute('accept'), '.zip,application/zip')
 assert.match(await file.getAttribute('aria-describedby'), /-hint$/)
 const archive = await page.request.get(new URL(`/api/projects/${copied.project.id}/export`, base).href)
 assert.ok(archive.ok(), `ZIP export returned HTTP ${archive.status()}`)
 await file.setInputFiles({ name: 'starter-copy.zip', mimeType: 'application/zip', buffer: await archive.body() })
 await upload.getByRole('textbox', { name: /^Project name/ }).fill('Starter ZIP round trip')
 const imported = await submit(button(upload, 'Import project'), '/api/projects/upload')
 assert.notEqual(imported.project.id, copied.project.id)
 assert.equal(imported.project.name, 'Starter ZIP round trip')
 assert.equal((await (await page.request.get(projectModel(imported.project.id, starter))).json()).content, edited)
}

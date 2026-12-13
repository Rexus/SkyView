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
 await dialog.getByRole('tab', { name: 'Local folder', exact: true }).press('Enter')
 const locations = dialog.getByRole('list', { name: 'Approved locations', exact: true })
 await locations.getByRole('button', { name: primary, exact: true }).waitFor()
 const later = locations.getByRole('button', { name: approvedLater, exact: true })
 assert.equal(await later.count(), 0)
 await dialog.getByText('Authorize a server location', { exact: true }).waitFor()

 await promisify(execFile)(binary, [
  'local-folder', 'authorize', '-workspace', workspace, '-name', approvedLater, '-directory', approvalFolder,
 ])
 assert.equal(await later.count(), 0, 'the browser retains the open location list before refresh')
 await dialog.getByRole('button', { name: 'Refresh approved locations', exact: true }).press('Enter')
 await later.press('Enter')
 await dialog.getByRole('list', { name: 'Subfolders', exact: true })
  .getByRole('button', { name: liveProject, exact: true }).press('Enter')
 await dialog.getByRole('navigation', { name: 'Folder location' }).getByText(liveProject, { exact: true }).waitFor()
 const [response] = await Promise.all([
  page.waitForResponse(item => new URL(item.url()).pathname === '/api/projects/local' && item.request().method() === 'POST'),
  dialog.getByRole('button', { name: 'Open folder', exact: true }).press('Enter'),
 ])
 assert.equal(response.status(), 201, 'the server registers the approved folder')
 assert.deepEqual(response.request().postDataJSON(), { root: approvedLater, path: liveProject, name: '' })
 await assertOpenedLocalProject(page, base, liveProject, 'model/ApprovedCart.sysml')
}

export async function verifyLocalFolderPicker(page, base, { writableModel }) {
 await page.goto(base.href)
 const closeTour = page.getByRole('button', { name: 'Close guided tour', exact: true })
 if (await closeTour.isVisible()) await closeTour.click()
 const addProject = page.getByRole('button', { name: 'Add project', exact: true })
 await addProject.click()
 const dialog = page.getByRole('dialog', { name: 'Add project', exact: true })
 const localFolder = dialog.getByRole('tab', { name: 'Local folder', exact: true })
 await localFolder.press('Enter')
 const open = dialog.getByRole('button', { name: 'Open folder', exact: true })
 const locations = dialog.getByRole('list', { name: 'Approved locations', exact: true })
 await locations.getByRole('button', { name: primary, exact: true }).waitFor()
 await dialog.getByRole('button', { name: 'Close', exact: true }).press('Enter')
 const toggleTheme = page.getByRole('button', { name: 'Toggle theme', exact: true })
 const priorTheme = await page.locator('html').getAttribute('data-theme')
 await toggleTheme.press('Enter')
 assert.notEqual(await page.locator('html').getAttribute('data-theme'), priorTheme)
 await addProject.click()
 await localFolder.press('Enter')
 const desktop = page.viewportSize()
 await page.setViewportSize({ width: 430, height: 760 })
 await locations.getByRole('button', { name: primary, exact: true }).waitFor()
 assert.equal(await open.isEnabled(), false)
 const registrations = []
 const registered = request => {
  if (new URL(request.url()).pathname === '/api/projects/local' && request.method() === 'POST') {
   registrations.push(request.postDataJSON())
  }
 }
 page.on('request', registered)
 try {
  const secondLocation = locations.getByRole('button', { name: secondary, exact: true })
  await secondLocation.press('Enter')
  await dialog.getByText('No subfolders', { exact: true }).waitFor()
  await dialog.getByRole('button', { name: 'Locations', exact: true }).press('Enter')
  assert.equal(await secondLocation.evaluate(button => button === document.activeElement), true)
  await secondLocation.press('Home')
  const firstLocation = locations.getByRole('button', { name: primary, exact: true })
  assert.equal(await firstLocation.evaluate(button => button === document.activeElement), true)
  await firstLocation.press('Enter')
  const subfolders = dialog.getByRole('list', { name: 'Subfolders', exact: true })
  const archive = subfolders.getByRole('button', { name: 'Archive', exact: true })
  await archive.waitFor()
  await archive.press('ArrowDown')
  const team = subfolders.getByRole('button', { name: 'Vehicle Team', exact: true })
  assert.equal(await team.evaluate(button => button === document.activeElement), true)
  await team.press('Enter')
  const design = subfolders.getByRole('button', { name: 'Cart Design', exact: true })
  await design.click()
  assert.equal(await design.getAttribute('aria-pressed'), 'true')
  await design.dblclick()
  await dialog.getByRole('navigation', { name: 'Folder location' }).getByText('Cart Design', { exact: true }).waitFor()
  assert.equal(await open.isEnabled(), true)
  const added = subfolders.getByRole('button', { name: 'Added later', exact: true })
  assert.equal(await added.count(), 0)
  await mkdir(join(dirname(dirname(writableModel)), 'Added later'))
  await dialog.getByRole('button', { name: 'Refresh folder', exact: true }).click()
  await added.waitFor()

  const path = dialog.getByRole('textbox', { name: 'Server folder path', exact: true })
  await path.fill('Unavailable folder')
  assert.equal(await open.isEnabled(), false)
  await path.press('Enter')
  await dialog.getByText('The folder is unavailable or cannot be opened', { exact: true }).waitFor()
  assert.equal(await open.isEnabled(), false)
  assert.equal(registrations.length, 0)
  await dialog.getByRole('button', { name: 'Parent folder', exact: true }).press('Enter')
  await subfolders.getByRole('button', { name: 'Cart Design', exact: true }).waitFor()
  await path.fill(nested)
  await path.press('Enter')
  await dialog.getByRole('navigation', { name: 'Folder location' }).getByText('Cart Design', { exact: true }).waitFor()
  assert.equal(await open.isEnabled(), true)
  await dialog.getByRole('button', { name: 'Parent folder', exact: true }).press('Enter')
  await design.click()
  assert.equal(await design.getAttribute('aria-pressed'), 'true')
  assert.equal(await dialog.evaluate(element => element.scrollWidth <= element.clientWidth), true,
   'the folder chooser must fit a narrow dialog without horizontal scrolling')
  if (desktop) await page.setViewportSize(desktop)

  const [response] = await Promise.all([
   page.waitForResponse(item => new URL(item.url()).pathname === '/api/projects/local' && item.request().method() === 'POST'),
   open.press('Enter'),
  ])
  assert.equal(response.status(), 201, 'the server registers the selected folder')
  assert.deepEqual(registrations, [{ root: primary, path: nested, name: '' }])
  const id = await assertOpenedLocalProject(page, base, 'Cart Design', modelFile)

  await addProject.click()
  await localFolder.press('Enter')
  await dialog.getByRole('list', { name: 'Recent folders' }).getByRole('button', { name: `${primary} / ${nested}`, exact: true }).click()
  await dialog.getByRole('navigation', { name: 'Folder location' }).getByText('Cart Design', { exact: true }).waitFor()
  const [reopened] = await Promise.all([
   page.waitForResponse(item => new URL(item.url()).pathname === '/api/projects/local' && item.request().method() === 'POST'),
   open.press('Enter'),
  ])
  assert.equal(reopened.status(), 200, 'a recent folder must reuse its existing registration')
  assert.equal((await reopened.json()).id, id)
  await dialog.waitFor({ state: 'hidden' })

  const model = new URL(`/api/projects/${id}/files/${encodeURIComponent(modelFile)}`, base).href
  const { revision, content } = await (await page.request.get(model)).json()
  const changed = content.replace('part cart;', 'part cart; part controller;')
  assert.notEqual(changed, content)
  const saved = await page.request.put(model, { data: { content: changed }, headers: { 'If-Match': revision } })
  assert.ok(saved.ok(), await saved.text())
  assert.equal(await readFile(writableModel, 'utf8'), changed, 'save must update the original folder file')
 } finally {
  page.off('request', registered)
 }
}

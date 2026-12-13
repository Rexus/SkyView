import assert from 'node:assert/strict'

export async function verifyEngineeringAssistance(page, base) {
  const projectURL = new URL('/api/projects', base).href
  const initial = await page.request.post(projectURL, {
    data: { name: 'Engineering guidance fixture', template: 'guided-mbse', rootPackage: 'GuidanceFixture' },
  })
  assert.equal(initial.status(), 201, await initial.text())
  const { id, defaultView } = await initial.json()
  assert.ok(defaultView, 'The template should open its saved System overall view')
  const files = `${projectURL}/${id}/files`
  const name = 'Requirements.sysml'
  const source = 'package GuidanceRequirements { requirement checkEmergencyStop; }\n'
  const added = await page.request.post(files, { data: { name, content: source } })
  assert.equal(added.status(), 201, await added.text())
  const prefURL = new URL('/api/help/assistance', base).href
  const tourURL = new URL('/api/help/tour', base).href
  const tour = async () => (await (await page.request.get(tourURL)).json()).enabled
  const initialTour = await tour()
  const initialProfile = await (await page.request.get(prefURL)).json()
  assert.equal(initialProfile.settings.mode, 'tips')

  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: defaultView.file, view: defaultView.id })
  await page.goto(address.href)
  const menu = page.getByLabel('Help', { exact: true })
  const closeTour = page.getByRole('button', { name: 'Close guided tour', exact: true })
  const dismissTour = async () => {
    await closeTour.waitFor({ timeout: 3000 }).catch(() => undefined)
    if (await closeTour.isVisible()) await closeTour.click()
  }
  await dismissTour()
  const openDialog = async name => {
    await menu.press('Enter')
    await page.getByRole('button', { name, exact: true }).press('Enter')
    const dialog = page.getByRole('dialog', { name, exact: true })
    await dialog.waitFor()
    return dialog
  }
  const settings = await openDialog('Assistance settings')
  const mode = settings.getByRole('combobox', { name: 'Assistance mode', exact: true })
  const discipline = label => settings.getByRole('combobox', { name: label, exact: true })
  const apply = settings.getByRole('button', { name: 'Apply assistance settings', exact: true })
  const saved = () => page.waitForResponse(response => response.url() === prefURL && response.request().method() === 'PUT')
  const save = async () => {
    const [response] = await Promise.all([saved(), apply.press('Enter')])
    assert.ok(response.ok(), `Assistance settings returned ${response.status()}`)
    return response
  }
  await mode.selectOption('custom')
  await discipline('Requirements').selectOption('off')
  await discipline('SysML syntax').selectOption('guided')
  assert.deepEqual(await (await page.request.get(prefURL)).json(), initialProfile, 'Editing controls is read-only')
  const updated = await save()
  assert.equal(updated.request().headers()['if-match'], initialProfile.revision)
  const custom = (await updated.json()).settings
  assert.equal(custom.mode, 'custom')
  assert.equal(custom.disciplines.requirements, 'off')
  assert.equal(custom.disciplines.syntax, 'guided')

  await page.reload()
  await dismissTour()
  await openDialog('Assistance settings')
  assert.equal(await mode.inputValue(), 'custom')
  assert.equal(await discipline('Requirements').inputValue(), 'off')
  assert.equal(await discipline('SysML syntax').inputValue(), 'guided')
  await mode.selectOption('professional')
  assert.equal((await (await save()).json()).settings.mode, 'professional')
  await settings.getByRole('button', { name: 'Close', exact: true }).press('Escape')
  await settings.waitFor({ state: 'hidden' })

  const overview = await openDialog('Engineering overview')
  const openRequirement = overview.getByRole('button', { name: /Open .*checkEmergencyStop in Requirements\.sysml$/ })
  await openRequirement.waitFor({ timeout: 180_000 })
  await openRequirement.press('Enter')
  await page.locator('.project-model-file[data-active="true"][title="Requirements.sysml"]').waitFor()
  await openDialog('Engineering overview')
  await overview.getByRole('button', { name: /Open .*checkEmergencyStop in Model diagram$/ }).press('Enter')
  await page.waitForURL(url => url.searchParams.get('file') === name &&
    url.searchParams.get('scope') === 'GuidanceRequirements::checkEmergencyStop')
  await openDialog('Engineering overview')
  await overview.getByRole('button', { name: `Open System overall in ${defaultView.file}`, exact: true }).press('Enter')
  await page.waitForURL(url => url.searchParams.get('file') === defaultView.file && url.searchParams.get('view') === defaultView.id)
  assert.equal(await (await page.request.get(`${files}/${name}/download`)).text(), source)
  assert.equal(await tour(), initialTour, 'Engineering assistance preserves the account tour setting')

  await page.request.put(prefURL, {
    headers: { 'If-Match': (await (await page.request.get(prefURL)).json()).revision },
    data: initialProfile.settings,
  }).then(response => assert.ok(response.ok(), 'Restore the initial assistance settings in the capture workspace'))
}

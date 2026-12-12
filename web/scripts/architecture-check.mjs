import assert from 'node:assert/strict'

export async function verifyArchitectureJourney(page, base) {
  const location = new URL(base)
  location.searchParams.set('workspace', 'examples')
  location.searchParams.set('project', 'example-skyview-architecture')
  await page.route('**/*', route =>
    new URL(route.request().url()).origin === location.origin ? route.continue() : route.abort())
  await page.goto(location.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  await page.getByText('Bundled example · Read only', { exact: true }).waitFor()

  const views = page.getByRole('combobox', { name: 'Diagram view', exact: true })
  const diagram = page.getByLabel('Interactive SysML diagram')
  await views.locator('option:checked').filter({ hasText: 'System overall' }).waitFor({ state: 'attached' })
  await diagram.locator('.react-flow__node[data-id="SkyViewArchitecture::browser"]').waitFor()
  await views.selectOption({ label: 'Project data and trust' })
  await diagram.locator('.react-flow__node[data-id="SkyViewArchitecture::projectStorage"]').waitFor()
  await page.getByLabel('Diagram actions', { exact: true }).click()
  const svgDownload = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Download SVG', exact: true }).click()
  assert.equal((await svgDownload).suggestedFilename(), 'project-boundaries.svg')

  const projectActions = page.getByLabel('Project actions', { exact: true })
  await projectActions.click()
  await page.getByRole('button', { name: 'Duplicate project', exact: true }).click()
  const duplicate = page.getByRole('dialog', { name: 'Duplicate project' })
  await duplicate.getByLabel('Project name', { exact: true }).fill('Architecture practice')
  await duplicate.getByRole('button', { name: 'Duplicate project', exact: true }).click()
  await page.waitForURL(url => url.searchParams.has('project') && !url.searchParams.get('project').startsWith('example-'))
  await views.locator('option:checked').filter({ hasText: 'System overall' }).waitFor({ state: 'attached' })

  await page.getByRole('button', { name: 'Code', exact: true }).click()
  const editor = page.locator('.source-editor .cm-content[contenteditable="true"]')
  await editor.press('Control+End')
  await editor.press('Enter')
  await page.keyboard.insertText('package ExampleNotes;')
  const saved = page.waitForResponse(response => response.request().method() === 'PUT' &&
    decodeURIComponent(response.url()).endsWith('/files/models/SkyView.sysml') && response.ok())
  await page.getByRole('button', { name: 'Save', exact: true }).click()
  assert.match((await (await saved).json()).content, /package ExampleNotes;/)

  await projectActions.click()
  const zipDownload = page.waitForEvent('download')
  await page.getByRole('button', { name: 'Export project', exact: true }).click()
  assert.match((await zipDownload).suggestedFilename(), /\.zip$/)
}

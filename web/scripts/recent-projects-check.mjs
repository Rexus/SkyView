import assert from 'node:assert/strict'

export async function verifyRecentProjectsNavigation(page, base) {
  const api = new URL('/api/projects', base).href
  const createProject = async name => {
    const response = await page.request.post(api, { data: { name } })
    assert.equal(response.status(), 201, await response.text())
    return (await response.json()).id
  }
  const createFile = async (project, name, content) => {
    const response = await page.request.post(`${api}/${project}/files`, { data: { name, content } })
    assert.equal(response.status(), 201, await response.text())
    return response.json()
  }
  const project = await createProject('Recent project')
  const other = await createProject('Recent comparison')
  await createFile(project, 'Alpha.sysml', 'package Alpha { part fixed; }')
  const { revision } = await createFile(project, 'Zeta.sysml', 'package Zeta { part probe; }')
  await createFile(other, 'Zeta.sysml', 'package Comparison { part other; }')
  const view = { id: 'probe-overview', title: 'Probe overview', owner: '.', subject: 'Zeta',
    presentation: true, width: 400, height: 240,
    nodes: [{ element: 'Zeta::probe', x: 40, y: 60, width: 200, height: 100 }], edges: [] }
  const model = `${api}/${project}/files/Zeta.sysml`
  const saved = await page.request.put(`${model}/views`, {
    headers: { 'If-Match': revision }, data: { version: 2, views: [view] },
  })
  assert.ok(saved.ok(), await saved.text())
  const url = new URL(base)
  url.search = new URLSearchParams({ project, file: 'Zeta.sysml', view: view.id })
  await page.goto(url.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  const picker = page.getByLabel('Diagram view', { exact: true })
  const diagram = page.getByLabel('Interactive SysML diagram')
  const split = page.getByRole('button', { name: 'Split', exact: true })
  await diagram.locator('[data-native-id="Zeta::probe"]').waitFor()
  await split.click()
  await page.locator('.cm-content').getByText(/Zeta/).first().waitFor()
  const openProject = async id => {
    await Promise.all([
      page.waitForURL(address => address.searchParams.get('project') === id),
      page.locator('#active-project').selectOption(id),
    ])
  }
  await openProject(other)
  await page.getByTitle('Zeta.sysml', { exact: true }).click()
  await diagram.locator('[data-native-id="Comparison::other"]').waitFor()
  assert.equal(await picker.inputValue(), 'model')
  await openProject(project)
  await page.waitForURL(address => address.searchParams.get('file') === 'Zeta.sysml')
  await diagram.locator('[data-native-id="Zeta::probe"]').waitFor()
  assert.equal(await split.getAttribute('aria-pressed'), 'true')
  assert.equal(await picker.inputValue(), 'view:' + view.id)

  await openProject(other)
  await diagram.locator('[data-native-id="Comparison::other"]').waitFor()
  const deleted = await page.request.delete(model)
  assert.ok(deleted.ok(), await deleted.text())
  await openProject(project)
  await page.waitForURL(address => address.searchParams.get('file') === 'Alpha.sysml')
  await diagram.locator('[data-native-id="Alpha::fixed"]').waitFor()
  assert.equal(await picker.inputValue(), 'model')
}

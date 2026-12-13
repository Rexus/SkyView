import assert from 'node:assert/strict'
import { readFile, realpath, rename, writeFile } from 'node:fs/promises'
import { isAbsolute, join, relative, sep } from 'node:path'

const filename = 'Coverage.sysml'
const peerFile = 'Presentation.sysml'
const source = `package Coverage {
    port def Signal;
    part rig {
        part sender { attribute budget : ScalarValues::Integer; port output : Signal; }
        part receiver { port input : Signal; }
        part spare { port input : Signal; }
        connection telemetry connect sender.output to receiver.input;
        connection intentionallyOmitted connect sender.output to receiver.input;
        connect (sender.output, receiver.input, spare.input);
    }
}
`
const relation = 'Coverage::rig::telemetry'
const omitted = 'Coverage::rig::intentionallyOmitted'
const sender = 'Coverage::rig::sender'
const receiver = 'Coverage::rig::receiver'
const qualify = element => `file:${filename}#${element}`

export async function verifyViewCoverage(page, base, workspace) {
  const projects = new URL('/api/projects', base).href
  const created = await page.request.post(projects, { data: { name: 'Model view coverage fixture' } })
  assert.equal(created.status(), 201, await created.text())
  const { id } = await created.json()
  const files = `${projects}/${id}/files`
  const target = `${files}/${filename}`
  const peer = `${files}/${peerFile}`
  for (const [name, content] of [[filename, source], [peerFile, 'package Presentation;\n']]) {
    const response = await page.request.post(files, { data: { name, content } })
    assert.equal(response.status(), 201, await response.text())
  }
  const createView = (subject, title, element) => ({
    id: 'overview', title, owner: '.', subject, presentation: true, width: 900, height: 440,
    compartments: { attributes: 'hide' },
    nodes: [
      { element: element(sender), x: 65, y: 120, width: 270, height: 160 },
      { element: element(receiver), x: 510, y: 120, width: 270, height: 160 },
    ],
    edges: [{ element: element(relation), from: element(sender), to: element(receiver),
      points: [[335, 180], [510, 180]], label: [420, 170] }],
  })
  const firstView = createView('Coverage::rig', 'Local overview', value => value)
  firstView.omittedEdges = [{ ...firstView.edges[0], element: omitted }]
  const otherView = createView('Presentation', 'Cross-file overview', qualify)
  for (const [file, view] of [[target, firstView], [peer, otherView]]) {
    const { revision } = await (await page.request.get(file)).json()
    const saved = await page.request.put(`${file}/views`, {
      data: { version: 2, views: [view] }, headers: { 'If-Match': revision },
    })
    assert.equal(saved.status(), 200, await saved.text())
  }
  const health = await page.request.get(new URL('/api/health', base).href)
  assert.ok(health.ok(), await health.text())
  assert.equal((await health.json()).workspace, workspace)
  assert.match(id, /^project-[a-f0-9]+$/)
  const root = await realpath(join(workspace, 'projects', id))
  const inside = relative(await realpath(workspace), root)
  assert.ok(inside && !isAbsolute(inside) && inside.split(sep)[0] !== '..',
    'Only modify fixtures created inside the disposable capture workspace')
  const sourcePath = join(root, filename)
  const firstSidecar = join(root, '.Coverage.views.json')
  const otherSidecar = join(root, '.Presentation.views.json')
  const [original, firstBytes, otherBytes] =
    await Promise.all([sourcePath, firstSidecar, otherSidecar].map(path => readFile(path, 'utf8')))
  assert.equal(original, source)
  const externalUpdate = async (path, content) => {
    const staged = `${path}.capture-replacement`
    await writeFile(staged, content, { flag: 'wx' })
    await rename(staged, path)
  }
  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: filename })
  await page.goto(address.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  await page.getByLabel('Model scope', { exact: true }).selectOption('Coverage::rig')
  const open = page.getByRole('button', { name: 'View coverage', exact: true })
  await open.press('Enter')
  assert.equal(await open.getAttribute('aria-pressed'), 'true')
  const panel = page.getByRole('region', { name: 'View coverage', exact: true })
  const row = (name, status, kind) => {
    const statusFilter = status ? `[data-coverage-status="${status}"]` : ''
    return panel.locator(`li[data-coverage-kind="${kind}"]${statusFilter}`).filter({ hasText: name })
  }
  const visible = row('telemetry', 'represented', 'relationship')
  const excluded = row('intentionallyOmitted', 'omitted', 'relationship')
  await visible.getByRole('button', { name: 'Open Local overview in Coverage.sysml' }).waitFor({ timeout: 60_000 })
  await visible.getByRole('button', { name: 'Open Cross-file overview in Presentation.sysml' }).waitFor()
  await excluded.waitFor()
  assert.equal(await excluded.getByRole('button', { name: /^Open / }).count(), 0)
  await row('budget', 'excluded', 'element').waitFor()
  await panel.locator('[data-coverage-status="unsupported"]').first().waitFor()
  const filter = panel.getByRole('searchbox', { name: 'Filter coverage', exact: true })
  await filter.fill('telemetry')
  assert.equal(await excluded.count(), 0)
  await filter.clear()
  const highlight = panel.getByRole('checkbox', { name: 'Highlight coverage gaps', exact: true })
  await highlight.press('Space')
  assert.equal(await highlight.isChecked(), true)
  const diagram = page.getByLabel('Interactive SysML diagram', { exact: true })
  const reportFailure = async (label, error) => {
    const report = await (await page.request.get(`${target}/view-coverage`)).json()
    const inventory = await (await page.request.get(files)).json()
    const active = await (await page.request.get(target)).json()
    const entries = report.entries?.filter(entry => /spare|intentionallyOmitted|newlyAdded/i.test(entry.name))
    const rendered = await diagram.locator('[data-native-id], .react-flow__edge[data-id]').evaluateAll(items =>
      items.map(item => item.getAttribute('data-native-id') || item.getAttribute('data-id')))
    console.error(label, {
      state: report.state, reason: report.reason, index: inventory.sourceIndex, entries, rendered,
      observedProjection: inventory.projectionRevision, sourceRevision: inventory.sourceRevision,
      activeProjection: active.projectionRevision, activeFileRevision: active.revision,
      activeHasNewPart: active.model?.elements.some(element => element.name === 'newlyAdded'),
    })
    throw error
  }
  await diagram.locator('.diagram-coverage-gap').first().waitFor({ state: 'attached' })
    .catch(error => reportFailure('Coverage highlighting failed', error))
  const theme = await page.locator('html').getAttribute('data-theme')
  await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
  assert.notEqual(await page.locator('html').getAttribute('data-theme'), theme)
  await excluded.waitFor()
  await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()

  try {
    await row('spare', 'unrepresented', 'element').first().waitFor({ timeout: 180_000 })
      .catch(error => reportFailure('Coverage inventory did not settle', error))
    const warmIndex = async () => (await (await page.request.get(files)).json()).sourceIndex?.nativeRuns ?? 0
    const runs = await warmIndex()
    for (let count = 0; count < 2; count++) {
      const report = await page.request.get(`${target}/view-coverage`)
      assert.ok(report.ok(), await report.text())
      assert.equal((await report.json()).state, 'ready')
    }
    assert.equal(await warmIndex(), runs, 'warm coverage requests reuse native indexing')
    await externalUpdate(otherSidecar, '{malformed')
    await row('spare', 'unknown', 'element').first().waitFor({ timeout: 30_000 })
    await externalUpdate(otherSidecar, otherBytes)
    await row('spare', 'unrepresented', 'element').first().waitFor({ timeout: 30_000 })

    await externalUpdate(sourcePath, source.replace('part spare', 'part newlyAdded; part spare'))
    await row('newlyAdded', 'unrepresented', 'element').waitFor({ timeout: 60_000 })
      .catch(error => reportFailure('Coverage after an external source edit did not settle', error))
    await externalUpdate(sourcePath, original)
    await row('newlyAdded', undefined, 'element').waitFor({ state: 'hidden', timeout: 60_000 })
  } finally {
    if (await readFile(sourcePath, 'utf8') !== original) await externalUpdate(sourcePath, original)
    if (await readFile(otherSidecar, 'utf8') !== otherBytes) await externalUpdate(otherSidecar, otherBytes)
  }

  await visible.getByRole('button', { name: 'Open Cross-file overview in Presentation.sysml' }).press('Enter')
  await page.waitForURL(url => url.searchParams.get('file') === peerFile && url.searchParams.get('view') === 'overview')
  assert.equal(await page.getByLabel('Diagram view', { exact: true }).inputValue(), 'view:overview')
  await panel.waitFor({ state: 'hidden' })
  assert.deepEqual(await Promise.all([sourcePath, firstSidecar, otherSidecar].map(path => readFile(path, 'utf8'))),
    [original, firstBytes, otherBytes], 'Coverage and navigation preserved native source and saved view bytes')
}

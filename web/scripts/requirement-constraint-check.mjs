import assert from 'node:assert/strict'
import { readFile, realpath, writeFile } from 'node:fs/promises'
import { resolve } from 'node:path'
import { fileURLToPath } from 'node:url'
import { parseArgs } from 'node:util'
import { chromium } from 'playwright'

const name = 'RequirementConstraintPreview.sysml'
const fixture = new URL(`../../internal/standards/testdata/${name}`, import.meta.url)
const proseStart = 'The rig shall stop before the access door is opened.'
const formal = 'true and not false'

export async function verifyRequirementConstraintPreview(page, base, mode = 'candidate') {
  const source = await readFile(fixture, 'utf8')
  const exactRepresentation = source.match(/language "English" \/\*[\s\S]*?\*\//)[0]
  const response = await page.request.post(new URL('/api/projects', base).href, { data: { name: '#142 Constraint preview fixture' } })
  assert.equal(response.status(), 201, await response.text())
  const { id } = await response.json()
  const files = new URL(`/api/projects/${id}/files`, base).href
  const created = await page.request.post(files, { data: { name, content: source } })
  assert.equal(created.status(), 201, await created.text())
  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: name })
  await page.goto(address.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  await page.getByRole('button', { name: 'Requirements', exact: true }).click()
  await page.getByRole('button', { name: 'SafeOperation', exact: true }).click()
  const details = page.getByRole('button', { name: 'Details', exact: true })
  const dialog = page.getByRole('dialog', { name: 'SafeOperation', exact: true })
  const docs = dialog.getByRole('group', { name: 'Documentation view', exact: true })
  const constraintView = dialog.getByRole('group', { name: 'Constraint view', exact: true })
  await details.click()
  const result = { mode }
  if (mode === 'baseline') {
    const raw = dialog.getByRole('button', { name: /^language "English"/ })
    await raw.waitFor()
    assert.equal(await raw.evaluate(element => getComputedStyle(element).fontFamily.toLowerCase().includes('mono')), true)
    const before = await raw.textContent()
    await docs.getByRole('button', { name: 'Code', exact: true }).press('Enter')
    assert.equal(await raw.textContent(), before)
    await docs.getByRole('button', { name: 'Preview', exact: true }).press('Space')
    assert.equal(await raw.textContent(), before)
    assert.equal(await constraintView.count(), 0)
    return { ...result, rawMonospacePersisted: true, documentationToggleOnly: true }
  }

  const themes = []
  for (const theme of ['light', 'dark']) {
    assert.equal(await page.locator('html').getAttribute('data-theme'), theme)
    const required = dialog.getByRole('region', { name: 'Required constraints', exact: true })
    const assumptions = dialog.getByRole('region', { name: 'Assumptions', exact: true })
    const prose = required.locator('.constraint-prose')
    await prose.waitFor()
    const displayed = await prose.textContent()
    assert.ok(displayed.startsWith(proseStart))
    assert.match(displayed, /\n\nRecord every inspection.*\n\* Confirm.*\n  \* Record/)
    assert.doesNotMatch(displayed, /language "English"|\/\*|ordinary comment/)
    assert.match(displayed, /<img src=inspection-marker>/)
    assert.equal(await required.locator('img').count(), 0)
    assert.equal(await assumptions.locator('.constraint-prose').textContent(), 'An operator is present.')
    assert.equal(await required.locator('pre.constraint-expression').textContent(), formal)
    assert.ok(await required.getByText('No constraint body', { exact: true }).isVisible())
    assert.equal(await dialog.locator('.element-doc-preview strong').textContent(), 'Design rationale:')
    const layout = await prose.evaluate(element => {
      const style = getComputedStyle(element)
      const body = element.closest('[role=dialog]')
      body.scrollTop = body.scrollHeight
      return { wraps: style.whiteSpace === 'pre-wrap' && style.overflowWrap === 'anywhere',
        horizontal: body.scrollWidth > body.clientWidth + 1, scrolled: body.scrollTop > 0 }
    })
    assert.deepEqual(layout, { wraps: true, horizontal: false, scrolled: true })

    const code = constraintView.getByRole('button', { name: 'Code', exact: true })
    await code.press('Enter')
    assert.equal(await code.getAttribute('aria-pressed'), 'true')
    assert.equal(await required.locator('pre.constraint-source').textContent(), exactRepresentation)
    assert.match(await assumptions.locator('pre.constraint-source').textContent(), /^rep <'REP-1'> operatingNote language "en"/)
    assert.equal(await required.locator('pre.constraint-expression').textContent(), formal)
    assert.equal(await docs.getByRole('button', { name: 'Preview', exact: true }).getAttribute('aria-pressed'), 'true')
    await docs.getByRole('button', { name: 'Code', exact: true }).press('Enter')
    assert.equal(await required.locator('pre.constraint-source').textContent(), exactRepresentation)
    await constraintView.getByRole('button', { name: 'Preview', exact: true }).press('Space')
    await prose.waitFor()
    assert.equal(await docs.getByRole('button', { name: 'Code', exact: true }).getAttribute('aria-pressed'), 'true')
    await page.keyboard.press('Escape')
    await dialog.waitFor({ state: 'hidden' })
    themes.push(theme)
    if (theme === 'light') {
      await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
      await details.click()
    }
  }

  const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
  if (!await properties.isVisible()) await page.getByRole('button', { name: 'Element properties', exact: true }).click()
  await properties.getByRole('region', { name: 'Required constraints', exact: true }).locator('.constraint-prose').waitFor()
  assert.equal(await properties.getByRole('region', { name: 'Constraint content', exact: true }).count(), 1)
  await properties.getByRole('button', { name: 'operatingProcedure', exact: true }).press('Enter')
  const requiredConstraint = properties.getByRole('region', { name: 'Required constraint', exact: true })
  await requiredConstraint.locator('.constraint-prose').waitFor()
  await properties.getByRole('group', { name: 'Constraint view', exact: true })
    .getByRole('button', { name: 'Code', exact: true }).press('Enter')
  assert.equal(await requiredConstraint.locator('pre.constraint-source').textContent(), exactRepresentation)
  const saved = await page.request.get(`${files}/${name}`)
  assert.equal((await saved.json()).content, source)
  return { ...result, themes, inspector: true, unchangedSource: true }
}

if (resolve(process.argv[1] ?? '') === fileURLToPath(import.meta.url)) {
  const { values: args } = parseArgs({ options: Object.fromEntries(
    ['base', 'workspace', 'mode', 'out'].map(key => [key, { type: 'string' }]),
  ) })
  assert.ok(args.base && args.workspace && args.out && ['baseline', 'candidate'].includes(args.mode),
    'Usage: node web/scripts/requirement-constraint-check.mjs --base <URL> --workspace <path> --mode baseline|candidate --out <new result>')
  const base = new URL(args.base)
  assert.equal(base.href, `http://127.0.0.1:${base.port}/`)
  assert.ok(Number(base.port) >= 1024 && !['5173', '8080', '8081', '8082'].includes(base.port), 'Use a dedicated ephemeral port')
  const health = await fetch(new URL('/api/health', base), { redirect: 'error', signal: AbortSignal.timeout(10_000) })
  assert.ok(health.ok)
  assert.equal((await health.json()).workspace, await realpath(args.workspace))
  const browser = await chromium.launch({ args: ['--disable-dev-shm-usage'] })
  try {
    const page = await browser.newPage({ viewport: { width: 1100, height: 510 }, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    await page.route('**/*', route => new URL(route.request().url()).origin === base.origin ? route.continue() : route.abort())
    const result = await verifyRequirementConstraintPreview(page, base, args.mode)
    assert.deepEqual(errors, [])
    await writeFile(args.out, JSON.stringify(result, null, 2) + '\n', { flag: 'wx' })
  } finally { await browser.close() }
}

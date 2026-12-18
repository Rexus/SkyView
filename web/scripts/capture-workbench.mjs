import assert from 'node:assert/strict'
import { spawn } from 'node:child_process'
import { once } from 'node:events'
import { mkdir, mkdtemp, readFile, rm, writeFile } from 'node:fs/promises'
import { createServer } from 'node:net'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'
import { setTimeout as delay } from 'node:timers/promises'
import { chromium } from 'playwright'
import { verifyArchitectureJourney } from './architecture-check.mjs'
import { verifyHelpJourney } from './help-check.mjs'
import {
  verifyArchitectureLesson, verifyBlankProjectLesson, verifyContextLesson, verifyDetailedDesignLesson,
  verifyRequirementsLesson, verifyVerificationLesson,
} from './blank-project-lesson-check.mjs'
import { verifyFirstModelDiagram, verifyModelDiagramRelationships } from './model-diagram-check.mjs'
import { verifyViewCoverage } from './view-coverage-check.mjs'
import { verifyActionFlowJourney } from './action-flow-check.mjs'
import { verifyCompartmentVisibility } from './compartment-visibility-check.mjs'
import { verifyLayoutResize } from './layout-resize-check.mjs'
import { verifyPresentationFields } from './presentation-fields-check.mjs'
import { verifySavedViewPlacement } from './saved-view-placement-check.mjs'
import { verifyCapturedSource, verifyReloadedSource } from './source-highlight-check.mjs'
import { verifySourceIndexRetry } from './source-index-retry-check.mjs'
import { verifySourceNavigation } from './source-navigation-check.mjs'
import { verifySourceFindReplace } from './source-find-replace-check.mjs'
import { verifyStructuralAuthoring } from './structural-authoring-check.mjs'
import { verifyRelationshipAuthoring } from './relationship-authoring-check.mjs'
import { verifyRelationshipDrawing } from './relationship-drawing-check.mjs'
import { verifyConnectorCrossings } from './connector-crossings-check.mjs'
import { verifyConnectorRouteReset } from './connector-route-reset-check.mjs'
import { verifyPartOwnership } from './part-ownership-check.mjs'
import { verifyTypedFlowAuthoring } from './typed-flow-authoring-check.mjs'
import { verifyAnnotationAuthoring } from './annotation-authoring-check.mjs'
import { verifyPortGestureAuthoring } from './port-gesture-check.mjs'
import { verifyInterfaceAndSuccession } from './core-relationship-check.mjs'
import { verifyMessageAuthoring } from './message-authoring-check.mjs'
import { verifyDerivationAuthoring } from './derivation-authoring-check.mjs'
import { verifyPropertiesProjectRename } from './properties-rename-check.mjs'
import { verifyDiagramChangeReview } from './diagram-change-review-check.mjs'
import { prepareLocalFolderPickerFixture, verifyEngineeringProjectTemplate, verifyLiveFolderApproval, verifyLocalFolderPicker } from './local-folder-picker-check.mjs'
import { verifyRecentProjectsNavigation } from './recent-projects-check.mjs'
import { verifyEngineeringAssistance } from './engineering-assistance-check.mjs'

const [binary, directory] = process.argv.slice(2)
if (!binary || !directory) throw new Error('Usage: capture-workbench.mjs SERVER OUTPUT_DIRECTORY')

const viewport = { width: 1600, height: 900 }
const host = '127.0.0.1'
const fixture = { workspace: 'examples', project: 'example-inspection-drone', file: 'models/InspectionDrone.sysml' }
const scope = 'InspectionDrone::Drone'
const output = resolve(directory)
const lessons = [
  ['first-project.jpg', verifyBlankProjectLesson],
  ['requirements.jpg', verifyRequirementsLesson],
  ['context.jpg', verifyContextLesson],
  ['architecture.jpg', verifyArchitectureLesson],
  ['detailed-design.jpg', verifyDetailedDesignLesson],
  ['verification.jpg', verifyVerificationLesson],
]

const portProbe = createServer().listen(0, host)
await once(portProbe, 'listening')
const { port } = portProbe.address()
await new Promise((done, reject) => portProbe.close(error => error ? reject(error) : done()))
const base = new URL('http://' + host + ':' + port)
const fixtureDirectory = await mkdtemp(join(tmpdir(), 'skyview-screenshot-'))
const workspace = join(fixtureDirectory, 'workspace')
const localFolderFixture = await prepareLocalFolderPickerFixture(workspace, fixtureDirectory)
function startServer() {
  const server = spawn(resolve(binary), ['-addr', base.host, '-workspace', workspace, ...localFolderFixture.args], {
    stdio: 'inherit', env: { ...process.env, SKYVIEW_TRANSPORT: 'http' },
  })
  const stopped = new Promise(done => {
    server.once('close', done)
    server.once('error', error => {
      console.error(error.message)
      done(-1)
    })
  })
  return { server, stopped }
}
let running = startServer()

async function stopServer() {
  const { server, stopped } = running
  if (server.exitCode !== null || !server.pid) return
  server.kill()
  const exited = await Promise.race([stopped.then(() => true), delay(3000, false, { ref: false })])
  if (!exited) {
    server.kill('SIGKILL')
    await stopped
  }
}

async function ready() {
  const { server } = running
  const wait = AbortSignal.timeout(20_000)
  while (!wait.aborted) {
    if (server.exitCode !== null || !server.pid) throw new Error('The screenshot server could not start')
    const response = await fetch(new URL('/api/health', base), { signal: wait }).catch(() => undefined)
    if (response?.ok && (await response.json()).workspace === workspace) return
    await delay(150)
  }
  throw new Error('Timed out waiting for the screenshot workspace')
}

async function restartServer() {
  await stopServer()
  running = startServer()
  await ready()
}

async function capture(page) {
  const location = new URL(base)
  location.search = new URLSearchParams(fixture)
  await page.addInitScript(() => localStorage.setItem('skyview-wait-for-reference-index', 'true'))
  await page.goto(location.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
  await page.getByRole('button', { name: 'Split', exact: true }).click()
  await page.getByLabel('Model scope').selectOption({ label: scope })
  await page.getByLabel('Diagram projection').selectOption({ label: 'Interconnection' })
  await page.getByRole('button', { name: 'Hide sidebar' }).click()
  const diagrams = page.locator('[aria-label="Interactive SysML diagram"]')
  const relationships = diagrams.locator('path.relationship-line')
  await relationships.nth(3).waitFor({ state: 'visible' })
  assert.equal(await relationships.count(), 4, 'expected all four drone connections')
  await page.getByRole('tooltip', { includeHidden: true }).filter({ hasText: 'Verified locally' })
    .waitFor({ state: 'attached', timeout: 45_000 })
  await page.locator('.source-index-notice').waitFor({ state: 'hidden', timeout: 120_000 })
  await page.locator('.source-editor:not([data-preparing]) .cm-content').waitFor({ state: 'visible' })
  const fit = page.getByRole('button', { name: 'Fit diagram to window' })
  await fit.click()
  const controller = diagrams.locator('.react-flow__node[data-id="InspectionDrone::Drone::controller"]')
  await controller.click()
  assert.equal(await diagrams.locator('.react-flow__node').count(), 5, 'expected all five drone components')
  await page.mouse.move(1, 1)
  await page.evaluate(() => document.fonts.ready)
  await verifyCapturedSource(page)
  return page.screenshot({
    type: 'jpeg',
    quality: 90,
    animations: 'disabled',
  })
}

try {
  await ready()
  const about = await fetch(new URL('/api/about', base), { signal: AbortSignal.timeout(10_000) })
  assert.ok(about.ok, 'expected build information from SkyView')
  const { build } = await about.json()
  if (process.env.GITHUB_SHA) assert.equal(build.revision, process.env.GITHUB_SHA)
  const browser = await chromium.launch()
  try {
    const page = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    const errors = []
    page.on('pageerror', error => errors.push(error.message))
    const screenshot = await capture(page)
    await verifyReloadedSource(page)
    assert.deepEqual(errors, [], 'expected no browser errors during the screenshot and syntax checks')
    await page.close()
    const architecture = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    architecture.on('pageerror', error => errors.push(error.message))
    await verifyArchitectureJourney(architecture, base)
    assert.deepEqual(errors, [], 'expected no browser errors during the architecture project checks')
    await architecture.close()
    const helpContext = await browser.newContext({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce', hasTouch: true })
    try {
      const help = await helpContext.newPage()
      help.on('pageerror', error => errors.push(error.message))
      await verifyHelpJourney(help, base, build.version, restartServer)
      assert.deepEqual(errors, [], 'expected no browser errors during the Help checks')
    } finally {
      await helpContext.close()
    }
    const lessonContext = await browser.newContext({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    try {
      lessonContext.on('page', lessonPage => lessonPage.on('pageerror', error => errors.push(error.message)))
      await lessonContext.route('**/*', route =>
        new URL(route.request().url()).origin === base.origin ? route.continue() : route.abort())
      const illustrations = join(output, 'help')
      await mkdir(illustrations, { recursive: true })
      for (const [filename, check] of lessons) {
        const bundled = await lessonContext.request.get(new URL('/help/' + filename, base).href)
        const source = await readFile(new URL('../public/help/' + filename, import.meta.url))
        assert.ok(bundled.ok(), `${filename} is available in the Help bundle`)
        assert.match(bundled.headers()['content-type'], /^image\/jpeg\b/)
        assert.ok(source.equals(await bundled.body()), `${filename} matches the checked-in Help illustration`)
        let captured = false
        await check(await lessonContext.newPage(), base, workspace, async practicePage => {
          assert.equal(new URL(practicePage.url()).origin, base.origin)
          assert.equal(captured, false, `expected a single illustration from ${check.name}`)
          await practicePage.evaluate(() => document.fonts.ready)
          await practicePage.screenshot({ path: join(illustrations, filename), type: 'jpeg', quality: 85, animations: 'disabled' })
          captured = true
        })
        assert.ok(captured, `expected an illustration from ${check.name}`)
        assert.deepEqual(errors, [], `expected no browser errors during ${check.name}`)
        for (const lessonPage of lessonContext.pages()) await lessonPage.close()
      }
    } finally {
      await lessonContext.close()
    }
    for (const check of [verifyFirstModelDiagram, verifyModelDiagramRelationships]) {
      const modelDiagram = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
      modelDiagram.on('pageerror', error => errors.push(error.message))
      await check(modelDiagram, base)
      assert.deepEqual(errors, [], `expected no browser errors during ${check.name}`)
      await modelDiagram.close()
    }
    const coverage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    coverage.on('pageerror', error => errors.push(error.message))
    await verifyViewCoverage(coverage, base, workspace)
    assert.deepEqual(errors, [], 'expected no browser errors during Model view coverage')
    await coverage.close()
    const actionFlow = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    actionFlow.on('pageerror', error => errors.push(error.message))
    await verifyActionFlowJourney(actionFlow, base)
    assert.deepEqual(errors, [], 'expected no browser errors during Action flow checks')
    await actionFlow.close()
    const placement = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    placement.on('pageerror', error => errors.push(error.message))
    await verifySavedViewPlacement(placement, base)
    assert.deepEqual(errors, [], 'expected no browser errors during multi-file saved-view checks')
    await placement.close()
    const resize = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    resize.on('pageerror', error => errors.push(error.message))
    await verifyLayoutResize(resize, base)
    assert.deepEqual(errors, [], 'expected no browser errors during saved-view resizing')
    await resize.close()
    const compartments = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    compartments.on('pageerror', error => errors.push(error.message))
    await verifyCompartmentVisibility(compartments, base)
    assert.deepEqual(errors, [], 'expected no browser errors during compartment visibility checks')
    await compartments.close()
    const presentation = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    presentation.on('pageerror', error => errors.push(error.message))
    await verifyPresentationFields(presentation, base)
    assert.deepEqual(errors, [], 'expected no browser errors during saved presentation field checks')
    await presentation.close()
    const authoring = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    authoring.on('pageerror', error => errors.push(error.message))
    await verifyStructuralAuthoring(authoring, base)
    assert.deepEqual(errors, [], 'expected no browser errors during graphical authoring')
    await authoring.close()
    const relationshipsPage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    relationshipsPage.on('pageerror', error => errors.push(error.message))
    await verifyRelationshipAuthoring(relationshipsPage, base)
    assert.deepEqual(errors, [], 'expected no browser errors during cross-file relationship authoring')
    await relationshipsPage.close()
    for (const check of [verifyPartOwnership, verifyTypedFlowAuthoring, verifyAnnotationAuthoring, verifyPortGestureAuthoring, verifyRelationshipDrawing,
      verifyInterfaceAndSuccession, verifyMessageAuthoring, verifyDerivationAuthoring, verifyPropertiesProjectRename, verifyConnectorRouteReset]) {
      const authoringPage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
      authoringPage.on('pageerror', error => errors.push(error.message))
      await check(authoringPage, base)
      assert.deepEqual(errors, [], `expected no browser errors during ${check.name}`)
      await authoringPage.close()
    }
    const crossingPage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    crossingPage.on('pageerror', error => errors.push(error.message))
    await verifyConnectorCrossings(crossingPage, base, resolve(binary))
    assert.deepEqual(errors, [], 'expected no browser errors during connector crossing verification')
    await crossingPage.close()
    const changeReview = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    changeReview.on('pageerror', error => errors.push(error.message))
    await verifyDiagramChangeReview(changeReview, base)
    assert.deepEqual(errors, [], 'expected no browser errors during diagram change review')
    await changeReview.close()
    for (const check of [verifyLocalFolderPicker, verifyRecentProjectsNavigation, verifyEngineeringProjectTemplate]) {
      const localProjects = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
      localProjects.on('pageerror', error => errors.push(error.message))
      await check(localProjects, base, localFolderFixture)
      assert.deepEqual(errors, [], `expected no browser errors during ${check.name}`)
      await localProjects.close()
    }
    const guidancePage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    guidancePage.on('pageerror', error => errors.push(error.message))
    await verifyEngineeringAssistance(guidancePage, base)
    assert.deepEqual(errors, [], 'expected no browser errors during Engineering guidance')
    await guidancePage.close()
    const approvalPage = await browser.newPage({ viewport, colorScheme: 'light', locale: 'en-US', reducedMotion: 'reduce' })
    approvalPage.on('pageerror', error => errors.push(error.message))
    await verifyLiveFolderApproval(approvalPage, base, { binary: resolve(binary), workspace, approvalFolder: localFolderFixture.approvalFolder })
    assert.deepEqual(errors, [], 'expected no browser errors during live folder approval')
    await approvalPage.close()
    for (const view of ['Code', 'Split']) {
      const references = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
      references.on('pageerror', error => errors.push(error.message))
      await verifySourceIndexRetry(references, base, view)
      assert.deepEqual(errors, [], `expected no browser errors during ${view} reference index retry`)
      await references.close()
      await references.close()
    }
    const navigationPage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    navigationPage.on('pageerror', error => errors.push(error.message))
    await verifySourceNavigation(navigationPage, base)
    assert.deepEqual(errors, [], 'expected no browser errors during cross-file source navigation')
    await navigationPage.close()
    const searchPage = await browser.newPage({ viewport, locale: 'en-US', reducedMotion: 'reduce' })
    searchPage.on('pageerror', error => errors.push(error.message))
    await verifySourceFindReplace(searchPage, base)
    assert.deepEqual(errors, [], 'expected no browser errors during source Find and Replace')
    await searchPage.close()
    await mkdir(output, { recursive: true })
    await writeFile(join(output, 'skyview-workbench.jpg'), screenshot)
    await writeFile(join(output, 'provenance.json'), JSON.stringify({
      capturedAt: new Date().toISOString(),
      revision: build.revision,
      version: build.version,
      browser: browser.version(),
      viewport,
      view: { ...fixture, scope, theme: 'light', mode: 'split', projection: 'interconnection' },
      lessonIllustrations: lessons.map(([filename]) => `help/${filename}`),
      runId: process.env.GITHUB_RUN_ID,
      runAttempt: process.env.GITHUB_RUN_ATTEMPT,
    }, null, 2) + '\n')
  } finally {
    await browser.close()
  }
} finally {
  await stopServer()
  await rm(fixtureDirectory, { recursive: true, force: true })
}

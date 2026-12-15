import assert from 'node:assert/strict'
import { createHash } from 'node:crypto'
import { setTimeout as delay } from 'node:timers/promises'

const practiceFile = 'System.sysml'
const fan = 'System::fan'
const viewTitle = 'Room ventilation'

async function responseJSON(response) {
  if (!response.ok()) assert.fail(await response.text())
  return response.json()
}

function showsLessonOutline(element) {
  const style = getComputedStyle(element)
  return style.getPropertyValue('--practice-active').trim() === '1' &&
    style.outlineStyle === 'solid' && style.outlineWidth === '2px'
}

async function highlighted(page, control, name) {
  const target = control.and(page.locator(`[data-practice-target="${name}"]`))
  await target.waitFor()
  const element = await target.elementHandle()
  try {
    await page.waitForFunction(showsLessonOutline, element, { timeout: 10_000 })
      .catch(error => { throw new Error(`${name} did not show the lesson outline`, { cause: error }) })
  } finally {
    await element.dispose()
  }
  return target
}

async function assertNoLessonOutline(page, message) {
  for (const control of await page.locator('[data-practice-target]').all()) {
    assert.equal(await control.evaluate(showsLessonOutline), false, message)
  }
}

async function assertLessonAction(control, variant) {
  await control.waitFor()
  const { usesVariant, displayed, expected } = await control.evaluate((element, variant) => {
    const style = getComputedStyle(element)
    const token = style.getPropertyValue(variant === 'primary' ? '--accent' : '--danger').trim()
    const canvas = document.createElement('canvas').getContext('2d')
    canvas.fillStyle = variant === 'primary' ? style.backgroundColor : style.color
    const displayed = canvas.fillStyle
    canvas.fillStyle = token
    return { usesVariant: element.classList.contains(`btn-${variant}`), displayed, expected: token && canvas.fillStyle }
  }, variant)
  assert.ok(usesVariant && expected && displayed === expected, `lesson action uses the visible ${variant} style`)
}

async function prepareLessonComparison(original, base, workspace) {
  const health = await responseJSON(await original.request.get(new URL('/api/health', base).href))
  assert.ok(workspace && health.workspace === workspace, 'use the expected disposable workspace')
  const projects = new URL('/api/projects', base).href
  const fixture = await responseJSON(await original.request.post(projects, { data: { name: 'Existing lesson comparison' } }))
  const originalModel = `${projects}/${fixture.id}/files/${practiceFile}`
  const initial = await responseJSON(await original.request.get(originalModel))
  const originalAddress = new URL(base)
  originalAddress.search = new URLSearchParams({ project: fixture.id, file: practiceFile })
  await original.goto(originalAddress.href)
  await original.getByRole('button', { name: 'Code', exact: true }).click()
  const editor = original.locator('.source-editor .cm-content[contenteditable="true"]')
  const draft = 'package UnrelatedUncommittedDraft;'
  await editor.press('Control+End')
  await editor.press('Enter')
  await original.keyboard.insertText(draft)
  await editor.getByText(draft, { exact: true }).waitFor()
  assert.equal(await original.getByRole('button', { name: 'Save', exact: true }).isEnabled(), true)
  const preferenceURLs = ['/api/help/tour', '/api/help/assistance'].map(path => new URL(path, base).href)
  const preferences = () => Promise.all(preferenceURLs.map(async url => responseJSON(await original.request.get(url))))
  const originalPreferences = await preferences()
  const catalog = async () => (await responseJSON(await original.request.get(projects))).projects
  const openGuide = async () => {
    const guide = original.getByRole('dialog', { name: 'SkyView user guide' })
    if (!await guide.isVisible()) {
      await original.getByLabel('Help', { exact: true }).press('Enter')
      await original.getByRole('button', { name: 'User guide', exact: true }).press('Enter')
    }
    return guide
  }
  const launchPractice = async (opener, link, title, projectName) => {
    await opener.bringToFront()
    const [page] = await Promise.all([
      opener.context().waitForEvent('page'),
      link.press('Enter'),
    ])
    const lesson = page.getByRole('region', { name: title, exact: true })
    const create = lesson.getByRole('button', { name: 'Create practice project', exact: true })
    await assertLessonAction(create, 'primary')
    assert.equal(await page.evaluate(() => window.opener === null), true, 'the practice tab has no access to the original tab')
    const [created] = await Promise.all([
      page.waitForResponse(item => item.url() === projects && item.request().method() === 'POST'),
      create.press('Enter'),
    ])
    assert.equal(created.status(), 201, 'the practice project was created')
    await page.waitForURL(address => /^project-[0-9a-f]{16}$/.test(address.searchParams.get('project') ?? ''))
    const id = new URL(page.url()).searchParams.get('project')
    assert.notEqual(id, fixture.id)
    const project = (await catalog()).find(item => item.id === id)
    assert.equal(project?.name, projectName)
    assert.equal(project.origin.kind, 'new')
    const model = `${projects}/${id}/files/${practiceFile}`
    const baseline = await responseJSON(await page.request.get(model))
    return { page, lesson, id, model, baseline }
  }
  const startPractice = async (label, title, projectName, topic) => {
    await original.bringToFront()
    const guide = await openGuide()
    if (topic) {
      await guide.getByRole('navigation', { name: 'Help topics' })
        .getByRole('button', { name: topic, exact: true }).press('Enter')
    }
    return launchPractice(original, guide.getByRole('link', { name: label, exact: true }), title, projectName)
  }
  const restartPractice = async (practice, title, projectName) => {
    const { page, lesson, id, model, baseline } = practice
    await page.bringToFront()
    const saved = await responseJSON(await page.request.get(model))
    const views = await responseJSON(await page.request.get(`${model}/views`))
    const modes = page.locator('.viewbar')
    await modes.getByRole('button', { name: 'Code', exact: true }).click()
    const practiceEditor = page.locator('.source-editor .cm-content[contenteditable="true"]')
    const practiceDraft = 'package UncommittedPracticeDraft;'
    await practiceEditor.press('Control+End')
    await practiceEditor.press('Enter')
    await page.keyboard.insertText(practiceDraft)
    const draftLine = practiceEditor.getByText(practiceDraft, { exact: true })
    await draftLine.waitFor()
    for (const name of ['Close guide', 'Close and remove project']) {
      assert.equal(await lesson.getByRole('button', { name, exact: true }).isDisabled(), true)
    }
    const address = page.url()
    const restarted = await launchPractice(page, lesson.getByRole('link', { name: 'Restart lesson in a new tab', exact: true }),
      title, projectName)
    assert.notEqual(restarted.id, id, 'restart creates a different practice project')
    assert.equal(restarted.baseline.content, baseline.content, 'restart uses the same lesson checkpoint')
    const currentProjects = await catalog()
    assert.ok(currentProjects.some(item => item.id === id), 'the current practice project stays in the catalog')
    assert.ok(currentProjects.some(item => item.id === restarted.id), 'the restarted practice project is in the catalog')
    assert.equal(page.url(), address, 'restart does not navigate the current practice tab')
    const after = await responseJSON(await page.request.get(model))
    assert.deepEqual([after.content, after.revision], [saved.content, saved.revision])
    assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), views)
    assert.deepEqual(await preferences(), originalPreferences)
    await page.bringToFront()
    await draftLine.waitFor()
    await page.locator('.source-toolbar').getByRole('button', { name: 'Revert', exact: true }).press('Enter')
    await draftLine.waitFor({ state: 'hidden' })
    await modes.getByRole('button', { name: 'Diagram', exact: true }).click()
    return restarted
  }

  const assertOriginal = async () => {
    assert.equal(new URL(original.url()).searchParams.get('project'), fixture.id)
    assert.equal(new URL(original.url()).searchParams.get('file'), practiceFile)
    await editor.getByText(draft, { exact: true }).waitFor()
    const saved = await responseJSON(await original.request.get(originalModel))
    assert.deepEqual([saved.content, saved.revision], [initial.content, initial.revision])
    assert.deepEqual(await preferences(), originalPreferences)
    await assertNoLessonOutline(original, 'lesson outlines stay in the practice tab')
  }
  return { initial, catalog, startPractice, restartPractice, assertOriginal, projects }
}

async function verifyNextChapter(page, lesson) {
  const chapters = [
    ['blank-project', 'Your first project'],
    ['requirements', 'System definition and requirements'],
    ['context', 'Use cases and system context'],
    ['architecture', 'System architecture and satisfaction'],
    ['detailed-design', 'Detailed design and connections'],
    ['verification', 'Verification and traceability'],
  ]
  const original = new URL(page.url())
  const current = chapters.findIndex(([id]) => id === original.searchParams.get('lesson'))
  assert.ok(current >= 0, 'the completed guide is a known lesson')
  const next = chapters[current + 1]
  if (!next) {
    assert.equal(await lesson.getByRole('link', { name: /^Next lesson: / }).count(), 0)
    return
  }
  const [id, title] = next
  const link = lesson.getByRole('link', { name: `Next lesson: ${title}`, exact: true })
  const [preview] = await Promise.all([page.context().waitForEvent('page'), link.press('Enter')])
  try {
    await preview.waitForURL(address => address.origin === original.origin && address.searchParams.get('lesson') === id)
    assert.equal(new URL(preview.url()).searchParams.get('project'), '')
    assert.equal(await preview.evaluate(() => window.opener === null), true, 'the next chapter has an independent tab')
    const guide = preview.getByRole('region', { name: title, exact: true })
    await guide.getByRole('button', { name: 'Create practice project', exact: true }).waitFor()
    assert.equal(page.url(), original.href, 'opening the next chapter keeps the completed practice copy open')
    await lesson.getByRole('button', { name: 'Close guide', exact: true }).waitFor()
    await lesson.getByRole('button', { name: 'Close and remove project', exact: true }).waitFor()
  } finally {
    await preview.close()
    await page.bringToFront()
  }
}

async function validateSavedLesson(page, lesson, model, savedModel, illustration) {
  const validate = lesson.getByRole('button', { name: 'Validate saved project', exact: true })
  await (await highlighted(page, validate, 'validate')).press('Enter')
  const validation = page.getByRole('dialog', { name: 'Validate project', exact: true })
  const deadline = Date.now() + 60_000
  let report
  do {
    const validateControl = await highlighted(page, validation.getByRole('button', { name: /^Validate(?: again)?$/ }), 'run-validation')
    const [checked] = await Promise.all([
      page.waitForResponse(item => item.url() === `${model}/validate-native` && item.request().method() === 'POST', { timeout: 155_000 }),
      validateControl.press('Enter'),
    ])
    assert.equal(checked.request().postDataJSON()?.content, undefined, 'validation ran on saved source')
    report = await responseJSON(checked)
    if (report.status !== 'unavailable' || report.error !== 'native checker is busy; retry shortly') break
    await delay(500)
  } while (Date.now() < deadline)
  assert.equal(report.status, 'passed', report.error ?? JSON.stringify(report.diagnostics))
  assert.equal(report.identity.state, 'verified')
  assert.equal(report.filesChecked, 1)
  assert.equal(report.sourceSHA256, createHash('sha256').update(`${practiceFile}\0${savedModel.content}\0`).digest('hex'))
  await validation.getByText(/Project validation passed/).waitFor()
  const closeValidation = validation.getByRole('button', { name: 'Close', exact: true })
  assert.ok(await closeValidation.evaluate(showsLessonOutline), 'a passing check points to the real dialog close button')
  await closeValidation.press('Enter')
  await lesson.getByText('Lesson complete.', { exact: true }).waitFor()
  await illustration?.(page)
  await verifyNextChapter(page, lesson)
  return { sourceSHA256: report.sourceSHA256, lockSHA256: report.identity.lockSHA256, filesChecked: report.filesChecked }
}

export async function verifyBlankProjectLesson(original, base, workspace, illustration) {
  const { initial, catalog, startPractice, restartPractice, assertOriginal, projects } = await prepareLessonComparison(original, base, workspace)
  const start = () => startPractice('Start blank-project lesson', 'Your first project', 'Ventilation practice')
  const practice = await start()
  assert.equal(practice.baseline.content, initial.content, 'the lesson uses the normal blank-project starter')
  assert.ok(!practice.baseline.model.elements.some(item => item.id === fan))
  const { page, lesson, model } = practice
  const reopen = lesson.getByRole('button', { name: 'Reopen saved view', exact: true })
  const validate = lesson.getByRole('button', { name: 'Validate saved project', exact: true })
  const enabled = control => control.and(page.locator('button:enabled'))
  const blocked = async (control, detail) => assert.ok(!await control.isVisible() || await control.isDisabled(), detail)
  const step = name => lesson.and(page.locator(`[data-practice-step="${name}"]`)).waitFor()
  await step('part')
  await blocked(reopen, 'the blank project cannot skip ahead to reopen')
  await blocked(validate, 'validation waits for the saved and reopened view')

  const cube = page.getByLabel('Add model element', { exact: true })
  await (await highlighted(page, cube, 'part-menu')).press('Enter')
  const structure = page.locator('.diagram-model-menu summary').filter({ hasText: /^Structure$/ })
  await (await highlighted(page, structure, 'structure')).press('Enter')
  const addPart = page.getByRole('button', { name: 'Add part', exact: true })
  await (await highlighted(page, addPart, 'add-part')).press('Enter')
  const add = page.getByRole('dialog', { name: 'Add element', exact: true })
  const name = await highlighted(page, add.getByLabel('Name', { exact: true }), 'part-name')
  const beforeAuthoring = await responseJSON(await page.request.get(model))
  assert.deepEqual([beforeAuthoring.content, beforeAuthoring.revision], [initial.content, initial.revision],
    'opening the lesson dialog from the real diagram menu does not write a part')
  assert.equal(await add.getByLabel('Parent container', { exact: true }).locator('option:checked').textContent(), 'System')
  assert.equal(await add.locator('select[data-practice-target="part-kind"]').inputValue(), 'part')
  await name.fill('fan')
  const createPart = await highlighted(page, add.getByRole('button', { name: 'Create element', exact: true }), 'create-part')
  const [authored] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
    createPart.press('Enter'),
  ])
  const element = await responseJSON(authored)
  assert.equal(element.addedElementId, fan)
  assert.match(element.content, /\bpart fan\s*;/)
  const savedModel = await responseJSON(await page.request.get(model))
  assert.deepEqual([savedModel.content, savedModel.revision], [element.content, element.revision])

  const newView = page.getByRole('button', { name: 'New saved view', exact: true })
  await (await highlighted(page, newView, 'new-view')).press('Enter')
  const viewScope = page.locator('.shared-create').getByLabel('Model scope', { exact: true })
  if (await viewScope.locator('option:checked').textContent() !== 'System') {
    await (await highlighted(page, viewScope, 'view-scope')).selectOption({ label: 'System' })
  }
  const createView = page.getByRole('button', { name: 'Create view', exact: true })
  await (await highlighted(page, createView, 'create-view')).press('Enter')
  const diagram = page.getByLabel('Interactive SysML diagram')
  const fanNode = diagram.locator(`[data-native-id="${fan}"]`)
  await fanNode.waitFor()
  const save = async withCue => {
    const control = enabled(page.getByRole('button', { name: 'Save views', exact: true }))
    const button = withCue ? await highlighted(page, control, 'save-view') : control
    const [response] = await Promise.all([
      page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
      button.press('Enter'),
    ])
    assert.ok(response.ok(), await response.text())
    return responseJSON(await page.request.get(`${model}/views`))
  }
  const premature = await save()
  assert.equal(premature.views[0].title, 'System | Design')
  await step('view')
  await blocked(reopen, 'the lesson requires the named ventilation view')
  await blocked(validate, 'saving another view cannot enable validation')

  const diagramActions = page.getByLabel('Diagram actions', { exact: true })
  await (await highlighted(page, diagramActions, 'diagram-actions')).press('Enter')
  const layoutProperties = page.getByRole('button', { name: 'Layout properties', exact: true })
  await (await highlighted(page, layoutProperties, 'layout-properties')).press('Enter')
  const layout = page.getByRole('complementary', { name: 'Layout properties', exact: true })
  const layoutTarget = layout.getByLabel('Settings target', { exact: true })
  if (await layoutTarget.inputValue() === '') await layoutTarget.selectOption(fan)
  await (await highlighted(page, layoutTarget, 'layout-target')).selectOption('')
  const title = await highlighted(page, layout.getByLabel('View title', { exact: true }), 'view-title')
  await title.fill(viewTitle)
  await blocked(reopen, 'an unsaved view title cannot enable reopening')
  const saved = await save(true)
  const view = saved.views.find(item => item.title === viewTitle)
  assert.ok(view?.nodes.some(node => node.element === fan), 'the saved view includes the authored part')
  await step('reopen')
  await blocked(validate, 'the user must reopen the saved view before validation')

  const reopenControl = await highlighted(page, enabled(reopen), 'reopen')
  await Promise.all([page.waitForEvent('domcontentloaded'), reopenControl.press('Enter')])
  const viewPicker = page.getByLabel('Diagram view', { exact: true })
  await viewPicker.locator('option:checked').filter({ hasText: viewTitle }).waitFor({ state: 'attached' })
  await fanNode.waitFor()
  assert.equal(await viewPicker.inputValue(), `view:${view.id}`)
  assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), saved)
  await step('validate')

  const result = await validateSavedLesson(page, lesson, model, savedModel, illustration)
  const discarded = await restartPractice(practice, 'Your first project', 'Ventilation practice')
  const closeGuide = lesson.getByRole('button', { name: 'Close guide', exact: true })
  await assertLessonAction(closeGuide, 'primary')
  await assertLessonAction(lesson.getByRole('button', { name: 'Close and remove project', exact: true }), 'danger')
  await closeGuide.press('Enter')
  await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') === practice.id)
  await lesson.waitFor({ state: 'hidden' })
  assert.ok((await catalog()).some(item => item.id === practice.id), 'the retained tutorial project is still in the catalog')
  await assertOriginal()

  const { page: other, lesson: otherLesson } = discarded
  await other.bringToFront()
  const otherCube = other.getByLabel('Add model element', { exact: true })
  await highlighted(other, otherCube, 'part-menu')
  await otherLesson.getByRole('button', { name: 'Pause lesson', exact: true }).press('Enter')
  await otherLesson.getByText('Lesson paused. Your practice model is still open.', { exact: true }).waitFor()
  await assertNoLessonOutline(other, 'pausing removes the lesson outlines')
  await otherLesson.getByRole('button', { name: 'Resume lesson', exact: true }).press('Enter')
  await highlighted(other, otherCube, 'part-menu')
  const closeAndRemove = otherLesson.getByRole('button', { name: 'Close and remove project', exact: true })
  await assertLessonAction(closeAndRemove, 'danger')
  const isRemoval = request => request.url() === `${projects}/${discarded.id}` && request.method() === 'DELETE'
  let removalRequests = 0
  other.on('request', request => { if (isRemoval(request)) removalRequests++ })
  await closeAndRemove.press('Enter')
  const removal = other.getByRole('dialog', { name: 'Remove practice project?', exact: true })
  const confirmRemoval = removal.getByRole('button', { name: 'Remove practice project', exact: true })
  await assertLessonAction(confirmRemoval, 'danger')
  assert.equal(removalRequests, 0, 'opening the confirmation does not remove the project')
  await removal.getByRole('button', { name: 'Cancel', exact: true }).press('Enter')
  await removal.waitFor({ state: 'hidden' })
  assert.equal(removalRequests, 0, 'cancel does not send a removal request')
  assert.ok((await catalog()).some(item => item.id === discarded.id), 'cancel keeps the disposable project')
  await closeAndRemove.press('Enter')
  const [removed] = await Promise.all([
    other.waitForResponse(item => isRemoval(item.request())),
    confirmRemoval.press('Enter'),
  ])
  if (!removed.ok()) assert.fail(await removed.text())
  assert.equal(removalRequests, 1, 'confirm sends one removal request for the practice project')
  await other.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') !== discarded.id)
  await otherLesson.waitFor({ state: 'hidden' })
  const remaining = await catalog()
  assert.ok(!remaining.some(item => item.id === discarded.id), 'only the confirmed copy leaves the catalog')
  assert.ok(remaining.some(item => item.id === practice.id))
  await assertOriginal()

  return result
}

export async function verifyRequirementsLesson(original, base, workspace, illustration) {
  const { catalog, startPractice, restartPractice, assertOriginal, projects } = await prepareLessonComparison(original, base, workspace)
  const lessonTitle = 'System definition and requirements'
  const projectName = 'Ventilation requirements practice'
  const practice = await startPractice('Start requirements lesson', lessonTitle, projectName)
  const { page, lesson, model, baseline } = practice
  const goals = [
    ['MinimumAirflow', 'The ventilation system shall supply at least 30 litres of fresh air per second while occupied.'],
    ['MaximumSoundLevel', 'The ventilation system shall stay at or below 35 dBA measured one metre away during normal operation.'],
  ]
  const ids = goals.map(([name]) => 'System::' + name)
  assert.match(baseline.content, /part def RoomVentilation\s*\{/)
  assert.match(baseline.content, /part fan\s*;/)
  assert.match(baseline.content, /part roomVentilation\s*:\s*RoomVentilation\s*;/)
  assert.ok(!baseline.model.elements.some(element => element.kind === 'requirement'), 'the checkpoint predates requirement authoring')
  const reopen = lesson.getByRole('button', { name: 'Reopen saved view', exact: true })
  const validate = lesson.getByRole('button', { name: 'Validate saved project', exact: true })
  assert.equal(await validate.isVisible(), false)
  await (await highlighted(page, page.getByRole('button', { name: 'Requirements', exact: true }), 'requirements')).press('Enter')
  for (const [name, text] of goals) {
    const toolbar = page.getByRole('region', { name: 'Requirements workbench', exact: true })
    const addRequirement = toolbar.getByRole('button', { name: 'Add requirement', exact: true })
    await (await highlighted(page, addRequirement, 'add-requirement')).press('Enter')
    const form = page.getByRole('dialog', { name: 'Add element', exact: true })
    const field = await highlighted(page, form.getByLabel('Name', { exact: true }), 'requirement-name')
    assert.equal(await form.getByLabel('Parent container', { exact: true }).locator('option:checked').textContent(), 'System')
    assert.equal(await form.getByLabel('Kind', { exact: true }).inputValue(), 'requirement')
    assert.equal(await form.getByLabel('Declaration', { exact: true }).inputValue(), 'definition')
    await field.fill(name)
    const documentation = await highlighted(page, form.getByLabel('Documentation', { exact: true }), 'requirement-doc')
    const create = form.getByRole('button', { name: 'Create element', exact: true })
    assert.equal(await create.isDisabled(), true, 'the authoring step waits for text as well as an identifier')
    await documentation.fill(text)
    const submit = await highlighted(page, create, 'create-requirement')
    const [response] = await Promise.all([
      page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
      submit.press('Enter'),
    ])
    const authored = await responseJSON(response)
    assert.equal(authored.addedElementId, 'System::' + name)
    assert.equal(authored.model.elements.find(item => item.id === authored.addedElementId)?.doc?.trim(), text)
    await form.waitFor({ state: 'hidden' })
    await toolbar.getByRole('button', { name, exact: true }).waitFor()
  }
  const savedModel = await responseJSON(await page.request.get(model))
  assert.deepEqual(savedModel.model.elements.filter(element => element.kind === 'requirement').map(element => element.id).sort(), [...ids].sort())
  assert.equal(await reopen.isVisible(), false)
  assert.equal(await validate.isVisible(), false)
  const diagramTab = page.getByRole('button', { name: 'Diagram', exact: true })
  await (await highlighted(page, diagramTab, 'diagram')).press('Enter')
  await (await highlighted(page, page.getByRole('button', { name: 'New saved view', exact: true }), 'new-view')).press('Enter')
  const scope = page.locator('.shared-create').getByLabel('Model scope', { exact: true })
  if (await scope.locator('option:checked').textContent() !== 'System') {
    await (await highlighted(page, scope, 'view-scope')).selectOption({ label: 'System' })
  }
  await (await highlighted(page, page.getByRole('button', { name: 'Create view', exact: true }), 'create-view')).press('Enter')
  const diagram = page.getByLabel('Interactive SysML diagram')
  const nodes = ids.map(id => diagram.locator(`[data-native-id="${id}"]`))
  for (const node of nodes) await node.waitFor()
  await lesson.getByRole('button', { name: 'Open Diagram settings', exact: true }).press('Enter')
  const layout = page.getByRole('complementary', { name: 'Layout properties' })
  const layoutTarget = layout.getByLabel('Settings target', { exact: true })
  if (await layoutTarget.inputValue()) {
    await (await highlighted(page, layoutTarget, 'layout-target')).selectOption('')
  }
  const title = await highlighted(page, layout.getByLabel('View title', { exact: true }), 'view-title')
  const requirementsTitle = 'Ventilation requirements'
  await title.fill(requirementsTitle)
  assert.equal(await reopen.isVisible(), false, 'a draft view cannot satisfy the lesson')
  const save = await highlighted(page, page.getByRole('button', { name: 'Save views', exact: true }).and(page.locator(':enabled')), 'save-view')
  const [savedResponse] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
    save.press('Enter'),
  ])
  assert.ok(savedResponse.ok(), await savedResponse.text())
  const saved = await responseJSON(await page.request.get(`${model}/views`))
  const view = saved.views.find(item => item.title === requirementsTitle)
  assert.ok(view && ids.every(id => view.nodes.some(node => node.element === id)))
  assert.equal(await validate.isVisible(), false, 'validation waits for reopening')
  const reopenSaved = await highlighted(page, reopen, 'reopen')
  await Promise.all([page.waitForEvent('domcontentloaded'), reopenSaved.press('Enter')])
  await page.getByLabel('Diagram view', { exact: true }).locator('option:checked').filter({ hasText: requirementsTitle }).waitFor({ state: 'attached' })
  for (const node of nodes) await node.waitFor()
  const reopened = await responseJSON(await page.request.get(model))
  assert.deepEqual([reopened.content, reopened.revision], [savedModel.content, savedModel.revision])
  assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), saved)
  const result = await validateSavedLesson(page, lesson, model, reopened, illustration)

  const removePractice = async ({ page, lesson, id }) => {
    await page.bringToFront()
    const remove = lesson.getByRole('button', { name: 'Close and remove project', exact: true })
    await assertLessonAction(remove, 'danger')
    await remove.press('Enter')
    const confirmation = page.getByRole('dialog', { name: 'Remove practice project?', exact: true })
    await confirmation.getByText(/remove Ventilation requirements practice from the project list/).waitFor()
    const [removed] = await Promise.all([
      page.waitForResponse(item => item.url() === `${projects}/${id}` && item.request().method() === 'DELETE'),
      confirmation.getByRole('button', { name: 'Remove practice project', exact: true }).press('Enter'),
    ])
    if (!removed.ok()) assert.fail(`Practice cleanup returned HTTP ${removed.status()}.`)
    await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') !== id)
    assert.ok(!(await catalog()).some(item => item.id === id), 'the confirmed requirements copy leaves the catalog')
  }
  const restarted = await restartPractice(practice, lessonTitle, projectName)
  await removePractice(restarted)
  await restarted.page.close()
  assert.ok((await catalog()).some(item => item.id === practice.id), 'removing the restarted copy keeps the original practice project')
  await removePractice(practice)
  await assertOriginal()
  return result
}

export async function verifyArchitectureLesson(original, base, workspace, illustration) {
  const { catalog, startPractice, assertOriginal, projects } = await prepareLessonComparison(original, base, workspace)
  const { page, lesson, id, model, baseline } = await startPractice('Start architecture lesson',
    'System architecture and satisfaction', 'Ventilation architecture practice', 'System architecture and satisfaction')
  assert.match(baseline.content, /use case requestFreshAir/)
  assert.doesNotMatch(baseline.content, /part controller|requirement airflowTarget|satisfy airflowTarget/)

  const cube = page.getByLabel('Add model element', { exact: true })
  await (await highlighted(page, cube, 'part-menu')).press('Enter')
  const structure = page.locator('.diagram-model-menu summary').filter({ hasText: /^Structure$/ })
  await (await highlighted(page, structure, 'structure')).press('Enter')
  await (await highlighted(page, page.getByRole('button', { name: 'Add part', exact: true }), 'add-part')).press('Enter')
  let form = page.getByRole('dialog', { name: 'Add element', exact: true })
  assert.equal(await form.getByLabel('Parent container', { exact: true }).locator('option:checked').textContent(), 'System::RoomVentilation')
  await (await highlighted(page, form.getByLabel('Name', { exact: true }), 'part-name')).fill('controller')
  await (await highlighted(page, form.getByRole('button', { name: 'Create element', exact: true }), 'create-part')).press('Enter')
  await form.waitFor({ state: 'hidden' })
  const controller = 'System::RoomVentilation::controller'
  const decomposition = await responseJSON(await page.request.get(model))
  assert.equal(decomposition.model.elements.find(element => element.id === controller)?.parentId, 'System::RoomVentilation')

  await (await highlighted(page, page.getByRole('button', { name: 'Requirements', exact: true }), 'requirements')).press('Enter')
  const requirementToolbar = page.getByRole('region', { name: 'Requirements workbench', exact: true })
  const addRequirement = requirementToolbar.getByRole('button', { name: 'Add requirement', exact: true })
  await (await highlighted(page, addRequirement, 'add-requirement')).press('Enter')
  form = page.getByRole('dialog', { name: 'Add element', exact: true })
  const declaration = form.getByLabel('Declaration', { exact: true })
  assert.equal(await declaration.inputValue(), 'definition')
  await (await highlighted(page, declaration, 'requirement-declaration')).selectOption('usage')
  await (await highlighted(page, form.getByLabel('Name', { exact: true }), 'requirement-name')).fill('airflowTarget')
  const type = await highlighted(page, form.getByLabel('Type', { exact: true }), 'requirement-type')
  await type.fill('MaximumSoundLevel')
  const saveRequirement = form.getByRole('button', { name: 'Create element', exact: true })
  assert.ok(await saveRequirement.isDisabled(), 'the wrong type cannot finish the guided form')
  await type.fill('MinimumAirflow')
  await (await highlighted(page, saveRequirement, 'create-requirement')).press('Enter')
  await form.waitFor({ state: 'hidden' })
  const typed = await responseJSON(await page.request.get(model))
  const requirement = 'System::airflowTarget'
  const usage = typed.model.elements.find(element => element.id === requirement)
  assert.deepEqual([usage.kind, usage.isDef, usage.typeId], ['requirement', false, 'System::MinimumAirflow'])

  await (await highlighted(page, page.getByRole('button', { name: 'Diagram', exact: true }), 'diagram')).press('Enter')
  const diagram = page.getByLabel('Interactive SysML diagram')
  const source = 'System::roomVentilation'
  const sourceCard = diagram.locator(`[data-native-id="${source}"]`)
  await sourceCard.waitFor()
  const highlightHandle = await sourceCard.elementHandle()
  try { await page.waitForFunction(showsLessonOutline, highlightHandle) }
  finally { await highlightHandle.dispose() }
  await sourceCard.click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Satisfies requirement…', exact: true }).click()
  const linkForm = page.getByRole('dialog', { name: 'Add satisfaction link', exact: true })
  const target = linkForm.getByRole('combobox', { name: 'Requirement', exact: true })
  await target.fill('airflowTarget')
  await linkForm.getByRole('option').filter({ hasText: 'airflowTarget' }).click()
  const [submitted] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/relationship` && item.request().method() === 'POST'),
    linkForm.getByRole('button', { name: 'Create relationship', exact: true }).click(),
  ])
  const linked = await responseJSON(submitted)
  const link = linked.model.elements.find(element => element.id === linked.addedElementId)
  assert.deepEqual([link.kind, link.satisfierId, link.requirementId], ['satisfy', source, requirement])
  const reopen = lesson.getByRole('button', { name: 'Reopen saved view', exact: true })
  assert.equal(await reopen.isVisible(), false)

  await (await highlighted(page, page.getByRole('button', { name: 'New saved view', exact: true }), 'new-view')).press('Enter')
  const scope = page.locator('.shared-create').getByLabel('Model scope', { exact: true })
  if (await scope.locator('option:checked').textContent() !== 'System') {
    await (await highlighted(page, scope, 'view-scope')).selectOption({ label: 'System' })
  }
  await (await highlighted(page, page.getByRole('button', { name: 'Create view', exact: true }), 'create-view')).press('Enter')
  const connector = diagram.locator('.diagram-relationship[data-kind="satisfy"] .relationship-line')
  await connector.waitFor({ state: 'attached' })
  await lesson.getByRole('button', { name: 'Open Diagram settings', exact: true }).press('Enter')
  const layout = page.getByRole('complementary', { name: 'Layout properties' })
  const layoutTarget = layout.getByLabel('Settings target', { exact: true })
  if (await layoutTarget.inputValue()) await layoutTarget.selectOption('')
  const title = 'Ventilation architecture'
  await (await highlighted(page, layout.getByLabel('View title', { exact: true }), 'view-title')).fill(title)
  const save = await highlighted(page, page.getByRole('button', { name: 'Save views', exact: true }).and(page.locator(':enabled')), 'save-view')
  const [savedResponse] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
    save.press('Enter'),
  ])
  assert.ok(savedResponse.ok(), 'architecture view is saved')
  const saved = await responseJSON(await page.request.get(`${model}/views`))
  const overview = saved.views.find(view => view.title === title)
  assert.ok(overview?.edges.some(edge => edge.from === source && edge.to === requirement), 'saved view contains the directed satisfaction link')

  const reopenSaved = await highlighted(page, reopen, 'reopen')
  await Promise.all([page.waitForEvent('domcontentloaded'), reopenSaved.press('Enter')])
  await page.getByLabel('Diagram view', { exact: true }).locator('option:checked').filter({ hasText: title }).waitFor({ state: 'attached' })
  await connector.waitFor({ state: 'attached' })
  const reopened = await responseJSON(await page.request.get(model))
  assert.equal(reopened.content, linked.content)
  assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), saved)
  const result = await validateSavedLesson(page, lesson, model, reopened, illustration)

  await lesson.getByRole('button', { name: 'Close guide', exact: true }).press('Enter')
  await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') === id)
  assert.ok((await catalog()).some(item => item.id === id), 'the saved architecture copy stays in the catalog')
  assert.equal((await responseJSON(await page.request.get(`${projects}/${id}/files/${practiceFile}`))).content, linked.content)
  await assertOriginal()
  return result
}

export async function verifyDetailedDesignLesson(original, base, workspace, illustration) {
  const { catalog, startPractice, assertOriginal } = await prepareLessonComparison(original, base, workspace)
  const chapter = 'Detailed design and connections'
  const { page, lesson, id, model, baseline } = await startPractice('Start detailed design lesson',
    chapter, 'Ventilation detailed design practice', chapter)
  const scope = 'System::RoomVentilation'
  const portType = 'System::ControlCommandPort'
  const controller = `${scope}::controller`
  const fanPart = `${scope}::fan`
  const commandOut = `${controller}::commandOut`
  const commandIn = `${fanPart}::commandIn`
  const connection = `${scope}::fanCommand`
  const title = 'Fan control wiring'
  const diagram = page.getByLabel('Interactive SysML diagram')
  const reopen = lesson.getByRole('button', { name: 'Reopen saved view', exact: true })
  const validate = lesson.getByRole('button', { name: 'Validate saved project', exact: true })
  const connector = diagram.locator('.diagram-relationship[data-kind="connection"] .relationship-line')
  const post = (resource, action) => Promise.all([
    page.waitForResponse(item => item.url() === `${model}/${resource}` && item.request().method() === 'POST'),
    action(),
  ]).then(async ([response]) => responseJSON(response))

  assert.match(baseline.content, /port def ControlCommandPort/)
  assert.doesNotMatch(baseline.content, /\b(?:commandOut|commandIn|fanCommand)\b/)
  for (const owner of [controller, fanPart]) {
    assert.equal(baseline.model.elements.find(item => item.id === owner)?.parentId, scope)
  }
  assert.equal(await reopen.isVisible(), false)
  assert.equal(await validate.isVisible(), false)

  const addPort = lesson.getByRole('button', { name: 'Open Add element', exact: true })
  for (const [owner, name] of [[controller, 'commandOut'], [fanPart, 'commandIn']]) {
    await (await highlighted(page, addPort, 'add-port')).press('Enter')
    const form = page.getByRole('dialog', { name: 'Add element', exact: true })
    assert.equal(await form.getByLabel('Parent container', { exact: true }).inputValue(), owner)
    assert.equal(await form.getByLabel('Kind', { exact: true }).inputValue(), 'port')
    assert.equal(await form.getByLabel('Declaration', { exact: true }).inputValue(), 'usage')
    await (await highlighted(page, form.getByLabel('Name', { exact: true }), 'port-name')).fill(name)
    const type = await highlighted(page, form.getByLabel('Type', { exact: true }), 'port-type')
    const create = form.getByRole('button', { name: 'Create element', exact: true })
    await type.fill('FanCommand')
    assert.ok(await create.isDisabled(), 'the item payload is not a valid guided port type')
    await type.fill('ControlCommandPort')
    const submit = await highlighted(page, create, 'create-port')
    const added = await post('element', () => submit.press('Enter'))
    await form.waitFor({ state: 'hidden' })
    assert.equal(added.addedElementId, `${owner}::${name}`)
    const port = added.model.elements.find(item => item.id === added.addedElementId)
    assert.deepEqual([port.kind, port.isDef, port.parentId, port.typeId], ['port', false, owner, portType])
  }

  const modelScope = page.getByLabel('Model scope', { exact: true })
  if (await modelScope.inputValue() !== scope) {
    await (await highlighted(page, modelScope, 'lesson-model-scope')).selectOption(scope)
  }
  const controllerCard = diagram.locator(`[data-native-id="${controller}"]`)
  await controllerCard.waitFor()
  const card = await controllerCard.elementHandle()
  try { await page.waitForFunction(showsLessonOutline, card) }
  finally { await card.dispose() }
  await controllerCard.click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Relationships', exact: true }).press('Enter')
  await page.getByRole('menuitem', { name: 'Connect ports…', exact: true }).click()
  const linkForm = page.getByRole('dialog', { name: 'Add connection', exact: true })
  assert.equal(await linkForm.getByLabel('Container', { exact: true }).inputValue(), scope)
  assert.equal(await linkForm.getByRole('combobox', { name: 'Source feature', exact: true }).inputValue(), 'controller.commandOut')
  await linkForm.getByLabel('Name (optional)', { exact: true }).fill('fanCommand')
  const target = linkForm.getByRole('combobox', { name: 'Target feature', exact: true })
  await target.fill('commandIn')
  await linkForm.getByRole('option').filter({ hasText: 'fan.commandIn' }).click()
  assert.equal(await target.inputValue(), 'fan.commandIn')
  const linked = await post('connection', () => linkForm.getByRole('button', { name: 'Create connection', exact: true }).press('Enter'))
  await linkForm.waitFor({ state: 'hidden' })
  assert.equal(linked.addedElementId, connection)
  const link = linked.model.elements.find(item => item.id === connection)
  assert.deepEqual([link.kind, link.parentId, link.sourceId, link.targetId, link.sourceNodeId, link.targetNodeId],
    ['connection', scope, commandOut, commandIn, controller, fanPart])
  assert.equal(await reopen.isVisible(), false)

  await (await highlighted(page, page.getByRole('button', { name: 'New saved view', exact: true }), 'new-view')).press('Enter')
  const viewScope = page.locator('.shared-create').getByLabel('Model scope', { exact: true })
  if (await viewScope.inputValue() !== scope) {
    await (await highlighted(page, viewScope, 'view-scope')).selectOption(scope)
  }
  await (await highlighted(page, page.getByRole('button', { name: 'Create view', exact: true }), 'create-view')).press('Enter')
  await connector.waitFor({ state: 'attached' })
  await lesson.getByRole('button', { name: 'Open Diagram settings', exact: true }).press('Enter')
  const layout = page.getByRole('complementary', { name: 'Layout properties' })
  const layoutTarget = layout.getByLabel('Settings target', { exact: true })
  if (await layoutTarget.inputValue()) await layoutTarget.selectOption('')
  await (await highlighted(page, layout.getByLabel('View title', { exact: true }), 'view-title')).fill(title)
  const save = await highlighted(page, page.getByRole('button', { name: 'Save views', exact: true }).and(page.locator(':enabled')), 'save-view')
  const [savedResponse] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
    save.press('Enter'),
  ])
  assert.ok(savedResponse.ok(), 'the focused wiring view is saved')
  const saved = await responseJSON(await page.request.get(`${model}/views`))
  const wiring = saved.views.find(view => view.title === title)
  assert.equal(wiring?.subject, scope)
  assert.deepEqual(wiring.nodes.map(node => node.element).sort(), [controller, fanPart])
  assert.ok(wiring.edges.some(edge => edge.element === connection && edge.from === controller && edge.to === fanPart),
    'the saved view retains the exact native connection and its two cards')

  assert.equal(await validate.isVisible(), false, 'native validation follows a reopen')
  const reopenSaved = await highlighted(page, reopen, 'reopen')
  await Promise.all([page.waitForEvent('domcontentloaded'), reopenSaved.press('Enter')])
  await page.getByLabel('Diagram view', { exact: true }).locator('option:checked').filter({ hasText: title }).waitFor({ state: 'attached' })
  await connector.waitFor({ state: 'attached' })
  await controllerCard.locator(`[data-diagram-port="${commandOut}"]`).first().waitFor({ state: 'attached' })
  await diagram.locator(`[data-native-id="${fanPart}"] [data-diagram-port="${commandIn}"]`).first().waitFor({ state: 'attached' })
  const reopened = await responseJSON(await page.request.get(model))
  assert.deepEqual([reopened.content, reopened.revision], [linked.content, linked.revision])
  assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), saved)
  const result = await validateSavedLesson(page, lesson, model, reopened, illustration)

  const keep = lesson.getByRole('button', { name: 'Close guide', exact: true })
  await assertLessonAction(keep, 'primary')
  await keep.press('Enter')
  await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') === id)
  assert.ok((await catalog()).some(item => item.id === id), 'the saved detailed design stays in the catalog')
  assert.equal((await responseJSON(await page.request.get(model))).content, linked.content)
  await assertOriginal()
  return result
}

async function waitForCaseOutline(page, control) {
  await control.waitFor()
  const element = await control.elementHandle()
  try { await page.waitForFunction(showsLessonOutline, element, { timeout: 10_000 }) }
  finally { await element.dispose() }
}

async function reviewVerificationTrace(page, lesson, phase) {
  await (await highlighted(page, page.getByRole('button', { name: 'Requirements', exact: true }), 'requirements')).press('Enter')
  const table = page.getByRole('table', { name: 'Requirements', exact: true })
  const row = table.getByRole('row').filter({ has: page.getByRole('button', { name: 'airflowTarget', exact: true }) })
  const planned = row.locator('[data-column="verification"]')
  await planned.scrollIntoViewIfNeeded()
  if (phase === 'trace-before') {
    await planned.getByText('No linked case', { exact: true }).waitFor()
    await (await highlighted(page, lesson.getByRole('button', { name: 'Confirm no linked case', exact: true }), phase)).press('Enter')
  } else {
    const linked = planned.getByRole('button', { name: 'checkAirflow', exact: true })
    await linked.waitFor()
    assert.equal(await linked.getAttribute('title'), 'System::checkAirflow')
    await lesson.getByText('Actual airflow measurements provide evidence.', { exact: false }).waitFor()
    await (await highlighted(page, lesson.getByRole('button', { name: 'Confirm planned case', exact: true }), phase)).press('Enter')
  }
  await (await highlighted(page, page.getByRole('button', { name: 'Diagram', exact: true }), 'diagram')).press('Enter')
}

async function startCaseLesson(original, base, workspace, { chapter, launch, projectName, kind, name }) {
  const { catalog, startPractice, assertOriginal } = await prepareLessonComparison(original, base, workspace)
  const practice = await startPractice(launch, chapter, projectName, chapter)
  const { page, lesson, model, baseline } = practice
  const diagram = page.getByLabel('Interactive SysML diagram')
  const caseId = `System::${name}`
  assert.ok(!baseline.model.elements.some(item => item.id === caseId), 'the checkpoint leaves the case to author')

  if (kind === 'verification') await reviewVerificationTrace(page, lesson, 'trace-before')
  const add = lesson.getByRole('button', { name: 'Open Add element', exact: true })
  await (await highlighted(page, add, 'add-case')).press('Enter')
  const form = page.getByRole('dialog', { name: 'Add element', exact: true })
  assert.equal(await form.getByLabel('Parent container', { exact: true }).inputValue(), 'System')
  assert.equal(await form.getByLabel('Kind', { exact: true }).inputValue(), kind)
  assert.equal(await form.getByLabel('Declaration', { exact: true }).inputValue(), 'usage')
  await (await highlighted(page, form.getByLabel('Name', { exact: true }), `${kind}-name`)).fill(name)
  const create = await highlighted(page, form.getByRole('button', { name: 'Create element', exact: true }), `create-${kind}`)
  const [submitted] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
    create.press('Enter'),
  ])
  const request = submitted.request().postDataJSON()
  assert.deepEqual([request.parent, request.kind, request.name, request.isDef], ['System', kind, name, false])
  assert.equal(submitted.request().headers()['if-match'], baseline.revision)
  const created = await responseJSON(submitted)
  await form.waitFor({ state: 'hidden' })
  assert.equal(created.addedElementId, caseId)
  const authored = created.model.elements.find(item => item.id === caseId)
  assert.deepEqual([authored.parentId, authored.name, authored.isDef], ['System', name, false])
  if (kind === 'verification') assert.match(authored.kind, /^verification(?: case)?$/)
  else assert.equal(authored.kind, kind)

  const properties = page.getByRole('complementary', { name: 'Element properties', exact: true })
  if (await properties.isVisible()) await properties.getByLabel('Close properties', { exact: true }).press('Enter')
  const caseCard = diagram.locator(`[data-native-id="${caseId}"]`)
  await waitForCaseOutline(page, caseCard)
  await caseCard.click({ button: 'right' })
  await page.getByRole('menuitem', { name: 'Properties', exact: true }).press('Enter')
  await properties.getByRole('heading', { name, exact: true }).waitFor()
  return { ...practice, diagram, caseId, created, properties, catalog, assertOriginal }
}

async function replayCaseMemberEdit(page, model, before, after) {
  const history = page.locator('.model-diagram-toolbar').getByRole('group', { name: 'Edit history', exact: true })
  for (const [label, current, expected] of [['Undo', after, before], ['Redo', before, after]]) {
    const [replay] = await Promise.all([
      page.waitForResponse(item => item.url() === model && item.request().method() === 'PUT'),
      history.getByRole('button', { name: label, exact: true }).click(),
    ])
    assert.ok(replay.ok(), `${label} saved the lesson source revision`)
    assert.equal(replay.request().headers()['if-match'], current.revision)
    assert.deepEqual(replay.request().postDataJSON(), { content: expected.content })
    const saved = await responseJSON(await page.request.get(model))
    assert.deepEqual([saved.content, saved.revision], [expected.content, expected.revision], `${label} restored the exact saved bytes`)
  }
}

async function addCaseMember(practice, before, kind, action, field, targetId, nameField, name) {
  const { page, model, properties, caseId } = practice
  const control = properties.locator(`button[data-practice-target="case-${kind}"]`)
  const namedControl = properties.getByRole('button', { name: action, exact: true })
  await waitForCaseOutline(page, control)
  assert.equal(await control.innerText(), action)
  assert.equal(await namedControl.count(), 1, 'Properties exposes one action with the expected accessible name')
  await control.press('Enter')
  const dialog = page.getByRole('dialog', { name: action, exact: true })
  const activeField = dialog.locator(`[data-practice-member-field="${kind}"]`)
  if (nameField) {
    const nameInput = dialog.getByLabel(nameField, { exact: true })
    await waitForCaseOutline(page, nameInput)
    await nameInput.fill(name)
  }
  const target = dialog.getByRole('combobox', { name: field, exact: true })
  await waitForCaseOutline(page, activeField.filter({ has: page.getByRole('combobox', { name: field, exact: true }) }))
  const submit = dialog.getByRole('button', { name: kind === 'objective' ? 'Add objective' : action, exact: true })
  assert.ok(await submit.isDisabled(), 'choose a declaration before submitting a case member')
  await target.fill(targetId.split('::').at(-1).slice(0, -1))
  await dialog.getByRole('option').getByText(targetId, { exact: true }).click()
  assert.equal(await target.inputValue(), targetId)
  await waitForCaseOutline(page, submit)
  const [submitted] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/element` && item.request().method() === 'POST'),
    submit.press('Enter'),
  ])
  assert.equal(submitted.request().headers()['if-match'], before.revision)
  assert.deepEqual(submitted.request().postDataJSON(), { kind, parent: caseId, isDef: false, targetId, ...(name ? { name } : {}) })
  const after = await responseJSON(submitted)
  await dialog.waitFor({ state: 'hidden' })
  const member = after.model.elements.find(item => item.id === after.addedElementId)
  assert.deepEqual([member.kind, member.parentId, member.isDef], [kind, caseId, false])
  await replayCaseMemberEdit(page, model, before, after)
  return { after, member }
}

async function finishCaseLesson(practice, authored, title, requiredCards, illustration, verifyLink) {
  const { page, lesson, id, model, diagram, properties, catalog, assertOriginal, caseId } = practice
  const reopen = lesson.getByRole('button', { name: 'Reopen saved view', exact: true })
  const validate = lesson.getByRole('button', { name: 'Validate saved project', exact: true })
  const cards = requiredCards.map(element => diagram.locator(`[data-native-id="${element}"]`))
  const edge = verifyLink && diagram.locator('.diagram-relationship[data-kind="verify"] .relationship-line')
  assert.equal(await reopen.isVisible(), false)
  await properties.getByLabel('Close properties', { exact: true }).press('Enter')
  await (await highlighted(page, page.getByRole('button', { name: 'New saved view', exact: true }), 'new-view')).press('Enter')
  const scope = page.locator('.shared-create').getByLabel('Model scope', { exact: true })
  if (await scope.inputValue() !== 'System') {
    await (await highlighted(page, scope, 'view-scope')).selectOption('System')
  }
  await (await highlighted(page, page.getByRole('button', { name: 'Create view', exact: true }), 'create-view')).press('Enter')
  for (const card of cards) await card.waitFor({ state: 'attached' })
  if (edge) await edge.waitFor({ state: 'attached' })
  await lesson.getByRole('button', { name: 'Open Diagram settings', exact: true }).press('Enter')
  const layout = page.getByRole('complementary', { name: 'Layout properties' })
  const layoutTarget = layout.getByLabel('Settings target', { exact: true })
  if (await layoutTarget.inputValue()) await layoutTarget.selectOption('')
  await (await highlighted(page, layout.getByLabel('View title', { exact: true }), 'view-title')).fill(title)
  const save = await highlighted(page, page.getByRole('button', { name: 'Save views', exact: true }).and(page.locator(':enabled')), 'save-view')
  const [savedResponse] = await Promise.all([
    page.waitForResponse(item => item.url() === `${model}/views` && item.request().method() === 'PUT'),
    save.press('Enter'),
  ])
  assert.ok(savedResponse.ok(), 'the lesson view is saved')
  const saved = await responseJSON(await page.request.get(`${model}/views`))
  const view = saved.views.find(item => item.title === title)
  assert.equal(view?.subject, 'System')
  assert.ok(requiredCards.every(element => view.nodes.some(node => node.element === element)), 'the saved view retains the required cards')
  if (verifyLink) {
    const keys = [verifyLink.qname, verifyLink.shortName].filter(Boolean)
    assert.ok(view.edges.some(item => keys.includes(item.element) && item.from === caseId && item.to === verifyLink.requirementId),
      'the saved view retains the authored verify relationship from the case to the requirement')
  }
  assert.equal(await validate.isVisible(), false, 'native validation follows a reopen')
  const reopenSaved = await highlighted(page, reopen, 'reopen')
  await Promise.all([page.waitForEvent('domcontentloaded'), reopenSaved.press('Enter')])
  await page.getByLabel('Diagram view', { exact: true }).locator('option:checked').filter({ hasText: title }).waitFor({ state: 'attached' })
  for (const card of cards) await card.waitFor({ state: 'attached' })
  if (edge) await edge.waitFor({ state: 'attached' })
  const reopened = await responseJSON(await page.request.get(model))
  assert.deepEqual([reopened.content, reopened.revision], [authored.content, authored.revision])
  assert.deepEqual(await responseJSON(await page.request.get(`${model}/views`)), saved)
  if (!verifyLink) {
    await diagram.locator(`[data-native-id="${caseId}"]`).click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Properties', exact: true }).press('Enter')
    await properties.getByRole('button', { name: 'Subject · installation', exact: true }).waitFor()
    await properties.getByRole('button', { name: 'Actor · occupant', exact: true }).waitFor()
  }
  const result = await validateSavedLesson(page, lesson, model, reopened, illustration)

  const close = lesson.getByRole('button', { name: 'Close guide', exact: true })
  await assertLessonAction(close, 'primary')
  await close.press('Enter')
  await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') === id)
  assert.ok((await catalog()).some(item => item.id === id), 'the completed practice project stays in the catalog')
  assert.equal((await responseJSON(await page.request.get(model))).content, authored.content)
  await assertOriginal()
  return result
}

export async function verifyContextLesson(original, base, workspace, illustration) {
  const practice = await startCaseLesson(original, base, workspace, {
    chapter: 'Use cases and system context', launch: 'Start system context lesson', projectName: 'Ventilation context practice',
    kind: 'use case', name: 'requestFreshAir',
  })
  assert.doesNotMatch(practice.baseline.content, /\b(?:requestFreshAir|installation|occupant)\b/)
  const system = 'System::roomVentilation'
  const roleType = 'System::Occupant'
  const subject = await addCaseMember(practice, practice.created, 'subject', 'Set subject', 'System part', system,
    'Subject name (optional)', 'installation')
  assert.deepEqual([subject.member.id, subject.member.typeId, subject.member.valueId],
    [`${practice.caseId}::installation`, 'System::RoomVentilation', system])
  const actor = await addCaseMember(practice, subject.after, 'actor', 'Add actor', 'Actor type', roleType, 'Actor role name', 'occupant')
  assert.deepEqual([actor.member.id, actor.member.typeId], [`${practice.caseId}::occupant`, roleType])
  assert.equal(actor.after.model.elements.find(item => item.id === subject.member.id)?.valueId, system)
  return finishCaseLesson(practice, actor.after, 'Ventilation system context', [practice.caseId, system, roleType], illustration)
}

export async function verifyVerificationLesson(original, base, workspace, illustration) {
  const practice = await startCaseLesson(original, base, workspace, {
    chapter: 'Verification and traceability', launch: 'Start verification lesson', projectName: 'Ventilation verification practice',
    kind: 'verification', name: 'checkAirflow',
  })
  assert.match(practice.baseline.content, /satisfy airflowTarget by roomVentilation;/)
  assert.doesNotMatch(practice.baseline.content, /\b(?:checkAirflow|objective|verify)\b/)
  const requirement = 'System::airflowTarget'
  const objective = await addCaseMember(practice, practice.created, 'objective', 'Add verification objective', 'Requirement', requirement)
  assert.ok(objective.after.addedRelationshipId, 'the verification objective reports the exact verify relationship')
  const link = objective.after.model.elements.find(item => item.id === objective.after.addedRelationshipId)
  assert.deepEqual([link.kind, link.parentId, link.sourceId, link.targetId, link.requirementId],
    ['verify', objective.member.id, practice.caseId, requirement, requirement])
  await reviewVerificationTrace(practice.page, practice.lesson, 'trace-after')
  return finishCaseLesson(practice, objective.after, 'Airflow verification', [practice.caseId, requirement], illustration, link)
}

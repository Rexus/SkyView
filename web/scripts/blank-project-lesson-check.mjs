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
  const startPractice = async (label, title, projectName) => {
    await original.bringToFront()
    const guide = await openGuide()
    const [page] = await Promise.all([
      original.context().waitForEvent('page'),
      guide.getByRole('link', { name: label, exact: true }).press('Enter'),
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

  const assertOriginal = async () => {
    assert.equal(new URL(original.url()).searchParams.get('project'), fixture.id)
    assert.equal(new URL(original.url()).searchParams.get('file'), practiceFile)
    await editor.getByText(draft, { exact: true }).waitFor()
    const saved = await responseJSON(await original.request.get(originalModel))
    assert.deepEqual([saved.content, saved.revision], [initial.content, initial.revision])
    assert.deepEqual(await preferences(), originalPreferences)
    await assertNoLessonOutline(original, 'lesson outlines stay in the practice tab')
  }
  return { initial, catalog, startPractice, assertOriginal, projects }
}

async function validateSavedLesson(page, lesson, model, savedModel) {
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
  return { sourceSHA256: report.sourceSHA256, lockSHA256: report.identity.lockSHA256, filesChecked: report.filesChecked }
}

export async function verifyBlankProjectLesson(original, base, workspace) {
  const { initial, catalog, startPractice, assertOriginal, projects } = await prepareLessonComparison(original, base, workspace)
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

  const result = await validateSavedLesson(page, lesson, model, savedModel)
  const closeGuide = lesson.getByRole('button', { name: 'Close guide', exact: true })
  await assertLessonAction(closeGuide, 'primary')
  await assertLessonAction(lesson.getByRole('button', { name: 'Close and remove project', exact: true }), 'danger')
  await closeGuide.press('Enter')
  await page.waitForURL(address => !address.searchParams.has('lesson') && address.searchParams.get('project') === practice.id)
  await lesson.waitFor({ state: 'hidden' })
  assert.ok((await catalog()).some(item => item.id === practice.id), 'the retained tutorial project is still in the catalog')
  await assertOriginal()

  const discarded = await start()
  const { page: other, lesson: otherLesson } = discarded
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

export async function verifyRequirementsLesson(original, base, workspace) {
  const { catalog, startPractice, assertOriginal, projects } = await prepareLessonComparison(original, base, workspace)
  const { page, lesson, id, model, baseline } = await startPractice('Start requirements lesson',
    'System definition and requirements', 'Ventilation requirements practice')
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
  const result = await validateSavedLesson(page, lesson, model, reopened)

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
  await assertOriginal()
  return result
}

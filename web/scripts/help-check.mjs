import assert from 'node:assert/strict'

async function verifyToolbarEnd(toolbar, help, end = help) {
  await end.waitFor()
  const [header, helpBounds, endBounds] = await Promise.all([toolbar.boundingBox(), help.boundingBox(), end.boundingBox()])
  const padding = await toolbar.evaluate(element => parseFloat(getComputedStyle(element).paddingRight))
  const name = await help.getAttribute('aria-label')
  assert.ok(header && endBounds && Math.abs(header.x + header.width - endBounds.x - endBounds.width - padding) <= 2,
    `${name}: final action stays at the right edge`)
  if (end !== help) {
    assert.ok(helpBounds && Math.abs(endBounds.x - helpBounds.x - helpBounds.width) <= 6 && endBounds.x > helpBounds.x,
      `${name}: Help sits immediately before the final action`)
    assert.ok(Math.abs((helpBounds.y + helpBounds.height / 2) - (endBounds.y + endBounds.height / 2)) <= 1,
      `${name}: both actions share a vertical centerline`)
    await help.press('Tab')
    assert.equal(await end.evaluate(element => element === document.activeElement), true, `${name}: Tab reaches the final action`)
  }
  return helpBounds
}

export async function verifyToolbarHierarchy(page, base) {
  const projects = new URL('/api/projects', base).href
  const project = await page.request.post(projects, { data: { name: 'Toolbar hierarchy fixture' } })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const file = 'ToolbarFixture.sysml'
  const files = `${projects}/${id}/files`
  const model = `${files}/${file}`
  const created = await page.request.post(files, { data: { name: file, content: 'package ToolbarFixture { part pump; }' } })
  assert.equal(created.status(), 201, await created.text())
  const { revision } = await created.json()
  const saved = await page.request.put(`${model}/views`, {
    headers: { 'If-Match': revision },
    data: { version: 2, views: [{ id: 'toolbar', title: 'Toolbar test view', owner: '.', subject: 'ToolbarFixture',
      presentation: true, width: 600, height: 320,
      nodes: [{ element: 'ToolbarFixture::pump', x: 40, y: 40, width: 180, height: 100 }], edges: [] }] },
  })
  assert.equal(saved.status(), 200, await saved.text())

  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file, view: 'toolbar' })
  const tour = page.waitForResponse(response => response.url().endsWith('/api/help/tour') && response.ok())
  await page.goto(address.href)
  if ((await (await tour).json()).enabled) await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()

  const code = page.locator('.source-toolbar')
  const diagram = page.locator('.diagram-toolbar')
  const codeHelp = code.getByRole('button', { name: 'Help for Code', exact: true })
  const diagramHelp = diagram.getByRole('button', { name: 'Help for Diagram', exact: true })
  const overflow = diagram.getByLabel('Diagram actions', { exact: true })
  const projectMenu = page.getByLabel('Project actions', { exact: true })
  const settings = page.getByRole('region', { name: 'Project settings', exact: true })
  const projectHelp = settings.getByRole('button', { name: 'Help for Project settings', exact: true })
  const close = settings.getByRole('button', { name: 'Close project settings', exact: true })
  const layout = page.getByRole('complementary', { name: 'Layout properties', exact: true })
  const layoutHelp = layout.getByRole('button', { name: 'Help for Layout properties', exact: true })
  const viewport = page.viewportSize()
  const switchMode = name => page.locator('.viewbar').getByRole('button', { name, exact: true }).click()
  const openHelpAndReturn = async (control, name) => {
    const popover = page.getByRole('region', { name, exact: true })
    await control.press('Enter')
    await popover.getByRole('button', { name: 'Read in user guide', exact: true }).waitFor()
    await page.keyboard.press('Escape')
    await popover.waitFor({ state: 'hidden' })
    assert.equal(await control.evaluate(element => element === document.activeElement), true, `${name}: focus returns to Help`)
  }

  try {
    for (const theme of ['light', 'dark']) {
      if (await page.locator('html').getAttribute('data-theme') !== theme) {
        await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
      }
      await page.locator(`html[data-theme="${theme}"]`).waitFor({ state: 'attached' })
      for (const width of new Set([viewport.width, Math.min(viewport.width, 1080)])) {
        await page.setViewportSize({ width, height: viewport.height })
        await switchMode('Code')
        await verifyToolbarEnd(code, codeHelp)
        await switchMode('Split')
        await verifyToolbarEnd(code, codeHelp)
        await verifyToolbarEnd(diagram, diagramHelp, overflow)
        await switchMode('Diagram')
        await verifyToolbarEnd(diagram, diagramHelp, overflow)
        await openHelpAndReturn(diagramHelp, 'Diagram help')
        await overflow.press('Enter')
        await diagram.getByRole('button', { name: 'Layout properties', exact: true }).click()
        await verifyToolbarEnd(layout.locator('.shared-settings-head'), layoutHelp)

        await page.getByRole('button', { name: 'Projects', exact: true }).click()
        await projectMenu.click()
        await page.getByRole('button', { name: 'Project settings', exact: true }).click()
        await verifyToolbarEnd(settings.locator('.project-settings-heading'), projectHelp, close)
        await openHelpAndReturn(projectHelp, 'Project settings help')
        await projectHelp.press('Tab')
        await page.keyboard.press('Enter')
        await settings.waitFor({ state: 'hidden' })
        assert.equal(await projectMenu.evaluate(element => element === document.activeElement), true)
      }
    }
  } finally {
    await page.setViewportSize(viewport)
  }
}

export async function verifyHelpJourney(page, base, version, restartServer) {
  const origin = new URL(base).origin
  await page.route('**/*', route =>
    new URL(route.request().url()).origin === origin ? route.continue() : route.abort())
  await page.goto(String(base))
  const tour = page.getByRole('region', { name: 'SkyView guided tour' })
  const guide = page.getByRole('dialog', { name: 'SkyView user guide' })
  const helpMenu = page.getByLabel('Help', { exact: true })
  const tourSwitch = page.getByRole('switch', { name: 'Show guided tour in new windows' })
  const openTour = async () => {
    await helpMenu.click()
    await page.getByRole('button', { name: 'Guided tour', exact: true }).click()
  }
  const loadPreference = window => window.waitForResponse(response => response.url().endsWith('/api/help/tour') &&
    response.request().method() === 'GET' && response.ok())
  const savePreference = async (enabled, action) => {
    const saved = page.waitForResponse(response => response.url().endsWith('/api/help/tour') &&
      response.request().method() === 'PUT')
    await action()
    const response = await saved
    assert.ok(response.ok(), `tour preference save returned ${response.status()}`)
    assert.equal((await response.json()).enabled, enabled)
  }
  const setTourEnabled = enabled => savePreference(enabled, () => tourSwitch.press('Space'))
  const checkAnotherWindow = async (enabled, url = base) => {
    const window = await page.context().browser().newPage()
    try {
      const loaded = loadPreference(window)
      await window.goto(String(url))
      assert.equal((await (await loaded).json()).enabled, enabled)
      const otherTour = window.getByRole('region', { name: 'SkyView guided tour' })
      if (enabled) await otherTour.getByRole('heading', { name: 'Explore SkyView' }).waitFor()
      else {
        await window.getByLabel('Help', { exact: true }).click()
        await window.locator('input[role=switch]:not(:disabled)').waitFor()
        assert.equal(await window.getByRole('switch', { name: 'Show guided tour in new windows' }).isChecked(), false)
        assert.equal(await otherTour.count(), 0, 'a fresh browser window respects the account preference')
      }
    } finally {
      await window.close()
    }
  }

  const peer = await page.context().newPage()
  try {
    await peer.goto(String(base))
    const peerTour = peer.getByRole('region', { name: 'SkyView guided tour' })
    await peerTour.getByRole('heading', { name: 'Explore SkyView' }).waitFor()
    const changed = loadPreference(peer)
    await savePreference(false, () => tour.getByRole('button', { name: 'Skip', exact: true }).click())
    assert.equal((await (await changed).json()).enabled, false, 'the other tab refreshes the account preference')
    await peerTour.waitFor({ state: 'hidden' })
  } finally {
    await peer.close()
  }
  await tour.waitFor({ state: 'hidden' })
  const reloaded = loadPreference(page)
  await page.reload()
  assert.equal((await (await reloaded).json()).enabled, false)
  assert.equal(await tour.count(), 0, 'a skipped tour stays dismissed after reload')
  await checkAnotherWindow(false)
  const otherProject = new URL(base)
  otherProject.searchParams.set('workspace', 'examples')
  otherProject.searchParams.set('project', 'example-inverted-pendulum')
  await checkAnotherWindow(false, otherProject)
  await restartServer()
  await checkAnotherWindow(false)
  await helpMenu.click()
  await page.getByRole('button', { name: 'User guide', exact: true }).click()
  await guide.getByRole('heading', { name: 'Getting started', exact: true }).waitFor()
  const illustration = guide.getByRole('img', { name: /system diagram and its SysML source/i })
  await illustration.evaluate(image => image.decode())
  assert.equal(new URL(await illustration.getAttribute('src'), origin).origin, origin)
  await page.keyboard.press('Escape')
  await guide.waitFor({ state: 'hidden' })
  await verifyGuideLayout(page)
  await helpMenu.click()
  assert.equal(await tourSwitch.isChecked(), false)
  await page.getByRole('button', { name: 'Guided tour', exact: true }).click()
  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('heading', { name: 'Explore the system' }).waitFor()
  await helpMenu.click()
  assert.equal(await tourSwitch.isChecked(), false, 'manual replay leaves automatic tours off')
  await setTourEnabled(true)
  await tour.getByRole('heading', { name: 'Choose a practice project' }).waitFor()
  await checkAnotherWindow(true)
  if (await tourSwitch.isVisible()) await helpMenu.click()
  await tour.getByRole('button', { name: 'Open Inverted pendulum' }).click()
  await page.waitForURL(/project=example-inverted-pendulum/)
  await tour.getByRole('heading', { name: 'Explore the system' }).waitFor()
  const views = page.getByRole('combobox', { name: 'Diagram view', exact: true })
  await views.locator('option:checked').filter({ hasText: 'System overall' }).waitFor({ state: 'attached' })
  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('button', { name: 'Duplicate example' }).click()
  const duplicate = page.getByRole('dialog', { name: 'Duplicate project' })
  await duplicate.getByLabel('Project name', { exact: true }).fill('Help walkthrough practice')
  await duplicate.getByRole('button', { name: 'Duplicate project', exact: true }).click()
  await page.waitForURL(url => !url.searchParams.get('project')?.startsWith('example-') && url.searchParams.has('project'))
  await tour.getByRole('heading', { name: 'Create a part and connect it' }).waitFor()
  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('button', { name: 'Open Diagram' }).click()
  const arrangement = await verifyWorkbenchToolbarHelp(page, guide)
  await arrangement.click()
  await page.getByRole('button', { name: 'Auto layout help', exact: true }).click()
  await guide.getByRole('heading', { name: 'Arrange and save views' }).waitFor()
  assert.ok((await guide.textContent()).includes(version), 'guide shows the running build version')
  await guide.getByRole('searchbox').fill('git snapshot')
  await guide.getByText('Work with Git', { exact: true }).first().click()
  await guide.getByRole('link', { name: 'approved local folder' }).click()
  await guide.getByRole('heading', { name: 'Open a local folder' }).waitFor()
  await page.keyboard.press('Escape')
  await guide.waitFor({ state: 'hidden' })
  assert.equal(await arrangement.evaluate(element => element === document.activeElement), true)

  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('button', { name: 'Open Split' }).click()
  await page.getByRole('button', { name: 'Help for Code' }).waitFor()
  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('button', { name: 'Open Requirements' }).click()
  await tour.getByRole('button', { name: 'Next', exact: true }).click()
  await tour.getByRole('button', { name: 'Open project settings' }).click()
  await page.getByRole('heading', { name: 'Project settings', exact: true }).waitFor()
  const settings = page.locator('.project-settings-heading')
  await verifyToolbarEnd(settings, settings.getByRole('button', { name: 'Help for Project settings', exact: true }),
    settings.getByRole('button', { name: 'Close project settings', exact: true }))
  await savePreference(false, () => tour.getByRole('button', { name: 'Finish', exact: true }).click())
  await tour.waitFor({ state: 'hidden' })
  await checkAnotherWindow(false)
  await openTour()
  await tour.getByRole('heading', { name: 'Choose a practice project' }).waitFor()
  await tour.getByRole('button', { name: 'Close guided tour' }).click()
  await tour.waitFor({ state: 'hidden' })

  await page.getByRole('button', { name: 'Close project settings' }).click()
  await page.getByRole('button', { name: 'Add project', exact: true }).click()
  const project = page.getByRole('dialog', { name: 'Add project', exact: true })
  await project.getByRole('tab', { selected: true }).press('End')
  await project.getByRole('tab', { name: 'Upload', selected: true }).press('ArrowLeft')
  const git = project.getByRole('tabpanel', { name: 'Git', exact: true })
  assert.equal(await project.getByRole('tab', { name: 'Git', exact: true }).evaluate(tab => tab === document.activeElement), true)
  const checkExplanation = async (control, text) => {
    const explanation = git.getByRole('tooltip').filter({ hasText: text })
    await explanation.waitFor()
    const [buttonBox, explanationBox] = await Promise.all([control.boundingBox(), explanation.boundingBox()])
    assert.ok(buttonBox && explanationBox && explanationBox.y >= buttonBox.y + buttonBox.height - 1,
      'Git action explanations stay below the action without covering other controls')
  }
  const clone = project.getByRole('button', { name: 'Clone repository' })
  await clone.focus()
  await checkExplanation(clone, /working checkout/)
  const snapshot = project.getByRole('button', { name: 'Download snapshot' })
  await snapshot.hover()
  await checkExplanation(snapshot, /independent copy pinned to a commit/)
  const repositoryHelp = project.getByRole('button', { name: 'Help for Repository URL' })
  await repositoryHelp.focus()
  await page.keyboard.press('Enter')
  await project.getByRole('region', { name: 'Repository URL help' })
    .getByRole('button', { name: 'Read in user guide' }).click()
  await guide.getByRole('heading', { name: 'Work with Git', exact: true }).waitFor()
  await page.keyboard.press('Escape')
  await guide.waitFor({ state: 'hidden' })
  assert.equal(await repositoryHelp.evaluate(element => element === document.activeElement), true)
  await verifyGitSubmissions(page, origin, project, git, clone, snapshot)
  await page.keyboard.press('Escape')
  await project.waitFor({ state: 'hidden' })

  // The other capture journeys use this same disposable account.
  await helpMenu.click()
  await setTourEnabled(true)
  if (await tourSwitch.isVisible()) await helpMenu.click()
  let manualPreferenceWrites = 0
  const watchPreferenceWrites = request => {
    if (request.url().endsWith('/api/help/tour') && request.method() === 'PUT') manualPreferenceWrites++
  }
  page.on('request', watchPreferenceWrites)
  try {
    await helpMenu.click()
    await page.getByRole('button', { name: 'User guide', exact: true }).click()
    await guide.getByRole('button', { name: 'Open guided tour', exact: true }).press('Enter')
    await tour.getByRole('heading', { name: 'Choose a practice project' }).waitFor()
    await tour.getByRole('button', { name: 'Next', exact: true }).click()
    const preferenceAfterReload = loadPreference(page)
    await page.reload()
    assert.equal((await (await preferenceAfterReload).json()).enabled, true)
    await tour.getByRole('heading', { name: 'Explore the system' }).waitFor()
    await tour.getByRole('button', { name: 'Back to Getting started', exact: true }).press('Enter')
    await guide.getByRole('heading', { name: 'Getting started', exact: true }).waitFor()
    await page.keyboard.press('Escape')
    await guide.waitFor({ state: 'hidden' })
    for (let step = 2; step <= 6; step++) await tour.getByRole('button', { name: 'Next', exact: true }).click()
    await tour.getByRole('button', { name: 'Finish', exact: true }).click()
    await tour.waitFor({ state: 'hidden' })
    await checkAnotherWindow(true)
    assert.equal(manualPreferenceWrites, 0, 'manual Finish after a reload leaves the account preference alone')
  } finally {
    page.off('request', watchPreferenceWrites)
  }
}

export async function verifyGuideLayout(page) {
  const originalViewport = page.viewportSize()
  const desktop = { width: 1280, height: 780 }
  const narrow = { width: 520, height: 720 }
  const html = page.locator('html')
  const originalTheme = await html.getAttribute('data-theme')
  const guide = page.getByRole('dialog', { name: 'SkyView user guide' })
  const search = guide.getByRole('searchbox', { name: 'Search the user guide' })
  const navigation = guide.getByRole('navigation', { name: 'Help topics' })
  const reader = guide.locator('.help-guide-topic')
  const closeGuide = async () => {
    await page.keyboard.press('Escape')
    await guide.waitFor({ state: 'hidden' })
  }
  const selectTopic = async title => {
    const item = navigation.getByRole('button', { name: title, exact: true })
    await item.press('Enter')
    await reader.getByRole('heading', { name: title, exact: true }).and(page.locator(':focus')).waitFor()
    assert.equal(await item.getAttribute('aria-current'), 'page')
    assert.equal(await navigation.locator('[aria-current="page"]').count(), 1)
  }

  try {
    for (const theme of ['light', 'dark']) {
      await page.setViewportSize(desktop)
      if (await html.getAttribute('data-theme') !== theme) {
        await page.getByRole('button', { name: 'Toggle theme' }).click()
      }
      assert.equal(await html.getAttribute('data-theme'), theme)
      await page.getByLabel('Help', { exact: true }).press('Enter')
      await page.getByRole('button', { name: 'User guide', exact: true }).press('Enter')
      await search.and(page.locator(':focus')).waitFor()
      await navigation.getByRole('button', { name: 'Getting started', exact: true }).waitFor()
      await guide.evaluate(dialog => Promise.all(dialog.getAnimations().map(animation => animation.finished)))
      assert.ok(await navigation.getByRole('heading').count() >= 3, 'related topics have labelled groups')

      for (const viewport of [desktop, narrow]) {
        await page.setViewportSize(viewport)
        const label = `${theme} guide at ${viewport.width}px`
        const [dialogBox, navBox, readerBox] = await Promise.all([
          guide.boundingBox(), navigation.boundingBox(), reader.boundingBox(),
        ])
        assert.ok(dialogBox && navBox && readerBox && readerBox.height > 100, `${label} leaves room to read`)
        assert.ok(dialogBox.x >= 0 && dialogBox.y >= 0 && dialogBox.x + dialogBox.width <= viewport.width + 1 &&
          dialogBox.y + dialogBox.height <= viewport.height + 1, `${label} stays in the viewport`)
        if (viewport === narrow) {
          assert.ok(navBox.y + navBox.height <= readerBox.y + 1, `${label} stacks the topic list above the reader`)
        } else {
          assert.ok(navBox.x + navBox.width <= readerBox.x + 1, `${label} places the topic list beside the reader`)
        }

        await search.fill('controller.command')
        await selectTopic('Choose connection endpoints')
        assert.equal(await search.inputValue(), '', `${label} returns to the full topic list when selected`)
        assert.ok(await reader.getByRole('heading', { level: 4 }).count() >= 3, `${label} breaks up the endpoint instructions`)
        assert.ok(await navigation.evaluate(element => {
          const pane = element.getBoundingClientRect()
          const active = element.querySelector('[aria-current="page"]').getBoundingClientRect()
          return active.top >= pane.top - 1 && active.bottom <= pane.bottom + 1
        }), `${label} keeps the selected topic in view`)
        const searchTop = await search.evaluate(element => element.getBoundingClientRect().top)
        const navTop = await navigation.evaluate(element => element.scrollTop)
        const readerTop = await reader.evaluate(element => {
          element.scrollTop = element.scrollHeight
          return element.scrollTop
        })
        assert.ok(readerTop > 0, `${label} allows a long topic to scroll`)
        const searchAfterScroll = await search.evaluate(element => element.getBoundingClientRect().top)
        assert.ok(Math.abs(searchAfterScroll - searchTop) <= 1, `${label} keeps search visible`)
        assert.equal(await navigation.evaluate(element => element.scrollTop), navTop, `${label} scrolls the reader independently`)
        assert.ok(await guide.evaluate(element => [element, element.querySelector('.modal-body')].every(surface =>
          surface.scrollHeight <= surface.clientHeight + 1 && surface.scrollWidth <= surface.clientWidth + 1)),
        `${label} has no extra dialog scrollbar`)

        await selectTopic('Use the Code toolbar')
        assert.equal(await reader.evaluate(element => element.scrollTop), 0, `${label} opens the new topic at the top`)
      }
      await closeGuide()
    }
  } finally {
    if (await guide.isVisible()) await closeGuide()
    await page.setViewportSize(originalViewport)
    if (await html.getAttribute('data-theme') !== originalTheme) {
      await page.getByRole('button', { name: 'Toggle theme' }).click()
    }
  }
}

async function verifyWorkbenchToolbarHelp(page, guide) {
  const initialViewport = page.viewportSize()
  const switchMode = name => page.locator('.viewbar').getByRole('button', { name, exact: true }).click()
  const diagram = page.locator('.diagram-toolbar')
  const code = page.locator('.source-toolbar')
  const help = toolbar => toolbar.getByRole('button', { name: toolbar === code ? 'Help for Code' : 'Help for Diagram', exact: true })
  const arrangement = diagram.getByLabel('Layout arrangement', { exact: true })
  const autoLayout = diagram.getByRole('button', { name: 'Auto layout', exact: true })
  const focused = locator => locator.evaluate(element => document.activeElement === element)
  const verifyHelpPosition = async toolbar => {
    const control = help(toolbar)
    const overflow = toolbar.getByLabel('Diagram actions', { exact: true })
    return verifyToolbarEnd(toolbar, control, await overflow.isVisible() ? overflow : control)
  }
  const verifyCodeAlignment = async label => {
    const button = await verifyHelpPosition(code)
    const center = bounds => bounds.y + bounds.height / 2
    for (const name of ['Validation', 'History']) {
      const bounds = await code.getByLabel(name, { exact: true }).boundingBox()
      assert.ok(bounds && Math.abs(center(bounds) - center(button)) <= 1,
        `${label} ${name} and Help share a vertical centerline`)
      assert.deepEqual([bounds.width, bounds.height], [button.width, button.height], `${label} ${name} hit area`)
    }
    const lines = code.locator('.source-line-count')
    if (await lines.isVisible()) {
      assert.ok(Math.abs(center(await lines.boundingBox()) - center(button)) <= 1,
        `${label} line count shares the same vertical centerline`)
    }
  }
  const tooltip = () => autoLayout.evaluate(element => getComputedStyle(element, '::after').content)
  try {
    for (const theme of ['light', 'dark']) {
      if (await page.locator('html').getAttribute('data-theme') !== theme) {
        await page.getByRole('button', { name: 'Toggle theme' }).click()
      }
      assert.equal(await page.locator('html').getAttribute('data-theme'), theme)
      for (const width of [initialViewport.width, 1180]) {
        await page.setViewportSize({ width, height: initialViewport.height })
        await switchMode('Code')
        await verifyCodeAlignment(`${theme} Code at ${width}px`)
        await switchMode('Split')
        await verifyCodeAlignment(`${theme} Split at ${width}px`)
        await verifyHelpPosition(diagram)
        await switchMode('Diagram')
        await verifyHelpPosition(diagram)
        assert.equal(await diagram.getByRole('button', { name: 'Help for Auto layout', exact: true }).count(), 0)
        await diagram.locator('button[aria-label="Auto layout"]:enabled').waitFor()
        await autoLayout.hover()
        assert.match(await tooltip(), /Arrange movable boxes using the selected layout/)
        await arrangement.hover()
        await arrangement.focus()
        await page.keyboard.press('Shift+Tab')
        assert.equal(await focused(autoLayout), true)
        assert.match(await tooltip(), /Arrange movable boxes using the selected layout/)
      }
    }

    await arrangement.press('Enter')
    const menu = diagram.locator('.arrangement-menu')
    const menuHelp = menu.getByRole('button', { name: 'Auto layout help', exact: true })
    await menuHelp.waitFor()
    for (let remaining = await menu.locator('button:enabled').count(); remaining > 0; remaining--) {
      await page.keyboard.press('Tab')
    }
    assert.equal(await focused(menuHelp), true, 'the arrangement help is reachable through the menu by keyboard')
    await page.keyboard.press('Enter')
    await guide.getByRole('heading', { name: 'Arrange and save views' }).waitFor()
    await page.keyboard.press('Escape')
    await guide.waitFor({ state: 'hidden' })
    assert.equal(await focused(arrangement), true, 'closing layout help restores focus to the dropdown')
    await arrangement.click()
    await menu.getByRole('button', { name: 'Left to right', exact: true }).click()
    await arrangement.click()
    assert.equal(await menu.getByRole('button', { name: 'Left to right', exact: true }).getAttribute('aria-pressed'), 'true')
    await page.keyboard.press('Escape')
    await menuHelp.waitFor({ state: 'hidden' })
    await autoLayout.click()
    const reset = diagram.getByRole('button', { name: 'Reset to last save', exact: true })
    if (await reset.count() && await reset.isEnabled()) await reset.click()

    await help(diagram).tap()
    const diagramHelp = page.getByRole('region', { name: 'Diagram help' })
    await diagramHelp.getByRole('button', { name: 'Read in user guide' }).click()
    await guide.getByRole('heading', { name: 'Use the Diagram toolbar' }).waitFor()
    await page.keyboard.press('Escape')
    await guide.waitFor({ state: 'hidden' })
    assert.equal(await focused(help(diagram)), true)
    await switchMode('Code')
    await help(code).press('Enter')
    const codeHelp = page.getByRole('region', { name: 'Code help' })
    await codeHelp.getByText(/validate SysML/).waitFor()
    await page.keyboard.press('Escape')
    await codeHelp.waitFor({ state: 'hidden' })
    assert.equal(await focused(help(code)), true)
    await switchMode('Diagram')
    return arrangement
  } finally {
    await page.setViewportSize(initialViewport)
  }
}

async function verifyGitSubmissions(page, origin, project, git, clone, snapshot) {
  const clonePath = '/api/projects/git/clone'
  const snapshotPath = '/api/projects/git'
  const catalogURL = `${origin}/api/projects`
  const gitURL = url => url.origin === origin && [clonePath, snapshotPath].includes(url.pathname)
  const submissions = []
  const intercepted = submission => `Git submission ${submission} intercepted by the capture fixture.`
  const intercept = async route => {
    const request = route.request()
    if (request.method() !== 'POST') return route.fallback()
    submissions.push({ path: new URL(request.url()).pathname, body: request.postDataJSON() })
    await route.fulfill({ status: 422, json: { error: intercepted(submissions.length) } })
  }
  const catalogWithoutClone = async route => {
    if (route.request().method() !== 'GET') return route.fallback()
    const response = await route.fetch({ maxRedirects: 0 })
    assert.ok(response.ok(), 'expected the real disposable project catalog')
    const catalog = await response.json()
    await route.fulfill({ response, json: { ...catalog, gitActions: false } })
  }
  await page.route(gitURL, intercept)
  try {
    assert.equal(new URL(page.url()).searchParams.get('workspace'), 'default')
    assert.ok(await clone.evaluate(button => button.form &&
      button.form.querySelector('button[value="snapshot"]')?.form === button.form), 'Clone and Snapshot share the same Git form')
    await git.getByLabel('Project name', { exact: true }).fill('Capture cart')
    const repository = git.getByLabel('Repository URL', { exact: true })
    const ref = git.getByLabel(/^Branch, tag or commit \(optional\)/)
    const fields = { name: 'Capture cart', repository: 'https://github.com/example/cart.git', directory: 'models/cart' }
    await git.getByLabel('Model directory (optional)', { exact: true }).fill(fields.directory)
    await repository.fill(fields.repository)
    await ref.fill('HEAD')
    await clone.press('Enter')
    await git.getByRole('alert').filter({ hasText: /Enter a branch name for the working checkout/ }).waitFor()
    await repository.fill('https://github.com/example/cart/tree/main')
    await snapshot.click()
    await git.getByRole('alert').filter({ hasText: /Use a public HTTPS repository URL/ }).waitFor()
    assert.deepEqual(submissions, [], 'invalid branch and repository inputs must stay in the form')

    await repository.fill(fields.repository)
    await ref.fill('')
    await clone.press('Enter')
    await project.getByText(intercepted(1), { exact: true }).waitFor()
    await snapshot.click()
    await project.getByText(intercepted(2), { exact: true }).waitFor()
    const expected = [
      { path: clonePath, body: { ...fields, ref: '' } },
      { path: snapshotPath, body: { ...fields, ref: 'HEAD' } },
    ]
    assert.deepEqual(submissions, expected)

    await page.route(catalogURL, catalogWithoutClone)
    await page.evaluate(() => window.dispatchEvent(new Event('focus')))
    await git.getByText(/Cloning is unavailable in this session/).waitFor()
    assert.equal(await clone.getAttribute('aria-disabled'), 'true')
    await clone.focus()
    assert.ok(await clone.evaluate(button => button === document.activeElement))
    await page.keyboard.press('Enter')
    await page.keyboard.press('Space')
    // Click through aria-disabled to exercise the button's actual pointer handling.
    await clone.click({ force: true })
    assert.deepEqual(submissions, expected, 'a disabled clone must issue neither Git request')
    await snapshot.click()
    await project.getByText(intercepted(3), { exact: true }).waitFor()
    assert.deepEqual(submissions, [...expected, expected[1]], 'the restricted catalog still allows a snapshot')
  } finally {
    await page.unroute(catalogURL, catalogWithoutClone)
    await page.unroute(gitURL, intercept)
  }
}

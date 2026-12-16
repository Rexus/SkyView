import assert from 'node:assert/strict'

const sourceFile = 'FindExample.sysml'
const source = `package FindExample {
    part reading;
    part Reading;
    part readings;
    part signal;
    part Signal;
    part signals;
    part container {
        part reading;
        part signal;
    }
}
`

async function assertPanelLayout(panel, narrow) {
  const layout = await panel.evaluate(node => {
    const color = token => {
      const sample = document.createElement('span')
      sample.style.color = `var(${token})`
      node.append(sample)
      const value = getComputedStyle(sample).color
      sample.remove()
      return value
    }
    const field = node.querySelector('[name="search"]')
    const close = node.querySelector('[name="close"]')
    const bounds = node.getBoundingClientRect()
    const closeBounds = close.getBoundingClientRect()
    return {
      width: bounds.width,
      fits: node.scrollWidth <= node.clientWidth + 1,
      trailingGap: bounds.right - closeBounds.right,
      controlsFit: [...node.querySelectorAll(':scope > input, :scope > button, :scope > label')]
        .filter(control => control !== close).every(control => {
          const box = control.getBoundingClientRect()
          return box.width > 0 && box.height > 0 && box.left >= bounds.left && box.right <= closeBounds.left &&
            box.top >= bounds.top && box.bottom <= bounds.bottom
        }),
      panelBackground: getComputedStyle(node).backgroundColor,
      fieldBackground: getComputedStyle(field).backgroundColor,
      closeBackground: getComputedStyle(close).backgroundColor,
      panelToken: color('--bg-panel-2'),
      fieldToken: color('--bg-input'),
      controlToken: color('--bg-panel'),
      focusToken: color('--focus'),
    }
  })
  if (narrow) assert.ok(layout.width < 350, `expected a narrow Split editor, got ${layout.width}px`)
  assert.ok(layout.fits && layout.controlsFit, 'all search controls fit without clipping or covering Close')
  assert.ok(layout.trailingGap >= 4 && layout.trailingGap <= 12, 'Close remains at the trailing edge')
  assert.equal(layout.panelBackground, layout.panelToken)
  assert.equal(layout.fieldBackground, layout.fieldToken)
  assert.equal(layout.closeBackground, layout.controlToken)
  return layout.focusToken
}

async function verifySearchCommands(editor, panel, word, replacement) {
  const button = name => panel.getByRole('button', { name, exact: true })
  const find = panel.getByRole('textbox', { name: 'Find', exact: true })
  const replace = panel.getByRole('textbox', { name: 'Replace', exact: true })
  const search = async text => {
    await find.fill(text)
    await find.press('End')
  }
  const selection = () => editor.evaluate(content => content.cmTile.root.view.state.selection.ranges
    .map(range => [range.from, range.to]))
  const readSource = () => editor.evaluate(content => content.cmTile.root.view.state.doc.toString())
  const matchCase = panel.getByRole('checkbox', { name: 'match case', exact: true })
  const byWord = panel.getByRole('checkbox', { name: 'by word', exact: true })
  const regexp = panel.getByRole('checkbox', { name: 'regexp', exact: true })
  await matchCase.check()
  await byWord.check()
  await regexp.check()
  await search(`${word}s?`)
  await button('all').click()
  assert.equal((await selection()).length, 3, 'regexp matches both the full singular and plural names')
  await regexp.uncheck()
  await search(word)
  await button('all').click()
  assert.equal((await selection()).length, 2, 'case and whole-word options exclude case variants and longer names')

  await find.press('Enter')
  const next = await selection()
  assert.equal(next.length, 1)
  await button('previous').click()
  assert.notDeepEqual(await selection(), next)
  await button('next').click()
  assert.deepEqual(await selection(), next)

  await replace.fill(replacement)
  await replace.press('End')
  await button('replace').click()
  assert.equal((await readSource()).split(`part ${word};`).length - 1, 1, 'Replace changes the selected match')
  await button('replace all').click()
  const actual = await readSource()
  assert.equal(actual.split(`part ${replacement};`).length - 1, 2, 'Replace all changes the remaining match')
  assert.ok(actual.includes(`part ${word[0].toUpperCase() + word.slice(1)};`))
  assert.ok(actual.includes(`part ${word}s;`))
}

export async function verifySourceFindReplace(page, base) {
  const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Find and Replace fixture' } })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const saved = await page.request.post(new URL(`/api/projects/${id}/files`, base).href, {
    data: { name: sourceFile, content: source },
  })
  assert.equal(saved.status(), 201, await saved.text())
  const address = new URL(base)
  address.search = new URLSearchParams({ project: id, file: sourceFile })
  await page.goto(address.href)
  await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()

  const button = name => page.getByRole('button', { name, exact: true })
  const editor = page.locator('.source-editor:not([inert]) .cm-content')
  const panel = page.locator('.source-editor .cm-search')
  const find = panel.getByRole('textbox', { name: 'Find', exact: true })
  const close = panel.getByRole('button', { name: 'close', exact: true })
  const focused = locator => locator.evaluate(node => node === document.activeElement)
  const open = async () => {
    await editor.focus()
    await editor.press('ControlOrMeta+f')
    await find.waitFor()
    assert.ok(await focused(find), 'Find is focused when the search panel opens')
  }

  const originalViewport = page.viewportSize()
  try {
    for (const [theme, word, replacement] of [['light', 'reading', 'measurement'], ['dark', 'signal', 'observation']]) {
      await page.setViewportSize({ width: 1300, height: 900 })
      if (await page.locator('html').getAttribute('data-theme') !== theme) await button('Toggle theme').click()
      await page.locator(`html[data-theme="${theme}"]`).waitFor()
      await button('Code').click()
      await open()
      const focusToken = await assertPanelLayout(panel, false)
      await find.press('Tab')
      const next = panel.getByRole('button', { name: 'next', exact: true })
      assert.ok(await focused(next), 'Tab advances from Find to Next')
      assert.equal(await next.evaluate(node => getComputedStyle(node).outlineColor), focusToken)
      await next.press('Escape')
      await panel.waitFor({ state: 'hidden' })
      assert.ok(await focused(editor), 'Escape returns focus to the editor')

      await page.setViewportSize({ width: 1080, height: 900 })
      await button('Split').click()
      await page.getByRole('separator', { name: 'Resize source and diagram' }).press('Home')
      await open()
      await assertPanelLayout(panel, true)
      await verifySearchCommands(editor, panel, word, replacement)
      await close.click()
      await panel.waitFor({ state: 'hidden' })
      assert.ok(await focused(editor), 'the Close button returns focus to the editor')
    }
  } finally {
    if (originalViewport) await page.setViewportSize(originalViewport)
  }
}

import assert from 'node:assert/strict'

const sourceFile = 'Navigation.sysml'
const targetFile = 'NavigationTypes.sysml'
const source = `package Navigation {
    part rig {
        part selected : NavTypes::External;
        part companion;
    }
}
`
const target = `package NavTypes {
    part def Distractor;

    part def External;
}
`
const localDeclaration = 'part selected : NavTypes::External;'
const targetDeclaration = 'part def External;'
const draft = '// Review note in the unsaved draft.\n\n' + source
const viewID = 'navigation-review'
const viewTitle = 'Navigation review'
const targetLine = target.split('\n').findIndex(line => line.trim() === targetDeclaration) + 1

async function clickReference(page, line) {
  await line.scrollIntoViewIfNeeded()
  const point = await line.evaluate(element => {
    const walker = document.createTreeWalker(element, NodeFilter.SHOW_TEXT)
    for (let node = walker.nextNode(); node; node = walker.nextNode()) {
      const start = node.textContent.indexOf('External')
      if (start < 0) continue
      const range = document.createRange()
      range.setStart(node, start + 3)
      range.setEnd(node, start + 4)
      const bounds = range.getBoundingClientRect()
      if (bounds.width && bounds.height) return { x: bounds.x + bounds.width / 2, y: bounds.y + bounds.height / 2 }
    }
    throw new Error('Could not locate the type reference in the CodeMirror line.')
  })
  await page.keyboard.down('Control')
  try {
    await page.mouse.click(point.x, point.y)
  } finally {
    await page.keyboard.up('Control')
  }
}

async function assertNativeReference(response, content) {
  const { symbols, sites } = await response.json()
  const offset = content.indexOf('NavTypes::External') + 'NavTypes::Ext'.length
  const reference = sites.filter(site => site.file === sourceFile && !site.isImport && !site.declaration &&
    site.from <= offset && offset < site.to).sort((a, b) => (a.to - a.from) - (b.to - b.from))[0]
  assert.ok(reference, 'the real index resolves the non-import reference at the clicked position')
  const symbol = symbols.find(symbol => symbol.id === reference.symbol)
  assert.equal(symbol?.qualifiedName, 'NavTypes::External')
  assert.equal(symbol?.location?.file, targetFile)
  assert.equal(symbol?.location?.line, targetLine)
  assert.equal(symbol?.location?.library, false)
}

export async function verifySourceNavigation(page, base) {
  const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Source navigation fixture' } })
  assert.equal(project.status(), 201, await project.text())
  const { id } = await project.json()
  const files = new URL(`/api/projects/${id}/files`, base).href
  const model = `${files}/${sourceFile}`
  const targetModel = `${files}/${targetFile}`
  const revisions = new Map()
  for (const [name, content] of [[targetFile, target], [sourceFile, source]]) {
    const created = await page.request.post(files, { data: { name, content } })
    assert.equal(created.status(), 201, await created.text())
    revisions.set(name, (await created.json()).revision)
  }
  const published = await page.request.put(`${model}/views`, {
    headers: { 'If-Match': revisions.get(sourceFile) },
    data: { version: 2, views: [{
      id: viewID, title: viewTitle, subject: 'Navigation::rig', owner: '.', presentation: true,
      width: 850, height: 410, nodes: [
        { element: 'Navigation::rig::selected', x: 90, y: 120, width: 220, height: 115 },
        { element: 'Navigation::rig::companion', x: 410, y: 120, width: 220, height: 115 },
      ], edges: [],
    }] },
  })
  assert.ok(published.ok(), await published.text())

  const readFile = async url => {
    const response = await page.request.get(url)
    assert.ok(response.ok(), await response.text())
    return response.text()
  }
  const savedViews = await readFile(`${model}/views`)
  const savedSVG = await readFile(`${model}/views/${viewID}`)
  const writes = []
  const recordWrite = request => {
    if (['PUT', 'PATCH', 'DELETE'].includes(request.method()) && request.url().startsWith(`${files}/`)) {
      writes.push([request.method(), request.url()])
    }
  }
  const indexed = content => page.waitForResponse(response => response.url() === `${model}/source-index` &&
    response.request().method() === 'POST' && response.request().postDataJSON()?.content === content && response.ok(),
  { timeout: 155_000 })
  const tabs = name => page.getByRole('button', { name, exact: true })
  const editor = page.locator('.source-editor:not([inert]) .cm-content')
  const activeFile = name => page.locator(`.project-model button[data-active="true"][title="${name}"]`)
  const editorLine = text => editor.locator('.cm-line').filter({ hasText: text })
  const activeLine = text => editor.locator('.cm-activeLine.cm-line').filter({ hasText: text })
  const readEditor = () => editor.evaluate(content => content.cmTile.root.view.state.doc.toString())
  const view = page.getByLabel('Diagram view', { exact: true })
  const diagram = page.getByLabel('Interactive SysML diagram')
  const card = name => diagram.locator(`[data-view-key="Navigation::rig::${name}"]`)

  page.on('request', recordWrite)
  try {
    const address = new URL(base)
    address.search = new URLSearchParams({ project: id, file: sourceFile })
    await page.goto(address.href)
    await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
    const [savedIndex] = await Promise.all([indexed(source), tabs('Code').click()])
    assert.equal(await savedIndex.headerValue('skyview-source-revision'), revisions.get(sourceFile))
    assert.match(await savedIndex.headerValue('skyview-project-source-revision'), /^[0-9a-f]{64}$/)
    assert.match(await savedIndex.headerValue('skyview-source-standards'), /^[0-9a-f]{64}$/)
    await assertNativeReference(savedIndex, source)
    await clickReference(page, editorLine(localDeclaration))
    await activeFile(targetFile).waitFor()
    await activeLine(targetDeclaration).waitFor()
    assert.equal(await tabs('Code').getAttribute('aria-pressed'), 'true')

    await page.locator('.project-model').getByRole('button', { name: sourceFile, exact: true }).click()
    await activeFile(sourceFile).waitFor()
    await tabs('Diagram').click()
    await view.selectOption({ label: viewTitle })
    await card('selected').click({ button: 'right' })
    await page.getByRole('menuitem', { name: 'Show in Code', exact: true }).click()
    await activeLine(localDeclaration).waitFor()
    assert.equal(await tabs('Code').getAttribute('aria-pressed'), 'true')
    await tabs('Split').click()
    await card('selected').waitFor()
    assert.equal(await view.inputValue(), `view:${viewID}`, 'Show in Code preserves the chosen saved view')

    const pendingDraftIndex = indexed(draft)
    await editor.evaluate((content, text) => {
      const view = content.cmTile.root.view
      view.focus()
      view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: text }, userEvent: 'input.paste' })
    }, draft)
    await card('selected').waitFor()
    const draftIndex = await pendingDraftIndex
    assert.equal(await draftIndex.headerValue('skyview-source-revision'), null, 'the draft index must not be a saved receipt')
    await assertNativeReference(draftIndex, draft)

    const confirm = page.getByRole('dialog', { name: 'Discard unsaved source edits?', exact: true })
    await clickReference(page, editorLine(localDeclaration))
    await confirm.waitFor()
    assert.match(await confirm.textContent(), /NavigationTypes\.sysml/)
    await activeFile(sourceFile).waitFor()
    await confirm.getByRole('button', { name: 'Cancel', exact: true }).click()
    await confirm.waitFor({ state: 'hidden' })
    assert.equal(await readEditor(), draft, 'canceling keeps the exact unsaved editor contents')
    assert.equal(await tabs('Split').getAttribute('aria-pressed'), 'true')
    assert.equal(await view.inputValue(), `view:${viewID}`)
    await card('selected').waitFor()

    await clickReference(page, editorLine(localDeclaration))
    await confirm.getByRole('button', { name: 'Discard and open', exact: true }).click()
    await activeFile(targetFile).waitFor()
    await activeLine(targetDeclaration).waitFor()
    assert.equal(await tabs('Split').getAttribute('aria-pressed'), 'true')
    assert.equal(await readFile(`${model}/download`), source)
    assert.equal(await readFile(`${targetModel}/download`), target)
    assert.equal(await readFile(`${model}/views`), savedViews)
    assert.equal(await readFile(`${model}/views/${viewID}`), savedSVG)
    assert.deepEqual(writes, [], 'source navigation does not write either model or its saved view')
  } finally {
    page.off('request', recordWrite)
  }
}

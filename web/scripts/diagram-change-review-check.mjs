import assert from 'node:assert/strict'

const name = 'ChangeReview.sysml'
const rig = 'ChangeReview::rig'
const alpha = `${rig}::alpha`
const beta = `${rig}::beta`
const source = `package ChangeReview {
    part def Device;
    port def Link;
    part rig {
        part alpha;
        part beta;
        dependency route from alpha to beta;
    }
}
`

export async function verifyDiagramChangeReview(page, base) {
 const project = await page.request.post(new URL('/api/projects', base).href, { data: { name: 'Diagram change review fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${new URL(`/api/projects/${id}/files`, base).href}`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const model = `${files}/${name}`
 const view = await page.request.put(`${model}/views`, { headers: { 'If-Match': revision }, data: { version: 2, views: [{
  id: 'review', title: 'Review layout', owner: '.', subject: rig, presentation: true, width: 900, height: 520,
  nodes: [{ element: alpha, x: 90, y: 120, width: 260, height: 190 }, { element: beta, x: 490, y: 120, width: 260, height: 190 }],
  edges: [],
 }] } })
 assert.ok(view.ok(), await view.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await page.getByLabel('Diagram projection').selectOption('interconnection')
 await page.getByRole('button', { name: 'Split', exact: true }).click()
 const diagram = page.getByLabel('Interactive SysML diagram')
 await diagram.locator(`[data-native-id="${alpha}"]`).waitFor()
 const toggle = diagram.getByRole('button', { name: 'Review diagram changes', exact: true })
 await toggle.press('Enter')
 const review = diagram.getByRole('region', { name: 'Diagram change review' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()

 const editor = page.locator('.source-editor .cm-content')
 const code = page.getByRole('region', { name: 'Model source' })
 const renamed = source.replaceAll('alpha', 'receiver')
 await editor.press('Control+a')
 await page.keyboard.insertText(renamed)
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor()
 const draftRename = diagram.getByRole('img', { name: `Modified in the Code draft: ${alpha}`, exact: true })
 await draftRename.waitFor()
 assert.equal(await diagram.getByRole('img', { name: 'Modified in the Code draft: route', exact: true }).count(), 0)
 await code.getByRole('button', { name: 'Revert', exact: true }).click()
 await draftRename.waitFor({ state: 'hidden' })
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor({ state: 'hidden' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'revert leaves the saved source intact')

 const draft = source.replace('part alpha;', 'part alpha : Device { port ingress : Link; }\n        part gamma;')
  .replace('dependency route from alpha to beta;', 'dependency route from alpha to gamma;\n        dependency extra from gamma to beta;')
 await editor.press('Control+a')
 await page.keyboard.insertText(draft)
 await review.getByText('Unsaved Code changes (5)', { exact: true }).waitFor()
 await diagram.getByRole('img', { name: `Modified in the Code draft: ${alpha}`, exact: true }).waitFor()
 await diagram.getByRole('img', { name: 'Modified in the Code draft: route', exact: true }).waitFor()
 assert.equal(await diagram.locator(`[data-native-id="${rig}::gamma"]`).count(), 0, 'draft-only nodes are not drawn')
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'review never saves the draft')

 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (5)', { exact: true }).waitFor()
 await diagram.getByRole('img', { name: `Added since the saved review baseline: ${rig}::gamma`, exact: true }).waitFor()
 const modifiedPart = diagram.getByRole('img', { name: `Modified since the saved review baseline: ${alpha}`, exact: true })
 const addedPort = diagram.getByRole('img', { name: 'Added since the saved review baseline: ingress', exact: true })
 const addedEdge = diagram.getByRole('img', { name: 'Added since the saved review baseline: extra', exact: true })
 await modifiedPart.waitFor()
 await addedPort.waitFor()
 await addedEdge.waitFor()
 const theme = page.locator('html')
 const previousTheme = await theme.getAttribute('data-theme')
 await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
 assert.notEqual(await theme.getAttribute('data-theme'), previousTheme)
 await modifiedPart.waitFor()
 await addedPort.waitFor()
 await addedEdge.waitFor()

 await views.selectOption({ label: 'Review layout' })
 const card = diagram.locator(`[data-view-key="${alpha}"]`)
 await card.waitFor()
 await modifiedPart.waitFor()
 const svg = await (await page.request.get(`${model}/views/review`)).text()
 const presentation = await (await page.request.get(`${model}/views`)).text()
 assert.match(svg, /<svg\b/)
 assert.doesNotMatch(svg, /diagram-change|since the saved review baseline/)
 await toggle.press('Enter')
 await review.waitFor({ state: 'hidden' })
 await modifiedPart.waitFor({ state: 'hidden' })
 assert.equal(await (await page.request.get(`${model}/views/review`)).text(), svg, 'browser change overlays stay out of SVG')
 assert.equal(await (await page.request.get(`${model}/views`)).text(), presentation, 'review never persists decoration in the view')
 await toggle.press('Enter')
 await modifiedPart.waitFor()

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'undo restores the saved source exactly')

 await views.selectOption({ label: 'Review layout' })
 await card.waitFor()
 await card.click({ button: 'right' })
 await page.getByRole('menuitem', { name: 'Remove from this view', exact: true }).click()
 await card.waitFor({ state: 'detached' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 await review.getByRole('button', { name: 'Reset saved review baseline', exact: true }).click()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'presentation-only edits stay out of source review')

 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await editor.press('Control+a')
 await page.keyboard.insertText(source.replace('        part beta;\n        dependency route from alpha to beta;\n', ''))
 await review.getByText('Unsaved Code changes (2)', { exact: true }).waitFor()
 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (2)', { exact: true }).click()
 await review.getByText(`Deleted ${beta}`, { exact: true }).waitFor()
 await review.getByText(`Deleted ${rig}::route`, { exact: true }).waitFor()
 assert.equal(await diagram.locator(`[data-native-id="${beta}"]`).count(), 0, 'review never restores a deleted node')
 assert.equal(await diagram.getByText('route', { exact: true }).count(), 0, 'review never restores a deleted edge')
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)

 await editor.press('Control+a')
 await page.keyboard.insertText(renamed)
 await review.getByText('Unsaved Code changes (1)', { exact: true }).waitFor()
 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (1)', { exact: true }).waitFor()
 await page.reload()
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await diagram.locator(`[data-native-id="${rig}::receiver"]`).waitFor()
 await toggle.press('Enter')
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), renamed, 'reload uses the current saved source as its new review baseline')
}

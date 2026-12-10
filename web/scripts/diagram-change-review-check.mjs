import assert from 'node:assert/strict'

const name = 'ChangeReview.sysml'
const rig = 'ChangeReview::rig'
const alpha = `${rig}::alpha`
const beta = `${rig}::beta`
const source = `package ChangeReview {
    part def Device;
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
 await page.getByRole('button', { name: 'Skip', exact: true }).click()
 const views = page.getByLabel('Diagram view', { exact: true })
 await views.selectOption('model')
 await page.getByLabel('Model scope').selectOption({ label: rig })
 await page.getByRole('button', { name: 'Split', exact: true }).click()
 const diagram = page.getByLabel('Interactive SysML diagram')
 await diagram.locator(`[data-native-id="${alpha}"]`).waitFor()
 const toggle = diagram.getByRole('button', { name: 'Review diagram changes', exact: true })
 await toggle.press('Enter')
 const review = diagram.getByRole('region', { name: 'Diagram change review' })
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()

 const draft = source.replace('part alpha;', 'part alpha : Device;\n        part gamma;')
  .replace('dependency route from alpha to beta;', 'dependency route from alpha to gamma;')
 const editor = page.locator('.source-editor .cm-content')
 await editor.press('Control+a')
 await page.keyboard.insertText(draft)
 await review.getByText('Unsaved Code changes (3)', { exact: true }).waitFor()
 await diagram.getByRole('img', { name: `Modified in the Code draft: ${alpha}`, exact: true }).waitFor()
 await diagram.getByRole('img', { name: 'Modified in the Code draft: route', exact: true }).waitFor()
 assert.equal(await diagram.locator(`[data-native-id="${rig}::gamma"]`).count(), 0, 'draft-only nodes are not drawn')
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'review never saves the draft')

 const code = page.getByRole('region', { name: 'Model source' })
 await code.getByRole('button', { name: 'Save', exact: true }).click()
 await review.getByText('Saved since review baseline (3)', { exact: true }).waitFor()
 await diagram.getByRole('img', { name: `Added since the saved review baseline: ${rig}::gamma`, exact: true }).waitFor()
 await page.getByRole('button', { name: 'Toggle theme', exact: true }).click()
 await diagram.getByRole('img', { name: `Modified since the saved review baseline: ${alpha}`, exact: true }).waitFor()
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source, 'undo restores the saved source exactly')

 await views.selectOption({ label: 'Review layout' })
 const card = diagram.locator(`[data-view-key="${alpha}"]`)
 await card.waitFor()
 const svg = await (await page.request.get(`${model}/views/review`)).text()
 assert.match(svg, /<svg\b/)
 await toggle.press('Enter')
 await review.waitFor({ state: 'hidden' })
 assert.equal(await (await page.request.get(`${model}/views/review`)).text(), svg, 'browser change overlays stay out of SVG')
 await toggle.press('Enter')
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
 assert.equal(await diagram.locator(`[data-native-id="${beta}"]`).count(), 0, 'review never restores a deleted node')
 await page.locator('.diagram-toolbar').getByRole('button', { name: 'Undo', exact: true }).click()
 await review.getByText('Saved since review baseline (0)', { exact: true }).waitFor()
 assert.equal(await (await page.request.get(`${model}/download`)).text(), source)
}

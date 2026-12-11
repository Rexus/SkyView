import assert from 'node:assert/strict'
import { setTimeout as delay } from 'node:timers/promises'

export async function assertAuthoringNativeValidation(page, model, expectedFiles) {
 const deadline = Date.now() + 60_000
 let report
 do {
  const native = await page.request.post(`${model}/validate-native`, { data: {}, timeout: 120000 })
  assert.ok(native.ok(), await native.text())
  report = await native.json()
  if (report.status !== 'unavailable' || report.error !== 'native checker is busy; retry shortly') break
  await delay(500)
 } while (Date.now() < deadline)
 assert.equal(report.status, 'passed', report.error ?? JSON.stringify(report.diagnostics))
 const { files: models } = await (await page.request.get(new URL('.', model).href.replace(/\/$/, ''))).json()
 for (const name of expectedFiles) assert.ok(models.some(entry => entry.name === name), `missing model ${name}`)
 assert.equal(report.filesChecked, models.length, 'native validation checks the full project')
}

const capturedLines = [
  ['part def Camera {', { part: 'keyword', Camera: 'type' }],
  ['part controller : Components::FlightController;', { part: 'keyword', Components: 'namespace', FlightController: 'type' }],
  ['connection cameraLink connect', { connection: 'keyword', connect: 'keyword' }],
  ['attribute preflightPassed : Boolean;', { attribute: 'keyword', preflightPassed: 'property', Boolean: 'type' }],
]

const openingLines = [
  ['package InspectionDrone {', { package: 'keyword', InspectionDrone: 'namespace' }],
  ['private import ScalarValues::*;', { private: 'modifier', import: 'keyword', ScalarValues: 'namespace' }],
  ['item def BatteryStatus;', { item: 'keyword', BatteryStatus: 'type' }],
]

const closingLines = [
  ['verification reserveCheck {', { verification: 'keyword' }],
  ['verification imageCheck {', { verification: 'keyword' }],
  ['objective { verify Requirements::inspectionEvidence; }', { objective: 'keyword', Requirements: 'namespace' }],
]

async function waitForSyntax(page, theme, samples) {
  try {
    await page.waitForFunction(({ theme, samples }) => {
      const editor = document.querySelector('.source-editor:not([data-preparing]) .cm-editor[data-syntax-ready="true"]')
      const scroller = editor?.querySelector('.cm-scroller')
      if (document.documentElement.dataset.theme !== theme || !scroller) return false

      const viewport = scroller.getBoundingClientRect()
      const visible = element => {
        const bounds = element.getBoundingClientRect()
        return bounds.width > 0 && bounds.height > 0 && bounds.top >= viewport.top && bounds.bottom <= viewport.bottom &&
          bounds.right > viewport.left && bounds.left < viewport.right
      }
      const lines = [...editor.querySelectorAll('.cm-content > .cm-line')].filter(visible)
      const palette = getComputedStyle(editor)
      const color = document.createElement('canvas').getContext('2d')
      const normalized = value => {
        color.fillStyle = value
        return color.fillStyle
      }
      return samples.every(([source, tokens]) => {
        const line = lines.find(candidate => candidate.textContent.trim().startsWith(source))
        if (!line) return false
        const spans = [...line.querySelectorAll('span')].filter(visible)
        return Object.entries(tokens).every(([token, style]) => {
          const expected = palette.getPropertyValue(`--syntax-${style}`).trim()
          return expected && spans.some(span => span.textContent === token &&
            normalized(getComputedStyle(span).color) === normalized(expected))
        })
      })
    }, { theme, samples }, { timeout: 15_000 })
  } catch (error) {
    throw new Error(`Syntax highlighting in ${theme} mode did not reach these visible lines: ${samples.map(([line]) => line).join(', ')}`, { cause: error })
  }
}

export const verifyCapturedSource = page => waitForSyntax(page, 'light', capturedLines)

export async function verifyReloadedSource(page) {
  await page.reload()
  await waitForSyntax(page, 'light', openingLines)
  await page.getByRole('button', { name: 'Toggle theme' }).click()
  await waitForSyntax(page, 'dark', openingLines)

  const scroller = page.locator('.source-editor .cm-scroller')
  await scroller.evaluate(element => { element.scrollTop = element.scrollHeight })
  await waitForSyntax(page, 'dark', closingLines)
  await page.getByRole('button', { name: 'Code', exact: true }).click()
  await scroller.evaluate(element => { element.scrollTop = 0 })
  await waitForSyntax(page, 'dark', openingLines)
}

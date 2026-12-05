import test from 'node:test'
import assert from 'node:assert/strict'
import { readFileSync } from 'node:fs'
import { themedDiagramSVG } from '../src/diagramScene.ts'

function tokens(file, theme) {
  const css = readFileSync(new URL(file, import.meta.url), 'utf8')
  const body = css.split(`:root[data-theme="${theme}"] {`)[1].split('}')[0]
  return Object.fromEntries([...body.matchAll(/(--[\w-]+):\s*([^;]+);/g)].map(([, name, value]) => [name, value]))
}

function luminance(hex) {
  const rgb = hex.slice(1).match(/../g).map(value => parseInt(value, 16) / 255)
  const [r, g, b] = rgb.map(v => v <= .04045 ? v / 12.92 : ((v + .055) / 1.055) ** 2.4)
  return .2126 * r + .7152 * g + .0722 * b
}
function contrast(a, b) {
  const [high, low] = [luminance(a), luminance(b)].sort((a, b) => b - a)
  return (high + .05) / (low + .05)
}

for (const theme of ['light', 'dark']) {
  test(`${theme}: native documentation is distinct and readable on editor backgrounds`, () => {
    const t = tokens('../src/theme.css', theme)
    const documentation = t['--syntax-documentation']
    assert.notEqual(documentation, t['--syntax-comment'])
    assert.notEqual(documentation, t['--syntax-string'])
    for (const background of ['--source-surface', '--accent-soft']) {
      assert.ok(contrast(documentation, t[background]) >= 4.5, `documentation text on ${background}`)
    }
  })

  test(`${theme}: action states, selected rows and table text remain readable`, () => {
    const t = tokens('../src/theme.css', theme)
    for (const background of ['--accent', '--accent-hover', '--accent-pressed']) {
      assert.ok(contrast(t['--on-accent'], t[background]) >= 4.5, `${background} action text`)
    }
    for (const background of ['--table-surface', '--table-hover', '--accent-soft', '--selected-hover']) {
      for (const foreground of ['--table-text', '--table-secondary', '--table-link', '--accent']) {
        assert.ok(contrast(t[foreground === '--accent' && background === '--selected-hover' ? '--selected-ink' : foreground], t[background]) >= 4.5, `${foreground} on ${background}`)
      }
    }
    for (const background of ['--bg-panel', '--warning-soft', '--source-surface']) {
      assert.ok(contrast(t['--warning'], t[background]) >= 4.5, `warning text on ${background}`)
    }
    for (const background of ['--bg-panel', '--source-surface']) {
      assert.ok(contrast(t['--warning-mark'], t[background]) >= 3, `warning mark on ${background}`)
    }
    assert.notEqual(t['--accent-soft'], t['--selected-hover'], 'selection has its own hover feedback')
  })
}

test('light canvas is brighter than the surrounding panels and keeps a distinct scope frame', () => {
  const drawing = tokens('../../internal/views/diagram.css', 'light')
  const workbench = tokens('../src/theme.css', 'light')
  const canvas = drawing['--canvas-surface']
  for (const surface of ['--bg-panel', '--bg-panel-2', '--bg-header']) {
    assert.ok(luminance(canvas) > luminance(workbench[surface]), `canvas is lighter than ${surface}`)
  }
  assert.ok(contrast(drawing['--scope-border'], canvas) >= 3)
})

test('SVG download selects the visible theme without rewriting drawing or project colours', () => {
  const svg = '<svg xmlns="http://www.w3.org/2000/svg" data-theme="light"><rect fill="#102030"/><text>data-theme="light"</text></svg>'
  assert.equal(themedDiagramSVG(svg, 'dark'), svg.replace('data-theme="light"', 'data-theme="dark"'))
  assert.equal(themedDiagramSVG(svg, 'light'), svg)
  assert.equal(themedDiagramSVG(svg, 'unexpected'), svg)
})

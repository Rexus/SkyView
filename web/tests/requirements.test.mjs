import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'
import { filterRequirements, projectRequirements, requirementCSV, requirementLayout } from '../src/requirementTable.ts'
import { requirementConstraints, satisfiesFor, verificationCasesFor } from '../src/utils.ts'

test('Requirements inherit constraint text while traces stay on their authored targets', () => {
 const definition = { id: 'pressure', kind: 'requirement', isDef: true, children: ['range', 'stable'] }
 const intake = { id: 'intake', kind: 'requirement', typeId: definition.id }
 const exhaust = { id: 'exhaust', kind: 'requirement', typeId: definition.id }
 const rig = { id: 'rig', kind: 'part' }
 const testCase = { id: 'intake-check', kind: 'verification case' }
 const elements = [definition, intake, exhaust, rig, testCase,
  { id: 'range', kind: 'constraint', parentId: definition.id, constraintRole: 'require' },
  { id: 'stable', kind: 'constraint', parentId: definition.id, constraintRole: 'assume' },
  { id: 'satisfy-intake', kind: 'satisfy', requirementId: intake.id, satisfierId: rig.id },
  { id: 'definition-satisfy', kind: 'satisfy', requirementId: definition.id, satisfierId: rig.id },
  { id: 'verify-intake', kind: 'verify', requirementId: intake.id, parentId: testCase.id },
  { id: 'definition-verify', kind: 'verify', requirementId: definition.id, parentId: testCase.id },
 ]
 const model = { elements }
 assert.deepEqual(requirementConstraints(model, exhaust).map(e => e.id), ['range'])
 assert.deepEqual(requirementConstraints(model, exhaust, 'assume').map(e => e.id), ['stable'])
 assert.deepEqual(satisfiesFor(model, intake), [rig])
 assert.deepEqual(verificationCasesFor(model, intake), [testCase])
 assert.deepEqual(satisfiesFor(model, exhaust), [])
 assert.deepEqual(verificationCasesFor(model, exhaust), [])
})

const make = (id, kind, fields = {}) => ({ id, kind, name: id, qname: `PumpSystem::${id}`, line: 2,
 spans: { name: { start: 0, end: 1 }, type: { start: 0, end: 0 } }, ...fields })
const model = { rootId: 'root', rootName: 'Model', diagnostics: [], elements: [
 make('root', 'root'), make('requirements', 'package'),
 make('Limit', 'requirement', { isDef: true, children: ['subject', 'constraint', 'ambient'] }),
 make('minFlow', 'requirement', { name: 'Minimum flow', shortName: 'REQ-2', parentId: 'requirements', typeId: 'Limit', doc: 'Reason for the limit.', line: 12 }),
 make('maxFlow', 'requirement', { name: 'Maximum flow', shortName: 'REQ-10', parentId: 'requirements', doc: '=2+3', line: 22 }),
 make('subject', 'subject', { name: 'pump', type: 'Pump', parentId: 'Limit' }),
 make('constraint', 'constraint', { parentId: 'Limit', constraintRole: 'require', expression: 'flow >= 10' }),
 make('ambient', 'constraint', { parentId: 'Limit', constraintRole: 'assume', expression: 'temp < 100' }),
 make('installedPump', 'part'), make('run', 'verification', { name: 'Flow test' }),
 make('flow-verify', 'verify', { parentId: 'run', requirementId: 'minFlow' }),
 make('flow-satisfy', 'satisfy', { requirementId: 'minFlow', satisfierId: 'installedPump' }),
] }

test('Requirement review and CSV use the same projected values', () => {
 const rows = projectRequirements(model)
 const all = filterRequirements(rows, '', 'all', {}, [{ id: 'id', direction: 'asc' }])
 assert.deepEqual(all.map(row => row.requirement.id), ['minFlow', 'maxFlow', 'Limit'])
 assert.equal(all[0].values.subject, 'pump : Pump')
 assert.equal(all[0].values.constraint, 'flow >= 10')
 assert.equal(all[0].values.documentation, 'Reason for the limit.')
 assert.equal(all[0].values.assumptions, 'temp < 100')
 assert.deepEqual(all[0].gaps, [])
 assert.deepEqual(filterRequirements(rows, '', 'verification', {}, []).map(row => row.requirement.id), ['maxFlow'])
 assert.deepEqual(filterRequirements(rows, 'pump test', 'all', { name: 'minimum' }, []).map(row => row.requirement.id), ['minFlow'])
 const csv = requirementCSV(all.slice(0, 2), ['documentation', 'id', 'verification'])
 assert.match(csv, /^"Documentation","ID","Planned verification"\r\n/)
 assert.match(csv, /"Reason for the limit\.","REQ-2","Flow test"/)
 assert.match(csv, /"'=2\+3","REQ-10",""/)
 assert.match(requirementCSV([{ ...all[0], values: { ...all[0].values, documentation: 'One, "two"\nthree' } }], ['documentation']), /"One, ""two""\r\nthree"/)
 const layout = requirementLayout([{ id: 'name', visible: false, width: 10000 }, { id: 'name' }, { id: 'foreign' }])
 assert.deepEqual(layout[0], { id: 'name', visible: true, width: 720 })
 assert.equal(new Set(layout.map(column => column.id)).size, layout.length)
 assert.deepEqual(layout.slice(1, 4).map(column => column.id), ['status', 'dependencies', 'subrequirements'])
})

test('Requirement coverage keeps dependency suppliers, nested usages and assertion polarity separate', () => {
 const req = (id, fields) => make(id, 'requirement', fields)
 const assertion = (id, target, negated = false, satisfierId = 'machine') =>
  make(id, 'satisfy', { requirementId: target, satisfierId, negated })
 const dependency = (id, sourceId, targetId, target = targetId) => make(id, 'dependency', { sourceId, targetId, target })
 const elements = [
  req('parent'), req('child', { parentId: 'parent' }), req('grandchild', { parentId: 'child' }),
  req('referenced', { parentId: 'parent', direction: 'ref' }), req('type', { parentId: 'parent', isDef: true }),
  req('supplier'), req('client'), req('other'), req('unknown'), make('machine', 'part'),
  assertion('parent-positive', 'parent'), assertion('child-positive', 'child'), assertion('grandchild-negative', 'grandchild', true),
  assertion('supplier-positive', 'supplier'), assertion('other-positive', 'other'), assertion('other-negative', 'other', true),
  assertion('unknown-negative', 'unknown', true, 'missing'),
  dependency('provide', 'parent', 'supplier'), dependency('duplicate', 'parent', 'supplier'),
  dependency('consumer', 'client', 'parent'), dependency('nonRequirement', 'parent', 'machine'),
  dependency('external', 'supplier', undefined, 'OtherFile::external'),
 ]
 const rows = new Map(projectRequirements({ ...model, elements }).map(row => [row.requirement.id, row]))
 const parent = rows.get('parent')
 assert.equal(parent.status, 'asserted')
 assert.equal(parent.dependencies.tone, 'positive')
 assert.deepEqual(parent.dependencies.links.map(link => link.requirement.id), ['supplier'])
 assert.equal(parent.subrequirements.tone, 'negative')
 assert.equal(parent.values.subrequirements, '1/2 asserted')
 assert.deepEqual(parent.subrequirements.links.map(link => link.requirement.id), ['child', 'grandchild'])
 assert.equal(rows.get('supplier').dependencies.links[0].status, 'unresolved')
 assert.equal(rows.get('grandchild').status, 'negated')
 assert.deepEqual(rows.get('grandchild').negativeAssertions.map(element => element.id), ['machine'])
 assert.equal(rows.get('grandchild').gaps.includes('satisfaction'), false)
 assert.equal(rows.get('other').status, 'mixed')
 assert.equal(rows.get('unknown').status, 'unresolved')
 assert.equal(rows.get('type').status, 'definition')
 assert.equal(rows.get('client').status, 'unassessed')
 assert.deepEqual(satisfiesFor({ elements }, rows.get('grandchild').requirement), [])
})

test('Requirements workbench filters, rearranges, exports, and edits the selected row', async () => {
 const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/', pretendToBeVisual: true })
 const descriptors = new Map()
 for (const key of ['window', 'Window', 'document', 'navigator', 'localStorage', 'HTMLElement', 'Element', 'Node', 'Text', 'MutationObserver']) {
  descriptors.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
  Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
 }
 const rect = () => ({ x: 0, y: 0, top: 0, left: 0, bottom: 20, right: 300, width: 300, height: 20 })
 dom.window.Range.prototype.getBoundingClientRect = rect
 dom.window.Range.prototype.getClientRects = () => [rect()]
 const priorAct = globalThis.IS_REACT_ACT_ENVIRONMENT
 globalThis.IS_REACT_ACT_ENVIRONMENT = true
 const temp = await mkdtemp(fileURLToPath(new URL('./.requirements-', import.meta.url)))
 const createURL = URL.createObjectURL, revokeURL = URL.revokeObjectURL
 let root, blob, downloaded
 URL.createObjectURL = value => { blob = value; return 'blob:http://localhost/requirements' }
 URL.revokeObjectURL = () => {}
 dom.window.HTMLAnchorElement.prototype.click = function () { downloaded = this.download }
 try {
  const output = `${temp}/RequirementsView.mjs`
  await build({ stdin: { contents: 'export {default} from "../src/components/RequirementsView"',
   resolveDir: fileURLToPath(new URL('.', import.meta.url)) }, outfile: output, bundle: true,
   packages: 'external', platform: 'node', format: 'esm', jsx: 'automatic', loader: { '.css': 'empty' } })
  const { default: Workbench } = await import(pathToFileURL(output).href)
  const { act, createElement, useState } = await import('react')
  const { createRoot } = await import('react-dom/client')
  const { EditorView } = await import('@codemirror/view')
  const host = document.querySelector('#root')
  let sourceLine, satisfied, added, patched, acceptSave = false
  const prose = 'Close the valve.\n\n* Record <img src=x onerror=alert(1)> as text.\n  * Record the time.'
  const representationSource = 'language "English" /*\n    ' + prose + '\n*/'
  const workbenchModel = { ...model, elements: [...model.elements,
   make('procedure', 'constraint', { parentId: 'minFlow', constraintRole: 'require',
    textualRepresentations: [{ language: 'English', text: prose, source: representationSource, declaration: { start: 5, end: 70 } }] }),
  ] }
  root = createRoot(host)
  function Harness() {
   const [selectedId, setSelectedId] = useState(null)
   return createElement(Workbench, { model: workbenchModel, fileName: 'models/Pump.sysml', selectedId, onSelect: setSelectedId,
    onShowInSource: line => { sourceLine = line }, onAddSatisfy: id => { satisfied = id },
    onAddRequirement: parent => { added = parent }, onDelete: () => {},
    onPatch: async (id, patch) => { patched = [id, patch]; return acceptSave } })
  }
  const byText = (selector, label) => [...host.querySelectorAll(selector)].find(node => node.textContent.trim() === label)
  const button = label => [...host.querySelectorAll('button')].find(node => (node.getAttribute('aria-label') ?? node.textContent.trim()) === label)
  const click = label => act(async () => button(label).click())
  const change = (selector, value) => act(async () => {
   const field = host.querySelector(selector)
   const prototype = field.tagName === 'SELECT' ? dom.window.HTMLSelectElement.prototype : dom.window.HTMLInputElement.prototype
   Object.getOwnPropertyDescriptor(prototype, 'value').set.call(field, value)
   field.dispatchEvent(new dom.window.Event(field.tagName === 'SELECT' ? 'change' : 'input', { bubbles: true }))
  })
  const names = () => [...host.querySelectorAll('tbody th[scope="row"]')].map(element => element.textContent.trim())
  await act(async () => root.render(createElement(Harness)))
  assert.deepEqual(names(), ['Minimum flow', 'Maximum flow', 'Limit'])
  const summary = host.querySelector('[aria-label="Requirement coverage summary"]')
  assert.match(summary.textContent, /3 rows.*1 asserted.*1 need review.*0 negated.*1 definition/)
  assert.equal(button('Details').disabled, true)
  assert.ok(host.querySelector('.requirements-titlebar').contains(button('Details')))
  await change('[aria-label="Requirement coverage"]', 'verification')
  assert.deepEqual(names(), ['Maximum flow'])
  assert.match(summary.textContent, /1 of 3 rows.*0 asserted.*1 need review/)
  assert.equal(button('Export CSV').textContent.trim(), '')
  await click('Export CSV')
  assert.equal(downloaded, 'Pump-requirements.csv')
  assert.match(await blob.text(), /REQ-10/)
  assert.doesNotMatch(await blob.text(), /REQ-2|Satisfaction assertions/)
  await click('Clear filters')
  await click('Column filters')
  await change('[aria-label="Filter Requirement column"]', 'minimum')
  assert.deepEqual(names(), ['Minimum flow'])
  await click('Clear filters')
  await act(async () => host.querySelector('[aria-label="Move Requirement column"]').dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'ArrowLeft', bubbles: true })))
  assert.equal(byText('thead tr:first-child th', 'Requirement').cellIndex, 1)
  const handle = host.querySelector('[aria-label="Resize Requirement column"]')
  const width = Number(handle.getAttribute('aria-valuenow'))
  await act(async () => handle.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })))
  assert.equal(Number(handle.getAttribute('aria-valuenow')), width + 16)
  assert.match(localStorage.getItem('skyview-requirement-columns'), /"width":216/)
  await click('Minimum flow')
  assert.equal(button('Details').disabled, false)
  await click('Show in Code')
  assert.equal(sourceLine, 12)
  await click('Add satisfaction link')
  assert.equal(satisfied, 'minFlow')
  await click('Add requirement')
  assert.equal(added, 'requirements')
  await click('Details')
  const switchMode = (group, mode) => act(async () => byText(`[aria-label="${group}"] button`, mode).click())
  const constraints = host.querySelector('[aria-label="Constraint content"]')
  assert.equal(constraints.querySelector('.constraint-prose').textContent, prose)
  assert.equal(constraints.querySelector('img'), null)
  assert.match(constraints.querySelector('[aria-label="Assumptions"]').textContent, /temp < 100/)
  await switchMode('Constraint view', 'Code')
  assert.equal(constraints.querySelector('.constraint-source').textContent, representationSource)
  assert.equal(host.querySelector('.element-doc-preview').textContent.trim(), 'Reason for the limit.')
  await switchMode('Documentation view', 'Code')
  const editor = EditorView.findFromDOM(host.querySelector('.element-doc-editor .cm-editor'))
  const updated = '**Updated rationale**'
  await act(async () => {
   editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: updated } })
  })
  await switchMode('Documentation view', 'Preview')
  assert.equal(constraints.querySelector('.constraint-source').textContent, representationSource)
  await switchMode('Constraint view', 'Preview')
  assert.equal(constraints.querySelector('.constraint-prose').textContent, prose)
  await click('Undo')
  assert.equal(host.querySelector('.element-doc-preview').textContent.trim(), 'Reason for the limit.')
  assert.equal(button('Save documentation').disabled, true)
  await click('Redo')
  assert.equal(host.querySelector('.element-doc-preview strong').textContent, 'Updated rationale')
  await click('Save documentation')
  assert.match(host.querySelector('[role="alert"]').textContent, /Save failed/)
  assert.ok(host.querySelector('[role="dialog"]'), 'failed saves leave the draft open')
  acceptSave = true
  await click('Save documentation')
  assert.deepEqual(patched, ['minFlow', { id: 'minFlow', doc: updated }])
  assert.equal(host.querySelector('[role="dialog"]'), null)
 } finally {
  const { act } = await import('react'); if (root) await act(async () => root.unmount())
  URL.createObjectURL = createURL; URL.revokeObjectURL = revokeURL
  globalThis.IS_REACT_ACT_ENVIRONMENT = priorAct
  dom.window.close(); await rm(temp, { recursive: true, force: true })
  for (const [key, descriptor] of descriptors) {
   if (descriptor) Object.defineProperty(globalThis, key, descriptor)
   else delete globalThis[key]
  }
 }
})

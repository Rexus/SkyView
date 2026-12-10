import assert from 'node:assert/strict'
import test from 'node:test'
import { diagramCreation } from '../src/diagramAuthoring.ts'

const content = "package Assembly { part def 'Controller Type'; part rig; item def Payload; }"
const nameSpan = text => ({ start: content.indexOf(text), end: content.indexOf(text) + text.length })
const element = (id, name, kind, parentId, text = name) => ({ id, name, kind, parentId, qname: id, spans: { name: nameSpan(text) } })
const owner = element('Assembly', 'Assembly', 'package', 'root')
const part = element('Assembly::rig', 'rig', 'part', owner.id)
const definition = { ...element('Assembly::Controller Type', 'Controller Type', 'part', owner.id, "'Controller Type'"), isDef: true }
const item = { ...element('Assembly::Payload', 'Payload', 'item', owner.id), isDef: true }
const port = element('Assembly::rig::signal', 'signal', 'port', part.id)
const external = { ...element('Shared::Transport', 'Transport', 'part', 'Shared'), file: 'Shared.sysml' }
const projected = { ...element('Assembly::rig::nested', 'nested', 'part', part.id), implicit: true }
const file = { name: 'Assembly.sysml', content, model: { elements: [owner, part, definition, item, port], external: [external] } }
const point = { x: 27, y: 58 }

test('diagram toolbar and canvas share structural commands and keep canvas placement', () => {
  const created = []
  const creation = diagramCreation({ file, owner, create: (request, position) => created.push({ request, position }) })
  const labels = items => items.map(item => item.label)
  const canvas = creation.menu({ point })
  assert.deepEqual(labels(creation.commands()), labels(canvas))
  assert.deepEqual(labels(canvas), [
    'Add part', 'Add part definition', 'Add part and new definition', 'Add item', 'Add item definition',
    'Add attribute', 'Add attribute definition', 'Add port', 'Add port definition',
  ])
  canvas.find(item => item.label === 'Add item').run()
  creation.commands(part).find(item => item.label === 'Add attribute').run()
  creation.menu({ element: part, point }).find(item => item.label === 'Add port').run()
  creation.commands().find(item => item.label === 'Add part and new definition').run()
  creation.addPart(point)
  assert.deepEqual(created, [
    { request: { parent: owner.id, kind: 'item', isDef: false }, position: point },
    { request: { parent: part.id, kind: 'attribute', isDef: false }, position: undefined },
    { request: { parent: part.id, kind: 'port', isDef: false }, position: undefined },
    { request: { parent: owner.id, kind: 'part', isDef: false, withDefinition: true }, position: undefined },
    { request: { parent: owner.id, kind: 'part', isDef: false }, position: point },
  ])
})

test('diagram commands use qualified local definitions and leave foreign or synthetic cards uneditable', () => {
  const created = [], connection = [], navigation = []
  const actions = { rename: id => navigation.push(id), showInCode: selected => navigation.push(selected.id) }
  const creation = diagramCreation({ file, owner, actions, create: request => created.push(request),
    openConnection: (...target) => connection.push(target) })
  creation.commands(definition).find(item => item.label === 'Create typed part').run()
  creation.menu({ element: item, point }).find(item => item.label === 'Create typed item').run()
  assert.deepEqual(created, [
    { parent: owner.id, kind: 'part', isDef: false, type: "Assembly::'Controller Type'" },
    { parent: owner.id, kind: 'item', isDef: false, type: 'Assembly::Payload' },
  ])
  creation.commands(part).find(item => item.label === 'Connect ports…').run()
  creation.commands().find(item => item.label === 'Add connection…').run()
  assert.deepEqual(connection, [[owner.id, part.id], [owner.id]])
  for (const element of [external, projected]) {
    const items = creation.menu({ element, point })
    assert.deepEqual(items.map(item => item.label), ['Show in Code'])
    items[0].run()
    assert.deepEqual(creation.commands(element).map(item => item.label), creation.commands().map(item => item.label))
  }
  assert.deepEqual(navigation, [external.id, projected.id])
  const unavailable = diagramCreation({ file, owner, actions })
  assert.deepEqual(unavailable.commands(part), [])
  assert.equal(unavailable.addPart, undefined)
  assert.deepEqual(unavailable.menu({ element: part, point }).map(item => item.label), ['Show in Code'])
})

test('a port owner permits nested definitions and non-composite features', () => {
  const created = []
  const creation = diagramCreation({ file, owner: port, create: request => created.push(request) })
  const items = creation.commands()
  assert.deepEqual(items.map(item => item.label), [
    'Add part definition', 'Add item definition', 'Add attribute', 'Add attribute definition', 'Add port', 'Add port definition',
  ])
  assert.equal(creation.addPart, undefined)
  items.find(item => item.label === 'Add port').run()
  assert.deepEqual(created, [{ parent: port.id, kind: 'port', isDef: false }])
})

import assert from 'node:assert/strict'
import test from 'node:test'
import { diagramCreation } from '../src/diagramAuthoring.ts'
import { modelTypes } from '../src/modelTypes.ts'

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
  assert.deepEqual(labels(canvas.filter(item => item.group === 'Structure')), [
    'Add part', 'Add part definition', 'Add part and new definition', 'Add item', 'Add item definition',
    'Add attribute', 'Add attribute definition', 'Add port', 'Add port definition',
    'Add interface definition', 'Add enumeration definition',
  ])
  assert.deepEqual([...new Set(canvas.map(item => item.group))],
    ['Structure', 'Requirements', 'Behavior', 'Analysis', 'Model organization', 'Annotations'])
  canvas.find(item => item.label === 'Add item').run()
  canvas.find(item => item.label === 'Add requirement definition').run()
  canvas.find(item => item.label === 'Add verification case').run()
  canvas.find(item => item.label === 'Add view').run()
  creation.commands(part).find(item => item.label === 'Add attribute').run()
  creation.menu({ element: part, point }).find(item => item.label === 'Add port').run()
  creation.commands().find(item => item.label === 'Add part and new definition').run()
  creation.addPart(point)
  assert.deepEqual(created, [
    { request: { parent: owner.id, kind: 'item', isDef: false }, position: point },
    { request: { parent: owner.id, kind: 'requirement', isDef: true }, position: point },
    { request: { parent: owner.id, kind: 'verification', isDef: false }, position: point },
    { request: { parent: owner.id, kind: 'view', isDef: false }, position: point },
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

test('a writable part usage exposes simple native event creation in both menu paths', () => {
  const created = []
  const creation = diagramCreation({ file, owner, create: request => created.push(request) })
  const label = 'Add event occurrence'
  for (const commands of [creation.commands(part), creation.menu({ element: part, point })]) {
    const command = commands.find(item => item.label === label)
    assert.equal(command?.group, 'Behavior')
    command.run()
  }
  assert.deepEqual(created, [part, part].map(parent => ({ parent: parent.id, kind: 'event occurrence', isDef: false })))
  for (const element of [undefined, definition, projected, external, port]) {
    assert.equal(creation.menu({ element, point }).some(item => item.label === label), false)
  }
  assert.equal(creation.menu({ element: part, point, readOnly: true }).some(item => item.label === label), false)
})

test('a port context targets the native port and keeps a projected inherited port read-only', () => {
  const invoked = []
  const actions = {
    rename: id => invoked.push(['rename', id]),
    showInCode: selected => invoked.push(['source', selected.id]),
    openProperties: id => invoked.push(['properties', id]),
    deleteElement: id => invoked.push(['delete', id]),
  }
  const creation = diagramCreation({ file, owner, actions, create: request => invoked.push(['create', request.parent]) })
  const local = creation.menu({ element: port, point })
  for (const label of ['Add attribute', 'Properties', 'Rename…', 'Delete from model…']) {
    local.find(item => item.label === label).run()
  }
  const inherited = creation.menu({ element: port, point, readOnly: true })
  assert.deepEqual(inherited.map(item => item.label), ['Show in Code'])
  inherited[0].run()
  assert.deepEqual(invoked, [['create', port.id], ['properties', port.id], ['rename', port.id], ['delete', port.id], ['source', port.id]])
})

test('relationship commands join the shared palette and owned declarations get context actions', () => {
  const invoked = []
  const actions = {
    rename: id => invoked.push(['rename', id]),
    showInCode: selected => invoked.push(['source', selected.id]),
    openProperties: id => invoked.push(['properties', id]),
    deleteElement: id => invoked.push(['delete', id]),
    relationshipCommands: (scope, selected) => [{
      label: 'Trace requirement…', run: () => invoked.push(['trace', scope.id, selected?.id]),
    }],
  }
  const creation = diagramCreation({ file, owner, actions, create: () => {} })
  const palette = creation.commands(part)
  const context = creation.menu({ element: part, point })
  for (const commands of [palette, context]) {
    const trace = commands.find(item => item.label === 'Trace requirement…')
    assert.equal(trace.group, 'Relationships')
    trace.run()
  }
  context.find(item => item.label === 'Properties').run()
  context.find(item => item.label === 'Delete from model…').run()
  assert.deepEqual(invoked, [
    ['trace', owner.id, part.id], ['trace', owner.id, part.id], ['properties', part.id], ['delete', part.id],
  ])
  assert.deepEqual(creation.menu({ element: external, point }).map(item => item.label), ['Properties', 'Show in Code'])
})

test('library creation retains the canvas location and suggests only compatible library definitions', () => {
  const requested = [], created = []
  const actions = { rename: () => {}, showInCode: () => {}, chooseLibraryType: request => requested.push(request) }
  const creation = diagramCreation({ file, owner, actions,
    create: (request, position) => created.push({ request, position }) })
  const command = creation.menu({ point }).find(item => item.label === 'Add typed attribute…')
  assert.equal(command.group, 'From library')
  command.run()
  assert.equal(requested[0].owner.id, owner.id)
  assert.equal(created.length, 0)
  const type = (id, name, kind, library) => ({
    id, name, qualifiedName: library ? `Standard::${name}` : `Local::${name}`, kind,
    location: { file: library ? 'Library.kerml' : 'Assembly.sysml', library, line: 1, column: 1 },
  })
  const symbols = [
    type(1, 'Real', 'DataType', true),
    type(2, 'LocalInteger', 'DataType', false),
    type(3, 'Magnet', 'PartDefinition', true),
  ]
  const index = { symbols, scopes: [{ from: 0, to: content.length, symbols: [1, 2, 3] }] }
  const types = modelTypes(file.model, { ...owner, kind: 'attribute' }, content, index, undefined, true)
  assert.deepEqual(types, [{ name: 'Real', reference: 'Standard::Real', file: 'Library.kerml' }])
  requested[0].apply(types[0].reference)
  assert.deepEqual(created, [{ request: { parent: owner.id, kind: 'attribute', isDef: false, type: 'Standard::Real' }, position: point }])
})

test('create and satisfy works in both directions from an owned usage', () => {
  const created = []
  const requirement = element('Assembly::expected', 'expected', 'requirement', owner.id)
  const creation = diagramCreation({ owner, file: { ...file, model: { ...file.model,
    elements: [...file.model.elements, requirement] } }, create: request => created.push(request) })
  creation.menu({ element: part, point }).find(item => item.label === 'Create requirement satisfied by this part').run()
  creation.menu({ element: requirement, point }).find(item => item.label === 'Create satisfying part').run()
  assert.deepEqual(created, [
    { parent: owner.id, kind: 'requirement', isDef: false, linkTo: part.id },
    { parent: owner.id, kind: 'part', isDef: false, linkTo: requirement.id },
  ])
  assert.ok(!creation.menu({ element: definition, point }).some(item => item.label.includes('satisfied by')))
})

test('create and link offers only supported local relationship roles in both menus', () => {
  const action = element('Assembly::balance', 'balance', 'action', owner.id)
  const requirement = element('Assembly::expected', 'expected', 'requirement', owner.id)
  const verification = element('Assembly::inspect', 'inspect', 'verification', owner.id)
  const objective = element('Assembly::inspect::objective', 'objective', 'objective', verification.id)
  const incompleteCase = element('Assembly::plan', 'plan', 'verification', owner.id)
  const elements = [...file.model.elements, action, requirement, verification, objective, incompleteCase]
  const created = []
  const creation = diagramCreation({ owner, file: { ...file, model: { ...file.model, elements } },
    create: request => created.push(request) })
  for (const [local, label, kind, linkKind] of [
    [action, 'Create part allocated from this action', 'part', 'allocation'],
    [requirement, 'Create derived requirement', 'requirement', 'derivation'],
    [verification, 'Create requirement verified by this case', 'requirement', 'verify'],
  ]) {
    creation.commands(local).find(item => item.label === label).run()
    creation.menu({ element: local, point }).find(item => item.label === label).run()
    const expected = { parent: owner.id, kind, isDef: false, linkTo: local.id, linkKind }
    assert.deepEqual(created.splice(0), [expected, expected])
  }
  assert.ok(!creation.commands(incompleteCase).some(item => item.label.includes('verified by')))
})

test('native annotations use the selected owner and well-scoped marker definitions', () => {
  const created = []
  const text = content.replace(/}\s*$/, 'metadata def Marker; }')
  const marker = { ...element('Assembly::Marker', 'Marker', 'metadata', owner.id), isDef: true,
    spans: { name: { start: text.indexOf('Marker'), end: text.indexOf('Marker') + 'Marker'.length } } }
  const localFile = { ...file, content: text, model: { ...file.model, elements: [...file.model.elements, marker] } }
  const creation = diagramCreation({ owner, file: localFile, create: (request, placement) => created.push({ request, placement }) })
  creation.menu({ point }).find(item => item.label === 'Add SysML comment').run()
  creation.menu({ element: part, point }).find(item => item.label === 'Add SysML comment about this element').run()
  creation.menu({ element: part, point }).find(item => item.label === 'Apply metadata: Marker').run()
  creation.menu({ element: marker, point }).find(item => item.label === 'Add metadata from this definition').run()
  assert.deepEqual(created, [
    { request: { parent: owner.id, kind: 'comment', isDef: false }, placement: point },
    { request: { parent: owner.id, kind: 'comment', isDef: false, about: part.id }, placement: undefined },
    { request: { parent: owner.id, kind: 'metadata', isDef: false, type: 'Assembly::Marker', about: part.id }, placement: undefined },
    { request: { parent: owner.id, kind: 'metadata', isDef: false, type: 'Assembly::Marker' }, placement: undefined },
  ])
  assert.equal(creation.menu({ element: external, point }).length, 0)
})

test('diagram library commands open verified definitions compatible with the selection', () => {
  const implementation = { qualifiedName: 'SkyViewAaC::Core::Implementation', kind: 'metadata',
    appliesTo: ['PartDefinition', 'PartUsage'], support: 'Generate supported stubs', line: 29, column: 9 }
  const binding = { qualifiedName: 'SkyViewAaC::Core::InterfaceBinding', kind: 'metadata',
    appliesTo: ['PortUsage'], support: 'Generate supported interfaces', line: 38, column: 9 }
  const opened = []
  const created = []
  const realizationLibrary = { status: 'available', path: 'models/libraries/SkyViewAaC.sysml', definitions: [implementation, binding] }
  const actions = { realizationLibrary, openRealizationDefinition: definition => opened.push(definition), showInCode: () => {} }
  const create = request => created.push(request)
  const creation = diagramCreation({ owner, file, actions, create })
  const libraryMenu = items => items.filter(item => item.group === 'SkyViewAaC library')

  for (const selection of [part, definition]) {
    const [command] = libraryMenu(creation.commands(selection))
    assert.equal(command.label, 'Open Core::Implementation definition')
    assert.equal(command.description, implementation.support)
    command.run()
  }
  libraryMenu(creation.menu({ element: port, point, readOnly: true }))[0].run()
  assert.deepEqual(opened, [implementation, implementation, binding])
  assert.deepEqual(created, [])
  assert.deepEqual(libraryMenu(creation.commands(projected)), [])
  assert.deepEqual(libraryMenu(creation.commands(item)), [])

  const mismatch = diagramCreation({ owner, file, create,
    actions: { ...actions, realizationLibrary: { ...realizationLibrary, status: 'source-mismatch' } } })
  assert.deepEqual(libraryMenu(mismatch.commands(part)), [])
})

test('eligible behavior and cases keep direct attribute creation', () => {
  const kinds = ['action', 'state', 'requirement', 'use case', 'analysis', 'verification', 'calc']
  const contexts = kinds.map((kind, index) => element(`Assembly::owner${index}`, `owner${index}`, kind, owner.id))
  const configured = { ...file, model: { ...file.model, elements: [...file.model.elements, ...contexts] } }
  const created = []
  for (const context of contexts) {
    const creation = diagramCreation({ owner: context, file: configured,
      create: (request, position) => created.push({ request, position }) })
    const canvas = creation.menu({ point }).filter(item => item.group === 'Structure')
    assert.deepEqual(canvas.map(item => item.label), ['Add attribute', 'Add attribute definition'])
    canvas[0].run()
    canvas[1].run()
  }
  assert.deepEqual(created, contexts.flatMap(context => [false, true].map(isDef => ({
    request: { parent: context.id, kind: 'attribute', isDef }, position: point,
  }))))
})

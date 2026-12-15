import assert from 'node:assert/strict'
import test from 'node:test'
import { compareDiagramChanges, diagramChangeMarks } from '../src/diagramChanges.ts'

const document = (content, definitions, name = 'Probe.sysml') => ({
  name, content, model: { elements: definitions.map(([id, kind, { nameOffset = 0, declaration, ...props } = {}]) => {
    const simpleName = id.split('::').at(-1)
    const spelling = content.includes(`'${simpleName}'`) ? `'${simpleName}'` : simpleName
    const declarationOffset = declaration === undefined ? 0 : content.indexOf(declaration, nameOffset)
    assert.ok(declarationOffset >= 0)
    const offset = content.indexOf(spelling, declaration === undefined ? nameOffset : declarationOffset)
    const nameStart = offset < 0 ? 0 : Buffer.byteLength(content.slice(0, offset))
    const nameEnd = offset < 0 ? 0 : nameStart + Buffer.byteLength(spelling)
    const start = Buffer.byteLength(content.slice(0, declarationOffset))
    const end = declaration === undefined ? Buffer.byteLength(content) : start + Buffer.byteLength(declaration)
    return { id, qname: id, kind, name: simpleName, parentId: 'Probe', spans: {
      name: { start: nameStart, end: nameEnd }, decl: { start, end },
    }, ...props }
  }) },
})

test('diagram review distinguishes additions, removals and changed semantic fields without treating layout or positions as changes', () => {
  const old = document('package Probe { part a; part b { port oldPort; } connection wire connect a to b; }', [
    ['Probe::a', 'part', { line: 2 }], ['Probe::b', 'part'], ['Probe::b::oldPort', 'port', { parentId: 'Probe::b' }],
    ['Probe::wire', 'connection', { sourceId: 'Probe::a', targetId: 'Probe::b' }],
  ])
  const current = document('// a comment\npackage Probe { part a; part b; part c; connection wire connect a to c; }', [
    ['Probe::a', 'part', { line: 3 }], ['Probe::b', 'part', { docResolved: 'inherited display value' }], ['Probe::c', 'part'],
    ['Probe::wire', 'connection', { sourceId: 'Probe::a', targetId: 'Probe::c' }],
  ])
  assert.deepEqual(compareDiagramChanges(old, current).map(({ id, kind }) => [id, kind]), [
    ['Probe::c', 'added'], ['Probe::wire', 'modified'], ['Probe::b::oldPort', 'deleted'],
  ])
  assert.deepEqual(compareDiagramChanges(old, { ...old, layout: { newPosition: 42 } }), [])
  assert.deepEqual(compareDiagramChanges(old, { ...current, name: 'Another.sysml' }), [])
  assert.deepEqual(compareDiagramChanges(old, structuredClone(old)), [], 'restoring source clears review marks')
})

test('added parts, definitions, ports and relationships are marked and deleted ones stay off the canvas', () => {
  const peer = ['Probe::peer', 'part']
  const before = document('package Probe { part peer; part retired; dependency oldRoute from retired to peer; }', [
    peer, ['Probe::retired', 'part'], ['Probe::oldRoute', 'dependency', { sourceId: 'Probe::retired', targetId: 'Probe::peer' }],
  ])
  const after = document('package Probe { part peer; part def Replacement; part incoming : Replacement { port inlet; } dependency newRoute from incoming to peer; }', [
    peer, ['Probe::Replacement', 'part', { isDef: true }], ['Probe::incoming', 'part', { typeId: 'Probe::Replacement' }],
    ['Probe::incoming::inlet', 'port', { parentId: 'Probe::incoming' }],
    ['Probe::newRoute', 'dependency', { sourceId: 'Probe::incoming', targetId: 'Probe::peer' }],
  ])
  const changes = compareDiagramChanges(before, after)
  assert.deepEqual(changes.map(({ id, kind }) => [id, kind]), [
    ['Probe::Replacement', 'added'], ['Probe::incoming', 'added'], ['Probe::incoming::inlet', 'added'], ['Probe::newRoute', 'added'],
    ['Probe::retired', 'deleted'], ['Probe::oldRoute', 'deleted'],
  ])
  assert.deepEqual([...diagramChangeMarks(changes, []).keys()], [
    'Probe::Replacement', 'Probe::incoming', 'Probe::incoming::inlet', 'Probe::newRoute',
  ])
})

test('an isolated rename is matched through Unicode and CRLF spans, preserving descendant identities', () => {
  const old = document("package Probe {\r\n  // æ 🌱\r\n  part 'oldName' { port conduit; }\r\n}", [
    ['Probe::oldName', 'part'], ['Probe::oldName::conduit', 'port', { parentId: 'Probe::oldName' }],
  ])
  const next = document("package Probe {\r\n  // æ 🌱\r\n  part 'newName' { port conduit; }\r\n}", [
    ['Probe::newName', 'part'], ['Probe::newName::conduit', 'port', { parentId: 'Probe::newName' }],
  ])
  const changes = compareDiagramChanges(old, next)
  assert.deepEqual(changes, [{ id: 'Probe::newName', previousId: 'Probe::oldName', label: 'Probe::newName', kind: 'modified' }])
  assert.deepEqual([...diagramChangeMarks([], changes)], [['Probe::newName', { kind: 'modified', draft: true }]])
})

test('a rename updates relationship references without marking the relationship or owned port as edited', () => {
  const fixture = (sourceName, name) => {
    const content = `package Probe {\r\n  // æ 🌱\r\n  connection linkToPeer connect ${sourceName}.conduit to rightNode;\r\n  part ${sourceName} { port conduit; } part rightNode;\r\n}`
    const partId = `Probe::${name}`
    return document(content, [
      [partId, 'part', { nameOffset: content.indexOf(`part ${sourceName}`) }],
      [`${partId}::conduit`, 'port', { parentId: partId }],
      ['Probe::rightNode', 'part', { nameOffset: content.indexOf('part rightNode') }],
      ['Probe::linkToPeer', 'connection', { source: `${name}.conduit`, target: 'rightNode',
        sourceId: `${partId}::conduit`, sourceNodeId: partId, targetId: 'Probe::rightNode' }],
    ])
  }
  const before = fixture("'left node'", 'left node')
  const after = fixture('renamedNode', 'renamedNode')
  const changes = compareDiagramChanges(before, after)
  assert.deepEqual(changes, [{ id: 'Probe::renamedNode', previousId: 'Probe::left node', label: 'Probe::renamedNode', kind: 'modified' }])
  assert.deepEqual([...diagramChangeMarks([], changes)], [['Probe::renamedNode', { kind: 'modified', draft: true }]])
  assert.deepEqual([...diagramChangeMarks(changes, [])], [['Probe::renamedNode', { kind: 'modified' }]])
})

test('renaming a definition preserves the resolved type of its usages', () => {
  const fixture = name => document(`package Probe { port def ${name}; part node { port socket : ~${name}; } }`, [
    [`Probe::${name}`, 'port', { isDef: true }],
    ['Probe::node', 'part'],
    ['Probe::node::socket', 'port', { type: `~${name}`, typeId: `Probe::${name}`, parentId: 'Probe::node' }],
  ])
  assert.deepEqual(compareDiagramChanges(fixture('OldType'), fixture('NewType')), [
    { id: 'Probe::NewType', previousId: 'Probe::OldType', label: 'Probe::NewType', kind: 'modified' },
  ])
})

function ownershipFixture({ nested = false, qualified = false, shadow = false, duplicate = false, target = 'peer' } = {}) {
  const owner = 'Probe::carrier'
  const ownerId = nested ? owner : 'Probe'
  const partId = `${ownerId}::sensor`
  const type = qualified ? 'Probe::Device' : 'Device'
  const portType = qualified ? 'Probe::Link' : 'Link'
  const declaration = `part sensor : ${type} { port conduit : ${portType}; }`
  const source = nested ? 'carrier::sensor' : 'sensor'
  const carrierContents = shadow ? 'part def Device; port def Link; ' : ''
  const content = `package Probe {\r\n  // æ 🌱\r\n  part def Device; port def Link;\r\n  dependency route from ${source} to ${target};\r\n` +
    (nested ? `  part carrier { ${carrierContents}${declaration} }\r\n` : `  part carrier { ${carrierContents}}\r\n  ${declaration}\r\n`) +
    (duplicate ? `  part reserve { ${declaration} }\r\n` : '') + '  part peer;\r\n}\r\n'
  const file = document(content, [
    ['Probe::Device', 'part', { isDef: true }],
    ['Probe::Link', 'port', { isDef: true }],
    [owner, 'part'],
    ...(shadow ? [
      [`${owner}::Device`, 'part', { isDef: true, parentId: owner }],
      [`${owner}::Link`, 'port', { isDef: true, parentId: owner }],
    ] : []),
    [partId, 'part', { parentId: ownerId, declaration, type, typeId: 'Probe::Device' }],
    [`${partId}::conduit`, 'port', { parentId: partId, type: portType, typeId: 'Probe::Link' }],
    ['Probe::peer', 'part'],
    ['Probe::route', 'dependency', { source, sourceId: partId, sourceNodeId: partId, target, targetId: `Probe::${target}` }],
    ...(duplicate ? [
      ['Probe::reserve', 'part'],
      ['Probe::reserve::sensor', 'part', { parentId: 'Probe::reserve', declaration, nameOffset: content.indexOf('part reserve') }],
    ] : []),
  ])
  return { file, partId }
}

test('moving an unchanged declaration identifies its owner change without marking descendants or rebound references', () => {
  const before = ownershipFixture()
  const after = ownershipFixture({ nested: true })
  const changes = compareDiagramChanges(before.file, after.file)
  assert.deepEqual(changes, [{ id: after.partId, previousId: before.partId, label: after.partId, kind: 'modified' }])
  assert.deepEqual([...diagramChangeMarks([], changes)], [[after.partId, { kind: 'modified', draft: true }]])
  assert.deepEqual(compareDiagramChanges(after.file, before.file), [
    { id: before.partId, previousId: after.partId, label: before.partId, kind: 'modified' },
  ])
  assert.deepEqual(compareDiagramChanges(before.file, structuredClone(before.file)), [])
  const retargeted = ownershipFixture({ nested: true, target: 'carrier' })
  assert.deepEqual(compareDiagramChanges(before.file, retargeted.file).map(({ id, kind }) => [id, kind]), [
    [after.partId, 'modified'], ['Probe::route', 'modified'],
  ])
})

test('a guarded owner edit retains the moved part identity when its type spelling must be qualified', () => {
  const before = ownershipFixture({ shadow: true })
  const after = ownershipFixture({ nested: true, qualified: true, shadow: true })
  const edited = { ...after.file, projectEditToken: 'receipt', movedElementId: after.partId }
  assert.deepEqual(compareDiagramChanges(before.file, edited), [
    { id: after.partId, previousId: before.partId, label: after.partId, kind: 'modified' },
  ])
  assert.deepEqual(compareDiagramChanges(before.file, { ...before.file, projectEditToken: 'receipt', movedElementId: before.partId }), [])
  const manual = compareDiagramChanges(before.file, after.file)
  assert.equal(manual.find(change => change.id === after.partId)?.kind, 'added', 'unconfirmed textual replacements are kept separate')
  assert.equal(manual.find(change => change.id === before.partId)?.kind, 'deleted')
})

test('identically named parts under other owners make a projected ownership match ambiguous', () => {
  const before = ownershipFixture({ duplicate: true })
  const after = ownershipFixture({ nested: true, duplicate: true })
  const edited = { ...after.file, projectEditToken: 'receipt', movedElementId: after.partId }
  const changes = compareDiagramChanges(before.file, edited)
  assert.equal(changes.find(change => change.id === after.partId)?.kind, 'added')
  assert.equal(changes.find(change => change.id === before.partId)?.kind, 'deleted')
  assert.ok(!changes.some(change => change.id === 'Probe::reserve::sensor'))
})

test('retargeting a path with the same projected definitions still marks the relationship', () => {
  const fixture = path => document(`connection linkToPeer connect assembly.${path}.outlet to rightNode;`, [
    ['Probe::linkToPeer', 'connection', { source: `assembly.${path}.outlet`, target: 'rightNode',
      sourceId: 'Probe::Device::outlet', sourceNodeId: 'Probe::assembly', targetId: 'Probe::rightNode' }],
  ])
  assert.deepEqual(compareDiagramChanges(fixture('first'), fixture('other')).map(({ id, kind }) => [id, kind]), [
    ['Probe::linkToPeer', 'modified'],
  ])
})

test('marks follow draft additions and renamed identities as the canvas updates', () => {
  const baseline = [{ id: 'previous', kind: 'added' }, { id: 'gone', kind: 'deleted' }]
  const draft = [{ id: 'draft-only', kind: 'added' }, { id: 'draft-deleted', kind: 'deleted' },
    { id: 'renamed', previousId: 'older', kind: 'modified' }]
  assert.deepEqual([...diagramChangeMarks(baseline, draft)], [
    ['previous', { kind: 'added' }], ['draft-only', { kind: 'added', draft: true }],
    ['renamed', { kind: 'modified', draft: true }],
  ])
})

test('moving an unnamed connection down a line does not change model meaning', () => {
  const unnamed = { sourceId: 'Probe::a', targetId: 'Probe::b', spans: { name: { start: 0, end: 0 }, decl: { start: 0, end: 3 } } }
  const source = 'package Probe {\n  part a; part b;\n  connection connect a to b;\n}'
  const before = document(source, [['Probe::connection_3_3', 'connection', unnamed]])
  const after = document('// comment\n' + source, [['Probe::connection_4_3', 'connection', unnamed]])
  assert.deepEqual(compareDiagramChanges(before, after), [])
})

test('review compares typed flow revisions and native annotation bodies and targets', () => {
  const before = document('flow packets of Packet from a.output to b.input; comment note about a /* review */', [
    ['Probe::packets', 'flow', { typeId: 'Probe::Packet', sourceId: 'Probe::a::output', targetId: 'Probe::b::input' }],
    ['Probe::note', 'comment', { annotation: { text: 'review', targets: [{ reference: 'a', id: 'Probe::a' }] } }],
  ])
  const after = document('flow packets of Packet from a.output to c.input; comment note about b /* checked */', [
    ['Probe::packets', 'flow', { typeId: 'Probe::Packet', sourceId: 'Probe::a::output', targetId: 'Probe::c::input' }],
    ['Probe::note', 'comment', { annotation: { text: 'checked', targets: [{ reference: 'b', id: 'Probe::b' }] } }],
  ])
  assert.deepEqual(compareDiagramChanges(before, after).map(change => [change.id, change.kind]), [
    ['Probe::packets', 'modified'], ['Probe::note', 'modified'],
  ])
})

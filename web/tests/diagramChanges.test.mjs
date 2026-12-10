import assert from 'node:assert/strict'
import test from 'node:test'
import { compareDiagramChanges, diagramChangeMarks } from '../src/diagramChanges.ts'

const document = (content, definitions, name = 'Probe.sysml') => ({
  name, content, model: { elements: definitions.map(([id, kind, { nameOffset = 0, ...props } = {}]) => {
    const simpleName = id.split('::').at(-1)
    const spelling = content.includes(`'${simpleName}'`) ? `'${simpleName}'` : simpleName
    const offset = content.indexOf(spelling, nameOffset)
    const nameStart = offset < 0 ? 0 : Buffer.byteLength(content.slice(0, offset))
    const nameEnd = offset < 0 ? 0 : nameStart + Buffer.byteLength(spelling)
    const end = Buffer.byteLength(content)
    return { id, qname: id, kind, name: simpleName, parentId: 'Probe', spans: {
      name: { start: nameStart, end: nameEnd }, decl: { start: 0, end },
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
  assert.deepEqual([...diagramChangeMarks([], changes)], [['Probe::oldName', { kind: 'modified', draft: true }]])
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
  assert.deepEqual([...diagramChangeMarks([], changes)], [['Probe::left node', { kind: 'modified', draft: true }]])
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

test('retargeting a path with the same projected definitions still marks the relationship', () => {
  const fixture = path => document(`connection linkToPeer connect assembly.${path}.outlet to rightNode;`, [
    ['Probe::linkToPeer', 'connection', { source: `assembly.${path}.outlet`, target: 'rightNode',
      sourceId: 'Probe::Device::outlet', sourceNodeId: 'Probe::assembly', targetId: 'Probe::rightNode' }],
  ])
  assert.deepEqual(compareDiagramChanges(fixture('first'), fixture('other')).map(({ id, kind }) => [id, kind]), [
    ['Probe::linkToPeer', 'modified'],
  ])
})

test('draft-only additions and removals stay in the review list instead of the saved canvas', () => {
  const baseline = [{ id: 'previous', kind: 'added' }, { id: 'gone', kind: 'deleted' }]
  const draft = [{ id: 'draft-only', kind: 'added' }, { id: 'draft-deleted', kind: 'deleted' }, { id: 'older', kind: 'modified' }]
  assert.deepEqual([...diagramChangeMarks(baseline, draft)], [
    ['previous', { kind: 'added' }], ['older', { kind: 'modified', draft: true }],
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

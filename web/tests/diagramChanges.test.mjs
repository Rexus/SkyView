import assert from 'node:assert/strict'
import test from 'node:test'
import { compareDiagramChanges, diagramChangeMarks } from '../src/diagramChanges.ts'

const document = (content, definitions, name = 'Probe.sysml') => ({
  name, content, model: { elements: definitions.map(([id, kind, props = {}]) => {
    const simpleName = id.split('::').at(-1)
    const nameStart = Buffer.byteLength(content.slice(0, content.indexOf(simpleName)))
    const end = Buffer.byteLength(content)
    return { id, qname: id, kind, name: simpleName, parentId: 'Probe', spans: {
      name: { start: nameStart, end: nameStart + Buffer.byteLength(simpleName) }, decl: { start: 0, end },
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

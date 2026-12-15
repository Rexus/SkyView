import assert from 'node:assert/strict'
import test from 'node:test'
import { draftDiagramIdentities, sameDraftAttachments } from '../src/diagramDraftIdentity.ts'

function fixture(left, right = 'rightNode') {
 const name = 'Probe.sysml'
 const content = `package Probe {
   connection wire connect ${left}.outlet to ${right};
   part ${left} { port outlet; part inner; }
   part ${right};
 }`
 const elements = [
  ['Probe', 'package', 'root', 'package'],
  [`Probe::${left}`, 'part', 'Probe', 'part'],
  [`Probe::${left}::outlet`, 'port', `Probe::${left}`, 'port'],
  [`Probe::${left}::inner`, 'part', `Probe::${left}`, 'part'],
  [`Probe::${right}`, 'part', 'Probe', 'part'],
  ['Probe::wire', 'connection', 'Probe', 'connection', { source: `${left}.outlet`, target: right,
   sourceId: `Probe::${left}::outlet`, sourceNodeId: `Probe::${left}`, targetId: `Probe::${right}` }],
 ].map(([id, kind, parentId, keyword, fields]) => {
  const identifier = id.split('::').at(-1)
  const declaration = content.indexOf(`${keyword} ${identifier}`)
  const start = declaration + keyword.length + 1
  return { id, qname: id, name: identifier, kind, parentId, file: name,
   spans: { decl: { start: declaration, end: start + identifier.length }, name: { start, end: start + identifier.length } }, ...fields }
 })
 return { name, content, model: { elements } }
}

test('a unique draft rename carries the scope and native descendants without aliasing stable IDs', () => {
 const saved = fixture('leftNode'), draft = fixture('renamedNode')
 const { savedToDraft, draftToSaved } = draftDiagramIdentities(saved, draft)
 assert.deepEqual([...savedToDraft], [
  ['Probe::leftNode', 'Probe::renamedNode'],
  ['Probe::leftNode::outlet', 'Probe::renamedNode::outlet'],
  ['Probe::leftNode::inner', 'Probe::renamedNode::inner'],
 ])
 assert.equal(draftToSaved.get('Probe::renamedNode'), 'Probe::leftNode')
 assert.equal(savedToDraft.has('Probe::wire'), false)
 assert.equal(draftDiagramIdentities(saved, fixture('renamedNode', 'alsoChanged')).savedToDraft.size, 0)
})

test('a stable connector retains geometry through a recognized endpoint rename only when its attachments agree', () => {
 const aliases = draftDiagramIdentities(fixture('leftNode'), fixture('renamedNode')).savedToDraft
 const saved = { source: 'Probe::leftNode', target: 'Probe::rightNode',
  sourceHandle: 'Probe::leftNode::outlet-out', targetHandle: 'Probe::rightNode-generic-in' }
 const draft = { ...saved, source: 'Probe::renamedNode', sourceHandle: 'Probe::renamedNode::outlet-out' }
 assert.equal(sameDraftAttachments(saved, draft, aliases), true)
 assert.equal(sameDraftAttachments(saved, { ...draft, sourceHandle: 'Probe::renamedNode::differentPort-out' }, aliases), false)
 assert.equal(sameDraftAttachments(saved, { ...draft, target: 'Probe::otherNode' }, aliases), false)
 const genericSaved = { ...saved, sourceHandle: 'Probe::leftNode-generic-out',
  data: { connection: { kind: 'connection', sourceId: 'Probe::leftNode::outlet', targetId: 'Probe::rightNode' } } }
 const genericDraft = { ...draft, sourceHandle: 'Probe::renamedNode-generic-out',
  data: { connection: { kind: 'connection', sourceId: 'Probe::renamedNode::outlet', targetId: 'Probe::rightNode' } } }
 assert.equal(sameDraftAttachments(genericSaved, genericDraft, aliases), true)
 genericDraft.data.connection.sourceId = 'Probe::renamedNode::differentPort'
 assert.equal(sameDraftAttachments(genericSaved, genericDraft, aliases), false)
})

import assert from 'node:assert/strict'
import test from 'node:test'
import { includeViewRelationship, omitViewRelationship, removeViewElement } from '../src/viewContent.ts'

const relation = {
 id: 'allocate', qname: 'System::allocate', name: 'allocate', kind: 'allocation',
 sourceId: 'source', targetId: 'target', sourceOccurrenceId: 'usage::member',
}
const original = {
 id: 'main', presentation: true, width: 800, height: 280, nodes: [
  { element: 'usage::member', x: 30, y: 80, width: 180, height: 100 },
  { element: 'target', x: 550, y: 80, width: 180, height: 100 },
 ], edges: [{
  element: 'allocate', from: 'usage::member', to: 'target',
  points: [[210, 135], [550, 135]], label: [410, 100], routeMoved: true, labelMoved: true,
 }],
}
const member = { id: 'usage::member', declarationId: 'source', qname: 'System::usage::member', kind: 'part' }
const target = { id: 'target', qname: 'System::target', kind: 'part' }
const model = { elements: [relation], external: [target], occurrences: { [member.id]: member } }
const scene = { nodes: original.nodes.map(node => ({ key: node.element, elementId: node.element })), edges: [], omitted: { allocate: 'allocate' } }

test('omission preserves a manual allocation route and moved label for re-inclusion', () => {
 const omitted = omitViewRelationship(original, 'allocate')
 assert.deepEqual(omitted.omittedEdges, original.edges)
 assert.deepEqual(omitted.edges, [])
 const reunited = includeViewRelationship(omitted, scene, model, relation)
 assert.deepEqual(reunited.edges, original.edges)
 assert.deepEqual(reunited.nodes, original.nodes)
 assert.equal(reunited.omittedEdges, undefined)
 assert.deepEqual(omitted.edges, [], 're-inclusion is a separate transaction')
})

test('removing a node omits its connector and preserves edit restrictions', () => {
 const removed = removeViewElement(original, 'usage::member')
 assert.deepEqual(removed.edges, [])
 assert.deepEqual(removed.omittedEdges, original.edges)
 assert.equal(removed.nodes.length, 1)
 const locked = structuredClone(original)
 locked.boundaries = [{ id: 'group', layout: { locked: true } }]
 for (const node of locked.nodes) node.parent = 'group'
 assert.throws(() => removeViewElement(locked, 'usage::member'), /Unlock/)
 assert.throws(() => omitViewRelationship(locked, 'allocate'), /Unlock/)
 const nested = structuredClone(original)
 nested.nodes[1].parent = 'usage::member'
 assert.throws(() => removeViewElement(nested, 'usage::member'), /contained boxes/)
})

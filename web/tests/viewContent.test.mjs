import assert from 'node:assert/strict'
import test from 'node:test'
import { includeViewRelationship, omitViewRelationship, removeViewElement } from '../src/viewContent.ts'
import { relationshipEnds } from '../src/viewSelection.ts'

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

test('a nested dependency uses its visible contextual member and preserves a saved overview on reinclusion', () => {
 const dependency = { id: 'copy', qname: 'System::copy', name: 'copy', kind: 'dependency',
  sourceId: 'disk-definition', sourceNodeId: 'host-a', sourceDiagramIds: ['host-a/disk', 'host-a'], targetId: 'target' }
 const view = { ...original, nodes: [
  { element: 'host-a', x: 30, y: 30, width: 310, height: 190 },
  { ...original.nodes[0], element: 'host-a/disk', parent: 'host-a' }, original.nodes[1],
 ], edges: [] }
 const choices = { elements: [dependency], external: [target] }
 const nodes = view.nodes.map(node => ({ key: node.element, elementId: node.element, label: node.element }))
 const preview = { ...scene, nodes, omitted: {} }
 assert.deepEqual(relationshipEnds(dependency, new Set(['host-b/disk', 'target'])), ['host-a', 'target'])
 const detailed = includeViewRelationship(view, preview, choices, dependency)
 assert.equal(detailed.edges[0].from, 'host-a/disk')
 assert.equal(detailed.edges[0].to, 'target')
 const savedOverview = { ...view, edges: [{ element: dependency.qname, from: 'host-a', to: 'target',
  points: [[340, 130], [550, 130]], label: [450, 110], routeMoved: true }] }
 const omitted = omitViewRelationship(savedOverview, dependency.qname)
 const restored = includeViewRelationship(omitted, { ...preview, omitted: { copy: dependency.qname } }, choices, dependency)
 assert.deepEqual(restored.edges, savedOverview.edges)
})

test('an omitted inherited connector reuses its saved occurrence selector and route after reopening', () => {
 const relationship = { id: 'occurrence:host#link', declarationId: 'Base::link', kind: 'connection',
  qname: 'System::host::link', sourceNodeId: 'host::left', targetNodeId: 'host::right' }
 const nodes = [{ ...original.nodes[0], element: 'host::left' }, { ...original.nodes[1], element: 'host::right' }]
 const inherited = { ...original, nodes, edges: [{ ...original.edges[0],
  element: 'occurrence:HOST#link', from: 'host::left', to: 'host::right' }] }
 const omitted = omitViewRelationship(inherited, inherited.edges[0].element)
 const reopened = { ...scene, nodes: nodes.map(node => ({ key: node.element, elementId: node.element })),
  omitted: { [relationship.id]: inherited.edges[0].element }, omittedContextual: { [relationship.id]: relationship } }
 assert.deepEqual(includeViewRelationship(omitted, reopened, model, relationship).edges, inherited.edges)
})

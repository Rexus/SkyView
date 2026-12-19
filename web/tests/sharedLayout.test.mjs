import test from 'node:test'
import assert from 'node:assert/strict'
import { autoLayout, moveBox, resetPartLayout, resizeBox, resizeLimits } from '../src/sharedLayout.ts'
import { fitCanvas, resizeCanvas } from '../src/savedCanvasGeometry.ts'
import { layoutFlow } from '../src/flowLayout.ts'
import { connectorLaneGap, hasCrowding, routeCrowding, routeOrthogonal, segments } from '../src/sharedRouting.ts'
import { portHandle, routeModelEdges } from '../src/modelDiagramRouting.ts'
import { labelBounds, placeRouteLabels, routeHandlePosition, routeMidpoint } from '../src/relationshipLabels.ts'
import { bestConnector, slideSegment, clearConnector, connectorObstacles, reattachConnector, shiftConnectorSegment, snapConnectorAttachment, snapConnectorSegment } from '../src/connectorRoutes.ts'
import { readConnectorGeometry } from '../src/diagramConnectorGeometry.ts'
import { snapPlacement } from '../src/layoutGuides.ts'
import { canEditSavedConnector, editSavedConnector, moveSavedLabel, resetSavedConnectorRoute, routeEdges } from '../src/savedDiagramRouting.ts'
import { emptyMoves, stepMoves } from '../src/layoutMoveHistory.ts'
import { boxesOf, boxKey, lockedParent } from '../src/sharedViews.ts'

test('diagram connector edits distinguish both endpoint rectangles from other obstacles', () => {
 const nodes = [
  { id: 'a', type: 'sysml', data: {}, bounds: { x: 0, y: 0, width: 80, height: 100 } },
  { id: 'b', type: 'sysml', data: {}, bounds: { x: 240, y: 20, width: 80, height: 100 } },
 ]
 const getNode = id => nodes.find(node => node.id === id)
 const flow = {
  getNode, getNodes: () => nodes, getEdges: () => [],
  getNodesBounds: ([node]) => ({ ...(typeof node === 'string' ? getNode(node) : node).bounds }),
 }
 const points = [[80, 45], [160, 45], [160, 80], [240, 80]]
 const geometry = readConnectorGeometry(flow, 'link', 'a', 'b')
 assert.equal(geometry.obstacles[0], geometry.source)
 assert.equal(geometry.obstacles[1], geometry.target)
 assert.deepEqual(shiftConnectorSegment(points, 1, 25, 0, geometry, false).points,
  [[80, 45], [185, 45], [185, 80], [240, 80]])

 const loop = readConnectorGeometry(flow, 'loop', 'a', 'a')
 assert.equal(loop.source, loop.target)
 assert.equal(loop.obstacles[0], loop.source)
 nodes.push({ id: 'overlapping', type: 'sysml', data: {}, bounds: { ...nodes[0].bounds } })
 const obstructed = readConnectorGeometry(flow, 'link', 'a', 'b')
 assert.equal(shiftConnectorSegment(points, 1, 25, 0, obstructed, false).points, points)
})

function fixture() {
 return { id: 'test', title: 'Test', subject: 'SYS', owner: '.', presentation: true, width: 1000, height: 600,
  layout: { pattern: 'horizontal' },
  boundaries: [
   { id: 'tier', label: 'Tier', x: 10, y: 10, width: 600, height: 450, layout: { pattern: 'vertical' } },
   { id: 'zone', label: 'Zone', parent: 'tier', x: 30, y: 60, width: 550, height: 280, layout: { pattern: 'horizontal' } },
  ], nodes: [
   { element: 'a', parent: 'zone', x: 60, y: 110, width: 140, height: 80 },
   { element: 'b', parent: 'zone', x: 300, y: 110, width: 140, height: 100 },
   { element: 'c', x: 750, y: 110, width: 160, height: 80 },
  ], edges: [
   { element: 'ab', from: 'a', to: 'b', points: [[200,150],[300,150]], label: [250,140] },
   { element: 'bc', from: 'b', to: 'c', points: [[440,150],[750,150]], label: [600,140] },
  ] }
}
function checkGeometry(view) {
 const boxes=boxesOf(view), byKey=new Map(boxes.map(b=>[boxKey(b),b]))
 for(const b of boxes){
  assert.ok(b.x>=0&&b.y>=0&&b.x+b.width<=view.width&&b.y+b.height<=view.height)
  if(b.parent){const p=byKey.get(b.parent);assert.ok(b.x>=p.x&&b.y>=p.y+24&&b.x+b.width<=p.x+p.width&&b.y+b.height<=p.y+p.height)}
  for(const c of boxes)if(b!==c&&(b.parent??'')===(c.parent??''))assert.ok(b.x+b.width<=c.x||c.x+c.width<=b.x||b.y+b.height<=c.y||c.y+c.height<=b.y,'siblings overlap')
 }
 for(const e of view.edges)for(let i=1;i<e.points.length;i++)assert.ok(e.points[i][0]===e.points[i-1][0]||e.points[i][1]===e.points[i-1][1],'route is not orthogonal')
}
test('resizing keeps the opposite corner, other geometry and clear manual approaches', () => {
 const view = fixture()
 view.edges[0].routeMoved = true
 const resized = resizeBox(view, 'a', { width: 180, height: 95 }, { minWidth: 112, minHeight: 75 })
 assert.deepEqual(resized.nodes[0], { ...view.nodes[0], width: 180, height: 95 })
 assert.deepEqual(resized.nodes.slice(1), view.nodes.slice(1))
 assert.deepEqual(resized.boundaries, view.boundaries)
 assert.deepEqual(resized.edges[0].points, [[240, 150], [300, 150]])
 assert.equal(resized.edges[0].routeMoved, true)
 assert.deepEqual(resized.edges[1], view.edges[1])
 assert.equal(view.nodes[0].width, 140)
 checkGeometry(resized)
})

test('resize limits protect compact cards, nested children and layout locks', () => {
 const view = fixture()
 assert.equal(resizeLimits(view, 'a', { minHeight: 120 }).minHeight, 80)
 assert.equal(resizeLimits(view, 'zone').minWidth, 434)
 assert.throws(() => resizeBox(view, 'zone', { width: 350, height: 280 }), /needs at least/)
 assert.throws(() => resizeBox(view, 'a', { width: 250, height: 80 }), /already a box/)
 view.boundaries[1].layout.locked = true
 assert.equal(resizeLimits(view, 'a'), undefined)
 assert.throws(() => resizeBox(view, 'zone', { width: 525, height: 280 }), /Unlock/)
})

test('a new height must fit the port rows even on a compact imported card', () => {
 const view = fixture()
 const content = { minHeight: 140, portMinHeight: 125 }
 assert.equal(resizeLimits(view, 'a', content).minHeight, 125)
 assert.throws(() => resizeBox(view, 'a', { width: 140, height: 124 }, content), /needs at least.*125/)
 assert.equal(resizeBox(view, 'a', { width: 150, height: 80 }, content).nodes[0].width, 150)
 const expanded = resizeBox(view, 'a', { width: 140, height: 125 }, content)
 assert.equal(expanded.nodes[0].height, 125)
 assert.throws(() => resizeBox(expanded, 'a', { width: 140, height: 124 }, content), /needs at least.*125/)
})

function nestedParts() {
 return { id: 'parts', title: 'Parts', subject: 'SYSTEM', owner: '.', presentation: true, width: 1240, height: 620,
  nodes: [
   { element: 'rig', x: 30, y: 30, width: 620, height: 490, layout: { pattern: 'horizontal' } },
   { element: 'housing', parent: 'rig', x: 60, y: 110, width: 400, height: 280, layout: { pattern: 'horizontal' } },
   { element: 'drive', parent: 'housing', x: 90, y: 200, width: 160, height: 84 },
   { element: 'sensor', parent: 'housing', x: 310, y: 226, width: 100, height: 82, compartments: { ports: 'show' } },
   { element: 'source', x: 760, y: 100, width: 120, height: 94 },
   { element: 'sink', x: 1000, y: 100, width: 126, height: 92 },
  ], edges: [
   { element: 'internal', from: 'drive', to: 'sensor', points: [[250, 240], [310, 240]], label: [282, 225] },
   { element: 'outside', from: 'source', to: 'sink', points: [[880, 150], [1000, 150]], label: [928, 131], routeMoved: true },
  ] }
}

test('nested resizing retains existing clearances for descendants and an internal connector', () => {
 const view = nestedParts()
 const before = structuredClone(view)
 const minimum = resizeLimits(view, 'housing')
 assert.equal(minimum.minWidth, 374)
 assert.equal(minimum.minHeight, 222)
 assert.throws(() => resizeBox(view, 'housing', { width: 373, height: 250 }), /needs at least/)
 const resized = resizeBox(view, 'housing', { width: 380, height: 230 })
 assert.deepEqual(resized.nodes.slice(2), view.nodes.slice(2))
 assert.deepEqual(resized.edges, view.edges)
 assert.deepEqual(view, before)
 assert.deepEqual(resizeLimits(resized, 'housing'), minimum)
 const compact = { ...view, nodes: view.nodes.map(node => node.element === 'housing' ? { ...node, width: 353 } : node) }
 assert.equal(resizeLimits(compact, 'housing').minWidth, 353, 'existing compact space remains editable without allowing a tighter gap')
})

test('part reset uses native card dimensions and existing arrangement without changing external geometry', () => {
 const view = nestedParts(), before = structuredClone(view)
 const defaults = new Map([
  ['rig', { width: 224, height: 64 }], ['housing', { width: 224, height: 54 }],
  ['drive', { width: 224, height: 64 }], ['sensor', { width: 224, height: 84 }],
 ])
 const out = resetPartLayout(view, 'housing', defaults)
 const [rig, housing, drive, sensor] = out.nodes
 assert.deepEqual(view, before)
 assert.deepEqual(rig, view.nodes[0])
 assert.deepEqual([housing.x, housing.y], [view.nodes[1].x, view.nodes[1].y])
 assert.deepEqual([drive.width, drive.height, sensor.width, sensor.height], [224, 64, 224, 84])
 assert.deepEqual(sensor.compartments, view.nodes[3].compartments)
 assert.ok(drive.y >= housing.y + defaults.get('housing').height + 24)
 assert.ok(housing.x + housing.width >= sensor.x + sensor.width + 24)
 assert.ok(housing.y + housing.height >= sensor.y + sensor.height + 24)
 assert.deepEqual(out.nodes.slice(4), view.nodes.slice(4))
 assert.deepEqual(out.edges[1], view.edges[1])
 assert.notDeepEqual(out.edges[0].points, view.edges[0].points)
 assert.deepEqual(resetPartLayout(out, 'housing', defaults), out)
 checkGeometry(out)

 const locked = nestedParts()
 locked.nodes[2].layout = { positionLocked: true }
 assert.throws(() => resetPartLayout(locked, 'housing', defaults), /Unlock.*descendants/)
 assert.deepEqual(locked.nodes[2], { ...view.nodes[2], layout: { positionLocked: true } })
 const small = nestedParts()
 small.nodes[0].width = 515
 assert.throws(() => resetPartLayout(small, 'housing', defaults), /inside its containing/)
})

test('part reset preserves a viable manual route and refuses to replace an authored route', () => {
 const view = nestedParts()
 const [from, to] = view.nodes
 delete to.parent
 Object.assign(from, { x: 30, y: 30, width: 140, height: 190 })
 Object.assign(to, { x: 360, y: 30, width: 150, height: 190 })
 view.nodes = [from, to]
 view.edges = [{ element: 'manual', from: 'rig', to: 'housing',
  points: [[170, 130], [360, 130]], label: [260, 110], routeMoved: true }]
 const ok = resetPartLayout(view, 'rig', new Map([['rig', { width: 224, height: 165 }]]))
 assert.deepEqual(ok.edges[0].points, [[254, 130], [360, 130]])
 assert.equal(ok.edges[0].routeMoved, true)
 assert.throws(() => resetPartLayout(view, 'rig', new Map([['rig', { width: 224, height: 64 }]])),
  /replace the manual route of manual/)
 assert.deepEqual(view.edges[0].points, [[170, 130], [360, 130]])
})

test('part reset refuses to obstruct a route in an unrelated locked group', () => {
 const view = nestedParts()
 view.boundaries = [{ id: 'group', label: 'Locked group', x: 330, y: 25, width: 300, height: 350, layout: { locked: true } }]
 view.nodes = [
  { element: 'rig', x: 30, y: 60, width: 120, height: 90 },
  { element: 'source', parent: 'group', x: 360, y: 80, width: 80, height: 70 },
  { element: 'sink', parent: 'group', x: 360, y: 215, width: 80, height: 70 },
 ]
 view.edges = [{ element: 'locked', from: 'source', to: 'sink',
  points: [[360, 110], [190, 110], [190, 238], [360, 238]], label: [175, 177], routeMoved: true }]
 const before = structuredClone(view)
 assert.throws(() => resetPartLayout(view, 'rig', new Map([['rig', { width: 224, height: 100 }]])),
  /obstruct the locked route of locked/)
 assert.deepEqual(view, before)
})

test('canvas sizing includes saved points and rendered labels without moving diagram geometry', () => {
 const view = fixture()
 const scene = { edges: [{ points: [[200, 150], [937, 490]], label: 'Telemetry path', labelPosition: [945, 490] }] }
 const expanded = resizeCanvas(view, { width: 1800, height: 1120 }, scene)
 assert.deepEqual(expanded, { ...view, width: 1800, height: 1120 })
 assert.throws(() => resizeCanvas(expanded, { width: 940, height: 600 }, scene), /clip/)
 assert.throws(() => resizeCanvas(expanded, { width: 1800, height: -1 }, scene), /positive/)
 const fitted = fitCanvas(expanded, scene)
 assert.deepEqual(fitted.origin, [-14, -14])
 assert.ok(fitted.origin[0] + fitted.width > 969)
 assert.deepEqual(fitted.nodes, view.nodes)
 assert.deepEqual(fitted.edges, view.edges)
 assert.equal(fitCanvas(fitted, scene), fitted)
})

test('numeric coordinates use the same movement transaction and retain fractional layout units', () => {
 const view = fixture()
 const moved = moveBox(view, 'zone', 10.5, 12.25)
 assert.equal(moved.boundaries[1].x, 40.5)
 assert.equal(moved.boundaries[1].y, 72.25)
 assert.deepEqual(moved.nodes[0], { ...view.nodes[0], x: 70.5, y: 122.25 })
 assert.deepEqual(moved.edges[0].points, [[210.5, 162.25], [310.5, 162.25]])
 assert.throws(() => moveBox(view, 'zone', -100, 0), /inside/)
})
test('auto layout sizes nested boundaries before arranging them with outside elements',()=>{
 const original=fixture(), input=structuredClone(original), out=autoLayout(input)
 assert.deepEqual(input,original,'input mutated')
 checkGeometry(out)
 assert.deepEqual(autoLayout(out),out,'same settings and geometry must be repeatable')
 assert.equal(out.nodes[0].y,out.nodes[1].y,'local horizontal arrangement ignored')
 assert.ok(out.nodes[2].x>out.boundaries[0].x+out.boundaries[0].width,'outside node overlaps boundary')
})
test('locked contents and their internal edge route move together without rearrangement',()=>{
 const input=fixture();input.boundaries[1].layout.locked=true
 const result=autoLayout(input), before=input.boundaries[1], after=result.boundaries[1]
 assert.deepEqual([after.width,after.height],[before.width,before.height])
 for(let i=0;i<2;i++)assert.deepEqual([result.nodes[i].x-after.x,result.nodes[i].y-after.y],[input.nodes[i].x-before.x,input.nodes[i].y-before.y])
 assert.deepEqual(result.edges[0].points.map(([x,y])=>[x-after.x,y-after.y]),input.edges[0].points.map(([x,y])=>[x-before.x,y-before.y]))
 assert.equal(lockedParent(result,'a'),true);assert.equal(lockedParent(result,'zone'),false)
 checkGeometry(result)
})
test('pinned parts keep local placement while unlocked siblings arrange around them', () => {
 for (const pattern of ['horizontal', 'vertical', 'grid', 'flow']) {
  const input = fixture(), before = input.boundaries[1]
  before.layout.pattern = pattern
  before.layout.columns = 1
  input.nodes[0].layout = { positionLocked: true }
  const result = autoLayout(input), after = result.boundaries[1]
  const local = (node, owner) => [node.x - owner.x, node.y - owner.y, node.width, node.height]
  assert.deepEqual(local(result.nodes[0], after), local(input.nodes[0], before))
  assert.notDeepEqual(local(result.nodes[1], after), local(input.nodes[1], before))
  assert.notEqual(after.x, before.x, 'the containing group should still be able to move')
  assert.deepEqual(autoLayout(result), result)
  assert.throws(() => moveBox(result, 'a', 10, 0), /Unlock placement/)
  checkGeometry(result)
 }
})

test('a pinned group holds its own box and internal route while other groups can move', () => {
 const input = fixture()
 input.boundaries[0].layout.positionLocked = true
 const result = autoLayout(input)
 assert.deepEqual(result.boundaries, input.boundaries)
 assert.deepEqual(result.nodes.slice(0, 2), input.nodes.slice(0, 2))
 assert.deepEqual(result.edges[0], input.edges[0])
 assert.notDeepEqual(result.nodes[2], input.nodes[2])
 assert.throws(() => moveBox(result, 'tier', 10, 0), /Unlock placement/)
 assert.throws(() => moveBox(result, 'b', 10, 0), /Unlock the containing/)
 checkGeometry(result)
})
test('horizontal, vertical and grid are local patterns and survive a JSON round trip',()=>{
 for(const pattern of ['horizontal','vertical','grid']){
  const view=fixture();view.boundaries[1].layout={pattern,columns:1}
  const out=autoLayout(JSON.parse(JSON.stringify(view)));checkGeometry(out)
  if(pattern==='horizontal')assert.equal(out.nodes[0].y,out.nodes[1].y)
  else assert.ok(out.nodes[1].y>=out.nodes[0].y+out.nodes[0].height)
 }
})
test('dragging a boundary retains descendants and interior routes',()=>{
 const input=fixture(), out=moveBox(input,'tier',25,40)
 for(let i=0;i<2;i++)assert.deepEqual([out.nodes[i].x,out.nodes[i].y],[input.nodes[i].x+25,input.nodes[i].y+40])
 assert.deepEqual(out.nodes[2],input.nodes[2])
 assert.deepEqual(out.edges[0].points,input.edges[0].points.map(([x,y])=>[x+25,y+40]))
})

test('locked ancestors block local child moves and arrangement',()=>{
 const view=fixture();view.boundaries[0].layout.locked=true
 assert.throws(()=>moveBox(view,'a',30,0),/Unlock/)
 assert.throws(()=>autoLayout(view,'zone'),/Unlock/)
})

test('moving another element into an unlocked route recalculates that route',()=>{
 const view=fixture();view.nodes[2].width=60;view.nodes[2].height=60;view.nodes[2].parent='zone'
 const out=moveBox(view,'c',-530,20)
 assert.notDeepEqual(out.edges[0].points,view.edges[0].points)
 const obstacle=out.nodes[2]
 for(let i=1;i<out.edges[0].points.length;i++){
  const a=out.edges[0].points[i-1],b=out.edges[0].points[i]
  if(a[1]===b[1])assert.ok(a[1]<=obstacle.y||a[1]>=obstacle.y+obstacle.height||Math.max(a[0],b[0])<=obstacle.x||Math.min(a[0],b[0])>=obstacle.x+obstacle.width)
 }
})

test('local arrangement fits ancestors and surrounding groups without flattening them',()=>{
 const input=fixture();input.boundaries[1].layout.pattern='vertical'
 const out=autoLayout(input,'zone')
 checkGeometry(out)
 assert.ok(out.nodes[1].y>=out.nodes[0].y+out.nodes[0].height)
 assert.deepEqual([out.nodes[2].width,out.nodes[2].height],[input.nodes[2].width,input.nodes[2].height])
 assert.deepEqual(autoLayout(out,'zone'),out)
})

function sampleBoxes(count) {
 return Array.from({ length: count }, (_, index) => ({ id: 'node-' + index, width: 160, height: 80 }))
}

function shape(items, positions) {
 const width = Math.max(...items.map(item => positions[item.id].x + item.width))
 const height = Math.max(...items.map(item => positions[item.id].y + item.height))
 return width / height
}

test('flow packs standalone parts into a compact shape in both projections', () => {
 const items = sampleBoxes(12)
 for (const direction of ['LR', 'TB']) {
  const positions = layoutFlow(items, [], direction, 36)
  assert.ok(shape(items, positions) >= .8 && shape(items, positions) <= 1.5)
  assert.ok(new Set(Object.values(positions).map(p => p.x)).size > 1)
  assert.ok(new Set(Object.values(positions).map(p => p.y)).size > 1)
 }
})

test('flow folds a long connected chain and preserves its directed edges in a saved view', () => {
 const items = sampleBoxes(12)
 const links = items.slice(1).map((item, i) => ({ source: items[i].id, target: item.id }))
 const positions = layoutFlow(items, links, 'LR', 36)
 assert.ok(shape(items, positions) >= .8 && shape(items, positions) <= 1.5)
 const view = fixture()
 view.boundaries = []
 view.layout = { pattern: 'flow', gap: 36 }
 view.nodes = items.map(item => ({ ...item, element: item.id, x: 30, y: 40 }))
 view.edges = links.map((link, i) => ({ element: 'edge-' + i, from: link.source, to: link.target, points: [], label: [0, 0] }))
 const out = autoLayout(view)
 checkGeometry(out)
 assert.deepEqual(autoLayout(out), out, 'flow layout and connector routes are deterministic')
 assert.deepEqual(out.edges.map(({ from, to }) => ({ source: from, target: to })), links)
})

test('explicit flow directions keep connected boxes ordered around a pinned obstacle', () => {
 const items = sampleBoxes(4)
 const links = items.slice(1, 3).map((item, i) => ({ source: items[i].id, target: item.id }))
 for (const direction of ['LR', 'RL', 'TB', 'BT']) {
  const view = fixture()
  view.boundaries = []
  view.layout = { pattern: 'flow', direction, gap: 36 }
  view.nodes = items.map((item, index) => ({
   element: item.id, width: item.width, height: item.height, x: 24 + 180 * (index + 1), y: 64,
  }))
  const pinned = view.nodes[3]
  Object.assign(pinned, { x: 24, layout: { positionLocked: true } })
  view.edges = links.map(({ source, target }, i) => ({
   element: 'edge-' + i, from: source, to: target, points: [], label: [0, 0],
  }))
  const out = autoLayout(view)
  checkGeometry(out)
  assert.deepEqual(out.nodes[3], pinned)
  assert.deepEqual(out.edges.map(({ from, to }) => ({ source: from, target: to })), links)
  for (let i = 0; i < 2; i++) {
   const [from, to] = out.nodes.slice(i, i + 2)
   if (direction === 'LR') assert.ok(from.x + from.width < to.x)
   if (direction === 'RL') assert.ok(to.x + to.width < from.x)
   if (direction === 'TB') assert.ok(from.y + from.height < to.y)
   if (direction === 'BT') assert.ok(to.y + to.height < from.y)
  }
 }
})

test('Arrange contents uses the chosen direction inside a nested group', () => {
 const view = fixture()
 view.boundaries[1].layout = { pattern: 'flow', direction: 'BT' }
 const out = autoLayout(view, 'zone')
 checkGeometry(out)
 assert.ok(out.nodes[1].y + out.nodes[1].height < out.nodes[0].y)
 assert.deepEqual(out.boundaries[1].layout, view.boundaries[1].layout)
})

test('orthogonal routing chooses a short detour around an existing connector', () => {
 const occupied = segments([[100, 30], [100, 70]])
 const points = routeOrthogonal([20, 60], [180, 60], [], { x: 0, y: 0, width: 200, height: 120 }, occupied)
 assert.ok(points.some(([, y]) => y > 70))
 for (const [[x1, y1], [x2, y2]] of segments(points)) {
  assert.ok(y1 !== y2 || y1 < 30 || y1 > 70 || Math.max(x1, x2) < 100 || Math.min(x1, x2) > 100)
 }
})

test('parallel connectors get a clear gap even when their lines do not overlap', () => {
 const occupied = segments([[120, 50], [120, 150]])
 const crowded = [[122, 20], [122, 180]]
 const points = routeOrthogonal(crowded[0], crowded[1], [], { x: 0, y: 0, width: 240, height: 200 }, occupied)
 assert.ok(hasCrowding(routeCrowding(crowded, occupied)))
 assert.ok(!hasCrowding(routeCrowding(points, occupied)))
 assert.equal(points.length, 4)
 assert.ok(Math.abs(points[1][0] - 120) >= connectorLaneGap)
})

test('a detour uses the clearance boundary instead of adding extra distance', () => {
 const blocker = { x: 87, y: 62, width: 76, height: 76 }
 const obstacles = connectorObstacles([blocker])
 const points = routeOrthogonal([20, 70], [240, 70], obstacles, { x: 0, y: 0, width: 260, height: 150 })
 assert.equal(points.length, 4)
 assert.equal(Math.min(...points.map(([, y]) => y)), 55)
 assert.ok(clearConnector(points, [blocker]))
})

test('connector routing includes both attachment approaches when choosing an elbow', () => {
 const from = { x: 20, y: 20, width: 100, height: 80 }
 const to = { x: 250, y: 250, width: 100, height: 100 }
 const ends = { source: [[70, 100], [70, 112]], target: [[250, 300], [238, 300]] }
 const route = bestConnector([ends], [from, to], { x: 0, y: 0, width: 400, height: 400 }, [], [from, to])
 assert.deepEqual(route?.points, [[70, 100], [70, 300], [250, 300]])
})

test('automatic interconnections keep named ports and route around intervening boxes', () => {
 const box = (x, width, ports = []) => ({ x, y: 0, width, height: 100, glyph: { ports } })
 const boxes = new Map([
  ['source', box(0, 100, [{ id: 'output', y: 45 }])],
  ['blocker', box(180, 80)],
  ['target', box(360, 100, [{ id: 'input', y: 45 }])],
 ])
 const [edge] = routeModelEdges([{ id: 'connection', source: 'source', target: 'target',
  sourceHandle: 'output-out', targetHandle: 'input-in', data: { kind: 'connection' } }], boxes)
 assert.equal(edge.sourceHandle,'output-out')
 assert.equal(edge.targetHandle,'input-in')
 assert.deepEqual(edge.data.points[0], [100, 45])
 assert.deepEqual(edge.data.points.at(-1), [360, 45])
 assert.ok(edge.data.points.some(([, y]) => y <= 0 || y >= 100))
})

test('a port-to-card relationship can use the facing side of the named port', () => {
 const port = { id: 'terminal', y: 50 }
 const box = (x, ports) => ({ x, y: 0, width: 100, height: 100, glyph: { ports } })
 for (const end of ['source', 'target']) {
  const outgoing = end === 'source'
  const boxes = new Map([
   ['right', box(300, outgoing ? [port] : [])],
   ['left', box(0, outgoing ? [] : [port])],
  ])
  const [edge] = routeModelEdges([{
   id: end, source: 'right', target: 'left', data: { kind: 'dependency' },
   sourceHandle: outgoing ? 'terminal-out' : undefined,
   targetHandle: outgoing ? undefined : 'terminal-in',
  }], boxes)
  assert.deepEqual(edge.data.points, [[300, 50], [100, 50]], end)
  assert.equal(edge[`${end}Handle`], portHandle(port.id, end, outgoing ? 'left' : 'right'))
  assert.equal(edge.data.movableAttachments[end], false)
 }
})

test('label placement clears cards, tracks and other labels and fits a dense fallback', () => {
 const paths = [
  { points: [[30, 80], [270, 80]], text: 'Runs on local infrastructure' },
  { points: [[40, 110], [270, 110]], text: 'Realized over network' },
 ]
 const boxes = [{ x: 80, y: 36, width: 150, height: 38 }]
 const [first, second] = placeRouteLabels(paths, boxes)
 assert.ok(first.bounds.y > 80)
 assert.ok(second.bounds.y > first.bounds.y + first.bounds.height || second.bounds.y + second.bounds.height <= first.bounds.y)
 const [fallback] = placeRouteLabels(paths.slice(0, 1), [{ x: 0, y: 0, width: 360, height: 250 }])
 assert.ok(fallback.bounds.y > 250)
 assert.deepEqual(fallback.leader, [[150, 80], [150, fallback.bounds.y]])
})

test('independent relationships get separate card attachments, while a shared port fans out', () => {
 const box = (x, y, ports = []) => ({ x, y, width: 120, height: 100, glyph: { ports } })
 const boxes = new Map([
  ['a', box(0, 120, [{ id: 'port', y: 50 }])],
  ['b', box(380, 80)],
  ['c', box(380, 200)],
 ])
 const make = (target, sourceHandle) => ({ id: target, source: 'a', target, sourceHandle, data: { kind: 'dependency' } })
 const branches = routeModelEdges([make('b'), make('c')], boxes)
 assert.ok(branches[0].data.points[0][1] < branches[1].data.points[0][1])
 assert.ok(branches.every(edge => Math.abs(edge.data.points[0][1] - 170) >= 8))
 const fromPort = routeModelEdges([make('b', 'port-out'), make('c', 'port-out')], boxes)
 for (const edge of fromPort) {
  assert.deepEqual(edge.data.points[0], [120, 170])
  assert.ok(clearConnector(edge.data.points, [...boxes.values()]))
 }
 const [upper, lower] = fromPort.map(edge => edge.data.points)
 assert.equal(upper[1][1], 170, 'the more aligned connector leaves the port straight')
 assert.ok(segments(upper).every(([[x, y], [u, v]]) => x === u || y === v))
 assert.ok(segments(lower).some(([[x, y], [u, v]]) => u > x && v > y))
})

test('a shared input keeps the left connector straight and angles the connector from above', () => {
 const card = (x, y, id) => ({ x, y, width: 224, height: 148, glyph: { ports: [{ id, y: 131 }] } })
 const boxes = new Map([
  ['left', card(48, 48, 'left-api')],
  ['above', card(326, 48, 'above-api')],
  ['engine', card(326, 250, 'engine-api')],
 ])
 const make = source => ({ id: source, source, target: 'engine',
  sourceHandle: source + '-api-out', targetHandle: 'engine-api-in', data: { kind: 'connection' } })
 const [above, left] = routeModelEdges([make('above'), make('left')], boxes)
 const port = [326, 381]
 assert.deepEqual(left.data.points.at(-1), port)
 assert.deepEqual(above.data.points.at(-1), port)
 assert.equal(left.data.points.at(-2)[1], port[1])
 assert.ok(segments(left.data.points).every(([[x, y], [u, v]]) => x === u || y === v), 'the left connector stays orthogonal')
 const [[x, y], [u, v]] = above.data.points.slice(-3, -1)
 assert.ok(u > x && v > y, 'the upper connector joins the port from above')
 assert.ok([above, left].every(edge => clearConnector(edge.data.points, [...boxes.values()])))
})

test('a shared input leaves aligned ports straight and fans farther rows at larger angles', () => {
 const ports = (rows) => rows.map(([id, y]) => ({ id, y }))
 const boxes = new Map([
  ['proxy', { x: 0, y: 0, width: 120, height: 100, glyph: { ports: ports([['upper', 30], ['middle', 50], ['lower', 70]]) } }],
  ['cache', { x: 235, y: 25, width: 120, height: 100, glyph: { ports: ports([['access', 45]]) } }],
 ])
 const edges = ['upper', 'middle', 'lower'].map(id => ({ id, source: 'proxy', target: 'cache',
  sourceHandle: id + '-out', targetHandle: 'access-in', data: { kind: 'connection' } }))
 const [upper, middle, lower] = routeModelEdges(edges, boxes).map(edge => edge.data.points)
 assert.deepEqual(lower, [[120, 70], [235, 70]])
 assert.deepEqual(middle, [[120, 50], [199, 50], [227, 70], [235, 70]])
 assert.deepEqual(upper, [[120, 30], [199, 30], [227, 70], [235, 70]])
})

test('a remaining perpendicular crossing is marked on just one connector', () => {
 const box = (x, y) => ({ x, y, width: 80, height: 80, glyph: { ports: [] } })
 const boxes = new Map([['left', box(0, 300)], ['right', box(600, 300)], ['top', box(300, 0)], ['bottom', box(300, 600)]])
 const [horizontal, vertical] = routeModelEdges([
  { id: 'horizontal', source: 'left', target: 'right', data: { kind: 'dependency' } },
  { id: 'vertical', source: 'top', target: 'bottom', data: { kind: 'flow' } },
 ], boxes)
 assert.deepEqual(horizontal.data.gaps, [[340, 340]])
 assert.deepEqual(vertical.data.gaps, [])
})

test('distinct nearby crossings leave separate masks even at a collinear route point', () => {
 const box = (x, y) => ({ x, y, width: 80, height: 80, glyph: { ports: [] } })
 const boxes = new Map([['left', box(0, 300)], ['right', box(600, 300)], ['top', box(300, 0)], ['bottom', box(300, 600)]])
 const [horizontal, ...vertical] = routeModelEdges([
  { id: 'horizontal', source: 'left', target: 'right' },
  { id: 'vertical', source: 'top', target: 'bottom' },
  { id: 'adjacent', source: 'top', target: 'bottom' },
 ], boxes, [], {
  horizontal: [[80, 340], [340, 340], [600, 340]],
  vertical: [[340, 80], [340, 600]],
  adjacent: [[345, 80], [345, 600]],
 })
 assert.deepEqual(horizontal.data.gaps, [[340, 340], [345, 340]])
 assert.ok(vertical.every(edge => !edge.data.gaps.length))
})

test('stacked cards route different port pairs on separate lanes', () => {
 const ports = [70, 84, 98, 112].map((y, index) => ({ id: `port${index}`, y }))
 const boxes = new Map([
  ['a', { x: 0, y: 0, width: 224, height: 150, glyph: { ports } }],
  ['b', { x: 0, y: 160, width: 224, height: 150, glyph: { ports } }],
 ])
 const edges = ports.map(({ id }) => ({ id, source: 'a', target: 'b',
  sourceHandle: id + '-out', targetHandle: id + '-in', data: { kind: 'connection' } }))
 const routed = routeModelEdges(edges, boxes)
 for (const [i, { data: { points } }] of routed.entries()) {
  assert.ok(clearConnector(points, [...boxes.values()]))
  assert.equal(points[0][1], ports[i].y)
  assert.equal(points.at(-1)[1], 160 + ports[i].y)
  assert.ok(!hasCrowding(routeCrowding(points, routed.slice(0, i).flatMap(edge => segments(edge.data.points)))))
 }
})

test('the starter compute connections reach the engine from opposite sides without a crossing', () => {
 const card = (x, y, height) => ({ x, y, width: 224, height, glyph: { ports: [{ id: 'api', y: 131 }] } })
 const boxes = new Map([
  ['node1', card(48, 274, 155)], ['node2', card(326, 274, 155)], ['engine', card(187, 48, 148)],
 ])
 const edges = ['node1', 'node2'].map(source => ({ id: source, source, target: 'engine',
  sourceHandle: 'api-out', targetHandle: 'api-in', data: { kind: 'connection' } }))
 const [left, right] = routeModelEdges(edges, boxes)
 assert.equal(left.targetHandle, portHandle('api', 'target', 'left'))
 assert.equal(right.targetHandle, portHandle('api', 'target', 'right'))
 assert.deepEqual(left.data.points.at(-1), [187, 179])
 assert.deepEqual(right.data.points.at(-1), [411, 179])
 assert.ok(left.data.points.every(([x]) => x <= 187))
 assert.ok(right.data.points.every(([x]) => x >= 411))
 assert.ok([left, right].every(({ data }) => data.gaps.length === 0 && clearConnector(data.points, [...boxes.values()])))
 // A user-selected side on the same named port can round-trip from saved route coordinates.
 const manual = [[550, 405], [582, 405], [582, 179], [411, 179]]
 assert.deepEqual(routeModelEdges(edges, boxes, [], { node2: manual })[1].data.points, manual)
})

test('routing aligns a slightly offset facing card and reserves room for the next arrowhead', () => {
 const card = (x, y) => ({ x, y, width: 100, height: 80, glyph: { ports: [] } })
 const boxes = new Map([['a', card(0, 0)], ['b', card(0, 140)], ['hub', card(270, 3)]])
 const edge = source => ({ id: source, source, target: 'hub', label: 'Uses', data: { kind: 'dependency' } })
 const model = routeModelEdges([edge('a'), edge('b')], boxes, [], {}, { a: [190, 94] })
 assert.equal(model[0].data.points.length, 2)
 assert.equal(model[0].data.points[0][1], model[0].data.points[1][1])
 assert.deepEqual(model[0].data.labelPosition, [190, 94])
 assert.deepEqual(model[0].data.labelLeader[0], [190, model[0].data.points[0][1]])
 const view = { ...fixture(), boundaries: [], nodes: [...boxes.entries()].map(([element, box]) => ({ ...box, element })),
  edges: ['a', 'b'].map(from => ({ element: from, from, to: 'hub', points: [], label: [0, 0] })) }
 routeEdges(view)
 assert.equal(view.edges[0].points.length, 2)
 for (const ends of [model.map(item => item.data.points.at(-1)), view.edges.map(item => item.points.at(-1))]) {
  assert.ok(Math.hypot(ends[0][0] - ends[1][0], ends[0][1] - ends[1][1]) >= 22)
 }
})

test('a wide receiving card takes the shortest route centered on the narrower card', () => {
 const upper = { element: 'upper', x: 540, y: 301, width: 380, height: 96 }
 const lower = { element: 'lower', x: 40, y: 482, width: 880, height: 84 }
 const view = { ...fixture(), boundaries: [], nodes: [upper, lower],
  edges: [{ element: 'link', from: 'upper', to: 'lower', points: [], label: [0, 0] }] }
 routeEdges(view)
 assert.deepEqual(view.edges[0].points, [[730, 397], [730, 482]])
 const boxes = new Map([upper, lower].map(box => [box.element, { ...box, glyph: { ports: [] } }]))
 const [edge] = routeModelEdges([{ id: 'link', source: 'upper', target: 'lower' }], boxes)
 assert.deepEqual(edge.data.points, view.edges[0].points)
 lower.y = 411
 routeEdges(view)
 assert.deepEqual(view.edges[0].points, [[730, 397], [730, 411]], 'a short gap needs no extra stubs')
})

test('moving the middle of a side route can reattach both ends in one straight drag', () => {
 const source = { x: 540, y: 301, width: 380, height: 96 }
 const target = { x: 40, y: 482, width: 880, height: 84 }
 const sideRoute = [[920, 349], [932, 349], [932, 524], [920, 524]]
 const obstacles = [source, target]
 const geometry = { source, target, obstacles, occupied: [], used: [[480, 482]] }
 assert.deepEqual(shiftConnectorSegment(sideRoute, 1, -199, 8, geometry, true).points, [[730, 397], [730, 482]])
 assert.deepEqual(shiftConnectorSegment(sideRoute, 1, -132, 8, geometry, true).points, [[800, 397], [800, 482]])
 const fixed = shiftConnectorSegment(sideRoute, 1, -202, 8, geometry, false).points
 assert.deepEqual([fixed[0], fixed.at(-1)], [sideRoute[0], sideRoute.at(-1)])
 const blocker = { x: 690, y: 422, width: 80, height: 32 }
 const blocked = shiftConnectorSegment(sideRoute, 1, -202, 8, { ...geometry, obstacles: [...obstacles, blocker] }, true)
 assert.equal(blocked.straight, undefined)
 assert.ok(clearConnector(blocked.points, [...obstacles, blocker]))
})

test('connector drag snapping straightens small jogs without using an occupied attachment', () => {
 const box = { x: 240, y: 0, width: 100, height: 80 }
 assert.deepEqual(snapConnectorAttachment([240, 43], box, [80, 40], [], 8),
  { point: [240, 40], aligned: [80, 40] })
 assert.deepEqual(snapConnectorAttachment([240, 43], box, [80, 40], [[240, 38]], 8),
  { point: [240, 60], aligned: undefined })
 const jog = [[80,40],[160,40],[160,44],[240,44]]
 const snapped = snapConnectorSegment(jog, 2, -2, 8)
 assert.equal(snapped.offset, -4)
 assert.deepEqual(slideSegment(jog, 2, snapped.offset), [[80,40],[228,40],[228,44],[240,44]])
})

test('moved labels keep their offset from the route midpoint and can return to automatic placement', () => {
 const view = fixture(), labels = new Map([['ab', 'Signal trace']])
 const position = [-40, 260]
 const moved = moveSavedLabel(view, 'ab', position, labels)
 assert.ok(moved.origin[0] < position[0])
 assert.deepEqual(moved.edges[0].points, view.edges[0].points)
 assert.equal(moved.edges[0].labelMoved, true)
 const edited = editSavedConnector(moved, 'ab', slideSegment(view.edges[0].points, 0, 12), labels)
 const arranged = autoLayout(edited, undefined, labels)
 const offset = ({ points, label }) => {
  const [x, y] = routeMidpoint(points)
  return [label[0] - x, label[1] - y]
 }
 for (const result of [edited, arranged]) {
  assert.equal(result.edges[0].labelMoved, true)
  assert.deepEqual(offset(result.edges[0]), offset(moved.edges[0]))
 }
 const reset = moveSavedLabel(arranged, 'ab', null, labels)
 assert.equal(reset.edges[0].labelMoved, undefined)
 assert.notDeepEqual(reset.edges[0].label, arranged.edges[0].label)
 assert.deepEqual(reset.edges[0].points, arranged.edges[0].points)
})

test('route handles clear label drag targets even on short segments', () => {
 const label = labelBounds('Summed force', [80, 48])
 const wide = routeHandlePosition([0, 48], [160, 48], label)
 assert.ok(wide.position[0] + 5 < label.x)
 assert.equal(wide.position[1], 48)
 const short = routeHandlePosition([62, 48], [98, 48], label)
 assert.deepEqual(short.stem, [80, 48])
 assert.ok(short.position[1] - 5 > label.y + label.height)
})

test('model diagram label offsets follow newly routed connectors while legacy positions still load', () => {
 const box = (x, y) => ({ x, y, width: 100, height: 80, glyph: { ports: [] } })
 const edge = { id: 'link', source: 'a', target: 'b', label: 'Signal trace', data: { kind: 'dependency' } }
 for (const y of [0, 140]) {
  const boxes = new Map([['a', box(0, 0)], ['b', box(300, y)]])
  const [result] = routeModelEdges([edge], boxes, [], {}, { link: { offset: [15, -31] } })
  const [x, yMid] = routeMidpoint(result.data.points)
  assert.deepEqual(result.data.labelPosition, [x + 15, yMid - 31])
  assert.ok(result.data.labelLeader)
  assert.deepEqual(routeModelEdges([edge], boxes, [], {}, { link: [200, 30] })[0].data.labelPosition, [200, 30])
 }
})

test('moving a box extends the canvas in every direction without shifting other boxes', () => {
 const input = fixture()
 const left = moveBox(input, 'tier', -15000, -12000)
 assert.deepEqual(left.nodes[2], input.nodes[2])
 assert.deepEqual(left.edges[0].points, input.edges[0].points.map(([x, y]) => [x - 15000, y - 12000]))
 assert.ok(left.origin[0] < -15000 && left.origin[1] < -12000)
 const right = moveBox(left, 'c', 17000, 12500)
 assert.deepEqual(right.boundaries, left.boundaries)
 assert.ok(right.origin[0] + right.width > 17750 && right.origin[1] + right.height > 12610)
 const undone = moveBox(right, 'c', -17000, -12500)
 assert.deepEqual(undone.nodes, left.nodes)
 assert.deepEqual(undone.edges[0], left.edges[0])
 assert.throws(() => moveBox(input, 'c', -700, -30), /already a box/)
 assert.throws(() => moveBox(input, 'a', -1000, -1000), /containing group/)
})

test('dragging a straight connector moves its middle and keeps both attachments and clearance', () => {
 const points = [[80, 40], [240, 40]]
 const moved = slideSegment(points, 0, 30)
 assert.deepEqual(moved, [[80,40],[92,40],[92,70],[228,70],[228,40],[240,40]])
 const boxes = [{x:0,y:0,width:80,height:100}, {x:240,y:0,width:80,height:100}]
 assert.ok(clearConnector(moved, boxes))
 assert.equal(clearConnector([[80,40],[83,40],[83,70],[228,70],[228,40],[240,40]], boxes), false)
 assert.equal(clearConnector([[80,40],[80,130],[240,130],[240,40]], boxes), false)
})

test('editing a saved connector preserves all other routes and respects locked group interiors', () => {
 const view = fixture()
 const before = view.edges[0].points
 const points = slideSegment(before, 0, 30)
 const adjusted = editSavedConnector(view, 'ab', points, new Map([['ab','Signal trace']]))
 assert.deepEqual(adjusted.edges[0].points, points)
 assert.deepEqual(adjusted.edges[1], view.edges[1])
 assert.deepEqual(adjusted.nodes, view.nodes)
 assert.deepEqual(view.edges[0].points, before)
 view.boundaries[1].layout.locked = true
 assert.throws(() => editSavedConnector(view, 'ab', points, new Map()), /Unlock/)
})

test('explicit route edits adopt the nested connector anchors and respect both saved and displayed group locks', () => {
 const view = fixture()
 const ends = { from: 'a-jack', to: 'b-jack' }
 view.nodes.push(
  { element: ends.from, parent: 'a', x: 96, y: 140, width: 82, height: 44 },
  { element: ends.to, parent: 'b', x: 327, y: 145, width: 84, height: 42 },
 )
 const before = structuredClone(view)
 const labels = new Map([['ab', 'Signal trace']])
 const points = [[178, 160], [240, 160], [240, 170], [327, 170]]
 assert.throws(() => editSavedConnector(view, 'ab', points, labels), /stay clear/)
 const adjusted = editSavedConnector(view, 'ab', points, labels, ends)
 assert.deepEqual([adjusted.edges[0].from, adjusted.edges[0].to], [ends.from, ends.to])
 assert.deepEqual(adjusted.edges[0].points, points)
 assert.equal(adjusted.edges[0].routeMoved, true)
 assert.deepEqual(adjusted.edges[1], before.edges[1])
 assert.deepEqual(view, before)

 const savedLocked = structuredClone(view)
 savedLocked.boundaries[1].layout.locked = true
 Object.assign(savedLocked.nodes[4], { parent: undefined, x: 680, y: 290 })
 const savedLockedPoints = [[178, 160], [240, 160], [240, 240], [652, 240], [652, 310], [680, 310]]
 assert.equal(canEditSavedConnector(savedLocked, 'a', 'b'), false)
 assert.equal(canEditSavedConnector(savedLocked, ends.from, ends.to), true)
 assert.throws(() => editSavedConnector(savedLocked, 'ab', savedLockedPoints, labels, ends), /Unlock/)

 const shownLocked = structuredClone(view)
 shownLocked.boundaries.push({ id: 'connectors', label: 'Connector group', parent: 'tier',
  x: 30, y: 342, width: 550, height: 106, layout: { locked: true } })
 Object.assign(shownLocked.nodes[3], { parent: 'connectors', y: 375 })
 Object.assign(shownLocked.nodes[4], { parent: 'connectors', y: 375 })
 const shownLockedPoints = [[178, 395], [240, 395], [240, 405], [327, 405]]
 assert.equal(canEditSavedConnector(shownLocked, 'a', 'b'), true)
 assert.equal(canEditSavedConnector(shownLocked, ends.from, ends.to), false)
 assert.throws(() => editSavedConnector(shownLocked, 'ab', shownLockedPoints, labels, ends), /Unlock/)
})

test('resetting one saved connector clears only its manual route and keeps its label placement', () => {
 const view = fixture()
 const labels = new Map([['ab', 'Signal trace']])
 const originalPoints = [[200, 150], [225, 150], [225, 180], [275, 180], [275, 150], [300, 150]]
 const authored = moveSavedLabel(editSavedConnector(view, 'ab', originalPoints, labels), 'ab', [238, 195], labels)
 authored.nodes[0].layout = { positionLocked: true }
 authored.edges[0].caption = 'Review trace'
 authored.edges[1].routeMoved = true
 const { routeMoved, ...expected } = authored.edges[0]
 const reset = resetSavedConnectorRoute(authored, 'ab')
 assert.equal(routeMoved, true, 'the authored input is preserved for Undo')
 assert.deepEqual(reset, { ...authored, edges: [expected, authored.edges[1]] })
 assert.equal(resetSavedConnectorRoute(reset, 'ab'), reset)
 assert.equal(resetSavedConnectorRoute(reset, 'missing'), reset)
 authored.boundaries[1].layout.locked = true
 assert.throws(() => resetSavedConnectorRoute(authored, 'ab'), /Unlock/)
})

test('layout redo replays moves in sequence and a new move clears the redo stack', () => {
 const [a, b, c, d] = [1, 2, 3, 4].map(dx => ({ kind: 'box', key: 'box', dx, dy: 0 }))
 const original = [a, b, c].reduce((history, move) => stepMoves(history, move, 'record'), emptyMoves)
 const once = stepMoves(original, c, 'undo')
 const twice = stepMoves(once, b, 'undo')
 assert.deepEqual(twice, { undo: [a], redo: [c, b] })
 const reapplied = stepMoves(twice, b, 'redo')
 assert.deepEqual(reapplied, once)
 assert.deepEqual(stepMoves(reapplied, c, 'redo'), original)
 assert.deepEqual(stepMoves(once, d, 'record'), { undo: [a, b, d], redo: [] })
})

test('placement guides align cards and match the neighbouring gap', () => {
 const card = (x, y) => ({ x, y, width: 150, height: 80 })
 const neighbours = [card(70, 100), card(310, 100)]
 const result = snapPlacement(card(547, 105), neighbours, 8)
 assert.deepEqual(result.position, { x: 550, y: 100 })
 assert.equal(result.guides.filter(guide => guide.kind === 'spacing').length, 2)
 assert.ok(result.guides.some(guide => guide.kind === 'alignment'))
 const between = snapPlacement(card(310, 100), [card(70, 100), card(554, 100)], 8)
 assert.equal(between.position.x, 312)
 assert.equal(between.guides.filter(guide => guide.kind === 'spacing').length, 2)
 const inside = snapPlacement(card(6, 29), [card(0, 210)], 8, { x: 4, y: 0, width: 420, height: 400 })
 assert.equal(inside.position.x, 6, 'snapping must not move the child outside its parent')
})

test('the adjacent relationship routes straight and the long branch clears the intervening box', () => {
 const card = y => ({ x: 40, y, width: 220, height: 95, glyph: { ports: [] } })
 const boxes = new Map([['a', card(40)], ['b', card(210)], ['c', card(410)]])
 const edge = target => ({ id: target, source: 'a', target, data: { kind: 'dependency' } })
 const [long, short] = routeModelEdges([edge('c'), edge('b')], boxes)
 assert.deepEqual(short.data.points, [[150, 135], [150, 210]])
 assert.equal(long.data.points.length, 4)
 assert.equal(long.data.points[0][0], 260)
 assert.equal(long.data.points.at(-1)[0], 260)
 assert.ok(clearConnector(long.data.points, [...boxes.values()]))
 const changed = reattachConnector([[150, 135], [150, 385], [272, 385], [272, 457.5], [260, 457.5]],
  boxes.get('a'), boxes.get('c'), 'source', [260, 87.5], [...boxes.values()], segments(short.data.points))
 assert.deepEqual(changed, long.data.points)
})

test('the model and saved layouts route around a blocker that exceeds the local search bounds', () => {
 const source = { x: 40, y: 100, width: 80, height: 70 }
 const target = { x: 290, y: 100, width: 80, height: 70 }
 const blocker = { x: 170, y: -140, width: 80, height: 500 }
 const cards = [source, target, blocker]
 const geometry = new Map(cards.map((box, i) => [['source', 'target', 'blocker'][i], { ...box, glyph: { ports: [] } }]))
 const [edge] = routeModelEdges([{ id: 'link', source: 'source', target: 'target' }], geometry)
 const view = { origin: [-100, -190], width: 540, height: 600, nodes: cards.map((box, i) =>
  ({ ...box, element: ['source', 'target', 'blocker'][i] })), boundaries: [],
  edges: [{ element: 'link', from: 'source', to: 'target', points: [], label: [0, 0] }] }
 routeEdges(view)
 for (const points of [edge.data.points, view.edges[0].points]) {
  assert.ok(clearConnector(points, cards, [source, target]))
  assert.ok(points.length <= 6, 'unnecessary bends around a single obstacle')
 }
})

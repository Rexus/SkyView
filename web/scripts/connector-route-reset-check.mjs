import assert from 'node:assert/strict'

export async function verifyConnectorRouteReset(page, base) {
 const name = 'ConnectorRoute.sysml'
 const scope = 'ConnectorRoute::rig'
 const left = `${scope}::producer`, right = `${scope}::consumer`, observer = `${scope}::observer`
 const wire = `${scope}::command`, note = `${scope}::observes`
 const source = `package ConnectorRoute {
    port def Signal;
    part rig {
        part producer { port commandOut : Signal; }
        part consumer { port commandIn : Signal; }
        part observer;
        connection command connect producer.commandOut to consumer.commandIn;
        dependency observes from observer to producer;
    }
}
`
 const projects = new URL('/api/projects', base).href
 const project = await page.request.post(projects, { data: { name: 'Connector route fixture' } })
 assert.equal(project.status(), 201, await project.text())
 const { id } = await project.json()
 const files = `${projects}/${id}/files`, model = `${files}/${name}`, viewsURL = `${model}/views`
 const created = await page.request.post(files, { data: { name, content: source } })
 assert.equal(created.status(), 201, await created.text())
 const { revision } = await created.json()
 const view = { id: 'command-route', title: 'Command route', owner: '.', subject: scope, presentation: true,
  width: 1080, height: 565, nodes: [
   { element: left, x: 100, y: 180, width: 200, height: 140, detail: true, layout: { positionLocked: true } },
   { element: right, x: 770, y: 180, width: 200, height: 140, detail: true },
   { element: observer, x: 425, y: 410, width: 170, height: 100 },
  ], edges: [
   { element: wire, from: left, to: right, points: [[300, 250], [770, 250]], label: [520, 220] },
   { element: note, from: observer, to: left, points: [[425, 460], [200, 460], [200, 320]], label: [330, 435], routeMoved: true },
  ] }
 const config = { version: 2, views: [view] }
 const preview = async data => {
  const response = await page.request.post(`${viewsURL}/preview?view=${view.id}&format=scene`, {
   data, headers: { 'If-Match': revision },
  })
  assert.ok(response.ok(), await response.text())
  return response.json()
 }
 const native = await preview(config)
 const from = native.nodes.find(node => node.key === left)
 const to = native.nodes.find(node => node.key === right)
 const fy = from.y + from.ports.find(port => port.id === `${left}::commandOut`).y
 const ty = to.y + to.ports.find(port => port.id === `${right}::commandIn`).y
 assert.equal(fy, ty, 'the pinned fixture uses aligned native port rows')
 const originalPoints = [[300, fy], [360, fy], [360, fy + 50], [690, fy + 50], [690, fy], [770, fy]]
 Object.assign(view.edges[0], { points: originalPoints, label: [545, fy + 20], labelMoved: true, routeMoved: true })
 const published = await page.request.put(viewsURL, { data: config, headers: { 'If-Match': revision } })
 assert.ok(published.ok(), await published.text())

 const address = new URL(base)
 address.search = new URLSearchParams({ project: id, file: name, view: view.id })
 await page.goto(address.href)
 await page.getByRole('button', { name: 'Close guided tour', exact: true }).click()
 const diagram = page.getByLabel('Interactive SysML diagram')
 const edge = diagram.locator(`.react-flow__edge[data-id="${wire}"]`)
 const waitRoute = points => page.waitForFunction(({ wire, path }) =>
  document.querySelector(`.react-flow__edge[data-id="${wire}"] path.relationship-line`)?.getAttribute('d') === path,
 { wire, path: points.map(([x, y], i) => `${i ? 'L' : 'M'}${x} ${y}`).join(' ') })
 const save = async () => {
  const [response] = await Promise.all([
   page.waitForResponse(item => item.url() === viewsURL && item.request().method() === 'PUT'),
   page.getByRole('button', { name: 'Save views', exact: true }).click(),
  ])
  assert.ok(response.ok(), await response.text())
  return (await page.request.get(viewsURL)).json()
 }
 const savedAtStart = await (await page.request.get(viewsURL)).json()
 await waitRoute(originalPoints)
 const middle = await edge.locator('path.relationship-line').evaluate(path => {
  const point = path.getPointAtLength(path.getTotalLength() / 2).matrixTransform(path.getScreenCTM())
  return { x: point.x, y: point.y }
 })
 await page.mouse.click(middle.x, middle.y)
 const moved = originalPoints.map(([x, y], index) => [x, index === 2 || index === 3 ? y + 24 : y])
 await edge.getByRole('button', { name: 'Move connector segment 3', exact: true }).press('Alt+Shift+ArrowDown')
 await waitRoute(moved)
 const dragged = await save()
 assert.deepEqual(dragged.views[0].nodes, savedAtStart.views[0].nodes, 'route editing preserves the pinned endpoint and every card')
 assert.deepEqual(dragged.views[0].edges[1], savedAtStart.views[0].edges[1])
 assert.deepEqual(dragged.views[0].edges[0].points, moved)
 assert.equal(dragged.views[0].edges[0].routeMoved, true)
 await page.reload()
 await waitRoute(moved)

 const expected = structuredClone(dragged)
 delete expected.views[0].edges[0].routeMoved
 const automatic = (await preview(expected)).edges.find(item => item.key === wire)
 assert.ok(automatic.points.length < moved.length, 'automatic routing removes the manual detour')
 assert.equal(automatic.sourcePort && automatic.targetPort, true)
 assert.deepEqual([automatic.points[0], automatic.points.at(-1)], [moved[0], moved.at(-1)])
 await edge.press('Shift+F10')
 await page.getByRole('menuitem', { name: 'Reset connector route', exact: true }).click()
 await waitRoute(automatic.points)
 await page.getByRole('button', { name: 'Undo', exact: true }).click()
 await waitRoute(moved)
 await page.getByRole('button', { name: 'Redo', exact: true }).click()
 await waitRoute(automatic.points)
 assert.deepEqual(await save(), expected, 'only the target manual flag is removed; the authored label stays intact')
 await page.reload()
 await waitRoute(automatic.points)
 const reopened = await (await page.request.get(model)).json()
 assert.equal(reopened.content, source)
 assert.equal(reopened.revision, revision)
}

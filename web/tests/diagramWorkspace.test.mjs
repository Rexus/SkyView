import {setupFlowDOM,sceneFor} from './flowDom.mjs'
import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('One diagram picker exposes automatic and saved layouts and edits presentation independently of source', async () => {
  const dom = new JSDOM('<div id="root"></div>', { url: 'http://localhost/?project=test', pretendToBeVisual: true })
  const globals = new Map()
  for (const key of ['window', 'document', 'navigator', 'HTMLElement', 'Element', 'Node', 'location', 'history', 'localStorage', 'Window', 'Text', 'MutationObserver']) {
    globals.set(key, Object.getOwnPropertyDescriptor(globalThis, key))
    Object.defineProperty(globalThis, key, { configurable: true, value: dom.window[key] })
  }
  setupFlowDOM(dom,globals)
  const rect = () => ({ x: 0, y: 0, top: 0, left: 0, bottom: 20, right: 300, width: 300, height: 20 })
  dom.window.Range.prototype.getBoundingClientRect = rect
  dom.window.Range.prototype.getClientRects = () => [rect()]
  const originalFetch = globalThis.fetch, originalAct = globalThis.IS_REACT_ACT_ENVIRONMENT
  globalThis.IS_REACT_ACT_ENVIRONMENT = true
  const temp = await mkdtemp(fileURLToPath(new URL('./.diagram-workspace-', import.meta.url)))
  let root
  try {
    await build({ stdin: { contents: 'export {default} from "../src/components/DiagramWorkspace"; export {useModelViews} from "../src/modelViews"; export {default as App} from "../src/App"', resolveDir: fileURLToPath(new URL('.', import.meta.url)) }, outfile: `${temp}/DiagramWorkspace.mjs`, bundle: true, packages: 'external', format: 'esm', platform: 'node', jsx: 'automatic', loader: { '.css': 'empty' } })
    const { createElement, useState, act } = await import('react'), { createRoot } = await import('react-dom/client')
    const { default: DiagramWorkspace, useModelViews, App } = await import(pathToFileURL(`${temp}/DiagramWorkspace.mjs`).href)
    const config = { version: 2, views: [{ id: 'overview', title: 'System Overall', owner: '.', subject: 'SYS', presentation: true, width: 600, height: 400,
      boundaries: [{ id: 'zone', label: 'Zone', x: 20, y: 20, width: 500, height: 300 }],
      nodes: [{ element: 'A', parent: 'zone', x: 50, y: 80, width: 160, height: 80 }], edges: [] }] }
    let lastPreview, savedConfig
    globalThis.fetch = async (url, options = {}) => {
      if (options.method === 'POST') lastPreview = JSON.parse(options.body)
      if (options.method === 'PUT') { savedConfig = JSON.parse(options.body); return Response.json(savedConfig, {headers: {ETag: 'saved'}}) }
      if (url.includes('Empty.sysml')) return Response.json({ error: 'no shared views' }, { status: 404 })
      return options.method === 'POST' ? Response.json(sceneFor(JSON.parse(options.body))) : Response.json(config, { headers: { ETag: 'views-one' } })
    }
    const host = document.querySelector('#root'); root = createRoot(host)
    const file = { name: 'Model.sysml', content: 'package Test { part existing; }', revision: 'source-one', model: { elements: [{id: 'existing', shortName: 'EX', qname: 'Test::existing', name: 'Existing part', kind: 'part'}] } }
    let actions, loadedCatalog
    const settingsHost = document.createElement('div'); host.after(settingsHost)
    const receiveActions = value => { actions = value }
    function Harness({ model, settingsHost, epoch }) {
      const [view, setView] = useState(() => new URLSearchParams(location.search).get('view'))
      const catalog = useModelViews(model.name, false, epoch)
      loadedCatalog = catalog.data
      return createElement(DiagramWorkspace, {
        file: model, view, catalog: catalog.data, catalogError: catalog.error,
        onOpen: setView, onSelected: setView, onSaved: saved => catalog.publish(model.name, saved), onDirtyChange: () => {},
        onActions: receiveActions, settingsHost,
      }, navigation => createElement('div', { id: 'model-diagram' }, navigation))
    }
    const render = (model, key, target, epoch) => act(async () => root.render(createElement(Harness, { model, key, settingsHost: target, epoch })))
    const picker = () => host.querySelector('[aria-label="Diagram view"]')
    const choose = value => act(async () => {
      picker().value = value
      picker().dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    const pause = () => act(() => new Promise(resolve => setTimeout(resolve, 200)))
    const click = async (name, parent = host) => act(async () =>
      [...parent.querySelectorAll('button')].find(button => (button.getAttribute('aria-label') ?? button.textContent.trim()) === name).click())
    const diagramActions = () => host.querySelector('.diagram-toolbar [aria-label="Diagram actions"]').closest('details')
    const arrangementTrigger = () => host.querySelector('.diagram-toolbar [aria-label="Layout arrangement"]')
    const arrangementChoice = () => arrangementTrigger().parentElement.querySelector('button[aria-pressed="true"]').textContent.trim()
    const pickArrangement = async name => {
      const trigger = arrangementTrigger(), menu = trigger.parentElement
      await act(async () => trigger.click())
      assert.equal(menu.open, true)
      await click(name, menu)
      assert.equal(menu.open, false)
      assert.equal(document.activeElement, trigger)
      assert.equal(arrangementChoice(), name)
    }
    await render(file, 'first'); await pause()
    assert.ok(host.querySelector('#model-diagram'))
    assert.equal(picker().value, 'model')
    assert.equal([...picker().options].find(option => option.value === 'view:overview').textContent, 'System Overall')
    await choose('view:overview'); await pause()
    assert.equal(picker().value, 'view:overview')
    assert.ok(host.querySelector('[aria-label="Diagram viewport tools"]'))
    const initialCatalog = loadedCatalog
    const initialPreviewRequest = lastPreview
    await render(file, 'first', undefined, 1)
    await pause()
    assert.equal(loadedCatalog, initialCatalog, 'an unchanged view ETag keeps the original catalogue')
    assert.equal(lastPreview, initialPreviewRequest, 'rechecking an unchanged catalogue does not request another scene')
    const pan = host.querySelector('[aria-label="Pan diagram"]')
    await act(async () => pan.click())
    assert.equal(pan.getAttribute('aria-pressed'), 'true')
    assert.ok(host.querySelector('.diagram-canvas.pan-mode'))
    await act(async () => document.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'Escape', bubbles: true })))
    assert.equal(pan.getAttribute('aria-pressed'), 'false')
    {
      const actions = diagramActions()
      await act(async () => actions.querySelector('summary').click())
      await click('Layout properties', actions)
      await act(async () => host.querySelector('[data-view-key="zone"]').click())
    }
    await act(async () => { const choice = [...host.querySelectorAll('label')].find(l => l.firstChild?.textContent === 'Arrangement').querySelector('select'); choice.value = 'grid'; choice.dispatchEvent(new dom.window.Event('change', { bubbles: true })) })
    await pause()
    assert.equal(lastPreview.views[0].boundaries[0].layout.pattern, 'grid')
    await choose('model')
    assert.ok(host.querySelector('#model-diagram'))
    await choose('view:overview'); await pause()
    assert.equal(lastPreview.views[0].boundaries[0].layout, undefined)
    assert.equal(picker().value, 'view:overview')
    // A reused element changes only the view selection, preserving the accepted layout.
    const source = file.content
    await act(async () => actions.addElement('existing')); await pause()
    assert.equal(lastPreview.views[0].nodes.length, 2)
    assert.equal(lastPreview.views[0].nodes[0].x, 50)
    assert.equal(lastPreview.views[0].nodes[1].element, 'EX')
    assert.equal(file.content, source)
    await act(async () => actions.addElement('existing')); await pause()
    assert.equal(lastPreview.views[0].nodes.length, 2, 'reuse is idempotent')
    {
      const actions = diagramActions()
      await act(async () => actions.querySelector('summary').click())
      await click('Layout properties', actions)
      assert.equal(actions.open, false)
    }
    assert.equal(host.querySelector('input[type="color"]'), null, 'workspace layout cannot override model colours')
    await act(async () => {
      const target = host.querySelector('[aria-label="Settings target"]')
      target.value = ''
      target.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    const beforeSelecting = lastPreview.views[0].nodes.map(({ x, y }) => [x, y])
    await pickArrangement('Single row')
    await pause()
    assert.equal(lastPreview.views[0].layout.pattern, 'horizontal')
    assert.deepEqual(lastPreview.views[0].nodes.map(({ x, y }) => [x, y]), beforeSelecting)
    assert.equal(host.querySelector('.shared-settings [aria-label="Arrangement"]').value, 'horizontal')
    await click('Auto layout'); await pause()
    assert.notDeepEqual(lastPreview.views[0].nodes.map(({ x, y }) => [x, y]), beforeSelecting)
    await click('Save views'); await pause()
    assert.equal(savedConfig.views[0].layout.pattern, 'horizontal')
    assert.equal(file.content, source)
    // Settings are movable UI, not an extra diagram category; a portal keeps drafts intact.
    await render(file, 'first', settingsHost)
    await pause()
    assert.ok(settingsHost.querySelector('[aria-label="Layout properties"]'))

    dom.reconfigure({ url: 'http://localhost/?project=test&view=overview' })
    await render(file, 'deep-link'); await pause()
    assert.equal(picker().value, 'view:overview', 'existing view links remain supported')
    dom.reconfigure({ url: 'http://localhost/?project=test' })
    await render({ ...file, name: 'Empty.sysml' }, 'no-sidecar'); await pause()
    assert.ok(host.querySelector('#model-diagram'), 'models without custom views retain the automatic diagram')

    // Exercise routing and the discard guard through the actual application.
    dom.reconfigure({ url: 'http://localhost/?project=test&file=Model.sysml&view=overview' })
    Object.defineProperty(globalThis, 'localStorage', { configurable: true, value: dom.window.localStorage })
    const appSource = 'package Test {\n  part existing {\n\n    part inner;\n  }\n}'
    const partName = appSource.indexOf('existing')
    const partStart = appSource.indexOf('part existing')
    const partEnd = appSource.indexOf('}') + 1
    const innerStart = appSource.indexOf('part inner')
    const declarations = {
      pkg: { start: 0, end: appSource.length },
      existing: { start: partStart, end: partEnd },
      inner: { start: innerStart, end: appSource.indexOf(';') + 1 },
    }
    const appConfig = structuredClone(config)
    appConfig.views[0].nodes[0].element = 'existing'
    appConfig.views.push(
      { ...appConfig.views[0], id: 'logical', title: 'Subsystem | Logical design', owner: 'subsystem', subject: 'EX',
        nodes: [{ element: 'inner', x: 70, y: 90, width: 160, height: 80 }], boundaries: [] },
      { ...appConfig.views[0], id: 'solution', title: 'Subsystem | Solution design', owner: 'subsystem/solution', subject: 'Test::existing',
        nodes: [{ element: 'inner', x: 100, y: 90, width: 160, height: 80 }], boundaries: [] },
    )
    const { EditorView } = await import('@codemirror/view')
    const appElements = [{ id: 'root', kind: 'root', name: 'Model', qname: 'Model' },
      { id: 'pkg', kind: 'package', name: 'Test', qname: 'Test', children: ['existing'], parentId: 'root' },
      { id: 'requirement', name: 'Mission requirement', qname: 'Test::req', shortName: 'REQ', parentId: 'pkg', kind: 'requirement' },
      { ...file.model.elements[0], parentId: 'pkg', children: ['inner'] },
      { id: 'inner', name: 'Inner part', qname: 'Test::existing::inner', kind: 'part', parentId: 'existing' }].map(element => ({
      ...element, isDef: false, line: 1, col: 1, spans: { bodyOpen: -1, bodyClose: -1, name: element.id === 'existing' ? { start: partName, end: partName + 8 } : { start: 0, end: 0 },
        type: { start: 0, end: 0 },
        decl: declarations[element.id] ?? { start: 0, end: 0 } },
    }))
    const appFile = { ...file, content: appSource, diagnostics: [], model: { ...file.model, rootId: 'root', rootName: 'Model',
      elements: appElements, diagnostics: [], imports: [] } }
    const otherFile = { ...appFile, name: 'Other.sysml', revision: 'source-other' }
    const layoutByFile = new Map()
    let palette = { keywords: [
      { keyword: 'part', default: '#e2edf0', fill: '#e2edf0', stroke: '#4e7186' },
      { keyword: 'requirement', default: '#e8e4f3', fill: '#e8e4f3', stroke: '#7a6089' },
    ],
      colours: {}, revision: 'palette-one' }
    const previews = new Map()
    let publishedViews = appConfig
    let publishedViewTag = 'views-one'
    let conditionalViewReads = 0
    let savedSceneReads = 0
    let layoutDraftReads = 0
    let modelReads = 0
    globalThis.fetch = async (input, options = {}) => {
      const url = new URL(input, location.href)
      const path = url.pathname
      const draftPalette = options.headers?.['SkyView-Preview-Palette']
      if (path === '/api/about') return Response.json({ mode: 'single-user', account: 'local', build: {
        version: 'v0.2.0', tag: 'v0.2.0', official: true, repository: 'https://github.com/Rexus/SkyView',
      } })
      if (path.endsWith('/views/preview') && options.method === 'POST') {
        savedSceneReads++
        previews.set('saved', draftPalette ? JSON.parse(draftPalette).colours : null)
        lastPreview = JSON.parse(options.body)
        const scene = sceneFor(lastPreview, url.searchParams.get('view'))
        for (const node of scene.nodes) {
          if (node.key === 'REQ') node.elementId = 'requirement'
        }
        return Response.json(scene)
      }
      if (path.endsWith('/Other.sysml/views')) return Response.json({ error: 'no shared views' }, { status: 404 })
      if (path.endsWith('/view-draft') && options.method === 'PUT') return new Response(null, { status: 204, headers: { ETag: 'draft-one' } })
      if (path.endsWith('/view-draft') && options.method === 'DELETE') return new Response(null, { status: 204 })
      if (path.endsWith('/view-draft')) layoutDraftReads++
      if (path.endsWith('/views') && options.method === 'PUT') return Response.json(JSON.parse(options.body), { headers: { ETag: 'views-two' } })
      if (path.endsWith('/views')) {
        const tag = options.headers?.['If-None-Match']
        const headers = { ETag: publishedViewTag }
        if (tag) {
          conditionalViewReads++
          if (tag === publishedViewTag) return new Response(null, { status: 304, headers })
        }
        return Response.json(publishedViews, { headers })
      }
      if (path.endsWith('/validate')) return Response.json({ diagnostics: [] })
      if (path.endsWith('/palette')) {
        if (options.method === 'PUT') {
          assert.equal(options.headers['If-Match'], palette.revision)
          palette = { ...palette, colours: JSON.parse(options.body).colours, revision: 'palette-two' }
        }
        return Response.json(palette)
      }
      if (path.endsWith('/layout')) {
        const model = path.split('/').at(-2)
        const layout = layoutByFile.get(model) ?? {}
        if (options.method === 'PATCH') {
          const { scope, arrangement } = JSON.parse(options.body)
          layoutByFile.set(model, { ...layout, arrangements: { ...layout.arrangements, [scope]: arrangement } })
          return new Response(null, { status: 204 })
        }
        if (options.method === 'PUT') {
          layoutByFile.set(model, { ...JSON.parse(options.body), arrangements: layout.arrangements })
          return new Response(null, { status: 204 })
        }
        return Response.json(layout)
      }
      if (path.endsWith('/diagram/nodes')) {
        previews.set('model', draftPalette ? JSON.parse(draftPalette).colours : null)
        return Response.json(Object.fromEntries(appElements.filter(element => element.kind !== 'root').map(({ id }) => [id, {
          key: id, elementId: id, width: 160, height: 80, ports: [], svg: '<svg />',
        }])))
      }
      if (path.endsWith('/files')) return Response.json({
        files: [{name: otherFile.name}, {name: appFile.name}],
        defaultView: { file: appFile.name, id: 'logical' },
      })
      if (path.endsWith('/' + otherFile.name)) return Response.json(otherFile)
      if (path.endsWith('/' + appFile.name)) {
        if (options.method === 'HEAD') return new Response(null, { headers: { 'SkyView-Source-Revision': appFile.revision } })
        modelReads++
        return Response.json(appFile)
      }
      if (path === '/api/projects') return Response.json({ projects: [] })
      if (path === '/api/examples') return Response.json({ examples: [] })
      return Response.json({ error: 'Unavailable' }, { status: 404 })
    }
    await act(async () => root.render(createElement(App)))
    await pause()
    assert.equal(picker().value, 'view:overview')
    const tabStrip = () => host.querySelector('[aria-label="Open model tabs"]')
    const preview = () => tabStrip()?.querySelector('[data-preview="true"] .diagram-tab-open')
    assert.equal(preview().textContent.trim(), 'System Overall', 'a diagram deep link opens a visible preview')
    const focus = async () => {
      await act(async () => dom.window.dispatchEvent(new dom.window.Event('focus')))
      await pause()
    }
    const initialReads = [savedSceneReads, layoutDraftReads, modelReads]
    assert.equal(conditionalViewReads, 0, 'opening the model uses its original catalogue load')
    await focus()
    assert.equal(conditionalViewReads, 1)
    assert.deepEqual([savedSceneReads, layoutDraftReads, modelReads], initialReads,
      'matching the saved catalogue does not request another drawing, model or draft')
    publishedViews = structuredClone(appConfig)
    publishedViews.views[0].title = 'Externally updated overview'
    publishedViews.views[0].nodes[0].x += 30
    publishedViewTag = 'views-external'
    await focus()
    assert.equal(picker().value, 'view:overview')
    assert.equal(preview().textContent.trim(), 'Externally updated overview')
    assert.equal(lastPreview.views[0].nodes[0].x, publishedViews.views[0].nodes[0].x)
    assert.deepEqual([savedSceneReads, layoutDraftReads, modelReads], [initialReads[0] + 1, ...initialReads.slice(1)])
    publishedViews = appConfig
    publishedViewTag = 'views-restored'
    await focus()
    assert.equal(preview().textContent.trim(), 'System Overall')
    const projectView = title => [...host.querySelectorAll('.project-tree button')].find(button => button.textContent.trim() === title)
    const projectTab = async entry => {
      await act(async () => entry.dispatchEvent(new dom.window.MouseEvent('contextmenu', {
        bubbles: true, cancelable: true, clientX: 100, clientY: 90,
      })))
      const file = entry.classList.contains('project-file')
      const menu = document.querySelector(file ? '[aria-label="File actions"]' : '[aria-label="Project diagram actions"]')
      const open = menu.querySelector('button')
      assert.equal(open.textContent, 'Open in new tab')
      await act(async () => open.click())
      await pause()
    }
    await act(async () => projectView('Subsystem | Solution design').click()); await pause()
    assert.equal(picker().value, 'view:solution')
    assert.equal(tabStrip().querySelectorAll('.diagram-tab').length, 1, 'single clicks reuse the preview slot')
    assert.equal(preview().textContent.trim(), 'Subsystem | Solution design')
    await choose('view:overview'); await pause()
    assert.equal(preview().textContent.trim(), 'System Overall', 'the diagram picker reuses the preview')
    await projectTab(projectView('System Overall'))
    assert.equal(tabStrip().querySelectorAll('.diagram-tab').length, 1)
    assert.equal(preview(), null, 'Open in new tab keeps the existing preview')
    assert.ok(host.querySelector('.diagram-scope-frame'))
    assert.ok(host.querySelector('.topbar #active-workspace'))
    assert.deepEqual([...host.querySelectorAll('.workspace-picker .action-menu summary')].map(menu => menu.getAttribute('aria-label')),
      ['Workspace actions'], 'the workspace picker keeps its own actions')
    const search = host.querySelector('.topbar [aria-label="Search"]')
    const issues = search.nextElementSibling
    assert.equal(issues?.querySelector('summary')?.getAttribute('aria-label'), 'Issues',
      'model diagnostics sit immediately to the right of search')
    assert.equal(issues?.nextElementSibling?.querySelector('summary')?.getAttribute('aria-label'), 'Notices',
      'release notices have their own menu')
    assert.equal(issues?.nextElementSibling?.querySelector('a')?.href, 'https://github.com/Rexus/SkyView/releases/tag/v0.2.0')
    assert.doesNotMatch(host.querySelector('.topbar').textContent, /Model\.sysml/)
    const modelMenu = host.querySelector('.project-tree [aria-label="Model actions"]')
    await act(async () => modelMenu.click())
    await click('New model')
    assert.match(host.querySelector('[role="dialog"]').textContent, /New model/)
    await click('Cancel')
    await click('Split')
    assert.ok(host.querySelector('.split-panes .source-pane'))
    assert.ok(host.querySelector('.split-panes .diagram-pane'))
    const historyBesideHelp = () => {
      const help = host.querySelector('.source-toolbar').lastElementChild
      assert.equal(help.querySelector('button').getAttribute('aria-label'), 'Help for Code')
      const history = help.previousElementSibling
      return history.querySelector('button')
    }
    assert.equal(historyBesideHelp()?.getAttribute('aria-label'), 'History', 'Split has saved versions beside Code help')
    assert.equal(historyBesideHelp()?.textContent.trim(), '')
    assert.equal(host.querySelectorAll('#properties-toggle').length, 1, 'Split has one Properties tool')
    assert.ok(host.querySelector('.diagram-toolbar #properties-toggle .lucide-list'))
    const sidebar = host.querySelector('#workbench-sidebar')
    const toggle = host.querySelector('#sidebar-toggle')
    const viewbar = host.querySelector('.viewbar')
    assert.deepEqual([...viewbar.querySelectorAll('.tab')].map(button => button.textContent.trim()),
      ['Diagram', 'Split', 'Code', 'Grid', 'Requirements'])
    assert.equal(host.querySelector('.workbench-tabs button:last-child').textContent.trim(), 'Settings')
    assert.ok(tabStrip() && !tabStrip().closest('.model-panes'), 'the tabs sit above both Split panes')
    assert.ok(viewbar.firstElementChild === toggle, 'the sidebar toggle starts the view toolbar')
    assert.equal(toggle.nextElementSibling?.textContent.trim(), 'Diagram')
    assert.equal(viewbar.querySelector('[aria-label="Edit history"]'), null)
    const splitCanvas = host.querySelector('.split-panes .diagram-canvas')
    assert.equal(splitCanvas.querySelector('[aria-label="Edit history"]'), null)
    const toolbar = host.querySelector('.split-panes .diagram-toolbar')
    assert.deepEqual([...toolbar.lastElementChild.querySelectorAll('button.context-help-button, summary')]
      .map(control => control.getAttribute('aria-label')), ['Help for Diagram', 'Diagram actions'])
    assert.equal(toolbar.querySelector('.diagram-auto-layout .context-help'), null)
    assert.equal(toolbar.querySelector('.diagram-auto-layout > button').getAttribute('aria-description'),
      'Arrange movable boxes using the selected layout')
    assert.equal(toolbar.querySelector('.arrangement-menu .action-menu-items > :last-child button').textContent.trim(),
      'Auto layout help')
    const commands = toolbar.querySelectorAll('.diagram-picker > button, .view-history > button, .diagram-commands > button, .diagram-commands summary, .diagram-auto-layout > button, .toolbar-end-actions > details > summary')
    assert.deepEqual([...commands].map(button => button.getAttribute('aria-label')),
      ['New saved view', 'Undo', 'Redo', 'Reset to last save', 'Save views', 'Auto layout', 'Layout arrangement', 'Element properties', 'Add model element', 'View content', 'Diagram actions'])
    assert.ok(toolbar.querySelector('[aria-label="Save views"]').disabled, 'clean saved views keep an inactive Save button')
    const map = () => host.querySelector('.diagram-canvas [aria-label="Overview map"]')
    assert.equal(map().getAttribute('aria-pressed'), 'true')
    assert.ok(splitCanvas.querySelector('.react-flow__minimap'))
    await click('Overview map', splitCanvas)
    assert.equal(map().getAttribute('aria-pressed'), 'false')
    assert.equal(splitCanvas.querySelector('.react-flow__minimap'), null)
    assert.equal(host.querySelector('.topbar #sidebar-toggle'), null)
    const code = host.querySelector('.cm-editor')
    await act(async () => toggle.click())
    assert.equal(sidebar.hasAttribute('inert'), true)
    assert.equal(toggle.getAttribute('aria-expanded'), 'false')
    assert.equal(localStorage.getItem('skyview-sidebar-visible'), 'false')
    assert.ok(host.querySelector('#active-workspace'), 'the workspace picker stays in the header')
    const shortcut = new dom.window.KeyboardEvent('keydown', {
      key: 'b', ctrlKey: true, bubbles: true, cancelable: true,
    })
    await act(async () => code.querySelector('.cm-content').dispatchEvent(shortcut))
    assert.equal(shortcut.defaultPrevented, true)
    assert.equal(sidebar.hasAttribute('inert'), false)
    assert.equal(host.querySelector('.cm-editor'), code, 'reopening the sidebar preserves the editor')
    assert.equal(picker().value, 'view:overview')
    const separator = host.querySelector('[role="separator"]')
    await act(async () => separator.dispatchEvent(new dom.window.KeyboardEvent('keydown', { key: 'ArrowRight', bubbles: true })))
    assert.equal(separator.getAttribute('aria-valuenow'), '52')
    const box = () => host.querySelector('.native-diagram-node[data-native-id="existing"]')
    const diagramTab = name => [...host.querySelectorAll('.diagram-tab-open')].find(button => button.textContent.trim() === name)
    await click('Pan diagram', splitCanvas)
    await click('Zoom out', splitCanvas); await pause()
    const zoom = () => Number(splitCanvas.querySelector('.react-flow__viewport').style.transform.match(/scale\(([^)]+)\)/)[1])
    const beforeDoubleClick = zoom()
    await act(async () => box().dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true })))
    await pause()
    assert.equal(picker().value, 'view:overview', 'double-click in pan mode stays on the current diagram')
    assert.equal(zoom(), beforeDoubleClick, 'double-clicking a card does not zoom in pan mode')
    const pane = splitCanvas.querySelector('.react-flow__pane')
    await act(async () => pane.dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true, clientX: 200, clientY: 180 })))
    await pause()
    assert.ok(zoom() > beforeDoubleClick, 'double-clicking empty canvas zooms in pan mode')
    await click('Select elements', splitCanvas)
    const beforeSelectZoom = zoom()
    await act(async () => pane.dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true, shiftKey: true, clientX: 200, clientY: 180 })))
    await pause()
    assert.ok(zoom() < beforeSelectZoom, 'double-clicking empty canvas zooms in select mode too')
    await act(async () => box().dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true })))
    await pause()
    assert.equal(picker().value, 'view:logical', 'double-click follows the subject to its overview')
    assert.equal(map().getAttribute('aria-pressed'), 'false', 'opening another diagram keeps the map hidden')
    assert.ok(host.querySelector('[data-native-id="inner"]'), 'the clicked route shows the subsystem’s own contents')
    assert.equal(diagramTab('Subsystem | Logical design').getAttribute('aria-current'), 'page')
    assert.ok(diagramTab('System Overall'), 'the previous diagram stays open')
    await act(async () => diagramTab('System Overall').click()); await pause()
    await click('Diagram')
    const properties = () => [...host.querySelectorAll('.inspector[aria-label="Element properties"]')]
      .filter(inspector => !inspector.closest('[hidden], [inert]'))
    const treePackage = () => host.querySelector('.tree-row[title="Test"]')
    const propertiesTab = () => host.querySelector('#navigator-properties')
    const markedRows = () => [...host.querySelectorAll('.elements-panel .tree-row[aria-description="Shown in the current diagram"]')]
      .map(row => row.title)
    await click('Model')
    assert.deepEqual(markedRows(), ['Test::existing'], 'only elements in the saved diagram are marked')
    const branchMarker = () => treePackage().querySelector('.tree-contains-in-view')
    assert.equal(branchMarker(), null, 'the expanded branch shows its descendant markers')
    await click('Collapse Test', treePackage())
    assert.equal(branchMarker().title, 'Contains elements shown in the current diagram')
    assert.equal(treePackage().querySelector('.tree-in-view'), null, 'the package is outside the saved diagram')
    await click('Expand Test', treePackage())
    assert.equal(branchMarker(), null)
    assert.deepEqual(markedRows(), ['Test::existing'])
    await act(async () => treePackage().click())
    assert.equal(properties().length, 0, 'selecting from the tree keeps the navigator on Elements')
    await click('Add element', host.querySelector('.elements-panel'))
    const addDialog = host.querySelector('[role="dialog"]')
    assert.match(addDialog.textContent, /Add element/)
    assert.equal(addDialog.querySelector('select').value, 'pkg', 'the tree prefills the selected SysML owner')
    await click('Cancel', addDialog)
    assert.equal(host.querySelector('.viewbar #properties-toggle'), null)
    await click('Element properties', host.querySelector('.diagram-toolbar'))
    assert.equal(propertiesTab().getAttribute('aria-pressed'), 'true')
    assert.equal(properties()[0].closest('.workbench-panel')?.id, 'properties-panel')
    assert.equal(sidebar.querySelector('.elements-panel').hidden, true, 'Properties gets the whole panel')
    assert.equal(properties()[0].dataset.placement, 'left')
    await act(async () => box().click())
    const highlighted = () => [...host.querySelectorAll('.cm-line.cm-linked-declaration')].map(line => line.textContent)
    const declarationLines = appSource.slice(appSource.lastIndexOf('\n', partStart) + 1, partEnd).split('\n')
    assert.equal(properties().length, 1)
    await click('Code', viewbar)
    assert.equal(historyBesideHelp()?.getAttribute('aria-label'), 'History', 'Code puts History beside Help too')
    assert.deepEqual(highlighted(), declarationLines, 'Code shades only the declaration lines, including blank lines')
    assert.equal(properties().length, 0, 'the source pane starts with properties closed')
    const editor = EditorView.findFromDOM(host.querySelector('.cm-editor'))
    assert.equal(editor.state.selection.main.head, partName)
    assert.equal(editor.state.selection.main.empty, true)
    await act(async () => editor.dispatch({ selection: { anchor: innerStart } }))
    assert.equal(properties().length, 0, 'caret movement never opens the source inspector')
    await click('Element properties', host.querySelector('.source-toolbar'))
    assert.match(properties()[0].querySelector('h3').textContent, /Inner part/)
    await act(async () => editor.dispatch({ selection: { anchor: partName } }))
    assert.match(properties()[0].querySelector('h3').textContent, /Existing part/)
    await click('Close properties')
    await click('Split'); await pause()
    assert.equal(properties().length, 0, 'entering Split after moving the source caret keeps properties closed')
    const fold = () => host.querySelector('.cm-foldGutter [title="Fold line"]')
    assert.ok(fold())
    await act(async () => fold().click())
    assert.equal(host.querySelectorAll('.cm-foldPlaceholder').length, 1)
    await act(async () => box().click())
    assert.equal(host.querySelectorAll('.cm-foldPlaceholder').length, 0, 'diagram selection reveals a folded declaration')
    assert.deepEqual(highlighted(), declarationLines)
    await click('Properties')
    await click('Close properties')
    await act(async () => editor.dispatch({ selection: { anchor: 0 } }))
    await act(async () => editor.dispatch({ selection: { anchor: partName } }))
    assert.ok(box().classList.contains('selected'))
    assert.equal(properties().length, 0, 'caret movement in Split keeps the inspector closed')
    await act(async () => editor.dispatch({ changes: { from: editor.state.doc.length, insert: '\n// draft' } }))
    assert.equal(host.querySelectorAll('.source-editor .cm-source-change--added').length, 1)
    const readsWithDraft = conditionalViewReads
    await focus()
    assert.equal(conditionalViewReads, readsWithDraft, 'focus skips the saved catalogue during a source draft')
    assert.match(editor.state.doc.toString(), /draft/)
    assert.ok(host.querySelector('.viewbar [aria-description="Unsaved source edits"] .unsaved-dot'))
    assert.ok(host.querySelector('.project-file [aria-label="Unsaved source edits"].unsaved-dot'))
    await choose('model')
    assert.equal(tabStrip().querySelectorAll('.diagram-tab').length, 3, 'browsing adds one preview alongside kept tabs')
    const sharedTabs = tabStrip()
    assert.equal(host.querySelector('[role="dialog"]'), null)
    assert.equal(EditorView.findFromDOM(host.querySelector('.cm-editor')), editor)
    assert.match(editor.state.doc.toString(), /draft/)
    await click('Code', viewbar)
    assert.equal(tabStrip(), sharedTabs, 'Code and Split use the same tab strip')
    assert.equal(EditorView.findFromDOM(host.querySelector('.cm-editor')), editor)
    assert.match(editor.state.doc.toString(), /draft/)
    await click('Split')
    await choose('view:overview'); await pause()
    assert.match(editor.state.doc.toString(), /draft/)
    await click('Revert', host.querySelector('.source-toolbar'))
    await pause()
    assert.equal(host.querySelectorAll('.source-editor .cm-source-change').length, 0)
    assert.equal(host.querySelectorAll('.viewbar [aria-description="Unsaved source edits"]').length, 0)
    await click('Model')
    const requirement = [...host.querySelectorAll('.tree-row[draggable="true"]')].find(row => row.textContent.includes('Mission requirement'))
    assert.ok(requirement)
    assert.ok(!markedRows().includes(requirement.title))
    const data = new Map()
    const transfer = {
      get types() { return [...data.keys()] },
      setData(kind, text) { data.set(kind, text) },
      getData(kind) { return data.get(kind) ?? '' },
    }
    const drag = (type, target) => {
      const event = new dom.window.MouseEvent(type, { bubbles: true, cancelable: true, clientX: 690, clientY: 120 })
      Object.defineProperty(event, 'dataTransfer', { value: transfer })
      return target.dispatchEvent(event)
    }
    await act(async () => drag('dragstart', requirement))
    const canvas = host.querySelector('.diagram-pane .diagram-canvas')
    await act(async () => {
      assert.equal(drag('dragover', canvas), false)
      assert.equal(drag('drop', canvas), false)
    })
    await pause()
    assert.ok(lastPreview.views[0].nodes.some(node => node.element === 'REQ'))
    assert.ok(host.querySelector('[data-view-key="REQ"]'))
    assert.ok(markedRows().includes(requirement.title), 'placing a model element immediately marks its row')
    assert.equal(editor.state.doc.toString(), appSource)
    const readsWithLayout = conditionalViewReads
    await focus()
    assert.equal(conditionalViewReads, readsWithLayout, 'focus skips the saved catalogue during a layout draft')
    assert.ok(host.querySelector('[data-view-key="REQ"]'))
    await click('Reset to last save')
    await pause()
    assert.ok(!lastPreview.views[0].nodes.some(node => node.element === 'REQ'))
    assert.ok(!markedRows().includes(requirement.title), 'reset removes the marker with the card')
    await click('Undo', host.querySelector('.diagram-pane'))
    await pause()
    assert.ok(lastPreview.views[0].nodes.some(node => node.element === 'REQ'), 'Undo restores the reset view')
    await click('Redo', host.querySelector('.diagram-pane'))
    await pause()
    assert.ok(!lastPreview.views[0].nodes.some(node => node.element === 'REQ'), 'Redo restores the saved view again')
    await act(async () => diagramTab('Subsystem | Logical design').click()); await pause()
    await act(async () => diagramTab('System Overall').click()); await pause()
    await click('Undo', host.querySelector('.diagram-pane')); await pause()
    assert.ok(lastPreview.views[0].nodes.some(node => node.element === 'REQ'), 'Undo history survives switching to another saved diagram')
    await click('Redo', host.querySelector('.diagram-pane')); await pause()
    assert.ok(!lastPreview.views[0].nodes.some(node => node.element === 'REQ'))
    await act(async () => toggle.click())
    assert.equal(sidebar.hasAttribute('inert'), true)
    {
      const actions = diagramActions()
      await act(async () => actions.querySelector('summary').click())
      await click('Layout properties', actions)
      assert.equal(actions.open, false)
    }
    assert.equal(sidebar.hasAttribute('inert'), false, 'a diagram settings action reveals its panel')
    assert.ok(host.querySelector('.layout-settings-host [aria-label="Layout properties"]'))
    const arrangement = host.querySelector('.layout-settings-host [aria-label="Settings target"]').parentElement.parentElement
    const layout = [...arrangement.querySelectorAll('label')].find(label => label.firstChild?.textContent === 'Arrangement').querySelector('select')
    await act(async () => {
      layout.value = 'horizontal'
      layout.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    const dirty = name => diagramTab(name)?.getAttribute('aria-label').includes('unsaved changes')
    assert.equal(dirty('System Overall'), true)
    assert.ok(diagramTab('System Overall').querySelector('.unsaved-dot'))
    assert.ok(host.querySelector('.diagram-picker .unsaved-dot'))
    await act(async () => diagramTab('Subsystem | Logical design').click()); await pause()
    assert.equal(host.querySelector('[role="dialog"]'), null)
    assert.equal(dirty('System Overall'), true, 'opening a related diagram preserves the layout draft')
    {
      const actions = diagramActions()
      await act(async () => actions.querySelector('summary').click())
      await click('Layout properties', actions)
      assert.equal(actions.open, false)
    }
    const logicalArrangement = [...host.querySelectorAll('.layout-settings-host label')].find(label => label.firstChild?.textContent === 'Arrangement').querySelector('select')
    await act(async () => {
      logicalArrangement.value = 'vertical'
      logicalArrangement.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    assert.equal(dirty('Subsystem | Logical design'), true)
    await click('Projects')
    const otherModel = () => host.querySelector('.project-file[title="Other.sysml"]')
    await act(async () => otherModel().click()); await pause()
    assert.equal(preview().textContent.trim(), 'Other.sysml')
    assert.match(preview().querySelector('svg').getAttribute('class'), /lucide-file-code/)
    assert.match(diagramTab('System Overall').querySelector('svg').getAttribute('class'), /lucide-network/)
    assert.equal(picker().value, 'model')
    await projectTab(otherModel())
    assert.equal(diagramTab('Other.sysml').getAttribute('aria-current'), 'page')
    assert.equal(dirty('System Overall'), true, 'drafts survive opening another source file')
    await act(async () => diagramTab('Subsystem | Logical design').click()); await pause()
    const menu = async name => act(async () => diagramTab(name).dispatchEvent(new dom.window.MouseEvent('contextmenu', {
      bubbles: true, cancelable: true, clientX: 225, clientY: 55,
    })))
    const chooseAction = async name => act(async () => [...document.querySelectorAll('.diagram-tab-menu button')].find(button => button.textContent === name).click())
    const confirmations = []
    let accept = false
    dom.window.confirm = message => { confirmations.push(message); return accept }
    await menu('System Overall'); await chooseAction('Close')
    assert.equal(dirty('System Overall'), true, 'cancel keeps the tab and draft')
    assert.match(confirmations.at(-1), /Discard unsaved diagram changes/)
    accept = true
    await menu('System Overall'); await chooseAction('Close')
    assert.equal(diagramTab('System Overall'), undefined)
    assert.equal(dirty('Subsystem | Logical design'), true, 'closing one view leaves the other draft intact')
    await choose('view:overview'); await pause()
    assert.equal(preview().textContent.trim(), 'System Overall', 'reopening through the picker uses the preview')
    assert.equal(picker().selectedOptions[0].textContent, 'System Overall', 'reopening restores the saved layout')
    await click('Save views')
    assert.equal(dirty('Subsystem | Logical design'), false, 'saving clears the indicator across the file’s tabs')
    await act(async () => diagramTab('Subsystem | Logical design').click()); await pause()
    await menu('Subsystem | Logical design'); await chooseAction('Close all')
    assert.equal(tabStrip(), null)
    assert.equal(picker().value, 'closed')
    await choose('model')
    assert.equal(picker().value, 'model')
    assert.equal(new URLSearchParams(location.search).has('view'), false)
    const setModelControl = (label, value) => act(async () => {
      const select = host.querySelector(`.model-diagram-toolbar [aria-label="${label}"]`)
      select.value = value
      select.dispatchEvent(new dom.window.Event('change', { bubbles: true }))
    })
    const modelScope = () => host.querySelector('.model-diagram-toolbar [aria-label="Model scope"]').value
    await setModelControl('Model scope', 'pkg')
    await setModelControl('Diagram projection', 'containment')
    await pause()
    const cardY = id => Number(host.querySelector(`.diagram-pane .react-flow__node[data-id="${id}"]`)
      .style.transform.match(/,\s*(-?[\d.]+)px\)/)?.[1])
    const before = [cardY('pkg'), cardY('existing')]
    assert.equal(host.querySelector('.model-diagram-toolbar select[aria-label="Arrangement"]'), null)
    await pickArrangement('Bottom to top')
    assert.deepEqual([cardY('pkg'), cardY('existing')], before, 'the picker waits for Auto layout')
    await click('Auto layout', host.querySelector('.model-diagram-toolbar'))
    await pause()
    assert.ok(cardY('existing') < cardY('pkg'), 'Bottom to top moves the contained part above its parent')
    await setModelControl('Diagram projection', 'interconnection')
    assert.equal(arrangementChoice(), 'Bottom to top', 'both projections use the same scope preference')
    await setModelControl('Model scope', 'existing')
    assert.equal(arrangementChoice(), 'Automatic (compact)', 'other scopes keep their own choices')
    await pickArrangement('Grid')
    await click('Auto layout', host.querySelector('.model-diagram-toolbar'))
    await setModelControl('Model scope', 'pkg')
    assert.equal(arrangementChoice(), 'Bottom to top')
    assert.equal(picker().value, 'model')
    assert.ok(markedRows().includes('Test::existing'), 'the automatic diagram also marks its visible cards')
    assert.equal(host.querySelector('.workbench-tabs [aria-label="Grid"]'), null)
    await click('Grid')
    assert.ok(host.querySelector('.viewbar .tab.active').textContent.includes('Grid'))
    assert.ok(host.querySelector('table.grid'))
    const gridTools = host.querySelector('[aria-label="Grid controls"]')
    assert.ok(gridTools.querySelector('[aria-label="Edit history"]'))
    assert.deepEqual([...gridTools.children].filter(child => !child.classList.contains('grow')).map(child =>
      child.getAttribute('aria-label') ?? (child.querySelector('input')?.getAttribute('aria-label') || child.textContent.trim())),
      ['Edit history', 'Add element', 'Add connection', 'Add satisfaction link', 'Element properties', 'Search model grid', 'Filter by element kind', '4 of 4'])
    assert.ok([...gridTools.querySelectorAll(':scope > button')].every(button => !button.textContent.trim() && button.dataset.tip))
    assert.deepEqual(markedRows(), [], 'Grid clears the active diagram markers')
    await click('Projects')
    assert.ok(host.querySelector('table.grid'), 'changing navigator panels keeps the main view')
    await click('Diagram')
    assert.equal(picker().value, 'model')
    await pause()
    assert.equal(modelScope(), 'pkg', 'returning from Grid restores the last model scope')
    assert.equal(arrangementChoice(), 'Bottom to top')
    await setModelControl('Model scope', 'existing')
    await choose('view:overview'); await pause()
    await choose('model'); await pause()
    assert.equal(modelScope(), 'existing', 'returning from a saved view restores the last model scope')
    assert.equal(arrangementChoice(), 'Grid')
    layoutByFile.set(otherFile.name, { notes: {
      rootNote: { id: 'rootNote', targetId: 'root', text: 'Overall note', x: 290, y: 50 },
    } })
    await act(async () => projectView('Other.sysml').click()); await pause()
    assert.equal(modelScope(), 'pkg', 'another file opens its own package regardless of the previous scope')
    await setModelControl('Model scope', 'root')
    await setModelControl('Diagram projection', 'containment')
    await pause()
    const entireModel = host.querySelector('.diagram-pane')
    assert.ok(entireModel.querySelector('.react-flow__node[data-id="pkg"]'), 'whole-model containment shows the top-level package')
    assert.ok(entireModel.querySelector('.react-flow__node[data-id="existing"]'), 'whole-model containment shows members of the sole package')
    assert.equal(entireModel.querySelector('.react-flow__node[data-id="root"], .native-node-loading'), null,
      'the whole-model scope has no synthetic card waiting for a glyph')
    assert.equal(entireModel.querySelector('.react-flow__edge[data-id="contain-pkg"]'), null,
      'whole-model containment has no edge from the synthetic root')
    assert.equal(entireModel.querySelector('.react-flow__node[data-id="rootNote"] textarea')?.value, 'Overall note',
      'notes previously anchored to the root remain visible as scope notes')
    await act(async () => projectView('Model.sysml').click()); await pause()
    assert.equal(modelScope(), 'existing', 'reopening the model restores its own scope')
    await setModelControl('Model scope', 'pkg')
    assert.equal(arrangementChoice(), 'Bottom to top')
    await click('Split', host.querySelector('.viewbar'))
    await setModelControl('Diagram projection', 'containment')
    await pause()
    const card = id => host.querySelector(`.diagram-pane .react-flow__node[data-id="${id}"]`)
    const position = id => card(id).style.transform
    const historyButton = action => host.querySelector(`.model-diagram-toolbar button[aria-label="${action}"]`)
    const mouse = (node, type, x, y) => act(async () => {
      node.dispatchEvent(new dom.window.MouseEvent(type, {
        view: dom.window, bubbles: true, cancelable: true, altKey: true, buttons: type === 'mouseup' ? 0 : 1,
        clientX: x, clientY: y,
      }))
    })
    const moveBox = async (id, x, y) => {
      await mouse(card(id), 'mousedown', 120, 180)
      await mouse(dom.window, 'mousemove', 120 + x / 4, 180 + y / 4)
      await mouse(dom.window, 'mousemove', 120 + x, 180 + y)
      await mouse(dom.window, 'mouseup', 120 + x, 180 + y)
      await pause()
    }
    const originalPlacement = position('existing')
    const neighborPlacement = position('pkg')
    assert.equal(historyButton('Undo').disabled, true)
    await moveBox('existing', 48, 32)
    const changedPlacement = position('existing')
    assert.notEqual(changedPlacement, originalPlacement)
    assert.equal(historyButton('Undo').disabled, false)
    const persisted = () => layoutByFile.get(appFile.name).scopes.pkg.containment.existing
    const moved = { ...persisted() }
    await click('Code', host.querySelector('.viewbar'))
    await click('Split', host.querySelector('.viewbar'))
    await pause()
    assert.equal(position('existing'), changedPlacement, 'moving between panels preserves the placement')
    await setModelControl('Diagram projection', 'interconnection')
    assert.equal(historyButton('Undo').disabled, true, 'history is scoped to the projection')
    await setModelControl('Diagram projection', 'containment')
    await act(async () => historyButton('Undo').click())
    assert.equal(position('existing'), originalPlacement)
    assert.equal(position('pkg'), neighborPlacement)
    assert.notDeepEqual(persisted(), moved, 'Undo also saves the restored placement')
    assert.equal(historyButton('Redo').disabled, false)
    await act(async () => historyButton('Redo').click())
    assert.equal(position('existing'), changedPlacement)
    assert.deepEqual(persisted(), moved)
    await act(async () => historyButton('Undo').click())
    await moveBox('existing', -36, 24)
    assert.equal(historyButton('Redo').disabled, true, 'a new box move discards the redo step')
    await act(async () => historyButton('Undo').click())
    assert.equal(position('existing'), originalPlacement)
    await click('Diagram', host.querySelector('.viewbar'))
    assert.equal(host.querySelector('.workbench-tabs [aria-label="Projects"]').getAttribute('aria-pressed'), 'true')
    await click('Model')
    await act(async () => treePackage().click())
    assert.equal(properties().length, 0, 'closing the dock keeps it closed while browsing')
    await click('Properties')
    const inspector = properties()[0]
    assert.ok(sidebar.contains(inspector))
    assert.equal(inspector.dataset.placement, 'left')
    await click('Code', inspector)
    const documentation = () => EditorView.findFromDOM(inspector.querySelector('.element-doc-editor .cm-editor'))
    await act(async () => {
      const editor = documentation()
      editor.dispatch({ changes: { from: 0, to: editor.state.doc.length, insert: 'Draft documentation' } })
    })
    await click('Model')
    assert.equal(properties().length, 0)
    await click('Properties')
    assert.equal(properties()[0], inspector, 'changing sidebar tabs preserves the inspector')
    assert.equal(documentation().state.doc.toString(), 'Draft documentation')
    const moveProperties = async name => {
      const menu = properties()[0].querySelector('.inspector-position')
      await act(async () => menu.querySelector('summary').click())
      await click(name, menu)
    }
    await moveProperties('Dock right')
    assert.equal(properties()[0], inspector, 'moving Properties retains the same editor')
    assert.ok(host.querySelector('.workbench-surface').contains(inspector))
    assert.equal(inspector.dataset.placement, 'right')
    assert.equal(documentation().state.doc.toString(), 'Draft documentation')
    assert.equal(propertiesTab(), null, 'external docks use the workbench toolbar')
    assert.equal(host.querySelector('.elements-panel').hidden, false)
    await moveProperties('Dock left')
    assert.equal(propertiesTab().getAttribute('aria-pressed'), 'true')
    assert.equal(properties()[0], inspector, 'redocking reopens the dedicated tab')
    assert.equal(documentation().state.doc.toString(), 'Draft documentation')
    await moveProperties('Float')
    assert.equal(inspector.dataset.placement, 'floating')
    await click('Close properties')
    assert.equal(document.activeElement, host.querySelector('.diagram-toolbar #properties-toggle'), 'closing an undocked inspector returns focus to its toolbar')
    assert.ok(treePackage().classList.contains('selected'), 'closing Properties keeps the selection')
    await act(async () => treePackage().click())
    assert.equal(properties().length, 0, 'browsing does not reopen the closed floating panel')
    await click('Element properties')
    assert.equal(properties()[0].dataset.placement, 'floating')
    await moveProperties('Dock below')
    assert.equal(properties()[0].dataset.placement, 'bottom')
    assert.equal(localStorage.getItem('skyview-properties-placement'), 'bottom')
    await act(async () => toggle.click())
    await act(async () => root.render(createElement(App, { key: 'reopened' })))
    await pause()
    assert.equal(modelScope(), 'pkg', 'reloading the project restores its last model scope')
    assert.equal(arrangementChoice(), 'Bottom to top')
    assert.equal(host.querySelector('#workbench-sidebar').hasAttribute('inert'), true, 'visibility is restored across app loads')
    assert.equal(host.querySelector('#sidebar-toggle').getAttribute('aria-label'), 'Show sidebar')
    assert.equal(map().getAttribute('aria-pressed'), 'false', 'reopening the workbench keeps the tab session setting')
    await click('Overview map')
    assert.equal(map().getAttribute('aria-pressed'), 'true')
    await click('Show sidebar')
    await click('Model')
    await act(async () => treePackage().click())
    assert.match(host.querySelector('.element-metadata').textContent, /Package/)
    assert.equal(properties().length, 0, 'browsing an element never opens the external editor')
    await click('Element properties')
    assert.equal(properties()[0].dataset.placement, 'bottom', 'the dock position is restored across app loads')
    dom.reconfigure({ url: 'http://localhost/?project=test&file=Model.sysml&scope=existing' })
    await act(async () => root.render(createElement(App, { key: 'scoped-link' })))
    await pause()
    assert.equal(modelScope(), 'existing', 'scope links take precedence over the remembered scope')
    await click('Settings')
    const swatch = keyword => host.querySelector(`input[aria-label="${keyword} colour"]`)
    const colourRow = keyword => swatch(keyword).closest('.keyword-row')
    const changeColour = (keyword, colour) => act(async () => {
      const input = swatch(keyword)
      input.value = colour
      input.dispatchEvent(new dom.window.Event('input', { bubbles: true }))
    })
    await changeColour('part', '#37d772')
    await pause()
    assert.deepEqual(previews.get('model'), { part: '#37d772' }, 'a colour input event previews before saving')
    assert.deepEqual(palette.colours, {})
    await choose('view:overview'); await pause()
    assert.deepEqual(previews.get('saved'), { part: '#37d772' }, 'the same draft colours follow the saved view')
    const paletteCanvas = host.querySelector('.diagram-canvas')
    await changeColour('requirement', '#6631aa')
    assert.equal(host.querySelector('.shared-render-status'), null, 'a colour refresh adds no layout banner')
    assert.equal(host.querySelector('.diagram-canvas'), paletteCanvas)
    assert.equal(colourRow('part').querySelector('.keyword-custom').textContent, 'Custom')
    assert.equal(colourRow('requirement').querySelector('.keyword-custom').textContent, 'Custom')
    await click('Save colours'); await pause()
    assert.deepEqual(palette.colours, { part: '#37d772', requirement: '#6631aa' })
    assert.equal(previews.get('saved'), null, 'the renderer uses the published palette after saving')
    assert.ok(colourRow('part').querySelector('.keyword-custom'), 'saved overrides remain visible')
    await click('Reset part colour to default'); await pause()
    assert.equal(swatch('part').value, '#e2edf0')
    assert.equal(colourRow('part').querySelector('.keyword-custom'), null)
    assert.equal(document.activeElement, swatch('part'))
    assert.equal(swatch('requirement').value, '#6631aa')
    assert.deepEqual(previews.get('saved'), { requirement: '#6631aa' })
    await click('Save colours'); await pause()
    assert.deepEqual(palette.colours, { requirement: '#6631aa' })
    await act(async () => preview().dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true })))
    assert.equal(preview(), null, 'double-click keeps the preview')
    await click('Projects')
    await click('Code', host.querySelector('.viewbar'))
    await act(async () => otherModel().click()); await pause()
    assert.equal(preview().textContent.trim(), 'Other.sysml')
    assert.match(host.querySelector('.viewbar .tab.active').textContent, /Code/)
    await act(async () => root.render(createElement(App, { key: 'restore-code-tabs' })))
    await pause()
    assert.match(host.querySelector('.viewbar .tab.active').textContent, /Code/, 'reload restores Code')
    assert.equal(preview().getAttribute('aria-current'), 'page')
    assert.ok(diagramTab('System Overall'), 'reload restores kept tabs with the preview')
    await click('Expand Model.sysml'); await pause()
    await act(async () => projectView('System Overall').click()); await pause()
    assert.match(host.querySelector('.viewbar .tab.active').textContent, /Diagram/)
    assert.equal(picker().value, 'view:overview', 'a project diagram opens on the canvas from Code')
    await click('Split', host.querySelector('.viewbar'))
    await act(async () => root.render(createElement(App, { key: 'restore-split-tabs' })))
    await pause()
    assert.ok(host.querySelector('.split-panes .source-pane') && host.querySelector('.split-panes .diagram-pane'))
    await act(async () => projectView('Subsystem | Solution design').click()); await pause()
    assert.equal(picker().value, 'view:solution', 'project diagram navigation keeps Split when its canvas is visible')
    assert.ok(host.querySelector('.split-panes .source-pane'))
    history.replaceState(null, '', '/?project=test')
    await act(async () => root.render(createElement(App, { key: 'project-default' })))
    await pause()
    assert.equal(picker().value, 'view:logical', 'a fresh project opens its configured view')
    assert.equal(new URLSearchParams(location.search).get('file'), appFile.name, 'the default view names its owning file')
    await choose('model'); await pause()
    await act(async () => root.render(createElement(App, { key: 'refresh-after-view-change' })))
    await pause()
    assert.equal(picker().value, 'model', 'a refresh keeps the selected Model diagram')
  } finally {
    const { act } = await import('react'); if (root) await act(async () => root.unmount())
    dom.window.close(); await rm(temp, { recursive: true, force: true })
    globalThis.fetch = originalFetch; globalThis.IS_REACT_ACT_ENVIRONMENT = originalAct
    for (const [key, descriptor] of globals) { if (descriptor) Object.defineProperty(globalThis, key, descriptor); else delete globalThis[key] }
  }
})

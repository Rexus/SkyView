import test from 'node:test'
import assert from 'node:assert/strict'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Project panels navigate files and authored endpoints without inferring dependencies', async () => {
 const dom = new JSDOM('<div id="root"></div>', {url:'http://localhost/', pretendToBeVisual:true})
 const globals = new Map()
 for (const key of ['window','document','navigator','HTMLElement','Element','Node','location','history']) { globals.set(key,Object.getOwnPropertyDescriptor(globalThis,key));Object.defineProperty(globalThis,key,{configurable:true,value:dom.window[key]}) }
 const temp=await mkdtemp(fileURLToPath(new URL('./.workbench-',import.meta.url)))
 const oldAct=globalThis.IS_REACT_ACT_ENVIRONMENT, oldFetch=globalThis.fetch;globalThis.IS_REACT_ACT_ENVIRONMENT=true
 let root
 try {
  await build({entryPoints:[fileURLToPath(new URL('../src/components/WorkbenchSidebar.tsx',import.meta.url))],outfile:`${temp}/Sidebar.mjs`,bundle:true,packages:'external',format:'esm',platform:'node',jsx:'automatic'})
  const {createElement,act}=await import('react'),{createRoot}=await import('react-dom/client'),{default:Sidebar}=await import(pathToFileURL(`${temp}/Sidebar.mjs`).href)
  const host=document.querySelector('#root');root=createRoot(host)
  let opened,openedDocument,evaluatedFile,selected,added,panel
  const elements=[{id:'root',name:'root',kind:'root'}, {id:'pkg',name:'Architecture',kind:'package',qname:'Architecture',parentId:'root'}, {id:'p',name:'A',kind:'part',qname:'Architecture::A',shortName:'PartA',parentId:'pkg',type:'B',typeId:'q',doc:'Editable documentation'}, {id:'q',name:'B',kind:'part',qname:'Architecture::B',isDef:true,parentId:'pkg'}, {id:'d',name:'uses B',kind:'dependency',sourceId:'p',targetId:'q'}, {id:'u',name:'unknown',kind:'dependency',source:'external',targetId:'q'}]
  elements.push({id:'sub',name:'Subsystem',kind:'package',qname:'Architecture::Subsystem',parentId:'pkg'})
  elements.push({id:'nested',name:'Nested part',kind:'part',qname:'Architecture::Subsystem::nested',parentId:'sub'})
  elements.push({id:'req',name:'Availability',kind:'requirement',parentId:'pkg'})
  elements.push({id:'binding',name:'',kind:'binding',parentId:'pkg',source:'A',target:'External::Configuration.settings',sourceId:'p',targetId:'external-setting'})
  elements.find(e => e.id === 'd').parentId = 'pkg'
  elements.forEach(e=>{e.spans={bodyOpen:-1,bodyClose:-1};e.line=1;e.qname??=e.name})
  const externalElements = [{id:'external-setting',name:'settings',kind:'attribute',qname:'External::Configuration::settings'}]
  const props={panel:'projects',onPanel:value=>panel=value,files:[{name:'models/A.sysml'},{name:'models/nested/B.sysml'}],file:{name:'models/A.sysml',model:{rootId:'root',elements,external:externalElements,diagnostics:[],imports:['External::*']}},selectedId:'p',onSelect:id=>selected=id,onOpenFile:(...args)=>opened=args,onOpenDocument:path=>openedDocument=path,onEvaluateFile:path=>evaluatedFile=path,view:null,catalog:{ config:{views:[{id:'overview',title:'System Overall',owner:'.'}]},etag:'one' },settingsPage:'colours',settingsHost:()=>{},actions:{addElement:id=>added=id},projectBar:createElement('div',null,'Project picker')}
  const projectEntries = [
    {name:'models/nested/B.sysml',kind:'model'}, {name:'docs/design.md',kind:'file'},
    {name:'models/A.sysml',kind:'model'}, {name:'models/assumptions.md',kind:'file'}, {name:'models/quantities.kerml',kind:'file'},
    {name:'models/A.views.json',kind:'file',skyview:true}, {name:'.skyview.project.json',kind:'file',skyview:true},
    {name:'models/nested/.B.views.json',kind:'file',skyview:true}, {name:'.github/checks.yml',kind:'file'},
    ...Array.from({ length: 2500 }, (_, i) => ({ name: `docs/reports/report-${i}.md`, kind: 'file' })),
  ]
  const firstTree = Promise.withResolvers()
  const treeReads = []
  globalThis.fetch = async url => {
    if (url.endsWith('/views')) return Response.json(props.catalog.config)
    const target = new URL(url, location.href)
    const observed = target.searchParams.get('observed') === '1'
    if (target.pathname.endsWith('/tree')) treeReads.push(observed)
    if (treeReads.length === 1) await firstTree.promise
    return Response.json({ entries: observed
      ? projectEntries.filter(entry => !entry.name.split('/').some(part => part.startsWith('.')))
      : projectEntries })
  }
  await act(async () => root.render(createElement(Sidebar, { ...props, files: [], file: null })))
  await act(async()=>root.render(createElement(Sidebar,props)))
  await act(async () => firstTree.resolve())
  assert.deepEqual(treeReads, [true], 'the initial file list reuses the pending observed tree')
  const tree = host.querySelector('.project-tree')
  const folder = name => [...tree.querySelectorAll('summary')].find(row => row.textContent.trim() === name)?.parentElement
  const toggleFolder = (name, open) => act(async () => {
    const target = folder(name)
    target.open = open
    target.dispatchEvent(new dom.window.Event('toggle'))
  })
  assert.deepEqual([...tree.querySelectorAll(':scope > details > summary')].map(row => row.textContent.trim()), ['models', 'docs'])
  assert.equal(tree.querySelector(':scope > details > summary').classList.contains('explorer-row-muted'), false)
  assert.ok(tree.querySelector(':scope > details:nth-of-type(2) > summary.explorer-row-muted'))
  assert.equal(folder('models').open, true)
  assert.equal(tree.querySelectorAll('.project-model-file').length, 2)
  assert.equal(folder('docs').querySelector('.project-tree-level'), null, 'an untouched supporting tree mounts no rows')
  assert.equal(tree.querySelector('[title="models/nested/B.sysml"]'), null, 'an unopened sibling has no model rows')
  await toggleFolder('nested', true)
  assert.equal(tree.querySelectorAll('.project-model-file').length, 3)
  const incoming = { name: 'models/Incoming.sysml', kind: 'model' }
  projectEntries.push(incoming)
  await act(async () => window.dispatchEvent(new dom.window.Event('focus')))
  assert.ok(tree.querySelector('[title="models/Incoming.sysml"]'))
  assert.equal(treeReads.at(-1), true, 'routine refreshes can reuse the observed tree')
  incoming.name = 'models/new/deep/Renamed.sysml'
  await act(async () => root.render(createElement(Sidebar, { ...props, files: [...props.files, incoming],
    file: { ...props.file, name: incoming.name } })))
  assert.equal(tree.querySelector('[title="models/Incoming.sysml"]'), null)
  assert.equal(treeReads.at(-1), false, 'a changed model listing requests a fresh tree')
  assert.ok(folder('new').open && folder('deep').open, 'navigation reveals every directory on the active path')
  assert.ok(tree.querySelector('[title="models/new/deep/Renamed.sysml"][data-active="true"]'))
  projectEntries.pop()
  await act(async () => root.render(createElement(Sidebar, props)))
  assert.equal(folder('new'), undefined, 'removing the file drops its empty implied folders')
  assert.equal(folder('nested').open, true, 'refreshing other branches keeps the current disclosure state')
  projectEntries.push({ name: 'models/External.sysml', kind: 'model' })
  await act(async () => window.dispatchEvent(new dom.window.Event('focus')))
  assert.ok(tree.querySelector('[title="models/External.sysml"]'), 'the open project tree picks up an external model')
  assert.equal(opened, undefined, 'refreshing the listing does not open a different model')
  const hiddenRows = '[title="models/A.views.json"],[title="models/nested/.B.views.json"],[title=".skyview.project.json"],[title=".github/checks.yml"]'
  assert.equal(tree.querySelectorAll(hiddenRows).length, 0)
  const toggleHidden = async label => {
    await act(async () => tree.querySelector('[aria-label="Model actions"]').click())
    await act(async () => [...tree.querySelectorAll('.project-tree-heading button')].find(item => item.textContent === label).click())
  }
  await toggleHidden('Show hidden files')
  assert.equal(treeReads.at(-1), false, 'hidden folders require a full directory walk')
  assert.equal(tree.querySelector('[title=".github/checks.yml"]'), null)
  await toggleFolder('.github', true)
  assert.equal(tree.querySelectorAll(hiddenRows).length, 4)
  const sidecar = tree.querySelector('[title="models/nested/.B.views.json"]')
  assert.equal(sidecar.closest('details').querySelector('summary').textContent.trim(), 'nested')
  assert.ok(sidecar.classList.contains('explorer-row-muted'))
  await act(async () => sidecar.click())
  assert.equal(openedDocument, 'models/nested/.B.views.json')
  await toggleHidden('Hide hidden files')
  assert.equal(treeReads.at(-1), true)
  assert.equal(tree.querySelectorAll(hiddenRows).length, 0)
  const supportingFile = tree.querySelector('[title="models/assumptions.md"]')
  assert.ok(supportingFile.classList.contains('explorer-row-muted'))
  assert.ok(tree.querySelector('.project-model-file[title="models/quantities.kerml"]'))
  assert.ok(tree.querySelector('.project-model-file').compareDocumentPosition(supportingFile) & Node.DOCUMENT_POSITION_FOLLOWING)
  assert.equal(tree.querySelector('[aria-label="Model contents of A.sysml"]').querySelector('summary').textContent.trim(), 'Diagrams')
  assert.ok(tree.querySelector('[aria-label="Model contents of A.sysml"] [title="Architecture"] .lucide-package'))
  await act(async () => supportingFile.click())
  assert.equal(openedDocument, 'models/assumptions.md')
  const fileActions = host.querySelector('[aria-label="Actions for models/nested/B.sysml"]')
  await act(async () => fileActions.click())
  const download = document.querySelector('[aria-label="File actions"] [download]')
  assert.equal(download.getAttribute('href'), '/api/projects/workspace/files/models%2Fnested%2FB.sysml/download')
  assert.equal(download.getAttribute('download'), 'B.sysml')
  assert.equal(opened, undefined, 'file actions can target a model without opening it')
  await act(async () => fileActions.click())
  assert.equal(document.querySelector('[aria-label="File actions"]'), null)
  const button = text => [...host.querySelectorAll('button')].find(b => b.textContent.trim() === text)
  await act(async () => fileActions.click())
  await act(async () => [...document.querySelectorAll('[role="menuitem"]')].find(item => item.textContent === 'Open in Code').click())
  assert.equal(openedDocument, 'models/nested/B.sysml')
  await act(async () => fileActions.click())
  await act(async () => [...document.querySelectorAll('[role="menuitem"]')].find(item => item.textContent === 'Evaluate calculation').click())
  assert.equal(evaluatedFile, 'models/nested/B.sysml')
  await act(async()=>button('System Overall').click())
  assert.deepEqual(opened,['models/A.sysml','overview'])
  const packageToggle = host.querySelector('[aria-label="Expand Architecture"]')
  await act(async()=>packageToggle.click())
  assert.equal(packageToggle.getAttribute('aria-expanded'), 'true')
  assert.ok(button('Subsystem'))
  assert.equal([...host.querySelectorAll('.project-tree .explorer-row')].filter(row => row.textContent.trim() === 'Architecture').length, 1)
  await act(async()=>button('Architecture').click())
  assert.deepEqual(opened,['models/A.sysml',null,'pkg'])
  globalThis.fetch = async (url) => Response.json(url.endsWith('/views')
    ? {version:2,views:[{id:'detail',title:'Secondary view',owner:'.'}]}
    : {name:'models/nested/B.sysml',model:{rootId:'root',elements}})
  await act(async()=>host.querySelector('[aria-label="Expand B.sysml"]').click())
  const expandedB = host.querySelector('[aria-label="Collapse B.sysml"]')
  await toggleFolder('nested', false)
  await act(async () => root.render(createElement(Sidebar, { ...props, view: 'overview' })))
  assert.equal(folder('nested').open, false, 'a diagram change preserves a manual collapse')
  await toggleFolder('nested', true)
  assert.equal(host.querySelector('[aria-label="Collapse B.sysml"]'), expandedB, 'a visited model keeps its expanded contents')
  await act(async()=>button('Secondary view').click())
  assert.deepEqual(opened,['models/nested/B.sysml','detail'])
  await act(async()=>button('B.sysml').click())
  assert.deepEqual(opened,['models/nested/B.sysml'])
  const external = button('External.sysml')
  await act(async () => external.click())
  assert.deepEqual(opened, ['models/External.sysml'])
  assert.equal(host.querySelector('[aria-label="Expand External.sysml"]').getAttribute('aria-expanded'), 'false',
    'opening a file leaves its contents collapsed until the workbench has loaded the model')
  await act(async () => external.dispatchEvent(new dom.window.MouseEvent('dblclick', { bubbles: true })))
  assert.deepEqual(opened, ['models/External.sysml', null, undefined, true])
  await act(async () => external.dispatchEvent(new dom.window.MouseEvent('contextmenu', { bubbles: true })))
  await act(async () => [...document.querySelectorAll('[role="menuitem"]')].find(item => item.textContent === 'Open in new tab').click())
  assert.deepEqual(opened, ['models/External.sysml', null, undefined, true])
  await act(async () => root.render(createElement(Sidebar, { ...props, file: { ...props.file, name: 'models/External.sysml' } })))
  assert.equal(host.querySelector('[aria-label="Collapse External.sysml"]').getAttribute('aria-expanded'), 'true')
  await act(async()=>button('Model').click())
  assert.equal(panel,'elements')
  await act(async()=>root.render(createElement(Sidebar,{...props,panel:'elements'})))
  assert.equal(host.querySelector('.elements-panel').hidden,false)
  for (const [name, icon] of [
    ['Architecture', 'folder'], ['Architecture::A', 'box'], ['Architecture::B', 'boxes'],
    ['Availability', 'clipboard-list'], ['uses B', 'corner-down-right'],
  ]) {
    const graphic = host.querySelector(`.tree-row[title="${name}"] .model-kind-icon`)
    assert.ok(graphic?.classList.contains(`lucide-${icon}`), `Expected ${icon} for ${name}`)
    assert.equal(graphic.getAttribute('aria-hidden'), 'true')
  }
  const metadata = () => host.querySelector('[aria-labelledby="element-metadata-heading"]')
  const rows = () => Object.fromEntries([...metadata().querySelectorAll('dl > div')].map(row =>
    [row.querySelector('dt').textContent, row.querySelector('dd').textContent]))
  assert.deepEqual(rows(), {
    Kind: 'Part', Name: 'A', 'Short name': 'PartA', 'Qualified name': 'Architecture::A',
    Owner: 'Architecture', Type: 'Architecture::B', Source: 'models/A.sysml:1',
  })
  assert.equal(metadata().querySelector('button,input,textarea,[contenteditable]'), null)
  assert.doesNotMatch(metadata().textContent, /Editable documentation/)
  await act(async()=>root.render(createElement(Sidebar,{...props,panel:'elements',selectedId:'q'})))
  assert.equal(rows().Kind, 'Part def')
  assert.equal(rows().Type, undefined)
  const diagnostic = { elementId: 'p', line: 4, column: 13, severity: 'warning',
    message: 'Unresolved type', hint: 'Check its namespace.' }
  const diagnosedFile = { ...props.file, model: { ...props.file.model, diagnostics: [diagnostic] } }
  let shown
  await act(async () => root.render(createElement(Sidebar, { ...props, file: diagnosedFile, panel: 'elements',
    onShowDiagnostic: issue => { shown = issue } })))
  assert.match(host.querySelector('.tree-row[title="Architecture::A"]').getAttribute('aria-description'), /warning: Unresolved type/)
  assert.match(metadata().querySelector('.element-diagnostics').textContent, /Unresolved typeCheck its namespace/)
  await act(async () => metadata().querySelector('[aria-label="Open issue in Code at line 4, column 13"]').click())
  assert.equal(shown, diagnostic)
  await act(async()=>root.render(createElement(Sidebar,{...props,panel:'elements'})))
  await act(async()=>{ const links = host.querySelector('.model-links'); links.open = true; links.dispatchEvent(new dom.window.Event('toggle')) })
  assert.ok(host.querySelector('.model-link-label .lucide-corner-down-right'))
  assert.equal(host.querySelectorAll('.model-link [aria-label="to"]').length,1,'only resolved relationships have arrows')
  await act(async()=>host.querySelector('.model-link button').click());assert.equal(selected,'p')
  const bindingLink = host.querySelector('.model-link [aria-label="equals"]').closest('.model-link')
  const bindingTarget = [...bindingLink.querySelectorAll('button')].find(item => item.textContent === 'External::Configuration.settings')
  assert.ok(bindingTarget && !bindingTarget.disabled, 'a resolved feature in a sibling file keeps its authored path')
  await act(async () => bindingTarget.click())
  assert.equal(selected, 'external-setting')
  await act(async()=>button('Place selected in view').click());assert.equal(added,'p')
  assert.equal(host.querySelector('[aria-label="Element properties"]'), null)
  const row = name => host.querySelector(`.tree-row[title="${name}"]`)
  const branch = name => row(name)?.querySelector('.tree-contains-in-view')
  const directMarker = name => row(name)?.querySelector('.tree-in-view')
  const visible = ids => act(async()=>root.render(createElement(Sidebar,{...props,panel:'elements',diagramElementIds:new Set(ids)})))
  await visible(['pkg','nested'])
  assert.ok(branch('Architecture::Subsystem'), 'a collapsed child branch leads to a shown grandchild')
  assert.equal(branch('Architecture'), null, 'expanded branches expose the markers inside them')
  assert.equal(branch('Architecture::B'), null, 'an unrelated sibling has no branch marker')
  await act(async()=>row('Architecture').querySelector('.tree-toggle').click())
  assert.ok(branch('Architecture') && directMarker('Architecture'), 'a collapsed branch can itself be shown')
  assert.match(row('Architecture').getAttribute('aria-description'), /Shown in the current diagram.*Contains elements shown/)
  assert.equal(row('Architecture::Subsystem'), null)
  await visible(['d'])
  assert.ok(branch('Architecture'), 'a visible connector marks its collapsed owner')
  await act(async()=>button('Show parts and items').click())
  assert.equal(branch('Architecture'), null, 'filtered connectors have no path through the parts tree')
  await visible(['nested'])
  assert.ok(branch('Architecture'), 'deep matches remain visible under the parts filter')
  await visible([])
  assert.equal(branch('Architecture'), null, 'clearing diagram membership removes the marker')
 } finally {
  const {act}=await import('react');if(root) await act(async()=>root.unmount())
  dom.window.close();await rm(temp,{recursive:true,force:true});globalThis.IS_REACT_ACT_ENVIRONMENT=oldAct;globalThis.fetch=oldFetch
  for(const[key,descriptor]of globals){if(descriptor)Object.defineProperty(globalThis,key,descriptor);else delete globalThis[key]}
 }
})

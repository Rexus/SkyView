import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { fileURLToPath, pathToFileURL } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('project controls preserve drafts, expose import choices and scope every file request', async () => {
 const dom = new JSDOM('<div id="top"></div><div id="root"></div>', { url: 'http://localhost/?project=project-a', pretendToBeVisual: true })
 const saved = new Map()
 for (const name of ['window','document','navigator','HTMLElement','Element','Node','location','FormData','File']) {
  saved.set(name,Object.getOwnPropertyDescriptor(globalThis,name))
  Object.defineProperty(globalThis,name,{configurable:true,value:dom.window[name]})
 }
 const previousFetch=globalThis.fetch, previousAct=globalThis.IS_REACT_ACT_ENVIRONMENT
 const calls=[]
 const discoveredProjects=[]
 const repositoryAvailability=[]
 const onRepositoryAvailable=available=>repositoryAvailability.push(available)
 let currentOrigin='upload'
 let gitIgnoreWarnings
 let gitAvailable=true
 let localFoldersAvailable=false
 let resolveLatePreview
 let resolveLateSuggestion
 let delayFileSuggestion=false
 const methodologyURL='/api/projects/project-a/methodology'
 const fileOptions='/api/projects/project-a/files/new-options?file=models%2FCart.sysml&id=Cart%3A%3Awheels'
 const fileSuggestion={suggestedFile:'models/cart-wheels.sysml',suggestedPackage:'CartWheels'}
 let sharedMethodology={settings:{version:1,profile:'unrestricted'},revision:'default',profileAvailable:true}
 const engineeringTemplates = [
  {id:'guided-mbse',name:'Guided MBSE',description:'Begin with a system overview.'},
  {id:'professional-mbse',name:'Professional MBSE',description:'Organize a larger system model.'},
  {id:'software-architecture',name:'Software architecture',description:'Model software responsibilities and interfaces.'},
  {id:'cyber-physical',name:'Cyber-physical system',description:'Model hardware and software together.'},
 ]
 globalThis.IS_REACT_ACT_ENVIRONMENT=true
 globalThis.fetch=async (url,init={})=>{
  calls.push({url,init})
  if(url===methodologyURL) {
   if(init.method==='PUT') {
    if(init.headers['If-Match']!==sharedMethodology.revision) {
     return {ok:false,status:409,json:async()=>({error:'Project methodology changed. Reload before saving.'})}
    }
    sharedMethodology={settings:JSON.parse(init.body),revision:'saved-methodology',profileAvailable:true}
   }
   return {ok:true,json:async()=>sharedMethodology}
  }
  if(url===fileOptions) {
   const response={ok:true,text:async()=>JSON.stringify(fileSuggestion)}
   return delayFileSuggestion ? new Promise(resolve=>{resolveLateSuggestion=()=>resolve(response)}) : response
  }
  if(url==='/api/project-templates/preview') {
   const {template,rootPackage,repositoryTemplate}=JSON.parse(init.body)
   if(rootPackage==='123') return {ok:false,status:422,json:async()=>({error:'Use a PascalCase identifier.'})}
   if(rootPackage==='Pending') return new Promise(resolve=>{resolveLatePreview=resolve})
   const files=[`models/${rootPackage || 'System'}.sysml`]
   if(template) files.push(`${template}.md`)
   if(repositoryTemplate) files.push('contracts/README.md','skyview.standards.json')
   return {ok:true,json:async()=>({profile:'unrestricted',files})}
  }
  const data = url==='/api/projects' && init.method==='POST' ? {id:'project-new',name:'Drone',workspaceId:'workspace-design',origin:{kind:'example'}} :
   url==='/api/projects' ? {gitActions:gitAvailable,localFolders:localFoldersAvailable,workspaces:[{id:'default',name:'Default workspace'},{id:'workspace-design',name:'Design'}],projects:[{id:'project-a',name:'Cart',workspaceId:'workspace-design',origin:{kind:currentOrigin},gitIgnoreWarnings},{id:'project-b',name:'Other',workspaceId:'workspace-design',origin:{kind:'new'}},{id:'workspace',name:'Workspace files',origin:{kind:'legacy'}},...discoveredProjects]} :
   url==='/api/projects/git/clone' ? {id:'project-a',name:'Cart',workspaceId:'workspace-design',origin:{kind:'git-clone'}} :
   url==='/api/projects/git' ? {id:'project-snapshot',name:'Snapshot',workspaceId:'workspace-design',origin:{kind:'git'}} :
   url==='/api/local-folders' ? {roots:['plans'],localApprovals:true} :
   url==='/api/local-folders?root=plans&path=.' ? {path:'.',folders:['models','scratch']} :
   url==='/api/local-folders?root=plans&path=models' ? {path:'models',folders:[]} :
   url==='/api/projects/local' ? {id:'project-a',name:'Cart',workspaceId:'workspace-design',origin:{kind:'local-folder'}} :
   url==='/api/examples' ? {examples:[{id:'inspection-drone',name:'Drone'}]} :
   url==='/api/project-templates' ? {templates:engineeringTemplates} :
   url==='/api/projects/project-a' && init.method==='PATCH' ? {id:'project-a',...JSON.parse(init.body),origin:{kind:'upload'}} :
   url==='/api/workspaces/workspace-design' && init.method==='PATCH' ? {id:'workspace-design',...JSON.parse(init.body)} : {}
  if (url.endsWith('/export')) return {ok:false,json:async()=>({error:'Project exceeds export limits'})}
  return {ok:true,json:async()=>data,text:async()=>JSON.stringify(data)}
 }
 const temp=await mkdtemp(fileURLToPath(new URL('./.projects-',import.meta.url)))
 let root,act
 try {
  await build({entryPoints:[fileURLToPath(new URL('../src/components/ProjectBar.tsx',import.meta.url)),
   fileURLToPath(new URL('../src/components/modals.tsx',import.meta.url)),fileURLToPath(new URL('../src/api.ts',import.meta.url))],
   outdir:temp,bundle:true,packages:'external',format:'esm',platform:'node',jsx:'automatic',outExtension:{'.js':'.mjs'},loader:{'.css':'empty'}})
  const React=await import('react');act=React.act
  const {createRoot}=await import('react-dom/client')
  const {default:ProjectBar}=await import(pathToFileURL(`${temp}/components/ProjectBar.mjs`).href)
  const {NewFileModal}=await import(pathToFileURL(`${temp}/components/modals.mjs`).href)
  const host=document.querySelector('#root');root=createRoot(host)
  const enter=async (input,value)=>act(async()=>{
   Object.getOwnPropertyDescriptor(dom.window.HTMLInputElement.prototype,'value').set.call(input,value)
   input.dispatchEvent(new dom.window.Event('input',{bubbles:true}))
  })
  await act(async()=>root.render(React.createElement(ProjectBar,{sourceDirty:true,saving:false,workspaceHost:document.querySelector('#top'),onRepositoryAvailable,
   projectStandards:React.createElement('section',{'aria-label':'Project standards'})})))
  assert.deepEqual(repositoryAvailability,[false],'an imported snapshot does not poll repository operations')
  assert.equal(document.querySelector('#top #active-workspace').value,'workspace-design','a direct older project link resolves its workspace')
  assert.deepEqual([...host.querySelector('#active-project').options].map(option=>option.value),['project-a','project-b'],'the project list is scoped to the header selection')
  discoveredProjects.push({ id: 'external', name: 'External project', workspaceId: 'workspace-design', origin: { kind: 'upload' } })
  await act(async () => window.dispatchEvent(new dom.window.Event('focus')))
  assert.ok(host.querySelector('#active-project option[value="external"]'), 'returning to the window discovers a new project')
  assert.equal(host.querySelector('#active-project').value, 'project-a', 'refreshing leaves the open project selected')

  const snapshotWarning=()=>host.querySelector('.git-snapshot-warning')
  const refresh=async()=>act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  currentOrigin='git'
  await refresh()
  assert.equal(snapshotWarning(),null,'a snapshot without findings has no advisory')
  gitIgnoreWarnings=[
   {kind:'saved-views',path:'architecture/models/.Cart.views.json',ruleFile:'.gitignore',count:3},
   {kind:'layouts',path:'architecture/.skyview/layouts/models/Cart.layout.json',ruleFile:'architecture/.gitignore',count:1},
  ]
  await refresh()
  const warning=snapshotWarning()
  assert.equal(warning.open,false)
  const warningSummary=warning.querySelector('summary')
  assert.equal(warningSummary.textContent,'View files may be missing')
  warningSummary.focus()
  assert.equal(document.activeElement,warningSummary)
  warningSummary.click()
  assert.equal(warning.open,true)
  assert.match(warning.textContent,/3 saved view paths.*1 layout path/s)
  assert.deepEqual([...warning.querySelectorAll('code')].map(code=>code.textContent),
   gitIgnoreWarnings.flatMap(({path,ruleFile})=>[path,ruleFile]))
  assert.match(warning.textContent,/If you have these files locally.*upload a ZIP/s)
  await refresh()
  assert.equal(snapshotWarning().open,true,'refreshing the saved catalog keeps the advisory open')
  currentOrigin='upload'
  gitIgnoreWarnings=undefined
  await refresh()
  assert.equal(snapshotWarning(),null)

  const workspaceControls=document.querySelector('#top .catalog-controls')
  const projectControls=host.querySelector('.catalog-controls')
  assert.ok(workspaceControls.querySelector('[aria-label="New workspace"]'))
  assert.ok(projectControls.querySelector('[aria-label="Add project"]'))
  assert.equal(workspaceControls.querySelector('[aria-label="Project actions"]'),null)
  assert.equal(projectControls.querySelector('[aria-label="Workspace actions"]'),null)
  const item=(controls,label)=>[...controls.querySelectorAll('button')].find(button=>button.textContent.trim()===label)
  assert.ok(item(workspaceControls,'Remove workspace').disabled,'a workspace with projects cannot be removed')
  assert.ok(item(projectControls,'Remove project').disabled,'removal protects unsaved project changes')
  await act(async()=>item(workspaceControls,'Workspace settings').click())
  assert.equal(host.querySelector('[role="dialog"] input').value,'Design')
  await act(async()=>host.querySelector('[role="dialog"] button[type="submit"]').click())
  assert.equal(calls.at(-1).url,'/api/workspaces/workspace-design')
  assert.deepEqual(JSON.parse(calls.at(-1).init.body),{name:'Design'})
  const settings = host.querySelector('.project-settings')
  assert.equal(settings.hidden,true)
  await act(async()=>item(projectControls,'Project settings').click())
  assert.equal(settings.hidden,false)
  assert.equal(host.querySelector('[role="dialog"]'),null)
  assert.ok(settings.querySelector('[aria-label="Project standards"]'))
  assert.equal(document.activeElement,settings.querySelector('h3'))
  assert.equal(settings.querySelector('input').value,'Cart')
  await act(async()=>settings.querySelector('button[type="submit"]').click())
  assert.equal(calls.at(-1).url,'/api/projects/project-a')
  assert.deepEqual(JSON.parse(calls.at(-1).init.body),{name:'Cart',workspaceId:'workspace-design'})
  assert.match(settings.querySelector('[role="status"]').textContent,/saved/)
  const methodology=()=>settings.querySelector('.project-methodology')
  const methodButton=label=>[...methodology().querySelectorAll('button')].find(button=>button.textContent.trim()===label)
  const methodInput=label=>[...methodology().querySelectorAll('label')].find(field=>field.textContent===label).control
  const methodWrites=()=>calls.filter(call=>call.url===methodologyURL && call.init.method==='PUT')
  assert.match(methodology().textContent,/Unrestricted SysML/)
  assert.match(methodology().textContent,/Uses the default/)
  assert.equal(methodWrites().length,0,'opening a legacy project leaves methodology metadata absent')
  await enter(methodInput('Process identifier (optional)'),'design-review')
  await enter(methodInput('Root package convention (optional)'),'CartSystem')
  const naming=()=>methodology().querySelector('.project-naming-rules')
  const namingPolicy=label=>naming().querySelector(`[aria-label="${label} policy"]`)
  const namingStyle=label=>namingPolicy(label).closest('.project-naming-rule').querySelector('select')
  const chooseNamingValue=async (input,value)=>act(async()=>{
   input.value=value
   input.dispatchEvent(new dom.window.Event('change',{bubbles:true}))
  })
  await act(async()=>naming().querySelector('summary').click())
  assert.equal(namingStyle('Package names').querySelector('option[value="kebab-case"]'),null)
  assert.equal(namingPolicy('Model file names').disabled,true,'unset rules use default recommendations')
  await chooseNamingValue(namingStyle('Package names'),'camel-case')
  await chooseNamingValue(namingStyle('Model file names'),'kebab-case')
  await chooseNamingValue(namingPolicy('Model file names'),'enforced')
  await act(async()=>methodButton('Preview methodology').click())
  assert.equal(methodWrites().length,0,'preview does not write shared metadata')
  assert.match(methodology().querySelector('.project-methodology-preview').textContent,/\.skyview\.methodology\.json/)
  assert.match(methodology().querySelector('.project-naming-preview').textContent,/Package names.*camelCase \(advisory\).*Model file names.*kebab-case \(enforced\)/s)
  await act(async()=>methodButton('Apply methodology settings').click())
  assert.deepEqual(methodWrites().map(call=>[call.init.headers['If-Match'],JSON.parse(call.init.body)]),
   [['default',{version:1,profile:'unrestricted',process:'design-review',rootPackage:'CartSystem',
    naming:{packages:{style:'camel-case',enforcement:'advisory'},files:{style:'kebab-case',enforcement:'enforced'}}}]])
  assert.match(methodology().querySelector('[role="status"]').textContent,/Methodology settings saved/)
  assert.equal(document.activeElement,methodButton('Preview methodology'))
  await act(async()=>settings.querySelector('[aria-label="Close project settings"]').click())
  assert.equal(settings.hidden,true)
  assert.equal(document.activeElement,projectControls.querySelector('summary'))
  const dependencies=[{id:'reference-library',version:'1.0',source:'https://example.test/library.sysml',sha256:'b'.repeat(64)}]
  sharedMethodology={settings:{version:1,profile:'custom-profile',template:'professional-mbse',dependencies},
   revision:'external-1',profileAvailable:false}
  await act(async()=>item(projectControls,'Project settings').click())
  assert.match(methodology().textContent,/custom-profile.*unavailable/)
  assert.equal(methodInput('Process identifier (optional)').readOnly,true)
  assert.equal(namingStyle('Model file names').disabled,true,'an unavailable profile keeps naming read-only')
  assert.equal(methodButton('Preview methodology'),undefined)
  assert.equal(methodWrites().length,1,'an unavailable profile is preserved until the user chooses a replacement')
  await act(async()=>methodButton('Use Unrestricted SysML').click())
  await act(async()=>methodButton('Preview methodology').click())
  sharedMethodology={...sharedMethodology,revision:'external-2'}
  await act(async()=>methodButton('Apply methodology settings').click())
  assert.deepEqual(JSON.parse(methodWrites().at(-1).init.body),
   {version:1,profile:'unrestricted',template:'professional-mbse',dependencies})
  assert.equal(methodWrites().at(-1).init.headers['If-Match'],'external-1')
  assert.match(methodology().querySelector('[role="alert"]').textContent,/Reload before saving/)
  assert.equal(methodButton('Apply methodology settings').disabled,true)
  assert.equal(document.activeElement,methodButton('Reload methodology'))
  await act(async()=>methodButton('Reload methodology').click())
  assert.match(methodology().textContent,/custom-profile/)
  assert.equal(methodWrites().length,2,'reloading stale metadata never applies the proposed profile')
  await act(async()=>settings.querySelector('[aria-label="Close project settings"]').click())
  await act(async()=>{const select=document.querySelector('#active-workspace');select.value='default';select.dispatchEvent(new dom.window.Event('change',{bubbles:true}))})
  assert.match(host.textContent,/Discard unsaved changes/,'switching workspaces protects the current draft')
  await act(async()=>[...host.querySelectorAll('button')].find(b=>b.textContent.trim()==='Cancel').click())
  assert.equal(document.querySelector('#active-workspace').value,'workspace-design')
  assert.equal(host.querySelector('#active-project').value,'project-a')
  await act(async()=>[...host.querySelectorAll('button')].find(b=>b.textContent.trim()==='Export project').click())
  assert.equal(calls.at(-1).url,'/api/projects/project-a/export')
  assert.match(host.querySelector('[role=alert]').textContent,/exceeds export limits/,'failed export stays in the editor')
  await act(async()=>{const select=host.querySelector('select');select.value='project-b';select.dispatchEvent(new dom.window.Event('change',{bubbles:true}))})
  assert.match(host.textContent,/Discard unsaved changes/)
  const click=async text=>act(async()=>{
   const button=[...host.querySelectorAll('button')].find(b=>(b.getAttribute('aria-label') ?? b.textContent).trim()===text)
   assert.ok(button,`missing ${text}`);button.click()
  })
  await click('Cancel')
  assert.equal(host.querySelector('#active-project').value,'project-a','cancel keeps current project')
  await act(async()=>projectControls.querySelector('[aria-label="Add project"]').click())
  const projectTabs=()=>[...host.querySelectorAll('[role=tab]')]
  const assertProjectTab=name=>{
   const tabs=projectTabs()
   const selected=tabs.find(tab=>tab.textContent.trim()===name)
   assert.equal(document.activeElement?.id,selected?.id)
   assert.deepEqual(tabs.filter(tab=>tab.getAttribute('aria-selected')==='true' && tab.tabIndex===0).map(tab=>tab.id),[selected.id])
   for(const tab of tabs){
    const panel=document.getElementById(tab.getAttribute('aria-controls'))
    assert.equal(panel.getAttribute('role'),'tabpanel')
    assert.equal(panel.getAttribute('aria-labelledby'),tab.id)
    assert.equal(panel.hidden,tab!==selected)
    assert.equal(tab.tabIndex,tab===selected?0:-1)
   }
  }
  const moveProjectTab=async (key,name)=>{
   const event=new dom.window.KeyboardEvent('keydown',{key,bubbles:true,cancelable:true})
   await act(async()=>document.activeElement.dispatchEvent(event))
   assert.equal(event.defaultPrevented,true)
   assertProjectTab(name)
  }
  assertProjectTab('New project')
  await moveProjectTab('ArrowRight','Local')
  assert.ok([...host.querySelectorAll('button')].find(button=>button.textContent.trim()==='Browse…').disabled)
  assert.match(host.textContent,/Local folders are unavailable in this session/)
  await moveProjectTab('ArrowRight','Git')
  await moveProjectTab('End','Upload')
  await moveProjectTab('ArrowRight','New project')
  await moveProjectTab('ArrowLeft','Upload')
  await moveProjectTab('Home','New project')
  const template=host.querySelector('[role=tabpanel]:not([hidden]) select')
  const choose=async value=>act(async()=>{
   template.value=value
   template.dispatchEvent(new dom.window.Event('change',{bubbles:true}))
  })
  assert.equal(template.querySelector('option[value=""]').textContent,'Blank project')
  assert.deepEqual([...template.querySelectorAll('optgroup[label="Bundled examples"] option')].map(option=>option.textContent),['Drone'])
  assert.deepEqual([...template.querySelectorAll('optgroup[label="Engineering templates"] option')].map(option=>option.textContent),
   engineeringTemplates.map(item=>item.name))
  await choose('inspection-drone')
  await click('Create project')
  const created=calls.find(c=>c.init.method==='POST')
  assert.deepEqual(JSON.parse(created.init.body),{name:'Drone',example:'inspection-drone',workspaceId:'workspace-design'})
  assert.match(host.textContent,/Discard unsaved changes/,'creating a project also protects drafts')
  await click('Cancel')
  const createPosts=()=>calls.filter(call=>call.url==='/api/projects' && call.init.method==='POST')
  const previewPosts=()=>calls.filter(call=>call.url==='/api/project-templates/preview')
  const rootPackage=()=>host.querySelector('input[placeholder="System"]')
  await choose('template:guided-mbse')
  await enter(rootPackage(),'123')
  await click('Preview files')
  assert.match(host.querySelector('[role="alert"]').textContent,/PascalCase/)
  assert.equal(createPosts().length,1,'refused preview never creates a project')
  await enter(rootPackage(),'Pending')
  await click('Preview files')
  assert.match(host.querySelector('.engineering-template-status').textContent,/Preparing preview/)
  const pendingPreview=previewPosts().at(-1)
  await choose('template:software-architecture')
  assert.equal(pendingPreview.init.signal.aborted,true,'changing template invalidates an outstanding preview')
  await act(async()=>resolveLatePreview({ok:true,json:async()=>({profile:'unrestricted',files:['old-preview']})}))
  assert.doesNotMatch(host.textContent,/old-preview/)
  await enter(rootPackage(),' FlightControl ')
  await click('Preview files')
  assert.deepEqual(JSON.parse(previewPosts().at(-1).init.body),{template:'software-architecture',rootPackage:'FlightControl'})
  assert.deepEqual([...host.querySelectorAll('[aria-label="Files to create"] code')].map(path=>path.textContent),
   ['models/FlightControl.sysml','software-architecture.md'])
  assert.equal(createPosts().length,1,'successful preview never creates a project')
  await enter(host.querySelector('input[placeholder="My project"]'),'Flight controls')
  await click('Create project')
  assert.deepEqual(JSON.parse(createPosts().at(-1).init.body),
   {name:'Flight controls',workspaceId:'workspace-design',template:'software-architecture',rootPackage:'FlightControl'})
  await click('Cancel')
  await choose('')
  const repositoryCheckbox=[...host.querySelectorAll('label')].find(label=>label.textContent.trim()==='Include repository folders').querySelector('input')
  await act(async()=>repositoryCheckbox.click())
  await enter(rootPackage(),'FlightControl')
  await click('Preview files')
  assert.deepEqual(JSON.parse(previewPosts().at(-1).init.body),{rootPackage:'FlightControl',repositoryTemplate:true})
  assert.deepEqual([...host.querySelectorAll('[aria-label="Files to create"] code')].map(path=>path.textContent),
   ['models/FlightControl.sysml','contracts/README.md','skyview.standards.json'])
  await enter(host.querySelector('input[placeholder="My project"]'),'Flight repository')
  await click('Create project')
  assert.deepEqual(JSON.parse(createPosts().at(-1).init.body),
   {name:'Flight repository',workspaceId:'workspace-design',rootPackage:'FlightControl',repositoryTemplate:true})
  await click('Cancel')
  await click('Git')
  assert.deepEqual([...host.querySelectorAll('[role=tab]')].map(tab=>tab.textContent.trim()), ['New project','Local','Git','Upload'])
  assert.match(host.textContent,/Branch, tag or commit/)
  assert.match(host.textContent,/Model directory \(optional\)/)
  const gitDialog=()=>host.querySelector('[role=dialog]')
  const description=button=>document.getElementById(button.getAttribute('aria-describedby'))
  const clone=()=>gitDialog().querySelector('button[value=clone]')
  const snapshot=()=>gitDialog().querySelector('button[value=snapshot]')
  assert.equal(clone().form,snapshot().form,'Clone and Snapshot use the same fields')
  assert.match(description(clone()).textContent,/working checkout.*Switch branches, commit changes and sync/)
  assert.match(description(snapshot()).textContent,/independent copy pinned to a commit.*no Git synchronization/)
  assert.equal(description(clone()).previousElementSibling,clone(),'the explanation follows its button in the document')
  assert.equal(description(snapshot()).previousElementSibling,snapshot())
  await click('Upload')
  assert.ok(host.querySelector('input[type=file]'))
  assert.match(host.textContent,/Directory inside archive/)
  await click('Git')
  let gitFields=[...gitDialog().querySelectorAll('form input')]
  await enter(gitFields[0],'Cart')
  await enter(gitFields[1],'https://test:secret@git.example/cart.git')
  await click('Clone repository')
  assert.match(host.querySelector('[role=alert]').textContent,/without a password/)
  assert.ok(!calls.some(call=>call.url==='/api/projects/git/clone'),'the clone form never sends URL credentials')
  await enter(gitFields[1],'git@git.example:work/cart.git')
  await click('Download snapshot')
  assert.match(host.querySelector('[role=alert]').textContent,/public HTTPS repository/)
  assert.ok(!calls.some(call=>call.url==='/api/projects/git'),'the snapshot action never submits an SSH address')
  await enter(gitFields[2],'HEAD')
  await click('Clone repository')
  assert.match(host.querySelector('[role=alert]').textContent,/branch name.*default branch/)
  assert.ok(!calls.some(call=>call.url==='/api/projects/git/clone'),'the clone action validates the branch on its own')
  await enter(gitFields[2],'design')
  await enter(gitFields[3],'architecture')
  await click('Clone repository')
  assert.equal(calls.at(-1).url,'/api/projects/git/clone')
  assert.deepEqual(JSON.parse(calls.at(-1).init.body),{name:'Cart',repository:'git@git.example:work/cart.git',ref:'design',directory:'architecture',workspaceId:'workspace-design'})
  assert.equal(host.querySelector('[role="dialog"]'),null,'a deduplicated clone stays in the already-open project')
  gitAvailable=false
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  await act(async()=>projectControls.querySelector('[aria-label="Add project"]').click())
  gitFields=[...gitDialog().querySelectorAll('form input')]
  assert.equal(gitFields[1].value,'git@git.example:work/cart.git','the shared Git fields survive closing and reopening Add project')
  assert.equal(clone().getAttribute('aria-disabled'),'true')
  assert.match(gitDialog().textContent,/Cloning is unavailable in this session/)
  await act(async()=>clone().focus())
  assert.equal(document.activeElement,clone(),'hosted users can focus the checkout restriction')
  const requestsBeforeHostedClone=calls.length
  await click('Clone repository')
  assert.equal(calls.length,requestsBeforeHostedClone,'an unavailable checkout never falls back to snapshot')
  await enter(gitFields[1],'https://gitlab.com/group/subgroup/cart/-/tree/main')
  await click('Download snapshot')
  assert.match(host.querySelector('[role=alert]').textContent,/without credentials or a branch or file path/)
  assert.equal(calls.length,requestsBeforeHostedClone,'a GitLab branch page does not trigger a snapshot request')
  await enter(gitFields[1],'https://gitlab.com/group/subgroup/cart.git')
  const commit='a'.repeat(40)
  await enter(gitFields[2],commit)
  await click('Download snapshot')
  assert.equal(calls.at(-1).url,'/api/projects/git')
  assert.deepEqual(JSON.parse(calls.at(-1).init.body),{name:'Cart',repository:'https://gitlab.com/group/subgroup/cart.git',ref:commit,directory:'architecture',workspaceId:'workspace-design'})
  assert.match(host.textContent,/Discard unsaved changes/,'opening the new snapshot protects drafts')
  await click('Cancel')
  await act(async()=>gitDialog().querySelector('button[aria-label=Close]').click())
  localFoldersAvailable=true
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  await act(async()=>projectControls.querySelector('[aria-label="Add project"]').click())
  await click('Local')
  const localPanel=()=>host.querySelector('[role=tabpanel]:not([hidden])')
  const browse=()=>[...localPanel().querySelectorAll('button')].find(button=>button.textContent.trim()==='Browse…')
  const displayedDirectory=()=>localPanel().querySelector('input[readonly]').value
  const localPosts=()=>calls.filter(call=>call.url==='/api/projects/local')
  await enter(localPanel().querySelector('input[maxlength="120"]'),'Requested name')
  await click('Browse…')
  assert.ok(host.querySelector('.overlay[inert]'),'the Add project dialog is inert while the chooser is open')
  assert.equal(host.querySelectorAll('[role=dialog]').length,2)
  await click('plans')
  await click('models')
  await click('Select folder')
  assert.equal(displayedDirectory(),'plans / models')
  assert.ok(document.activeElement===browse(),'closing the chooser restores focus to Browse')
  assert.equal(localPosts().length,0,'selection never registers a directory')
  assert.equal(window.sessionStorage.getItem('skyview-local-folder-recents'),null)
  await click('Browse…')
  await click('Parent folder')
  await click('scratch')
  await click('Cancel')
  assert.equal(displayedDirectory(),'plans / models')
  assert.ok(document.activeElement===browse(),'closing the chooser restores focus to Browse')
  assert.equal(localPosts().length,0)
  assert.equal(window.sessionStorage.getItem('skyview-local-folder-recents'),null)
  await click('Open folder')
  assert.equal(localPosts().length,1)
  assert.deepEqual(JSON.parse(localPosts()[0].init.body),{root:'plans',path:'models',name:'Requested name',workspace:'workspace-design'})
  assert.deepEqual(JSON.parse(window.sessionStorage.getItem('skyview-local-folder-recents')),[{root:'plans',path:'models'}])
  assert.equal(host.querySelector('[role=dialog]'),null)
  assert.match(host.querySelector('#active-project option:checked').textContent,/Cart/)
  currentOrigin='local-folder'
  await act(async()=>root.render(React.createElement(ProjectBar,{sourceDirty:false,saving:false,onRepositoryAvailable})))
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  assert.deepEqual(repositoryAvailability,[false,true],'an existing checkout activates the repository panel')
  await click('Unregister folder')
  assert.match(host.querySelector('[role="dialog"]').textContent,/model files and SkyView history are kept/)
  await click('Cancel')
  assert.ok(!calls.some(call=>call.init.method==='DELETE'),'cancelling unregister keeps the registration')
  const api=await import(pathToFileURL(`${temp}/api.mjs`).href)
  dom.reconfigure({url:'http://localhost/?project=project-b'})
  await api.createFile('models/New.sysml')
  assert.deepEqual(JSON.parse(calls.at(-1).init.body),{name:'models/New.sysml'},'new files use the server starter')
  await api.createFile('models/Empty.sysml','')
  assert.equal(JSON.parse(calls.at(-1).init.body).content,'','explicit empty imports remain verbatim')
  await api.getFile('models/Plant.sysml')
  assert.equal(calls.at(-1).url,'/api/projects/project-a/files/models%2FPlant.sysml','old page cannot retarget outstanding requests')
  const entered=[]
  const newFile=React.createElement(NewFileModal,{sourceFile:'models/Cart.sysml',sourceElementId:'Cart::wheels',
   onClose:()=>root.render(null),onCreate:async name=>entered.push(name)})
  const fileInput=()=>host.querySelector('[role="dialog"] input')
  await act(async()=>root.render(newFile))
  assert.equal(calls.at(-1).url,fileOptions,'suggestions use the selected source and element within the current project')
  assert.equal(fileInput().value,'models/cart-wheels.sysml')
  assert.match(host.querySelector('[role="dialog"] .form-hint').textContent,/Starter package CartWheels/)
  await act(async()=>root.render(null))
  delayFileSuggestion=true
  await act(async()=>root.render(newFile))
  await enter(fileInput(),'models/my-file.sysml')
  await act(async()=>resolveLateSuggestion())
  assert.equal(fileInput().value,'models/my-file.sysml','late guidance leaves the typed path in place')
  await act(async()=>host.querySelector('form').dispatchEvent(new dom.window.Event('submit',{bubbles:true,cancelable:true})))
  assert.deepEqual(entered,['models/my-file.sysml'],'the dialog submits the user’s editable filename')
  await act(async()=>root.unmount());root=null
 } finally {
  if(root) await act(async()=>root.unmount())
  await rm(temp,{recursive:true,force:true});dom.window.close()
  for(const [name,descriptor] of saved){if(descriptor)Object.defineProperty(globalThis,name,descriptor);else delete globalThis[name]}
  globalThis.fetch=previousFetch;globalThis.IS_REACT_ACT_ENVIRONMENT=previousAct
 }
})

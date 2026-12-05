import assert from 'node:assert/strict'
import test from 'node:test'
import { mkdtemp, rm } from 'node:fs/promises'
import { pathToFileURL, fileURLToPath } from 'node:url'
import { build } from 'esbuild'
import { JSDOM } from 'jsdom'

test('Project settings owns bundle switching and the footer reports the active checker status', async()=>{
 const dom=new JSDOM('<div id="root"></div>')
 const saved=new Map()
 for(const name of ['window','document','navigator','HTMLElement','Element','Node','fetch','IS_REACT_ACT_ENVIRONMENT'])saved.set(name,Object.getOwnPropertyDescriptor(globalThis,name))
 for(const name of ['window','document','navigator','HTMLElement','Element','Node'])Object.defineProperty(globalThis,name,{configurable:true,value:dom.window[name]})
 globalThis.IS_REACT_ACT_ENVIRONMENT=true
 const published={release:'2026-04',status:'published',publishedAt:'2026-05-14T22:20:29Z',url:'https://github.com/Systems-Modeling/SysML-v2-Release/releases/tag/2026-04',
  editions:[{name:'SysML',version:'2.0',document:'formal/26-03-02',url:'https://www.omg.org/spec/SysML/2.0/Language/PDF'},
   {name:'KerML',version:'1.0',document:'formal/26-03-01',url:'https://www.omg.org/spec/KerML/1.0/PDF'}]}
 const preview={release:'2026-09.1',status:'preview',publishedAt:'2026-10-30T21:58:00Z',
  editions:[{name:'SysML',version:'2.1'},{name:'KerML',version:'1.1'}]}
 const upstream={...published,release:'2026-11',publishedAt:'2026-11-29T00:00:00Z'}
 let result={release:{release:'2026-04',specification:'SysML 2.0 / KerML 1.0',specificationStatus:'published',releaseCommit:'commit-id'},
  bundle:published,pin:{release:''},defaultRelease:'2026-04',available:[published,preview],state:'verified',lockSHA256:'lock-id',adapterSHA256:'adapter-id',scope:'Static checks'}
 let fail=false
 let attempt=0
 globalThis.fetch=async(url,init)=>{
  if(url==='/api/standards/updates')return {ok:true,json:async()=>({published:upstream,
   app:{version:'v0.4.0',newer:true,url:'https://github.com/Rexus/SkyView/releases/tag/v0.4.0'}})}
  if(url==='/api/projects/other/standards') return {ok:true,json:async()=>({...result,bundle:published,available:undefined,
   state:'verified',error:undefined,pin:{release:'2026-04'}})}
  assert.equal(url,'/api/projects/example/standards')
  if(fail)throw new Error('Disconnected')
  if(init.method==='PUT'){
   assert.deepEqual(JSON.parse(init.body),{release:'2026-09.1'})
   if(++attempt===1)return {ok:false,json:async()=>({error:'Project has errors',diagnostics:[{file:'Demo.sysml',line:2,severity:'error',message:'Unknown type'}]})}
   result={...result,bundle:preview,pin:{release:'2026-09.1'},release:{...result.release,release:'2026-09.1'}}
  }
  return {ok:true,json:async()=>result}
 }
 const temp=await mkdtemp(fileURLToPath(new URL('./.standards-version-',import.meta.url)))
 let root
 try{
  await build({entryPoints:[fileURLToPath(new URL('../src/components/StandardsVersion.tsx',import.meta.url))],outfile:`${temp}/view.mjs`,bundle:true,packages:'external',format:'esm',platform:'node',jsx:'automatic'})
  const {createElement,act,useState}=await import('react')
  const {createRoot}=await import('react-dom/client')
  const {default:StandardsVersion,ProjectStandards}=await import(pathToFileURL(`${temp}/view.mjs`).href)
  const host=document.querySelector('#root');root=createRoot(host)
  let settingsTrigger
  function Workbench({sourceBusy=false,project='example',offline=false}){
   const [info,setInfo]=useState()
   const [updates,setUpdates]=useState()
   return [createElement('aside',{key:'settings'},createElement(ProjectStandards,{projectId:project,onIdentity:setInfo,onUpdates:setUpdates,sourceBusy})),
    createElement('footer',{key:'status'},createElement(StandardsVersion,{info,updates:offline?{disabled:true}:updates,
     onOpen:trigger=>{settingsTrigger=trigger}}))]
  }
  await act(async()=>root.render(createElement(Workbench)))
  const badge = () => host.querySelector('[data-testid="standards-version"]')
  const tooltip = () => document.getElementById(badge().getAttribute('aria-describedby'))
  assert.match(badge().textContent, /SysML 2.0 \/ KerML 1.0 · 2026-04.*Latest$/)
  assert.equal(badge().querySelector('.badge-success').textContent, 'Latest', 'a newer preview or unconfigured upstream release preserves the supported bundle status')
  assert.match(badge().getAttribute('aria-label'), /KerML 1.0.*Open Project settings/)
  assert.equal(tooltip().getAttribute('role'), 'tooltip')
  assert.equal(tooltip().hidden, true)
  await act(async()=>badge().focus())
  assert.equal(tooltip().hidden, false)
  assert.match(tooltip().textContent, /Verified locally.*Build default.*Latest supported published bundle.*Latest upstream published bundle 2026-11/)
  await act(async()=>badge().dispatchEvent(new dom.window.KeyboardEvent('keydown',{key:'Escape',bubbles:true})))
  assert.equal(tooltip().hidden, true)
  assert.equal(document.activeElement, badge())
  await act(async()=>badge().blur())
  await act(async()=>badge().dispatchEvent(new dom.window.PointerEvent('pointerover',{bubbles:true})))
  assert.equal(tooltip().hidden, false)
  await act(async()=>tooltip().dispatchEvent(new dom.window.PointerEvent('pointerout',{bubbles:true})))
  assert.equal(tooltip().hidden, true)
  await act(async()=>badge().click())
  assert.equal(settingsTrigger,badge())
  assert.equal(host.querySelector('footer details, footer select, footer [aria-label="Project standards"]'),null)
  assert.match(host.querySelector('aside').textContent, /Published 2026-05-14.*SkyView update\s+v0.4.0/)
  assert.equal(host.querySelector('aside a[href="https://www.omg.org/spec/KerML/1.0/PDF"]').textContent,'formal/26-03-01')
  assert.match(host.textContent,/Update available\s+2026-11/)
  await act(async()=>root.render(createElement(Workbench,{offline:true})))
  assert.match(badge().textContent,/Unknown/)
  assert.ok(badge().querySelector('.badge-muted'))
  assert.match(tooltip().textContent, /Release freshness unknown.*Update checks are off/)
  result={...result,available:[published,preview,upstream]}
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  assert.equal(badge().querySelector('.badge-warning').textContent, 'Legacy')
  assert.match(tooltip().textContent,/Newer configured bundle 2026-11/)
  const picker = host.querySelector('select')
  await act(async()=>root.render(createElement(Workbench,{sourceBusy:true})))
  assert.equal(picker.disabled,true)
  await act(async()=>root.render(createElement(Workbench)))
  await act(async()=>{picker.value='2026-09.1'; picker.dispatchEvent(new dom.window.Event('change',{bubbles:true}))})
  const switchBundle = () => act(async()=>host.querySelector('form').dispatchEvent(new dom.window.Event('submit',{bubbles:true,cancelable:true})))
  await switchBundle()
  assert.match(host.textContent,/Demo.sysml:2 Unknown type/)
  assert.match(badge().textContent,/2026-04/)
  await switchBundle()
  assert.match(badge().textContent,/2026-09.1PreviewUnknown/)
  assert.match(tooltip().textContent, /Project pin.*Release freshness unknown/)
  result={...result,state:'unavailable',error:'Checksum mismatch'}
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  assert.match(tooltip().textContent, /Checker unavailable.*Checksum mismatch/)
  assert.match(host.querySelector('aside [role="alert"]').textContent, /Checksum mismatch/)
  assert.ok(badge().querySelector('.badge-danger'))
  await act(async()=>root.render(createElement(Workbench,{project:'other'})))
  assert.match(badge().textContent,/2026-04Unknown/)
  assert.doesNotMatch(badge().textContent,/2026-09.1|Unavailable/)
  assert.equal(host.querySelector('aside select option:disabled')?.value,'2026-04')
  await act(async()=>root.render(createElement(Workbench)))
  fail=true
  await act(async()=>window.dispatchEvent(new dom.window.Event('focus')))
  assert.match(badge().getAttribute('aria-label'), /Standards · Unavailable/)
  assert.match(host.querySelector('aside [role="alert"]').textContent, /Disconnected/)
  await act(async()=>root.render(createElement(StandardsVersion)))
  assert.equal(badge().querySelector('.badge-muted').textContent, 'Checking…')
  assert.equal(badge().getAttribute('aria-disabled'), 'true')
  await act(async()=>badge().focus())
  assert.equal(tooltip().hidden, false, 'standards details stay reachable without a project')
 }finally{
  if(root){const {act}=await import('react');await act(async()=>root.unmount())}
  await rm(temp,{recursive:true,force:true});dom.window.close()
  for(const [name,value]of saved){if(value)Object.defineProperty(globalThis,name,value);else delete globalThis[name]}
 }
})

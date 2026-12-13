import test from 'node:test'
import assert from 'node:assert/strict'
import { fileURLToPath } from 'node:url'
import { build } from 'esbuild'

const bundle = await build({
  entryPoints: [fileURLToPath(new URL('../src/api.ts', import.meta.url))],
  bundle: true, write: false, format: 'esm',
  banner: { js: 'const document = { querySelector: () => null }, location = { search: "?project=example" }' },
})
const api = await import('data:text/javascript;base64,' + Buffer.from(bundle.outputFiles[0].contents).toString('base64'))
const open = api.getFileForNavigation
const saved = (name, version, content = '') => Response.json({
  name, revision: 'same-file', projectionRevision: version, content, model: { elements: [] },
}, { headers: { ETag: '"' + version + '"' } })
const unchanged = etag => new Response(null, { status: 304, headers: { ETag: etag } })

test.beforeEach(() => api.invalidateFileNavigationReads())

test('navigation reuses a document only after a matching server check, including sibling changes', async t => {
  const file = 'models/A.sysml'
  const replies = [saved(file, 'a'), saved('B.sysml', 'a'), unchanged('"a"'), saved(file, 'b'),
    saved(file, 'plain'), unchanged('"b"'), Response.json({ error: 'gone' }, { status: 404 })]
  const calls = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(init.cache, 'no-store')
    calls.push([url, init.headers['SkyView-Projection-Revision'], init.headers['If-None-Match']])
    return replies.shift()
  })
  const first = open(file)
  assert.equal(open(file), first, 'simultaneous consumers share the read')
  const original = await first
  await open('B.sysml', 'a')
  assert.equal(await open(file, 'a'), original)
  const changed = await open(file, 'a')
  assert.equal(changed.projectionRevision, 'b')
  assert.equal((await api.getFile(file)).projectionRevision, 'plain')
  assert.equal(await open(file, 'b'), changed)
  await assert.rejects(open(file), { status: 404 })
  assert.deepEqual(calls[0], ['/api/projects/example/files/models%2FA.sysml', 'observed', undefined])
  assert.deepEqual(calls.map(call => call[2]), [undefined, undefined, '"a"', '"a"', undefined, '"b"', '"b"'])
  assert.equal(calls[2][1], 'a')
  assert.equal(calls[4][1], undefined, 'explicit reloads do not request the observed snapshot')
})

test('invalidated and superseded reads cannot replace a newer document', async t => {
  let release
  const delayed = new Promise(resolve => { release = resolve })
  const tags = []
  const replies = [delayed, saved('A.sysml', 'new'), unchanged('"new"'),
    saved('A.sysml', 'restored'), unchanged('"different"')]
  t.mock.method(globalThis, 'fetch', async (_, init) => {
    tags.push(init.headers['If-None-Match'])
    return replies.shift()
  })
  const old = open('A.sysml', 'old')
  const next = await open('A.sysml', 'new')
  release(saved('A.sysml', 'old'))
  await old
  assert.equal(await open('A.sysml'), next)
  api.invalidateFileNavigationReads()
  const pending = open('A.sysml')
  api.invalidateFileNavigationReads()
  await pending
  await assert.rejects(open('A.sysml'), { status: 304 })
  assert.deepEqual(tags, [undefined, undefined, '"new"', undefined, undefined])
})

test('navigation bounds retained documents and skips unversioned responses', async t => {
  const tags = []
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    const name = url.split('/').at(-1)
    tags.push(init.headers['If-None-Match'])
    if (name === 'draft') return saved(name, undefined)
    return saved(name, name, name.startsWith('large') ? 'x'.repeat(7 << 20) : '')
  })
  for (const file of ['a', 'b', 'c', 'd', 'a', 'e', 'b', 'draft', 'draft', 'large1', 'large2', 'large1']) {
    await open(file)
  }
  assert.deepEqual(tags.flatMap(tag => tag ? [tag] : []), ['"a"'])
})

test('project inventory reuse is opt-in', async t => {
  const paths = []
  t.mock.method(globalThis, 'fetch', async url => {
    paths.push(url)
    return Response.json({ entries: [] })
  })
  const { signal } = new AbortController()
  await api.listProjectTree(signal, true)
  await api.listProjectTree(signal)
  assert.deepEqual(paths, ['/api/projects/example/tree?observed=1', '/api/projects/example/tree'])
})

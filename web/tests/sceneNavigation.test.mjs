import test from 'node:test'
import assert from 'node:assert/strict'
import { previewScene } from '../src/diagramScene.ts'

const receipt = 'SkyView-Scene-Revision'
const response = (tag, drawing) => Response.json({ svg: drawing }, { headers: { [receipt]: tag } })
const confirmed = tag => new Response(null, { status: 204, headers: { [receipt]: tag } })

test('only server-confirmed saved scenes are reused across view switches', async t => {
  const replies = [response('a', 'original'), response('b', 'second'), confirmed('a'),
    response('draft', 'draft'), response('c', 'new colours'), confirmed('wrong'),
    Response.json({ error: 'model changed' }, { status: 409 })]
  const tags = []
  t.mock.method(globalThis, 'fetch', async (_, init) => {
    tags.push(init.headers[receipt])
    assert.equal(init.headers['If-Match'], 'source')
    return replies.shift()
  })
  const open = (view, saved = true) => previewScene('/preview?view=' + view, '{}',
    { 'If-Match': 'source' }, new AbortController().signal, saved)
  const initial = await open('first')
  await open('second')
  const restored = await open('first')
  assert.deepEqual(restored, initial)
  assert.notEqual(restored, initial, 'a confirmed layout resets transient canvas positions')
  assert.equal((await open('first', false)).svg, 'draft')
  assert.equal((await open('first')).svg, 'new colours')
  await assert.rejects(open('first'), /could not be verified/)
  await assert.rejects(open('first'), /model changed/)
  assert.deepEqual(tags, [undefined, undefined, 'a', undefined, 'a', 'c', 'c'])
})

test('large, cancelled and evicted scenes must be fetched in full', async t => {
  t.mock.method(globalThis, 'fetch', async (url, init) => {
    assert.equal(init.headers[receipt], undefined)
    return response('tag', url === 'large' ? 'x'.repeat(512 * 1024) : 'drawing')
  })
  const open = (url, signal = new AbortController().signal) => previewScene(url, '{}', {}, signal, true)
  await open('cancelled', AbortSignal.abort())
  for (const key of ['cancelled', 'large', 'large', '1', '2', '3', '4', '5', '6', '7', '1']) await open(key)
})

import assert from 'node:assert/strict'
import test from 'node:test'
import { recentProjectLocation, rememberProjectLocation } from '../src/recentProjects.ts'

test('local project location follows its workspace and project and expires old entries', () => {
  const contents = new Map()
  const original = Object.getOwnPropertyDescriptor(globalThis, 'sessionStorage')
  Object.defineProperty(globalThis, 'sessionStorage', { configurable: true, value: {
    getItem: key => contents.get(key) ?? null,
    setItem: (key, value) => contents.set(key, value),
  } })
  try {
    const first = JSON.stringify(['default', 'cart'])
    const second = JSON.stringify(['test', 'cart'])
    const firstLocation = { file: 'models/Cart.sysml', view: 'overview', mode: 'split' }
    const secondLocation = { file: 'Rig.sysml', scope: 'Model::rig', mode: 'diagram' }
    rememberProjectLocation(first, firstLocation)
    rememberProjectLocation(second, secondLocation)
    assert.deepEqual(recentProjectLocation(first), firstLocation)
    assert.deepEqual(recentProjectLocation(second), secondLocation)
    for (let i = 0; i < 12; i++) rememberProjectLocation(`project-${i}`, firstLocation)
    assert.equal(recentProjectLocation(first), undefined)
    assert.equal(recentProjectLocation(second), undefined)
    assert.deepEqual(recentProjectLocation('project-11'), firstLocation)
    contents.set('skyview-local-project-locations', 'invalid')
    assert.equal(recentProjectLocation('project-11'), undefined)
  } finally {
    if (original) Object.defineProperty(globalThis, 'sessionStorage', original)
    else Reflect.deleteProperty(globalThis, 'sessionStorage')
  }
})

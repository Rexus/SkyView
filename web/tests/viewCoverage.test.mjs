import assert from 'node:assert/strict'
import test from 'node:test'
import { coverageGaps, hasCoverageGap, matchingCoverageEntries } from '../src/viewCoverage.ts'

const entries = [
  { key: 'file:modules%2Fmodel+one.sysml#System::A', name: 'System::A', kind: 'element', status: 'represented',
    views: [{ file: 'diagrams/System.sysml', id: 'overview', name: 'Overview', status: 'represented' }] },
  { key: 'file:modules%2Fmodel+one.sysml#System::B', name: 'System::B', kind: 'element', status: 'represented', views: [] },
  { key: 'file:modules%2Fmodel+one.sysml#System::link', name: 'System::link', kind: 'relationship', status: 'omitted',
    views: [{ file: 'diagrams/System.sysml', id: 'overview', name: 'Overview', status: 'omitted' }] },
  { key: 'file:modules%2Fmodel+one.sysml#System::unknown', name: 'System::unknown', kind: 'element', status: 'unknown', views: [] },
]

test('marks gaps by native identity without inheriting coverage from endpoints', () => {
  const gaps = coverageGaps({ state: 'pending', entries })
  const file = 'modules/model+one.sysml'
  assert.equal(hasCoverageGap(gaps, { file, qname: 'System::A' }), false)
  assert.equal(hasCoverageGap(gaps, { file, qname: 'System::link' }), true)
  assert.equal(hasCoverageGap(gaps, { file: 'other.sysml', qname: 'System::link' }), false)
  assert.equal(hasCoverageGap(gaps, { file, qname: 'System::unknown' }), false)
})

test('filters by result, declaration or matching saved-view path', () => {
  assert.deepEqual(matchingCoverageEntries(entries, '  Diagrams/System.sysml ', 'all'), [entries[0], entries[2]])
  assert.deepEqual(matchingCoverageEntries(entries, 'relationship', 'all'), [entries[2]])
  assert.deepEqual(matchingCoverageEntries(entries, 'overview', 'omitted'), [entries[2]])
  assert.deepEqual(matchingCoverageEntries(entries, '', 'unknown'), [entries[3]])
})

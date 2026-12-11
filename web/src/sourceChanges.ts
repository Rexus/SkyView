import { ChangeSet, RangeSet, StateEffect, StateField, Text } from '@codemirror/state'
import { gutter, GutterMarker } from '@codemirror/view'

export const setSavedSource = StateEffect.define<string>()
type ChangeMark = { kind?: 'added' | 'modified'; deleted?: 'above' | 'below' }

class SourceChangeMarker extends GutterMarker {
  private readonly mark: ChangeMark
  constructor(mark: ChangeMark) {
    super()
    this.mark = mark
  }
  eq(other: SourceChangeMarker) {
    return this.mark.kind === other.mark.kind && this.mark.deleted === other.mark.deleted
  }
  toDOM() {
    const marker = document.createElement('span')
    const { kind, deleted } = this.mark
    marker.className = 'cm-source-change' + (kind ? ' cm-source-change--' + kind : '')
    if (deleted) marker.dataset.deleted = deleted
    marker.title = [kind === 'added' ? 'Added line' : kind === 'modified' ? 'Modified line' : '',
      deleted ? `Lines deleted ${deleted}` : ''].filter(Boolean).join(' · ')
    return marker
  }
}

export function sourceDifference(before: string, after: string) {
  if (before === after) return undefined
  let from = 0, to = before.length, end = after.length
  while (from < to && from < end && before[from] === after[from]) from++
  while (to > from && end > from && before[to - 1] === after[end - 1]) { to--; end-- }
  return { from, to, end }
}

function changesFrom(saved: Text, current: Text) {
  const difference = sourceDifference(saved.toString(), current.toString())
  if (!difference) return ChangeSet.empty(saved.length)
  const { from, to, end } = difference
  return ChangeSet.of({ from, to, insert: current.slice(from, end) }, saved.length)
}

function markChanges(saved: Text, current: Text, changes: ChangeSet): RangeSet<GutterMarker> {
  const hunks: { oldStart: number; oldEnd: number; start: number; end: number }[] = []
  changes.iterChanges((oldFrom, oldTo, from, to) => {
    const hunk = {
      oldStart: saved.lineAt(oldFrom).number, oldEnd: saved.lineAt(oldTo).number,
      start: current.lineAt(from).number, end: current.lineAt(to).number,
    }
    const previous = hunks.at(-1)
    if (previous && (previous.oldEnd >= hunk.oldStart || previous.end >= hunk.start)) {
      previous.oldEnd = hunk.oldEnd
      previous.end = hunk.end
    } else hunks.push(hunk)
  })
  const marks = new Map<number, ChangeMark>()
  const add = (line: number, mark: ChangeMark) => {
    const position = current.line(line).from
    marks.set(position, { ...marks.get(position), ...mark })
  }
  for (let { oldStart, oldEnd, start, end } of hunks) {
    if (!saved.length) oldEnd = 0
    if (!current.length) end = 0
    // A character-level edit can include the neighbouring line across a newline.
    // Trim matching complete lines before deciding whether lines were added or removed.
    while (oldStart <= oldEnd && start <= end && saved.line(oldStart).text === current.line(start).text) {
      oldStart++
      start++
    }
    while (oldStart <= oldEnd && start <= end && saved.line(oldEnd).text === current.line(end).text) {
      oldEnd--
      end--
    }
    for (let line = start; line <= end; line++) {
      const original = oldStart + line - start
      if (original > oldEnd) add(line, { kind: 'added' })
      else if (saved.line(original).text !== current.line(line).text) add(line, { kind: 'modified' })
    }
    if (oldEnd - oldStart > end - start) {
      const boundary = end + 1
      add(Math.min(boundary, current.lines), { deleted: boundary > current.lines ? 'below' : 'above' })
    }
  }
  return RangeSet.of([...marks].map(([position, mark]) => new SourceChangeMarker(mark).range(position)), true)
}

export const unsavedSourceLines = StateField.define({
  create: state => ({
    saved: state.doc,
    changes: ChangeSet.empty(state.doc.length),
    markers: RangeSet.empty as RangeSet<GutterMarker>,
  }),
  update(value, transaction) {
    const baseline = transaction.effects.find(effect => effect.is(setSavedSource))
    if (!baseline && !transaction.docChanged) return value
    const saved = baseline ? Text.of(baseline.value.split('\n')) : value.saved
    const current = transaction.newDoc
    if (saved.eq(current)) return { saved, changes: ChangeSet.empty(saved.length), markers: RangeSet.empty }
    const changes = baseline ? changesFrom(saved, current) : value.changes.compose(transaction.changes)
    return { saved, changes, markers: markChanges(saved, current, changes) }
  },
})

export const sourceChangeGutter = gutter({
  class: 'cm-source-changeGutter',
  markers: view => view.state.field(unsavedSourceLines).markers,
  renderEmptyElements: true,
})

import type { SharedView } from './sharedViews'
import type { LayoutNode } from './types'

export type LayoutMove = { before: SharedView; after: SharedView; refit: boolean; order?: number }
export type HistoryStep = 'record' | 'undo' | 'redo'
export type MoveStacks<T = LayoutMove> = { undo: T[]; redo: T[] }

export type ViewHistories = Record<string, MoveStacks>
export type BoxPositions = Record<string, LayoutNode>
export type PlacementMove = { before: BoxPositions; after: BoxPositions; order?: number }
export type PlacementHistory = MoveStacks<PlacementMove> & { positions?: BoxPositions }
export type MoveHistoryActions = { undoMove?: () => void | Promise<void>; redoMove?: () => void | Promise<void>;
  undoOrder?: number; redoOrder?: number; moveHistoryBusy?: boolean }

export const emptyMoves = { undo: [], redo: [] } satisfies MoveStacks

export function sameLayout(a?: SharedView, b?: SharedView) {
 return a === b || JSON.stringify(a) === JSON.stringify(b)
}

export function stepMoves<T>(stacks: MoveStacks<T>, move: T, step: HistoryStep): MoveStacks<T> {
 const undo = stacks.undo.filter(entry => entry !== move)
 const redo = stacks.redo.filter(entry => entry !== move)
 switch (step) {
  case 'record': return { ...stacks, undo: [...undo.slice(-39), move], redo: [] }
  case 'undo': return { ...stacks, undo, redo: [...redo.slice(-39), move] }
  case 'redo': return { ...stacks, undo: [...undo.slice(-39), move], redo }
 }
}

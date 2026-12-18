export type Severity = 'error' | 'warning' | 'info'

export interface Diagnostic {
  source?: string
  range?: Span // Half-open UTF-8 byte offsets in the validated source.
  hint?: string
  severity: Severity
  message: string
  line: number
  column: number
  elementId?: string
}

export interface Span {
  start: number
  end: number
}

export interface Spans {
  decl: Span
  name: Span
  shortName?: Span
  type: Span
  specializes: Span
  expression: Span
  value: Span
  multiplicity?: Span
  ordered?: Span
  nonunique?: Span
  doc: Span
  docDecl: Span
  bodyOpen: number
  bodyClose: number
}

export interface DocumentationAnnotation {
  name?: string
  shortName?: string
  locale?: string
  text: string
  comment: Span
  declaration: Span
}

export interface TextualRepresentation {
  language: string
  text: string
  source: string
  declaration: Span
}

export interface SysmlElement {
  file?: string
  declarationId?: string
  shortName?: string
  expression?: string
  textualRepresentations?: TextualRepresentation[]
  constraintRole?: string
  valueId?: string
  implicit?: boolean
  negated?: boolean
  id: string
  name: string
  kind: string
  isDef: boolean
  type?: string
  specializes?: string
  redefines?: string
  doc?: string
  docResolved?: string
  documentation?: DocumentationAnnotation[]
  annotation?: { text?: string; locale?: string; targets?: { reference: string; id?: string }[] }
  parentId: string
  qname: string
  line: number
  col: number
  value?: string
  multiplicity?: string
  ordered?: boolean
  nonunique?: boolean
  direction?: string
  source?: string
  target?: string
  requirement?: string
  satisfier?: string
  typeId?: string
  specializesId?: string
  specializesIds?: string[]
  sourceId?: string
  targetId?: string
  sourceNodeId?: string
  targetNodeId?: string
  sourcePortId?: string
  targetPortId?: string
  sourceOccurrenceId?: string
  targetOccurrenceId?: string
  sourceDiagramIds?: string[]
  targetDiagramIds?: string[]
  sourceDiagramPortAlias?: string
  targetDiagramPortAlias?: string
  requirementId?: string
  satisfierId?: string
  children?: string[]
  spans: Spans
}

export interface SysmlModel {
  rootId: string
  rootName: string
  elements: SysmlElement[]
  external?: SysmlElement[]
  occurrences?: Record<string, SysmlElement>
  imports?: string[]
  diagnostics: Diagnostic[]
}

export interface FileResponse {
  addedElementId?: string
  addedRelationshipId?: string
  renamedElementId?: string
  renameUndoToken?: string
  projectEditToken?: string
  affectedViewFiles?: string[]
  movedElementId?: string
  name: string
  content: string
  model: SysmlModel
  diagnostics: Diagnostic[]
  revision: string
  projectionRevision?: string
  diagramNodes?: Record<string, import('./diagramScene').SceneNode>
}

export interface FileInfo {
  name: string
  size: number
  modified: string
}

export type Tab = 'grid' | 'diagram' | 'requirements' | 'source' | 'split'
export type DiagramMode = 'interconnection' | 'containment'

export interface LayoutNode {
  x: number
  y: number
}

export interface DiagramNote {
  id: string
  targetId: string
  text: string
  x: number
  y: number
}

export interface LayoutFile {
  version?: number
  arrangements?: Record<string, import('./flowLayout').LayoutChoice>
  scopes?: Record<string, Partial<Record<DiagramMode, Record<string, LayoutNode>>>>
  routes?: Record<string, Partial<Record<DiagramMode, import('./connectorRoutes').RouteEdits>>>
  connectorLabels?: Record<string, Partial<Record<DiagramMode, import('./connectorRoutes').LabelEdits>>>
  notes?: Record<string, DiagramNote>
}

export interface Revision {
  id: string
  size: number
  savedAt: string
}

export interface Toast {
  id: number
  kind: 'success' | 'error' | 'info'
  message: string
}

export interface NativeValidation {
  status: 'passed' | 'failed' | 'unavailable'
  release: { release: string; specification: string; releaseContents: string }
  sourceSHA256: string
  filesChecked: number
  diagnostics: (Diagnostic & { file: string; code?: string })[]
  libraryDiagnostics?: (Diagnostic & { file: string; code?: string; origin?: string })[]
  error?: string
}

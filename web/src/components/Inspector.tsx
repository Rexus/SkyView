import { useCallback, useEffect, useId, useMemo, useRef, useState, type ReactNode } from 'react'
import {
  ArrowRight,
  Code2,
  Equal,
  Link2,
  PanelBottom,
  PanelLeft,
  PanelRight,
  Square,
  Trash2,
  X,
} from 'lucide-react'
import ActionMenu from './ActionMenu'
import CaseMembers from './CaseMembers'
import ConstraintDetails from './ConstraintDetails'
import { ElementDiagnostics } from './DiagnosticDetails'
import EditHistory from './EditHistory'
import ElementDocumentation, { DocumentationPreview } from './ElementDocumentation'
import RevertButton from './RevertButton'
import SaveButton from './SaveButton'
import { HelpLabel } from './HelpCenter'
import ToolbarButton from './ToolbarButton'
import TypeReferenceField, { type TypeSource } from './TypeReferenceField'
import type { ElementPatch, NewElement } from '../api'
import type { RealizationDefinition, RealizationLibrary } from '../projects'
import { compatibleRealizationDefinitions } from '../realizationLibrary'
import { typeText } from '../modelTypes'
import type { Diagnostic, SysmlElement, SysmlModel } from '../types'
import useDraftHistory from '../useDraftHistory'
import {
  byId,
  cx,
  elementDiagnostics,
  displayName,
  kindColor,
  kindLabel,
  multiplicityLabel,
  shortKind,
  satisfiesFor,
  editCapabilities,
  requirementConstraints,
  verificationCasesFor,
} from '../utils'

const placements = [
  ['left', 'Dock left', PanelLeft],
  ['right', 'Dock right', PanelRight],
  ['bottom', 'Dock below', PanelBottom],
  ['floating', 'Float', Square],
] as const
const endpointLabels: Partial<Record<string, string>> = { binding: 'Bound features', connection: 'Connect', interface: 'Interface ports' }
export type PropertiesPlacement = typeof placements[number][0]

interface Props {
  model: SysmlModel
  element: SysmlElement
  source?: TypeSource
  standardsVersion?: string
  placement?: PropertiesPlacement
  onPlacementChange?: (placement: PropertiesPlacement) => void
  onClose: () => void
  onPatch: (id: string, patch: ElementPatch) => Promise<boolean | void>
  onCreateCaseMember?: (member: NewElement) => Promise<void>
  onDelete: (id: string) => void
  onRename?: () => void
  renderRelationshipEditor?: (close: () => void) => ReactNode
  canStartRelationshipEdit?: boolean
  relationshipEditorOpen?: boolean
  onRelationshipEditorOpenChange?: (open: boolean) => void
  onShowInSource: () => void
  onShowDiagnostic?: (diagnostic: Diagnostic) => void
  onSelect: (id: string) => void
  readOnly?: boolean
  onOpenProjectFile?: (file: string, line?: number) => void
  realizationLibrary?: RealizationLibrary
  onOpenRealizationDefinition?: (definition: RealizationDefinition) => void
}

export default function Inspector({
  model,
  element,
  source,
  standardsVersion,
  placement = 'left',
  onPlacementChange,
  onClose,
  onPatch,
  onCreateCaseMember,
  onDelete,
  onRename,
  renderRelationshipEditor,
  canStartRelationshipEdit,
  relationshipEditorOpen,
  onRelationshipEditorOpenChange,
  onShowInSource,
  onShowDiagnostic,
  onSelect,
  readOnly,
  onOpenProjectFile,
  realizationLibrary,
  onOpenRealizationDefinition,
}: Props) {
  const nameId = useId()
  const multiplicityId = useId()
  const [saving, setSaving] = useState(false)
  const typeSpan = element.spans.type
  const savedType = useMemo(() => typeText(element, source?.content),
    [element.type, typeSpan?.start, typeSpan?.end, source?.content])
  const saved = useMemo(() => ({
    type: savedType,
    multiplicity: element.multiplicity ?? '',
    value: element.value ?? '',
    doc: element.doc ?? '',
    commentText: element.annotation?.text ?? '',
  }), [element.id, savedType, element.multiplicity, element.value, element.doc, element.annotation?.text])
  const history = useDraftHistory(saved, saving)
  const { edit } = history
  const { type, multiplicity, value, doc, commentText } = history.draft
  const editField = useCallback((field: keyof typeof saved, text: string) => {
    edit(field, draft => draft[field] === text ? draft : { ...draft, [field]: text })
  }, [edit])
  const editDoc = useCallback((text: string) => editField('doc', text), [editField])
  const editComment = useCallback((text: string) => editField('commentText', text), [editField])

  const isSatisfy = element.kind === 'satisfy'
  const isRequirement = element.kind === 'requirement'
  const isBinding = element.kind === 'binding'
  const capabilities = editCapabilities(element)
  const canName = capabilities.name && !readOnly
  const canValue = capabilities.value && !readOnly
  const canDoc = capabilities.doc
  const isComment = element.kind === 'comment' && element.annotation
  const canEditComment = !!isComment && !readOnly
  const canType = capabilities.type && !element.isDef && !readOnly
  const canMultiplicity = canName && !element.isDef && ['part', 'item', 'attribute', 'port'].includes(element.kind) &&
    (!saved.multiplicity || /^(?:\*|\d+(?:\s*\.\.\s*(?:\*|\d+))?)$/.test(saved.multiplicity.trim()))
  const typeDocumentation = byId(model, element.typeId)?.doc
  const constraints = isRequirement ? requirementConstraints(model, element) : []
  const assumptions = isRequirement ? requirementConstraints(model, element, 'assume') : []
  const verifications = isRequirement ? verificationCasesFor(model, element) : []
  const hasEndpoints = ['binding', 'connection', 'interface', 'dependency', 'flow', 'allocation', 'message', 'succession', 'first'].includes(element.kind) && !element.isDef
  const endpointsLabel = endpointLabels[element.kind] ?? 'Order / endpoints'
  const displayMultiplicity = multiplicityLabel(element)
  const multiplicityModifiers = [element.ordered && 'ordered', element.nonunique && 'nonunique'].filter(Boolean).join(' ')
  const issues = elementDiagnostics(model, element.id)
  const parent = byId(model, element.parentId)
  const declaredFile = element.file || source?.name
  const annotations = useMemo(() => [...model.elements, ...(model.external ?? [])].filter(candidate =>
    candidate.annotation?.targets?.some(target => target.id === element.id)), [model, element.id])
  const libraryDefinitions = compatibleRealizationDefinitions(realizationLibrary, element)
  const satisfies = useMemo(
    () => (isRequirement ? satisfiesFor(model, element) : []),
    [model, element, isRequirement],
  )

  const dirty =
    (canType && type !== saved.type) ||
    (canMultiplicity && multiplicity !== saved.multiplicity) ||
    (canValue && value !== (element.value ?? '')) ||
    (canDoc && doc !== (element.doc ?? '')) ||
    (canEditComment && commentText !== saved.commentText)
  useEffect(() => {
    if (dirty && relationshipEditorOpen) onRelationshipEditorOpenChange?.(false)
  }, [dirty, relationshipEditorOpen, onRelationshipEditorOpenChange])

  const save = async () => {
    if (!dirty || saving) return
    const patch: ElementPatch = { id: element.id }
    if (canType && type !== saved.type) patch.type = type
    if (canMultiplicity && multiplicity !== saved.multiplicity) patch.multiplicity = multiplicity
    if (canValue && value !== (element.value ?? '')) patch.value = value
    if (canDoc && doc !== (element.doc ?? '')) patch.doc = doc
    if (canEditComment && commentText !== saved.commentText) patch.commentText = commentText
    setSaving(true)
    try {
      await onPatch(element.id, patch)
    } finally {
      setSaving(false)
    }
  }

  const PositionIcon = placements.find(([position]) => position === placement)![2]

  return (
    <aside id="element-properties" className="inspector" aria-label="Element properties" data-placement={placement}
      onBlur={history.finishEdit} onKeyDownCapture={history.onKeyDown}>
      <div className="inspector-head">
        <span
          className="kind-dot"
          style={{
            width: 10,
            height: 10,
            borderRadius: 3,
            background: kindColor(element),
            marginTop: 5,
            flex: '0 0 auto',
          }}
        />
        <div className="inspector-title">
          <h3>{displayName(element)}</h3>
          <div className="qname">{element.qname || 'root'}</div>
        </div>
        {onPlacementChange && <ActionMenu label="Properties position" iconOnly className="inspector-position"
          trigger={<PositionIcon size={15} aria-hidden="true" />}>
          {placements.map(([position, label, Icon]) =>
            <button key={position} type="button" aria-pressed={position === placement} onClick={event => {
              event.currentTarget.closest('details')?.querySelector('summary')?.focus()
              onPlacementChange(position)
            }}><Icon size={14} aria-hidden="true" />{label}</button>)}
        </ActionMenu>}
        <button type="button" className="icon-button tooltip" onClick={onClose} aria-label="Close properties" data-tip="Close properties">
          <X size={15} aria-hidden="true" />
        </button>
      </div>

      <div className="inspector-toolbar" role="toolbar" aria-label="Element actions">
        {!readOnly && <EditHistory label="Properties edit history" onUndo={history.onUndo} onRedo={history.onRedo}>
          <RevertButton disabled={!dirty || saving} onClick={() => edit('revert', () => saved)} />
          <SaveButton disabled={!dirty} saving={saving} onClick={() => void save()} />
        </EditHistory>}
        <ToolbarButton icon={Code2} label="Show in Code" onClick={onShowInSource} />
      </div>

      <div className="inspector-body">
        <div style={{ display: 'flex', gap: 6, flexWrap: 'wrap' }}>
          <span className="badge badge-kind" style={{ ['--kind-color' as string]: kindColor(element) }}>
            {kindLabel(element)}
          </span>
          {element.line > 0 && <span className="badge badge-muted">line {element.line}</span>}
        </div>
        <ElementDiagnostics issues={issues} onOpen={onShowDiagnostic} />

        {parent && (
          <div className="field">
            <span className="field-label">Contained in</span>
            <button
              className="chip"
              style={{ alignSelf: 'flex-start' }}
              onClick={() => onSelect(parent.id)}
            >
              <span className="dot" style={{ background: kindColor(parent) }} />
              {displayName(parent)}
              <span style={{ color: 'var(--text-dim)', fontSize: 9 }}>{shortKind(parent)}</span>
            </button>
          </div>
        )}

        {declaredFile && (
          <div className="field">
            <span className="field-label">Source file</span>
            {onOpenProjectFile
              ? <button className="chip mono" onClick={() => onOpenProjectFile(declaredFile, element.line)}>{declaredFile}</button>
              : <span className="field-value mono">{declaredFile}</span>}
          </div>
        )}

        {canName && (
          <div className="field">
            <HelpLabel label="Name" htmlFor={nameId} topic="edit-element-properties" />
            <input id={nameId} className="input" value={element.name} readOnly />
            {onRename && <button className="btn btn-xs" type="button" disabled={dirty || saving} onClick={onRename}>
              Rename symbol…
            </button>}
          </div>
        )}

        {canType && (
          <TypeReferenceField key={JSON.stringify([source?.revision, standardsVersion])}
            element={element} model={model} value={type} disabled={saving}
            source={source} standardsVersion={standardsVersion} onChange={text => editField('type', text)} />
        )}

        {!canType && element.type && (
          <div className="field"><span className="field-label">{element.kind === 'message' ? 'Payload type' : 'Type'}</span>
            <EndpointChip id={element.typeId} label={element.type} model={model} onSelect={onSelect} />
          </div>
        )}
        {canMultiplicity ? <div className="field">
          <HelpLabel label="Multiplicity" htmlFor={multiplicityId} topic="edit-element-properties" />
          <input id={multiplicityId} className="input mono" value={multiplicity} disabled={saving}
            onChange={event => editField('multiplicity', event.target.value)} spellCheck={false} placeholder="e.g. 0..*" />
          {multiplicityModifiers && <div className="field-value mono">{multiplicityModifiers}</div>}
        </div> : displayMultiplicity && <div className="field">
          <span className="field-label">Multiplicity</span>
          <div className="field-value mono">{displayMultiplicity}</div>
        </div>}
        {element.kind === 'constraint' && <ConstraintDetails key={'constraint:' + element.id} includeDocumentation={false} groups={[
          { label: element.constraintRole === 'require' ? 'Required constraint' : element.constraintRole === 'assume' ? 'Assumed constraint' : 'Constraint',
            entries: [element] },
        ]} />}
        {isRequirement && <ConstraintDetails key={'constraint:' + element.id} onSelect={onSelect} groups={[
          { label: 'Required constraints', entries: constraints }, { label: 'Assumptions', entries: assumptions },
        ]} />}
        {verifications.length > 0 && (
          <div className="field"><span className="field-label">Planned verification · no results recorded</span>
            {verifications.map(v => <button className="chip" key={v.id} onClick={() => onSelect(v.id)}>{displayName(v)}</button>)}
          </div>
        )}
        {element.kind === 'verify' && (
          <div className="field"><span className="field-label">Verification target</span>
            <EndpointChip id={element.requirementId} label={element.requirement} model={model} onSelect={onSelect} />
          </div>
        )}
        <CaseMembers key={'case-members:' + element.id} element={element} model={model} onSelect={onSelect}
          disabled={dirty || saving || !canStartRelationshipEdit} onCreate={readOnly ? undefined : onCreateCaseMember} />
        {element.kind === 'derivation' && <>
          <div className="field"><span className="field-label">Original requirement</span>
            <EndpointChip id={element.sourceId} label={element.source} model={model} onSelect={onSelect} />
          </div>
          <div className="field"><span className="field-label">Derived requirement</span>
            <EndpointChip id={element.targetId} label={element.target} model={model} onSelect={onSelect} />
          </div>
        </>}
        {element.valueId && (
          <div className="field"><span className="field-label">Bound element</span>
            <EndpointChip id={element.valueId} label={element.value} model={model} onSelect={onSelect} />
          </div>
        )}

        {element.specializes && (
          <div className="field">
            <span className="field-label">Specializes</span>
            <div className="field-value mono">{element.specializes}</div>
          </div>
        )}

        {canValue && (
          <label className="field">
            <span className="field-label">Value</span>
            <input
              className="input mono"
              value={value}
              disabled={saving}
              onChange={event => editField('value', event.target.value)}
              spellCheck={false}
              placeholder='e.g. "EXL3 4 bpw" or 1048576'
            />
          </label>
        )}

        {(canDoc || element.doc) && (
          <ElementDocumentation key={element.id} value={doc} disabled={saving || readOnly} onOpenProjectFile={onOpenProjectFile}
            onChange={canDoc ? editDoc : undefined} />
        )}
        {isComment && (
          <ElementDocumentation key={element.id} comment value={commentText} disabled={saving || !canEditComment}
            onOpenProjectFile={onOpenProjectFile} onChange={canEditComment ? editComment : undefined} />
        )}
        {!!element.annotation?.locale && (
          <div className="field"><span className="field-label">Locale</span>
            <span className="field-value mono">{element.annotation.locale}</span>
          </div>
        )}
        {!!element.annotation?.targets?.length && (
          <div className="field"><span className="field-label">Annotates</span>
            {element.annotation.targets.map((target, index) => <EndpointChip key={index}
              id={target.id} label={target.reference} model={model} onSelect={onSelect} />)}
          </div>
        )}
        {annotations.length > 0 && (
          <div className="field"><span className="field-label">Model annotations</span>
            {annotations.map(annotation => <EndpointChip key={annotation.id} id={annotation.id}
              model={model} onSelect={onSelect} />)}
          </div>
        )}
        {libraryDefinitions.length > 0 && onOpenRealizationDefinition && (
          <details className="field" key={element.id}>
            <summary className="field-label">SkyViewAaC library</summary>
            {libraryDefinitions.map(definition => (
              <div className="field" key={definition.qualifiedName}>
                <button className="btn btn-xs" type="button" title={definition.qualifiedName}
                  onClick={() => onOpenRealizationDefinition(definition)}>
                  {definition.qualifiedName.replace(/^SkyViewAaC::/, '')}
                </button>
                <span className="form-hint">{definition.support}</span>
              </div>
            ))}
          </details>
        )}

        {isRequirement && element.docResolved && element.docResolved !== element.doc && (
          <div className="field">
            <span className="field-label">Inherited requirement text</span>
            <div
              className="field-value"
              style={{
                padding: '8px 10px',
                border: '1px solid var(--border)',
                borderRadius: 8,
                background: 'var(--bg-panel-2)',
                color: 'var(--text-muted)',
                whiteSpace: 'pre-wrap',
              }}
            >
              {element.docResolved}
            </div>
          </div>
        )}

        {isRequirement && (
          <div className="field">
            <span className="field-label">Satisfied by</span>
            {satisfies.length === 0 ? (
              <span className="req-empty">No satisfy links yet.</span>
            ) : (
              <div style={{ display: 'flex', flexWrap: 'wrap', gap: 5 }}>
                {satisfies.map((s) => (
                  <button key={s.id} className="chip" onClick={() => onSelect(s.id)}>
                    <span className="dot" style={{ background: kindColor(s) }} />
                    {displayName(s)}
                  </button>
                ))}
              </div>
            )}
          </div>
        )}

        {hasEndpoints && (
          <>
            <div className="field">
              <span className="field-label">{endpointsLabel}</span>
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                {element.source && <EndpointChip id={element.sourceId} label={element.source} preferLabel={isBinding} model={model} onSelect={onSelect} />}
                {isBinding ? <Equal size={13} aria-hidden="true" /> : <ArrowRight size={13} style={{ color: 'var(--accent)' }} />}
                <EndpointChip id={element.targetId} label={element.target} preferLabel={isBinding} model={model} onSelect={onSelect} />
              </div>
            </div>
            <div className="field">
              <span className="field-label">Resolved nodes</span>
              <div style={{ display: 'flex', gap: 5, flexWrap: 'wrap' }}>
                {element.sourceNodeId && (
                  <button className="chip" onClick={() => onSelect(element.sourceNodeId!)}>
                    <Link2 size={10} /> {displayName(byId(model, element.sourceNodeId))}
                  </button>
                )}
                {element.targetNodeId && (
                  <button className="chip" onClick={() => onSelect(element.targetNodeId!)}>
                    <Link2 size={10} /> {displayName(byId(model, element.targetNodeId))}
                  </button>
                )}
              </div>
            </div>
          </>
        )}

        {!doc && typeDocumentation && <div className="field">
          <span className="field-label">Type documentation</span>
          <DocumentationPreview value={typeDocumentation} onOpenProjectFile={onOpenProjectFile} />
        </div>}

        {isSatisfy && (
          <>
            <div className="field">
              <span className="field-label">Satisfy link</span>
              <div style={{ display: 'flex', alignItems: 'center', gap: 6, flexWrap: 'wrap' }}>
                <EndpointChip
                  id={element.requirementId}
                  label={element.requirement}
                  model={model}
                  onSelect={onSelect}
                />
                <span style={{ color: 'var(--text-dim)', fontSize: 10 }}>by</span>
                <EndpointChip id={element.satisfierId} label={element.satisfier} model={model} onSelect={onSelect} />
              </div>
            </div>
          </>
        )}

        {renderRelationshipEditor && onRelationshipEditorOpenChange && !readOnly && <InspectorRelationshipEditor
          key={JSON.stringify([element.id, source?.revision])} open={!!relationshipEditorOpen && !dirty}
          disabled={!canStartRelationshipEdit || dirty || saving} onOpenChange={onRelationshipEditorOpenChange}
          render={renderRelationshipEditor} />}

        <div className="field">
          <span className="field-label">Qualified name</span>
          <div className="field-value mono" style={{ color: 'var(--text-muted)' }}>
            {element.qname || 'root'}
          </div>
        </div>

      </div>

      {capabilities.delete && !readOnly && <div className="inspector-footer">
        <ToolbarButton icon={Trash2} label="Delete element" className="inspector-delete" disabled={saving}
          onClick={() => onDelete(element.id)} />
      </div>}
    </aside>
  )
}

function InspectorRelationshipEditor({ disabled, open, onOpenChange, render }: {
  disabled: boolean
  open: boolean
  onOpenChange: (open: boolean) => void
  render: (close: () => void) => ReactNode
}) {
  const trigger = useRef<HTMLButtonElement>(null)
  const close = () => {
    onOpenChange(false)
    window.requestAnimationFrame(() => trigger.current?.focus())
  }
  return <div className="field">
    <button ref={trigger} type="button" className="btn btn-xs" aria-expanded={open}
      disabled={disabled || open} onClick={() => onOpenChange(true)}>
      <Link2 size={13} aria-hidden="true" /> Edit endpoints…
    </button>
    {open && render(close)}
  </div>
}

function EndpointChip({
  id,
  label,
  preferLabel,
  model,
  onSelect,
}: {
  id?: string
  label?: string
  preferLabel?: boolean
  model: SysmlModel
  onSelect: (id: string) => void
}) {
  const el = byId(model, id)
  if (!el) {
    return (
      <span className={id?.startsWith('builtin:') ? 'badge badge-muted' : 'badge badge-warning'} style={{ fontFamily: 'var(--font-mono)' }}>
        {label || 'unresolved'}
      </span>
    )
  }
  return (
    <button className="chip" onClick={() => onSelect(el.id)}>
      <span className="dot" style={{ background: kindColor(el) }} />
      {preferLabel && label ? label : displayName(el)}
      <span style={{ color: 'var(--text-dim)', fontSize: 9 }}>{shortKind(el)}</span>
    </button>
  )
}

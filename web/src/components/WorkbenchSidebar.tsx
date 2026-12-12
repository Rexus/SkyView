import { useState, type ReactNode, type Ref } from 'react'
import { ArrowRight, Box, Equal, FolderOpen, Layers, List, Plus, Settings2 } from 'lucide-react'
import type { Diagnostic, FileInfo, FileResponse } from '../types'
import type { ModelViews } from '../modelViews'
import type { LayoutDraft } from '../diagramTabs'
import type { CustomViewActions } from './CustomViews'
import { byId, displayName, elementDiagnostics, isContainer, kindLabel, multiplicityLabel } from '../utils'
import ActionMenu from './ActionMenu'
import ProjectMap, { type OpenModel } from './ProjectMap'
import Sidebar from './Sidebar'
import { canPlaceElement } from '../elementDrag'
import { canMoveToFile, moveFileOwners } from '../moveFile'
import UnsavedDot from './UnsavedDot'
import LibraryNavigator from './LibraryNavigator'
import RepositoryPanel from './RepositoryPanel'
import ModelKindIcon from './ModelKindIcon'
import { ElementDiagnostics } from './DiagnosticDetails'

export type NavigatorPanel = 'projects' | 'elements' | 'settings' | 'properties'
export type SettingsPage = 'colours' | 'layout'
interface Props {
  onOpenDocument?: (file: string) => void
  onEvaluateFile?: (file: string) => void
  hidden?: boolean
  canDragElements?: boolean
  diagramElementIds?: ReadonlySet<string>
  onAddElement?: (parent?: string) => void
  onMoveToFile?: (id: string, file?: string) => void
  panel: NavigatorPanel
  onPanel: (panel: NavigatorPanel) => void
  files: FileInfo[]
  file: FileResponse | null
  view: string | null
  catalog?: ModelViews
  catalogError?: string
  layoutDrafts?: Record<string, LayoutDraft>
  sourceDirty?: boolean
  paletteDirty?: boolean
  projectWritesPending?: boolean
  repositoryAvailable?: boolean
  onWorktreeChange?: () => Promise<void>
  selectedId: string | null
  onSelect: (id: string) => void
  onShowDiagnostic?: (diagnostic: Diagnostic) => void
  onOpenFile: OpenModel
  onOpenDiagram?: OpenModel
  onOpenLibrary?: (file: string) => void
  standardsVersion?: string
  settingsHost: (host: HTMLDivElement | null) => void
  settingsPage: SettingsPage
  onSettingsPage: (page: SettingsPage) => void
  actions: CustomViewActions | null
  projectBar: ReactNode
  modelActions?: ReactNode
  colourSettings?: ReactNode
  propertiesDock?: Ref<HTMLDivElement>
}

const panels = [
  ['projects', 'Projects', FolderOpen], ['elements', 'Model', Layers],
  ['properties', 'Properties', List], ['settings', 'Settings', Settings2],
] as const

export default function WorkbenchSidebar({
  hidden, canDragElements, diagramElementIds, onAddElement, onMoveToFile, panel, onPanel, files, file, view, catalog, catalogError, layoutDrafts, sourceDirty, paletteDirty, projectWritesPending, repositoryAvailable, onWorktreeChange, selectedId, onSelect, onOpenFile,
  settingsHost, settingsPage, onSettingsPage, actions, projectBar, modelActions, colourSettings, propertiesDock, onOpenLibrary, onOpenDocument, onOpenDiagram, onEvaluateFile, standardsVersion, onShowDiagnostic,
}: Props) {
  const [partsOnly, setPartsOnly] = useState(false)
  const selected = file?.model.elements.find(e => e.id === selectedId)
  const openElements = panel === 'elements'
  const projectsDirty = sourceDirty || Object.keys(layoutDrafts ?? {}).length > 0
  return <aside id="workbench-sidebar" className="workbench-sidebar" aria-label="Model navigator"
    data-collapsed={hidden || undefined} aria-hidden={hidden || undefined} inert={hidden}>
    <div className="workbench-sidebar-content">
      <nav className="workbench-tabs" aria-label="Navigation panels">
        {panels.map(([name, title, Icon]) => {
          if (name === 'properties' && !propertiesDock) return null
          const changed = name === 'projects' ? projectsDirty : name === 'settings' && paletteDirty
          return <button type="button" key={name} id={`navigator-${name}`} aria-pressed={panel === name}
            aria-controls={name === 'properties' ? 'properties-panel' : undefined}
            aria-label={title}
            aria-description={changed ? 'Unsaved changes' : undefined} onClick={() => onPanel(name)}>
            <Icon size={14} aria-hidden="true" /><span>{title}</span>{changed && <UnsavedDot />}
          </button>
        })}
      </nav>
      <div className="workbench-panel projects-panel" hidden={panel !== 'projects'}>
        <div className="project-navigation">
          {projectBar}
          <ProjectMap files={files} file={file} view={view} actions={modelActions} views={catalog} viewError={catalogError} onOpenDocument={onOpenDocument} onEvaluate={onEvaluateFile}
            layoutDrafts={layoutDrafts} sourceDirtyFile={sourceDirty ? file?.name : undefined} onOpen={onOpenFile} onOpenDiagram={onOpenDiagram}
            onMoveToFile={onMoveToFile} />
          {onOpenLibrary && <LibraryNavigator onOpen={onOpenLibrary} version={standardsVersion} />}
        </div>
        <RepositoryPanel visible={!!repositoryAvailable && panel === 'projects' && !hidden}
          draftsPending={!!projectWritesPending} onWorktreeChange={onWorktreeChange} />
      </div>
      <div className="workbench-panel elements-panel" hidden={!openElements}>
        <Sidebar canDrag={canDragElements} model={file?.model ?? null} fileKey={file?.name ?? ''} selectedId={selectedId}
          diagramElementIds={diagramElementIds} onSelect={onSelect} onMoveToFile={onMoveToFile} partsOnly={partsOnly} controls={<>
            <button type="button" className="icon-button tooltip" aria-label="Add element" data-tip="Add element"
              disabled={!onAddElement} onClick={() => onAddElement?.(selected && (isContainer(selected) ? selected.id : selected.parentId))}>
              <Plus size={15} aria-hidden="true" />
            </button>
            <ActionMenu label="Element actions" iconOnly>
              <button type="button" aria-pressed={partsOnly} onClick={() => setPartsOnly(value => !value)}>
                {partsOnly ? 'Show all elements' : 'Show parts and items'}
              </button>
              <button disabled={!actions?.addElement || !selected || !canPlaceElement(selected) || diagramElementIds?.has(selected.id)}
                onClick={() => selected && actions?.addElement?.(selected.id)}><Box size={14} /> Place selected in view</button>
              {onMoveToFile && file && canMoveToFile(selected, file.name, moveFileOwners(file.model)) && <button type="button"
                onClick={() => onMoveToFile(selected.id)}>Move to file…</button>}
            </ActionMenu>
          </>} />
        {openElements && file && <Relationships model={file.model} onSelect={onSelect} />}
        {openElements && file && <ElementMetadata key={selected?.id} file={file} element={selected} onShowDiagnostic={onShowDiagnostic} />}
      </div>
      <div className="workbench-panel settings-panel" hidden={panel !== 'settings'}>
        <div className="pane-switch" role="group" aria-label="Settings pages">
          <button type="button" aria-pressed={settingsPage === 'colours'} onClick={() => onSettingsPage('colours')}
            aria-description={paletteDirty ? 'Unsaved colour changes' : undefined}>Language colours
            {paletteDirty && <UnsavedDot />}
          </button>
          <button type="button" aria-pressed={settingsPage === 'layout'} onClick={() => onSettingsPage('layout')}>Layout properties</button>
        </div>
        <div className="settings-page" hidden={settingsPage !== 'colours'}>{colourSettings}</div>
        <div className="settings-page" hidden={settingsPage !== 'layout'}>
          <div className="layout-settings-host" ref={settingsHost} />
          <p className="explorer-message layout-empty">Open a saved diagram to edit its layout properties.</p>
        </div>
      </div>
      {propertiesDock && <div id="properties-panel" className="workbench-panel properties-panel" hidden={panel !== 'properties'}>
        <div className="inspector-mount" ref={propertiesDock} />
        {!selected && <p className="explorer-message">Select an element to see its properties.</p>}
      </div>}
    </div>
  </aside>
}

function ElementMetadata({ file, element, onShowDiagnostic }: {
  file: FileResponse
  element?: FileResponse['model']['elements'][number]
  onShowDiagnostic?: (diagnostic: Diagnostic) => void
}) {
  const owner = byId(file.model, element?.parentId)
  const type = byId(file.model, element?.typeId)
  const binding = element?.kind === 'binding'
  const rows = element ? [
    ['Kind', kindLabel(element)],
    ['Name', element.name],
    ['Short name', element.shortName],
    ['Qualified name', element.qname !== element.name ? element.qname : undefined],
    ['Owner', owner?.kind !== 'root' ? owner?.qname : undefined],
    ['Type', type?.qname || element.type],
    ['Specializes', element.specializes],
    ['Redefines', element.redefines],
    ['Multiplicity', multiplicityLabel(element)],
    ['Direction', element.direction],
    [binding ? 'Left feature' : 'From', element.source],
    [binding ? 'Right feature' : 'To', element.target],
    ['Source', element.line > 0 ? `${file.name}:${element.line}` : file.name],
  ] : []

  return <section className="element-metadata" aria-labelledby="element-metadata-heading">
    <h3 id="element-metadata-heading">Element metadata</h3>
    {element ? <>
      <ElementDiagnostics issues={elementDiagnostics(file.model, element.id)} onOpen={onShowDiagnostic} />
      <dl>
        {rows.map(([label, value]) => value && <div key={label}>
          <dt>{label}</dt>
          <dd>{value}</dd>
        </div>)}
      </dl>
    </> : <p className="explorer-message">Select a model element to see its metadata.</p>}
  </section>
}

function Relationships({ model, onSelect }: { model: FileResponse['model']; onSelect: (id: string) => void }) {
  const [open, setOpen] = useState(false)
  const relationships = model.elements.filter(e => ['binding', 'dependency', 'connection', 'flow'].includes(e.kind))
  const byId = new Map([...(model.external ?? []), ...model.elements].map(e => [e.id, e]))
  if (!relationships.length && !model.imports?.length) return null
  return <details className="model-links" onToggle={event => setOpen(event.currentTarget.open)}>
    <summary>Relationships and imports</summary>
    {open && <div className="model-links-content">
      {relationships.map(relation => {
        const binding = relation.kind === 'binding'
        const from = byId.get((binding ? relation.sourceId : relation.sourceNodeId || relation.sourceId) || '')
        const to = byId.get((binding ? relation.targetId : relation.targetNodeId || relation.targetId) || '')
        const left = binding ? relation.source : from && displayName(from)
        const right = binding ? relation.target : to && displayName(to)
        const Operator = binding ? Equal : ArrowRight
        return <div className="model-link" key={relation.id}>
          <small className="model-link-label">
            <ModelKindIcon element={relation} /><span>{relation.kind} · {displayName(relation)}</span>
          </small>
          <div>
            <button disabled={!from} onClick={() => from && onSelect(from.id)}>{left || relation.source || 'Unresolved source'}</button>
            {from && to ? <Operator size={13} aria-label={binding ? 'equals' : 'to'} /> : <span className="dim">unresolved</span>}
            <button disabled={!to} onClick={() => to && onSelect(to.id)}>{right || relation.target || 'Unresolved target'}</button>
          </div>
        </div>
      })}
      {model.imports?.map((name, index) => <div className="model-import" key={index}>{name}</div>)}
    </div>}
  </details>
}

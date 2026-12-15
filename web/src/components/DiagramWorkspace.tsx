import type { ReactNode } from 'react'
import { Network, Plus } from 'lucide-react'
import type { FileResponse, SysmlElement } from '../types'
import { ACTION_FLOW_VIEW, actionFlowScopes } from '../actionFlow'
import type { ModelViews } from '../modelViews'
import type { SharedView, ViewConfig } from '../sharedViews'
import { layoutDirty, type LayoutDraft } from '../diagramTabs'
import DiagramToolbar from './DiagramToolbar'
import CustomViews, { type CustomViewActions } from './CustomViews'
import type { ViewHistories } from '../layoutMoveHistory'
import type { AddDiagramConnection } from '../diagramConnections'
import type { DiagramAuthoring } from '../diagramAuthoring'
import UnsavedDot from './UnsavedDot'

interface Props {
  readOnly?: boolean
  file: FileResponse
  draft?: FileResponse
  draftActive?: boolean
  onDraftRenderStatus?: (draft: FileResponse, state: 'checking' | 'ready' | 'unavailable') => void
  split?: boolean
  historyControls?: ReactNode
  propertiesControl?: ReactNode
  view: string | null
  catalog?: ModelViews
  catalogError?: string
  onOpen: (view: string | null) => void
  onSelected: (view: string | null, title?: string, replace?: boolean) => void
  onSaved: (catalog: ModelViews) => void
  paletteRevision?: string
  palettePreview?: string
  settingsHost?: HTMLElement | null
  layoutSettingsVisible?: boolean
  onOpenSettings?: () => void
  onActions?: (actions: CustomViewActions | null) => void
  selectedId?: string | null
  onSelectElement?: (id: string | null) => void
  onOpenAddConnection?: (parent?: string, sourcePart?: string) => void
  authoring?: DiagramAuthoring
  onAddConnection?: AddDiagramConnection
  children: (navigation: ReactNode) => ReactNode
  onDirtyChange?: (dirty: boolean) => void
  layoutDraft?: LayoutDraft
  moveHistory?: ViewHistories
  onMoveHistoryChange?: (update: (history: ViewHistories) => ViewHistories) => void
  onLayoutChange?: (update: (config: ViewConfig) => ViewConfig) => void
  onLayoutSaving?: (busy: boolean) => void
  onOpenElementDiagram?: (id: string) => void
  onShowInSource?: (element: SysmlElement) => void
  onElementsInView?: (ids: ReadonlySet<string> | undefined) => void
  empty?: boolean
}

export default function DiagramWorkspace({ file, view, catalog, catalogError, onOpen, onSelected, onSaved, children, empty, ...tools }: Props) {
  const picker = (choices: SharedView[] = tools.layoutDraft?.config.views ?? catalog?.config.views ?? []) => <div className="diagram-picker">
    <Network size={15} aria-hidden="true" />
    <select className="select input-sm" aria-label="Diagram view" value={empty ? 'closed' : view === null ? 'model' : 'view:' + view}
      onChange={event => onOpen(event.target.value === 'model' ? null : event.target.value.slice(5))}>
      {empty && <option value="closed" disabled>Choose a diagram</option>}
      <option value="model">Model diagram</option>
      {(view === ACTION_FLOW_VIEW || actionFlowScopes((tools.draft ?? file).model).length > 0) &&
        <option value={'view:' + ACTION_FLOW_VIEW}>Action flow</option>}
      {view === '' && <option value="view:">New saved view</option>}
      {view && view !== ACTION_FLOW_VIEW && !choices.some(item => item.id === view) && <option value={'view:' + view}>Saved view</option>}
      {!!choices.length && <optgroup label="Saved views">
        {choices.map(item => <option key={item.id} value={'view:' + item.id}>{item.title}{layoutDirty(tools.layoutDraft, item.id) ? ' · Unsaved' : ''}</option>)}
      </optgroup>}
    </select>
    {!empty && layoutDirty(tools.layoutDraft, view) && <UnsavedDot label="Unsaved diagram changes" />}
    {!tools.readOnly && <button className="icon-button tooltip" type="button" disabled={!catalog || tools.draftActive} onClick={() => onOpen('')}
      aria-label="New saved view" data-tip="New saved view" data-practice-target="new-view"><Plus size={15} /></button>}
  </div>
  return <section className="diagram-workspace" aria-label="Diagram workspace">
    {empty ? <DiagramToolbar navigation={picker()} historyControls={tools.historyControls} propertiesControl={tools.propertiesControl} /> : view === null ? children(picker()) : catalog ? (
      <CustomViews {...tools} file={file} initial={catalog} selected={view} onSelected={onSelected}
        onSaved={onSaved} navigation={picker} />
    ) : <>
      <DiagramToolbar navigation={picker()} historyControls={tools.historyControls} propertiesControl={tools.propertiesControl} />
      <p className="shared-render-status" role={catalogError ? 'alert' : 'status'}>{catalogError ?? 'Loading saved views…'}</p>
    </>}
  </section>
}

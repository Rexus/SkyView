import { useCallback, useEffect, useMemo, useRef, useState, type KeyboardEvent, type MouseEvent, type ReactNode } from 'react'
import { createPortal } from 'react-dom'
import { Box, ChevronDown, ChevronRight, Ellipsis, File, FileCode2, Folder, FolderTree, Network, Package, PanelsTopLeft } from 'lucide-react'
import { EXAMPLE_PROJECT, PROJECT_ID, artifactDownload, downloadUrl, getFileForNavigation, getFileRevision, listProjectTree, type ProjectEntry } from '../api'
import { useDirectoryRefresh } from '../useDirectoryRefresh'
import { useModelViews, type ModelViews } from '../modelViews'
import type { FileInfo, FileResponse, SysmlElement, SysmlModel } from '../types'
import { layoutDirty, type LayoutDraft } from '../diagramTabs'
import { ACTION_FLOW_VIEW, actionFlowScopes } from '../actionFlow'
import { canMoveToFile, moveFileOwners } from '../moveFile'
import UnsavedDot from './UnsavedDot'
import ActionMenu from './ActionMenu'
import { ContextMenu } from './SourceSymbolMenu'

export type OpenModel = (file: string, view?: string | null, element?: string, newTab?: boolean) => void
type ProjectTarget = { file: string; view?: string; element?: string; modelFile?: boolean; artifact?: boolean; moveFile?: boolean }
type ProjectMenu = ProjectTarget & { x: number; y: number; trigger: HTMLButtonElement }
const isModelSource = ({ kind, name }: ProjectEntry) => kind === 'model' || (kind === 'file' && name.endsWith('.kerml'))
type ModelPackage = Pick<SysmlElement, 'id' | 'name' | 'qname' | 'parentId'>
type ModelTree = { rootId: string; packages: ModelPackage[]; parts: ModelPackage[]; actionFlow: boolean }
type ModelSummary = { stamp?: string; revision: string; tree: ModelTree }

function modelTree(model: SysmlModel, file: string): ModelTree {
  const treeElement = ({ id, name, qname, parentId }: SysmlElement) => ({ id, name, qname, parentId })
  const moveOwners = moveFileOwners(model)
  return {
    rootId: model.rootId,
    packages: model.elements.filter(element => element.kind === 'package').map(treeElement),
    parts: model.elements.filter(element => canMoveToFile(element, file, moveOwners)).map(treeElement),
    actionFlow: actionFlowScopes(model).length > 0,
  }
}

function tabActions(target: ProjectTarget, onMenu: (menu: ProjectMenu) => void, open: OpenModel) {
  return {
    onDoubleClick() {
      open(target.file, target.view ?? null, target.element, true)
    },
    onContextMenu(event: MouseEvent<HTMLButtonElement>) {
      event.preventDefault()
      onMenu({ ...target, x: event.clientX, y: event.clientY, trigger: event.currentTarget })
    },
    onKeyDown(event: KeyboardEvent<HTMLButtonElement>) {
      if (event.key !== 'ContextMenu' && !(event.shiftKey && event.key === 'F10')) return
      event.preventDefault()
      const bounds = event.currentTarget.getBoundingClientRect()
      onMenu({ ...target, x: bounds.left, y: bounds.bottom, trigger: event.currentTarget })
    },
  }
}

function ModelEntry({ name, path, stamp, projectionRevision, active, view, views, viewError, draft, sourceDirty, onOpen, onOpenDiagram, onMenu, actionsOpen, canMove }: {
  name: string
  path: string
  stamp?: string
  projectionRevision?: string
  active?: FileResponse
  view: string | null
  views?: ModelViews
  viewError?: string
  draft?: LayoutDraft
  sourceDirty: boolean
  onOpen: OpenModel
  onOpenDiagram: OpenModel
  onMenu: (menu: ProjectMenu | null) => void
  actionsOpen: boolean
  canMove?: boolean
}) {
  const [open, setOpen] = useState(Boolean(active))
  const [summary, setSummary] = useState<ModelSummary>()
  const [error, setError] = useState('')
  const activeModel = active?.model
  const activeRevision = active?.revision
  const activeTree = useMemo(() => activeModel ? modelTree(activeModel, path) : undefined, [activeModel, path])
  const stampAtRender = useRef(stamp)
  stampAtRender.current = stamp
  useEffect(() => {
    if (active) setOpen(true)
  }, [Boolean(active)])
  useEffect(() => {
    // Retain navigation data from the active model. Do not mark an old
    // projection fresh if just the disk inventory changes around it.
    if (activeTree && activeRevision) setSummary({ stamp: stampAtRender.current, revision: activeRevision, tree: activeTree })
  }, [activeTree, activeRevision])
  const needsSummary = open && !active && (!summary || summary.stamp !== stamp)
  useEffect(() => {
    if (!needsSummary) return
    let current = true
    setError('')
    async function refreshSummary() {
      // An explicit file open can finish before the initial inventory supplies its stamp.
      if (summary && summary.stamp === undefined && stamp !== undefined) {
        const revision = await getFileRevision(path).catch(() => undefined)
        if (!current) return
        if (revision === summary.revision) {
          setSummary({ ...summary, stamp })
          return
        }
      }
      const file = await getFileForNavigation(path, projectionRevision)
      if (current) setSummary({ stamp, revision: file.revision, tree: modelTree(file.model, path) })
    }
    void refreshSummary().catch(() => { if (current) setError('Packages could not be loaded.') })
    return () => { current = false }
  }, [needsSummary, path, stamp, projectionRevision, summary])
  const nestedViews = useModelViews(open && !active ? path : undefined)
  const catalog = active ? views : nestedViews.data
  const catalogError = active ? viewError : nestedViews.error
  const availableViews = draft?.config.views ?? catalog?.config.views
  const tree = activeTree ?? (summary?.stamp === stamp ? summary?.tree : undefined)
  return <div className="project-model">
    <div className="model-tree-line">
      <button type="button" className="tree-toggle" aria-label={(open ? 'Collapse ' : 'Expand ') + name}
        aria-expanded={open} onClick={() => setOpen(value => !value)}>
        {open ? <ChevronDown size={14} /> : <ChevronRight size={14} />}
      </button>
      <button type="button" className="project-file project-model-file explorer-row" title={path}
        data-active={Boolean(active)} onClick={() => onOpen(path)}
        {...tabActions({ file: path, modelFile: true }, onMenu, onOpen)}>
        <FileCode2 size={15} /><span>{name}</span>
        {(sourceDirty || draft) && <UnsavedDot label={sourceDirty && draft ? 'Unsaved source and views'
          : sourceDirty ? 'Unsaved source edits' : 'Unsaved views'} />}
      </button>
      <button type="button" className="icon-button project-file-actions" aria-label={`Actions for ${path}`}
        aria-haspopup="menu" aria-expanded={actionsOpen} title="File actions" onClick={event => {
          if (actionsOpen) { onMenu(null); return }
          const trigger = event.currentTarget
          const bounds = trigger.getBoundingClientRect()
          onMenu({ file: path, modelFile: true, x: bounds.left, y: bounds.bottom + 4, trigger })
        }}>
        <Ellipsis size={14} aria-hidden="true" />
      </button>
    </div>
    {open && <div className="project-model-contents" role="group" aria-label={`Model contents of ${name}`}>
      <details open>
        <summary className="explorer-row project-model-group"><PanelsTopLeft size={14} aria-hidden="true" /> Diagrams
          {draft && <UnsavedDot label="Unsaved views" />}
        </summary>
        <div className="project-tree-level">
          <button type="button" className="explorer-row" onClick={() => onOpenDiagram(path)} {...tabActions({ file: path }, onMenu, onOpenDiagram)}
            aria-current={active && view === null ? 'page' : undefined}><Network size={14} /><span>Model diagram</span></button>
          {tree?.actionFlow && <button type="button" className="explorer-row"
            onClick={() => onOpenDiagram(path, ACTION_FLOW_VIEW)} {...tabActions({ file: path, view: ACTION_FLOW_VIEW }, onMenu, onOpenDiagram)}
            aria-current={active && view === ACTION_FLOW_VIEW ? 'page' : undefined}><Network size={14} /><span>Action flow</span></button>}
          {availableViews?.map(item => <button type="button" className="explorer-row" key={item.id}
            title={item.owner === '.' ? item.title : item.owner + ' / ' + item.title}
            aria-current={active && view === item.id ? 'page' : undefined}
            onClick={() => onOpenDiagram(path, item.id)} {...tabActions({ file: path, view: item.id }, onMenu, onOpenDiagram)}>
            <PanelsTopLeft size={14} /><span>{item.title}</span>
            {layoutDirty(draft, item.id) && <UnsavedDot label="Unsaved view" />}
          </button>)}
          {catalogError && <p className="explorer-message" role="status">{catalogError}</p>}
          {!availableViews && !catalogError && <p className="explorer-message">Loading saved views…</p>}
        </div>
      </details>
      {tree && <Packages tree={tree} file={path} onOpen={onOpenDiagram} onMenu={onMenu} />}
      {canMove && !!tree?.parts.length && <details>
        <summary className="explorer-row project-model-group"><Box size={14} aria-hidden="true" /> Parts</summary>
        <div className="project-tree-level">{tree.parts.map(part => <button key={part.id} type="button"
          className="explorer-row" title={part.qname} aria-haspopup="menu"
          onClick={() => onOpenDiagram(path, null, part.id)}
          {...tabActions({ file: path, element: part.id, moveFile: true }, onMenu, onOpenDiagram)}>
          <Box size={14} aria-hidden="true" /><span>{part.qname || part.name}</span>
        </button>)}</div>
      </details>}
      {error && !tree && <p className="explorer-message" role="status">{error}</p>}
    </div>}
  </div>
}

function PackageEntry({ element, file, onOpen, onMenu, children }: {
  element: ModelPackage
  file: string
  onOpen: OpenModel
  onMenu: (menu: ProjectMenu) => void
  children?: ReactNode[]
}) {
  const [expanded, setExpanded] = useState(false)
  const name = element.name || '(unnamed)'
  return <>
    <div className="model-tree-line package-tree-line">
      {!!children?.length && <button type="button" className="tree-toggle" aria-expanded={expanded}
        aria-label={(expanded ? 'Collapse ' : 'Expand ') + name} onClick={() => setExpanded(value => !value)}>
        {expanded ? <ChevronDown size={14} aria-hidden="true" /> : <ChevronRight size={14} aria-hidden="true" />}
      </button>}
      <button type="button" className="explorer-row" title={element.qname}
        onClick={() => onOpen(file, null, element.id)} {...tabActions({ file, element: element.id }, onMenu, onOpen)}>
        <Package size={14} aria-hidden="true" /><span>{name}</span>
      </button>
    </div>
    {expanded && <div className="project-tree-level">{children}</div>}
  </>
}

function Packages({ tree, file, onOpen, onMenu }: {
  tree: ModelTree
  file: string
  onOpen: OpenModel
  onMenu: (menu: ProjectMenu) => void
}) {
  const map = new Map<string, ModelPackage[]>()
  for (const element of tree.packages) {
    const parent = element.parentId ?? tree.rootId
    const children = map.get(parent)
    if (children) children.push(element)
    else map.set(parent, [element])
  }
  function rows(parent: string): ReactNode[] | undefined {
    return map.get(parent)?.map(element =>
      <PackageEntry key={element.id} element={element} file={file} onOpen={onOpen} onMenu={onMenu}>
        {rows(element.id)}
      </PackageEntry>)
  }
  const packages = rows(tree.rootId)
  return packages?.length ? <details open>
    <summary className="explorer-row project-model-group"><FolderTree size={14} aria-hidden="true" /> Packages</summary>
    <div className="project-tree-level">{packages}</div>
  </details> : null
}

function ProjectFolder({ activeFile, summary, children }: {
  activeFile?: string
  summary: ReactNode
  children: () => ReactNode
}) {
  // An unopened folder has no rows. Keep previously visited rows mounted so
  // collapsing a branch preserves its model summaries and package selections.
  const [open, setOpen] = useState<boolean | undefined>(activeFile ? true : undefined)
  useEffect(() => {
    if (activeFile) setOpen(true)
  }, [activeFile])
  return <details open={open} onToggle={event => {
    if (event.target === event.currentTarget) setOpen(event.currentTarget.open)
  }}>
    {summary}
    {(open !== undefined || activeFile) && <div className="project-tree-level">{children()}</div>}
  </details>
}

export default function ProjectMap({ files, file, view, views, viewError, layoutDrafts, sourceDirtyFile, onOpen, onOpenDiagram = onOpen, onOpenDocument, onEvaluate, onMoveToFile, actions }: {
  files: FileInfo[]
  file: FileResponse | null
  view: string | null
  views?: ModelViews
  viewError?: string
  layoutDrafts?: Record<string, LayoutDraft>
  sourceDirtyFile?: string
  onOpen: OpenModel
  onOpenDiagram?: OpenModel
  onOpenDocument?: (file: string) => void
  onEvaluate?: (file: string) => void
  onMoveToFile?: (id: string, file: string) => void
  actions?: ReactNode
}) {
  const [menu, setMenu] = useState<ProjectMenu | null>(null)
  const [tree, setTree] = useState<ProjectEntry[]>()
  const [treeError, setTreeError] = useState('')
  const [showHidden, setShowHidden] = useState(false)
  const treeRequest = useRef(0)
  const checkedFiles = useRef(files)
  const fileStamps = useMemo(() => new Map(files.map(file => [file.name, `${file.modified}:${file.size}`])), [files])
  const refreshTree = useCallback(async (signal: AbortSignal, observed = !showHidden) => {
    const request = ++treeRequest.current
    try {
      const entries = await listProjectTree(signal, observed)
      if (signal.aborted || request !== treeRequest.current) return
      setTree(current => current?.length === entries.length && current.every((item, index) => {
        const other = entries[index]
        return item.name === other.name && item.kind === other.kind && item.skyview === other.skyview
      }) ? current : entries)
      setTreeError('')
    } catch (error) {
      if (signal.aborted || request !== treeRequest.current) return
      setTreeError(error instanceof Error ? error.message : String(error))
    }
  }, [showHidden])
  useEffect(() => {
    const request = new AbortController()
    void refreshTree(request.signal)
    return () => request.abort()
  }, [refreshTree])
  useEffect(() => {
    // The initial file list and tree load in parallel. Let the tree finish
    // before deciding whether a new model path requires another directory walk.
    if (checkedFiles.current === files || (!tree && !treeError)) return
    checkedFiles.current = files
    if (tree && !treeError) {
      const models = new Set(tree.filter(entry => entry.kind === 'model').map(entry => entry.name))
      if (models.size === files.length && files.every(item => models.has(item.name))) return
    }
    const request = new AbortController()
    void refreshTree(request.signal, false)
    return () => request.abort()
  }, [files, tree, treeError, refreshTree])
  useDirectoryRefresh(refreshTree, !!PROJECT_ID && !EXAMPLE_PROJECT)
  const changedFiles = Object.keys(layoutDrafts ?? {})
  if (sourceDirtyFile) changedFiles.push(sourceDirtyFile)
  const menuRef = useRef<HTMLDivElement>(null)
  useEffect(() => {
    if (!menu || menu.moveFile) return
    menuRef.current?.querySelector('button')?.focus()
    const outside = (event: PointerEvent) => {
      const target = event.target as Node
      if (!menuRef.current?.contains(target) && !menu.trigger.contains(target)) setMenu(null)
    }
    const escape = (event: globalThis.KeyboardEvent) => {
      if (event.key !== 'Escape') return
      event.stopPropagation()
      setMenu(null)
      menu.trigger.focus()
    }
    document.addEventListener('pointerdown', outside)
    document.addEventListener('keydown', escape)
    return () => {
      document.removeEventListener('pointerdown', outside)
      document.removeEventListener('keydown', escape)
    }
  }, [menu])
  const canMove = !!onMoveToFile && !EXAMPLE_PROJECT
  const menuItems = menu?.modelFile ? 2 + Number(!!onOpenDocument) + Number(!!onEvaluate) : menu?.artifact ? 2 : 1
  const { children, modelFolders } = useMemo(() => {
    const entries = new Map<string, ProjectEntry>()
    const modelFolders = new Set<string>()
    for (const entry of tree ?? files.map<ProjectEntry>(item => ({ name: item.name, kind: 'model' }))) {
      const segments = entry.name.split('/')
      if (!showHidden && (entry.skyview || segments.some(segment => segment.startsWith('.')))) continue
      for (let i = 1; i < segments.length; i++) {
        const name = segments.slice(0, i).join('/')
        entries.set(name, { name, kind: 'directory' })
        if (isModelSource(entry)) modelFolders.add(name)
      }
      entries.set(entry.name, entry)
    }
    const children = new Map<string, ProjectEntry[]>()
    for (const entry of entries.values()) {
      const parent = entry.name.slice(0, entry.name.lastIndexOf('/') + 1)
      const siblings = children.get(parent) ?? []
      siblings.push(entry)
      children.set(parent, siblings)
    }
    const priority = (entry: ProjectEntry) => entry.kind === 'directory'
      ? modelFolders.has(entry.name) ? 0 : 2
      : isModelSource(entry) ? 1 : 3
    for (const siblings of children.values()) siblings.sort((a, b) => priority(a) - priority(b) || a.name.localeCompare(b.name))
    return { children, modelFolders }
  }, [files, tree, showHidden])
  function artifactRow(path: string, name: string, modelSource = false) {
    const Icon = modelSource ? FileCode2 : File
    return <div className="model-tree-line" key={path}>
      <button type="button" className={`project-file explorer-row ${modelSource ? 'project-model-file' : 'explorer-row-muted'}`}
        title={path} onClick={() => onOpenDocument?.(path)}
        {...tabActions({ file: path, artifact: true }, setMenu, onOpenDocument ?? (() => {}))}>
        <Icon size={15} aria-hidden="true" /><span>{name}</span>
      </button>
      <button type="button" className="icon-button project-file-actions" aria-label={`Actions for ${path}`} aria-haspopup="menu"
        aria-expanded={menu?.file === path} onClick={event => {
          const trigger = event.currentTarget
          const bounds = trigger.getBoundingClientRect()
          setMenu(menu?.file === path ? null : { file: path, artifact: true, x: bounds.left, y: bounds.bottom + 4, trigger })
        }}><Ellipsis size={14} aria-hidden="true" /></button>
    </div>
  }
  function rowsAt(prefix: string): ReactNode {
    const rows = children.get(prefix) ?? []
    return <>{rows.map(entry => {
        const { name: path, kind } = entry
        const name = path.slice(prefix.length)
        if (kind === 'directory') return <ProjectFolder key={path} activeFile={file?.name.startsWith(path + '/') ? file.name : undefined}
          summary={<summary className={modelFolders.has(path) ? 'explorer-row' : 'explorer-row explorer-row-muted'}>
            <Folder size={15} aria-hidden="true" /> <span>{name}</span>
            {changedFiles.some(file => file.startsWith(path + '/')) && <UnsavedDot label="Contains unsaved changes" />}
          </summary>}>
          {() => rowsAt(path + '/')}
        </ProjectFolder>
        if (kind === 'file') return artifactRow(path, name, isModelSource(entry))
        return <ModelEntry key={path} name={name} path={path} stamp={fileStamps.get(path)}
          projectionRevision={file?.projectionRevision}
          active={file?.name === path ? file : undefined}
          view={view} views={views} viewError={viewError} draft={layoutDrafts?.[path]}
          sourceDirty={sourceDirtyFile === path} onOpen={onOpen} onOpenDiagram={onOpenDiagram} onMenu={setMenu}
          actionsOpen={Boolean(menu?.modelFile && menu.file === path)} canMove={canMove} />
    })}</>
  }
  return <section className="project-tree" aria-label="Project map">
    <div className="project-tree-heading"><h3 className="pane-heading">Project map</h3>
      {PROJECT_ID && <ActionMenu label="Model actions" iconOnly>
        {actions}
        <button type="button" onClick={() => setShowHidden(value => !value)}>
          {showHidden ? 'Hide hidden files' : 'Show hidden files'}
        </button>
      </ActionMenu>}
    </div>
    {children.size ? rowsAt('') : <p className="explorer-message">
      {tree?.length ? 'No visible files in this project.' : 'No files in this project.'}
    </p>}
    {treeError && <p className="explorer-message" role="status">{treeError}</p>}
    {menu?.moveFile && menu.element && onMoveToFile && <ContextMenu label="Part actions" onDismiss={() => setMenu(null)}
      restoreFocus={() => menu.trigger.focus()} target={{ ...menu, items: [
        { label: 'Open in new tab', run: () => onOpenDiagram(menu.file, null, menu.element, true) },
        { label: 'Move to file…', run: () => { if (menu.element) onMoveToFile(menu.element, menu.file) } },
      ] }} />}
    {menu && !menu.moveFile && createPortal(<div ref={menuRef} className="diagram-tab-menu project-tab-menu" role="menu"
      aria-label={menu.modelFile || menu.artifact ? 'File actions' : 'Project diagram actions'}
      style={{ left: Math.max(4, Math.min(menu.x, window.innerWidth - 168)),
        top: Math.max(4, Math.min(menu.y, window.innerHeight - (menuItems * 29 + 16))) }}>
      <button type="button" role="menuitem" onClick={() => {
        setMenu(null)
        if (menu.artifact) onOpenDocument?.(menu.file)
        else (menu.modelFile ? onOpen : onOpenDiagram)(menu.file, menu.view ?? null, menu.element, true)
      }}>{menu.artifact ? 'Open file' : 'Open in new tab'}</button>
      {menu.modelFile && onOpenDocument && <button type="button" role="menuitem" onClick={() => {
        setMenu(null)
        onOpenDocument(menu.file)
      }}>Open in Code</button>}
      {menu.modelFile && onEvaluate && <button type="button" role="menuitem" onClick={() => {
        setMenu(null)
        onEvaluate(menu.file)
      }}>Evaluate calculation</button>}
      {menu.artifact && <a role="menuitem" href={artifactDownload(menu.file)}
        onClick={() => { setMenu(null); menu.trigger.focus() }}>Download file</a>}
      {menu.modelFile && <a role="menuitem" href={downloadUrl(menu.file)} download={menu.file.split('/').at(-1)}
        onClick={() => { setMenu(null); menu.trigger.focus() }}>Download .sysml</a>}
    </div>, document.body)}
  </section>
}

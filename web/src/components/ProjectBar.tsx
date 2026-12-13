import { useCallback, useEffect, useId, useImperativeHandle, useRef, useState, type FormEvent, type ReactNode, type Ref } from 'react'
import { createPortal } from 'react-dom'
import { Plus, Upload, GitBranch, Download, Boxes, CircleCheck, Copy, FolderOpen, Lock, RefreshCw, Settings2, Trash2, X } from 'lucide-react'
import { API_BASE, PROJECT_ID, WORKSPACE_ID } from '../api'
import { useDirectoryRefresh } from '../useDirectoryRefresh'
import { cloneRepository, createProject, createWorkspace, importRepository, openLocalFolder, projectRequest, removeProject, removeWorkspace, renameWorkspace, repositoryDisplayOrigin, updateProject, uploadProject, type ExampleInfo, type ProjectInfo, type WorkspaceInfo } from '../projects'
import LocalFolderPicker from './LocalFolderPicker'
import GitProjectForm, { type GitProjectFields } from './GitProjectForm'
import Modal from './Modal'
import { ConfirmModal } from './modals'
import ActionMenu from './ActionMenu'
import ToolbarButton from './ToolbarButton'
import { ContextHelp } from './HelpCenter'
import './ProjectBar.css'

const addProjectTabs = [
  ['examples', Boxes, 'Examples'], ['new', Plus, 'New project'], ['local', FolderOpen, 'Local folder'],
  ['git', GitBranch, 'Git'], ['upload', Upload, 'Upload ZIP'],
] as const
type Mode = typeof addProjectTabs[number][0]
type Selection = { workspaceId: string; projectId?: string }
const defaultWorkspace: WorkspaceInfo = { id: 'default', name: 'Default workspace' }
const projectWorkspace = (project: ProjectInfo) => project.workspaceId || defaultWorkspace.id

type Dialog = 'addProject' | 'addWorkspace' | 'workspaceSettings' | 'projectSettings' | 'duplicateExample'
type CatalogItem = 'workspace' | 'project'

function CatalogControls({ kind, onAdd, addDisabled, menu, children }: {
  kind: CatalogItem
  onAdd: () => void
  addDisabled: boolean
  menu: ReactNode
  children: ReactNode
}) {
  const add = kind === 'workspace' ? 'New workspace' : 'Add project'
  const actions = kind === 'workspace' ? 'Workspace actions' : 'Project actions'
  return <div className="catalog-controls">
    {children}
    <button type="button" className="icon-button tooltip" aria-label={add} data-tip={add}
      disabled={addDisabled} onClick={onAdd}><Plus size={16} /></button>
    <ActionMenu label={actions} iconOnly>{menu}</ActionMenu>
  </div>
}

export default function ProjectBar({ ref: settingsRef, sourceDirty, saving, workspaceHost, projectStandards, onValidateProject, onCheckSourceIndex, onRepositoryAvailable }: {
  ref?: Ref<{ openSettings: (trigger?: HTMLElement) => void; duplicateExample: () => void }>
  sourceDirty: boolean
  saving: boolean
  workspaceHost?: HTMLElement | null
  projectStandards?: ReactNode
  onValidateProject?: () => void
  onCheckSourceIndex?: () => void
  onRepositoryAvailable?: (available: boolean) => void
}) {
  const projectTabsId = useId()
  const [projects, setProjects] = useState<ProjectInfo[]>([])
  const [workspaces, setWorkspaces] = useState<WorkspaceInfo[]>([defaultWorkspace])
  const [catalogReady, setCatalogReady] = useState(false)
  const [localFolders, setLocalFolders] = useState(false)
  const [gitActions, setGitActions] = useState(false)
  const [dialog, setDialog] = useState<Dialog | null>(null)
  const [removing, setRemoving] = useState<CatalogItem | null>(null)
  const [settingsName, setSettingsName] = useState('')
  const [destination, setDestination] = useState('')
  const [examples, setExamples] = useState<ExampleInfo[]>([])
  const [mode, setMode] = useState<Mode>('examples')
  const [name, setName] = useState('')
  const [gitFields, setGitFields] = useState<GitProjectFields>({ name: '', repository: '', ref: '', directory: '' })
  const [directory, setDirectory] = useState('.')
  const [archive, setArchive] = useState<File | null>(null)
  const [busy, setBusy] = useState(false)
  const [error, setError] = useState('')
  const [projectSaved, setProjectSaved] = useState(false)
  const [pending, setPending] = useState<Selection | null>(null)
  const projectBar = useRef<HTMLDivElement>(null)
  const projectSettingsHeading = useRef<HTMLHeadingElement>(null)
  const projectSettingsTrigger = useRef<HTMLElement>(null)
  const close = useCallback(() => { if (!busy) setDialog(null) }, [busy])
  const closeProjectSettings = () => {
    if (busy) return
    setError('')
    close()
    const trigger = projectSettingsTrigger.current
    const control = trigger?.isConnected ? trigger : projectBar.current?.querySelector('summary')
    control?.focus()
  }

  useEffect(() => {
    if (dialog === 'projectSettings') projectSettingsHeading.current?.focus()
  }, [dialog])

  const refreshCatalog = useCallback(async (signal: AbortSignal) => {
    const catalog = await projectRequest<{ projects: ProjectInfo[]; workspaces?: WorkspaceInfo[]; localFolders?: boolean; gitActions?: boolean }>('projects', { signal, cache: 'no-store' })
    if (signal.aborted) return
    setProjects(catalog.projects)
    setWorkspaces(catalog.workspaces ?? [defaultWorkspace])
    setLocalFolders(!!catalog.localFolders)
    if (!catalog.localFolders) setMode(current => current === 'local' ? 'examples' : current)
    setGitActions(!!catalog.gitActions)
    setCatalogReady(true)
  }, [])
  useEffect(() => {
    const request = new AbortController()
    Promise.all([
      refreshCatalog(request.signal),
      projectRequest<{ examples: ExampleInfo[] }>('examples', { signal: request.signal }).then(library => {
        if (!request.signal.aborted) setExamples(library.examples)
      }),
    ]).catch(e => { if (!request.signal.aborted) setError(e.message) })
    return () => request.abort()
  }, [refreshCatalog])
  useDirectoryRefresh(refreshCatalog, !busy && !saving)

  const current = projects.find(p => p.id === PROJECT_ID)
  const repositoryAvailable = ['local', 'local-folder', 'git-clone'].includes(current?.origin.kind ?? '')
  useEffect(() => {
    onRepositoryAvailable?.(repositoryAvailable)
  }, [onRepositoryAvailable, repositoryAvailable])
  const workspaceId = current ? projectWorkspace(current) : WORKSPACE_ID || defaultWorkspace.id
  const activeWorkspace = workspaces.find(workspace => workspace.id === workspaceId)
  const workspaceProjects = projects.filter(project => projectWorkspace(project) === workspaceId)
  const projectDestination = workspaceId === defaultWorkspace.id ? undefined : workspaceId
  const managedProject = !!current && !current.readOnly && !['legacy', 'local'].includes(current.origin.kind)
  const registeredFolder = current?.origin.kind === 'local-folder'
  const removeProjectLabel = registeredFolder ? 'Unregister folder' : 'Remove project'
  const canRemoveWorkspace = !!activeWorkspace && !activeWorkspace.readOnly && workspaceId !== defaultWorkspace.id && !workspaceProjects.length
  const controlsDisabled = !catalogReady || busy || saving
  const navigate = ({ workspaceId, projectId }: Selection) => {
    // Each page keeps its original project-scoped API base until navigation.
    const url = new URL(location.href)
    url.search = ''
    url.hash = ''
    url.searchParams.set('workspace', workspaceId)
    if (projectId) url.searchParams.set('project', projectId)
    location.assign(url)
  }
  const switchTo = (selection: Selection) => {
    if (sourceDirty) setPending(selection)
    else navigate(selection)
  }
  const switchWorkspace = (id: string) => {
    if (id === workspaceId || busy || saving) return
    const preferred = projects.find(project => projectWorkspace(project) === id)
    switchTo({ workspaceId: id, projectId: preferred?.id })
  }
  const switchProject = (id: string) => {
    if (!id || id === PROJECT_ID || busy || saving) return
    switchTo({ workspaceId, projectId: id })
  }
  const run = async (action: () => Promise<ProjectInfo>) => {
    setBusy(true); setError('')
    try {
      const project = await action()
      setProjects(current => current.some(item => item.id === project.id) ? current : [...current, project])
      if (project.id === PROJECT_ID) setDialog(null)
      else switchTo({ workspaceId: projectWorkspace(project), projectId: project.id })
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const openDialog = (next: Dialog, trigger?: HTMLElement) => {
    projectSettingsTrigger.current = trigger ?? null
    setError('')
    setProjectSaved(false)
    setSettingsName(next === 'workspaceSettings' ? activeWorkspace?.name ?? '' :
      next === 'projectSettings' || next === 'duplicateExample' ? current?.name ?? '' : '')
    setDestination(next === 'duplicateExample' ? defaultWorkspace.id : workspaceId)
    setDialog(next)
  }
  useImperativeHandle(settingsRef, () => ({
    openSettings: trigger => openDialog('projectSettings', trigger),
    duplicateExample: () => {
      if (current?.origin.example && !controlsDisabled) openDialog('duplicateExample')
    },
  }))
  const submitSettings = async (event: FormEvent) => {
    event.preventDefault()
    if (busy || saving) return
    setBusy(true)
    setError('')
    setProjectSaved(false)
    try {
      if (dialog === 'addWorkspace') {
        const workspace = await createWorkspace(settingsName)
        setWorkspaces(list => [...list, workspace])
        switchTo({ workspaceId: workspace.id })
      } else if (dialog === 'workspaceSettings' && activeWorkspace) {
        const workspace = await renameWorkspace(activeWorkspace.id, settingsName)
        setWorkspaces(list => list.map(item => item.id === workspace.id ? workspace : item))
      } else if (dialog === 'projectSettings' && current) {
        const updated = await updateProject(current.id, settingsName, destination)
        setProjects(list => list.map(item => item.id === updated.id ? updated : item))
        const url = new URL(location.href)
        url.searchParams.set('workspace', projectWorkspace(updated))
        window.history.replaceState(null, '', url)
        setProjectSaved(true)
        return
      }
      setDialog(null)
    } catch (e) {
      setError(e instanceof Error ? e.message : String(e))
    } finally {
      setBusy(false)
    }
  }
  const removeSelected = async () => {
    if (busy || saving) throw new Error('Wait for the current operation to finish.')
    if (removing === 'workspace' && activeWorkspace) {
      await removeWorkspace(activeWorkspace.id)
      const preferred = projects.find(project => projectWorkspace(project) === defaultWorkspace.id)
      navigate({ workspaceId: defaultWorkspace.id, projectId: preferred?.id })
    } else if (removing === 'project' && current) {
      if (sourceDirty) throw new Error('Save or discard your changes before removing this project.')
      await removeProject(current.id)
      const next = workspaceProjects.find(project => project.id !== current.id)
      navigate({ workspaceId, projectId: next?.id })
    }
  }
  const exportSaved = async () => {
    setBusy(true); setError('')
    try {
      const response = await fetch(`${API_BASE}/export`)
      if (!response.ok) {
        const detail = await response.json()
        throw new Error(detail.error || 'Project export failed')
      }
      const url = URL.createObjectURL(await response.blob())
      const link = document.createElement('a')
      link.href = url; link.download = `${PROJECT_ID}.zip`
      document.body.appendChild(link); link.click(); link.remove()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    } catch (e) { setError(e instanceof Error ? e.message : String(e)) }
    finally { setBusy(false) }
  }
  const submit = (event: FormEvent) => {
    event.preventDefault()
    if (mode === 'new') void run(() => createProject(name, undefined, projectDestination))
    if (mode === 'upload' && archive) void run(() => uploadProject(name, archive, directory, projectDestination))
  }
  const projectTabs = addProjectTabs.filter(([value]) => value !== 'local' || localFolders)
  const selectProjectMode = (value: Mode) => { setMode(value); setError('') }

  return <>
    {workspaceHost && createPortal(<div className="workspace-picker">
      <label htmlFor="active-workspace">Workspace</label>
      <CatalogControls kind="workspace" onAdd={() => openDialog('addWorkspace')} addDisabled={controlsDisabled}
        menu={<>
          <button disabled={controlsDisabled || !activeWorkspace || activeWorkspace.readOnly} onClick={() => openDialog('workspaceSettings')}>
            <Settings2 size={14} /> Workspace settings
          </button>
          <button className="menu-destructive" disabled={controlsDisabled || !canRemoveWorkspace}
            title={workspaceId === defaultWorkspace.id ? 'The default workspace is required' :
              workspaceProjects.length ? 'Move or remove its projects first' : undefined}
            onClick={() => setRemoving('workspace')}><Trash2 size={14} /> Remove workspace</button>
        </>}>
        <select id="active-workspace" className="input" value={workspaceId} disabled={controlsDisabled} onChange={e => switchWorkspace(e.target.value)}>
          {!activeWorkspace && <option value={workspaceId}>{catalogReady ? 'Unavailable workspace' : 'Loading workspaces…'}</option>}
          {workspaces.map(workspace => <option key={workspace.id} value={workspace.id}>{workspace.name}</option>)}
        </select>
      </CatalogControls>
    </div>, workspaceHost)}
    <div className="project-bar" ref={projectBar}>
      <label className="pane-heading" htmlFor="active-project">Project</label>
      <CatalogControls kind="project" onAdd={() => openDialog('addProject')} addDisabled={controlsDisabled || !activeWorkspace || !!activeWorkspace.readOnly}
        menu={<>
          {onValidateProject && <button disabled={controlsDisabled} onClick={onValidateProject}>
            <CircleCheck size={14} /> Validate project
          </button>}
          {current?.readOnly && current.origin.example && <button disabled={controlsDisabled} onClick={() => openDialog('duplicateExample')}>
            <Copy size={14} /> Duplicate project
          </button>}
          <button disabled={controlsDisabled || !current} onClick={() => openDialog('projectSettings')}>
            <Settings2 size={14} /> Project settings
          </button>
          {onCheckSourceIndex && <button type="button" disabled={controlsDisabled || !current} onClick={onCheckSourceIndex}>
            <RefreshCw size={14} /> Check source index
          </button>}
          <button disabled={controlsDisabled || !current} onClick={() => void exportSaved()}>
            <Download size={14} /> Export project
          </button>
          <button className="menu-destructive" disabled={controlsDisabled || (!managedProject && !registeredFolder) || sourceDirty}
            title={sourceDirty ? 'Save or discard your changes first' : undefined} onClick={() => setRemoving('project')}>
            <Trash2 size={14} /> {removeProjectLabel}
          </button>
        </>}>
        <select id="active-project" className="input" value={PROJECT_ID} disabled={controlsDisabled || !workspaceProjects.length} onChange={e => switchProject(e.target.value)}>
          {!current && <option value={PROJECT_ID}>{!catalogReady ? 'Loading projects…' : PROJECT_ID ? 'Unavailable project' : workspaceProjects.length ? 'Choose a project' : 'No projects yet'}</option>}
          {workspaceProjects.map(project => <option key={project.id} value={project.id}>{project.name}</option>)}
        </select>
      </CatalogControls>
      {current?.origin.kind === 'git' && <span className="project-origin" title={repositoryDisplayOrigin(current.origin.repository)}>
        <GitBranch size={13} aria-hidden="true" /> Git snapshot · {current.origin.ref} · {current.origin.commit?.slice(0, 8)} · {current.origin.directory}
      </span>}
      {current && ['local', 'local-folder'].includes(current.origin.kind) && <span className="project-origin">Server folder</span>}
      {current?.readOnly && <span className="project-origin"><Lock size={13} aria-hidden="true" /> {current.origin.example ? 'Bundled example · Read only' : 'Read only'}</span>}
      {error && !dialog && <span role="alert" className="form-error">{error}</span>}
    </div>
    {dialog === 'duplicateExample' && current?.origin.example && <Modal title="Duplicate project"
      subtitle="Create an editable copy of this example." onClose={close}>
      <form className="project-form" onSubmit={event => {
        event.preventDefault()
        if (!busy) void run(() => createProject(settingsName, current.origin.example, destination))
      }}>
        <label className="field"><span className="field-label">Project name</span>
          <input className="input" required maxLength={120} value={settingsName} onChange={event => setSettingsName(event.target.value)} />
        </label>
        <label className="field"><span className="field-label">Destination workspace</span>
          <select className="input" value={destination} onChange={event => setDestination(event.target.value)}>
            {workspaces.filter(workspace => !workspace.readOnly).map(workspace =>
              <option key={workspace.id} value={workspace.id}>{workspace.name}</option>)}
          </select>
        </label>
        {error && <p className="form-error" role="alert">{error}</p>}
        <button className="btn btn-primary" type="submit" disabled={busy}>Duplicate project</button>
      </form>
    </Modal>}
    <section id="project-settings-panel" className="project-settings" hidden={dialog !== 'projectSettings'} aria-labelledby="project-settings-title"
      onKeyDown={event => {
        if (event.key === 'Escape' && !event.defaultPrevented) {
          event.stopPropagation()
          closeProjectSettings()
        }
      }}>
      <div className="project-settings-heading">
        <h3 id="project-settings-title" ref={projectSettingsHeading} tabIndex={-1}>Project settings</h3>
        <ContextHelp label="Project settings" topic="configure-a-project" />
        <ToolbarButton icon={X} label="Close project settings" onClick={closeProjectSettings} disabled={busy} />
      </div>
      {managedProject && <form className="project-form" onSubmit={event => void submitSettings(event)}>
        <label className="field">
          <span className="field-label">Project name</span>
          <input className="input" required maxLength={120} disabled={busy} value={settingsName}
            onChange={event => { setSettingsName(event.target.value); setProjectSaved(false) }} />
        </label>
        <label className="field">
          <span className="field-label">Workspace</span>
          <select className="input" required disabled={busy} value={destination}
            onChange={event => { setDestination(event.target.value); setProjectSaved(false) }}>
            {workspaces.filter(workspace => !workspace.readOnly).map(workspace => <option key={workspace.id} value={workspace.id}>{workspace.name}</option>)}
          </select>
        </label>
        {error && dialog === 'projectSettings' && <p role="alert" className="form-error">{error}</p>}
        <button className="btn btn-primary" type="submit" disabled={busy || saving}>Save changes</button>
        {projectSaved && <small role="status">Project settings saved.</small>}
      </form>}
      {projectStandards}
    </section>
    {dialog === 'addProject' && <Modal title="Add project" subtitle={`Add a project to ${activeWorkspace?.name ?? workspaceId}.`} wide onClose={close}>
      <div className="project-tabs" role="tablist" aria-label="Add a project" onKeyDown={event => {
        if (busy || event.altKey || event.ctrlKey || event.metaKey || event.shiftKey) return
        const index = projectTabs.findIndex(([value]) => value === mode)
        if (index < 0) return
        const last = projectTabs.length - 1
        let next: number
        switch (event.key) {
          case 'ArrowLeft':
            next = index === 0 ? last : index - 1
            break
          case 'ArrowRight':
            next = index === last ? 0 : index + 1
            break
          case 'Home':
            next = 0
            break
          case 'End':
            next = last
            break
          default:
            return
        }
        event.preventDefault()
        selectProjectMode(projectTabs[next][0])
        event.currentTarget.querySelectorAll<HTMLButtonElement>('[role="tab"]')[next]?.focus()
      }}>
        {projectTabs.map(([value, Icon, title]) => <button key={value} type="button" role="tab"
          id={`${projectTabsId}-tab-${value}`} aria-controls={`${projectTabsId}-panel-${value}`}
          aria-selected={mode === value} tabIndex={mode === value ? 0 : -1} disabled={busy}
          className={`btn ${mode === value ? 'btn-primary primary-focus' : ''}`} onClick={() => selectProjectMode(value)}>
          <Icon size={14} aria-hidden="true" /> {title}
        </button>)}
      </div>
      {projectTabs.map(([value]) => <section className="project-tab-panel" key={value} role="tabpanel"
        id={`${projectTabsId}-panel-${value}`} aria-labelledby={`${projectTabsId}-tab-${value}`}
        hidden={mode !== value} tabIndex={mode === value ? 0 : -1}>
        {mode === value && <>
          {mode === 'examples' ? <div className="project-examples">
            <p className="form-hint">Start an editable copy. The bundled example stays available for your next experiment.</p>
            {examples.map(example => <div className="project-example" key={example.id}>
              <div><strong>{example.name}</strong>{example.description && <p>{example.description}</p>}</div>
              <button className="btn" disabled={busy} onClick={() => void run(() => createProject(example.name, example.id, projectDestination))}>Use example</button>
            </div>)}
          </div> : mode === 'git' ? <GitProjectForm fields={gitFields} busy={busy} disabled={saving || !!activeWorkspace?.readOnly}
            canClone={gitActions} onChange={fields => { setGitFields(fields); setError('') }}
            onAdd={(action, { name, repository, ref, directory }) => {
              const add = action === 'clone' ? cloneRepository : importRepository
              void run(() => add(name, repository, ref, directory, projectDestination))
            }} /> : mode === 'local' ? <LocalFolderPicker disabled={busy || saving} readOnly={!!activeWorkspace?.readOnly}
            onOpen={(root, path, title) => void run(() => openLocalFolder(root, path, title, projectDestination))} /> : <form className="project-form" onSubmit={submit}>
            <label className="field"><span className="field-label">Project name{mode === 'upload' ? ' (optional for exported projects)' : ''}</span>
              <input className="input" value={name} maxLength={120} required={mode !== 'upload'} disabled={busy} onChange={e => setName(e.target.value)} placeholder="My project" /></label>
            {mode === 'upload' && <label className="field"><span className="field-label">ZIP archive</span>
              <input className="input" type="file" accept=".zip,application/zip" required disabled={busy} onChange={e => setArchive(e.target.files?.[0] || null)} />
              <span className="form-hint">Up to 64 MiB total, 16 MiB per file. Include at least one .sysml model. Relative paths, assets and saved views are kept.</span></label>}
            {mode === 'upload' && <label className="field"><span className="field-label">Directory inside archive</span>
              <input className="input" value={directory} disabled={busy} onChange={e => setDirectory(e.target.value)} placeholder="." />
              <span className="form-hint">Use . for the root or a path such as models/drone. A single enclosing ZIP folder is removed before this selection.</span></label>}
            <button className="btn btn-primary" disabled={busy || saving} type="submit">{busy ? 'Preparing project…' : mode === 'new' ? 'Create project' : 'Import project'}</button>
          </form>}
          {busy && mode === 'examples' && <p role="status">Preparing project…</p>}
          {error && <p className="form-error" role="alert">{error}</p>}
          {!localFolders && <p className="form-hint project-local-note">Server folders and existing Git checkouts can also be made available by the person running SkyView.</p>}
        </>}
      </section>)}
    </Modal>}
    {(dialog === 'addWorkspace' || dialog === 'workspaceSettings') && <Modal
      title={dialog === 'addWorkspace' ? 'New workspace' : 'Workspace settings'}
      onClose={close}>
      <form className="project-form" onSubmit={event => void submitSettings(event)}>
        <label className="field">
          <span className="field-label">Workspace name</span>
          <input className="input" required maxLength={120} disabled={busy}
            value={settingsName} onChange={event => setSettingsName(event.target.value)} />
        </label>
        {error && <p role="alert" className="form-error">{error}</p>}
        <button className="btn btn-primary" type="submit" disabled={busy || saving}>
          {dialog === 'addWorkspace' ? 'Create workspace' : 'Save changes'}
        </button>
      </form>
    </Modal>}
    {removing && <ConfirmModal
      title={removing === 'workspace' ? 'Remove workspace?' : `${removeProjectLabel}?`}
      confirmLabel={removing === 'workspace' ? 'Remove workspace' : removeProjectLabel}
      message={removing === 'workspace' ? `Remove “${activeWorkspace?.name}” from the workspace selector?` :
        registeredFolder ? `Unregister “${current?.name}” from this workspace? Its model files and SkyView history are kept. Reopen the folder to use them again.` :
          `Remove “${current?.name}” from this workspace? Saved files are retained on the server.`}
      onClose={() => setRemoving(null)} onConfirm={removeSelected} />}
    {pending && <ConfirmModal title="Discard unsaved changes?" message="Switching will discard the unsaved changes in the current project." confirmLabel="Discard and switch" danger={false} onClose={() => setPending(null)} onConfirm={async () => navigate(pending)} />}
  </>
}

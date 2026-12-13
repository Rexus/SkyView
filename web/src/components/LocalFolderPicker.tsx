import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { ArrowUp, ChevronRight, Folder, FolderOpen, HardDrive, RefreshCw } from 'lucide-react'
import { listLocalFolderRoots, listLocalFolders, type LocalFolderListing, type LocalFolderRoots } from '../projects'
import { HelpLabel } from './HelpCenter'

type RecentFolder = { root: string; path: string }
type BrowseRequest = { path: string; focusList: boolean; openName?: string }
type Browser = {
  root: string
  input: string
  listing?: LocalFolderListing
  pending?: BrowseRequest
  error?: string
  focusList?: boolean
}

const locations: Browser = { root: '', input: '' }
const recentKey = 'skyview-local-folder-recents'
const errorMessage = (error: unknown) => error instanceof Error ? error.message : String(error)

function readRecentFolders(): RecentFolder[] {
  try {
    const saved: unknown = JSON.parse(window.sessionStorage.getItem(recentKey) ?? '[]')
    if (Array.isArray(saved)) return saved.filter(item =>
      typeof item?.root === 'string' && typeof item?.path === 'string' && item.path !== '.').slice(0, 5)
  } catch { /* The folder browser works without session storage. */ }
  return []
}

function rememberFolder(root: string, path: string) {
  const recent = [{ root, path }, ...readRecentFolders().filter(item => item.root !== root || item.path !== path)].slice(0, 5)
  try { window.sessionStorage.setItem(recentKey, JSON.stringify(recent)) }
  catch { /* Keep these shortcuts in memory if storage is unavailable. */ }
  return recent
}

export default function LocalFolderPicker({ disabled, readOnly = false, onOpen }: {
  disabled: boolean
  readOnly?: boolean
  onOpen: (root: string, path: string, name: string) => void
}) {
  const pathId = useId()
  const serverHintId = useId()
  const listMessageId = useId()
  const list = useRef<HTMLUListElement>(null)
  const activeBrowse = useRef<BrowseRequest | undefined>(undefined)
  const registration = useRef({ onOpen, allowed: !disabled && !readOnly })
  registration.current = { onOpen, allowed: !disabled && !readOnly }
  const [catalog, setCatalog] = useState<LocalFolderRoots>({ roots: [], localApprovals: false })
  const [refresh, setRefresh] = useState(0)
  const [loadingRoots, setLoadingRoots] = useState(true)
  const [rootsError, setRootsError] = useState('')
  const [browser, setBrowser] = useState<Browser>(locations)
  const [focusedRow, setFocusedRow] = useState('')
  const [picked, setPicked] = useState<string>()
  const [recent, setRecent] = useState(readRecentFolders)
  const [name, setName] = useState('')

  useEffect(() => {
    const request = new AbortController()
    listLocalFolderRoots(request.signal).then(result => {
      if (request.signal.aborted) return
      setCatalog(result)
      setBrowser(current => current.root && !result.roots.includes(current.root)
        ? { ...locations, error: 'The selected location is no longer approved.', focusList: true }
        : current)
    }).catch(error => {
      if (!request.signal.aborted) setRootsError(errorMessage(error))
    }).finally(() => {
      if (!request.signal.aborted) setLoadingRoots(false)
    })
    return () => request.abort()
  }, [refresh])

  const { root, pending, listing } = browser
  useEffect(() => {
    if (!root || !pending) return
    const request = new AbortController()
    listLocalFolders(root, pending.path, request.signal).then(result => {
      if (request.signal.aborted || activeBrowse.current !== pending) return
      setBrowser(current => current.pending === pending ? {
        root, listing: result, input: current.input === pending.path ? result.path : current.input, focusList: pending.focusList,
      } : current)
      if (result.path !== '.') setRecent(rememberFolder(root, result.path))
      if (pending.openName !== undefined && registration.current.allowed) {
        registration.current.onOpen(root, result.path, pending.openName)
      }
    }).catch(error => {
      if (request.signal.aborted) return
      setBrowser(current => current.pending === pending ? {
        ...current, pending: undefined, error: errorMessage(error), focusList: pending.focusList,
      } : current)
    })
    return () => request.abort()
  }, [root, pending])

  const rows = root ? listing?.folders ?? [] : catalog.roots
  const tabStop = rows.includes(focusedRow) ? focusedRow : rows[0]
  useEffect(() => {
    if (disabled || loadingRoots || !list.current) return
    if (pending?.focusList && !list.current.contains(document.activeElement)) list.current.focus()
    if (!browser.focusList || pending) return
    const target = list.current.querySelector<HTMLButtonElement>('button[tabindex="0"]') ?? list.current
    target.focus()
    setBrowser(current => ({ ...current, focusList: false }))
  }, [browser.focusList, pending, listing, root, disabled, loadingRoots])

  const browse = (nextRoot: string, path: string, focusList: boolean, openName?: string) => {
    if (disabled) return
    const next = { path, focusList, openName }
    activeBrowse.current = next
    setPicked(undefined)
    setBrowser(current => ({
      root: nextRoot, input: path, listing: current.root === nextRoot ? current.listing : undefined,
      pending: next,
    }))
  }
  const refreshLocations = () => {
    if (loadingRoots) return
    setRootsError('')
    setLoadingRoots(true)
    setRefresh(attempt => attempt + 1)
    if (root) browse(root, listing?.path ?? '.', false)
  }
  const goToLocations = () => {
    activeBrowse.current = undefined
    setPicked(undefined)
    setFocusedRow(root)
    setBrowser({ ...locations, focusList: true })
  }
  const moveFocus = (event: KeyboardEvent<HTMLUListElement>) => {
    if (disabled || !['ArrowUp', 'ArrowDown', 'Home', 'End'].includes(event.key)) return
    const buttons = Array.from(event.currentTarget.querySelectorAll('button'))
    const current = buttons.findIndex(button => button === event.target)
    if (current < 0) return
    event.preventDefault()
    const next = event.key === 'Home' ? 0 : event.key === 'End' ? buttons.length - 1
      : Math.max(0, Math.min(buttons.length - 1, current + (event.key === 'ArrowUp' ? -1 : 1)))
    buttons[next]?.focus()
  }
  const currentPath = listing?.path ?? '.'
  const segments = currentPath === '.' ? [] : currentPath.split('/')
  const recentFolders = recent.filter(item => catalog.roots.includes(item.root))
  const selectedChild = picked && rows.includes(picked) ? picked : undefined
  const selectedFolder = pending?.openName !== undefined ? pending.path : selectedChild ?? currentPath
  const selectedListing = !pending && !browser.error && browser.input.trim() === currentPath && selectedFolder === currentPath
    ? listing : undefined
  const listMessage = pending ? 'Loading folder…' : loadingRoots ? 'Loading approved locations…'
    : !rows.length && !rootsError && !browser.error ? root ? 'No subfolders' : 'No approved locations yet' : ''
  const canOpen = !disabled && !readOnly && !loadingRoots && !rootsError && !pending && !browser.error &&
    !!listing && catalog.roots.includes(root) && browser.input.trim() === currentPath
  const goToPath = () => {
    const path = browser.input.trim()
    if (root && path) browse(root, path, false)
  }
  const browseRow = (path: string) => browse(root || path, root ? path : '.', true)
  const refreshLabel = root ? 'Refresh folder' : 'Refresh approved locations'

  return <form className="project-form local-folder-picker" onSubmit={event => {
    event.preventDefault()
    if (!canOpen) return
    if (selectedFolder === currentPath) onOpen(root, currentPath, name)
    else browse(root, selectedFolder, false, name)
  }}>
    <p id={serverHintId} className="form-hint">Browse approved folders and mounts on the computer running SkyView. Use Upload ZIP for files on this browser’s device.</p>
    <div className="field">
      <HelpLabel label="Server folder path" htmlFor={pathId} topic="open-a-local-folder" />
      <div className="local-folder-address">
        <input id={pathId} className="input" value={browser.input} aria-describedby={serverHintId}
          placeholder={!root ? 'Choose an approved location' : undefined}
          autoComplete="off" spellCheck={false} disabled={disabled || !root || pending?.openName !== undefined} maxLength={1024}
          onChange={event => {
            const input = event.target.value
            setPicked(undefined)
            setBrowser(current => ({ ...current, input, error: undefined }))
          }}
          onKeyDown={event => {
            if (event.key === 'Enter' && !event.nativeEvent.isComposing) {
              event.preventDefault()
              goToPath()
            }
          }} />
        <button className="btn" type="button" disabled={disabled || !root || !!pending || !browser.input.trim()}
          onClick={goToPath}>Go to path</button>
      </div>
    </div>
    <div className="local-folder-toolbar">
      {root && <button className="icon-button" type="button" title="Parent folder" aria-label="Parent folder"
        disabled={disabled || !listing || !segments.length} onClick={() => browse(root, segments.slice(0, -1).join('/') || '.', true)}>
        <ArrowUp size={15} aria-hidden="true" />
      </button>}
      <nav className="local-folder-path" aria-label="Folder location">
        <ol>
          <li>{root
            ? <button className="local-folder-crumb" type="button" disabled={disabled} onClick={goToLocations}>Locations</button>
            : <span aria-current="location">Locations</span>}</li>
          {root && <li><ChevronRight size={13} aria-hidden="true" />{segments.length
            ? <button className="local-folder-crumb" type="button" disabled={disabled} onClick={() => browse(root, '.', true)}>{root}</button>
            : <span aria-current="location">{root}</span>}</li>}
          {segments.map((segment, index) => {
            const path = segments.slice(0, index + 1).join('/')
            return <li key={path}><ChevronRight size={13} aria-hidden="true" />{index === segments.length - 1
              ? <span aria-current="location">{segment}</span>
              : <button className="local-folder-crumb" type="button" disabled={disabled} onClick={() => browse(root, path, true)}>{segment}</button>}</li>
          })}
        </ol>
      </nav>
      <button className="icon-button" type="button" title={refreshLabel} aria-label={refreshLabel}
        disabled={disabled} aria-disabled={loadingRoots || undefined} aria-busy={loadingRoots || undefined}
        onClick={refreshLocations}><RefreshCw size={15} aria-hidden="true" /></button>
    </div>
    <div className="local-folder-results">
      {!root && <h3 className="local-folder-list-label">Approved locations</h3>}
      <ul className="local-folder-list" role="list" ref={list} aria-label={root ? 'Subfolders' : 'Approved locations'}
        aria-describedby={listMessage ? listMessageId : undefined} aria-busy={loadingRoots || !!pending}
        tabIndex={-1} onKeyDown={moveFocus}>
        {rows.map(path => <li key={path}><button type="button" className="local-folder-row"
          tabIndex={path === tabStop ? 0 : -1} disabled={disabled || !!pending || loadingRoots}
          aria-pressed={root ? picked === path : undefined}
          onFocus={() => setFocusedRow(path)} onClick={() => root ? setPicked(path) : browseRow(path)}
          onDoubleClick={() => { if (root) browseRow(path) }}
          onKeyDown={event => {
            if (root && event.key === 'Enter' && !event.nativeEvent.isComposing) {
              event.preventDefault()
              browseRow(path)
            }
          }}>
          {root ? <Folder size={16} aria-hidden="true" /> : <HardDrive size={16} aria-hidden="true" />}
          <span>{root ? path.split('/').at(-1) : path}</span>
          <ChevronRight size={14} aria-hidden="true" />
        </button></li>)}
      </ul>
      {listMessage && <p id={listMessageId} className="local-folder-message" role="status">{listMessage}</p>}
      {!root && recentFolders.length > 0 && <>
        <h3 className="local-folder-list-label">Recent folders</h3>
        <ul className="local-folder-list" role="list" aria-label="Recent folders" onKeyDown={moveFocus}>
          {recentFolders.map(item => <li key={JSON.stringify([item.root, item.path])}>
            <button type="button" className="local-folder-row" disabled={disabled || loadingRoots}
              onClick={() => browse(item.root, item.path, true)}>
              <Folder size={16} aria-hidden="true" /><span>{item.root} / {item.path}</span><ChevronRight size={14} aria-hidden="true" />
            </button>
          </li>)}
        </ul>
      </>}
    </div>
    {(rootsError || browser.error) && <p className="form-error" role="alert">{browser.error || rootsError}</p>}
    {catalog.approvalWarnings?.length ? <ul className="local-folder-warnings">
      {catalog.approvalWarnings.map(warning => <li key={warning}>{warning}</li>)}
    </ul> : null}
    {catalog.localApprovals && <details className="local-folder-approval" open={!catalog.roots.length || undefined}>
      <summary>Authorize a server location</summary>
      <p className="form-hint">Run this command in a terminal on the SkyView server, then refresh approved locations.</p>
      <code>skyview local-folder authorize -workspace &lt;workspace&gt; -name &lt;id&gt; -directory &lt;path&gt;</code>
      <p className="form-hint">SkyView must be started with <code>-local-folder-approvals</code> to use these approvals.</p>
    </details>}
    {root && <label className="field"><span className="field-label">Project name (optional)</span>
        <input className="input" value={name} onChange={event => setName(event.target.value)} disabled={disabled || readOnly} maxLength={120} />
      </label>}
    {listing && <div className="local-folder-selection">
      <p className="field-label">Selected folder</p>
      <p>{root}{selectedFolder !== '.' && ` / ${selectedFolder}`}</p>
      {selectedListing?.readOnly
        ? <p className="form-hint" role="status">This folder is mounted read-only on the SkyView server. You can open it to inspect the model.</p>
        : <p className="form-hint">SkyView opens this folder in place. {selectedListing
          ? 'Saves edit the original files.' : 'The server checks access when you open it.'}</p>}
    </div>}
    {readOnly && <p className="form-hint">Choose a writable workspace to open a project.</p>}
    <button className="btn btn-primary" type="submit" disabled={!canOpen}><FolderOpen size={15} aria-hidden="true" /> Open folder</button>
  </form>
}

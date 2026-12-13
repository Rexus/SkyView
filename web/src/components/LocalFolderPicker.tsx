import { useEffect, useId, useRef, useState, type KeyboardEvent } from 'react'
import { ArrowUp, ChevronRight, Folder, FolderOpen, HardDrive, RefreshCw } from 'lucide-react'
import { listLocalFolderRoots, listLocalFolders, type LocalFolderListing, type LocalFolderRoots } from '../projects'
import { HelpLabel } from './HelpCenter'
import Modal from './Modal'

type RecentFolder = { root: string; path: string }
export type LocalFolderSelection = RecentFolder & { readOnly?: true }
type BrowseRequest = { path: string; focusList?: boolean; select?: boolean }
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

export function rememberLocalFolder({ root, path }: LocalFolderSelection) {
  if (path === '.') return
  const recent = [{ root, path }, ...readRecentFolders().filter(item => item.root !== root || item.path !== path)].slice(0, 5)
  try { window.sessionStorage.setItem(recentKey, JSON.stringify(recent)) }
  catch { /* The folder browser works without session storage. */ }
}

export default function LocalFolderPicker({ initialFolder, onSelect, onClose, disabled = false }: {
  initialFolder?: LocalFolderSelection
  onSelect: (folder: LocalFolderSelection) => void
  onClose: () => void
  disabled?: boolean
}) {
  const formId = useId()
  const pathId = useId()
  const serverHintId = useId()
  const listMessageId = useId()
  const list = useRef<HTMLUListElement>(null)
  const selection = useRef({ onSelect, allowed: !disabled })
  selection.current = { onSelect, allowed: !disabled }
  const [catalog, setCatalog] = useState<LocalFolderRoots>({ roots: [], localApprovals: false })
  const [refresh, setRefresh] = useState(0)
  const [loadingRoots, setLoadingRoots] = useState(true)
  const [rootsError, setRootsError] = useState('')
  const [browser, setBrowser] = useState<Browser>(() => initialFolder
    ? { root: initialFolder.root, input: initialFolder.path, pending: { path: initialFolder.path } }
    : locations)
  const activeBrowse = useRef(browser.pending)
  const [focusedRow, setFocusedRow] = useState('')
  const [picked, setPicked] = useState<string>()
  const [recent] = useState(readRecentFolders)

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
  const approvedRoot = catalog.roots.includes(root)
  useEffect(() => {
    if (!root || !pending || loadingRoots || rootsError || !approvedRoot) return
    const request = new AbortController()
    listLocalFolders(root, pending.path, request.signal).then(result => {
      if (request.signal.aborted || activeBrowse.current !== pending) return
      setBrowser(current => current.pending === pending ? {
        root, listing: result, input: current.input === pending.path ? result.path : current.input, focusList: pending.focusList,
      } : current)
      if (pending.select && selection.current.allowed) {
        activeBrowse.current = undefined
        selection.current.onSelect({ root, path: result.path, readOnly: result.readOnly })
      }
    }).catch(error => {
      if (request.signal.aborted) return
      setBrowser(current => current.pending === pending ? {
        ...current, pending: undefined, error: errorMessage(error), focusList: pending.focusList,
      } : current)
    })
    return () => request.abort()
  }, [root, pending, loadingRoots, rootsError, approvedRoot])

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

  const browse = (nextRoot: string, next: BrowseRequest) => {
    if (disabled) return
    activeBrowse.current = next
    setPicked(undefined)
    setBrowser(current => ({
      root: nextRoot, input: next.path, listing: current.root === nextRoot ? current.listing : undefined,
      pending: next,
    }))
  }
  const refreshLocations = () => {
    if (loadingRoots) return
    setRootsError('')
    setLoadingRoots(true)
    setRefresh(attempt => attempt + 1)
    if (root) browse(root, { path: listing?.path ?? '.' })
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
  const selectedFolder = pending?.select ? pending.path : selectedChild ?? currentPath
  const selectedListing = !pending && !browser.error && browser.input.trim() === currentPath && selectedFolder === currentPath
    ? listing : undefined
  const listMessage = loadingRoots ? 'Loading approved locations…' : pending && !rootsError ? 'Loading folder…'
    : !rows.length && !rootsError && !browser.error ? root ? 'No subfolders' : 'No approved locations yet' : ''
  const canSelect = !disabled && !loadingRoots && !rootsError && !pending && !browser.error &&
    !!listing && approvedRoot && browser.input.trim() === currentPath
  const goToPath = () => {
    const path = browser.input.trim()
    if (root && path) browse(root, { path })
  }
  const browseRow = (path: string) => browse(root || path, { path: root ? path : '.', focusList: true })
  const refreshLabel = root ? 'Refresh folder' : 'Refresh approved locations'
  const close = () => {
    activeBrowse.current = undefined
    onClose()
  }

  return <Modal title="Browse folders" wide onClose={close} footer={<>
    <button className="btn" type="button" onClick={close}>Cancel</button>
    <button className="btn btn-primary" type="submit" form={formId} disabled={!canSelect}>
      <FolderOpen size={15} aria-hidden="true" /> Select folder
    </button>
  </>}>
  <form id={formId} className="project-form local-folder-picker" onSubmit={event => {
    event.preventDefault()
    if (!canSelect || !listing) return
    if (selectedFolder === currentPath) onSelect({ root, path: listing.path, readOnly: listing.readOnly })
    else browse(root, { path: selectedFolder, select: true })
  }}>
    <p id={serverHintId} className="form-hint">Browse approved folders and mounts on the computer running SkyView.
      Use Upload for ZIP files on this browser’s device.</p>
    <div className="field">
      <HelpLabel label="Server folder path" htmlFor={pathId} topic="open-a-local-folder" />
      <div className="local-folder-address">
        <input id={pathId} className="input" value={browser.input} aria-describedby={serverHintId}
          placeholder={!root ? 'Choose an approved location' : undefined}
          autoComplete="off" spellCheck={false} readOnly={!root} disabled={disabled || pending?.select} maxLength={1024}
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
        disabled={disabled || !listing || !segments.length} onClick={() => browse(root,
          { path: segments.slice(0, -1).join('/') || '.', focusList: true })}>
        <ArrowUp size={15} aria-hidden="true" />
      </button>}
      <nav className="local-folder-path" aria-label="Folder location">
        <ol>
          <li>{root
            ? <button className="local-folder-crumb" type="button" disabled={disabled} onClick={goToLocations}>Locations</button>
            : <span aria-current="location">Locations</span>}</li>
          {root && <li><ChevronRight size={13} aria-hidden="true" />{segments.length
            ? <button className="local-folder-crumb" type="button" disabled={disabled}
              onClick={() => browse(root, { path: '.', focusList: true })}>{root}</button>
            : <span aria-current="location">{root}</span>}</li>}
          {segments.map((segment, index) => {
            const path = segments.slice(0, index + 1).join('/')
            return <li key={path}><ChevronRight size={13} aria-hidden="true" />{index === segments.length - 1
              ? <span aria-current="location">{segment}</span>
              : <button className="local-folder-crumb" type="button" disabled={disabled}
                onClick={() => browse(root, { path, focusList: true })}>{segment}</button>}</li>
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
              onClick={() => browse(item.root, { path: item.path, focusList: true })}>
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
    {listing && <div className="local-folder-selection">
      <p className="field-label">Selected folder</p>
      <p>{root}{selectedFolder !== '.' && ` / ${selectedFolder}`}</p>
      {selectedListing?.readOnly
        ? <p className="form-hint" role="status">This folder is mounted read-only on the SkyView server. You can open it to inspect the model.</p>
        : <p className="form-hint">{selectedListing
          ? 'SkyView opens this folder in place. Saves edit the original files.' : 'The server checks access when you select this folder.'}</p>}
    </div>}
  </form>
  </Modal>
}

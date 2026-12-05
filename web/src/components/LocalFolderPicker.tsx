import { useEffect, useId, useState } from 'react'
import { ArrowUp, FolderOpen } from 'lucide-react'
import { listLocalFolderRoots, listLocalFolders, type LocalFolderListing } from '../projects'
import { HelpLabel } from './HelpCenter'

export default function LocalFolderPicker({ disabled, onOpen }: {
  disabled: boolean
  onOpen: (root: string, path: string, name: string) => void
}) {
  const pathId = useId()
  const [roots, setRoots] = useState<string[]>([])
  const [location, setLocation] = useState({ root: '', path: '.' })
  const [pathInput, setPathInput] = useState('.')
  const [name, setName] = useState('')
  const [listing, setListing] = useState<LocalFolderListing>()
  const [error, setError] = useState('')

  useEffect(() => {
    const request = new AbortController()
    listLocalFolderRoots(request.signal).then(result => {
      if (request.signal.aborted) return
      setRoots(result.roots)
      if (result.roots[0]) setLocation({ root: result.roots[0], path: '.' })
    }).catch(error => { if (!request.signal.aborted) setError(error.message) })
    return () => request.abort()
  }, [])

  useEffect(() => {
    if (!location.root) return
    const request = new AbortController()
    setListing(undefined)
    setError('')
    listLocalFolders(location.root, location.path, request.signal).then(result => {
      if (!request.signal.aborted) setListing(result)
    }).catch(error => { if (!request.signal.aborted) setError(error.message) })
    return () => request.abort()
  }, [location])

  const browse = (path: string, root = location.root) => {
    setLocation({ root, path })
    setPathInput(path)
  }
  const parent = listing?.path.split('/').slice(0, -1).join('/') || '.'
  return <form className="project-form local-folder-picker" onSubmit={event => {
    event.preventDefault()
    if (!disabled && location.root) onOpen(location.root, pathInput, name)
  }}>
    <label className="field"><span className="field-label">Approved root</span>
      <select className="input" value={location.root} disabled={disabled || !roots.length} onChange={event => browse('.', event.target.value)}>
        {roots.map(root => <option key={root} value={root}>{root}</option>)}
      </select>
    </label>
    <div className="field">
      <HelpLabel label="Folder path on the SkyView server" htmlFor={pathId} topic="open-a-local-folder" />
      <input id={pathId} className="input" value={pathInput} onChange={event => setPathInput(event.target.value)} disabled={disabled} />
    </div>
    <div className="local-folder-browse">
      <button className="btn" type="button" title="Parent folder" aria-label="Parent folder" disabled={disabled || !listing || listing.path === '.'} onClick={() => browse(parent)}><ArrowUp size={14} /></button>
      <select className="input" aria-label="Subfolder" value="" disabled={disabled || !listing?.folders.length} onChange={event => browse(event.target.value)}>
        <option value="">{listing?.folders.length ? 'Choose a subfolder' : 'No subfolders'}</option>
        {listing?.folders.map(path => <option key={path} value={path}>{path.split('/').at(-1)}</option>)}
      </select>
      <button className="btn" type="button" disabled={disabled || !location.root} onClick={() => browse(pathInput)}>Browse</button>
    </div>
    {error && <p role="status" className="explorer-message">{error}</p>}
    <label className="field"><span className="field-label">Project name (optional)</span>
      <input className="input" value={name} onChange={event => setName(event.target.value)} disabled={disabled} />
    </label>
    <button className="btn btn-primary" type="submit" disabled={disabled || !location.root}><FolderOpen size={14} /> Open folder</button>
  </form>
}

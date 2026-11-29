import { useEffect, useMemo, useState } from 'react'
import { BookOpen, FileCode2, Folder } from 'lucide-react'
import { getLibraryCatalog, type LibraryCatalog } from '../api'
import StandardsBundleDetails from './StandardsBundleDetails'

interface Entries {
  directories: Map<string, Entries>
  files: string[]
}

function libraryTree(files: string[]) {
  const root: Entries = { directories: new Map(), files: [] }
  for (const file of files) {
    const dirs = file.split('/').slice(0, -1)
    let folder = root
    for (const name of dirs) {
      let child = folder.directories.get(name)
      if (!child) {
        child = { directories: new Map(), files: [] }
        folder.directories.set(name, child)
      }
      folder = child
    }
    folder.files.push(file)
  }
  return root
}

function LibraryEntries({ entries, expanded, onOpen }: { entries: Entries; expanded: boolean; onOpen: (file: string) => void }) {
  return <>
    {[...entries.directories].map(([name, children]) => <details key={name} open={expanded || undefined}>
      <summary className="explorer-row library-folder"><Folder size={13} aria-hidden="true" />{name}</summary>
      <div className="project-tree-level"><LibraryEntries entries={children} expanded={expanded} onOpen={onOpen} /></div>
    </details>)}
    {entries.files.map(file => <button type="button" className="explorer-row library-file" key={file} title={file}
      onClick={() => onOpen(file)}><FileCode2 size={13} aria-hidden="true" />{file.split('/').at(-1)}</button>)}
  </>
}

export default function LibraryNavigator({ onOpen, version }: { onOpen: (file: string) => void; version?: string }) {
  const [opened, setOpened] = useState(false)
  const [attempt, retry] = useState(0)
  const [catalog, setCatalog] = useState<LibraryCatalog>()
  const [failure, setFailure] = useState('')
  const [filter, setFilter] = useState('')
  const query = filter.trim().toLowerCase()
  useEffect(() => {
    if (!opened) return
    const request = new AbortController()
    setCatalog(undefined)
    setFailure('')
    getLibraryCatalog(request.signal).then(value => {
      if (!request.signal.aborted) setCatalog(value)
    }).catch(error => {
      if (!request.signal.aborted) setFailure(String(error.message ?? error))
    })
    return () => request.abort()
  }, [opened, attempt, version])
  const tree = useMemo(() => libraryTree((catalog?.files ?? []).filter(file => file.toLowerCase().includes(query))), [catalog, query])

  return <details className="project-tree library-navigation" onToggle={event => setOpened(event.currentTarget.open)}>
    <summary className="explorer-row library-folder"><BookOpen size={14} aria-hidden="true" /> Standards &amp; libraries</summary>
    {!catalog && !failure && <p className="explorer-message" role="status">Loading standard libraries…</p>}
    {catalog && <>
      <StandardsBundleDetails bundle={catalog.bundle} commit={catalog.commit} />
      {!!catalog.files.length && <>
        <input className="input input-sm library-filter" aria-label="Find library sources" placeholder="Find library sources…" value={filter}
          onChange={event => setFilter(event.target.value)} />
        <div className="project-tree-level"><LibraryEntries entries={tree} expanded={!!query} onOpen={onOpen} /></div>
        {!tree.directories.size && !tree.files.length && <p className="explorer-message">No matching library files.</p>}
      </>}
    </>}
    {(failure || catalog?.error) && <div className="explorer-message">
      <p role="alert">{failure || catalog?.error}</p>
      <button type="button" className="btn btn-sm" onClick={() => { setFailure(''); setCatalog(undefined); retry(value => value + 1) }}>Retry</button>
    </div>}
  </details>
}

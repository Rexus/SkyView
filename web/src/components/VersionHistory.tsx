import { useCallback, useEffect, useId, useLayoutEffect, useRef, useState } from 'react'
import { ChevronDown, History, Loader2 } from 'lucide-react'
import { getHistory } from '../api'
import type { Revision } from '../types'
import { formatBytes, formatTime } from '../utils'
import Modal from './Modal'

interface Props {
  fileName: string
  sourceDirty: boolean
  saving: boolean
  onRestore: (revision: string) => Promise<void>
}

export function VersionHistoryMenu(props: Props) {
  const id = useId()
  const trigger = useRef<HTMLButtonElement>(null)
  const menu = useRef<HTMLDivElement>(null)
  const [open, setOpen] = useState(false)

  const position = useCallback(() => {
    if (!trigger.current || !menu.current) return
    const bounds = trigger.current.getBoundingClientRect()
    const viewport = document.documentElement.clientWidth
    const width = Math.min(310, viewport - 16)
    const left = Math.max(8, Math.min(bounds.right - width, viewport - width - 8))
    menu.current.style.setProperty('--history-left', left + 'px')
    menu.current.style.setProperty('--history-top', bounds.bottom + 4 + 'px')
    menu.current.style.setProperty('--history-width', width + 'px')
  }, [])

  useLayoutEffect(() => {
    const toolbar = trigger.current?.closest('.source-toolbar, .view-toolbar') ?? trigger.current?.parentElement
    if (!open || !toolbar) return
    position()
    window.addEventListener('resize', position)
    const observer = new ResizeObserver(position)
    observer.observe(toolbar)
    return () => {
      window.removeEventListener('resize', position)
      observer.disconnect()
    }
  }, [open, position])

  return <>
    <button ref={trigger} type="button" className="btn btn-sm tooltip version-history-trigger source-compact-action" popoverTarget={id}
      aria-label="History" data-tip="History" aria-expanded={open} aria-controls={id} onClick={position}>
      <History size={13} aria-hidden="true" /><span className="source-compact-label">History</span>
      <ChevronDown size={12} className="source-compact-label" aria-hidden="true" />
    </button>
    <div ref={menu} id={id} popover="auto" className="action-menu-items version-history-menu"
      role="region" aria-label="Version history"
      onToggle={event => setOpen(event.currentTarget.matches(':popover-open'))}>
      {open && <>
        <div className="version-history-heading"><strong>Version history</strong><span title={props.fileName}>{props.fileName}</span></div>
        <HistoryEntries {...props} onRestored={() => menu.current?.hidePopover()} />
      </>}
    </div>
  </>
}

export function VersionHistoryModal({ onClose, ...props }: Props & { onClose: () => void }) {
  return <Modal title="Version history" subtitle={props.fileName} icon={<History size={18} />}
    onClose={onClose} footer={<button className="btn" onClick={onClose}>Close</button>}>
    <HistoryEntries {...props} onRestored={onClose} />
  </Modal>
}

function HistoryEntries({ fileName, sourceDirty, saving, onRestore, onRestored }: Props & { onRestored: () => void }) {
  const [revisions, setRevisions] = useState<Revision[] | null>(null)
  const [error, setError] = useState('')
  const [restoring, setRestoring] = useState<string | null>(null)

  useEffect(() => {
    const request = new AbortController()
    getHistory(fileName, request.signal).then(snapshots => {
      if (!request.signal.aborted) setRevisions(snapshots)
    }).catch(failure => {
      if (!request.signal.aborted) setError(failure instanceof Error ? failure.message : String(failure))
    })
    return () => request.abort()
  }, [fileName])

  const restore = async (revision: string) => {
    setRestoring(revision)
    setError('')
    try {
      await onRestore(revision)
      onRestored()
    } catch (failure) {
      setError(failure instanceof Error ? failure.message : String(failure))
    } finally {
      setRestoring(null)
    }
  }

  return <div className="version-history-entries">
    {error && <p className="version-history-error" role="alert">{error}</p>}
    {sourceDirty && <p>Save or revert source edits to restore a snapshot.</p>}
    {!revisions && !error && <p role="status"><Loader2 size={13} className="spin" /> Loading snapshots…</p>}
    {revisions?.length === 0 && <p>No snapshots yet. They appear after the first save.</p>}
    {!!revisions?.length && <>
      {!sourceDirty && <p>Restoring keeps a snapshot of the current version.</p>}
      <ul>
        {revisions.map(revision => (
          <li key={revision.id}>
            <button type="button" className="btn btn-sm version-history-entry"
              disabled={sourceDirty || saving || restoring !== null} onClick={() => void restore(revision.id)}>
              <span>{formatTime(revision.savedAt)} <small>{formatBytes(revision.size)}</small></span>
              <span>{restoring === revision.id ? 'Restoring…' : 'Restore'}</span>
            </button>
          </li>
        ))}
      </ul>
    </>}
  </div>
}

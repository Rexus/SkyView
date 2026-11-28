import { useEffect, useState } from 'react'
import { DocumentationPreview } from './ElementDocumentation'
import Modal from './Modal'

export default function ProjectCredits({ onClose }: { onClose: () => void }) {
  const [credits, setCredits] = useState<string>()
  const [unavailable, setUnavailable] = useState(false)

  useEffect(() => {
    const request = new AbortController()
    fetch('/CREDITS.md', { signal: request.signal })
      .then(async response => {
        if (!response.ok || !response.headers.get('content-type')?.startsWith('text/plain')) {
          throw new Error('Could not load project credits')
        }
        const document = await response.text()
        if (!request.signal.aborted) setCredits(document.replace(/^# [^\r\n]+\r?\n\s*/, ''))
      })
      .catch(() => { if (!request.signal.aborted) setUnavailable(true) })
    return () => request.abort()
  }, [])

  return (
    <Modal title="Project credits" onClose={onClose}>
      {unavailable ? <p role="alert">Project credits could not be loaded.</p>
        : credits === undefined ? <p role="status">Loading project credits…</p>
        : <DocumentationPreview value={credits} />}
    </Modal>
  )
}

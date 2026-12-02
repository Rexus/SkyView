import { useEffect, useState } from 'react'
import { appPath } from '../appPath'
import { DocumentationPreview } from './ElementDocumentation'

export default function WorkbenchDocument({ path, name }: { path: string; name: string }) {
  const [content, setContent] = useState<string>()
  const [unavailable, setUnavailable] = useState(false)

  useEffect(() => {
    const request = new AbortController()
    fetch(appPath(path), { signal: request.signal })
      .then(async response => {
        if (!response.ok || !response.headers.get('content-type')?.startsWith('text/plain')) {
          throw new Error('Document unavailable')
        }
        const markdown = await response.text()
        if (!request.signal.aborted) setContent(markdown.replace(/^# [^\r\n]+\r?\n\s*/, ''))
      })
      .catch(() => { if (!request.signal.aborted) setUnavailable(true) })
    return () => request.abort()
  }, [path])

  if (unavailable) return <p role="status">{name} unavailable.</p>
  if (content === undefined) return <p role="status">Loading {name.toLowerCase()}…</p>
  return <DocumentationPreview value={content} />
}

import { useEffect, useRef, useState } from 'react'
import { ArrowUpCircle, ChevronUp, TriangleAlert } from 'lucide-react'
import { bundleLabel, releaseDate, type ReleaseUpdates, type StandardsBundle } from '../standards'
import { useDisclosureDismissal } from '../useDisclosureDismissal'
import StandardsBundleDetails from './StandardsBundleDetails'

export interface StandardsIdentity {
  release: { release: string; specification: string; specificationStatus: string; releaseCommit: string }
  bundle: StandardsBundle
  pin: { release: string; lockSHA256: string }
  defaultRelease: string
  available: StandardsBundle[]
  lockSHA256: string
  adapterSHA256: string
  state: string
  error?: string
  scope: string
}

type SwitchIssue = { file: string; line: number; message: string; severity: string }

async function identityRequest(url: string, init: RequestInit) {
  const response = await fetch(url, { ...init, cache: 'no-store' })
  const body = await response.json()
  if (!response.ok) return { error: body.error ?? 'Standards could not be verified.', issues: body.diagnostics as SwitchIssue[] | undefined }
  if (!body.release?.release || !body.bundle || !body.lockSHA256) return { error: 'Incomplete standards information.' }
  return { info: body as StandardsIdentity }
}

export default function StandardsVersion({ projectId, sourceBusy, onIdentity, onSwitch }: {
  projectId?: string
  sourceBusy?: boolean
  onIdentity?: (info: StandardsIdentity | null) => void
  onSwitch?: () => void
}) {
  const [info, setInfo] = useState<StandardsIdentity | null>()
  const [error, setError] = useState('')
  const [updates, setUpdates] = useState<ReleaseUpdates>()
  const [candidate, setCandidate] = useState<string>()
  const [switchMessage, setSwitchMessage] = useState('')
  const [switchError, setSwitchError] = useState('')
  const [issues, setIssues] = useState<SwitchIssue[]>([])
  const [switching, setSwitching] = useState(false)
  const mutation = useRef<AbortController | undefined>(undefined)
  const identityLoad = useRef<AbortController | undefined>(undefined)
  const { ref, onKeyDown } = useDisclosureDismissal()
  const path = projectId ? `/api/projects/${encodeURIComponent(projectId)}/standards` : '/api/standards'

  useEffect(() => {
    const refresh = async () => {
      if (mutation.current) return
      identityLoad.current?.abort()
      const load = new AbortController()
      identityLoad.current = load
      try {
        const result = await identityRequest(path, { signal: load.signal })
        if (!load.signal.aborted) {
          setInfo(result.info ?? null)
          setError(result.error ?? '')
        }
      } catch (err) {
        if (!load.signal.aborted) { setInfo(null); setError(String(err instanceof Error ? err.message : err)) }
      }
    }
    void refresh()
    window.addEventListener('focus', refresh)
    return () => {
      window.removeEventListener('focus', refresh)
      identityLoad.current?.abort()
      mutation.current?.abort()
    }
  }, [path])

  useEffect(() => {
    const load = new AbortController()
    const refresh = () => fetch('/api/standards/updates', { signal: load.signal, cache: 'no-store' })
      .then(response => response.ok ? response.json() : {})
      .then(value => { if (!load.signal.aborted) setUpdates(value) })
      .catch(() => { if (!load.signal.aborted) setUpdates({}) })
    void refresh()
    const interval = window.setInterval(refresh, 30 * 60 * 1000)
    return () => { load.abort(); window.clearInterval(interval) }
  }, [])
  useEffect(() => { if (info !== undefined) onIdentity?.(info) }, [info, onIdentity])

  async function apply() {
    if (!info || candidate === undefined || sourceBusy || mutation.current) return
    identityLoad.current?.abort()
    const request = new AbortController()
    mutation.current = request
    setSwitching(true)
    setSwitchMessage('Checking the project with the selected bundle…')
    setSwitchError('')
    setIssues([])
    try {
      const result = await identityRequest(path, {
        method: 'PUT', headers: { 'Content-Type': 'application/json' },
        body: JSON.stringify({ release: candidate }), signal: request.signal,
      })
      if (result.info) {
        setInfo(result.info)
        setCandidate(undefined)
        setSwitchMessage(`Now using ${result.info.bundle.release}.`)
        onSwitch?.()
      } else {
        setSwitchMessage('')
        setSwitchError(result.error ?? 'Bundle selection could not be verified.')
        setIssues(result.issues?.filter(issue => issue.severity === 'error') ?? [])
      }
    } catch (err) {
      if (!request.signal.aborted) {
        setSwitchMessage('')
        setSwitchError(String(err instanceof Error ? err.message : err))
      }
    } finally {
      mutation.current = undefined
      if (!request.signal.aborted) setSwitching(false)
    }
  }

  if (!info) return <span className="status-standard" title={error || 'Checking the standards bundle'} data-testid="standards-version">
    {error ? 'Standards unavailable' : 'Standards…'}
  </span>
  const verified = info.state === 'verified'
  const sysml = info.bundle.editions?.find(item => item.name === 'SysML')
  const label = bundleLabel(info.bundle) || info.release.specification || 'Standards'
  const date = releaseDate(info.bundle.publishedAt)
  const officialUpdate = updates?.published && date && Date.parse(updates.published.publishedAt) > Date.parse(info.bundle.publishedAt)
  const appUpdate = updates?.app?.newer
  const updateHint = [officialUpdate ? `Published bundle ${updates.published?.release} available` : '',
    appUpdate ? `SkyView ${updates.app?.version} available` : ''].filter(Boolean).join(' · ')
  const state = verified ? 'Verified locally' : 'Checker unavailable'
  const title = `${label} · ${info.bundle.release} · ${state}${date ? ` · Published ${date}` : ''}${updateHint ? `\n${updateHint}` : ''}${info.error ? `\n${info.error}` : ''}`
  const value = candidate ?? info.pin.release
  return <details className="standards-status" ref={ref} onKeyDown={onKeyDown}>
    <summary className="build-status-summary" data-testid="standards-version" title={title}
      aria-label={`Standards · ${label} · ${info.bundle.release} · ${state}${updateHint ? ` · ${updateHint}` : ''}`}>
      {sysml ? `SysML ${sysml.version} · ` : 'Standards · '}{info.bundle.release}
      {info.bundle.status === 'preview' && <span className="badge badge-info">Preview</span>}
      {!verified && <TriangleAlert className="status-warning" size={13} aria-hidden="true" />}
      {updateHint && <ArrowUpCircle className="standards-update-icon" size={13} aria-hidden="true" />}
      <ChevronUp size={11} aria-hidden="true" />
    </summary>
    <div className="build-status-panel standards-panel">
      <strong>{projectId ? 'Project standards' : 'Standards'}</strong>
      <StandardsBundleDetails bundle={info.bundle} commit={info.release.releaseCommit} />
      <div className="standards-checker" title={info.scope}>{state}{info.pin.release ? ' · Project pin' : ' · Build default'}</div>
      {info.error && <p role="alert">{info.error}</p>}
      {projectId && (info.available.length > 1 || info.pin.release) && <form className="standards-picker"
        onSubmit={event => { event.preventDefault(); void apply() }}>
        <label htmlFor="standards-choice">Project bundle</label>
        <div>
          <select id="standards-choice" value={value} disabled={switching || sourceBusy} onChange={event => {
            setCandidate(event.target.value); setSwitchError(''); setSwitchMessage(''); setIssues([])
          }}>
            <option value="">Build default ({info.defaultRelease})</option>
            {info.pin.release && !info.available.some(bundle => bundle.release === info.pin.release) &&
              <option value={info.pin.release} disabled>{info.pin.release} (unavailable)</option>}
            {info.available.map(bundle => <option key={bundle.release} value={bundle.release}>
              {bundle.release} · {bundleLabel(bundle)}{bundle.status === 'preview' ? ' (Preview)' : ''}
            </option>)}
          </select>
          <button type="submit" className="btn btn-sm" disabled={switching || sourceBusy || value === info.pin.release}>Check and switch</button>
        </div>
        {sourceBusy && <small>Save or revert source edits before switching.</small>}
        {switchMessage && <small role="status">{switchMessage}</small>}
        {switchError && <p role="alert">{switchError}</p>}
        {!!issues.length && <ul>{issues.slice(0, 5).map((issue, index) => <li key={index}>
          {issue.file}:{issue.line} {issue.message}
        </li>)}{issues.length > 5 && <li>{issues.length - 5} more project errors</li>}</ul>}
      </form>}
      <section className="standards-updates" aria-label="Release updates">
        <strong>Release updates</strong>
        {!updates ? <p>Checking for updates…</p> : updates.disabled ? <p>Update checks are off.</p> : <ul title={updates.checkedAt ? `Checked ${updates.checkedAt}` : undefined}>
          <li>{officialUpdate ? 'Update available' : 'Latest published bundle'}{' '}
            {updates.published
              ? <a href={updates.published.url} target="_blank" rel="noreferrer" title={bundleLabel(updates.published)}>{updates.published.release}</a>
              : 'Unknown'}
            {updates.published && <span> · {releaseDate(updates.published.publishedAt)}</span>}
          </li>
          {updates.preview && <li>Preview bundle <a href={updates.preview.url} target="_blank" rel="noreferrer"
            title={bundleLabel(updates.preview)}>{updates.preview.release}</a> · {releaseDate(updates.preview.publishedAt)}</li>}
          <li>{appUpdate ? 'SkyView update' : 'Latest SkyView release'}{' '}
            {updates.app ? <a href={updates.app.url} target="_blank" rel="noreferrer">{updates.app.version}</a> : 'Unknown'}
            {updates.app && <span> · {releaseDate(updates.app.publishedAt)}</span>}
          </li>
        </ul>}
      </section>
    </div>
  </details>
}

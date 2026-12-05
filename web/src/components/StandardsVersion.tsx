import { useEffect, useId, useRef, useState } from 'react'
import { BookOpen } from 'lucide-react'
import { bundleLabel, releaseDate, type ReleaseUpdates, type StandardsBundle } from '../standards'
import StandardsBundleDetails from './StandardsBundleDetails'
import { appPath } from '../appPath'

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
  const response = await fetch(appPath(url), { ...init, cache: 'no-store' })
  const body = await response.json()
  if (!response.ok) return { error: body.error ?? 'Standards could not be verified.', issues: body.diagnostics as SwitchIssue[] | undefined }
  if (!body.release?.release || !body.bundle || !body.lockSHA256) return { error: 'Incomplete standards information.' }
  return { info: { ...body, available: Array.isArray(body.available) ? body.available : [] } as StandardsIdentity }
}

const checkerStatus = (info: StandardsIdentity) => info.state === 'verified' ? 'Verified locally' : 'Checker unavailable'
const bundleSource = (info: StandardsIdentity) => info.pin.release ? 'Project pin' : 'Build default'

function bundleFreshness(info: StandardsIdentity, updates?: ReleaseUpdates) {
  const { bundle, available } = info
  const published = Date.parse(bundle.publishedAt)
  // Preview and published bundles belong to separate release channels.
  const configured = available.filter(item => item.status === bundle.status)
  const newer = configured.filter(item => item.release !== bundle.release && Date.parse(item.publishedAt) > published)
    .sort((a, b) => Date.parse(b.publishedAt) - Date.parse(a.publishedAt))[0]
  const upstream = updates?.disabled ? undefined : bundle.status === 'preview' ? updates?.preview : updates?.published
  const details = [
    newer ? `Newer configured bundle ${newer.release}` : '',
    upstream ? `Latest upstream ${bundle.status === 'preview' ? 'preview' : 'published'} bundle ${upstream.release}` : '',
  ]
  if (info.state !== 'verified') return { label: 'Unavailable', tone: 'danger', details }
  if (newer) return { label: 'Legacy', tone: 'warning', details }
  if (upstream && Number.isFinite(Date.parse(upstream.publishedAt)) &&
      bundle.status && configured.some(item => item.release === bundle.release) &&
      configured.every(item => Number.isFinite(Date.parse(item.publishedAt))) && Number.isFinite(published)) {
    const channel = bundle.status === 'preview' ? 'preview' : 'published'
    return { label: 'Latest', tone: 'success', details: [`Latest supported ${channel} bundle`, ...details] }
  }
  return { label: 'Unknown', tone: 'muted', details: [...details,
    updates?.disabled ? 'Release freshness unknown. Update checks are off.' : 'Release freshness unknown'] }
}

export default function StandardsVersion({ info, updates, onOpen }: {
  info?: StandardsIdentity | null
  updates?: ReleaseUpdates
  onOpen?: (trigger: HTMLButtonElement) => void
}) {
  const tooltipId = useId()
  const [hovered, setHovered] = useState(false)
  const [focused, setFocused] = useState(false)
  const [dismissed, setDismissed] = useState(false)
  const showTooltip = (hovered || focused) && !dismissed
  useEffect(() => {
    if (!showTooltip) return
    const dismiss = (event: KeyboardEvent) => {
      if (event.key === 'Escape') setDismissed(true)
    }
    document.addEventListener('keydown', dismiss)
    return () => document.removeEventListener('keydown', dismiss)
  }, [showTooltip])

  const status = info ? bundleFreshness(info, updates) : info === null
    ? { label: 'Unavailable', tone: 'danger', details: ['Checker unavailable'] }
    : { label: 'Checking…', tone: 'muted', details: ['Checking the standards bundle…'] }
  const label = info ? bundleLabel(info.bundle) || info.release.specification || 'Standards' : 'Standards'
  const release = info ? `${label} · ${info.bundle.release}` : label
  const preview = info?.bundle.status === 'preview'
  const name = [release, preview && 'Preview', status.label, onOpen && 'Open Project settings'].filter(Boolean).join(' · ')
  const details = [...(info ? [checkerStatus(info), bundleSource(info), info.error] : []), ...status.details].filter(Boolean)
  return <span className="standards-tooltip-anchor" onPointerEnter={() => { setHovered(true); setDismissed(false) }}
    onPointerLeave={() => setHovered(false)}>
    <button type="button" className="status-standard build-status-summary" data-testid="standards-version"
      aria-label={name} aria-describedby={tooltipId} onClick={event => onOpen?.(event.currentTarget)}
      aria-disabled={!onOpen || undefined} aria-controls={onOpen ? 'project-settings-panel' : undefined}
      onFocus={() => { setFocused(true); setDismissed(false) }} onBlur={() => setFocused(false)}>
      <BookOpen size={13} aria-hidden="true" />
      <span className="status-standard-label">{release}</span>
      {preview && <span className="badge badge-info">Preview</span>}
      <span className={`badge badge-${status.tone}`}>{status.label}</span>
    </button>
    <span className="standards-tooltip" role="tooltip" id={tooltipId} hidden={!showTooltip}>
      {info && <span aria-hidden="true">{release} · </span>}
      {details.join(' · ')}
    </span>
  </span>
}

export function ProjectStandards({ projectId, sourceBusy, onIdentity, onUpdates, onSwitch }: {
  projectId?: string
  sourceBusy?: boolean
  onIdentity?: (info: StandardsIdentity | null | undefined) => void
  onUpdates?: (updates: ReleaseUpdates | undefined) => void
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
  const path = projectId ? `/api/projects/${encodeURIComponent(projectId)}/standards` : '/api/standards'

  useEffect(() => {
    setInfo(undefined)
    setError('')
    setCandidate(undefined)
    setSwitchMessage('')
    setSwitchError('')
    setIssues([])
    setSwitching(false)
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
      mutation.current = undefined
    }
  }, [path])

  useEffect(() => {
    const load = new AbortController()
    const refresh = () => fetch(appPath('/api/standards/updates'), { signal: load.signal, cache: 'no-store' })
      .then(response => response.ok ? response.json() : {})
      .then(value => { if (!load.signal.aborted) setUpdates(value) })
      .catch(() => { if (!load.signal.aborted) setUpdates({}) })
    void refresh()
    const interval = window.setInterval(refresh, 30 * 60 * 1000)
    return () => { load.abort(); window.clearInterval(interval) }
  }, [])
  useEffect(() => { onIdentity?.(info) }, [info, onIdentity])
  useEffect(() => { onUpdates?.(updates) }, [updates, onUpdates])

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
      if (request.signal.aborted) return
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
      if (mutation.current === request) mutation.current = undefined
      if (!request.signal.aborted) setSwitching(false)
    }
  }

  const officialUpdate = info && updates?.published && Date.parse(updates.published.publishedAt) > Date.parse(info.bundle.publishedAt)
  const appUpdate = updates?.app?.newer
  const value = candidate ?? info?.pin.release
  return <section className="standards-panel" aria-label="Project standards">
    <h4>Standards</h4>
    {!info ? <p role={error ? 'alert' : 'status'}>{error || 'Checking the standards bundle…'}</p> : <>
      <StandardsBundleDetails bundle={info.bundle} commit={info.release.releaseCommit} />
      <div className="standards-checker" title={info.scope}>{checkerStatus(info)} · {bundleSource(info)}</div>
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
    </>}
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
  </section>
}

import { useState } from 'react'
import { ChevronUp, Copy } from 'lucide-react'
import { deploymentLabel, type AboutInfo } from '../about'
import { useDisclosureDismissal } from '../useDisclosureDismissal'
import type { StandardsIdentity } from './StandardsVersion'
import BrandMark, { brandDescription, brandPurpose } from './BrandMark'

const copyrightLabel = '© SkyView'

function releaseLabel(info: AboutInfo['build']) {
  if (info.official) {
    const labels: Record<string, string> = {
      stable: 'Official release',
      alpha: 'Official alpha',
      beta: 'Official beta',
      rc: 'Official release candidate',
    }
    return labels[info.channel] ?? 'Official prerelease'
  }
  return info.channel === 'stable' || info.channel === 'unknown'
    ? 'Unofficial build'
    : 'Unofficial build · ' + info.channel + ' base'
}

export default function BuildStatus({ about, unavailable, standards, modelRevision, onOpenCredits }: {
  about: AboutInfo | null
  unavailable: boolean
  standards: StandardsIdentity | null
  modelRevision?: string
  onOpenCredits: () => void
}) {
  const [message, setMessage] = useState('')
  const [manualCopy, setManualCopy] = useState(false)
  const { ref, close, onKeyDown } = useDisclosureDismissal()
  if (!about) return <>
    <span title={unavailable ? 'Build information unavailable' : 'Loading build information'}>{unavailable ? 'Build unavailable' : 'Build…'}</span>
    <span className="build-copyright">{copyrightLabel}</span>
  </>

  const { build } = about
  const badge = !build.official
    ? { label: 'Unofficial', tone: 'danger' }
    : build.channel === 'stable'
      ? { label: 'Official', tone: 'success' }
      : { label: 'Preview', tone: 'info' }
  const info = {
    build: { ...build, copyright: copyrightLabel },
    deployment: about.mode,
    sysml: standards ? {
      release: standards.release.release,
      specification: standards.release.specification,
      releaseCommit: standards.release.releaseCommit,
      lockSHA256: standards.lockSHA256,
      adapterSHA256: standards.adapterSHA256,
      checkerState: standards.state,
      publishedAt: standards.bundle?.publishedAt,
      editions: standards.bundle?.editions,
      projectPin: standards.pin?.release || undefined,
    } : null,
    modelRevision,
  }
  const report = JSON.stringify(info, null, 2)
  const copy = async () => {
    try {
      await navigator.clipboard.writeText(report)
      setMessage('Build report copied')
    } catch {
      setManualCopy(true)
      setMessage('Select and copy the build report')
    }
  }
  return <>
    <details className="build-status" ref={ref} onKeyDown={onKeyDown}
      onToggle={e => { if (!e.currentTarget.open) { setMessage(''); setManualCopy(false) } }}>
      <summary className="build-status-summary" aria-label={`Build information · ${build.version} · ${releaseLabel(build)}`}
        title={`${build.version} · ${releaseLabel(build)}`}>
        <span>{build.version}</span>
        <span className={`badge badge-${badge.tone}`} aria-hidden="true">{badge.label}</span>
        <ChevronUp size={11} aria-hidden="true" />
      </summary>
      <div className="build-status-panel">
        <div className="build-brand">
          <BrandMark size={44} />
          <div>
            <strong>SkyView {build.version}</strong>
            <p>{brandDescription}</p>
          </div>
        </div>
        <p className="build-purpose">{brandPurpose}</p>
        <dl>
          <dt>Build</dt><dd>{releaseLabel(build)}</dd>
          <dt>Deployment</dt><dd>{deploymentLabel(about.mode)}</dd>
          <dt>Source revision</dt><dd className="mono">{build.revision ?? 'Unknown'}</dd>
          <dt>Source state</dt><dd>{build.sourceState}</dd>
          {modelRevision && <><dt>Model revision</dt><dd className="mono">{modelRevision}</dd></>}
          {standards && <>
            <dt>Specification</dt><dd>{standards.release.specification} · {standards.release.release}</dd>
            <dt>Checker</dt><dd>{standards.state === 'verified' ? 'Verified locally' : standards.error ?? 'Unavailable'}</dd>
          </>}
          {build.tag && <><dt>Release tag</dt><dd><a href={build.repository + '/releases/tag/' + encodeURIComponent(build.tag)} target="_blank" rel="noreferrer">{build.tag}</a></dd></>}
          <dt>Runtime</dt><dd>{build.platform} · {build.goVersion}</dd>
          <dt>Executable SHA-256</dt><dd className="mono">{build.executableSHA256 ?? 'Unavailable'}</dd>
        </dl>
        <p className="build-attribution">
          <a href="/LICENSE" target="_blank" rel="noreferrer">{build.license} License</a>
          {' · '}
          <button type="button" aria-haspopup="dialog" onClick={() => { close(true); onOpenCredits() }}>
            Project credits
          </button>
        </p>
        <button className="btn btn-sm" type="button" onClick={() => void copy()}><Copy size={13} /> Copy build report</button>
        <span className="build-copy-feedback" role="status">{message}</span>
        {manualCopy && <textarea className="textarea mono" aria-label="Build report" rows={6}
          value={report} readOnly autoFocus onFocus={e => e.target.select()} />}
      </div>
    </details>
    <a className="build-copyright" href={build.repository} target="_blank" rel="noreferrer" title="SkyView on GitHub">
      {copyrightLabel}
    </a>
  </>
}

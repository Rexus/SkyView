import { useEffect, useState } from 'react'
import { Copy } from 'lucide-react'
import { deploymentLabel, type AboutInfo } from '../about'
import { appPath } from '../appPath'
import BrandMark, { brandCopyright, brandDescription } from './BrandMark'
import { releaseBadge } from './BuildStatus'
import Modal from './Modal'
import StandardsBundleDetails from './StandardsBundleDetails'
import type { StandardsIdentity } from './StandardsVersion'
import WorkbenchDocument from './WorkbenchDocument'

const unknown = 'Unavailable'

export default function AboutDialog({ about, standards, projectId, modelRevision, onClose }: {
  about: AboutInfo | null
  standards?: StandardsIdentity | null
  projectId?: string
  modelRevision?: string
  onClose: () => void
}) {
  const [runtime, setRuntime] = useState<StandardsIdentity | null>()
  const [message, setMessage] = useState('')
  const [manualCopy, setManualCopy] = useState(false)

  useEffect(() => {
    if (standards) return
    const request = new AbortController()
    const path = projectId ? `/api/projects/${encodeURIComponent(projectId)}/standards` : '/api/standards'
    fetch(appPath(path), { signal: request.signal, cache: 'no-store' })
      .then(async response => {
        const info = await response.json() as StandardsIdentity
        if (!response.ok || !info.release || !info.bundle) throw new Error('Standards unavailable')
        if (!request.signal.aborted) setRuntime(info)
      })
      .catch(() => { if (!request.signal.aborted) setRuntime(null) })
    return () => request.abort()
  }, [standards, projectId])

  const active = standards ?? runtime
  const build = about?.build
  const badge = build && releaseBadge(build)
  const repository = build?.repository ?? 'https://github.com/Rexus/SkyView'
  const tag = build?.official && build.tag ? encodeURIComponent(build.tag) : undefined
  const downloads = tag ? `${repository}/releases/download/${tag}` : undefined
  const evidence = downloads && build?.validationLockSHA256 ? downloads + '/sysml-validation.json' : undefined
  const performance = downloads && evidence && downloads + '/performance-baseline.json'
  const matches = Boolean(evidence && active?.state === 'verified' && active.lockSHA256 === build?.validationLockSHA256)
  const report = JSON.stringify({
    build: build ? {
      version: build.version, tag: build.tag, official: build.official, channel: build.channel,
      revision: build.revision, sourceState: build.sourceState, sourceTime: build.sourceTime,
      builtAt: build.builtAt, platform: build.platform, goVersion: build.goVersion,
      executableSHA256: build.executableSHA256,
    } : null,
    deployment: about?.mode,
    operatorImageDigest: about?.imageDigest,
    artifactVerification: 'not-checked-by-app',
    archiveChecksums: downloads && downloads + '/SHA256SUMS',
    standards: active ? {
      bundle: active.release.release, specification: active.release.specification, releaseCommit: active.release.releaseCommit,
      lockSHA256: active.lockSHA256, adapterSHA256: active.adapterSHA256, checkerState: active.state,
    } : null,
    validationEvidence: evidence && { url: evidence, matchesActiveBundle: matches },
    performanceEvidence: performance,
    modelRevision,
  }, null, 2)

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(report)
      setMessage('Diagnostic report copied')
    } catch {
      setManualCopy(true)
      setMessage('Select and copy the diagnostic report')
    }
  }

  return <Modal title="About SkyView" className="about-modal" onClose={onClose}
    headerContent={<div className="about-identity">
      <BrandMark className="about-mark" size={56} />
      <h3>SkyView</h3>
      <p>{brandDescription}</p>
      <div className="about-version">
        <strong>{build?.version ?? 'Version unavailable'}</strong>
        {badge && <span className={`badge badge-${badge.tone}`}>{badge.label}</span>}
      </div>
      <p>{build?.copyright ?? brandCopyright}</p>
      <nav className="about-project-links" aria-label="Project links">
        <a href={appPath('/LICENSE')} target="_blank" rel="noreferrer">MIT license</a>
        <a href={repository} target="_blank" rel="noreferrer">Repository</a>
        <a href={tag ? `${repository}/releases/tag/${tag}` : repository + '/releases'} target="_blank" rel="noreferrer">Release notes</a>
        <a href={repository + '/blob/main/deployment/docker/README.md#verify-the-image'} target="_blank" rel="noreferrer">Verify release artifacts</a>
      </nav>
    </div>}
    footer={<>
      <span className="build-copy-feedback" role="status">{message}</span>
      <button className="btn btn-sm" type="button" onClick={() => void copy()}><Copy size={14} />Copy diagnostic report</button>
    </>}>
    <div className="about-dialog">
      <dl>
        <dt>Deployment</dt><dd>{about ? deploymentLabel(about.mode) : unknown}</dd>
        <dt>Revision</dt><dd className="mono">{build?.revision ?? unknown}</dd>
        <dt>Source state</dt><dd>{build?.sourceState ?? unknown}</dd>
        <dt>Built at</dt><dd>{build?.builtAt ?? unknown}</dd>
        <dt>Platform</dt><dd>{build ? `${build.platform} · ${build.goVersion}` : unknown}</dd>
        <dt>Executable SHA-256</dt><dd className="mono">{build?.executableSHA256 ?? unknown}</dd>
        <dt>Archive checksums</dt><dd>{downloads ? <a href={downloads + '/SHA256SUMS'}>Release SHA256SUMS</a> : unknown}</dd>
        <dt>OCI image digest</dt><dd className="mono">{about?.imageDigest ? <>{about.imageDigest} <small>(deployment supplied)</small></> : 'Not supplied'}</dd>
        <dt>Artifact verification</dt><dd>{tag ? 'Release stamp present. Signatures and attestations not checked by this app.' : 'No release stamp or local verification.'}</dd>
      </dl>
      <section>
        <h3>SysML and KerML</h3>
        {active ? <>
          <StandardsBundleDetails bundle={active.bundle} />
          <p>Native checker {active.state === 'verified' ? 'verified locally' : 'unavailable'}.</p>
        </> : <p>{active === null ? 'Active runtime unavailable.' : 'Loading runtime information…'}</p>}
        <p>{evidence ? <a href={evidence} className={matches ? 'badge badge-success' : undefined}>
          {matches ? 'Tested scope passed' : 'Validation report for the release bundle'}
        </a>
            : 'Release-bound validation evidence unavailable.'}
          {performance && <> {' · '}<a href={performance}>Performance baseline</a></>}
        </p>
        {evidence && <p>Tested cases only. OMG certification has not been established.</p>}
      </section>
      <section className="about-credits" aria-labelledby="about-contributors-heading">
        <h3 id="about-contributors-heading">Contributors</h3>
        <WorkbenchDocument path="/CREDITS.md" name="Contributor credits" />
      </section>
      {manualCopy && <textarea className="textarea mono" aria-label="Diagnostic report" rows={6}
        value={report} readOnly autoFocus onFocus={event => event.target.select()} />}
    </div>
  </Modal>
}

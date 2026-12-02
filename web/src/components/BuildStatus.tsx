import { Info } from 'lucide-react'
import type { BuildInfo } from '../about'
import { brandCopyright } from './BrandMark'

export function releaseBadge(build: BuildInfo) {
  if (!build.official) return { label: 'Unofficial', tone: 'danger' }
  if (build.channel !== 'stable') return { label: 'Preview', tone: 'info' }
  return { label: 'Official', tone: 'success' }
}

export default function BuildStatus({ build, unavailable, onOpenAbout }: {
  build?: BuildInfo
  unavailable: boolean
  onOpenAbout: () => void
}) {
  const badge = build && releaseBadge(build)
  const version = build?.version ?? (unavailable ? 'Build unavailable' : 'Build…')
  return <>
    <button type="button" className="build-status-summary" title="About SkyView" aria-haspopup="dialog"
      aria-label={`About SkyView · ${version}${badge ? ' · ' + badge.label : ''}`} onClick={onOpenAbout}>
      <span>{version}</span>
      {badge && <span className={`badge badge-${badge.tone}`} aria-hidden="true">{badge.label}</span>}
      <Info size={12} aria-hidden="true" />
    </button>
    {build ? <a className="build-copyright" href={build.repository} target="_blank" rel="noreferrer" title="SkyView on GitHub">{build.copyright ?? brandCopyright}</a>
      : <span className="build-copyright">{brandCopyright}</span>}
  </>
}

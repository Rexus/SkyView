import {
  Bell,
  BookOpen,
  CircleDot,
  Moon,
  Sun,
  CircleHelp,
  Compass,
  Info,
  Keyboard,
  Route,
  SlidersHorizontal,
  UserRound,
} from 'lucide-react'
import type { ReactNode } from 'react'
import type { BuildInfo } from '../about'
import type { Diagnostic } from '../types'
import { plural } from '../utils'
import BrandMark from './BrandMark'
import { appPath } from '../appPath'
import ActionMenu from './ActionMenu'
import DiagnosticDetails, { diagnosticKinds } from './DiagnosticDetails'
import UnsavedDot from './UnsavedDot'

interface Props {
  workspaceHost: (host: HTMLDivElement | null) => void
  saving: boolean
  sourceDirty: boolean
  theme: 'dark' | 'light'
  account?: string
  build?: BuildInfo
  search: ReactNode
  diagnostics: Diagnostic[]
  onToggleTheme: () => void
  onOpenHelp: () => void
  onOpenGuide: () => void
  onOpenTour?: () => void
  onOpenEngineeringOverview?: () => void
  onOpenAssistance: () => void
  tourAutoShow?: {
    enabled?: boolean
    saving: boolean
    error: string
    setEnabled: (enabled: boolean) => void
  }
  onOpenAbout: () => void
  onShowDiagnostic: (diagnostic: Diagnostic) => void
}

export default function Header(props: Props) {
  const {
    workspaceHost,
    saving,
    sourceDirty,
    theme,
    account,
    build,
    search,
    diagnostics,
    onToggleTheme,
    onOpenHelp,
    onOpenGuide,
    onOpenTour,
    onOpenEngineeringOverview,
    onOpenAssistance,
    tourAutoShow,
    onOpenAbout,
    onShowDiagnostic,
  } = props
  const groups = diagnosticKinds.flatMap(kind => {
    const issues = diagnostics.filter(item => item.severity === kind.severity)
    return issues.length ? [{ ...kind, issues }] : []
  })
  const summary = groups.map(group => plural(group.issues.length, group.name)).join(' · ')
  const saveLabel = saving ? 'Saving…' : sourceDirty ? 'Unsaved changes' : 'Saved'
  const releaseTag = build?.official ? build.tag : undefined
  const releasesLink = build?.repository ? `${build.repository}/releases` : undefined
  const releaseLink = releaseTag && releasesLink ? `${releasesLink}/tag/${encodeURIComponent(releaseTag)}` : releasesLink

  return (
    <header className="topbar">
      <a className="brand" href={appPath('/')} title="Home" aria-label="SkyView home">
        <BrandMark />
        <div className="brand-text">
          <span className="brand-name">SkyView</span>
          <span className="brand-sub">SysML v2 design tool</span>
        </div>
      </a>

      <div className="topbar-divider" />

      <div ref={workspaceHost} />
      <div className="topbar-spacer" />

      <div className="topbar-meta">
        {(saving || sourceDirty) && <span className="save-state" role="status">
          {saving ? <span className="save-dot saving" /> : <UnsavedDot />}
          {saveLabel}
        </span>}

        {search}

        <ActionMenu className="header-menu header-issues" label={summary ? `Issues, ${summary}` : 'Issues'} iconOnly
          trigger={<><CircleDot size={16} aria-hidden="true" />{groups.length > 0 && <span className="issue-count"
            data-severity={groups[0].severity} aria-hidden="true">{diagnostics.length}</span>}</>}>
          <div className="header-menu-heading">
            <strong>Issues</strong>
            {summary && <span>{summary}</span>}
          </div>
          {groups.length ? <>
            <p className="header-issues-source">SkyView model check · Saved file</p>
            <ul className="header-menu-list">
              {groups.flatMap(({ severity, issues }) => issues.map((issue, index) => (
                <li key={`${severity}-${index}`}>
                  <DiagnosticDetails diagnostic={issue} onOpen={onShowDiagnostic} />
                </li>
              )))}
            </ul>
          </> : <p className="header-menu-empty">No model issues.</p>}
        </ActionMenu>

        <ActionMenu className="header-menu header-notices" label="Notices" iconOnly
          trigger={<Bell size={16} aria-hidden="true" />}>
          <div className="header-menu-heading"><strong>Notices</strong></div>
          {build && releaseLink ? <ul className="header-menu-list">
            <li><a href={releaseLink} target="_blank" rel="noreferrer">
              <BookOpen size={14} aria-hidden="true" />
              <span>
                <span className="header-menu-detail">SkyView {build.version}</span>
                <span className="header-menu-message">{releaseTag ? 'Release notes' : 'Browse release history'}</span>
              </span>
            </a></li>
          </ul> : <p className="header-menu-empty">Release information unavailable.</p>}
        </ActionMenu>

        <button className="icon-button tooltip" data-tip="Toggle theme" aria-label="Toggle theme" onClick={onToggleTheme}>
          {theme === 'dark' ? <Sun size={16} /> : <Moon size={16} />}
        </button>
        <ActionMenu className="header-menu header-help" label="Help" iconOnly restoreFocus
          trigger={<CircleHelp size={16} aria-hidden="true" />}>
          <ul className="header-menu-list">
            {onOpenEngineeringOverview && <li><button type="button" aria-haspopup="dialog" onClick={onOpenEngineeringOverview}>
              <Compass size={14} />Engineering overview
            </button></li>}
            <li><button type="button" aria-haspopup="dialog" onClick={onOpenAssistance}>
              <SlidersHorizontal size={14} />Assistance settings
            </button></li>
            <li><button type="button" aria-haspopup="dialog" onClick={() => onOpenGuide()}><BookOpen size={14} />User guide</button></li>
            <li>
              <div className="help-tour-menu-row">
                <button type="button" disabled={!onOpenTour} onClick={onOpenTour}><Route size={14} />Guided tour</button>
                {tourAutoShow && <label className="help-tour-switch" title="Show guided tour in new windows">
                  <input type="checkbox" role="switch" aria-label="Show guided tour in new windows"
                    checked={tourAutoShow.enabled ?? false} disabled={tourAutoShow.saving || tourAutoShow.enabled === undefined}
                    onChange={event => tourAutoShow.setEnabled(event.currentTarget.checked)} />
                </label>}
              </div>
              {tourAutoShow?.error && <p className="header-menu-empty" role="status">{tourAutoShow.error}</p>}
            </li>
            <li><button type="button" aria-haspopup="dialog" onClick={onOpenHelp}><Keyboard size={14} />Keyboard shortcuts</button></li>
            <li><button type="button" aria-haspopup="dialog" onClick={onOpenAbout}><Info size={14} />About SkyView</button></li>
          </ul>
        </ActionMenu>
        {account && <span className="header-account" title={'Current user: ' + account}>
          <UserRound size={15} aria-hidden="true" /> <span>{account}</span>
        </span>}
      </div>
    </header>
  )
}

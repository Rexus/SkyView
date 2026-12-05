import type { ReactNode } from 'react'
import { Wand2 } from 'lucide-react'
import type { LayoutChoice } from '../flowLayout'
import ActionMenu from './ActionMenu'
import { ArrangementMenu } from './ArrangementSelect'
import ToolbarButton from './ToolbarButton'
import { ContextHelp } from './HelpCenter'

export default function DiagramToolbar({ navigation, scopeControls, historyControls, resetControl, saveControl,
  onAutoLayout, autoLayoutDisabled, arrangement, propertiesControl, contentControl, children }: {
  navigation?: ReactNode
  scopeControls?: ReactNode
  historyControls?: ReactNode
  resetControl?: ReactNode
  saveControl?: ReactNode
  onAutoLayout?: () => void
  autoLayoutDisabled?: boolean
  arrangement?: { choice: LayoutChoice; onChange: (choice: LayoutChoice) => void; disabled?: boolean }
  propertiesControl?: ReactNode
  contentControl?: ReactNode
  children?: ReactNode
}) {
  const commands = historyControls || resetControl || saveControl || onAutoLayout || propertiesControl || contentControl || children
  return <div className={'view-toolbar diagram-toolbar' + (scopeControls ? ' model-diagram-toolbar' : '')}>
    {navigation}
    {scopeControls}
    {commands && <div className="diagram-commands">
      {historyControls}
      {resetControl}
      {saveControl}
      {onAutoLayout && <div className="diagram-auto-layout">
        <ToolbarButton icon={Wand2} label="Auto layout" disabled={autoLayoutDisabled} onClick={onAutoLayout} />
        {arrangement && <ArrangementMenu {...arrangement} disabled={autoLayoutDisabled || arrangement.disabled} />}
        <ContextHelp label="Auto layout" topic="arrange-and-save-views" />
      </div>}
      {propertiesControl}
      {contentControl}
      {children && <ActionMenu label="Diagram actions" iconOnly>{children}</ActionMenu>}
    </div>}
  </div>
}

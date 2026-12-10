import type { ReactNode } from 'react'
import { Box, Wand2 } from 'lucide-react'
import type { LayoutChoice } from '../flowLayout'
import type { MenuItem } from '../diagramAuthoring'
import { partDragType } from '../elementDrag'
import ActionMenu from './ActionMenu'
import { ArrangementMenu } from './ArrangementSelect'
import ToolbarButton from './ToolbarButton'
import { ContextHelp } from './HelpCenter'

export default function DiagramToolbar({ navigation, scopeControls, historyControls, resetControl, saveControl,
  onAutoLayout, autoLayoutDisabled, arrangement, propertiesControl, modelCommands, canDragPart, contentControl, children }: {
  navigation?: ReactNode
  scopeControls?: ReactNode
  historyControls?: ReactNode
  resetControl?: ReactNode
  saveControl?: ReactNode
  onAutoLayout?: () => void
  autoLayoutDisabled?: boolean
  arrangement?: { choice: LayoutChoice; onChange: (choice: LayoutChoice) => void; disabled?: boolean }
  propertiesControl?: ReactNode
  modelCommands?: MenuItem[]
  canDragPart?: boolean
  contentControl?: ReactNode
  children?: ReactNode
}) {
  const commands = historyControls || resetControl || saveControl || onAutoLayout || propertiesControl || modelCommands || contentControl || children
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
      {modelCommands && <ActionMenu label="Add model element" iconOnly trigger={<Box size={16} />}
        description={canDragPart ? 'Open the menu or drag a new part into the current scope' : undefined}
        onDragStart={canDragPart ? event => {
          event.dataTransfer.setData(partDragType, 'part')
          event.dataTransfer.effectAllowed = 'copy'
        } : undefined}
        floating restoreFocus disabled={!modelCommands.length}>
        {modelCommands.map(item => <button key={item.label} type="button" title={item.description}
          aria-description={item.description} disabled={item.disabled} onClick={item.run}>{item.label}</button>)}
      </ActionMenu>}
      {contentControl}
      {children && <ActionMenu label="Diagram actions" iconOnly>{children}</ActionMenu>}
    </div>}
  </div>
}

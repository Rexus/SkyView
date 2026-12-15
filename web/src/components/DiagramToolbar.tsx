import type { ReactNode } from 'react'
import { Box, ChevronDown, Wand2 } from 'lucide-react'
import type { LayoutChoice } from '../flowLayout'
import type { MenuItem } from '../diagramAuthoring'
import { partDragType } from '../elementDrag'
import ActionMenu from './ActionMenu'
import { ArrangementMenu } from './ArrangementSelect'
import ToolbarButton from './ToolbarButton'
import { ContextHelp } from './HelpCenter'
import ModelMenuItems from './ModelMenuItems'

const autoLayoutHint = 'Arrange movable boxes using the selected layout'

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
  const commands = historyControls || resetControl || saveControl || onAutoLayout || propertiesControl || modelCommands || contentControl
  return <div className={'view-toolbar diagram-toolbar' + (scopeControls ? ' model-diagram-toolbar' : '')}>
    {navigation}
    {scopeControls}
    {commands && <div className="diagram-commands">
      {historyControls}
      {resetControl}
      {saveControl}
      {onAutoLayout && <div className="diagram-auto-layout">
        <ToolbarButton icon={Wand2} label="Auto layout" tip={autoLayoutHint} aria-description={autoLayoutHint}
          disabled={autoLayoutDisabled} onClick={onAutoLayout} />
        {arrangement && <ArrangementMenu {...arrangement} disabled={autoLayoutDisabled || arrangement.disabled} />}
      </div>}
      {propertiesControl}
      {modelCommands && <ActionMenu label="Add model element" iconOnly className="diagram-model-menu" practiceTarget="part-menu"
        trigger={<><Box size={16} /><ChevronDown size={10} aria-hidden="true" /></>}
        description={canDragPart ? 'Open the menu or drag a new part into the current scope' : undefined}
        onDragStart={canDragPart ? event => {
          event.dataTransfer.setData(partDragType, 'part')
          event.dataTransfer.effectAllowed = 'copy'
        } : undefined}
        floating restoreFocus disabled={!modelCommands.length}>
        <ModelMenuItems items={modelCommands} />
      </ActionMenu>}
      {contentControl}
    </div>}
    <div className="toolbar-end-actions">
      <ContextHelp label="Diagram" topic="use-the-diagram-toolbar" />
      {children && <ActionMenu label="Diagram actions" iconOnly practiceTarget="diagram-actions">{children}</ActionMenu>}
    </div>
  </div>
}

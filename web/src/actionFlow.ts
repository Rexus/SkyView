import type { SysmlModel } from './types'

export const ACTION_FLOW_VIEW = '@action-flow'
export const ACTION_FLOW_PROJECTION = 'action-flow'

export function actionFlowScopes(model: SysmlModel) {
 const owners = new Set(model.elements.flatMap(element =>
  ['action', 'first', 'succession'].includes(element.kind) && !element.isDef ? [element.parentId] : []))
 return model.elements.filter(element => element.kind === 'action' && owners.has(element.id))
}

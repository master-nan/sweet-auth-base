import type { DocumentAction, DocumentFlow, TableField } from '@/api/services/sys-table'
import type { MenuButton } from '@/api/services/sys-menu'
import type { DocumentTask } from '@/api/services/generalization'
import { SysTableFieldCategory, SysTableFieldInputType, SysTableFieldType } from '@/types/enum'
import { hasButtonActionCapability } from '@/utils/menu-button'
import { fieldAccess } from '@/utils/field-layout'

export function canTrackState(field: TableField) {
  return (
    field.field_type === SysTableFieldType.VARCHAR &&
    field.input_type === SysTableFieldInputType.INPUT &&
    !field.is_primary_key &&
    !field.system_managed &&
    !field.relation &&
    (!field.field_category || field.field_category === String(SysTableFieldCategory.NORMAL)) &&
    fieldAccess(field, 'insert') === 'editable' &&
    fieldAccess(field, 'update') === 'editable' &&
    fieldAccess(field, 'detail') !== 'hidden'
  )
}

export function actionsAt(flow: DocumentFlow | undefined, state: unknown): DocumentAction[] {
  if (!flow?.enabled || typeof state !== 'string' || !state) return []
  return flow.actions.filter((a) => a.from === state && a.name && a.to && a.to !== state)
}

export function availableActions(
  flow: DocumentFlow | undefined,
  state: unknown,
  buttons: MenuButton[],
  task?: DocumentTask,
) {
  if (
    !hasButtonActionCapability(buttons, 'detail') ||
    !hasButtonActionCapability(buttons, 'update')
  )
    return []
  return actionsAt(flow, state).filter(
    (a) =>
      (!a.handlers?.length ||
        (task && task.status === state &&
          task.actions.some((step) => step.name === a.name && step.to === a.to))) &&
      (!a.button_code ||
        buttons.some((b) => b.code === a.button_code && b.state !== false && !b.is_disabled)),
  )
}

export function flowProblem(flow: DocumentFlow): string {
  if (!flow.enabled) return ''
  if (!flow.field_id) return 'select'
  if (!flow.actions.length) return 'empty'
  const names = new Set<string>()
  for (const a of flow.actions) {
    if (
      !a.name.trim() ||
      names.has(a.name.trim()) ||
      !a.from.trim() ||
      !a.to.trim() ||
      a.from.trim() === a.to.trim()
    )
      return 'invalid'
    names.add(a.name.trim())
  }
  return flow.initial && flow.actions.some((a) => a.from === flow.initial) ? '' : 'noStart'
}

import type {
  DocumentAction,
  DocumentFlow,
  DocumentProtection,
  RuntimeTableMetadata,
  TableField,
} from '@/api/services/sys-table'
import type { MenuButton } from '@/api/services/sys-menu'
import type { DocumentTask } from '@/api/services/generalization'
import {
  SysMenuButtonEventAction,
  SysTableFieldCategory,
  SysTableFieldInputType,
  SysTableFieldType,
} from '@/types/enum'
import { hasButtonActionCapability } from '@/utils/menu-button'
import { fieldAccess } from '@/utils/field-layout'

export type DetailLines = ReadonlyMap<number, { tab: string; count: number }>

export function missingRelation(action: DocumentAction, lines?: DetailLines) {
  const id = action.require_id
  return id && lines?.get(id)?.count === 0 ? id : undefined
}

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
        (task &&
          task.status === state &&
          task.actions.some((step) => step.name === a.name && step.to === a.to))) &&
      (!a.button_code ||
        buttons.some((b) => b.code === a.button_code && b.state !== false && !b.is_disabled)),
  )
}

export function flowStates(flow: DocumentFlow) {
  return Array.from(
    new Set([flow.initial, ...flow.actions.flatMap((a) => [a.from, a.to])].filter(Boolean)),
  )
}

export function protectionAt(flow: DocumentFlow | undefined, state: unknown) {
  return flow?.enabled ? flow.protections?.find((p) => p.state === state) : undefined
}

export function protectionLabel(flow: DocumentFlow | undefined, state: unknown) {
  const guard = protectionAt(flow, state)
  if (guard?.deny_edit) return guard.deny_delete ? 'flow.both' : 'flow.denyEdit'
  return guard?.deny_delete ? 'flow.denyDelete' : ''
}

export function actionBlocked(
  table: Pick<RuntimeTableMetadata, 'form_layout' | 'table_fields'> | null,
  row: Record<string, unknown> | undefined,
  action?: string,
) {
  const flow = table?.form_layout?.flow
  if (!flow?.enabled || !flow.protections?.length || !row) return false
  const field = table?.table_fields.find((f) => f.id === flow.field_id)
  const rule = field && protectionAt(flow, row[field.field_code])
  if (action === SysMenuButtonEventAction.UPDATE) return !!rule?.deny_edit
  if (
    action === SysMenuButtonEventAction.DELETE ||
    action === SysMenuButtonEventAction.BATCH_DELETE
  )
    return !!rule?.deny_delete
  return false
}

export function setProtection(
  flow: DocumentFlow,
  state: string,
  key: 'deny_edit' | 'deny_delete',
  enabled: boolean,
): DocumentProtection[] {
  const entries = new Map(flow.protections?.map((p) => [p.state, p]))
  const next = {
    state,
    deny_edit: false,
    deny_delete: false,
    ...entries.get(state),
    [key]: enabled,
  }
  if (next.deny_edit || next.deny_delete) entries.set(state, next)
  else entries.delete(state)
  return [...entries.values()]
}

export function flowProblem(flow: DocumentFlow): string {
  if (!flow.enabled) return ''
  if (!flow.field_id) return 'select'
  if (!flow.actions.length) return 'empty'
  const names = new Set<string>()
  for (const a of flow.actions) {
    if (a.reminder && !a.handlers?.length) return 'missingHandlers'
    if (a.reminder?.missing && !a.require_id) return 'missingRequirement'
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
  const states = new Set(flowStates(flow))
  if (flow.protections?.some((p) => !states.delete(p.state) || (!p.deny_edit && !p.deny_delete)))
    return 'invalidProtection'
  return flow.initial && flow.actions.some((a) => a.from === flow.initial) ? '' : 'noStart'
}

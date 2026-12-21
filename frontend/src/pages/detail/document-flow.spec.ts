import { describe, expect, it } from 'vitest'
import type { DocumentTask } from '@/api/services/generalization'
import type { MenuButton } from '@/api/services/sys-menu'
import type { DocumentFlow, TableField } from '@/api/services/sys-table'
import { SysTableFieldInputType, SysTableFieldType } from '@/types/enum'
import { actionBlocked, actionsAt, availableActions, canTrackState, flowProblem, flowStates, missingRelation, protectionLabel, setProtection } from './document-flow'

const dispatch = { name: '确认发车', from: '已创建', to: '已发车', require_id: 8 }
const settle = { name: '提交结算', from: '已发车', to: '待结算', button_code: 'settle' }
const flow: DocumentFlow = {
  enabled: true,
  field_id: 23,
  initial: '已创建',
  actions: [dispatch, settle],
}
const detail = { is_button: true, event_action: 'detail' } as MenuButton
const edit = { is_button: true, event_action: 'update' } as MenuButton
const grant = { code: 'settle' } as MenuButton

describe('单据流转', () => {
  it('只拦截确认无可见明细的对应动作', () => {
    const lines = new Map([[8, { tab: '货物明细', count: 0 }]])
    expect(missingRelation(dispatch, undefined)).toBeUndefined()
    expect(missingRelation(dispatch, new Map())).toBeUndefined()
    expect(missingRelation(dispatch, lines)).toBe(8)
    expect(missingRelation(settle, lines)).toBeUndefined()
    lines.set(8, { tab: '货物明细', count: 2 })
    expect(missingRelation(dispatch, lines)).toBeUndefined()
  })

  it('开启提醒须有办理人，缺明细提醒须指定必需明细', () => {
    const reminder = { field_id: 0, deadline: true, days: 3, advance: 1, missing: true }
    const handlers = [{ kind: 'role' as const, id: 3, label: '调度' }]
    expect(flowProblem({ ...flow, actions: [{ ...dispatch, reminder }] })).toBe('missingHandlers')
    expect(flowProblem({ ...flow, actions: [{ ...dispatch, reminder, handlers, require_id: 0 }] })).toBe('missingRequirement')
    expect(flowProblem({ ...flow, actions: [{ ...dispatch, reminder, handlers }] })).toBe('')
  })
  it('按状态分别限制普通操作，保留授权动作、查看和复制', () => {
    const guarded = { ...flow, protections: setProtection(flow, '已发车', 'deny_edit', true) }
    const table = {
      table_fields: [{ id: 23, field_code: 'status' }] as TableField[],
      form_layout: { columns: 2 as const, tabs: [], sections: [], flow: guarded },
    }
    const row = { status: '已发车' }
    expect(flowStates(guarded)).toEqual(['已创建', '已发车', '待结算'])
    expect(protectionLabel(guarded, row.status)).toBe('flow.denyEdit')
    expect(actionBlocked(table, row, 'update')).toBe(true)
    expect(actionBlocked(table, row, 'delete')).toBe(false)
    expect(actionBlocked(table, {status:'已创建'}, 'update')).toBe(false)
    guarded.protections = setProtection(guarded, '已发车', 'deny_delete', true)
    expect(protectionLabel(guarded, row.status)).toBe('flow.both')
    expect(availableActions(guarded, row.status, [edit, detail, grant])).toEqual([settle])
    for (const action of ['delete', 'batch_delete']) expect(actionBlocked(table, row, action)).toBe(true)
    for (const action of ['detail', 'copy', 'create']) expect(actionBlocked(table, row, action)).toBe(false)
    guarded.enabled = false
    expect(actionBlocked(table, row, 'delete')).toBe(false)
    expect(protectionLabel(guarded, row.status)).toBe('')
  })

  it('状态重命名时标记悬空限制，取消最后一项时清空保护', () => {
    const draft = { ...flow, protections: setProtection(flow, '待结算', 'deny_delete', true) }
    expect(flowProblem(draft)).toBe('')
    expect(flowProblem({ ...draft, actions: [dispatch] })).toBe('invalidProtection')
    expect(flowProblem({ ...draft, protections: [...draft.protections, ...draft.protections] })).toBe('invalidProtection')
    expect(setProtection(draft, '待结算', 'deny_delete', false)).toEqual([])
    expect(draft.protections).toHaveLength(1)
  })
  it('分派动作须命中服务端返回的当前状态、动作名和目标，不能代替菜单授权', () => {
    const assigned: DocumentFlow = {
      ...flow,
      actions: [{ ...dispatch, handlers: [{ kind: 'role', id: 2, label: '调度' }] }],
    }
    const task: DocumentTask = {
      table_code: 'waybill', table_name: '运单', id: 42, title: 'T42', status: '已创建',
      actions: [{ name: '确认发车', to: '已发车', via: 'role' }],
    }
    const options = (item?: DocumentTask) => availableActions(assigned, '已创建', [edit, detail], item)
    expect(options()).toEqual([])
    expect(options({ ...task, status: '已发车' })).toEqual([])
    expect(options({ ...task, actions: [{ name: '确认发车', to: '待结算', via: 'role' }] })).toEqual([])
    expect(availableActions(assigned, '已创建', [detail], task)).toEqual([])
    expect(options(task)).toEqual(assigned.actions)
  })
  it('按当前状态筛选，关闭、未知状态和终态不提供操作', () => {
    expect(actionsAt(flow, '已创建')).toEqual([dispatch])
    expect(actionsAt(flow, '已发车')).toEqual([settle])
    expect(actionsAt(flow, '待结算')).toEqual([])
    expect(actionsAt(flow, null)).toEqual([])
    expect(actionsAt({ ...flow, enabled: false }, '已创建')).toEqual([])
  })

  it('要求可用的详情和编辑按钮，额外授权按编码匹配', () => {
    const actions = (...buttons: MenuButton[]) => availableActions(flow, '已发车', buttons)
    expect(availableActions(flow, '已创建', [detail, edit])).toEqual([dispatch])
    expect(actions(detail, grant)).toEqual([])
    expect(actions(edit, grant)).toEqual([])
    expect(actions(detail, { ...edit, is_hidden: true }, grant)).toEqual([])
    expect(actions(detail, { ...edit, is_button: false }, grant)).toEqual([])
    expect(actions(detail, edit)).toEqual([])
    expect(actions(detail, edit, { ...grant, is_disabled: true })).toEqual([])
    expect(actions(detail, edit, { ...grant, state: false })).toEqual([])
    expect(actions(detail, edit, grant)).toEqual([settle])
  })

  it('排除隐藏、只读、非文本和系统字段', () => {
    const field = {
      field_type: SysTableFieldType.VARCHAR,
      input_type: SysTableFieldInputType.INPUT,
      is_insert_show: true,
      is_update_show: true,
      detail_visible: true,
    } as TableField
    expect(canTrackState(field)).toBe(true)
    expect(canTrackState({ ...field, is_update_show: false })).toBe(false)
    expect(canTrackState({ ...field, is_insert_readonly: true })).toBe(false)
    expect(canTrackState({ ...field, detail_visible: false })).toBe(false)
    expect(canTrackState({ ...field, system_managed: true })).toBe(false)
    expect(canTrackState({ ...field, field_type: SysTableFieldType.JSON })).toBe(false)
  })

  it('拦截无起点、重名、原地流转等不可执行的配置', () => {
    expect(flowProblem(flow)).toBe('')
    expect(flowProblem({ ...flow, field_id: 0 })).toBe('select')
    expect(flowProblem({ ...flow, actions: [] })).toBe('empty')
    expect(flowProblem({ ...flow, initial: '待结算' })).toBe('noStart')
    expect(flowProblem({ ...flow, actions: [dispatch, dispatch] })).toBe('invalid')
    expect(flowProblem({ ...flow, actions: [{ ...dispatch, to: '已创建' }] })).toBe('invalid')
  })
})

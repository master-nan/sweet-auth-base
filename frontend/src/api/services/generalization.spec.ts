import { describe, expect, it, vi } from 'vitest'
import { assertControlledRuntimePath, followReminder, useGeneralizationApi } from './generalization'
import { reminderRevision, taskRevision } from './queue-refresh'

const post = vi.hoisted(() => vi.fn())
vi.mock('@/boot/axios', () => ({ instance: { request: vi.fn(), post } }))

describe('controlled runtime action path', () => {
  it('accepts only same-origin admin paths', () => {
    expect(assertControlledRuntimePath('/admin/generalization/export?format=csv')).toBe(
      '/admin/generalization/export?format=csv',
    )
    expect(() => assertControlledRuntimePath('https://example.com/admin/export')).toThrow()
    expect(() => assertControlledRuntimePath('//example.com/admin/export')).toThrow()
    expect(() => assertControlledRuntimePath('/admin/../secret')).toThrow()
  })
})

it('retries a lost response with the same token but separates edited or new drafts', async () => {
  const api = useGeneralizationApi()
  const draft = { table_code: 'test', data: { name: 'A' } }
  post.mockRejectedValueOnce(new Error('timeout')).mockResolvedValue({ data: { success: true } })
  await expect(api.createGeneralization(draft)).rejects.toThrow('timeout')
  await api.createGeneralization(draft)
  await api.createGeneralization(draft)
  post.mockRejectedValue(new Error('timeout'))
  for (const name of ['A', 'B', 'B']) {
    await expect(api.createGeneralization({ ...draft, data: { name } })).rejects.toThrow('timeout')
    if (name === 'B') api.resetAttempt()
  }
  const tokens = post.mock.calls.map((call) => call[1].request_id)
  expect(tokens[0]).toBeTruthy()
  expect(tokens[0]).toBe(tokens[1])
  expect(new Set(tokens).size).toBe(5)
})

it('submits only the reminder identity, server stamp and personal decision', async () => {
  const reminders = reminderRevision.value
  const tasks = taskRevision.value
  post.mockReset().mockResolvedValueOnce({ data: { success: true } })
  await followReminder(
    {
      table_code: 'waybill',
      table_name: '运单',
      id: 17,
      title: 'YD17',
      status: '已创建',
      actions: [{ name: '发车', to: '已发车', via: 'role' }],
      reminder: {
        kind: 'today',
        due_on: '2026-12-21',
        missing: '',
        follow: 'active',
        stamp: 'stamp',
      },
    },
    'later',
  )
  expect(post.mock.calls[0]?.[0]).toBe('/admin/runtime/document-tasks')
  expect(reminderRevision.value).toBe(reminders + 1)
  expect(taskRevision.value).toBe(tasks)
  expect(post.mock.calls[0]?.[1]).toEqual({
    table_code: 'waybill',
    record_id: 17,
    action: '发车',
    stamp: 'stamp',
    decision: 'later',
  })
})

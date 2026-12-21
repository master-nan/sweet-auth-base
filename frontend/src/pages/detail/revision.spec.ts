import { describe, it, expect } from 'vitest'
import type { TableField } from '@/api/services/sys-table'
import { draftLines } from './document-lines'
import { compareRevision, compareLines } from './revision'

const field = (props: Partial<TableField>) => props as TableField
const fields = [
  { field_code: 'qty', field_name: '数量', is_update_show: true, is_insert_show: true },
  { field_code: 'hidden', field_name: '列表字段', is_list_show: true },
  { field_code: 'status', field_name: '状态', is_update_show: true, is_update_readonly: true },
].map(field)

describe('record comparisons', () => {
  it('distinguishes simultaneous edits and never displays hidden fields', () => {
    const rows = compareRevision(
      fields,
      { qty: 1, status: 'open' },
      { qty: 2 },
      { qty: 3, status: 'done', hidden: 'secret' },
    )
    expect(rows).toEqual([
      { field: '数量', draft: '2', before: '1', latest: '3', overlap: true },
      { field: '状态', draft: 'open', before: 'open', latest: 'done', overlap: false },
    ])
  })

  it('joins details by id across reordering, removals and local additions', () => {
    const group = draftLines([
      { id: 7, qty: 1 },
      { id: 8, qty: 2 },
    ])
    group.lines.splice(0, 1)
    group.lines.push({ key: 'new', data: { qty: 5, hidden: 'secret' } })
    const rows = compareLines(
      '货物',
      fields,
      group,
      [
        { id: 8, qty: 2 },
        { id: 7, qty: 3 },
      ],
      'update',
    )
    expect(rows.map((r) => [r.before, r.draft, r.latest])).toEqual([
      ['1', '–', '3'],
      ['–', '5', '–'],
    ])
  })
})

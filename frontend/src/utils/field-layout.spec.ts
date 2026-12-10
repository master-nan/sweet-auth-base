import { describe, expect, it } from 'vitest'
import type { TableField } from '@/api/services/sys-table'
import { SysTableFieldInputType } from '@/types/enum'
import { fieldAccess, getFieldFormGridClass, isDetailFieldVisible } from './field-layout'

describe('form grid', () => {
  it('keeps full-row spans and respects explicit column overrides with three columns', () => {
    const field = { input_type: SysTableFieldInputType.INPUT } as TableField
    expect(getFieldFormGridClass(field)).toBe('col-12 col-sm-6')
    expect(getFieldFormGridClass({ ...field, form_span: 2 }, 3)).toBe('col-12')
    expect(getFieldFormGridClass({ ...field, form_span: 12 }, 3)).toBe('col-12')
    const file = { ...field, input_type: SysTableFieldInputType.FILE_PICKER }
    expect(getFieldFormGridClass(file, 3)).toBe('col-12')
    expect(getFieldFormGridClass({ ...file, form_span: 1 }, 3)).toBe('col-12 col-sm-4')
  })
})

describe('detail field visibility', () => {
  it('inherits form visibility when unset and respects explicit overrides', () => {
    expect(isDetailFieldVisible({ is_insert_show: true } as TableField)).toBe(true)
    expect(isDetailFieldVisible({ is_list_show: true, is_insert_show: false, is_update_show: false } as TableField)).toBe(false)
    expect(isDetailFieldVisible({ field_code: 'gmt_create', detail_visible: false } as TableField)).toBe(false)
    expect(isDetailFieldVisible({ field_code: 'gmt_create', detail_visible: true } as TableField)).toBe(true)
  })
  it('readonly only applies to visible fields in its own scene', () => {
    const flags = { is_insert_show: false, is_update_show: true, detail_visible: true, is_update_readonly: true }
    expect(fieldAccess(flags, 'insert', true)).toBe('hidden')
    expect(fieldAccess(flags, 'update')).toBe('readonly')
    expect(fieldAccess(flags, 'detail')).toBe('readonly')
    expect(fieldAccess({ ...flags, is_insert_show: true }, 'insert')).toBe('editable')
    expect(fieldAccess({ ...flags, detail_visible: false }, 'detail')).toBe('hidden')
  })
})

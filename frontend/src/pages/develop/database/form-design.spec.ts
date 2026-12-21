import { describe, expect, it } from 'vitest'
import type { RuntimeTableMetadata, TableField, TableRelation } from '@/api/services/sys-table'
import { SysTableFieldInputType, SysTableFieldType, SysTableRelationType } from '@/types/enum'
import { businessDate, canNumber, nextPeriod, numberParts, numberingField } from './document-number'
import { fieldAccess } from '@/utils/field-layout'
import { formSections } from '@/utils/form-layout'
import { documentFields, documentRelations } from '@/pages/detail/document-lines'
import { moveItem, placeField, reconcileLayout, type ChildSchemas } from './form-design'

function field(id: number, field_code: string, settings: Partial<TableField> = {}) {
  return {
    id,
    field_code,
    sequence: id,
    is_insert_show: true,
    is_update_show: true,
    detail_visible: true,
    ...settings,
  } as TableField
}

function fixture() {
  const listOnly = field(4, 'list_only', {
    is_insert_show: false,
    is_update_show: false,
    detail_visible: false,
    is_list_show: true,
  })
  const table_relations = ['货物明细', '收入明细', '费用明细'].map((document_tab, i) => ({
    id: i + 11,
    relation_type: SysTableRelationType.ONE_TO_MANY,
    document_tab,
    foreign_key: 'waybill_id',
  })) as TableRelation[]
  const table = {
    table_fields: [
      field(1, 'waybill_no', { is_update_readonly: true }),
      field(2, 'company_id'),
      field(3, 'customer_name', { is_insert_show: false }),
      listOnly,
    ],
    table_relations,
  } as RuntimeTableMetadata
  const children: ChildSchemas = Object.fromEntries(
    table_relations.map(({ id }) => [
      id,
      {
        table_fields: [
          field(5, 'waybill_id'),
          field(6, 'id', { is_primary_key: true }),
          field(7, 'pieces', { is_update_readonly: true }),
          field(8, 'goods_name', { is_update_show: false }),
          field(9, 'specification', { is_insert_show: false, detail_visible: false }),
          listOnly,
        ],
      } as RuntimeTableMetadata,
    ]),
  )
  return { table, children }
}

describe('单据编号', () => {
  const rule = {
    enabled: true,
    field_id: 1,
    prefix: 'YD',
    date_format: 'day',
    reset: 'day',
    digits: 4,
    allow_manual: true,
  } as const

  it('按业务时区展示跨月、跨年和纯流水的样例', () => {
    const day = businessDate(new Date('2026-12-31T16:00:00Z'))
    expect(day).toBe('2027-01-01')
    expect(numberParts(rule, day).join('')).toBe('YD202701010001')
    expect(nextPeriod('2026-12-31', 'year')).toBe(day)
    expect(nextPeriod('2028-01-31', 'month')).toBe('2028-02-01')
    expect(nextPeriod('2028-02-28', 'day')).toBe('2028-02-29')
    expect(numberParts({ ...rule, date_format: 'none', reset: 'none' }, day, 15).join('')).toBe(
      'YD0015',
    )
  })

  it('保留编号规则，不向隐藏和只读字段开放录入', () => {
    const { table, children } = fixture()
    const old = reconcileLayout(table, children, '基本信息')
    old.layout.numbering = rule
    expect(reconcileLayout(table, children, '基本信息', old).layout.numbering).toEqual(rule)
    const f = field(1, 'waybill_no', {
      field_type: SysTableFieldType.VARCHAR,
      input_type: SysTableFieldInputType.INPUT,
    })
    expect(canNumber(f)).toBe(true)
    expect(canNumber(f, 1)).toBe(false)
    expect(canNumber({ ...f, is_insert_show: false })).toBe(false)
    expect(canNumber({ ...f, is_insert_readonly: true })).toBe(false)
    expect(numberingField(f, rule, true)).toMatchObject({
      is_null: true,
      is_insert_readonly: false,
    })
    expect(numberingField(f, { ...rule, allow_manual: false }, true).is_insert_readonly).toBe(true)
    expect(numberingField(f, rule, false).is_update_readonly).toBe(true)
    expect(numberingField(f, { ...rule, enabled: false }, true)).toEqual({})
  })
})

describe('分区单据布局', () => {
  it('恢复旧草稿时保留已保存的列表设计，不把仅列表可见字段加入表单', () => {
    const { table, children } = fixture()
    const old = reconcileLayout(table, children, '基本信息')
    const view = {
      columns: [
        {
          code: 'list_only',
          label: '别名',
          align: 'left' as const,
          width: 120,
          hidden: false,
          bold: true,
          summary: 'count' as const,
        },
      ],
      pin_first: true,
      dense: true,
    }
    const { layout } = reconcileLayout(
      { ...table, form_layout: { ...old.layout, list_view: view } },
      children,
      '基本信息',
      old,
    )
    expect(layout.list_view).toEqual(view)
    expect(layout.sections.flatMap((s) => s.field_ids)).not.toContain(4)
    expect(layout.tabs).toEqual(old.layout.tabs)
  })

  it('保存顺序引用，场景和权限仍取自原字段、关系', () => {
    const { table, children } = fixture()
    const { layout } = reconcileLayout(table, children, '基本信息')
    layout.sections.push({ title: '客户信息', field_ids: [] })
    placeField(layout, 3, 1)
    placeField(layout, 2, 0, 1)
    expect(layout.sections.map((s) => s.field_ids)).toEqual([[2, 1], [3]])
    const insert = table.table_fields.filter((f) => fieldAccess(f, 'insert') !== 'hidden')
    expect(formSections(insert, layout, '').map((g) => g.title)).toEqual(['基本信息'])
    expect(fieldAccess(formSections(insert, layout, '')[0]!.fields[1]!, 'update')).toBe('readonly')
    moveItem(layout.tabs, 1, 0)
    const tabs = documentRelations(table.table_relations, layout)
    expect(tabs.map((t) => t.document_tab)).toEqual(['收入明细', '货物明细', '费用明细'])
    const goods = tabs[1]!
    const fields = children[goods.id]!.table_fields
    moveItem(layout.tabs[1]!.field_ids, 2, 0)
    expect(documentFields(fields, goods, ['insert'], layout).map((f) => f.id)).toEqual([7, 8])
    expect(documentFields(fields, goods, ['update'], layout).map((f) => f.id)).toEqual([9, 7])
    expect(documentFields(fields, goods, ['detail'], layout).map((f) => f.id)).toEqual([7, 8])
  })

  it('重开旧草稿时移除失效引用，保留新加字段和新关联', () => {
    const { table, children } = fixture()
    const next = reconcileLayout(table, children, '基本信息', {
      layout: {
        columns: 3,
        sections: [{ title: '运单', field_ids: [3, 3, 101, 4] }],
        tabs: [
          { relation_id: 99, field_ids: [] },
          { relation_id: 13, field_ids: [8, 8, 4, 5] },
        ],
      },
      widths: [
        { field_id: 101, form_span: 1 },
        { field_id: 2, detail_span: 4 },
      ],
    })
    expect(next.layout.sections[0]!.field_ids).toEqual([3, 1, 2])
    expect(next.layout.tabs.map((t) => t.relation_id)).toEqual([13, 11, 12])
    expect(next.layout.tabs[0]!.field_ids).toEqual([8, 7, 9])
    expect(next.widths).toEqual([{ field_id: 2, detail_span: 4 }])
    expect(
      reconcileLayout({ ...table, form_layout: next.layout }, children, '基本信息').layout,
    ).toEqual(next.layout)
  })
})

import { describe, expect, it } from 'vitest'
import type { TableField } from '@/api/services/sys-table'
import { SysTableFieldType } from '@/types/enum'
import { defaultColumns, listColumns, pageCsv, pageTotals, reconcileList } from './list-view'

function field(field_code: string, settings: Partial<TableField> = {}): TableField {
  return {
    field_code,
    field_name: field_code,
    is_list_show: true,
    field_type: SysTableFieldType.VARCHAR,
    ...settings,
  } as TableField
}
const fields = [
  field('name'),
  field('amount', { field_type: SysTableFieldType.DECIMAL }),
  field('secret', { is_list_show: false }),
  field('id', { system_managed: true }),
]

describe('List layout', () => {
  it('only uses currently eligible fields, keeping designed order, adding new fields and removing duplicates', () => {
    const view = reconcileList([
      field('removed'),
      field('amount'),
      field('amount'),
      field('name'),
      field('secret'),
    ])
    view.columns[1]!.label = 'Total'
    const updated = reconcileList([...fields, field('new')], view)
    expect(defaultColumns(updated, true)).toEqual(['amount', 'name', 'new', 'actions'])
    expect(updated.columns[0]!.label).toBe('Total')
    expect(view.columns[0]!.code).toBe('removed')
  })
  it('recovers a visible column and drops a sum after a type change', () => {
    const view = reconcileList(fields)
    view.columns[1]!.hidden = true
    view.columns[1]!.summary = 'sum'
    const updated = reconcileList([field('amount')], view)
    expect(defaultColumns(updated)).toEqual(['amount'])
    expect(updated.columns[0]!.summary).toBe('')
  })
  it('pins the first visible column, not a hidden one, and keeps the field formatter', () => {
    const view = reconcileList(fields)
    view.pin_first = true
    view.columns[0]!.hidden = true
    Object.assign(view.columns[1]!, { bold: true, width: 135, align: 'center', label: 'Balance' })
    const formatter = () => 'Formatted'
    const columns = listColumns(fields, view, defaultColumns(view), () => formatter)
    expect(columns[0]?.style).not.toContain('sticky')
    expect(columns[1]).toMatchObject({ align: 'center', label: 'Balance', format: formatter })
    expect(columns[1]?.style).toContain('font-weight:600')
    expect(columns[1]?.style).toContain('position:sticky')
    expect(columns[1]?.headerStyle).toContain('min-width:135px')
    expect(listColumns(fields, view, ['name', 'amount'])[0]?.style).toContain('sticky')
  })
  it('sums only visible columns with decimal precision and counts zero without counting blanks', () => {
    const view = reconcileList(fields)
    view.columns[0]!.summary = 'count'
    view.columns[1]!.summary = 'sum'
    const visible = defaultColumns(view)
    const columns = listColumns(fields, view, visible)
    const rows = [
      { name: 0, amount: '0.10' },
      { name: '', amount: 0.2 },
      { name: 'A', amount: null },
      { name: null, amount: '' },
    ]
    expect(pageTotals(view, columns, visible, rows).map((t) => t.result)).toEqual(['2', '0.3'])
    expect(pageTotals(view, columns, ['name'], rows)).toHaveLength(1)
    expect(pageTotals(view, columns, ['amount'], [{ amount: 'not a number' }])[0]?.result).toBe('—')
  })
  it('exports visible fields only, escaping quotes, newlines and formula-like text', () => {
    const view = reconcileList(fields)
    const columns = listColumns(fields, view, ['name'])
    columns.push({ name: 'actions', label: 'Action', field: 'actions' })
    expect(
      pageCsv(columns, ['name', 'actions'], [{ name: '=2+3', amount: 8 }, { name: 'a,"b"\nc' }]),
    ).toEqual('"name"\r\n"\'=2+3"\r\n"a,""b""\nc"')
  })
})

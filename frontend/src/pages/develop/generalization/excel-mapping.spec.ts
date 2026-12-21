import { describe, it, expect } from 'vitest'
import { mapSheet, matchWorkbook, issueCsv, columnName } from './excel-mapping'

const master = {
  name: '运单',
  relation_id: 0,
  fields: [
    { label: '单据标识', code: '$document', required: true },
    { label: '客户', code: 'customer', required: true },
  ],
}
const child = { ...master, name: '费用', relation_id: 12 }
const sheet = { name: '运单', headers: [' CUSTOMER ', '单据标识'], count: 1, sample: ['甲', 'A'] }

describe('Excel mappings', () => {
  it('maps by header or code, not by position', () => {
    expect(
      matchWorkbook({ targets: [master, child], sources: [{ ...sheet, name: '费用' }, sheet] }),
    ).toEqual([
      { sheet: '运单', relation_id: 0, columns: { $document: 2, customer: 1 } },
      { sheet: '费用', relation_id: 12, columns: { $document: 2, customer: 1 } },
    ])
  })
  it('never guesses an ambiguous column or treats a recognized detail sheet as master', () => {
    expect(mapSheet(master, { ...sheet, headers: ['客户', 'customer'] }).columns.customer).toBe(0)
    expect(
      matchWorkbook({ targets: [master, child], sources: [{ ...sheet, name: '费用' }] })[0]?.sheet,
    ).toBe('')
    expect(
      matchWorkbook({ targets: [master], sources: [{ ...sheet, name: '外部模板' }] })[0]?.sheet,
    ).toBe('外部模板')
  })
  it('identifies wide columns and escapes formulas in downloadable errors', () => {
    expect(columnName(27)).toBe('AA')
    expect(
      issueCsv(['页签'], [{ sheet: '=1+1', row: 2, field: '"数量"', message: '错误' }]),
    ).toContain(`"'=1+1","2","""数量""","错误"`)
  })
})

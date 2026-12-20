import { describe, expect, it } from 'vitest'
import type { TableField, DocumentRule, TableRelation } from '@/api/services/sys-table'
import { activeLocks, applyLineDefaults, runDocumentRules, type RuleGroup } from './document-rules'

const field = (id: number, field_code: string) =>
  ({
    id,
    field_code,
    is_insert_show: true,
    is_update_show: true,
    detail_visible: true,
  }) as TableField
function group(id: number, ...amounts: string[]): RuleGroup {
  return {
    relation: { id, amount_field: 'value' } as TableRelation,
    columns: [field(10, 'value')],
    scenes: ['insert', 'update'],
    lines: amounts.map((value, i) => ({ key: String(i), data: { value } })),
  }
}
describe('document rules', () => {
  it('recalculates live totals, respects scenes and never uses a hidden mixed-scene column', () => {
    const rules: DocumentRule[] = [
      {
        kind: 'calculate',
        name: 'profit',
        enabled: true,
        left_id: 1,
        right_id: 2,
        metric: 'amount',
        operation: 'subtract',
        scenes: ['update'],
        position: 'footer',
        precision: 2,
      },
      {
        kind: 'validate',
        name: 'limit',
        enabled: true,
        left_id: 2,
        right_id: 1,
        metric: 'amount',
        operation: 'block',
        message: 'over',
      },
    ]
    const groups = [group(1, '0.1', '0.2'), group(2, '0.3')]
    const calc = () => runDocumentRules(rules, groups, 'update')
    expect(calc()).toEqual({
      summaries: [{ name: 'profit', value: '0.00', position: 'footer' }],
      errors: [],
      warnings: [],
    })
    groups[1]!.lines[0]!.data.value = '0.31'
    expect(calc().errors).toEqual(['over'])
    expect(calc().summaries[0]?.value).toBe('-0.01')
    rules[1]!.operation = 'warn'
    expect(calc().warnings).toEqual(['over'])
    expect(runDocumentRules(rules, groups, 'detail')).toEqual({
      summaries: [],
      warnings: [],
      errors: [],
    })
    groups[1]!.columns[0]!.is_insert_show = false
    expect(calc()).toEqual({ summaries: [], warnings: [], errors: [] })
  })
  it('copies only the linked label to empty writable cells on the correct tab', () => {
    const source = field(1, 'company')
    source.linkage_config = JSON.stringify({ linkage: { enabled: true, mode: 'relation' } })
    const dest = field(3, 'payer')
    const rules: DocumentRule[] = [
      { kind: 'fill', name: 'fill', enabled: true, relation_id: 2, source_id: 1, field_id: 3 },
    ]
    const row = { payer: '' }
    const fill = (id: number) =>
      applyLineDefaults(rules, id, [dest], [source], { company: 42 }, row, 'update', {
        company: [{ value: '42', label: 'Buyer' }],
      })
    fill(5)
    expect(row.payer).toBe('')
    fill(2)
    expect(row.payer).toBe('Buyer')
    row.payer = 'manual'
    fill(2)
    expect(row.payer).toBe('manual')
    dest.is_insert_readonly = true
    row.payer = ''
    fill(2)
    expect(row.payer).toBe('')
  })
  it('locks on both original and draft status, without changing the metadata', () => {
    const locks: DocumentRule[] = [
      { kind: 'lock', name: 'lock', enabled: true, relation_id: 2, source_id: 1, match: 'closed' },
    ]
    const active = (current: string, original: string) =>
      activeLocks(locks, 2, [field(1, 'state')], { state: current }, { state: original }, 'update')
    expect(active('open', 'closed')).toEqual(locks)
    expect(active('closed', 'open')).toEqual(locks)
    expect(active('open', 'open')).toEqual([])
  })
})

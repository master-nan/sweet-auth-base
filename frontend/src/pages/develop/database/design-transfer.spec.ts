import { describe, expect, it } from 'vitest'
import type { DesignPackage, DesignReview } from '@/api/services/sys-table'
import { parsePackage, designDiff } from './design-transfer'

const label = (key: string) => key
const fixture = (): DesignPackage => ({
  format: 'sweet.design/1',
  table_code: 'waybill',
  fields: [{ code: 'name' }, { code: 'status' }],
  widths: { name: { form_span: 1, detail_span: 2 } },
  relations: [
    { table_code: 'cost', document_tab: '费用', fields: [{ code: 'payer' }] },
    { table_code: 'income', document_tab: '收入', fields: [{ code: 'payer' }] },
  ],
  layout: {
    columns: 2,
    sections: [{ title: '客户', field_ids: [2, 1] }],
    tabs: [
      { relation_id: 2, field_ids: [1] },
      { relation_id: 1, field_ids: [1] },
    ],
    rules: [
      { kind: 'fill', enabled: true, name: '带入', source_id: 1, relation_id: 2, field_id: 1 },
      {
        kind: 'lock',
        enabled: true,
        name: '结算锁定',
        source_id: 2,
        match: '已结算',
        relation_id: 1,
      },
      {
        kind: 'validate',
        enabled: true,
        name: '校验',
        left_id: 1,
        right_id: 2,
        operation: 'block',
        metric: 'amount',
        message: '费用不能大于收入',
      },
    ],
  },
})
describe('设计配置包', () => {
  it('预先拒绝损坏的文件、未知版本及错误目标', () => {
    expect(() => parsePackage('{', 'waybill', label)).toThrow('invalid')
    expect(() =>
      parsePackage(JSON.stringify({ ...fixture(), format: 'other' }), 'waybill', label),
    ).toThrow('invalid')
    expect(() => parsePackage(JSON.stringify(fixture()), 'another', label)).toThrow('wrongTable')
    expect(parsePackage(JSON.stringify(fixture()), 'waybill', label)).toEqual(fixture())
  })
  it('按目标表显示同名字段，区分整页锁定和费用校验方向', () => {
    const review: DesignReview = {
      revision: 'abc',
      applied: false,
      backup: { ...fixture(), layout: null },
      changes: ['form', 'tabs', 'rules'],
      labels: { 'waybill.name': '客户名称', 'cost.payer': '收款方', 'income.payer': '付款方' },
    }
    const [form, tabs, rules] = designDiff(review, fixture(), label)
    expect(form!.before).toEqual([])
    expect(form!.after[1]).toBe('客户 · status, 客户名称')
    expect(tabs!.after).toEqual(['收入 · 付款方', '费用 · 收款方'])
    expect(rules!.after[0]).toContain('客户名称 fill 收入.付款方')
    expect(rules!.after[1]).toContain('status = 已结算 lock 费用')
    expect(rules!.after[2]).toContain('费用 · > · 收入')
  })
})

import { describe, expect, it } from 'vitest'
import type { DesignPackage, DesignReview } from '@/api/services/sys-table'
import { parsePackage, parseInstallation, designDiff } from './design-transfer'

const label = (key: string) => key
const field = (code: string) =>
  ({ code, list: true, insert: 'edit', update: 'edit', detail: true }) as const
const relation = (name: string, tab: string) => ({
  table_code: name,
  document_tab: tab,
  foreign_key: 'waybill_id',
  fields: [field('payer')],
  quantity_field: '',
  price_field: '',
  amount_field: '',
})
const fixture = (): DesignPackage => ({
  format: 'sweet.design/1',
  table_code: 'waybill',
  fields: [field('name'), field('status')],
  widths: { name: { form_span: 1, detail_span: 2 } },
  relations: [relation('cost', '费用'), relation('income', '收入')],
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
  it('仅初始化包允许补结构，已有表可单独导入其中的设计', () => {
    const design = { ...fixture(), format: 'sweet.design/2' }
    const file = JSON.stringify({
      format: 'sweet.install/1',
      design,
      tables: [{ table_code: 'waybill' }],
    })
    expect(parseInstallation(file, label).design).toEqual(design)
    expect(parsePackage(file, 'waybill', label)).toEqual(design)
    expect(() => parseInstallation(JSON.stringify(design), label)).toThrow('invalidInstall')
    expect(() => parseInstallation(file.replace('sweet.install/1', 'other'), label)).toThrow(
      'invalidInstall',
    )
    expect(() => parsePackage(file, 'another', label)).toThrow('wrongTable')
  })
  it('模块按表定位字段，仅展示有变化的权限场景、汇总和入口外观', () => {
    const backup = fixture()
    backup.format = 'sweet.design/2'
    for (const r of backup.relations!) {
      r.fields![0]!.display = { name: '付款方', sequence: 1, inherit_detail: true }
    }
    backup.menus = [
      {
        name: 'waybill',
        title: '运单',
        icon: 'list',
        sequence: 1,
        buttons: [
          {
            code: 'create',
            name: '新增',
            color: 'primary',
            icon: 'add',
            sequence: 1,
            display_mode: 'auto',
          },
        ],
      },
    ]
    const pkg = parsePackage(JSON.stringify(backup), 'waybill', label)
    pkg.relations![1]!.fields![0]!.update = 'readonly'
    pkg.relations![1]!.amount_field = 'total'
    pkg.menus![0]!.title = '运单管理'
    pkg.menus![0]!.buttons[0]!.name = '新增运单'
    const rows = designDiff(
      {
        backup,
        revision: 'ok',
        labels: {},
        applied: false,
        changes: ['fields', 'relations', 'menus', 'buttons'],
      },
      pkg,
      label,
    )
    expect(rows).toHaveLength(4)
    expect(rows[0]!.key).toBe('income.payer')
    expect(rows[0]!.before).toEqual(['update: edit'])
    expect(rows[0]!.after).toEqual(['update: readonly'])
    expect(rows[1]!.after[0]).toContain('amount: total')
    expect(rows[2]!.after[0]).toContain('运单管理')
    expect(rows[3]!.after[0]).toContain('新增运单')
  })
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

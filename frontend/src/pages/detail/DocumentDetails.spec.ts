import { flushPromises, mount } from '@vue/test-utils'
import { createPinia } from 'pinia'
import { defineComponent, h } from 'vue'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import { SysTableRelationType, SysTableFieldType, SysTableFieldInputType } from '@/types/enum'
import type { FormLayout, TableRelation, TableField } from '@/api/services/sys-table'
import DocumentDetails from './DocumentDetails.vue'

const mocks = vi.hoisted(() => ({ rows: vi.fn(), summary: vi.fn(), schema: vi.fn() }))
vi.mock('@/api/services/generalization', () => ({
  useGeneralizationApi: () => ({ getDocumentRows: mocks.rows, getDocumentSummary: mocks.summary }),
}))
vi.mock('@/api/services/sys-table', () => ({
  useTableApi: () => ({ queryRuntimeTableByCode: mocks.schema }),
}))
vi.mock('@/stores/user', () => ({
  useUserStore: () => ({
    menus: ['goods', 'fees'].map((table_code, i) => ({
      table_code,
      id: i + 100,
      menu_buttons: ['create', 'update', 'delete', 'detail'].map((event_action) => ({
        is_button: true,
        event_action,
      })),
    })),
  }),
}))
vi.mock('@/api/services/sys-dict', () => ({ useDictApi: () => ({}) }))
vi.mock('@/boot/axios', () => ({ instance: {} }))
const tabs = ['goods', 'fees'].map((related_table_code, i) => ({
  id: i + 1,
  related_table_code,
  relation_type: SysTableRelationType.ONE_TO_MANY,
  document_tab: i ? '费用明细' : '商品明细',
  foreign_key: 'order_id',
  amount_field: 'amount',
})) as TableRelation[]
const field = {
  id: 3,
  field_code: 'amount',
  field_name: '金额',
  field_type: SysTableFieldType.DECIMAL,
  input_type: SysTableFieldInputType.INPUT_NUMBER,
  is_insert_show: true,
  is_update_show: true,
  detail_visible: true,
  numeric_precision: 16,
  numeric_scale: 2,
  binding: '',
  linkage_config: '',
  dict_code: '',
}

const Button = defineComponent({
  props: ['label', 'icon'],
  template: '<button type="button">{{ label }}<slot /></button>',
})
const Input = defineComponent({
  props: ['modelValue'],
  emits: ['update:modelValue'],
  setup(props, { emit }) {
    return () =>
      h('input', {
        value: props.modelValue,
        onInput: (e: Event) => emit('update:modelValue', (e.target as HTMLInputElement).value),
      })
  },
})
const Tabs = defineComponent({
  props: ['modelValue'],
  emits: ['update:modelValue'],
  template: '<nav><slot /></nav>',
})
function render(readonly = false, masterId = 7, layout?: FormLayout) {
  return mount(DocumentDetails, {
    props: { relations: tabs, tableCode: 'orders', menuId: 44, masterId, readonly, layout },
    global: {
      plugins: [createPinia()],
      stubs: {
        QTabs: Tabs,
        QBadge: true,
        QTab: { props: ['label'], template: '<span>{{ label }}</span>' },
        QMarkupTable: { template: '<div><table><slot /></table></div>' },
        QBtn: Button,
        QInput: Input,
        QPagination: { name: 'QPagination', props: ['modelValue', 'max'], template: '<div />' },
        QTooltip: true,
        QLinearProgress: true,
        QBanner: { template: '<aside><slot /></aside>' },
        QForm: true,
        QSpinner: true,
        QIcon: true,
      },
    },
  })
}
beforeEach(() => {
  mocks.summary.mockImplementation((_code, _id, relation) => Promise.resolve({
    success: true, data: { count: 1, amount: relation === 1 ? '2.10' : '0.20' },
  }))
  mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [field] } })
  mocks.rows.mockImplementation((_code, _id, relation) =>
    Promise.resolve({
      success: true,
      data: [{ id: relation + 10, amount: relation === 1 ? '2.10' : '0.20' }],
    }),
  )
})
describe('通用单据明细', () => {
  it('按子表和行 ID 定位，不将精度丢失的数字或不可见行指向其他行', async () => {
    mocks.rows.mockResolvedValueOnce({ success: true, data: [{ id: 9007199254740992 }] })
      .mockResolvedValueOnce({ success: true, data: [{ id: '9007199254740993' }] })
    const wrapper = render(true)
    await flushPromises()
    expect(wrapper.vm.visibleRowIds?.get(1)?.size).toBe(0)
    await wrapper.setProps({ showHistory: true })
    expect(wrapper.find('.line-history').exists()).toBe(false)
    wrapper.vm.locate(2, '9007199254740992')
    await flushPromises()
    expect(wrapper.findComponent(Tabs).props('modelValue')).toBe(1)
    wrapper.vm.locate(2, '9007199254740993', 1)
    await flushPromises()
    expect(wrapper.findComponent(Tabs).props('modelValue')).toBe(2)
    expect(wrapper.find('tr[data-line-id="9007199254740993"]').exists()).toBe(true)
    await wrapper.get('.line-history').trigger('click')
    expect(wrapper.emitted('history')).toEqual([[{
      relationId: 2, rowId: '9007199254740993', tab: '费用明细', number: 1,
    }]])
    wrapper.unmount()
  })
  it('按关联定位但不自动填入空行，仅开放允许新增且未锁定的明细', async () => {
    mocks.summary.mockResolvedValue({ success: true, data: { count: 0, amount: '0' } })
    mocks.rows.mockResolvedValue({ success: true, data: [] })
    const wrapper = render(true)
    await wrapper.setProps({
      initialRelation: 2,
      masterData: { status: '已结算' },
      masterFields: [{ ...field, id: 42, field_code: 'status' } as TableField],
      layout: {
        columns: 2, tabs: [], sections: [],
        rules: [{ name: '锁定', enabled: true, kind: 'lock', source_id: 42, relation_id: 1, match: '已结算' }],
      },
    })
    await flushPromises()
    expect(wrapper.vm.fillable).toEqual(new Set([2]))
    expect(wrapper.findComponent(Tabs).props('modelValue')).toBe(2)
    expect(wrapper.vm.visibleLines?.get(2)?.count).toBe(0)
    mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [{ ...field, is_insert_show: false }] } })
    await wrapper.setProps({ masterId: 8 })
    await flushPromises()
    expect(wrapper.vm.fillable.size).toBe(0)
    wrapper.unmount()
  })
  it('仅定位已加载的明细，区分空明细、未知页签和读取失败', async () => {
    mocks.summary.mockResolvedValueOnce({ success: true, data: { count: 1, amount: '1.20' } })
      .mockResolvedValueOnce({ success: true, data: { count: 0, amount: '0' } })
    mocks.rows.mockResolvedValueOnce({ success: true, data: [{ id: 9, amount: '1.20' }] })
    const wrapper = render(true)
    expect(wrapper.vm.visibleLines).toBeUndefined()
    await flushPromises()
    expect(wrapper.vm.visibleLines?.get(1)?.count).toBe(1)
    expect(wrapper.vm.visibleLines?.get(2)).toEqual({ tab: '费用明细', count: 0 })
    wrapper.vm.locate(2)
    await flushPromises()
    expect(wrapper.findComponent(Tabs).props('modelValue')).toBe(2)
    wrapper.vm.locate(99)
    await flushPromises()
    expect(wrapper.findComponent(Tabs).props('modelValue')).toBe(2)
    mocks.summary.mockRejectedValueOnce(new Error('读取失败'))
    await wrapper.setProps({ masterId: 10 })
    await flushPromises()
    expect(wrapper.vm.visibleLines).toBeUndefined()
    expect(wrapper.vm.failure).toBe('读取失败')
    wrapper.unmount()
  })

  it('跨页签试算，超额拦截，命中锁定条件后禁止增删改，详情展示同一份摘要', async () => {
    const layout: FormLayout = {
      columns: 2,
      tabs: [],
      sections: [],
      rules: [
        { name: '毛利', enabled: true, kind: 'calculate', left_id: 1, right_id: 2, operation: 'subtract', metric: 'amount', scenes: ['update', 'detail'], position: 'header' },
        { name: '限额', enabled: true, kind: 'validate', left_id: 2, right_id: 1, operation: 'block', metric: 'amount', message: '费用过高' },
        { name: '锁定', enabled: true, kind: 'lock', source_id: 42, relation_id: 2, match: '已结算' },
      ],
    }
    const wrapper = render(false, 7, layout)
    await wrapper.setProps({
      masterFields: [{ ...field, id: 42, field_code: 'status' } as TableField],
      masterData: { status: '新建' },
    })
    await flushPromises()
    expect(wrapper.get('.rule-summary b').text()).toBe('1.90')
    wrapper.findComponent(Tabs).vm.$emit('update:modelValue', 2)
    await flushPromises()
    const fees = wrapper.get('[data-relation-id="2"]')
    await fees.get('input').setValue('2.11')
    expect(wrapper.get('.rule-summary b').text()).toBe('-0.01')
    expect(() => wrapper.vm.changes()).toThrow('费用过高')
    await fees.get('input').setValue('1.10')
    expect(wrapper.vm.changes()).toHaveLength(1)
    await wrapper.setProps({ masterData: { status: '已结算' } })
    expect(fees.find('input').exists()).toBe(false)
    expect(fees.find('button').exists()).toBe(false)
    expect(wrapper.find('.document-heading button').exists()).toBe(false)
    expect(() => wrapper.vm.changes()).toThrow('锁定')
    wrapper.unmount()
    const detail = render(true, 7, layout)
    await flushPromises()
    expect(detail.get('.rule-summary b').text()).toBe('1.90')
    expect(detail.find('input').exists()).toBe(false)
    detail.unmount()
  })
  it('详情只按布局调整页签和明细列的顺序，不放开隐藏列', async () => {
    mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [
      field,
      { ...field, id: 5, field_name: '内部价', field_code: 'internal', detail_visible: false },
      { ...field, id: 6, field_name: '单价', field_code: 'price' },
    ] } })
    const wrapper = render(true, 7, {
      columns: 2, sections: [{ title: '运单', field_ids: [] }],
      tabs: [{ relation_id: 2, field_ids: [5, 6, 3] }],
    })
    await flushPromises()
    const groups = wrapper.findAll('.document-section')
    expect(groups.map(g => g.attributes('data-relation-id'))).toEqual(['2'])
    expect(groups[0]!.findAll('thead th').map(th => th.text())).toEqual(['#', '单价', '金额'])
    expect((groups[0]!.element as HTMLElement).style.display).not.toBe('none')
    wrapper.findComponent(Tabs).vm.$emit('update:modelValue', 1)
    await flushPromises()
    expect(wrapper.get('.document-section').attributes('data-relation-id')).toBe('1')
    wrapper.unmount()
  })
  it('只读明细按显示值筛选，分页合计不变，检索不影响整单与履历定位', async () => {
    mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [
      field,
      { ...field, id: 4, field_code: 'item', field_name: '项目', field_type: SysTableFieldType.VARCHAR },
      { ...field, id: 5, field_code: 'secret', field_name: '内部', detail_visible: false },
    ] } })
    const lines = Array.from({ length: 25 }, (_, n) => ({
      id: 101 + n, amount: '0.10', item: n % 2 ? 'East' : 'West', secret: 'private',
    }))
    mocks.summary.mockResolvedValueOnce({ success: true, data: { count: 25, amount: '2.50' } })
    mocks.rows.mockImplementation((_code, _id, relation, _menu, _scene, page) => Promise.resolve({
      success: true,
      data: relation === 2 ? [{ id: 20 }] : page ? lines.slice((page - 1) * 10, page * 10) : lines,
    }))
    const wrapper = render(true)
    await flushPromises()
    expect(mocks.rows).toHaveBeenCalledTimes(1)
    expect(mocks.rows).toHaveBeenLastCalledWith('orders', 7, 1, 44, 'detail', 1)
    expect(wrapper.findAll('tbody tr')).toHaveLength(10)
    expect(wrapper.get('.document-totals b').text()).toBe('2.50')
    const pager = () => wrapper.findComponent({ name: 'QPagination' })
    expect(pager().props('max')).toBe(3)
    pager().vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(wrapper.get('tbody tr').attributes('data-line-id')).toBe('111')
    await wrapper.get('input').setValue(' east ')
    await flushPromises()
    expect(pager().props('modelValue')).toBe(1)
    expect(wrapper.get('tbody .line-number').text()).toBe('2')
    expect(wrapper.findAll('tfoot b').map(n => n.text())).toEqual(['1.20', '2.50'])
    expect(wrapper.vm.visibleLines?.get(1)?.count).toBe(25)
    expect(wrapper.vm.changes()).toEqual([])
    wrapper.vm.locate(2)
    await flushPromises()
    expect(wrapper.find('input').exists()).toBe(false)
    wrapper.vm.locate(1, '124')
    await flushPromises()
    expect(pager().props('modelValue')).toBe(2)
    expect(wrapper.get('input').element.value).toBe(' east ')
    await wrapper.get('input').setValue('private')
    expect(wrapper.text()).toContain('没有匹配的明细')
    expect(wrapper.get('tfoot b').text()).toBe('2.50')
    wrapper.vm.locate(1, '125')
    await flushPromises()
    expect(wrapper.get('input').element.value).toBe('')
    expect(pager().props('modelValue')).toBe(3)
    expect(wrapper.find('[data-line-id="125"]').exists()).toBe(true)
    expect(mocks.rows).toHaveBeenCalledTimes(4)
    await wrapper.setProps({ masterId: 100 })
    await flushPromises()
    expect(wrapper.find('[data-line-id="125"]').exists()).toBe(false)
    wrapper.unmount()
  })

  it('未打开的子表仅取摘要，定位直接加载末页，慢响应不覆盖后续页面', async () => {
    mocks.summary.mockResolvedValueOnce({ success: true, data: { count: 1, amount: '20.80' } })
      .mockResolvedValueOnce({ success: true, data: { count: 21, amount: '2.10' } })
    let release!: (value: unknown) => void
    mocks.rows.mockResolvedValueOnce({ success: true, data: [{ id: 1, amount: '20.80' }] })
      .mockReturnValueOnce(new Promise(resolve => { release = resolve }))
      .mockResolvedValueOnce({ success: true, data: [{ id: 321, amount: '0.10' }] })
    const w = render(true, 7, { columns: 2, tabs: [], sections: [], rules: [
      { name: '毛利', enabled: true, kind: 'calculate', left_id: 1, right_id: 2, operation: 'subtract', metric: 'amount', scenes: ['detail'] },
    ] })
    await flushPromises()
    expect(w.get('.rule-summary b').text()).toBe('18.70')
    expect(w.vm.visibleLines?.get(2)?.count).toBe(21)
    expect(w.vm.fillable.has(2)).toBe(false)
    expect(mocks.rows).toHaveBeenCalledTimes(1)
    w.vm.locate(2)
    await flushPromises()
    w.vm.locate(2, '321', 21)
    await flushPromises()
    expect(mocks.rows).toHaveBeenLastCalledWith('orders', 7, 2, 44, 'detail', 3)
    release({ success: true, data: [] })
    await flushPromises()
    expect(w.get('tbody .line-number').text()).toBe('21')
    expect(w.get('tfoot b').text()).toBe('2.10')
    expect(w.get('.rule-summary b').text()).toBe('18.70')
    w.unmount()
  })

  function mixedSchema() {
    const flag = (code: string, insert: boolean, update: boolean, detail?: boolean, extra = {}) => ({
      ...field, field_code: code, field_name: code, sequence: 1, is_list_show: false,
      is_insert_show: insert, is_update_show: update, detail_visible: detail, ...extra,
    })
    mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [
      flag('listOnly', false, false, undefined, { is_list_show: true }),
      flag('onInsert', true, false, false),
      flag('onUpdate', false, true, false),
      flag('locked', true, true, true, { is_update_readonly: true }),
      flag('detailOnly', false, false, true),
    ] } })
    mocks.rows.mockResolvedValue({ success: true, data: [{
      id: 81, listOnly: 'LIST-VALUE', onInsert: 'INSERT-SECRET', onUpdate: '2',
      locked: '79', detailOnly: 'DETAIL-VALUE',
    }] })
  }
  it('同一运单中已存行和新增行分别选列，隐藏单元格不回显，只读不参与修改', async () => {
    mixedSchema()
    const wrapper = render()
    await flushPromises()
    const first = wrapper.get('.document-section')
    const heads = () => first.get('thead').text()
    expect(heads()).not.toContain('listOnly')
    expect(heads()).not.toContain('onInsert')
    expect(heads()).not.toContain('detailOnly')
    expect(first.get('tbody').text()).toContain('79')
    expect(first.get('tbody').findAll('input')).toHaveLength(1)
    await first.get('tbody input').setValue('4')
    await wrapper.get('.document-heading button').trigger('click')
    expect(heads()).toContain('onInsert')
    const [oldRow, newRow] = first.findAll('tbody tr')
    expect(oldRow!.text()).not.toContain('INSERT-SECRET')
    expect(oldRow!.findAll('input')).toHaveLength(1)
    expect(newRow!.findAll('input')).toHaveLength(2)
    await newRow!.get('input').setValue('7')
    expect(wrapper.vm.changes()[0]).toMatchObject({
      added: [expect.objectContaining({ onInsert: '7' })],
      updated: [{ id: 81, data: { onUpdate: '4' } }],
    })
    expect(wrapper.vm.changes()[0]!.added[0]).not.toHaveProperty('onUpdate')
    await newRow!.get('[aria-label="删除明细"]').trigger('click')
    expect(heads()).not.toContain('onInsert')
    wrapper.unmount()
  })
  it('新增单据只出新增列；详情严格按详情可见设置，不以列表勾选兜底', async () => {
    mixedSchema()
    const create = render(false, 0)
    await flushPromises()
    const header = create.get('thead').text()
    expect(header).toContain('onInsert')
    expect(header).not.toContain('onUpdate')
    expect(header).not.toContain('listOnly')
    create.unmount()
    const detail = render(true)
    await flushPromises()
    expect(detail.get('thead').text()).toContain('detailOnly')
    expect(detail.get('thead').text()).not.toContain('listOnly')
    expect(detail.text()).not.toContain('LIST-VALUE')
    expect(detail.text()).not.toContain('INSERT-SECRET')
    expect(detail.text()).toContain('DETAIL-VALUE')
    expect(detail.find('tbody input').exists()).toBe(false)
    detail.unmount()
  })
  it('分开汇总各页签，编辑一项不改变另一项金额', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('.document-totals')).toHaveLength(1)
    expect(wrapper.get('.document-totals b').text()).toBe('2.10')
    await wrapper.get('.document-section input').setValue('7.99')
    expect(wrapper.get('.document-totals b').text()).toBe('7.99')
    wrapper.findComponent(Tabs).vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(wrapper.get('.document-totals b').text()).toBe('0.20')
    wrapper.findComponent(Tabs).vm.$emit('update:modelValue', 1)
    await flushPromises()
    expect(wrapper.get('.document-totals b').text()).toBe('7.99')
    wrapper.unmount()
  })
  it('混合了金额隐藏行时不展示不完整的小计，也不泄露隐藏金额', async () => {
    mocks.schema.mockResolvedValue({ success: true, data: { table_fields: [
      { ...field, is_insert_show: false },
      { ...field, field_code: 'qty', field_name: '数量' },
    ] } })
    const wrapper = render()
    await flushPromises()
    expect(wrapper.get('tfoot').text()).toContain('2.10')
    await wrapper.get('.document-heading button').trigger('click')
    expect(wrapper.get('tfoot').text()).not.toContain('金额合计')
    expect(wrapper.findAll('tbody tr')[1]!.get('[data-field="amount"]').text()).toBe('')
    wrapper.unmount()
  })
  it('编辑页签保留草稿，删除已有行和新增行只进入整单变更', async () => {
    const wrapper = render()
    await flushPromises()
    expect(wrapper.findAll('.document-section')).toHaveLength(1)
    expect(wrapper.find('nav').text()).toBe('商品明细费用明细')
    expect(wrapper.get('.document-totals b').text()).toBe('2.10')
    await wrapper.get('tbody input').setValue('3.10')
    wrapper.findComponent(Tabs).vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(wrapper.find('[data-relation-id="1"]').exists()).toBe(false)
    await wrapper.get('[data-relation-id="2"] [aria-label="删除明细"]').trigger('click')
    expect(wrapper.get('.document-totals b').text()).toBe('0.00')
    await wrapper.get('.document-heading button').trigger('click')
    await wrapper.get('tbody input').setValue('0.08')
    expect(wrapper.get('.document-totals b').text()).toBe('0.08')
    expect(wrapper.vm.changes()).toEqual([
      { relation_id: 1, added: [], deleted: [], updated: [{ id: 11, data: { amount: '3.10' } }] },
      { relation_id: 2, added: [{ amount: '0.08' }], deleted: [12], updated: [] },
    ])
    wrapper.unmount()
  })
  it('只挂载一页编辑器，整单校验定位未挂载的错误行，增删改不串页', async () => {
    const lines = Array.from({ length: 20 }, (_, i) => ({ id: 51 + i, amount: '1.00' }))
    mocks.rows.mockResolvedValueOnce({ success: true, data: lines })
    const w = render()
    await flushPromises()
    const pager = () => w.findComponent({ name: 'QPagination' })
    const tabs = w.findComponent(Tabs)
    expect(w.findAll('tbody input')).toHaveLength(10)
    await w.get('tbody input').setValue('3.00')
    await w.get('.document-heading button').trigger('click')
    expect(pager().props('modelValue')).toBe(3)
    expect(w.get('tbody .line-number').text()).toBe('21')
    await w.get('tbody input').setValue('1.999')
    tabs.vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(() => w.vm.changes()).toThrow(/商品明细第 21 行/)
    await flushPromises()
    expect(tabs.props('modelValue')).toBe(1)
    expect(pager().props('modelValue')).toBe(3)
    await w.get('tbody input').setValue('2.25')
    pager().vm.$emit('update:modelValue', 2)
    await flushPromises()
    await w.get('tbody input').setValue('4.00')
    await w.findAll('tbody tr')[1]!.get('[aria-label="删除明细"]').trigger('click')
    expect(pager().props('max')).toBe(2)
    expect(w.get('tfoot b').text()).toBe('26.25')
    expect(w.vm.changes()).toEqual([{
      relation_id: 1, added: [{ amount: '2.25' }], deleted: [62],
      updated: [{ id: 51, data: { amount: '3.00' } }, { id: 61, data: { amount: '4.00' } }],
    }])
    expect(mocks.rows).toHaveBeenCalledTimes(2)
    w.unmount()
  })
  it('新建不读取历史明细，详情只展示持久化的明细', async () => {
    const create = render(false, 0)
    await flushPromises()
    expect(mocks.rows).not.toHaveBeenCalled()
    expect(create.vm.changes()).toEqual([])
    expect(create.get('.document-totals b').text()).toBe('0.00')
    create.unmount()
    const detail = render(true)
    await flushPromises()
    expect(mocks.summary).toHaveBeenCalledWith('orders', 7, 2, 44)
    expect(mocks.rows).toHaveBeenCalledTimes(1)
    expect(mocks.rows).toHaveBeenCalledWith('orders', 7, 1, 44, 'detail', 1)
    expect(detail.get('.document-scroll tbody').text()).toContain('2.10')
    expect(detail.find('input').exists()).toBe(false)
    expect(detail.find('.document-heading button').exists()).toBe(false)
    detail.findComponent(Tabs).vm.$emit('update:modelValue', 2)
    await flushPromises()
    expect(detail.get('.document-totals b').text()).toBe('0.20')
    detail.unmount()
  })
  it('明细读取失败不将空行当成可提交的草稿', async () => {
    mocks.rows.mockRejectedValue(new Error('无法读取明细'))
    const wrapper = render()
    await flushPromises()
    expect(wrapper.text()).toContain('无法读取明细')
    expect(() => wrapper.vm.changes()).toThrow('无法读取明细')
    wrapper.unmount()
  })
})

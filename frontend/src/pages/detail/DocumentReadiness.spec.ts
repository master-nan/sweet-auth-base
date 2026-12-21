import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DocumentReadiness from './DocumentReadiness.vue'

const tasks = vi.hoisted(() => vi.fn())
vi.mock('@/api/services/generalization', () => ({ getDocumentTasks: tasks }))

const action = {
  name: '提交结算',
  from: '已发车',
  to: '待结算',
  require_id: 3,
  reminder: { field_id: 0, deadline: true, days: 7, advance: 1, missing: true },
}
const page = (id: number, kind: string) => ({
  page_size: 20,
  total: 1,
  items: [
    {
      id,
      table_code: 'waybill',
      status: '已发车',
      actions: [action],
      reminder: { kind, follow: 'active' },
    },
  ],
})
function render() {
  return mount(DocumentReadiness, {
    props: { actions: [action], tableCode: 'waybill', recordId: 1, failed: false },
    global: {
      stubs: {
        QIcon: true,
        QBtn: { props: ['label'], template: '<button>{{label}}</button>' },
        QTooltip: true,
      },
    },
  })
}
describe('详情办理条件', () => {
  it('只为当前动作可补录的空明细显示入口，不直接执行流转', async () => {
    tasks.mockResolvedValueOnce(page(1, 'today'))
    const wrapper = render()
    const lines = (count: number) => new Map([[3, { tab: '收入明细', count }]])
    await wrapper.setProps({ lines: lines(0), fillable: new Set([2]) })
    expect(wrapper.text()).not.toContain('补录')
    await wrapper.setProps({ fillable: new Set([3]) })
    const fill = wrapper.findAll('button').find(b => b.text() === '补录收入明细')
    await fill!.trigger('click')
    expect(wrapper.emitted('fill')).toEqual([[3]])
    await wrapper.setProps({ lines: lines(1) })
    expect(wrapper.text()).not.toContain('补录')
    await wrapper.setProps({ lines: undefined, failed: true })
    expect(wrapper.text()).not.toContain('补录')
    wrapper.unmount()
  })
  it('切换运单后忽略旧响应，只定位已授权的明细', async () => {
    let finish!: (data: unknown) => void
    tasks
      .mockResolvedValueOnce(
        new Promise((resolve) => {
          finish = resolve
        }),
      )
      .mockResolvedValueOnce(page(2, 'today'))
    const wrapper = render()
    expect(wrapper.text()).toContain('正在核对明细')
    await wrapper.setProps({ recordId: 2, lines: new Map() })
    await flushPromises()
    finish(page(1, 'overdue'))
    await flushPromises()
    expect(wrapper.text()).toContain('今天到期')
    expect(wrapper.text()).not.toContain('已逾期')
    expect(wrapper.text()).toContain('明细未核实')
    expect(wrapper.find('button').exists()).toBe(false)
    await wrapper.setProps({ lines: new Map([[3, { tab: '收入明细', count: 0 }]]) })
    expect(wrapper.text()).toContain('无可见的收入明细')
    await wrapper.get('button').trigger('click')
    expect(wrapper.emitted('locate')).toEqual([[3]])
    wrapper.unmount()
  })
  it('提醒查询失败可独立重试，不误判明细为缺失', async () => {
    tasks.mockRejectedValueOnce(new Error()).mockResolvedValueOnce(page(1, 'upcoming'))
    const wrapper = render()
    await wrapper.setProps({ failed: true })
    await flushPromises()
    expect(wrapper.text()).toContain('明细未核实')
    await wrapper.get('button').trigger('click')
    await flushPromises()
    expect(wrapper.text()).toContain('即将到期')
    expect(wrapper.text()).not.toContain('无可见')
    wrapper.unmount()
  })
})

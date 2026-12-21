import { flushPromises, mount } from '@vue/test-utils'
import { describe, expect, it, vi } from 'vitest'
import DocumentHistory from './DocumentHistory.vue'

const get = vi.hoisted(() => vi.fn())
vi.mock('@/api/services/generalization', () => ({
  useGeneralizationApi: () => ({ getDocumentHistory: get }),
}))

function render() {
  get.mockReset()
  return mount(DocumentHistory, {
    props: { tableCode: 'orders', masterId: 7, menuId: 42 },
    global: {
      stubs: {
        QBtn: {
          props: ['icon', 'label'],
          template: '<button :data-icon="icon">{{ label }}<slot /></button>',
        },
        QDialog: { name: 'QDialog', props: ['modelValue'], emits: ['hide'], template: '<aside v-if="modelValue"><slot /></aside>' },
        QCard: { template: '<section><slot /></section>' },
        QSpace: true,
        QIcon: true,
        QSpinner: true,
        QTooltip: true,
      },
    },
  })
}
function page(actor: string, next?: string) {
  return {
    success: true,
    data: {
      next,
      items: [
        {
          id: actor,
          actor,
          created: !next,
          time: '2026-01-02 12:34:56',
          changes: [
            {
              tab: '明细',
              label: '运费',
              row_id: '9007199254740993',
              action: 'update',
              fields: [
                { name: '金额', before: '0', after: '600.50' },
                { name: '备注', before: null, after: '' },
              ],
            },
          ],
        },
      ],
    },
  }
}

describe('document history', () => {
  it('only locates a currently visible row of the same relation after closing', async () => {
    const w = render()
    const data = page('admin')
    const line = data.data.items[0]!.changes[0]!
    Object.assign(line, { relation_id: 5 })
    data.data.items[0]!.changes.push({ ...line, action: 'delete' })
    get.mockResolvedValue(data)
    await w.setProps({ rows: new Map([[6, new Set([line.row_id])]]) })
    await w.get('[data-icon="history"]').trigger('click')
    await flushPromises()
    const locate = '[data-icon="my_location"]'
    expect(w.find(locate).exists()).toBe(false)
    await w.setProps({ rows: new Map([[5, new Set([line.row_id])]]) })
    expect(w.findAll(locate)).toHaveLength(1)
    await w.get(locate).trigger('click')
    expect(w.emitted('locate')).toBeUndefined()
    w.findComponent({ name: 'QDialog' }).vm.$emit('hide')
    expect(w.emitted('locate')).toEqual([[5, '9007199254740993']])
    await w.get('[data-icon="history"]').trigger('click')
    await flushPromises()
    await w.get(locate).trigger('click')
    await w.setProps({ masterId: 8 })
    w.findComponent({ name: 'QDialog' }).vm.$emit('hide')
    expect(w.emitted('locate')).toHaveLength(1)
    w.unmount()
  })
  it('loads on demand and appends earlier entries with the exact cursor', async () => {
    const w = render()
    get
      .mockResolvedValueOnce(page('current', '9007199254740993'))
      .mockResolvedValueOnce(page('earlier'))
    expect(get).not.toHaveBeenCalled()
    await w.get('[data-icon="history"]').trigger('click')
    await flushPromises()
    expect(get).toHaveBeenCalledWith('orders', 7, 42, undefined)
    expect(w.get('details').element.open).toBe(true)
    expect(w.get('tbody').text()).toContain('运费')
    expect(w.findAll('td').map((cell) => cell.text())).toEqual([
      '0',
      '600.50',
      '未填写',
      '空字符串',
    ])
    await w.get('[data-icon="expand_more"]').trigger('click')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('orders', 7, 42, '9007199254740993')
    expect(w.findAll('strong').map((el) => el.text())).toContain('earlier')
    expect(w.findAll('details')).toHaveLength(2)
    expect(w.find('[data-icon="expand_more"]').exists()).toBe(false)
    await w.get('[data-icon="close"]').trigger('click')
    expect(w.find('aside').exists()).toBe(false)
  })
  it('drops late responses from the previous document and handles retry', async () => {
    const w = render()
    let release!: (v: unknown) => void
    get
      .mockReturnValueOnce(
        new Promise((resolve) => {
          release = resolve
        }),
      )
      .mockRejectedValueOnce(new Error('offline'))
      .mockResolvedValueOnce({ success: true, data: { items: [] } })
    await w.get('[data-icon="history"]').trigger('click')
    await w.setProps({ masterId: 8 })
    await flushPromises()
    release(page('other-document'))
    await flushPromises()
    expect(w.text()).not.toContain('other-document')
    expect(w.text()).toContain('履历加载失败')
    await w.get('[role="status"] button').trigger('click')
    await flushPromises()
    expect(get).toHaveBeenLastCalledWith('orders', 8, 42, undefined)
    expect(w.text()).toContain('暂无可见的操作履历')
  })
})

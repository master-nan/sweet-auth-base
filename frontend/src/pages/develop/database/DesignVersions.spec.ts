import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { defineComponent } from 'vue'
import { beforeEach, expect, it, vi } from 'vitest'
import messages from '@/i18n/zh-CN'
import DesignVersions from './DesignVersions.vue'

const { api, onOk } = vi.hoisted(() => ({
  api: { designVersions: vi.fn(), compareDesignVersions: vi.fn(), saveDesignVersion: vi.fn() },
  onOk: vi.fn(),
}))
vi.mock('@/api/services/sys-table', () => ({ useTableApi: () => api }))
vi.mock('quasar', () => ({ useQuasar: () => ({ dialog: () => ({ onOk }), notify: vi.fn() }) }))

const box = { template: '<div><slot /></div>' }
const button = {
  props: ['label', 'disable'],
  template: '<button :disabled="disable">{{label}}</button>',
}
const select = defineComponent({ emits: ['update:modelValue'], template: '<select/>' })
const diff = {
  revision: 'checked',
  compatible: true,
  changes: [{ area: 'form', object: '运单', key: 'columns', before: '2', after: '3' }],
}
beforeEach(() => {
  vi.resetAllMocks()
  api.designVersions.mockResolvedValue({
    active: 2,
    more: false,
    versions: [2, 1].map((number) => ({ number, reason: 'manual', note: '版本' + number })),
  })
  api.compareDesignVersions.mockResolvedValue(diff)
  api.saveDesignVersion.mockResolvedValue(true)
})
async function open(canEdit = true) {
  const view = mount(DesignVersions, {
    props: { table: { id: 42, table_name: 'TMS运单' }, canEdit },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } })],
      directives: { ClosePopup: {} },
      stubs: {
        QDialog: box,
        QCard: box,
        QBtn: button,
        QSpace: true,
        QIcon: true,
        QTooltip: true,
        QLinearProgress: true,
        QList: box,
        QItem: box,
        QItemSection: box,
        QItemLabel: box,
        QBadge: true,
        QSelect: select,
        QTabs: box,
        QTab: true,
      },
    },
  })
  await flushPromises()
  return view
}
it('只读查看历史，比较两个历史版本时不提供直接恢复', async () => {
  const view = await open(false)
  expect(api.compareDesignVersions).toHaveBeenCalledWith(42, 0, 1)
  expect(view.text()).toContain('2 列')
  expect(view.text()).not.toContain('保存版本')
  expect(view.text()).not.toContain('恢复到')
  view.findAllComponents(select)[0]!.vm.$emit('update:modelValue', 2)
  await flushPromises()
  expect(api.compareDesignVersions).toHaveBeenLastCalledWith(42, 2, 1)
  expect(view.text()).toContain('与当前配置对比')
})
it('不允许恢复结构不兼容的版本', async () => {
  api.compareDesignVersions.mockResolvedValueOnce({ ...diff, compatible: false })
  const view = await open()
  expect(view.text()).toContain('不能直接恢复')
  expect(view.get('footer button').attributes('disabled')).toBeDefined()
})
it('确认只接受当前对比中的版本号和校验值，不能重放旧确认', async () => {
  const view = await open()
  await view.get('footer button').trigger('click')
  api.compareDesignVersions.mockResolvedValueOnce({ ...diff, revision: 'latest' })
  view.findAllComponents(select)[1]!.vm.$emit('update:modelValue', 2)
  await flushPromises()
  onOk.mock.calls[0]![0]()
  expect(api.saveDesignVersion).not.toHaveBeenCalled()
  await view.get('footer button').trigger('click')
  onOk.mock.calls[1]![0]()
  await flushPromises()
  expect(api.saveDesignVersion).toHaveBeenCalledWith(
    { id: 42, table_name: 'TMS运单' },
    { mode: 'restore', number: 2, revision: 'latest' },
  )
  expect(view.emitted('restored')).toHaveLength(1)
})

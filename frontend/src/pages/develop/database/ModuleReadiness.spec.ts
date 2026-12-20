import { flushPromises, mount } from '@vue/test-utils'
import { createI18n } from 'vue-i18n'
import { expect, it, vi } from 'vitest'
import messages from '@/i18n/zh-CN'
import ModuleReadiness from './ModuleReadiness.vue'

const moduleReadiness = vi.hoisted(() => vi.fn())
vi.mock('@/api/services/sys-table', () => ({ useTableApi: () => ({ moduleReadiness }) }))

it('按入口统计待核对项，复查时清除旧结果，查询失败不能显示通过', async () => {
  const detail = {
    table_code: 'cost',
    table_name: '费用',
    kind: 'detail',
    status: 'ok',
    menu: '费用',
  }
  moduleReadiness
    .mockResolvedValueOnce([
      { ...detail, actions: { create: 'denied', update: 'disabled' } },
      { table_code: 'company', kind: 'lookup', status: 'missing', actions: null },
    ])
    .mockResolvedValueOnce([{ ...detail, actions: { detail: 'viaUpdate', update: 'ok' } }])
    .mockRejectedValueOnce(new Error('读取失败'))

  const container = { template: '<div><slot /></div>' }
  const view = mount(ModuleReadiness, {
    props: { table: { id: 42, table_name: '运单' } },
    global: {
      plugins: [createI18n({ legacy: false, locale: 'zh-CN', messages: { 'zh-CN': messages } })],
      directives: { ClosePopup: {} },
      stubs: {
        QDialog: container,
        QCard: container,
        QBanner: container,
        QBtn: { template: '<button />' },
        QSpace: true,
        QLinearProgress: true,
        QIcon: true,
      },
    },
  })
  await flushPromises()
  expect(moduleReadiness).toHaveBeenCalledWith(42)
  expect(view.text()).toContain('2 个入口待核对')
  expect(view.text()).toContain('未发布')
  const retry = view.get('footer button')
  await retry.trigger('click')
  await flushPromises()
  expect(view.text()).toContain('1 个入口权限齐全')
  expect(view.text()).not.toContain('未发布')
  await retry.trigger('click')
  await flushPromises()
  expect(view.text()).toContain('读取失败')
  expect(view.find('table').exists()).toBe(false)
  expect(view.text()).not.toContain('权限齐全')
})

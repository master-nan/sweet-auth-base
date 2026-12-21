import { flushPromises, mount } from '@vue/test-utils'
import { beforeEach, expect, it, vi } from 'vitest'
import ModuleReadiness from './ModuleReadiness.vue'

const { moduleReadiness, queryRole, allowed, copy } = vi.hoisted(() => ({
  moduleReadiness: vi.fn(),
  queryRole: vi.fn(),
  allowed: vi.fn(),
  copy: vi.fn(),
}))
vi.mock('@/api/services/sys-table', () => ({ useTableApi: () => ({ moduleReadiness }) }))
vi.mock('@/api/services/sys-role', () => ({ useRoleApi: () => ({ queryRole }) }))
vi.mock('@/composables/page-buttons', () => ({
  usePageButtons: () => ({ hasGrantedCapability: allowed }),
}))
vi.mock('quasar', () => ({ useQuasar: () => ({ notify: vi.fn() }), copyToClipboard: copy }))

const detail = {
  table_code: 'cost',
  table_name: '费用',
  kind: 'detail',
  status: 'ok',
  menu: '费用',
  menu_code: 'lowcode_cost',
  required: ['detail'],
  actions: { detail: 'viaUpdate' },
}
const missing = {
  table_code: 'company',
  table_name: '公司',
  kind: 'lookup',
  status: 'missing',
  actions: null,
  required: ['query'],
}
beforeEach(() => {
  moduleReadiness.mockReset()
  allowed.mockReturnValue(false)
})
const container = { template: '<div><slot /></div>' }
const input = {
  template: '<div><slot/></div>',
  emits: ['update:modelValue', 'filter'],
  props: ['modelValue', 'options'],
}
function open() {
  return mount(ModuleReadiness, {
    props: { table: { id: 42, table_name: '运单' } },
    global: {
      directives: { ClosePopup: {} },
      stubs: {
        QDialog: container,
        QCard: container,
        QBanner: container,
        QBtn: { props: ['label'], template: '<button>{{label}}</button>' },
        QSpace: true,
        QLinearProgress: true,
        QIcon: true,
        QTooltip: true,
        QTab: true,
        QTabs: { ...input, name: 'QTabs' },
        QSelect: { ...input, name: 'QSelect' },
        QCheckbox: { ...input, name: 'QCheckbox' },
        QToggle: { ...input, name: 'QToggle' },
      },
    },
  })
}

it('按入口统计待核对项，复查失败不残留旧结果。无权限不加载角色', async () => {
  moduleReadiness
    .mockResolvedValueOnce([
      {
        ...detail,
        required: ['create', 'update'],
        actions: { create: 'denied', update: 'disabled' },
      },
      missing,
    ])
    .mockResolvedValueOnce([detail])
    .mockRejectedValueOnce(new Error('读取失败'))
  const view = open()
  await flushPromises()
  expect(queryRole).not.toHaveBeenCalled()
  expect(view.find('.subject').exists()).toBe(false)
  expect(moduleReadiness).toHaveBeenCalledWith(42, {})
  expect(view.text()).toContain('2 个入口待核对')
  expect(view.text()).toContain('未发布')
  await view.get('footer button:last-child').trigger('click')
  await flushPromises()
  expect(view.text()).toContain('1 个入口权限齐全')
  expect(view.text()).not.toContain('未发布')
  await view.get('footer button:last-child').trigger('click')
  await flushPromises()
  expect(view.text()).toContain('读取失败')
  expect(view.find('table').exists()).toBe(false)
  expect(view.text()).not.toContain('权限齐全')
})

it('角色和场景切换不混用结果，支持勾选增删行、过滤并复制当前问题', async () => {
  allowed.mockReturnValue(true)
  queryRole.mockResolvedValue({
    success: true,
    data: [
      { id: 2, name: '调度员', state: true },
      { id: 3, name: '未启用', state: false },
    ],
  })
  let finish!: (rows: unknown[]) => void
  moduleReadiness
    .mockResolvedValueOnce([detail])
    .mockImplementationOnce(
      () =>
        new Promise((r) => {
          finish = r
        }),
    )
    .mockResolvedValue([detail, missing])
  const view = open()
  await flushPromises()
  const select = view.getComponent({ name: 'QSelect' })
  select.vm.$emit('filter', '调度', (apply: () => void) => apply())
  await flushPromises()
  expect(queryRole).toHaveBeenCalledWith(
    expect.objectContaining({ quick_query: { keyword: '调度' } }),
    true,
  )
  expect(select.props('options')).toEqual([
    { id: 0, label: '当前账号' },
    { id: 2, label: '角色：调度员' },
  ])
  select.vm.$emit('update:modelValue', { id: 2, label: '角色：调度员' })
  await flushPromises()
  expect(view.find('table').exists()).toBe(false)
  const tabs = view.getComponent({ name: 'QTabs' })
  tabs.vm.$emit('update:modelValue', 'update')
  await flushPromises()
  finish([detail])
  await flushPromises()
  expect(view.text()).toContain('1 个入口待核对')
  const checks = view.findAllComponents({ name: 'QCheckbox' })
  expect(checks).toHaveLength(2)
  for (const c of checks) c.vm.$emit('update:modelValue', true)
  await flushPromises()
  expect(moduleReadiness).toHaveBeenLastCalledWith(42, {
    role_id: 2,
    scene: 'update',
    add_lines: true,
    remove_lines: true,
  })
  view.getComponent({ name: 'QToggle' }).vm.$emit('update:modelValue', true)
  await flushPromises()
  expect(view.findAll('tbody tr')).toHaveLength(1)
  await view.get('footer button').trigger('click')
  expect(copy).toHaveBeenCalledWith(
    expect.stringContaining('运单 · 角色：调度员 · 编辑 · 追加明细行 · 删除明细行'),
  )
  expect(copy).toHaveBeenCalledWith(
    expect.stringContaining('公司 · company · 未发布 · 所需操作：查询'),
  )
  tabs.vm.$emit('update:modelValue', 'detail')
  await flushPromises()
  expect(moduleReadiness).toHaveBeenLastCalledWith(42, { role_id: 2, scene: 'detail' })
  expect(view.findAll('tbody tr')).toHaveLength(2)
  select.vm.$emit('update:modelValue', { id: 0, label: '当前账号' })
  await flushPromises()
  expect(moduleReadiness).toHaveBeenLastCalledWith(42, { scene: 'detail' })
})

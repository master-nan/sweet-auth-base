import { defineComponent, h, nextTick, ref } from 'vue'
import { LocalStorage } from 'quasar'
import { flushPromises, shallowMount } from '@vue/test-utils'
import { beforeEach, describe, expect, it, vi } from 'vitest'
import type { FormLayout, TableField } from '@/api/services/sys-table'
import { SysTableFieldInputType, SysTableFieldType } from '@/types/enum'
import type { OrganizationSelectorType } from '@/types/organization-selector'

const loadDictsMock = vi.hoisted(() => vi.fn())
const queryDictMock = vi.hoisted(() => vi.fn())
const postMock = vi.hoisted(() => vi.fn())

vi.mock('@/stores/dict', () => ({
  useDictStore: () => ({
    getDictOptions: () => [],
    loadDicts: loadDictsMock,
  }),
}))

vi.mock('@/stores/user', () => ({
  useUserStore: () => ({
    menus: [],
  }),
}))

vi.mock('@/stores/loading', () => ({
  useLoadingStore: () => ({
    loading: false,
  }),
}))

vi.mock('@/api/services/sys-dict', () => ({
  useDictApi: () => ({
    queryDict: queryDictMock,
  }),
}))

vi.mock('@/boot/axios', () => ({
  instance: {
    post: postMock,
  },
}))

vi.mock('pinia', () => ({
  storeToRefs: () => ({
    loading: ref(false),
  }),
}))

import DynamicFormDialog from '@/components/FormDialog/DynamicFormDialog.vue'

const FormDialogShellStub = defineComponent({
  name: 'FormDialogShell',
  emits: ['submit', 'update:modelValue'],
  setup(_, { slots }) {
    return () => h('section', { 'data-testid': 'form-dialog-shell' }, [
      slots['header-actions']?.(),
      slots.default?.(),
    ])
  },
})

const QFormStub = defineComponent({
  name: 'QForm',
  setup(_, { expose, slots }) {
    expose({
      validate: vi.fn().mockResolvedValue(true),
      resetValidation: vi.fn(),
    })
    return () => h('form', slots.default?.())
  },
})

const OrganizationSelectStub = defineComponent({
  name: 'OrganizationSelect',
  inheritAttrs: false,
  props: {
    modelValue: {
      type: [Number, Array],
      default: null,
    },
    selectorType: {
      type: String,
      required: true,
    },
    multiple: Boolean,
    includeHistory: Boolean,
    disabled: Boolean,
    clearable: Boolean,
  },
  emits: ['update:modelValue'],
  setup() {
    return () => h('div', { 'data-testid': 'organization-select' })
  },
})

const QInputStub = defineComponent({
  name: 'QInput',
  props: {
    modelValue: {
      type: [String, Number],
      default: '',
    },
    type: {
      type: String,
      default: 'text',
    },
  },
  emits: ['update:modelValue'],
  setup(props, { slots }) {
    return () =>
      h('div', [
        h('input', { 'data-testid': 'q-input', type: props.type }),
        slots.append?.(),
      ])
  },
})

const QIconStub = defineComponent({
  name: 'QIcon',
  props: { name: String },
  emits: ['click'],
  setup(props, { emit }) {
    return () =>
      h('button', {
        'data-testid': 'password-visibility',
        'data-icon': props.name,
        onClick: () => emit('click'),
      })
  },
})

type SelectorMetadata = {
  selector_type?: OrganizationSelectorType
  multiple?: boolean
  include_history?: boolean
  disabled?: boolean
}

const makeField = (
  fieldCode: string,
  metadata: SelectorMetadata = {},
  overrides: Partial<TableField> = {},
) =>
  ({
    id: 1,
    table_id: 1,
    field_name: fieldCode,
    field_code: fieldCode,
    field_type: SysTableFieldType.BIGINT,
    field_length: 0,
    field_decimal_length: 0,
    input_type: SysTableFieldInputType.SELECT,
    default_value: '',
    dict_code: '',
    is_primary_key: false,
    is_index: false,
    is_quick_search: false,
    is_advanced_search: false,
    is_sort: false,
    is_null: true,
    is_list_show: true,
    is_insert_show: true,
    is_update_show: true,
    sequence: 1,
    original_field_id: 0,
    binding: '',
    linkage_config: '',
    ...metadata,
    ...overrides,
  }) as TableField

const mountDialog = async (field: TableField, editData: Record<string, unknown> = {}, layout?: FormLayout) => {
  const wrapper = shallowMount(DynamicFormDialog, {
    props: {
      modelValue: true,
      fields: [field],
      editData,
      ...(layout && { layout }),
      menuId: 205,
    },
    global: {
      stubs: {
        FormDialogShell: FormDialogShellStub,
        DynamicFieldControl: false,
        QForm: QFormStub,
        QBtnGroup: { template: '<div><slot /></div>' },
        QBtn: { template: '<button />' },
        QBtnToggle: true,
        QSpinner: true,
        QItem: true,
        QItemSection: true,
        QSelect: true,
        QTooltip: true,
        OrganizationSelect: OrganizationSelectStub,
        QInput: QInputStub,
        QIcon: QIconStub,
      },
    },
  })
  await flushPromises()
  await nextTick()
  return wrapper
}

describe('DynamicFormDialog', () => {
  beforeEach(() => {
    loadDictsMock.mockResolvedValue(undefined)
    queryDictMock.mockResolvedValue({ data: [] })
    postMock.mockResolvedValue({ data: { data: [] } })
  })

  it.each<[OrganizationSelectorType, string]>([
    ['employee', 'employee_id'],
    ['position', 'position_id'],
    ['org_unit', 'org_unit_id'],
    ['legal_entity', 'legal_entity_id'],
  ])('renders %s metadata with OrganizationSelect', async (selectorType, fieldCode) => {
    const wrapper = await mountDialog(makeField(fieldCode, { selector_type: selectorType }))
    const selector = wrapper.findComponent(OrganizationSelectStub)

    expect(selector.exists()).toBe(true)
    expect(selector.props('selectorType')).toBe(selectorType)
  })

  it('keeps an ordinary field on its existing input path', async () => {
    const wrapper = await mountDialog(
      makeField(
        'remark',
        {},
        {
          field_type: SysTableFieldType.VARCHAR,
          input_type: SysTableFieldInputType.INPUT,
        },
      ),
    )

    expect(wrapper.findComponent(OrganizationSelectStub).exists()).toBe(false)
    expect(wrapper.find('[data-testid="q-input"]').exists()).toBe(true)
  })

  it('changes only field widths, retaining the draft, full rows and submit behavior', async () => {
    const code = makeField('code', {}, {
      field_type: SysTableFieldType.VARCHAR, input_type: SysTableFieldInputType.INPUT, form_span: 1,
    })
    const note = makeField('note', {}, {
      field_type: SysTableFieldType.TEXT, input_type: SysTableFieldInputType.TEXTAREA,
    })
    const wrapper = await mountDialog(code)
    expect(wrapper.find('[role="group"]').exists()).toBe(false)
    await wrapper.setProps({ adjustableColumns: true, fields: [code, note] })
    await flushPromises()

    const input = wrapper.getComponent(QInputStub)
    input.vm.$emit('update:modelValue', 'WB-001')
    const choice = (count: number) => wrapper.get(`button[aria-label="每行 ${count} 个字段"]`)
    expect(choice(2).attributes('aria-pressed')).toBe('true')
    for (const [count, classes] of [
      [3, ['col-12', 'col-sm-4']],
      [1, ['col-12']],
      [2, ['col-12', 'col-sm-6']],
    ] as const) {
      await choice(count).trigger('click')
      expect(choice(count).attributes('aria-pressed')).toBe('true')
      const cells = wrapper.findAll('.dynamic-form-section .row > div')
      expect(cells[0]?.classes()).toEqual(classes)
      expect(cells[1]?.classes()).toEqual(['col-12'])
      expect(wrapper.getComponent(QInputStub).vm).toBe(input.vm)
      expect(input.props('modelValue')).toBe('WB-001')
    }
    expect(wrapper.emitted('submit')).toBeUndefined()
    wrapper.getComponent(FormDialogShellStub).vm.$emit('submit')
    await flushPromises()
    expect(wrapper.emitted('submit')?.[0]?.[0]).toMatchObject({ data: { code: 'WB-001' } })
  })

  it.each([
    { id: 0, manual: true, input: '', expected: undefined },
    { id: 0, manual: true, input: 'CUSTOM-1', expected: 'CUSTOM-1' },
    { id: 0, manual: false, input: 'CUSTOM-1', expected: undefined },
    { id: 42, manual: true, input: 'CHANGED', expected: undefined },
  ])('keeps the document number contract for $id / $manual / $input', async ({ id, manual, input, expected }) => {
    const code = makeField('waybill_no', {}, {
      field_type: SysTableFieldType.VARCHAR, input_type: SysTableFieldInputType.INPUT,
      is_null: false, field_length: 64,
    })
    const wrapper = await mountDialog(code, { ...(id && { id }), waybill_no: 'OLD' }, {
      columns: 2, tabs: [], sections: [{ title: '基本信息', field_ids: [1] }],
      numbering: { enabled: true, field_id: 1, prefix: 'YD', date_format: 'day', reset: 'day', digits: 4, allow_manual: manual },
    })
    const control = wrapper.getComponent(QInputStub)
    expect(control.props('modelValue')).toBe(id ? 'OLD' : '')
    if (input) control.vm.$emit('update:modelValue', input)
    await nextTick()
    wrapper.getComponent(FormDialogShellStub).vm.$emit('submit')
    await flushPromises()
    const result = wrapper.emitted('submit')?.[0]?.[0] as { data: Record<string, unknown> }
    if (expected) expect(result.data.waybill_no).toBe(expected)
    else expect(result.data).not.toHaveProperty('waybill_no')
  })

  it('applies sections after field visibility and uses the original detail widths', async () => {
    const code = makeField('waybill_no', {}, {
      id: 11, field_name: '运单号', field_type: SysTableFieldType.VARCHAR,
      input_type: SysTableFieldInputType.INPUT, detail_span: 4, detail_visible: true,
    })
    const item = { ...code, id: 12, field_name: '客户名称', field_code: 'customer', detail_visible: false }
    const onlyDetail = { ...code, id: 13, field_name: '状态', field_code: 'status', is_insert_show: false, is_update_show: false }
    const wrapper = await mountDialog(code)
    await wrapper.setProps({
      fields: [code, item, onlyDetail],
      layout: { columns: 3, tabs: [], sections: [
        { title: '客户信息', field_ids: [12] }, { title: '运单信息', field_ids: [11, 13] },
      ] },
    })
    const titles = () => wrapper.findAll('.layout-heading strong').map(h => h.text())
    expect(titles()).toEqual(['客户信息', '运单信息'])
    expect(wrapper.findAll('.col-sm-4')).toHaveLength(2)
    expect(wrapper.text()).not.toContain('状态')
    await wrapper.get('button[aria-label="客户信息"]').trigger('click')
    expect(wrapper.get<HTMLElement>('[data-form-section="0"] .row').element.style.display).toBe('none')
    expect(wrapper.get<HTMLElement>('[data-form-section="1"] .row').element.style.display).not.toBe('none')
    await wrapper.setProps({ readonly: true, editData: { id: 7 } })
    expect(titles()).toEqual(['运单信息'])
    expect(wrapper.text()).toContain('状态')
    expect(wrapper.get('.dynamic-form-section .row > div').classes()).toEqual(['col-12'])
    wrapper.unmount()
  })

  it('shares a table preference across create and edit, but not other tables or readonly views', async () => {
    const field = makeField('client', {}, {
      field_type: SysTableFieldType.VARCHAR, input_type: SysTableFieldInputType.INPUT,
    })
    const storage = new Map<string, unknown>([['sweet-admin.form-columns.invoice', 9]])
    vi.spyOn(LocalStorage, 'getItem').mockImplementation(key => storage.get(key) ?? null)
    vi.spyOn(LocalStorage, 'set').mockImplementation((key, value) => { storage.set(key, value) })
    const create = await mountDialog(field)
    await create.setProps({ adjustableColumns: true, tableCode: 'waybill' })
    await create.get('button[aria-label="每行 3 个字段"]').trigger('click')
    create.unmount()

    const edit = await mountDialog(field, { id: 7, client: '客户' })
    const selected = () => edit.get('button[aria-pressed=true]').attributes('aria-label')
    await edit.setProps({ adjustableColumns: true, tableCode: 'waybill', embedded: true })
    expect(selected()).toBe('每行 3 个字段')
    await edit.setProps({ tableCode: 'invoice' })
    expect(selected()).toBe('每行 2 个字段')
    await edit.get('button[aria-label="每行 1 个字段"]').trigger('click')
    await edit.setProps({ tableCode: 'waybill', readonly: true })
    expect(edit.find('[role="group"]').exists()).toBe(false)
    expect(edit.get('.dynamic-form-section .row > div').classes()).toContain('col-sm-6')
    await edit.setProps({ readonly: false })
    expect(selected()).toBe('每行 3 个字段')
    await edit.setProps({ tableCode: 'invoice' })
    expect(selected()).toBe('每行 1 个字段')
  })

  it('hides sensitive content again when the edited record changes', async () => {
    const field = makeField(
      'sender_password',
      {},
      {
        field_name: '发件人密码',
        field_type: SysTableFieldType.VARCHAR,
        input_type: SysTableFieldInputType.INPUT,
      },
    )
    const wrapper = await mountDialog(field, { id: 1, sender_password: 'first' })

    expect(wrapper.find('[data-testid="q-input"]').attributes('type')).toBe('password')
    await wrapper.find('[data-testid="password-visibility"]').trigger('click')
    expect(wrapper.find('[data-testid="q-input"]').attributes('type')).toBe('text')

    await wrapper.setProps({ editData: { id: 2, sender_password: 'second' } })
    await nextTick()
    expect(wrapper.find('[data-testid="q-input"]').attributes('type')).toBe('password')
  })

  it('keeps exact decimal input as a string through field control and submit', async () => {
    const wrapper = await mountDialog(
      makeField(
        'amount',
        {},
        {
          field_name: '金额',
          field_type: SysTableFieldType.DECIMAL,
          input_type: SysTableFieldInputType.INPUT_NUMBER,
        },
      ),
    )

    wrapper.findComponent(QInputStub).vm.$emit('update:modelValue', '123456789012345.67')
    await nextTick()
    wrapper.findComponent(FormDialogShellStub).vm.$emit('submit')
    await flushPromises()

    expect(wrapper.emitted('submit')?.at(-1)?.[0]).toMatchObject({
      data: { amount: '123456789012345.67' },
    })
  })

  it('gives selector metadata priority over dictionary and linkage configuration', async () => {
    const wrapper = await mountDialog(
      makeField(
        'employee_id',
        { selector_type: 'employee' },
        {
          dict_code: 'org_employment_status',
          linkage_config: JSON.stringify({
            linkage: {
              enabled: true,
              mode: 'relation',
              tableCode: 'org_employee',
            },
          }),
        },
      ),
    )

    expect(wrapper.findComponent(OrganizationSelectStub).exists()).toBe(true)
    expect(loadDictsMock).not.toHaveBeenCalled()
    expect(postMock).not.toHaveBeenCalled()
  })

  it('normalizes selector values to internal IDs before submit', async () => {
    const wrapper = await mountDialog(makeField('employee_id', { selector_type: 'employee' }), {
      employee_id: 12,
    })
    const selector = wrapper.findComponent(OrganizationSelectStub)

    selector.vm.$emit('update:modelValue', 31)
    await nextTick()
    wrapper.findComponent(FormDialogShellStub).vm.$emit('submit')
    await flushPromises()

    expect(wrapper.emitted('submit')?.at(-1)?.[0]).toMatchObject({
      data: {
        employee_id: 31,
      },
    })
  })

  it('loads the current relation label when the edited value is outside the first page', async () => {
    postMock
      .mockResolvedValueOnce({ data: { data: [], total: 80 } })
      .mockResolvedValueOnce({
        data: { data: [{ value: '9527', label: '华东客户' }], total: 1 },
      })
    await mountDialog(
      makeField('customer_id', {}, {
        linkage_config: JSON.stringify({
          linkage: {
            enabled: true,
            mode: 'relation',
            tableCode: 'customer',
            valueKey: 'id',
            labelKey: 'name',
          },
        }),
      }),
      { customer_id: 9527 },
    )

    expect(postMock).toHaveBeenCalledWith(
      '/admin/runtime/relation-fields/1/options',
      expect.objectContaining({ menu_id: 205, selected_values: ['9527'] }),
      expect.any(Object),
    )
  })

  it('passes multiple, history, disabled and existing values to the selector', async () => {
    const wrapper = await mountDialog(
      makeField('position_id', {
        selector_type: 'position',
        multiple: true,
        include_history: true,
        disabled: true,
      }),
      { position_id: [8, 9] },
    )
    const selector = wrapper.findComponent(OrganizationSelectStub)

    expect(selector.props()).toMatchObject({
      modelValue: [8, 9],
      selectorType: 'position',
      multiple: true,
      includeHistory: true,
      disabled: true,
    })
  })
})

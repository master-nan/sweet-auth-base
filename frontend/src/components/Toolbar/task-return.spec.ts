import { mount, flushPromises } from '@vue/test-utils'
import { defineComponent, h, ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { describe, expect, it, vi } from 'vitest'
import { provideTaskReturn, useLineEdit } from './task-return'
import { invalidateQueue } from '@/api/services/queue-refresh'
import TaskReturnButton from '@/pages/detail/TaskReturnButton.vue'
import Center from './DocumentTaskCenter.vue'

const tasks = vi.hoisted(() => vi.fn())
vi.mock('@/api/services/generalization', () => ({ getDocumentTasks: tasks }))
vi.mock('quasar', () => ({ useQuasar: () => ({ screen: { lt: { sm: false } } }) }))
vi.mock('./ReminderActions.vue', () => ({ default: { template: '<i/>' } }))

const slot = { template: '<div><slot/></div>' }
const stubs = {
  QDialog: { props: ['modelValue'], template: '<div v-if="modelValue"><slot/></div>' },
  QBtn: { props: ['label'], template: '<button>{{label}}</button>' },
  QInput: {
    props: ['modelValue'],
    emits: ['update:modelValue'],
    template:
      '<input :value="modelValue" @input="$emit(\'update:modelValue\',$event.target.value)"/>',
  },
  QPagination: {
    emits: ['update:modelValue'],
    template: '<button class="last" @click="$emit(\'update:modelValue\',3)">3</button>',
  },
  QCard: slot,
  QSpace: true,
  QIcon: true,
  QTabs: true,
  QTab: true,
  QSelect: true,
  QBadge: true,
  QTooltip: true,
  QLinearProgress: true,
}

describe('待办返回', () => {
  it('离开详情或更换会话清除入口；返回时使用原筛选重新查询并修正空页', async () => {
    const router = createRouter({
      history: createMemoryHistory(),
      routes: [
        { name: 'list', path: '/', component: slot },
        { name: 'record_detail', path: '/detail/:source/:table_code/:id', component: slot },
        { name: 'record_form', path: '/form/:mode/:table_code/:id', component: slot },
      ],
    })
    await router.push('/')
    const generation = ref(0)
    let edit: ReturnType<typeof useLineEdit>
    const EditProbe = defineComponent(() => {
      edit = useLineEdit()
      return () => null
    })
    let total = 41
    tasks.mockImplementation(({ page = 1 }) =>
      Promise.resolve({
        page_size: 20,
        total,
        tables: { waybill: '运单' },
        items:
          page > Math.ceil(total / 20)
            ? []
            : [
                {
                  table_code: 'waybill',
                  table_name: '运单',
                  title: 'YD' + page,
                  id: page,
                  status: '已创建',
                  actions: [{ name: '确认发车', via: 'user', to: '已发车' }],
                },
              ],
      }),
    )
    const wrapper = mount(
      defineComponent({
        setup() {
          provideTaskReturn(() => generation.value)
          return () => [
            h(Center),
            h(EditProbe),
            h(TaskReturnButton, { recordId: 3, tableCode: 'waybill', class: 'resume' }),
          ]
        },
      }),
      { global: { plugins: [router], stubs, directives: { closePopup: () => {} } } },
    )
    async function visit() {
      await wrapper.get('[aria-label="我的待办"]').trigger('click')
      await flushPromises()
      await wrapper.get('input').setValue('YD')
      await flushPromises()
      await wrapper.get('.last').trigger('click')
      await flushPromises()
      await wrapper.get('.task button').trigger('click')
      await flushPromises()
      expect(wrapper.get('.resume').text()).toBe('返回待办')
      expect(router.currentRoute.value.fullPath).toBe('/detail/generalization/waybill/3')
    }
    await visit()
    const detail = router.currentRoute.value.fullPath
    const form = '/form/edit/waybill/3'
    edit!.value = { detail, form, relationId: 1 }
    await router.replace(form)
    await router.replace(detail)
    expect(wrapper.get('.resume').text()).toBe('返回待办')
    total = 40
    await wrapper.get('.resume').trigger('click')
    await flushPromises()
    expect(tasks).toHaveBeenLastCalledWith({ page: 2, search: 'YD' })
    expect(wrapper.get('.task').text()).toContain('YD2')
    tasks.mockClear()
    invalidateQueue('receipt')
    await flushPromises()
    expect(tasks).not.toHaveBeenCalled()
    invalidateQueue('document')
    await flushPromises()
    expect(tasks).toHaveBeenCalledWith({ page: 2, search: 'YD' })
    expect(tasks).toHaveBeenCalledWith({ count_only: true })
    await router.push('/')
    expect(wrapper.find('.resume').exists()).toBe(false)
    total = 41
    await visit()
    edit!.value = { detail, form, relationId: 1 }
    await router.replace('/form/edit/waybill/4')
    expect(edit!.value).toBeUndefined()
    expect(wrapper.find('.resume').exists()).toBe(false)
    await visit()
    generation.value++
    await flushPromises()
    expect(wrapper.find('.resume').exists()).toBe(false)
    wrapper.unmount()
  })
})

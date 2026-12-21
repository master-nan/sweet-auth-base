import { inject, provide, shallowRef, watch, type InjectionKey, type ShallowRef } from 'vue'
import { useRoute } from 'vue-router'

interface TaskReturn {
  tab: 'tasks' | 'reminders'
  id: number
  tableCode: string
  resume: () => void
}

const key: InjectionKey<ShallowRef<TaskReturn | undefined>> = Symbol('task-return')
interface LineEdit {
  detail: string
  form: string
  relationId: number
}
const editKey: InjectionKey<ShallowRef<LineEdit | undefined>> = Symbol('line-edit')

// Only the current layout owns this link. Never put filters in a URL or storage.
export function provideTaskReturn(session: () => number) {
  const route = useRoute()
  const target = shallowRef<TaskReturn>()
  const edit = shallowRef<LineEdit>()
  provide(key, target)
  provide(editKey, edit)
  watch(
    [() => route.fullPath, session],
    ([to, user], [from, previousUser]) => {
      // Keep the queue only for the explicit round trip to this record's own form.
      const visit = edit.value
      if (visit && user === previousUser &&
        ((from === visit.detail && to === visit.form) ||
          (from === visit.form && to === visit.detail))) return
      edit.value = undefined
      target.value = undefined
    },
    { flush: 'sync' },
  )
}

export const useTaskReturn = () => inject(key, undefined)
export const useLineEdit = () => inject(editKey, undefined)

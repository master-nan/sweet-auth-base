import { inject, provide, shallowRef, watch, type InjectionKey, type ShallowRef } from 'vue'
import { useRoute } from 'vue-router'

interface TaskReturn {
  tab: 'tasks' | 'reminders'
  id: number
  tableCode: string
  resume: () => void
}

const key: InjectionKey<ShallowRef<TaskReturn | undefined>> = Symbol('task-return')

// Only the current layout owns this link. Never put filters in a URL or storage.
export function provideTaskReturn(session: () => number) {
  const route = useRoute()
  const target = shallowRef<TaskReturn>()
  provide(key, target)
  watch(
    [() => route.fullPath, session],
    () => {
      target.value = undefined
    },
    { flush: 'sync' },
  )
}

export const useTaskReturn = () => inject(key, undefined)

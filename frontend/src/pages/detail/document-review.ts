import { computed, ref, type ComputedRef } from 'vue'
import type { TableField } from '@/api/services/sys-table'
import type { DocumentLine } from './document-lines'
import { visibleTotals, type RuleGroup } from './document-rules'

const pageSize = 10
type View = { query: string; page: number }

// Only the read-only projection is filtered. Rules, readiness and history
// continue to use all authorized lines, including other pages.
export function useDocumentReview<T extends RuleGroup>(
  current: ComputedRef<T | undefined>,
  display: (group: T, field: TableField, row: DocumentLine['data']) => unknown,
) {
  const views = ref<Record<number, View>>({})
  const view = computed(() => views.value[current.value?.relation.id ?? 0])
  const query = computed({
    get: () => view.value?.query ?? '',
    set(value: string | null) {
      if (current.value) views.value[current.value.relation.id] = { query: value ?? '', page: 1 }
    },
  })
  const term = computed(() => query.value.trim().toLowerCase())
  const matches = computed(() => {
    const group = current.value
    if (!group) return []
    const rows = group.lines.map((line, index) => ({ line, number: index + 1 }))
    if (!term.value) return rows
    return rows.filter(({ line }) =>
      group.columns.some((field) =>
        String(display(group, field, line.data)).toLowerCase().includes(term.value),
      ),
    )
  })
  const pages = computed(() => Math.max(1, Math.ceil(matches.value.length / pageSize)))
  const page = computed({
    get: () => Math.min(view.value?.page ?? 1, pages.value),
    set(value: number) {
      if (current.value) views.value[current.value.relation.id] = { query: query.value, page: value }
    },
  })
  const rows = computed(() => matches.value.slice((page.value - 1) * pageSize, page.value * pageSize))
  const matchedTotals = computed(() =>
    current.value && term.value && matches.value.length
      ? visibleTotals({ ...current.value, lines: matches.value.map(({ line }) => line) })
      : undefined,
  )

  function reveal(rowId: string) {
    const find = () => matches.value.findIndex(({ line }) => line.key === rowId)
    let index = find()
    if (index < 0) {
      query.value = ''
      index = find()
    }
    if (index >= 0) page.value = Math.floor(index / pageSize) + 1
  }

  return {
    query, rows, pages, page, matchedTotals, reveal,
    count: computed(() => matches.value.length),
    reset: () => { views.value = {} },
  }
}

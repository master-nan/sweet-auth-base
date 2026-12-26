import { computed, ref, type ComputedRef } from 'vue'
import type { TableField } from '@/api/services/sys-table'
import type { DocumentLine } from './document-lines'
import { visibleTotals, type RuleGroup } from './document-rules'

export const pageSize = 10
type View = { query: string; page: number }

// loadedPage = 0 means all rows of this tab are available for display-value search.
export function useDocumentReview<T extends RuleGroup & { loadedPage?: number }>(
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
    const offset = group.loadedPage ? (group.loadedPage - 1) * pageSize : 0
    const rows = group.lines.map((line, index) => ({ line, number: offset + index + 1 }))
    if (!term.value) return rows
    return rows.filter(({ line }) =>
      group.columns.some((field) =>
        String(display(group, field, line.data)).toLowerCase().includes(term.value),
      ),
    )
  })
  const count = computed(() => term.value ? matches.value.length : current.value?.summary?.count ?? current.value?.lines.length ?? 0)
  const pages = computed(() => Math.max(1, Math.ceil(count.value / pageSize)))
  const page = computed({
    get: () => Math.min(view.value?.page ?? 1, pages.value),
    set(value: number) {
      if (current.value) views.value[current.value.relation.id] = { query: query.value, page: value }
    },
  })
  const rows = computed(() => {
    if (current.value?.loadedPage) return matches.value
    const start = (page.value - 1) * pageSize
    if (term.value) return matches.value.slice(start, start + pageSize)
    return (current.value?.lines ?? []).slice(start, start + pageSize)
      .map((line, index) => ({ line, number: start + index + 1 }))
  })
  const matchedTotals = computed(() =>
    current.value && term.value && matches.value.length
      ? visibleTotals(current.value, matches.value.map(({ line }) => line))
      : undefined,
  )

  function reveal(rowId: string, position?: number) {
    if (current.value?.loadedPage !== 0) {
      query.value = ''
      const number = matches.value.find(({ line }) => line.key === rowId)?.number ?? position
      if (number) page.value = Math.ceil(number / pageSize)
      return
    }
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
    count, searching: computed(() => !!term.value),
    reset: () => { views.value = {} },
  }
}

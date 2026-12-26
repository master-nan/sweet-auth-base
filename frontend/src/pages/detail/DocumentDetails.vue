<template>
  <section v-if="tabs.length" ref="host" class="document-details" :class="{ 'is-readonly': readonly }" :aria-label="t('document.details')">
    <div v-if="headerTotals.length" class="rule-summary" aria-live="polite">
      <span v-for="item in headerTotals" :key="item.name">{{ item.name }} <b>{{ item.value }}</b></span>
    </div>
    <header class="document-heading">
      <h3><q-icon name="table_rows" />{{ t('document.details') }}</h3>
      <q-input
        v-if="readonly && activeGroup && lineCount(activeGroup) > 1"
        v-model="query"
        class="line-search"
        outlined dense clearable
        :placeholder="t('document.searchLines', { tab: activeGroup.relation.document_tab })"
        :aria-label="t('document.searchLines', { tab: activeGroup.relation.document_tab })"
      >
        <template #prepend><q-icon name="search" size="18px" /></template>
      </q-input>
      <span v-if="activeGroup?.locks.length" class="text-caption text-warning"><q-icon name="lock_outline" /> {{ activeGroup.locks.map(r => r.name).join(' / ') }}</span>
      <q-btn
        v-if="ready && !readonly && activeGroup?.create"
        type="button" outline dense no-caps color="primary" icon="add"
        :label="t('document.newRow')" @click="addLine(activeGroup)"
      />
    </header>
    <q-banner v-if="failure" dense class="text-negative">
      {{ failure }}
      <q-btn flat dense icon="refresh" :aria-label="t('ui.refresh')" @click="reload++" />
    </q-banner>
    <q-linear-progress v-else-if="!ready" indeterminate />
    <template v-else>
      <q-tabs
        v-model="active"
        class="document-tabs"
        dense
        inline-label
        no-caps
        align="left"
        active-color="primary"
        indicator-color="primary"
        mobile-arrows
      >
        <q-tab
          v-for="group in groups"
          :key="group.relation.id"
          :name="group.relation.id"
          :label="group.relation.document_tab"
          :aria-label="group.relation.document_tab"
        ><q-badge class="tab-count">{{ lineCount(group) }}</q-badge></q-tab>
      </q-tabs>
      <section
        v-for="group in renderedSections"
        :key="group.relation.id"
        class="document-section"
        :data-relation-id="group.relation.id"
        data-document-section
        @document-invalid="active = group.relation.id"
      >
        <q-linear-progress v-if="loadingPage" indeterminate />
        <q-banner v-else-if="pageError" dense class="text-negative">
          {{ pageError }}
          <q-btn flat dense icon="refresh" :aria-label="t('ui.refresh')" @click="reload++" />
        </q-banner>
        <q-markup-table v-else flat square dense separator="horizontal" class="document-scroll" :aria-label="group.relation.document_tab">
            <thead>
              <tr>
                <th scope="col" class="line-number">#</th>
                <th v-for="field in group.columns" :key="field.field_code" scope="col" :class="{ numeric: isNumeric(field) }">
                  <span v-if="!field.is_null && group.scenes.some(s => fieldAccess(field, s) === 'editable')" aria-hidden="true" class="text-negative">*</span>
                  {{ field.field_name }}
                </th>
                <th
                  v-if="!readonly && (group.create || group.remove)"
                  scope="col"
                  class="line-action"
                >
                  {{ t('ui.actions') }}
                </th>
              </tr>
            </thead>
            <tbody>
              <tr v-if="!group.lines.length || (readonly && !count)">
                <td :colspan="group.columns.length + 1 + Number(!readonly && (group.create || group.remove))" class="document-empty">
                  {{ group.lines.length ? t('document.noMatch') : t('document.empty') }}
                </td>
              </tr>
              <template v-if="readonly">
                <tr v-for="{ line, number } in rows" :key="line.key" tabindex="-1" :data-line-id="line.data.id">
                  <td class="line-number">
                    <q-btn
                      v-if="showHistory && visibleRowIds?.get(group.relation.id)?.has(line.key)"
                      flat dense no-caps type="button" class="line-history" icon-right="history"
                      :label="number"
                      :aria-label="t('history.rowAction', { number, tab: group.relation.document_tab })"
                      @click="emit('history', { relationId: group.relation.id, rowId: line.key, tab: group.relation.document_tab || group.code, number })"
                    >
                      <q-tooltip>{{ t('history.rowAction', { number, tab: group.relation.document_tab }) }}</q-tooltip>
                    </q-btn>
                    <template v-else>{{ number }}</template>
                  </td>
                  <td v-for="field in group.columns" :key="field.field_code" :class="{ numeric: isNumeric(field) }">
                    {{ display(group, field, line.data) }}
                  </td>
                </tr>
              </template>
              <template v-else>
                <dynamic-form-dialog
                  v-for="{ line, number } in rows"
                  :key="line.key"
                  :inline-row="line.data"
                  :fields="group.columns"
                  :inline-scene="line.data.id ? persistedScene(group) : 'insert'"
                  :table-code="group.code"
                  :menu-id="group.menuId"
                  :model-value="true"
                  :readonly="line.data.id ? !group.update : !group.create"
                >
                  <template #line-number
                    ><td class="line-number">{{ number }}</td></template
                  >
                  <template #line-value="{ field }">{{
                    display(group, field, line.data)
                  }}</template>
                  <template #line-actions
                    ><td v-if="group.create || group.remove" class="line-action">
                      <q-btn
                        v-if="line.data.id ? group.remove : group.create"
                        type="button"
                        flat
                        round
                        dense
                        icon="delete_outline"
                        color="negative"
                        :aria-label="t('document.delRow')"
                        @click="group.lines.splice(number - 1, 1)"
                        ><q-tooltip>{{ t('document.delRow') }}</q-tooltip></q-btn
                      >
                    </td></template
                  >
                </dynamic-form-dialog>
              </template>
            </tbody>
          <tfoot v-if="active === group.relation.id && subtotal" class="document-totals">
            <tr v-for="total in totals" :key="total.label" :class="{ 'match-total': total.matched }">
              <th scope="row" class="line-number">{{ total.label }}</th>
              <td v-for="field in group.columns" :key="field.field_code" class="numeric">
                <span v-if="field.field_code === total.qtyColumn">{{ t('document.qtyTotal') }} <b>{{ total.quantity }}</b></span>
                <span v-if="field.field_code === total.amountColumn">{{ t('document.amountTotal') }} <b>{{ total.amount }}</b></span>
              </td>
              <td v-if="!readonly && (group.create || group.remove)" class="line-action" />
            </tr>
          </tfoot>
        </q-markup-table>
        <div v-if="!pageError && pages > 1" class="line-pager">
          <q-pagination v-model="page" :max="pages" :max-pages="5" direction-links color="primary" />
        </div>
      </section>
      <div v-if="footerTotals.length" class="rule-summary" aria-live="polite">
        <span v-for="item in footerTotals" :key="item.name">{{ item.name }} <b>{{ item.value }}</b></span>
      </div>
      <div v-for="message in result.errors" :key="message" role="alert" class="q-pa-sm text-negative">{{ message }}</div>
      <div v-for="message in result.warnings" :key="message" class="q-pa-sm text-warning">{{ message }}</div>
    </template>
  </section>
</template>

<script setup lang="ts">
import { computed, nextTick, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGeneralizationApi, type DocumentSummary } from '@/api/services/generalization'
import { useTableApi, type FormLayout, type TableField, type TableRelation } from '@/api/services/sys-table'
import DynamicFormDialog from '@/components/FormDialog/DynamicFormDialog.vue'
import { buildFieldRules } from '@/components/FormDialog/field-rules'
import { useUserStore } from '@/stores/user'
import { useDictStore } from '@/stores/dict'
import { findMenuByTableCode } from '@/utils/menu-context'
import { SysTableFieldType } from '@/types/enum'
import { hasButtonActionCapability } from '@/utils/menu-button'
import { defaultValueForField } from '@/utils/field-metadata'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
import { buildColumnFormat, hydrateRelationLookups } from '@/utils/column-format'
import {
  documentRelations,
  documentFields,
  draftLines,
  lineChanges,
  type LineDraft,
  type HistoryLine,
} from './document-lines'
import { activeLocks, applyLineDefaults, runDocumentRules, visibleTotals, type FieldOptions } from './document-rules'
import { compareLines } from './revision'
import { pageSize, useDocumentReview } from './document-review'

const emit = defineEmits<{ history: [line: HistoryLine] }>()
const props = defineProps<{
  showHistory?: boolean
  masterData?: Record<string, unknown>
  original?: Record<string, unknown>
  masterFields?: TableField[]
  fieldOptions?: FieldOptions
  layout?: FormLayout | undefined
  relations: TableRelation[]
  tableCode: string
  masterId: number
  menuId: number
  readonly?: boolean
  initialRelation?: number | undefined
}>()
const { t } = useI18n()
const user = useUserStore(),
  dict = useDictStore(),
  api = useGeneralizationApi(),
  meta = useTableApi()
const tabs = computed(() =>
  documentRelations(props.relations, props.layout).flatMap((relation) => {
    const code = relation.related_table_code || ''
    const menu = findMenuByTableCode(user.menus, code)
    const can = (action: string) => hasButtonActionCapability(menu?.menu_buttons || [], action)
    if (
      !menu ||
      !(props.masterId || props.readonly ? can('detail') || can('update') : can('create'))
    )
      return []
    return [
      {
        relation,
        code,
        menuId: menu.id,
        create: can('create'),
        update: can('update'),
        remove: can('delete'),
      },
    ]
  }),
)
type Group = (typeof tabs.value)[number] &
  LineDraft & {
    fields: TableField[]
    formats: Record<string, ReturnType<typeof buildColumnFormat>>
    hasInsertField: boolean
    summary: DocumentSummary | undefined
    loadedPage: number
  }
const lineCount = (group: Group) => group.summary?.count ?? group.lines.length
const groups = ref<Group[]>([]),
  active = ref(0),
  ready = ref(false),
  failure = ref(''),
  reload = ref(0)
let nextKey = 0
let pendingRow: { relation: number; rowId: string } | undefined
const host = ref<HTMLElement>()
const persistedScene = (group: { update: boolean }): 'detail' | 'update' =>
  props.readonly || !group.update ? 'detail' : 'update'
const scene = computed<FieldScene>(() => props.readonly ? 'detail' : props.masterId ? 'update' : 'insert')
const rules = computed(() => props.layout?.rules ?? [])
const sections = computed(() => groups.value.map(group => {
  const existing = persistedScene(group)
  const scenes = new Set<FieldScene>(group.lines.map(line => line.data.id ? existing : 'insert'))
  if (!scenes.size) scenes.add(!props.readonly && group.create ? 'insert' : existing)
  const modes = [...scenes]
  const locks = activeLocks(rules.value, group.relation.id, props.masterFields ?? [], props.masterData ?? {}, props.original ?? {}, scene.value)
  const columns = group.fields.filter(f => modes.some(s => fieldAccess(f, s) !== 'hidden')).map(f =>
    locks.some(r => !r.field_id || r.field_id === f.id)
      ? { ...f, is_insert_readonly: true, is_update_readonly: true } : f)
  return { ...group, scenes: modes, columns, locks, create: group.create && !locks.length, remove: group.remove && !locks.length }
}))
const groupTotals = computed(() => new Map(sections.value.map(group => [group.relation.id, visibleTotals(group)])))
const result = computed(() => runDocumentRules(rules.value, sections.value, scene.value, groupTotals.value))
const headerTotals = computed(() => result.value.summaries.filter(t => t.position === 'header'))
const footerTotals = computed(() => result.value.summaries.filter(t => t.position === 'footer'))
const activeGroup = computed(() => sections.value.find(g => g.relation.id === active.value))
const renderedSections = computed(() => activeGroup.value ? [activeGroup.value] : [])
const { query, rows, count, page, pages, matchedTotals, reset, reveal, searching } = useDocumentReview(activeGroup, display)
const subtotal = computed(() => groupTotals.value.get(active.value))
const totals = computed(() => {
  if (!activeGroup.value || !subtotal.value) return []
  const all = { ...subtotal.value, matched: false, label: t('document.lines', { count: lineCount(activeGroup.value) }) }
  if (!matchedTotals.value) return [all]
  return [
    { ...matchedTotals.value, matched: true, label: t('document.matchCount', { count: count.value }) },
    { ...all, label: t('document.allCount', { count: lineCount(activeGroup.value) }) },
  ]
})
watch(
  [tabs, () => props.tableCode, () => props.masterId, () => props.menuId, reload, () => props.readonly],
  async ([items, code, id, menuId], _, onCleanup) => {
    let stale = false
    onCleanup(() => {
      stale = true
    })
    ready.value = false
    pendingRow = undefined
    reset()
    failure.value = ''
    groups.value = []
    try {
      const result = await Promise.all(
        items.map(async (item) => {
          const [schema, records, summary] = await Promise.all([
            meta.queryRuntimeTableByCode(item.code),
            id && !props.readonly ? api.getDocumentRows(code, id, item.relation.id, menuId, persistedScene(item)) : null,
            id && props.readonly ? api.getDocumentSummary(code, id, item.relation.id, menuId) : null,
          ])
          if (
            !schema.success ||
            !schema.data ||
            (records && (!records.success || !Array.isArray(records.data))) ||
            (summary && (!summary.success || !summary.data || !Number.isSafeInteger(summary.data.count) || summary.data.count < 0))
          )
            throw new Error(summary?.message || records?.message || schema.message || t('document.failed'))
          const scenes: FieldScene[] = []
          if (!props.readonly && item.create) scenes.push('insert')
          if (id || props.readonly) scenes.push(persistedScene(item))
          const fields = documentFields(schema.data.table_fields, item.relation, scenes, props.layout)
          const hasInsertField = !!props.readonly && item.create &&
            documentFields(schema.data.table_fields, item.relation, ['insert'], props.layout)
              .some(f => fieldAccess(f, 'insert') === 'editable')
          const rows = records?.data || []
          const dicts = [...new Set(fields.map((f) => f.dict_code).filter(Boolean))]
          if (dicts.length) await dict.loadDicts(dicts)
          const formats = props.readonly ? {} : await formatsFor(fields, rows, item.menuId, persistedScene(item))
          return { ...item, fields, formats, hasInsertField, ...draftLines(rows),
            summary: summary?.data, loadedPage: props.readonly ? -1 : 0 }
        }),
      )
      if (stale) return
      groups.value = result
      active.value = result[0]?.relation.id || 0
      ready.value = true
      if (props.initialRelation) locate(props.initialRelation)
    } catch (err) {
      if (!stale) failure.value = err instanceof Error ? err.message : t('document.failed')
    }
  },
  { immediate: true },
)

async function formatsFor(fields: TableField[], data: Record<string, any>[], menuId: number, scene: FieldScene) {
  const relationLookups = await hydrateRelationLookups(
    fields.filter(f => fieldAccess(f, scene) !== 'hidden'), data, {}, menuId,
  )
  return Object.fromEntries(fields.map(field => [
    field.field_code, buildColumnFormat(field, { getDictLabel: dict.getDictLabel, relationLookups }),
  ]))
}

const loadingPage = ref(false)
const pageError = ref('')
const selected = computed(() => ready.value && props.readonly
  ? groups.value.find(g => g.relation.id === active.value) : undefined)
watch([selected, page, searching], async ([group, number, search], _, onCleanup) => {
  let stale = false
  onCleanup(() => { stale = true })
  pageError.value = ''
  loadingPage.value = false
  if (!group?.summary?.count) return
  // Display-value search includes dictionary and relation captions, not raw codes.
  // Load only the requested tab in full when a cross-page search actually starts.
  if (group.loadedPage === 0 || (!search && group.loadedPage === number)) return
  loadingPage.value = true
  try {
    const result = await api.getDocumentRows(props.tableCode, props.masterId, group.relation.id, props.menuId, 'detail', search ? undefined : number)
    if (stale) return
    if (!result.success || !Array.isArray(result.data)) throw new Error(result.message || t('document.failed'))
    const expected = search ? group.summary.count : Math.min(pageSize, group.summary.count - (number - 1) * pageSize)
    if (result.data.length !== expected) throw new Error(t('document.refreshLines'))
    const formats = await formatsFor(group.fields, result.data, group.menuId, 'detail')
    if (stale) return
    group.formats = formats
    group.lines = result.data.map(data => ({ key: String(data.id), data }))
    group.loadedPage = search || group.summary.count <= pageSize ? 0 : number
  } catch (err) {
    if (!stale) pageError.value = err instanceof Error ? err.message : t('document.failed')
  } finally {
    if (!stale) loadingPage.value = false
  }
})

const isNumeric = (field: TableField) =>
  [SysTableFieldType.INT, SysTableFieldType.SMALLINT, SysTableFieldType.BIGINT, SysTableFieldType.DECIMAL].includes(field.field_type)
function addLine(group: Group) {
  const data = Object.fromEntries(
      group.fields
        .filter((f) => f.is_insert_show)
        .map((f) => [f.field_code, defaultValueForField(f)]),
    )
  applyLineDefaults(rules.value, group.relation.id, group.fields, props.masterFields ?? [], props.masterData ?? {}, data, scene.value, props.fieldOptions ?? {})
  group.lines.push({ key: 'new-' + ++nextKey, data })
  page.value = Math.ceil(group.lines.length / pageSize)
  void nextTick(() => host.value?.querySelector<HTMLElement>(
    '[data-relation-id="' + group.relation.id + '"] tbody tr:last-child td[data-field] :is(input:not([type=hidden]):not([readonly]):not([disabled]), textarea:not([readonly]), [role=combobox])',
  )?.focus())
}
function display(group: Group, field: TableField, data: Record<string, any>) {
  const format = group.formats[field.field_code]
  const value = data[field.field_code]
  return format ? format(value, data) : (value ?? '')
}
// Unmounted pages have no QForm children. Apply exactly the same field rules to the draft.
function validateDraft() {
  for (const group of sections.value) {
    const checks = group.columns.map(field => ({ field, rules: buildFieldRules(field, t) }))
    for (const [index, line] of group.lines.entries()) {
      const mode = line.data.id ? persistedScene(group) : 'insert'
      for (const { field, rules } of checks) {
        if (fieldAccess(field, mode) !== 'editable') continue
        for (const check of rules) {
          const message = check(line.data[field.field_code])
          if (message === true) continue
          active.value = group.relation.id
          query.value = ''
          page.value = Math.floor(index / pageSize) + 1
          void nextTick(() => {
            const row = host.value?.querySelectorAll('tbody tr')[index % pageSize]
            const cell = Array.from(row?.querySelectorAll<HTMLElement>('td[data-field]') ?? [])
              .find(td => td.dataset.field === field.field_code)
            cell?.scrollIntoView?.({ block: 'center', inline: 'nearest' })
            cell?.querySelector<HTMLElement>('input:not([type=hidden]), textarea, [role=combobox]')?.focus()
          })
          throw new Error(t('document.invalidLine', {
            tab: group.relation.document_tab, number: index + 1, message,
          }))
        }
      }
    }
  }
}
function changes() {
  if (props.readonly) return []
  if (!ready.value || failure.value) throw new Error(failure.value || t('document.notReady'))
  validateDraft()
  if (result.value.errors.length) throw new Error(result.value.errors[0])
  const changes = groups.value
    .map((g) =>
      lineChanges(
        g.relation.id,
        g,
        g.fields.filter((f) => g.create && fieldAccess(f, 'insert') === 'editable').map((f) => f.field_code),
        g.fields.filter((f) => g.update && fieldAccess(f, 'update') === 'editable').map((f) => f.field_code),
      ),
    )
    .filter((c) => c.added.length || c.updated.length || c.deleted.length)
  for (const change of changes) {
    const group = sections.value.find(g => g.relation.id === change.relation_id)!
    for (const lock of group.locks) {
      const code = group.fields.find(f => f.id === lock.field_id)?.field_code
      if (!code || change.added.length || change.deleted.length || change.updated.some(u => Object.hasOwn(u.data, code))) {
        throw new Error(lock.name + '：' + t('rules.pendingLock'))
      }
    }
  }
  return changes
}
async function compareLatest() {
  const rows = await Promise.all(groups.value.map(async group => {
    const scene = persistedScene(group)
    const latest = await api.getDocumentRows(props.tableCode, props.masterId, group.relation.id, props.menuId, scene)
    return compareLines(group.relation.document_tab || group.code, group.fields, group, latest.data, scene)
  }))
  return rows.flat()
}
// Readiness only describes tabs the current user has actually loaded.
const visibleLines = computed(() => ready.value ? new Map(groups.value.map(group =>
  [group.relation.id, { tab: group.relation.document_tab || '', count: lineCount(group) }] as const)) : undefined)
const visibleRowIds = computed(() => {
  if (!ready.value || !props.readonly) return
  return new Map(groups.value.map(({ relation, lines }) => [
    relation.id,
    new Set(lines.flatMap(({ data }) => {
      const id = data.id
      if (typeof id === 'number' && !Number.isSafeInteger(id)) return []
      return /^[1-9][0-9]*$/.test(String(id)) ? [String(id)] : []
    })),
  ] as const))
})
function locate(id: number, rowId?: string, position?: number) {
  if (!visibleLines.value?.has(id)) return
  if (rowId !== undefined && !visibleRowIds.value?.get(id)?.has(rowId) &&
    !(position && position > 0 && position <= visibleLines.value.get(id)!.count && /^[1-9][0-9]*$/.test(rowId))) return
  active.value = id
  pendingRow = rowId ? { relation: id, rowId } : undefined
  if (rowId !== undefined) reveal(rowId, position)
  void nextTick(() => {
    if (active.value !== id) return
    if (rowId !== undefined) {
      focusPending()
      return
    }
    host.value?.querySelector<HTMLElement>('.document-tabs [aria-selected="true"]')?.focus({ preventScroll: true })
    host.value?.scrollIntoView?.({ block: 'start', behavior: 'smooth' })
  })
}
function focusPending() {
  if (!pendingRow || loadingPage.value) return
  const { relation, rowId: id } = pendingRow
  pendingRow = undefined
  if (active.value !== relation || !visibleRowIds.value?.get(relation)?.has(id)) return
  const row = host.value?.querySelector<HTMLElement>(`tr[data-line-id="${id}"]`)
  row?.focus({ preventScroll: true })
  row?.scrollIntoView?.({ block: 'center', inline: 'nearest', behavior: 'smooth' })
}
watch(loadingPage, focusPending, { flush: 'post' })
const fillable = computed(() => {
  const ids = new Set<number>()
  if (!ready.value || !props.readonly || !props.masterData || !props.masterFields) return ids
  for (const group of groups.value) {
    if (lineCount(group) || !group.hasInsertField) continue
    const id = group.relation.id
    if (!activeLocks(rules.value, id, props.masterFields, props.masterData, props.masterData, 'update').length)
      ids.add(id)
  }
  return ids
})
defineExpose({ changes, compareLatest, warnings: () => result.value.warnings, visibleLines, visibleRowIds, locate, failure, fillable })
</script>

<style scoped lang="scss">
.rule-summary {
  display: flex;
  justify-content: flex-end;
  align-items: center;
  flex-wrap: wrap;
  gap: 8px 22px;
  padding: 12px 20px;
  background: var(--app-surface-muted);
  border-block: 1px solid var(--app-border);
  font-variant-numeric: tabular-nums;
  b { margin-inline-start: 8px; color: var(--q-primary); font-size: 16px; }
}
.document-details {
  min-width: 0;
  padding: 0 var(--document-gutter, 16px) 20px;
  background: var(--app-surface);
  border-top: 8px solid var(--app-surface-muted);
  box-shadow: inset 0 1px var(--app-border);
  color: var(--app-text-strong);
}
.document-details.is-readonly:not(:has(.line-pager)) {
  padding-bottom: 68px;
}
.document-heading {
  min-height: 52px;
  padding-block: 8px;
  display: flex;
  align-items: center;
  justify-content: space-between;
  gap: 12px;
}
.document-heading h3 {
  display: flex;
  align-items: center;
  gap: 8px;
  margin: 0;
  font-size: 15px;
  line-height: 1.4;
  font-weight: 650;
}
.document-heading h3 .q-icon {
  color: var(--q-primary);
  font-size: 18px;
}
.document-heading .q-btn {
  padding-inline: 9px;
}
.line-search {
  width: min(270px, 62%);
  min-width: 0;
  :deep(.q-field__control), :deep(.q-field__marginal) { height: 34px; }
}
.line-pager {
  display: flex;
  justify-content: flex-end;
  padding-inline-end: 48px;
  margin-top: 10px;
}
.document-totals .match-total :is(th, td) {
  background: var(--app-primary-soft);
  color: var(--q-primary);
}
.document-tabs {
  min-width: 0;
  border-bottom: 1px solid var(--app-border);
  margin-bottom: 10px;
}
.document-tabs :deep(.q-tab__label) {
  font-size: 13px;
}
.tab-count {
  margin-inline-start: 6px;
  min-width: 18px;
  justify-content: center;
  font-variant-numeric: tabular-nums;
  background: var(--app-surface-muted);
  color: var(--app-text-muted);
}
.document-scroll {
  overflow-x: auto;
  border: 1px solid var(--app-border);
  border-radius: 4px;
  box-shadow: none;
}
.document-scroll tr[data-line-id]:focus {
  outline: 2px solid var(--q-primary);
  outline-offset: -2px;
  td { background-color: var(--app-primary-soft); }
}
.document-scroll :deep(table) {
  border-collapse: collapse;
  width: 100%;
  font-size: 13px;
  font-variant-numeric: tabular-nums;
}
.document-scroll :deep(:is(th, td)) {
  text-align: start;
  padding: 4px 10px;
  border-color: var(--app-border);
  vertical-align: middle;
}
.document-scroll thead th {
  white-space: nowrap;
  font-weight: 600;
  height: 36px;
  color: var(--app-text-muted);
  background: var(--app-surface-muted);
}
.document-scroll :deep(td:not(.line-number, .line-action, .document-empty)) {
  min-width: 112px;
  height: 40px;
  overflow-wrap: anywhere;
  white-space: normal;
}
.document-scroll :deep(:is(.line-number, .line-action)) {
  width: 54px;
  white-space: nowrap;
  text-align: center;
  color: var(--app-text-muted);
}
.document-scroll :deep(td.document-empty) {
  text-align: center;
  padding: 24px;
  color: var(--app-text-muted);
}
.line-history {
  min-width: 44px;
  width: max-content;
  :deep(.q-btn__content) { flex-wrap: nowrap; }
  font-size: 13px;
  color: var(--app-text-strong);
  :deep(.q-icon) { margin-inline-start: 4px; font-size: 16px; color: var(--q-primary); }
}
.document-scroll :deep(.numeric),
.document-scroll :deep(.number-input-field input) {
  text-align: end;
}
.document-scroll :deep(.line-readonly) { color: var(--app-text-strong); }
.document-scroll :deep(.q-field__control) { padding-inline: 4px; }
.document-scroll :deep(.q-field--with-bottom:not(.q-field--error):not(:has(.q-field__messages > div))) { padding-bottom: 0; }
.document-scroll :deep(.q-field--dense:not(.q-textarea) .q-field__control),
.document-scroll :deep(.q-field--dense:not(.q-textarea) .q-field__marginal) {
  min-height: 32px;
  height: 32px;
}
.document-scroll :deep(.q-field--outlined:not(.q-field--focused, .q-field--error) .q-field__control::before) {
  border-color: transparent;
}
.document-scroll :deep(.q-field--outlined:not(.q-field--focused, .q-field--error):hover .q-field__control::before) {
  border-color: var(--app-border);
}
.document-totals :is(td, th) {
  border-top: 1px solid var(--app-border);
  border-bottom: 0;
  background: var(--app-surface-muted);
  color: var(--app-text-muted);
  font-weight: 400;
  font-size: 12px;
  font-variant-numeric: tabular-nums;
}
.document-totals span { display: block; white-space: nowrap; }
.document-totals b {
  margin-inline-start: 4px;
  color: var(--app-text-strong);
}
@media (max-width: 600px) {
  .document-tabs :deep(.q-tab) { padding-inline: 8px; }
  .line-pager {
    justify-content: center;
    padding-inline-end: 42px;
    :deep(.q-pagination__content) { flex-wrap: wrap; justify-content: center; }
  }
  .document-scroll :deep(td:not(.line-number, .line-action, .document-empty)) {
    min-width: 100px;
  }
  .is-readonly .document-scroll {
    :deep(:is(th, td)) { padding-inline: 4px; }
    :deep(tbody td) { font-size: 12px; text-wrap: balance; }
    :deep(.line-number) { width: 32px; }
    :deep(td:not(.line-number, .document-empty)) { min-width: 80px; }
  }
}
@media (pointer: coarse) {
  .line-history { min-height: 44px; }
  .document-heading .q-btn, .document-scroll :deep(.line-action .q-btn),
  .document-tabs :deep(.q-tab) { min-width: 44px; min-height: 44px; }
}
</style>

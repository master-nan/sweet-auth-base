<template>
  <q-btn
    outline
    no-caps
    type="button"
    color="primary"
    icon="history"
    :label="t('history.title')"
    @click="show()"
  />
  <q-dialog v-model="open" position="right" :aria-label="t('history.title')" @hide="afterHide">
    <q-card flat square class="history-panel">
      <header>
        <q-icon name="history" size="23px" color="primary" />
        <h2>{{ t('history.title') }}</h2>
        <span class="record-id">#{{ masterId }}</span>
        <q-space />
        <q-btn
          flat
          round
          dense
          icon="refresh"
          :disable="loading"
          :aria-label="t('ui.refresh')"
          @click="load()"
        >
          <q-tooltip>{{ t('ui.refresh') }}</q-tooltip>
        </q-btn>
        <q-btn
          flat
          round
          dense
          icon="close"
          :aria-label="t('history.close')"
          @click="open = false"
        />
      </header>
      <div v-if="line" class="history-scope">
        <strong>{{ t('history.rowScope', { tab: line.tab, number: line.number }) }}</strong>
        <q-btn flat dense no-caps color="primary" icon="list" :label="t('history.whole')" @click="show()" />
      </div>
      <div class="history-scroll" :aria-busy="loading">
        <details v-for="(event, i) in events" :key="event.id" :open="i === 0" class="event">
          <summary>
            <q-icon class="marker" :name="event.created ? 'add' : 'edit'" />
            <div class="event-info">
              <div>
                <strong>{{ event.actor }}</strong>
                {{ event.changes[0]?.transition || (event.created ? t('history.created') : t('history.edited')) }}
              </div>
              <time>{{ event.time }}</time>
            </div>
            <span class="event-count">{{ t('history.count', { n: event.changes.length }) }}</span>
            <q-icon class="arrow" name="expand_more" size="20px" />
          </summary>
          <table class="diff">
            <thead>
              <tr>
                <th scope="col">{{ t('history.field') }}</th>
                <th scope="col">{{ t('history.before') }}</th>
                <th scope="col">{{ t('history.after') }}</th>
              </tr>
            </thead>
            <tbody v-for="(row, index) in event.changes" :key="index">
              <tr>
                <th colspan="3" scope="rowgroup">
                  <div class="row-title">
                    <span :class="['action', row.action]">{{ t('history.' + row.action) }}</span>
                    <strong>{{ row.tab || t('history.master') }}</strong>
                    <span v-if="row.label">{{ row.label }}</span>
                    <span v-if="row.tab" class="record-id">#{{ row.row_id }}</span>
                    <q-btn
                      v-if="row.relation_id && row.action !== 'delete' && canLocate(row.relation_id, row.row_id, row.position)"
                      flat
                      dense
                      no-caps
                      color="primary"
                      icon="my_location"
                      :label="t('history.locate')"
                      @click="locate(row.relation_id, row.row_id, row.position)"
                    />
                  </div>
                </th>
              </tr>
              <tr v-for="(field, n) in row.fields" :key="n">
                <th scope="row">{{ field.name }}</th>
                <td v-for="side in sides" :key="side">
                  <span
                    v-if="
                      (side === 'before' && row.action === 'create') ||
                      (side === 'after' && row.action === 'delete')
                    "
                    class="missing"
                    >&ndash;</span
                  >
                  <span v-else-if="field[side] === null" class="missing">{{
                    t('history.unset')
                  }}</span>
                  <span v-else-if="field[side] === ''" class="missing">{{
                    t('history.blank')
                  }}</span>
                  <span v-else class="value">{{ field[side] }}</span>
                </td>
              </tr>
            </tbody>
          </table>
        </details>
        <div class="history-status" role="status">
          <q-spinner v-if="loading" size="24px" color="primary" />
          <template v-else-if="failed">
            {{ t('history.failed') }}
            <q-btn
              flat
              no-caps
              icon="refresh"
              color="primary"
              :label="t('history.retry')"
              @click="load(next)"
            />
          </template>
          <q-btn
            v-else-if="next"
            flat
            no-caps
            icon="expand_more"
            color="primary"
            :label="line && !events.length ? t('history.searchEarlier') : t('history.earlier')"
            @click="load(next)"
          />
          <template v-else-if="!events.length">{{ line ? t('history.noLineChanges') : t('history.empty') }}</template>
        </div>
      </div>
    </q-card>
  </q-dialog>
</template>

<script setup lang="ts">
import { onBeforeUnmount, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useGeneralizationApi, type DocumentHistoryEvent } from '@/api/services/generalization'
import type { HistoryLine } from './document-lines'

const props = defineProps<{
  tableCode: string
  masterId: number
  menuId?: number
  rows?: ReadonlyMap<number, ReadonlySet<string>> | undefined
  lines?: ReadonlyMap<number, { count: number }> | undefined
}>()
const emit = defineEmits<{ locate: [relation: number, id: string, position?: number] }>()
const { t } = useI18n()
const api = useGeneralizationApi()
const sides = ['before', 'after'] as const
const open = ref(false)
const line = ref<HistoryLine>()
const events = ref<DocumentHistoryEvent[]>([])
const loading = ref(false)
const failed = ref(false)
const next = ref<string>()
let request = 0
let target: { relation: number; id: string; position: number | undefined } | undefined

function show(scope?: HistoryLine) {
  if (scope && !props.rows?.get(scope.relationId)?.has(scope.rowId)) return
  target = undefined
  line.value = scope
  if (open.value) void load()
  else open.value = true
}

defineExpose({ openLine: show })

watch(() => line.value && props.rows?.get(line.value.relationId)?.has(line.value.rowId), (visible) => {
  if (line.value && !visible) open.value = false
})
onBeforeUnmount(() => { request++ })

function canLocate(relation: number, id: string, position?: number) {
  return props.rows?.get(relation)?.has(id) ||
    (!!position && position > 0 && position <= (props.lines?.get(relation)?.count ?? 0))
}

function locate(relation: number, id: string, position?: number) {
  target = { relation, id, position }
  open.value = false
}

// Wait for the drawer to release focus before focusing the row.
function afterHide() {
  const row = target
  target = undefined
  if (!row || !canLocate(row.relation, row.id, row.position)) return
  if (row.position) emit('locate', row.relation, row.id, row.position)
  else emit('locate', row.relation, row.id)
}

watch([() => props.tableCode, () => props.masterId, () => props.menuId], () => {
  target = undefined
  if (line.value) open.value = false
})

function clear() {
  events.value = []
  next.value = undefined
  failed.value = false
  loading.value = false
  request++
}

watch([open, () => props.tableCode, () => props.masterId, () => props.menuId], () => {
  if (open.value) void load()
  else {
    line.value = undefined
    clear()
  }
})

// A document cursor can cross many saves that did not touch the selected line.
const maxLineBatches = 4
async function load(before?: string) {
  if (!before) clear()
  const current = ++request
  loading.value = true
  failed.value = false
  try {
    const scope = line.value
    let cursor = before
    for (let i = 0; i < maxLineBatches; i++) {
      const res = await api.getDocumentHistory(props.tableCode, props.masterId, props.menuId, cursor, scope)
      if (request !== current) return
      if (!res.success || !res.data || (cursor && res.data.next === cursor)) {
        failed.value = true
        return
      }
      // An older server may still return the entire save.
      const matches = scope ? res.data.items.flatMap(event => {
        const changes = event.changes.filter(row =>
          row.relation_id === scope.relationId && row.row_id === scope.rowId,
        )
        return changes.length ? [{ ...event, changes }] : []
      }) : res.data.items
      events.value.push(...matches)
      next.value = res.data.next
      if (!scope || matches.length || !next.value) return
      cursor = next.value
    }
  } catch {
    if (request === current) failed.value = true
  } finally {
    if (request === current) loading.value = false
  }
}
</script>

<style scoped lang="scss">
.q-card.history-panel {
  width: min(700px, 100vw);
  max-width: 100vw;
  height: 100dvh;
  max-height: 100dvh;
  display: flex;
  flex-direction: column;
  background: var(--app-surface);
  color: var(--app-text-strong);
  font-variant-numeric: tabular-nums;
  letter-spacing: 0;
}
header,
summary,
.row-title {
  display: flex;
  align-items: center;
  gap: 10px;
}
header {
  padding: 14px 20px;
  border-bottom: 1px solid var(--app-border);
  h2 {
    font: inherit;
    font-weight: 600;
    font-size: 17px;
    margin: 0;
  }
}
.record-id,
time,
.missing,
.event-count {
  color: color-mix(in srgb, var(--app-text-strong) 35%, var(--app-text-muted));
  font-size: 12px;
  font-weight: normal;
}
.history-scope {
  display: flex;
  align-items: center;
  justify-content: space-between;
  flex-wrap: wrap;
  gap: 4px 12px;
  padding: 8px 16px;
  background: var(--app-surface-muted);
  border-bottom: 1px solid var(--app-border);
  overflow-wrap: anywhere;
  strong { font-weight: 600; }
}
.history-scroll {
  overflow: auto;
  padding: 16px 24px 16px 34px;
  overflow-wrap: anywhere;
}
.event {
  position: relative;
  padding: 0 0 14px 24px;
  &:not(:last-of-type)::before {
    content: '';
    position: absolute;
    left: 0;
    top: 28px;
    bottom: -20px;
    width: 1px;
    background: var(--app-border);
  }
  &[open] .arrow {
    transform: rotate(180deg);
  }
  &[open] .marker {
    background: var(--q-primary);
    color: white;
  }
}
summary {
  list-style: none;
  cursor: pointer;
  min-height: 56px;
  &::-webkit-details-marker {
    display: none;
  }
  &:hover .arrow {
    color: var(--q-primary);
  }
}
.marker {
  position: absolute;
  left: -13px;
  height: 26px;
  width: 26px;
  background: var(--app-surface-muted);
  border-radius: 50%;
  color: var(--q-primary);
}
.event-info {
  flex: 1;
  min-width: 0;
}
.event-info strong {
  margin-right: 5px;
}
.diff {
  width: 100%;
  table-layout: fixed;
  border-collapse: collapse;
  margin: 6px 0 8px;
  font-size: 13px;
  text-align: left;
  th,
  td {
    padding: 8px 12px;
    border-bottom: 1px solid var(--app-border);
    vertical-align: top;
  }
  th {
    font-weight: 500;
  }
  thead th {
    background: var(--app-surface-muted);
  }
  thead th:first-child {
    width: 28%;
  }
  tbody th[scope='row'],
  td:nth-child(2) {
    color: color-mix(in srgb, var(--app-text-strong) 68%, var(--app-text-muted));
  }
  .value {
    white-space: pre-wrap;
  }
}
.row-title {
  flex-wrap: wrap;
  gap: 6px 10px;
  padding: 2px 0;
  .record-id {
    margin-left: auto;
  }
}
.action {
  font-size: 12px;
  font-weight: 600;
  border-radius: 4px;
  padding: 2px 6px;
  background: color-mix(in srgb, currentColor 9%, transparent);
  &.update {
    color: var(--q-primary);
  }
  &.create {
    color: #137a59;
  }
  &.delete {
    color: #c13f42;
  }
}
.body--dark .action {
  &.create {
    color: #69d8b1;
  }
  &.delete {
    color: #ff9a95;
  }
  &.update {
    color: #b6afff;
  }
}
.history-status {
  padding: 16px 0;
  text-align: center;
}
@media (max-width: 540px) {
  header {
    padding: 10px 12px;
    gap: 5px;
  }
  header .record-id {
    display: none;
  }
  .history-scroll {
    padding: 10px 12px 10px 24px;
  }
  .event {
    padding-left: 18px;
  }
  .diff th,
  .diff td {
    padding: 7px 5px;
  }
  .row-title {
    gap: 4px 6px;
  }
  summary {
    gap: 4px;
  }
}
</style>

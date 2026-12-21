<template>
  <q-btn
    class="toolbar-actions__btn"
    round
    dense
    flat
    icon="assignment_turned_in"
    :aria-label="t('tasks.title')"
    @click="openCenter"
  >
    <q-tooltip>{{ t('tasks.title') }}</q-tooltip>
    <q-badge floating v-if="badge" color="primary">{{ badge > 99 ? '99+' : badge }}</q-badge>
  </q-btn>
  <q-dialog v-model="open" :maximized="$q.screen.lt.sm">
    <q-card class="task-center">
      <header>
        <q-icon name="assignment_turned_in" color="primary" size="22px" />
        <strong>{{ t(tab === 'tasks' ? 'tasks.title' : 'reminder.title') }}</strong>
        <span v-if="data && !error && !loading">{{
          t(tab === 'reminders' ? 'reminder.total' : 'tasks.total', { count: data.total })
        }}</span>
        <q-space />
        <q-btn
          flat
          dense
          round
          icon="refresh"
          :disable="loading"
          :aria-label="t('tasks.refresh')"
          @click="load(page)"
          ><q-tooltip>{{ t('tasks.refresh') }}</q-tooltip></q-btn
        >
        <q-btn flat dense round icon="close" v-close-popup :aria-label="t('ui.close')" />
      </header>
      <div class="queue-tabs">
        <q-tabs
          :model-value="tab"
          @update:model-value="switchTab"
          align="left"
          dense
          no-caps
          active-color="primary"
        >
          <q-tab name="tasks" :label="t('tasks.title')" />
          <q-tab name="reminders" :label="t('reminder.title')" />
        </q-tabs>
        <q-btn
          v-if="tab === 'reminders'"
          no-caps
          dense
          flat
          color="primary"
          icon="sort"
          :label="t(missingFirst ? 'tasks.missingFirst' : 'tasks.dueFirst')"
        >
          <q-menu anchor="bottom right" self="top right">
            <q-list dense class="q-py-xs">
              <q-item
                v-for="option in [false, true]"
                :key="String(option)"
                clickable
                v-close-popup
                :active="missingFirst === option"
                @click="sortReminders(option)"
              >
                <q-item-section>{{
                  t(option ? 'tasks.missingFirst' : 'tasks.dueFirst')
                }}</q-item-section>
                <q-item-section side
                  ><q-icon v-if="missingFirst === option" name="check" color="primary" size="16px"
                /></q-item-section>
              </q-item>
            </q-list>
          </q-menu>
        </q-btn>
      </div>
      <div class="filters">
        <q-input
          :key="tab"
          class="task-search"
          dense
          outlined
          clearable
          hide-bottom-space
          :placeholder="t('tasks.search')"
          :aria-label="t('tasks.search')"
          maxlength="128"
          debounce="280"
          v-model="search"
          @update:model-value="load(1)"
        >
          <template #prepend><q-icon name="search" size="18px" /></template>
        </q-input>
        <q-select
          v-if="tab === 'reminders'"
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :options="reminderOptions"
          v-model="filter"
          @update:model-value="load(1)"
          :aria-label="t('reminder.filter')"
        />
        <q-select
          v-if="tab === 'reminders'"
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :options="followOptions"
          v-model="follow"
          @update:model-value="load(1)"
          :aria-label="t('reminder.state')"
        />
        <q-select
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :options="tableOptions"
          v-model="table"
          @update:model-value="load(1)"
          :aria-label="t('tasks.table')"
        />
        <q-select
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :options="sources"
          v-model="via"
          @update:model-value="load(1)"
          :aria-label="t('tasks.via')"
        />
      </div>
      <div ref="results" class="results">
        <q-linear-progress indeterminate v-if="loading" />
        <div v-else-if="error" class="empty" role="alert">
          <q-icon name="cloud_off" size="32px" />{{ t('tasks.failed') }}
          <q-btn
            outline
            no-caps
            color="primary"
            icon="refresh"
            :label="t('tasks.retry')"
            @click="load(page)"
          />
        </div>
        <div v-else-if="!data?.items.length" class="empty">
          <q-icon name="task_alt" size="38px" />{{
            t(
              tab === 'reminders'
                ? 'reminder.empty'
                : table || via || search
                  ? 'tasks.none'
                  : 'tasks.empty',
            )
          }}
        </div>
        <template v-else>
          <div class="grid labels">
            <span v-for="label in ['record', 'status', 'action', 'via']" :key="label">{{
              t('tasks.' + label)
            }}</span>
          </div>
          <div
            v-for="task in data.items"
            :key="task.table_code + ':' + task.id + ':' + task.actions[0]?.name"
            class="grid task"
          >
            <div class="name">
              <strong>{{
                task.number || task.title || t('tasks.defaultTitle', { id: task.id })
              }}</strong>
              <div v-if="task.number && task.title && task.title !== task.number">
                {{ task.title }}
              </div>
              <small
                >{{ task.table_name }}
                <template v-if="task.title || task.number"> · #{{ task.id }}</template></small
              >
            </div>
            <span class="status">{{ task.status }}</span>
            <div class="actions">
              <div class="reminder" v-if="task.reminder">
                <span v-if="task.reminder.kind" :class="task.reminder.kind">
                  <q-icon name="schedule" /> {{ t('reminder.' + task.reminder.kind) }}
                </span>
                <time v-if="task.reminder.due_on">{{ task.reminder.due_on }}</time>
                <span class="text-grey-8" v-if="task.reminder.follow === 'confirmed'">
                  <q-icon name="done_all" /> {{ t('reminder.confirmed') }}
                </span>
                <span v-if="task.reminder.until_time">
                  <q-icon name="snooze" />
                  {{ t('reminder.until', { time: formatTime(task.reminder.until_time) }) }}
                </span>
                <span v-if="task.reminder.missing" class="missing">
                  <q-icon name="error_outline" />
                  {{ t('reminder.noLine', { tab: task.reminder.missing }) }}
                </span>
              </div>
              <div v-for="action in task.actions" :key="action.name">
                {{ action.name }} <q-icon name="arrow_forward" size="14px" />
                <span>{{ action.to }}</span>
              </div>
            </div>
            <div class="via">
              <div v-for="kind in new Set(task.actions.map((a) => a.via))" :key="kind">
                <q-icon :name="icons[kind]" size="16px" /> {{ t('tasks.' + kind) }}
              </div>
            </div>
            <div class="row no-wrap justify-end items-center">
              <q-btn
                flat
                dense
                no-caps
                color="primary"
                :label="t('tasks.open')"
                :icon-right="task.reminder ? undefined : 'chevron_right'"
                @click="visit(task)"
              />
              <ReminderActions v-if="task.reminder" :task="task" @reload="load(page)" />
            </div>
          </div>
        </template>
      </div>
      <footer v-if="data && data.total > data.page_size">
        <q-pagination
          :model-value="page"
          @update:model-value="load"
          :max="Math.ceil(data.total / data.page_size)"
          :max-pages="5"
          direction-links
          :disable="loading"
        />
      </footer>
    </q-card>
  </q-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, onBeforeUnmount, ref, watch } from 'vue'
import { useTaskReturn } from './task-return'
import { connectQueue, taskRevision, reminderRevision } from '@/api/services/queue-refresh'
import { useRouter } from 'vue-router'
import { date, useQuasar } from 'quasar'
import ReminderActions from './ReminderActions.vue'
import { useI18n } from 'vue-i18n'
import {
  getDocumentTasks,
  type DocumentTask,
  type ReminderFilter,
  type ReminderState,
  type TaskPage,
} from '@/api/services/generalization'
import type { HandlerKind } from '@/api/services/sys-table'

const { t } = useI18n()
const router = useRouter()
const taskReturn = useTaskReturn()
const results = ref<HTMLElement>()
const $q = useQuasar()
const open = ref(false)
const loading = ref(false)
const error = ref(false)
const badge = ref(0)
const data = ref<TaskPage>()
const page = ref(1)
const search = ref<string | null>('')
const missingFirst = ref(false)
const tab = ref<'tasks' | 'reminders'>('tasks')
const filter = ref<ReminderFilter>('all')
const follow = ref<ReminderState | 'all'>('active')
const followOptions = computed(() =>
  ['active', 'confirmed', 'later', 'all'].map((value) => ({
    value,
    label: t('reminder.' + (value === 'all' ? 'anyState' : value)),
  })),
)
const formatTime = (seconds: number) => date.formatDate(seconds * 1000, 'MM-DD HH:mm')
const reminderOptions = computed(() =>
  ['all', 'upcoming', 'today', 'overdue', 'missing'].map((value) => ({
    value,
    label: t('reminder.' + value),
  })),
)
const via = ref<HandlerKind | ''>('')
const table = ref('')
const tables = ref<Record<string, string>>({})
const icons = { user: 'person_outline', role: 'badge', department: 'account_tree' }
const sources = computed(() => [
  { label: t('tasks.all'), value: '' },
  ...Object.keys(icons).map((value) => ({ label: t('tasks.' + value), value })),
])
const tableOptions = computed(() => [
  { label: t('tasks.tables'), value: '' },
  ...Object.entries(tables.value).map(([value, label]) => ({ value, label })),
])
let request = 0
let countRequest = 0
async function load(next: number, scrollTop = 0, background = false) {
  const token = ++request
  page.value = next
  if (!background) loading.value = true
  error.value = false
  try {
    const result = await getDocumentTasks({
      page: next,
      ...(search.value?.trim() && { search: search.value.trim() }),
      ...(tab.value === 'reminders' && missingFirst.value && { missing_first: true }),
      ...(tab.value === 'reminders' && { reminder: filter.value, follow: follow.value }),
      ...(via.value && { via: via.value }),
      ...(table.value && { table_code: table.value }),
    })
    if (token !== request) return
    data.value = result
    if (!via.value && !table.value) {
      tables.value = result.tables
      if (tab.value === 'tasks' && !search.value?.trim()) {
        countRequest++
        badge.value = result.total
      }
    }
    if (next > 1 && (next - 1) * result.page_size >= result.total) {
      void load(Math.max(1, Math.ceil(result.total / result.page_size)))
    } else {
      void nextTick(() => {
        if (token === request && results.value) results.value.scrollTop = scrollTop
      })
    }
  } catch {
    if (token === request) error.value = true
  } finally {
    if (token === request) loading.value = false
  }
}
function sortReminders(option: boolean) {
  missingFirst.value = option
  void load(1)
}
function switchTab(next: 'tasks' | 'reminders') {
  tab.value = next
  missingFirst.value = false
  search.value = ''
  filter.value = 'all'
  follow.value = 'active'
  tables.value = {}
  table.value = ''
  via.value = ''
  void load(1)
}
function openReminders() {
  open.value = true
  switchTab('reminders')
}
defineExpose({ openReminders })
function openCenter() {
  open.value = true
  switchTab('tasks')
}
let disposed = false
const disconnect = connectQueue()
onBeforeUnmount(() => {
  disposed = true
  disconnect()
  request++
  countRequest++
  if (taskReturn) taskReturn.value = undefined
})
async function visit(task: DocumentTask) {
  const filters = {
    tab: tab.value,
    page: page.value,
    search: search.value,
    table: table.value,
    via: via.value,
    filter: filter.value,
    follow: follow.value,
    missingFirst: missingFirst.value,
    tables: tables.value,
    scroll: results.value?.scrollTop ?? 0,
  }
  open.value = false
  await router.push({
    name: 'record_detail',
    params: { source: 'generalization', table_code: task.table_code, id: task.id },
  })
  const route = router.currentRoute.value
  if (
    !taskReturn ||
    disposed ||
    route.name !== 'record_detail' ||
    route.params.source !== 'generalization' ||
    route.params.table_code !== task.table_code ||
    Number(route.params.id) !== task.id
  )
    return
  taskReturn.value = {
    tableCode: task.table_code,
    id: task.id,
    tab: filters.tab,
    resume() {
      tab.value = filters.tab
      search.value = filters.search
      table.value = filters.table
      via.value = filters.via
      filter.value = filters.filter
      follow.value = filters.follow
      missingFirst.value = filters.missingFirst
      tables.value = filters.tables
      data.value = undefined
      open.value = true
      void load(filters.page, filters.scroll)
    },
  }
}
watch(reminderRevision, () => {
  if (open.value && tab.value === 'reminders') void load(page.value, results.value?.scrollTop, true)
})
watch(taskRevision, async () => {
  if (open.value && tab.value === 'tasks') {
    void load(page.value, results.value?.scrollTop, true)
    if (!via.value && !table.value && !search.value?.trim()) return
  }
  const token = ++countRequest
  try {
    const result = await getDocumentTasks({ count_only: true })
    if (token === countRequest) badge.value = result.total
  } catch {
    // Preserve the last known count during a transient background failure.
  }
}, { immediate: true })
</script>

<style scoped lang="scss">
.task-center {
  display: flex;
  flex-direction: column;
  width: min(910px, 94vw);
  max-width: 94vw;
  height: min(650px, 86vh);
  color: var(--app-text-strong);
  overflow: hidden;
}
header,
footer,
.filters {
  display: flex;
  align-items: center;
  gap: 12px;
  padding: 14px 22px;
}
header,
footer,
.grid {
  border-bottom: 1px solid var(--app-border);
}
header strong {
  font-size: 17px;
}
header span,
.labels,
.actions span,
.via,
small,
.empty {
  color: var(--app-text-muted);
}
.queue-tabs {
  display: flex;
  align-items: center;
  justify-content: space-between;
  padding-right: 18px;
  border-bottom: 1px solid var(--app-border);
  flex-wrap: wrap;
}
.filters .q-field {
  flex: 1 1 135px;
  max-width: 210px;
  min-width: 0;
}
.filters .task-search {
  flex: 2 1 224px;
  max-width: 340px;
}
.results {
  flex: 1;
  overflow: auto;
}
.grid {
  display: grid;
  gap: 12px;
  grid-template-columns: minmax(0, 1.5fr) minmax(0, 0.8fr) minmax(0, 1.8fr) minmax(0, 0.9fr) 104px;
  align-items: center;
  padding: 14px 22px;
  overflow-wrap: anywhere;
  line-height: 1.8;
}
.labels {
  position: sticky;
  top: 0;
  z-index: 1;
  background: var(--app-surface-muted);
  font-size: 13px;
  padding-block: 9px;
}
.name small {
  display: block;
  font-size: 12px;
}
.status {
  justify-self: start;
  background: var(--app-primary-soft);
  color: var(--q-primary);
  padding: 1px 8px;
  font-size: 13px;
  border-radius: 4px;
}
.reminder {
  display: flex;
  flex-wrap: wrap;
  gap: 2px 8px;
  font-size: 13px;
  align-items: center;
  .today,
  .upcoming {
    color: var(--q-primary);
  }
  .overdue {
    color: var(--q-negative);
  }
  .missing {
    color: #ac5c0d;
  }
}
.via {
  font-size: 13px;
}
.task:hover {
  background: var(--app-surface-muted);
}
.empty {
  display: flex;
  flex-direction: column;
  align-items: center;
  justify-content: center;
  gap: 14px;
  min-height: 240px;
  height: 100%;
}
footer {
  border-top: 1px solid var(--app-border);
  justify-content: flex-end;
}
@media (max-width: 890px) {
  .filters {
    flex-wrap: wrap;
    gap: 8px;
  }
  .filters .task-search {
    flex: 1 0 100%;
    max-width: none;
  }
  .filters .q-select {
    max-width: none;
  }
}
@media (max-width: 700px) {
  .task-center {
    max-width: 100vw;
  }
  .labels {
    display: none;
  }
  .task {
    grid-template-columns: minmax(0, 1fr) auto;
    gap: 7px 12px;
    padding: 12px 16px;
  }
  .status {
    justify-self: end;
  }
  .actions {
    grid-column: 1/-1;
  }
  .filters,
  header {
    padding: 12px 16px;
    gap: 8px;
  }
  .filters .q-select {
    flex: 1 1 40%;
  }
  .queue-tabs {
    padding-right: 8px;
  }
}
</style>

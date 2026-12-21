<template>
  <section class="readiness" :aria-label="t('flow.condition')">
    <div v-for="{ action, info, line } in rows" :key="action.name" class="work-row">
      <div class="work-name">
        <q-icon name="fact_check" color="primary" size="19px" />
        <strong>{{ action.name }}</strong>
        <span>{{ action.from }}</span>
        <q-icon name="arrow_forward" size="14px" />
        <span>{{ action.to }}</span>
      </div>
      <div v-if="info" class="deadline">
        <span v-if="info.kind" :class="info.kind">
          <q-icon name="schedule" size="16px" />
          {{ t('reminder.' + info.kind) }}
        </span>
        <time v-if="info.due_on">{{ info.due_on }}</time>
        <span v-if="info.follow !== 'active'">{{ t('reminder.' + info.follow) }}</span>
      </div>
      <q-btn
        v-if="line"
        flat
        dense
        no-caps
        :color="line.count ? 'primary' : undefined"
        :class="{ missing: !line.count }"
        :icon="line.count ? 'task_alt' : 'error_outline'"
        icon-right="arrow_downward"
        :label="line.count ? t('flow.visibleLines', line) : t('reminder.noLine', { tab: line.tab })"
        @click="emit('locate', action.require_id!)"
      >
        <q-tooltip>{{ t('flow.openTab', { tab: line.tab }) }}</q-tooltip>
      </q-btn>
      <span v-else-if="action.require_id" class="muted">
        {{ t(lines || failed ? 'flow.unverified' : 'flow.checking') }}
      </span>
      <q-btn
        v-if="line?.count === 0 && action.require_id && fillable?.has(action.require_id)"
        outline
        dense
        no-caps
        color="primary"
        icon="edit_note"
        class="q-px-sm"
        :label="t('flow.fillLine', { tab: line.tab })"
        @click="emit('fill', action.require_id)"
      />
    </div>
    <q-btn
      v-if="unavailable"
      flat
      dense
      icon="refresh"
      color="primary"
      no-caps
      :label="t('flow.reloadReminders')"
      @click="retry++"
    />
  </section>
</template>

<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { getDocumentTasks, type DocumentTask } from '@/api/services/generalization'
import { reminderRevision } from '@/api/services/queue-refresh'
import type { DocumentAction } from '@/api/services/sys-table'
import type { DetailLines } from './document-flow'

const props = defineProps<{
  actions: DocumentAction[]
  lines?: DetailLines | undefined
  fillable?: ReadonlySet<number> | undefined
  failed: boolean
  tableCode: string
  recordId: number
}>()
const emit = defineEmits<{ locate: [id: number]; fill: [id: number] }>()
const { t } = useI18n()
const reminders = shallowRef<DocumentTask[]>([])
const retry = ref(0)
const unavailable = ref(false)
const rows = computed(() =>
  props.actions.map((action) => {
    const info = reminders.value.find(
      (item) =>
        item.id === props.recordId &&
        item.table_code === props.tableCode &&
        item.status === action.from &&
        item.actions[0]?.name === action.name &&
        item.actions[0]?.to === action.to,
    )?.reminder
    return {
      action,
      info,
      line: action.require_id ? props.lines?.get(action.require_id) : undefined,
    }
  }),
)

watch(
  [() => props.actions, () => props.tableCode, () => props.recordId, retry, reminderRevision],
  async ([actions, table_code, record_id], _, cleanup) => {
    let current = true
    cleanup(() => {
      current = false
    })
    reminders.value = []
    unavailable.value = false
    if (!actions.some((a) => a.reminder)) return
    try {
      // There can be up to 32 actions on one record, more than a single page.
      const params = { table_code, record_id, reminder: 'all', follow: 'all' } as const
      const first = await getDocumentTasks(params)
      if (!current) return
      const items =
        first.total > first.page_size
          ? first.items.concat((await getDocumentTasks({ ...params, page: 2 })).items)
          : first.items
      if (current) reminders.value = items
    } catch {
      if (current) unavailable.value = true
    }
  },
  { immediate: true },
)
</script>

<style scoped lang="scss">
.readiness {
  background: var(--app-surface);
  padding: 0 16px;
  border-block: 1px solid var(--app-border);
  color: var(--app-text-strong);
  overflow-wrap: anywhere;
}
.work-row,
.work-name,
.deadline {
  display: flex;
  align-items: center;
  gap: 8px;
  flex-wrap: wrap;
  font-size: 13px;
}
.work-row {
  padding: 10px 0;
  gap: 8px 18px;
  & + .work-row {
    border-top: 1px solid var(--app-border);
  }
}
.work-name {
  margin-right: auto;
  strong {
    font-size: 14px;
    margin-right: 6px;
  }
}
.work-name span,
.deadline,
.muted {
  color: var(--app-text-muted);
}
.today,
.upcoming {
  color: var(--q-primary);
}
.overdue {
  color: var(--q-negative);
}
.missing {
  color: #aa5208;
}
.body--dark .missing {
  color: #ffbf76;
}
@media (max-width: 650px) {
  .work-name {
    width: 100%;
  }
  .work-row {
    gap: 6px 14px;
  }
}
</style>

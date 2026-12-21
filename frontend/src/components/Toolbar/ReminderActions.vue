<template>
  <q-btn flat round dense icon="more_vert" :loading="busy" :aria-label="t('reminder.actions')">
    <q-tooltip>{{ t('reminder.actions') }}</q-tooltip>
    <q-menu anchor="bottom right" self="top right">
      <q-list dense class="q-py-xs">
        <q-item
          v-for="choice in choices"
          :key="choice.value"
          clickable
          v-close-popup
          @click="decide(choice.value)"
        >
          <q-item-section side><q-icon :name="choice.icon" size="18px" /></q-item-section>
          <q-item-section>{{ t('reminder.' + choice.value + 'Action') }}</q-item-section>
        </q-item>
        <q-separator class="q-my-xs" />
        <q-item clickable v-close-popup @click="history">
          <q-item-section side><q-icon name="history" size="18px" /></q-item-section>
          <q-item-section>{{ t('reminder.history') }}</q-item-section>
        </q-item>
      </q-list>
    </q-menu>
  </q-btn>
  <q-dialog v-model="show">
    <q-card class="receipt-history">
      <q-card-section class="row items-center no-wrap">
        <div class="col">
          <strong class="text-subtitle1 text-weight-bold">{{ t('reminder.history') }}</strong>
          <div class="text-caption text-grey-7">
            {{ task.title || task.table_name }} · {{ task.actions[0]?.name }}
          </div>
        </div>
        <q-btn flat dense round icon="close" :aria-label="t('ui.close')" v-close-popup />
      </q-card-section>
      <q-separator />
      <q-list v-if="events.length" separator>
        <q-item v-for="(event, i) in events" :key="i" class="q-py-sm">
          <q-item-section side
            ><q-icon :name="icons[event.decision]" color="primary" size="19px"
          /></q-item-section>
          <q-item-section>
            <q-item-label>{{ t('reminder.' + event.decision + 'Action') }}</q-item-label>
            <q-item-label caption v-if="event.until_time">{{
              t('reminder.until', { time: formatTime(event.until_time) })
            }}</q-item-label>
          </q-item-section>
          <q-item-section side class="text-caption">{{
            formatTime(event.handled_at)
          }}</q-item-section>
        </q-item>
      </q-list>
      <q-card-section v-else class="text-center text-grey-7">{{
        t('reminder.noHistory')
      }}</q-card-section>
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { date, useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import {
  followReminder,
  getDocumentTasks,
  type DocumentTask,
  type ReminderEvent,
  type ReminderState,
} from '@/api/services/generalization'

const props = defineProps<{ task: DocumentTask }>()
const emit = defineEmits<{ reload: [] }>()
const { t } = useI18n()
const $q = useQuasar()
const busy = ref(false)
const show = ref(false)
const events = ref<ReminderEvent[]>([])
const icons = { confirmed: 'done_all', later: 'snooze', active: 'notifications_active' }
const choices = computed(() =>
  (Object.keys(icons) as ReminderState[])
    .filter((value) => props.task.reminder?.follow !== value)
    .map((value) => ({ value, icon: icons[value] })),
)
const formatTime = (seconds: number) => date.formatDate(seconds * 1000, 'YYYY-MM-DD HH:mm')

async function decide(value: ReminderState) {
  if (busy.value) return
  busy.value = true
  try {
    await followReminder(props.task, value)
    $q.notify({ type: 'positive', message: t('reminder.' + value + 'Done') })
  } catch {
    $q.notify({ type: 'warning', message: t('reminder.changed') })
    emit('reload')
  } finally {
    busy.value = false
  }
}
async function history() {
  const task = props.task
  if (busy.value || !task.actions[0]) return
  busy.value = true
  try {
    const page = await getDocumentTasks({
      table_code: task.table_code,
      record_id: task.id,
      action: task.actions[0].name,
      reminder: 'all',
      follow: 'all',
      history: true,
    })
    const r = page.items[0]?.reminder
    if (!r || r.stamp !== task.reminder?.stamp) throw new Error()
    events.value = r.history ?? []
    show.value = true
  } catch {
    $q.notify({ type: 'warning', message: t('reminder.changed') })
    emit('reload')
  } finally {
    busy.value = false
  }
}
</script>
<style scoped>
.receipt-history {
  width: min(460px, 94vw);
  overflow-wrap: anywhere;
}
</style>

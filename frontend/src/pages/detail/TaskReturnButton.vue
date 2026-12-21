<template>
  <q-btn
    v-if="target && target.id === recordId && target.tableCode === tableCode"
    flat
    color="primary"
    icon="assignment_return"
    :label="t(target.tab === 'tasks' ? 'tasks.returnTasks' : 'tasks.returnReminders')"
    @click="target.resume()"
  />
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'
import { useTaskReturn } from '@/components/Toolbar/task-return'

defineProps<{ recordId: number; tableCode: string }>()
const target = useTaskReturn()
const { t } = useI18n()
</script>

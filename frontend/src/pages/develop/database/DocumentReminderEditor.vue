<template>
  <div class="rule">
    <q-toggle
      dense
      :label="t('reminder.deadline')"
      :disable="!dates.length && !rule.deadline"
      :model-value="rule.deadline"
      @update:model-value="toggleDeadline"
    />
    <template v-if="rule.deadline">
      <q-select
        dense
        outlined
        hide-bottom-space
        emit-value
        map-options
        :label="t('reminder.base')"
        :model-value="rule.field_id"
        :options="dates"
        @update:model-value="set({ field_id: $event })"
      />
      <div class="pair">
        <q-input
          v-for="item in limits"
          :key="item.key"
          type="number"
          dense
          outlined
          min="0"
          :max="item.max"
          :label="t('reminder.' + item.key)"
          :suffix="t('reminder.unit')"
          :model-value="rule[item.key]"
          :error="!valid(item.key, item.max)"
          hide-bottom-space
          @update:model-value="set({ [item.key]: Number($event) })"
        />
      </div>
    </template>
    <q-toggle
      dense
      :label="t('reminder.warnMissing')"
      :disable="!action.require_id"
      :model-value="rule.missing"
      @update:model-value="set({ missing: $event })"
    />
    <div class="text-caption" v-if="!action.require_id">{{ t('flow.missingRequirement') }}</div>
    <div
      v-if="rule.deadline && !dates.some((d) => d.value === rule.field_id)"
      class="text-negative"
    >
      {{ t('reminder.invalidDate') }}
    </div>
  </div>
</template>
<script setup lang="ts">
import { computed } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DocumentAction, DocumentReminder, TableField } from '@/api/services/sys-table'
import { SysTableFieldType } from '@/types/enum'
import { fieldAccess } from '@/utils/field-layout'
const { t } = useI18n()
const props = defineProps<{ action: DocumentAction; fields: TableField[] }>()
const emit = defineEmits<{ change: [rule: DocumentReminder | undefined] }>()
const limits = [
  { key: 'days', max: 3650 },
  { key: 'advance', max: 365 },
] as const
const dates = computed(() =>
  props.fields.flatMap((f) => {
    if (f.field_code === 'gmt_create' && f.field_type === SysTableFieldType.DATETIME)
      return [{ value: 0, label: t('reminder.created') }]
    if (
      !f.system_managed &&
      !f.is_primary_key &&
      !f.relation &&
      f.is_list_show &&
      fieldAccess(f, 'detail') !== 'hidden' &&
      [SysTableFieldType.DATE, SysTableFieldType.DATETIME].includes(f.field_type)
    )
      return [{ value: f.id, label: f.field_name }]
    return []
  }),
)
const noDeadline = { deadline: false, field_id: 0, days: 0, advance: 0 }
const rule = computed(() => props.action.reminder ?? { ...noDeadline, missing: false })
function valid(key: 'days' | 'advance', max: number) {
  const n = rule.value[key]
  return Number.isInteger(n) && n >= 0 && n <= max
}
function set(changes: Partial<DocumentReminder>) {
  const next = { ...rule.value, ...changes }
  emit('change', next.deadline || next.missing ? next : undefined)
}
function toggleDeadline(on: boolean) {
  const field = dates.value[0]?.value ?? 0
  set(on ? { deadline: true, field_id: field, days: field === 0 ? 3 : 0, advance: 1 } : noDeadline)
}
</script>
<style scoped lang="scss">
.rule {
  display: grid;
  gap: 14px;
}
.pair {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 12px;
}
.text-caption {
  color: var(--app-text-muted);
}
</style>

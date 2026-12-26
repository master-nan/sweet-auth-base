<template>
  <q-chip v-if="restriction" dense square icon="lock_outline" class="q-mx-none">
    {{ t(restriction) }}
  </q-chip>
  <q-btn v-if="failed" flat dense no-caps icon="refresh" :label="t('tasks.retry')" @click="retry++">
    <q-tooltip>{{ t('tasks.noAccess') }}</q-tooltip>
  </q-btn>
  <q-btn
    v-if="choices.length === 1"
    no-caps
    unelevated
    color="primary"
    icon="alt_route"
    :label="choices[0]!.name"
    :loading="saving"
    @click="requestAction(choices[0]!)"
  />
  <q-btn-dropdown
    v-else-if="choices.length > 1"
    no-caps
    unelevated
    color="primary"
    icon="alt_route"
    :label="t('flow.title')"
    :loading="saving"
  >
    <q-list>
      <q-item v-for="a in choices" :key="a.name" clickable v-close-popup @click="requestAction(a)">
        <q-item-section>{{ a.name }}</q-item-section>
        <q-item-section side>{{ a.to }}</q-item-section>
      </q-item>
    </q-list>
  </q-btn-dropdown>
  <q-dialog :model-value="!!pending" :persistent="saving" @update:model-value="pending = undefined">
    <q-card v-if="pending" class="flow-confirm">
      <q-card-section class="heading">{{
        t('flow.confirm', { action: pending.name })
      }}</q-card-section>
      <q-card-section class="q-pt-none">
        <div class="states">
          <strong>{{ pending.from }}</strong>
          <q-icon name="arrow_forward" size="22px" color="primary" />
          <strong class="text-primary">{{ pending.to }}</strong>
        </div>
        <div class="note" v-if="tab">
          <q-icon name="table_rows" /> {{ t('flow.requiredLine', { tab }) }}
        </div>
        <div class="note" v-if="targetRestriction">
          <q-icon name="shield" /> {{ pending.to }} · {{ t(targetRestriction) }}
        </div>
        <div class="note" v-for="rule in locks" :key="rule.name">
          <q-icon name="lock_outline" /> {{ rule.name }}
        </div>
        <template v-if="warnings.length">
          <div class="note"><q-icon name="warning_amber" /> {{ t('flow.warn') }}</div>
          <div v-for="rule in warnings" :key="rule.name">{{ rule.message }}</div>
        </template>
      </q-card-section>
      <q-card-actions align="right" class="q-pa-md">
        <q-btn
          flat
          no-caps
          :label="t('ui.cancel')"
          :disable="saving"
          @click="pending = undefined"
        />
        <q-btn
          unelevated
          no-caps
          color="primary"
          :label="pending.name"
          :loading="saving"
          @click="submit"
        />
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<script setup lang="ts">
import { computed, onBeforeUnmount, ref, shallowRef, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useQuasar } from 'quasar'
import type { Menu } from '@/api/services/sys-menu'
import type { DocumentAction, RuntimeTableMetadata } from '@/api/services/sys-table'
import {
  getDocumentTasks,
  useGeneralizationApi,
  isRevisionConflict,
  type DocumentTask,
} from '@/api/services/generalization'
import { availableActions, actionsAt, protectionLabel, missingRelation, type DetailLines } from './document-flow'

const props = defineProps<{
  revision: string
  table: RuntimeTableMetadata
  record: Record<string, unknown>
  recordId: number
  menu: Menu
  lines?: DetailLines | undefined
}>()
const emit = defineEmits<{ refresh: []; locate: [id: number] }>()
const { t } = useI18n()
const $q = useQuasar()
const api = useGeneralizationApi()
const pending = shallowRef<DocumentAction>()
const saving = ref(false)
const flow = computed(() => props.table.form_layout?.flow)
const status = computed(() => props.table.table_fields.find((f) => f.id === flow.value?.field_id))
const state = computed(() => status.value && props.record[status.value.field_code])
const restriction = computed(() => protectionLabel(flow.value, state.value))
const targetRestriction = computed(() => protectionLabel(flow.value, pending.value?.to))
const assignment = shallowRef<DocumentTask>()
const failed = ref(false)
const retry = ref(0)
watch(
  [state, flow, () => props.recordId, () => props.record, retry],
  async (_, __, cleanup) => {
    assignment.value = undefined
    failed.value = false
    if (!actionsAt(flow.value, state.value).some((a) => a.handlers?.length)) return
    let current = true
    cleanup(() => {
      current = false
    })
    try {
      const page = await getDocumentTasks({
        table_code: props.table.table_code,
        record_id: props.recordId,
      })
      if (current)
        assignment.value = page.items.find(
          (item) => item.id === props.recordId && item.table_code === props.table.table_code,
        )
    } catch {
      if (current) failed.value = true
    }
  },
  { immediate: true },
)
const choices = computed(() =>
  availableActions(flow.value, state.value, props.menu.menu_buttons ?? [], assignment.value),
)
defineExpose({ choices })
let dismissConflict: (() => void) | undefined
function clearConflict() {
  dismissConflict?.()
  dismissConflict = undefined
}
watch([() => props.recordId, () => props.table.table_code], clearConflict)
onBeforeUnmount(clearConflict)

function locateMissing(action: DocumentAction) {
  const id = missingRelation(action, props.lines)
  if (!id) return false
  pending.value = undefined
  emit('locate', id)
  $q.notify({ type: 'warning', message: t('reminder.noLine', { tab: props.lines?.get(id)?.tab }) })
  return true
}
function requestAction(action: DocumentAction) {
  if (saving.value) return
  clearConflict()
  if (!locateMissing(action)) pending.value = action
}
const tab = computed(
  () => props.table.table_relations?.find((r) => r.id === pending.value?.require_id)?.document_tab,
)
const locks = computed(
  () =>
    props.table.form_layout?.rules?.filter(
      (r) =>
        r.enabled &&
        r.kind === 'lock' &&
        r.source_id === flow.value?.field_id &&
        r.match === pending.value?.to,
    ) ?? [],
)
const warnings = computed(
  () =>
    props.table.form_layout?.rules?.filter(
      (r) => r.enabled && r.kind === 'validate' && r.operation === 'warn',
    ) ?? [],
)
watch([() => props.recordId, () => props.table, () => props.record, () => props.menu], () => {
  pending.value = undefined
})
async function submit() {
  if (saving.value || !pending.value || !flow.value) return
  if (!choices.value.includes(pending.value)) {
    $q.notify({ type: 'warning', message: t('flow.changed') })
    pending.value = undefined
    return
  }
  if (locateMissing(pending.value)) return
  const { name, from, to } = pending.value
  saving.value = true
  try {
    const result = await api.updateGeneralization({
      revision: props.revision,
      table_code: props.table.table_code,
      id: props.recordId,
      menu_id: props.menu.id,
      data: {},
      transition: { field_id: flow.value.field_id, name, from, to },
      confirm_warnings: warnings.value.length > 0,
    })
    if (result.success) $q.notify({ type: 'positive', message: t('flow.done', { action: name }) })
    else $q.notify({ type: 'negative', message: result.message || t('flow.failed') })
  } catch (error) {
    if (isRevisionConflict(error)) {
      dismissConflict = $q.notify({
        type: 'warning',
        position: 'bottom',
        group: false,
        message: t('flow.revisionChanged'),
      })
    }
  } finally {
    saving.value = false
    pending.value = undefined
    emit('refresh')
  }
}
</script>
<style scoped lang="scss">
.flow-confirm {
  width: min(420px, 94vw);
  color: var(--app-text-strong);
  overflow-wrap: anywhere;
}
.heading {
  font-weight: 600;
  font-size: 16px;
}
.states {
  display: grid;
  align-items: center;
  grid-template-columns: 1fr auto 1fr;
  text-align: center;
  gap: 8px;
  padding: 14px;
  background: var(--app-surface-muted);
}
.note {
  display: flex;
  align-items: center;
  gap: 8px;
  font-size: 13px;
  margin-top: 14px;
}
</style>

<template>
  <div class="flow-studio">
    <section class="setup">
      <q-toggle
        color="primary"
        :label="t('flow.enabled')"
        :model-value="flow.enabled"
        @update:model-value="set({ enabled: $event })"
      />
      <q-select
        outlined
        dense
        hide-bottom-space
        emit-value
        map-options
        :label="t('flow.field')"
        :options="fields"
        :model-value="flow.field_id || null"
        @update:model-value="set({ field_id: $event })"
      />
      <q-input
        outlined
        dense
        hide-bottom-space
        :label="t('flow.initial')"
        :model-value="flow.initial"
        :maxlength="maxLength"
        @update:model-value="set({ initial: String($event ?? '') })"
      />
      <q-btn
        icon="delete_sweep"
        flat
        round
        dense
        :aria-label="t('flow.clear')"
        :disable="!flow.enabled && !flow.field_id && !flow.actions.length && !flow.initial"
        @click="clear"
      >
        <q-tooltip>{{ t('flow.clear') }}</q-tooltip>
      </q-btn>
    </section>
    <nav :aria-label="t('flow.actions')">
      <div class="heading">
        <strong>{{ t('flow.actions') }} ({{ flow.actions.length }})</strong>
        <q-btn
          outline
          dense
          no-caps
          color="primary"
          icon="add"
          :label="t('flow.add')"
          :disable="flow.actions.length >= 32"
          @click="add"
        />
      </div>
      <q-list>
        <q-item
          v-for="(a, i) in flow.actions"
          :key="i"
          clickable
          :active="!protecting && i === index"
          @click="selectAction(i)"
        >
          <q-item-section avatar
            ><span class="sequence">{{ i + 1 }}</span></q-item-section
          >
          <q-item-section>
            <q-item-label>{{ a.name || t('flow.unnamed') }}</q-item-label>
            <q-item-label caption
              >{{ a.from || '...' }} <q-icon name="arrow_forward" />
              {{ a.to || '...' }}</q-item-label
            >
          </q-item-section>
          <q-item-section side><q-icon name="chevron_right" size="18px" /></q-item-section>
        </q-item>
      </q-list>
      <div v-if="!flow.actions.length" class="empty">{{ t('flow.empty') }}</div>
      <q-separator class="q-my-sm" />
      <q-item clickable :active="protecting" @click="protecting = true">
        <q-item-section avatar><q-icon name="shield" size="21px" /></q-item-section>
        <q-item-section>{{ t('flow.protection') }}</q-item-section>
        <q-item-section side v-if="flow.protections?.length">
          <q-badge color="primary">{{ flow.protections.length }}</q-badge>
        </q-item-section>
        <q-item-section side><q-icon name="chevron_right" size="18px" /></q-item-section>
      </q-item>
    </nav>
    <main>
      <div v-if="problem" class="issue" role="alert">
        <q-icon name="error_outline" /> {{ t('flow.' + problem) }}
      </div>
      <template v-if="protecting">
        <div class="heading">
          <strong>{{ t('flow.protection') }}</strong>
        </div>
        <q-markup-table v-if="states.length" class="protection-table" flat bordered wrap-cells>
          <thead>
            <tr>
              <th class="text-left">{{ t('flow.current') }}</th>
              <th v-for="op in operations" :key="op.key">{{ t(op.label) }}</th>
            </tr>
          </thead>
          <tbody>
            <tr v-for="name in states" :key="name" :class="{ simulated: name === state }">
              <td>
                <q-btn flat dense no-caps color="primary" :label="name" @click="state = name">
                  <q-tooltip>{{ t('flow.preview') }}</q-tooltip>
                </q-btn>
              </td>
              <td v-for="op in operations" :key="op.key" class="text-center">
                <q-checkbox
                  :aria-label="name + ' ' + t(op.label)"
                  :model-value="!!flow.protections?.find((p) => p.state === name)?.[op.key]"
                  @update:model-value="updateProtection(name, op.key, $event)"
                />
              </td>
            </tr>
          </tbody>
        </q-markup-table>
        <div v-else class="empty">{{ t('flow.empty') }}</div>
        <div v-for="item in obsolete" :key="item.state" class="issue result">
          {{ item.state }}
          <q-btn
            flat
            dense
            icon="delete_outline"
            color="negative"
            :label="t('flow.clearProtection')"
            @click="removeProtection(item.state)"
          />
        </div>
      </template>
      <template v-else-if="selected">
        <div class="heading">
          <strong>{{ selected.name || t('flow.unnamed') }}</strong>
          <q-btn
            dense
            round
            flat
            icon="delete_outline"
            color="negative"
            :aria-label="t('flow.remove')"
            @click="remove"
          >
            <q-tooltip>{{ t('flow.remove') }}</q-tooltip>
          </q-btn>
        </div>
        <q-input
          outlined
          dense
          hide-bottom-space
          :label="t('flow.name')"
          :maxlength="64"
          :model-value="selected.name"
          @update:model-value="edit({ name: String($event ?? '') })"
        />
        <div class="pair">
          <q-input
            outlined
            dense
            hide-bottom-space
            :label="t('flow.from')"
            :maxlength="maxLength"
            :model-value="selected.from"
            @update:model-value="edit({ from: String($event ?? '') })"
          />
          <q-icon name="arrow_forward" color="primary" size="20px" />
          <q-input
            outlined
            dense
            hide-bottom-space
            :label="t('flow.to')"
            :maxlength="maxLength"
            :model-value="selected.to"
            @update:model-value="edit({ to: String($event ?? '') })"
          />
        </div>
        <strong class="sub">{{ t('flow.condition') }}</strong>
        <q-select
          outlined
          dense
          hide-bottom-space
          emit-value
          map-options
          :label="t('flow.required')"
          :options="tabOptions"
          :model-value="selected.require_id || 0"
          @update:model-value="changeRequirement"
        />
        <q-select
          outlined
          dense
          hide-bottom-space
          emit-value
          map-options
          :label="t('flow.grant')"
          :options="grants"
          :model-value="selected.button_code || ''"
          @update:model-value="edit({ button_code: $event })"
        >
          <template #prepend><q-icon name="verified_user" size="18px" /></template>
          <q-tooltip>{{ t('flow.permissionTip') }}</q-tooltip>
        </q-select>
        <strong class="sub">{{ t('tasks.handlers') }}</strong>
        <handler-picker
          :key="index"
          :handlers="selected.handlers ?? []"
          @change="edit({ handlers: $event })"
        />
        <strong class="sub">{{ t('reminder.title') }}</strong>
        <document-reminder-editor
          :key="'reminder-' + index"
          :fields="table.table_fields"
          :action="selected"
          @change="edit({ reminder: $event })"
        />
      </template>
      <div class="empty" v-else><q-icon name="alt_route" size="34px" />{{ t('flow.empty') }}</div>
    </main>
    <aside>
      <div class="heading">
        <strong
          ><q-icon color="primary" name="play_circle_outline" size="20px" />
          {{ t('flow.preview') }}</strong
        >
        <q-btn flat dense round icon="restart_alt" :aria-label="t('flow.reset')" @click="reset"
          ><q-tooltip>{{ t('flow.reset') }}</q-tooltip></q-btn
        >
      </div>
      <q-select
        dense
        outlined
        hide-bottom-space
        :options="states"
        :label="t('flow.current')"
        :model-value="state"
        @update:model-value="state = $event"
      />
      <div v-if="flow.enabled && state" class="operation-summary">
        <span v-for="op in operations" :key="op.key" :class="{ restricted: guard?.[op.key] }">
          <q-icon :name="guard?.[op.key] ? 'lock_outline' : 'lock_open'" size="16px" />
          {{ t(guard?.[op.key] ? op.label : op.open) }}
        </span>
      </div>
      <div v-if="!flow.enabled || !available.length" class="empty">
        {{ t(flow.enabled ? 'flow.end' : 'flow.offline') }}
      </div>
      <template v-else>
        <q-checkbox
          v-if="available.some((a) => a.handlers?.length)"
          v-model="assigned"
          :label="t('tasks.matched')"
          dense
        />
        <q-checkbox
          v-if="available.some((a) => a.button_code)"
          v-model="permission"
          :label="t('flow.permit')"
          dense
        />
        <q-checkbox
          v-for="tab in needed"
          :key="tab.id"
          v-model="present"
          :val="tab.id"
          :label="t('flow.hasRows', { tab: tab.document_tab })"
          dense
        />
        <div class="trial" v-for="a in available" :key="a.name">
          <div>
            <strong>{{ a.name }}</strong> <q-icon name="arrow_forward" /> {{ a.to }}
          </div>
          <div v-if="a.reminder?.deadline" class="locks">
            <q-icon name="event" /> {{ t('reminder.schedule', { days: a.reminder.days, advance: a.reminder.advance }) }}
          </div>
          <div v-if="a.reminder?.missing && a.require_id && !present.includes(a.require_id)" class="locks">
            <q-icon name="notification_important" /> {{ t('reminder.missing') }}
          </div>
          <div v-if="protectionLabel(flow, a.to)" class="locks">
            <q-icon name="shield" /> {{ t(protectionLabel(flow, a.to)) }}
          </div>
          <div v-if="locks(a.to)" class="locks">
            <q-icon name="lock_outline" /> {{ t('flow.locks') }} · {{ locks(a.to) }}
          </div>
          <div class="result">
            <span :class="blocked(a) ? 'text-negative' : 'ready'">{{
              t('flow.' + (blocked(a) || 'ready'))
            }}</span>
            <q-btn
              dense
              no-caps
              unelevated
              color="primary"
              icon="play_arrow"
              :label="t('flow.test')"
              :disable="!!problem || !!blocked(a)"
              @click="state = a.to"
            />
          </div>
        </div>
      </template>
    </aside>
  </div>
</template>

<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type {
  DocumentAction,
  DocumentFlow,
  DocumentRule,
  RuntimeTableMetadata,
  TableRelation,
} from '@/api/services/sys-table'
import {
  actionsAt,
  canTrackState,
  flowProblem,
  flowStates,
  protectionAt,
  protectionLabel,
  setProtection,
} from '@/pages/detail/document-flow'
import { findMenuByTableCode } from '@/utils/menu-context'
import { useUserStore } from '@/stores/user'
import HandlerPicker from './HandlerPicker.vue'
import DocumentReminderEditor from './DocumentReminderEditor.vue'

const props = defineProps<{
  table: RuntimeTableMetadata
  flow: DocumentFlow | undefined
  tabs: TableRelation[]
  rules: DocumentRule[]
}>()
const emit = defineEmits<{ change: [flow: DocumentFlow] }>()
const { t } = useI18n()
const user = useUserStore()
const blank = (): DocumentFlow => ({ enabled: false, field_id: 0, initial: '', actions: [] })
const flow = computed(() => props.flow ?? blank())
const index = ref(0)
const selected = computed(() => flow.value.actions[index.value])
const fields = computed(() =>
  props.table.table_fields.filter(canTrackState).map((f) => ({ label: f.field_name, value: f.id })),
)
const maxLength = computed(() =>
  Math.min(
    128,
    props.table.table_fields.find((f) => f.id === flow.value.field_id)?.field_length || 128,
  ),
)
const problem = computed(() => flowProblem(flow.value))
const tabOptions = computed(() => [
  { label: t('flow.none'), value: 0 },
  ...props.tabs.map((tab) => ({ label: tab.document_tab, value: tab.id })),
])
const grants = computed(() => {
  const buttons = findMenuByTableCode(user.menus, props.table.table_code)?.menu_buttons ?? []
  return [
    { label: t('flow.base'), value: '' },
    ...buttons
      .filter((b) => b.state !== false && !b.is_disabled && b.code)
      .map((b) => ({ label: b.name + ' · ' + b.code, value: b.code })),
  ]
})
const state = ref('')
const present = ref<number[]>([])
const permission = ref(true)
const assigned = ref(true)
const states = computed(() => flowStates(flow.value))
const protecting = ref(false)
const operations = [
  { key: 'deny_edit', label: 'flow.denyEdit', open: 'flow.allowEdit' },
  { key: 'deny_delete', label: 'flow.denyDelete', open: 'flow.allowDelete' },
] as const
const obsolete = computed(() =>
  flow.value.protections?.filter((p) => !states.value.includes(p.state)),
)
const guard = computed(() => protectionAt(flow.value, state.value))
function selectAction(i: number) {
  protecting.value = false
  index.value = i
}
function removeProtection(name: string) {
  set({ protections: (flow.value.protections ?? []).filter((p) => p.state !== name) })
}
function updateProtection(name: string, key: 'deny_edit' | 'deny_delete', value: boolean) {
  state.value = name
  set({ protections: setProtection(flow.value, name, key, value) })
}
watch(states, (names) => {
  if (!names.includes(state.value)) state.value = flow.value.initial
})
const available = computed(() => actionsAt(flow.value, state.value))
const needed = computed(() =>
  props.tabs.filter((tab) => available.value.some((a) => a.require_id === tab.id)),
)
function locks(to: string) {
  return props.rules
    .filter(
      (r) =>
        r.enabled && r.kind === 'lock' && r.source_id === flow.value.field_id && r.match === to,
    )
    .map((r) => r.name)
    .join(' / ')
}
function blocked(a: DocumentAction) {
  if (a.handlers?.length && !assigned.value) return 'notAssigned'
  if (a.button_code && !permission.value) return 'denied'
  if (a.require_id && !present.value.includes(a.require_id)) return 'blocked'
  return ''
}
function reset() {
  state.value = flow.value.initial
  present.value = props.tabs.map((tab) => tab.id)
  permission.value = true
  assigned.value = true
}
watch(() => flow.value.initial, reset, { immediate: true })
watch(
  () => flow.value.actions.length,
  (n) => {
    index.value = Math.max(0, Math.min(n - 1, index.value))
  },
)
function set(values: Partial<DocumentFlow>) {
  emit('change', { ...flow.value, ...values })
}
function clear() {
  protecting.value = false
  emit('change', blank())
}
function changeRequirement(id: number) {
  const rule = selected.value?.reminder
  if (!id && rule?.missing) {
    edit({ require_id: id, reminder: rule.deadline ? { ...rule, missing: false } : undefined })
  } else edit({ require_id: id })
}
function edit(values: Partial<DocumentAction>) {
  set({ actions: flow.value.actions.map((a, i) => (i === index.value ? { ...a, ...values } : a)) })
}
function add() {
  protecting.value = false
  const actions = flow.value.actions
  index.value = actions.length
  set({
    actions: [...actions, { name: '', from: actions.at(-1)?.to || flow.value.initial, to: '' }],
  })
}
function remove() {
  set({ actions: flow.value.actions.filter((_, i) => i !== index.value) })
}
</script>

<style scoped lang="scss">
.flow-studio {
  display: grid;
  flex: 1;
  min-height: 0;
  grid-template-columns: minmax(248px, 25%) minmax(320px, 1fr) minmax(265px, 28%);
  grid-template-rows: auto minmax(0, 1fr);
  color: var(--app-text-strong);
  overflow-wrap: anywhere;
}
.setup,
.pair,
.heading,
.result {
  display: flex;
  align-items: center;
  gap: 12px;
}
.setup {
  grid-column: 1/-1;
  padding: 16px 22px;
  border-bottom: 1px solid var(--app-border);
  gap: 20px;
  background: var(--app-surface-muted);
}
.setup .q-field {
  width: 250px;
  max-width: 30%;
}
.setup .q-btn {
  margin-left: auto;
}
nav,
main,
aside {
  min-width: 0;
  overflow: auto;
  padding: 0 20px 20px;
}
nav {
  border-right: 1px solid var(--app-border);
  padding: 0 12px 16px;
}
main {
  padding: 0 28px 24px;
}
aside {
  border-left: 1px solid var(--app-border);
  background: var(--app-surface-muted);
}
.heading,
.result {
  justify-content: space-between;
}
.heading {
  min-height: 64px;
  font-size: 15px;
}
.heading .q-btn,
.result .q-btn {
  padding-inline: 8px;
}
nav .heading {
  padding: 0 4px;
}
.sequence {
  display: grid;
  place-items: center;
  width: 24px;
  height: 24px;
  border-radius: 50%;
  color: var(--q-primary);
  background: var(--app-primary-soft);
  font-weight: 600;
}
.q-item {
  padding: 12px;
  border-radius: 5px;
}
.q-item :deep(.q-item__section--avatar) {
  min-width: 36px;
  padding-right: 10px;
}
.q-item--active {
  background: var(--app-primary-soft);
}
.q-item--active .sequence {
  background: var(--q-primary);
  color: white;
}
.q-item :deep(.q-item__label--caption) {
  margin-top: 5px;
  color: var(--app-text-muted);
}
.pair .q-field {
  flex: 1;
  min-width: 0;
}
.sub {
  display: block;
  margin: 24px 0 15px;
  padding-top: 20px;
  border-top: 1px solid var(--app-border);
  font-size: 14px;
}
.q-field + .q-field:not(.setup .q-field),
.pair,
aside .q-checkbox {
  margin-top: 16px;
}
aside .q-checkbox {
  display: flex;
  width: fit-content;
}
.empty {
  display: grid;
  justify-items: center;
  gap: 12px;
  color: var(--app-text-muted);
  padding: 36px 8px;
}
.issue {
  padding: 12px;
  margin-top: 16px;
  border-left: 3px solid var(--q-warning);
  background: var(--app-surface-muted);
}
.protection-table {
  th,
  td {
    padding: 6px;
    white-space: normal;
    overflow-wrap: anywhere;
  }
  th {
    background: var(--app-surface-muted);
    color: var(--app-text-muted);
  }
  th:not(:first-child) {
    width: 29%;
  }
  .q-btn {
    max-width: 100%;
    text-align: left;
  }
  .simulated {
    background: var(--app-primary-soft);
  }
}
.operation-summary {
  display: flex;
  gap: 8px 16px;
  flex-wrap: wrap;
  margin: 16px 0;
  color: var(--app-text-muted);
  font-size: 13px;
  .restricted {
    color: var(--app-text-strong);
    font-weight: 600;
  }
}
.trial {
  margin-top: 20px;
  border-top: 1px solid var(--app-border);
  padding-top: 16px;
}
.result,
.locks {
  margin-top: 12px;
}
.ready {
  color: #13825f;
}
.locks {
  font-size: 12px;
}
@media (max-width: 900px) {
  .flow-studio {
    display: block;
    overflow: auto;
  }
  .setup {
    flex-wrap: wrap;
    gap: 10px;
    padding: 12px;
  }
  .setup .q-field {
    width: 100%;
    max-width: none;
    order: 2;
  }
  nav,
  main,
  aside {
    padding: 0 14px 16px;
    border: 0;
    border-bottom: 1px solid var(--app-border);
  }
}
</style>

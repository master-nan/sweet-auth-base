<template>
  <q-dialog :model-value="true" @hide="emit('close')">
    <q-card flat class="readiness">
      <header>
        <q-icon name="fact_check" color="primary" size="24px" />
        <strong>{{ t('readiness.title') }} · {{ table.table_name }}</strong>
        <q-space />
        <q-btn round dense flat icon="close" v-close-popup :aria-label="t('ui.close')" />
      </header>
      <div class="filters">
        <q-select
          v-if="canSimulate"
          v-model="subject"
          class="subject"
          option-value="id"
          :options="roles"
          :label="t('readiness.subject')"
          outlined
          dense
          options-dense
          use-input
          input-debounce="250"
          @filter="searchRoles"
        >
          <template #prepend
            ><q-icon :name="subject.id ? 'groups' : 'person_outline'" size="19px"
          /></template>
        </q-select>
        <span v-else class="muted">{{ t('readiness.account') }}</span>
        <q-tabs
          v-model="scene"
          class="scenes"
          dense
          no-caps
          narrow-indicator
          align="left"
          active-color="primary"
          :aria-label="t('readiness.scene')"
        >
          <q-tab v-for="name in scenes" :key="name" :name="name" :label="actionLabel(name)" />
        </q-tabs>
      </div>
      <q-banner v-if="roleError" dense class="text-negative" role="alert">{{
        t('readiness.roleError')
      }}</q-banner>
      <div v-if="scene === 'update' && hasLines" class="lines">
        <span class="muted">{{ t('readiness.updateLines') }}</span>
        <q-checkbox v-model="addLines" dense :label="t('readiness.addLines')" />
        <q-checkbox v-model="removeLines" dense :label="t('readiness.removeLines')" />
      </div>
      <q-linear-progress v-if="busy" indeterminate :aria-label="t('readiness.checking')" />
      <section aria-live="polite">
        <q-banner v-if="error" dense class="text-negative" role="alert">{{ error }}</q-banner>
        <template v-else-if="!busy && rows.length">
          <div class="summary">
            <q-icon
              :name="issues ? 'error_outline' : 'check_circle'"
              :color="issues ? 'orange-9' : 'positive'"
              size="22px"
            />
            <strong>{{
              t(issues ? 'readiness.issues' : 'readiness.passed', { n: issues || rows.length })
            }}</strong>
            <q-space />
            <q-toggle v-if="issues" v-model="onlyIssues" dense :label="t('readiness.problems')" />
          </div>
          <table>
            <thead>
              <tr>
                <th>{{ t('readiness.table') }}</th>
                <th>{{ t('readiness.menu') }}</th>
                <th v-for="action in actions" :key="action">{{ actionLabel(action) }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="row in displayed" :key="row.table_code + ':' + row.menu_code">
                <th scope="row">
                  <div class="object">
                    <span class="kind">{{ t('readiness.' + row.kind) }}</span>
                    <strong>{{ row.table_name || row.table_code }}</strong>
                  </div>
                  <div v-if="row.table_name" class="muted">{{ row.table_code }}</div>
                </th>
                <td class="menu">
                  <span v-if="row.menu">{{ row.menu }}</span>
                  <span v-if="row.status !== 'ok'" class="text-negative status">
                    {{ t('readiness.' + row.status) }}
                  </span>
                  <div v-if="row.menu_code" class="muted">{{ row.menu_code }}</div>
                </td>
                <td
                  v-for="action in actions"
                  :key="action"
                  class="action"
                  :class="{ unused: !row.required.includes(action) }"
                >
                  <span class="mobile-label">{{ actionLabel(action) }}</span>
                  <q-icon
                    v-if="!row.actions && row.required.includes(action)"
                    name="lock_outline"
                    color="negative"
                    size="18px"
                    role="img"
                    :aria-label="actionLabel(action) + ': ' + t('readiness.' + row.status)"
                  >
                    <q-tooltip
                      >{{ actionLabel(action) }} · {{ t('readiness.' + row.status) }}</q-tooltip
                    >
                  </q-icon>
                  <q-icon
                    v-else-if="row.actions?.[action] === 'ok'"
                    name="check_circle_outline"
                    size="19px"
                    color="positive"
                    role="img"
                    :aria-label="t('readiness.ok')"
                  />
                  <span
                    v-else-if="row.actions?.[action]"
                    :class="row.actions[action] === 'viaUpdate' ? 'muted' : 'text-negative'"
                    >{{ t('readiness.' + row.actions[action]) }}</span
                  >
                  <span v-else class="muted">-</span>
                </td>
              </tr>
            </tbody>
          </table>
          <p v-for="hint in hints" :key="hint" class="muted">{{ t(hint) }}</p>
        </template>
      </section>
      <footer>
        <div class="muted scope">{{ t('readiness.scope') }}</div>
        <q-btn
          v-if="!busy && issues"
          flat
          no-caps
          color="primary"
          icon="content_copy"
          :label="t('readiness.copy')"
          @click="copyIssues"
        />
        <q-btn
          outline
          no-caps
          color="primary"
          icon="refresh"
          :label="t('readiness.retry')"
          :loading="busy"
          @click="run"
        />
      </footer>
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { computed, ref, shallowRef, watch } from 'vue'
import { copyToClipboard, useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import { usePageButtons } from '@/composables/page-buttons'
import { useRoleApi } from '@/api/services/sys-role'
import {
  useTableApi,
  type ModuleAccess,
  type ModuleAction,
  type ModuleReadinessQuery,
  type Table,
} from '@/api/services/sys-table'
const props = defineProps<{ table: Pick<Table, 'id' | 'table_name'> }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const api = useTableApi()
const q = useQuasar()
const rolesApi = useRoleApi()
const { hasGrantedCapability } = usePageButtons('system_role')
const canSimulate = computed(() =>
  ['system_role_query', 'system_role_detail', 'system_role_permission_button_query'].every(
    hasGrantedCapability,
  ),
)
type Subject = { id: number; label: string }
const account = computed(() => ({ id: 0, label: t('readiness.account') }))
const subject = ref<Subject>(account.value)
const roles = shallowRef<Subject[]>([])
const roleError = ref(false)
async function searchRoles(keyword: string, update: (callback: () => void) => void) {
  if (!canSimulate.value) return
  try {
    const response = await rolesApi.queryRole(
      {
        page: 1,
        num: 100,
        table_code: 'sys_role',
        expressions: [],
        include_deleted: false,
        quick_query: { keyword: keyword.trim() },
      },
      true,
    )
    if (!response.success || !Array.isArray(response.data)) throw new Error()
    update(() => {
      roleError.value = false
      roles.value = [
        account.value,
        ...response.data
          .filter((r) => r.state !== false)
          .map((r) => ({ id: r.id, label: t('readiness.role', { name: r.name }) })),
      ]
    })
  } catch {
    update(() => {
      roleError.value = true
      roles.value = [account.value]
    })
  }
}

const scenes = ['all', 'detail', 'create', 'update', 'delete'] as const
const scene = ref<(typeof scenes)[number]>('all')
const addLines = ref(false)
const removeLines = ref(false)
const onlyIssues = ref(false)
const rows = shallowRef<ModuleAccess[]>([])
const busy = ref(false)
const error = ref('')
const hasLines = computed(() => rows.value.some((r) => r.kind === 'detail'))
const query = computed<ModuleReadinessQuery>(() => ({
  ...(subject.value.id ? { role_id: subject.value.id } : {}),
  ...(scene.value !== 'all' ? { scene: scene.value } : {}),
  ...(scene.value === 'update'
    ? { add_lines: addLines.value, remove_lines: removeLines.value }
    : {}),
}))
const order: ModuleAction[] = ['query', 'detail', 'create', 'update', 'delete']
const actions = computed(() => order.filter((a) => rows.value.some((r) => r.required.includes(a))))
const actionLabel = (action: ModuleAction | 'all') =>
  t('readiness.' + (action === 'detail' ? 'view' : action))
const needed = (row: ModuleAccess) =>
  t('readiness.need', { actions: row.required.map(actionLabel).join(' / ') })
const missing = (row: ModuleAccess) =>
  row.required.filter((a) => row.actions?.[a] !== 'ok' && row.actions?.[a] !== 'viaUpdate')
const problems = computed(() =>
  rows.value.filter((r) => r.status !== 'ok' || missing(r).length > 0),
)
const issues = computed(() => problems.value.length)
const hints = computed(() => [
  ...new Set(
    problems.value.map((r) => (r.actions ? 'readiness.buttons' : 'readiness.fix.' + r.status)),
  ),
])
const displayed = computed(() => (onlyIssues.value && issues.value ? problems.value : rows.value))

async function copyIssues() {
  const title = [props.table.table_name, subject.value.label, actionLabel(scene.value)]
  if (scene.value === 'update' && hasLines.value) {
    if (addLines.value) title.push(t('readiness.addLines'))
    if (removeLines.value) title.push(t('readiness.removeLines'))
  }
  const notes = problems.value.map((r) => {
    const reason =
      r.status === 'ok'
        ? missing(r)
            .map((a) => actionLabel(a) + ': ' + t('readiness.' + r.actions?.[a]))
            .join(' / ')
        : t('readiness.' + r.status) + ' · ' + needed(r)
    return [r.table_name, r.table_code, r.menu, r.menu_code, reason].filter(Boolean).join(' · ')
  })
  try {
    await copyToClipboard([title.join(' · '), ...notes].join('\n'))
    q.notify({ type: 'positive', message: t('readiness.copied') })
  } catch {
    q.notify({ type: 'negative', message: t('ui.copyFailed') })
  }
}

// Role and scene can change while a previous check is still in flight.
let sequence = 0
async function run() {
  const current = ++sequence
  busy.value = true
  error.value = ''
  try {
    const results = await api.moduleReadiness(props.table.id, query.value)
    if (current !== sequence) return
    if (!Array.isArray(results) || !results.length || results.some((r) => !r.required?.length))
      throw new Error(t('readiness.failed'))
    rows.value = results
  } catch (e) {
    if (current !== sequence) return
    rows.value = []
    error.value = e instanceof Error ? e.message : t('readiness.failed')
  } finally {
    if (current === sequence) busy.value = false
  }
}
watch(
  query,
  () => {
    onlyIssues.value = false
    void run()
  },
  { immediate: true },
)
</script>
<style scoped lang="scss">
.readiness {
  width: 1040px;
  height: min(660px, 90dvh);
  max-width: 96vw;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  color: var(--app-text-strong);
  background: var(--app-surface);
  overflow-wrap: anywhere;
}
header,
footer,
.filters,
.lines,
.summary,
.object {
  display: flex;
  align-items: center;
  gap: 8px;
}
header,
footer,
section {
  padding: 12px 20px;
}
header {
  font-size: 16px;
  border-bottom: 1px solid var(--app-border);
}
.filters,
.lines {
  padding: 12px 20px;
  gap: 16px;
  flex-wrap: wrap;
  border-bottom: 1px solid var(--app-border);
}
.subject {
  width: min(300px, 100%);
}
.scenes {
  min-width: 0;
  max-width: 100%;
}
.scenes :deep(.q-tab) {
  padding: 0 14px;
}
.lines {
  font-size: 13px;
  gap: 20px;
  background: var(--app-surface-muted);
}
.scope {
  flex: 1;
  min-width: 220px;
}
footer {
  border-top: 1px solid var(--app-border);
  justify-content: space-between;
  flex-wrap: wrap;
}
section {
  overflow: auto;
  min-height: 0;
  flex: 1;
}
.status {
  margin-inline-start: 5px;
  font-size: 12px;
}
.menu .muted {
  font-size: 12px;
}
.summary {
  margin: 2px 0 16px;
  flex-wrap: wrap;
}
.muted,
.kind {
  color: var(--app-text-muted);
  font-size: 13px;
  font-weight: 400;
}
.kind {
  font-size: 12px;
  flex: none;
  color: var(--q-primary);
}
table {
  border-collapse: collapse;
  width: 100%;
  table-layout: fixed;
  font-size: 13px;
}
td,
th {
  padding: 9px 6px;
  text-align: center;
  border-bottom: 1px solid var(--app-border);
}
th:first-child,
th:nth-child(2),
.menu {
  text-align: left;
}
th:first-child {
  width: 24%;
  padding-left: 12px;
}
th:nth-child(2) {
  width: 21%;
}
thead th {
  background: var(--app-surface-muted);
  position: sticky;
  top: -12px;
  z-index: 1;
}
tbody th .muted {
  font-size: 12px;
  margin-top: 3px;
}
.mobile-label {
  display: none;
}
p {
  margin: 14px 0 0;
}
@media (max-width: 760px) {
  .readiness {
    height: 94dvh;
  }
  .filters,
  .lines {
    padding: 8px 12px;
    gap: 10px;
  }
  .subject,
  .scenes {
    width: 100%;
  }
  .scenes :deep(.q-tab) {
    padding: 0 6px;
    min-width: 0;
  }
  .scope {
    flex-basis: 100%;
    font-size: 12px;
  }
  header,
  footer,
  section {
    padding: 12px;
  }
  thead,
  .unused {
    display: none;
  }
  table,
  tbody {
    display: block;
  }
  tr {
    display: flex;
    flex-wrap: wrap;
    border-top: 1px solid var(--app-border);
    padding: 12px 0;
    gap: 10px;
  }
  td,
  th,
  th:first-child {
    padding: 0;
    border: 0;
  }
  th:first-child,
  .menu {
    width: calc(50% - 5px);
  }
  .menu {
    text-align: right;
  }
  .mobile-label {
    display: block;
    color: var(--app-text-muted);
    font-size: 12px;
    margin-bottom: 3px;
  }
  .action {
    min-width: 44px;
  }
  footer {
    justify-content: flex-end;
  }
}
</style>

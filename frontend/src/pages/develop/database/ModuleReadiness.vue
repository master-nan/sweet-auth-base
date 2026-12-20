<template>
  <q-dialog :model-value="true" @hide="emit('close')">
    <q-card flat class="readiness">
      <header>
        <q-icon name="fact_check" color="primary" size="24px" />
        <strong>{{ t('readiness.title') }} · {{ table.table_name }}</strong>
        <q-space />
        <q-btn round dense flat icon="close" v-close-popup :aria-label="t('ui.close')" />
      </header>
      <q-linear-progress v-if="busy" indeterminate />
      <section aria-live="polite">
        <q-banner v-if="error" dense class="text-negative" role="alert">{{ error }}</q-banner>
        <template v-else-if="rows.length">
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
            <span class="muted">{{ t('readiness.account') }}</span>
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
              <tr v-for="(row, index) in rows" :key="index">
                <th scope="row">
                  <div class="object">
                    <span class="kind">{{ t('readiness.' + row.kind) }}</span>
                    <strong>{{ row.table_name || row.table_code }}</strong>
                  </div>
                  <div v-if="row.table_name" class="muted">{{ row.table_code }}</div>
                </th>
                <td class="menu">
                  <span v-if="row.menu">{{ row.menu }}</span>
                  <div v-if="row.status !== 'ok'" class="text-negative">
                    {{ t('readiness.' + row.status) }}
                  </div>
                </td>
                <td v-if="!row.actions" :colspan="actions.length" class="hint muted">
                  {{ t('readiness.fix.' + row.status) }}
                </td>
                <template v-else>
                  <td
                    v-for="action in actions"
                    :key="action"
                    class="action"
                    :class="{ unused: !row.actions[action] }"
                  >
                    <span class="mobile-label">{{ actionLabel(action) }}</span>
                    <q-icon
                      v-if="row.actions[action] === 'ok'"
                      name="check_circle_outline"
                      size="19px"
                      color="positive"
                      role="img"
                      :aria-label="t('readiness.ok')"
                    />
                    <span
                      v-else-if="row.actions[action]"
                      :class="row.actions[action] === 'viaUpdate' ? 'muted' : 'text-negative'"
                      >{{ t('readiness.' + row.actions[action]) }}</span
                    >
                    <span v-else class="muted">-</span>
                  </td>
                </template>
              </tr>
            </tbody>
          </table>
          <p v-if="actionIssues" class="muted">{{ t('readiness.buttons') }}</p>
        </template>
      </section>
      <footer>
        <div class="muted">{{ t('readiness.scope') }}</div>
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
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useI18n } from 'vue-i18n'
import {
  useTableApi,
  type ModuleAccess,
  type ModuleAction,
  type Table,
} from '@/api/services/sys-table'
const props = defineProps<{ table: Pick<Table, 'id' | 'table_name'> }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const api = useTableApi()
const rows = shallowRef<ModuleAccess[]>([])
const busy = ref(false)
const error = ref('')
const actions: ModuleAction[] = ['query', 'detail', 'create', 'update', 'delete']
const actionLabel = (action: ModuleAction) =>
  t('readiness.' + (action === 'detail' ? 'view' : action))
const actionIssues = computed(
  () =>
    rows.value.filter((row) =>
      Object.values(row.actions ?? {}).some((status) => status !== 'ok' && status !== 'viaUpdate'),
    ).length,
)
const issues = computed(
  () => rows.value.filter((row) => row.status !== 'ok').length + actionIssues.value,
)
async function run() {
  if (busy.value) return
  busy.value = true
  error.value = ''
  rows.value = []
  try {
    const results = await api.moduleReadiness(props.table.id)
    if (!Array.isArray(results) || !results.length) throw new Error(t('readiness.failed'))
    rows.value = results
  } catch (e) {
    error.value = e instanceof Error ? e.message : t('readiness.failed')
  } finally {
    busy.value = false
  }
}
onMounted(run)
</script>
<style scoped lang="scss">
.readiness {
  width: 960px;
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
.summary,
.object {
  display: flex;
  align-items: center;
  gap: 8px;
}
header,
footer,
section {
  padding: 16px 20px;
}
header {
  font-size: 16px;
  border-bottom: 1px solid var(--app-border);
}
footer {
  border-top: 1px solid var(--app-border);
  justify-content: space-between;
  flex-wrap: wrap;
}
section {
  overflow: auto;
  min-height: 92px;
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
  padding: 12px 6px;
  text-align: center;
  border-bottom: 1px solid var(--app-border);
}
th:first-child,
th:nth-child(2),
.menu,
.hint {
  text-align: left;
}
th:first-child {
  width: 25%;
  padding-left: 12px;
}
th:nth-child(2) {
  width: 18%;
}
thead th {
  background: var(--app-surface-soft, rgba(126, 136, 152, 0.08));
}
tbody th .muted {
  font-size: 12px;
  margin-top: 3px;
}
.hint {
  font-size: 13px;
}
.mobile-label {
  display: none;
}
p {
  margin: 14px 0 0;
}
@media (max-width: 760px) {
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

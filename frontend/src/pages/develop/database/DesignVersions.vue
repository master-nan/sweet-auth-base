<template>
  <q-dialog :model-value="true" :persistent="saving" @hide="emit('close')">
    <q-card flat class="versions">
      <header>
        <q-icon name="history" color="primary" size="24px" />
        <strong>{{ t('versions.title') }} · {{ table.table_name }}</strong>
        <q-space />
        <q-btn
          v-if="canEdit"
          class="bookmark"
          unelevated
          no-caps
          color="primary"
          icon="bookmark_add"
          :label="t('versions.save')"
          :aria-label="t('versions.save')"
          :disable="busy"
          @click="bookmark"
        />
        <q-btn
          flat
          dense
          round
          icon="refresh"
          :aria-label="t('versions.refresh')"
          :disable="busy"
          @click="load()"
          ><q-tooltip>{{ t('versions.refresh') }}</q-tooltip></q-btn
        >
        <q-btn
          flat
          dense
          round
          icon="close"
          :aria-label="t('ui.close')"
          :disable="saving"
          v-close-popup
        />
      </header>
      <q-linear-progress v-if="busy" indeterminate />
      <div v-if="error" class="problem text-negative" role="alert">{{ error }}</div>
      <div v-if="items.length" class="workspace">
        <aside>
          <strong class="side-title">{{ t('versions.timeline') }}</strong>
          <q-list>
            <q-item
              v-for="item in items"
              :key="item.number"
              clickable
              :disable="busy"
              :active="to === item.number"
              active-class="selected"
              @click="choose(item.number)"
            >
              <q-item-section>
                <q-item-label class="meta">
                  <b>V{{ item.number }}</b>
                  <q-badge v-if="item.number === active" outline color="positive">{{
                    t('versions.now')
                  }}</q-badge>
                  <q-space />
                  <small>{{ t('versions.reason.' + item.reason) }}</small>
                </q-item-label>
                <q-item-label class="note">{{ description(item) }}</q-item-label>
                <q-item-label caption
                  >{{ item.gmt_create }} ·
                  {{ item.createName || t('versions.system') }}</q-item-label
                >
              </q-item-section>
            </q-item>
          </q-list>
          <q-btn
            v-if="more"
            flat
            no-caps
            color="primary"
            class="full-width"
            :disable="busy"
            :label="t('versions.more')"
            @click="load(true)"
          />
        </aside>
        <main>
          <div class="compare">
            <q-select
              outlined
              dense
              emit-value
              map-options
              :label="t('versions.from')"
              :model-value="from"
              :options="options"
              :disable="busy"
              @update:model-value="changeFrom"
            />
            <q-icon name="arrow_forward" color="primary" size="19px" />
            <q-select
              outlined
              dense
              emit-value
              map-options
              :label="t('versions.to')"
              :model-value="to"
              :options="options.slice(1)"
              :disable="busy"
              @update:model-value="choose"
            >
              <template v-if="more" #after-options>
                <q-btn
                  flat
                  no-caps
                  color="primary"
                  class="full-width"
                  :disable="busy"
                  :label="t('versions.more')"
                  @click="load(true)"
                />
              </template>
            </q-select>
          </div>
          <template v-if="review">
            <div v-if="!review.compatible" role="alert" class="problem text-negative">
              {{ t('versions.blocked') }}
            </div>
            <div v-if="!review.changes.length" class="empty">
              <q-icon
                :name="review.compatible ? 'check_circle_outline' : 'warning_amber'"
                size="32px"
              />
              {{ t(review.compatible ? 'versions.same' : 'versions.structural') }}
            </div>
            <template v-else>
              <q-tabs
                v-model="area"
                align="left"
                dense
                no-caps
                active-color="primary"
                outside-arrows
                mobile-arrows
              >
                <q-tab name="all" :label="t('versions.all') + ' ' + review.changes.length" />
                <q-tab
                  v-for="group in groups"
                  :key="group"
                  :name="group"
                  :label="t('transfer.' + group)"
                />
              </q-tabs>
              <div class="scroll-area">
                <table>
                  <thead>
                    <tr>
                      <th>{{ t('transfer.area') }}</th>
                      <th>{{ from ? 'V' + from : t('versions.current') }}</th>
                      <th>V{{ to }}</th>
                    </tr>
                  </thead>
                  <tbody>
                    <tr v-for="(r, i) in rows" :key="i">
                      <th scope="row">
                        <div>
                          <span class="area">{{ t('transfer.' + r.area) }}</span
                          >{{ t('versions.key.' + r.key) }}
                        </div>
                        <small>{{ r.object }}</small>
                      </th>
                      <td>
                        <small class="narrow">{{ from ? 'V' + from : t('versions.current') }}</small
                        >{{ value(r.key, r.before) }}
                      </td>
                      <td>
                        <small class="narrow">V{{ to }}</small
                        >{{ value(r.key, r.after) }}
                      </td>
                    </tr>
                  </tbody>
                </table>
              </div>
            </template>
          </template>
          <q-btn
            v-else-if="error"
            flat
            no-caps
            color="primary"
            icon="refresh"
            :label="t('versions.refresh')"
            @click="compare"
          />
          <footer>
            <span>{{ t('versions.scope') }}</span>
            <q-space />
            <q-btn
              v-if="from"
              outline
              no-caps
              color="primary"
              icon="compare_arrows"
              :disable="busy"
              :label="t('versions.live')"
              @click="changeFrom(0)"
            />
            <q-btn
              v-else-if="canEdit"
              unelevated
              no-caps
              color="primary"
              icon="restore"
              :disable="busy || !review?.compatible || !review.changes.length"
              :label="t('versions.restore', { n: to })"
              @click="restore"
            />
          </footer>
        </main>
      </div>
      <div v-else-if="!busy && !error" class="empty">
        <q-icon name="history" size="36px" />{{ t('versions.empty') }}
      </div>
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import {
  useTableApi,
  type Table,
  type DesignVersion,
  type VersionComparison,
} from '@/api/services/sys-table'
const props = defineProps<{ table: Pick<Table, 'id' | 'table_name'>; canEdit: boolean }>()
const emit = defineEmits<{ close: []; restored: [] }>()
const api = useTableApi(),
  q = useQuasar()
const i18n = useI18n()
const { t } = i18n
const items = shallowRef<DesignVersion[]>([])
const active = ref(0),
  more = ref(false),
  from = ref(0),
  to = ref(0),
  area = ref('all')
const review = shallowRef<VersionComparison>()
const busy = ref(false),
  saving = ref(false),
  error = ref('')
const groups = computed(() => Array.from(new Set(review.value?.changes.map((r) => r.area))))
const rows = computed(() =>
  review.value?.changes.filter((r) => area.value === 'all' || area.value === r.area),
)
function description(item: DesignVersion) {
  if (item.source) return t('versions.restoredFrom', { n: item.source })
  return item.note || t('versions.note.' + item.reason)
}
const options = computed(() => [
  { label: t('versions.current'), value: 0 },
  ...items.value.map((v) => ({ label: 'V' + v.number + ' · ' + description(v), value: v.number })),
])
function value(key: string, raw: string) {
  if (!raw) return t('transfer.none')
  if (key === 'prefix') return raw
  if (key === 'base_date') return raw === 'gmt_create' ? t('reminder.created') : raw
  if (key === 'date_format') return t('transfer.date_' + raw)
  if (key === 'reset') return t('transfer.reset_' + raw)
  if (
    [
      'title',
      'label',
      'message',
      'match',
      'initial',
      'from',
      'to',
      'button_code',
      'field_name',
      'document_tab',
      'fields',
      'field',
      'dict_code',
      'tab',
      'source',
      'reference_key',
      'quantity_field',
      'price_field',
      'amount_field',
      'left',
      'right',
    ].includes(key)
  )
    return raw
  if (raw === 'true' || raw === 'false') return t(raw === 'true' ? 'versions.yes' : 'versions.no')
  if (key === 'columns') return t('transfer.columns', { n: raw })
  if (key === 'linkage_config') {
    try {
      return JSON.stringify(JSON.parse(raw), null, 2)
    } catch {
      return raw
    }
  }
  return i18n.te('transfer.' + raw) ? t('transfer.' + raw) : raw
}
function fail(e: unknown) {
  review.value = undefined
  error.value = e instanceof Error ? e.message : t('versions.error')
}
async function load(append = false) {
  if (busy.value) return
  busy.value = true
  error.value = ''
  try {
    const data = await api.designVersions(props.table.id, append ? items.value.at(-1)?.number : 0)
    if (!data?.versions) throw new Error(t('versions.error'))
    more.value = data.more
    if (append) {
      items.value = [...items.value, ...data.versions]
      return
    }
    items.value = data.versions
    active.value = data.active
    from.value = 0
    to.value = (items.value.find((v) => v.number !== data.active) || items.value[0])?.number ?? 0
  } catch (e) {
    fail(e)
    return
  } finally {
    busy.value = false
  }
  if (to.value) await compare()
}
async function compare() {
  if (busy.value) return
  review.value = undefined
  busy.value = true
  error.value = ''
  area.value = 'all'
  try {
    const result = await api.compareDesignVersions(props.table.id, from.value, to.value)
    if (!result?.revision || !Array.isArray(result.changes)) throw new Error(t('versions.error'))
    review.value = result
  } catch (e) {
    fail(e)
  } finally {
    busy.value = false
  }
}
function choose(n: number) {
  if (busy.value) return
  to.value = n
  void compare()
}
function changeFrom(n: number) {
  if (busy.value) return
  from.value = n
  void compare()
}
function bookmark() {
  q.dialog({
    title: t('versions.save'),
    prompt: {
      model: '',
      label: t('versions.name'),
      maxlength: 120,
      isValid: (v: string) => !!v.trim() && v.trim().length <= 120,
    },
    cancel: true,
    ok: { label: t('versions.save') },
  }).onOk((note: string) => {
    void save({ mode: 'manual', note: note.trim() })
  })
}
function restore() {
  const checked = review.value,
    n = to.value
  if (from.value || !checked?.compatible || !checked.changes.length) return
  const label = t('versions.restore', { n })
  q.dialog({
    title: label,
    message: t('versions.confirm', { n, name: props.table.table_name }),
    cancel: true,
    ok: { label, color: 'primary' },
  }).onOk(() => {
    if (checked === review.value && n === to.value && !from.value)
      void save({ mode: 'restore', number: n, revision: checked.revision })
  })
}
async function save(edit: Parameters<typeof api.saveDesignVersion>[1]) {
  if (busy.value || !props.canEdit) return
  busy.value = saving.value = true
  error.value = ''
  try {
    if (!(await api.saveDesignVersion(props.table, edit))) throw new Error(t('versions.error'))
    if (edit.mode === 'restore') emit('restored')
    q.notify({
      type: 'positive',
      message: t(edit.mode === 'restore' ? 'versions.restored' : 'versions.saved'),
    })
  } catch (e) {
    fail(e)
    return
  } finally {
    busy.value = saving.value = false
  }
  await load()
}
onMounted(() => load())
</script>
<style scoped lang="scss">
.versions {
  width: 1120px;
  max-width: 96vw;
  height: min(780px, 90vh);
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--app-surface);
  color: var(--app-text-strong);
}
header,
footer,
.meta,
.compare,
.empty {
  display: flex;
  align-items: center;
  gap: 10px;
}
header {
  padding: 14px 18px;
  border-bottom: 1px solid var(--app-border);
  font-size: 16px;
  flex-wrap: wrap;
}
header strong {
  overflow-wrap: anywhere;
}
.workspace {
  display: grid;
  grid-template-columns: 272px minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}
aside,
.scroll-area {
  overflow: auto;
}
aside {
  background: var(--app-surface-muted);
  border-right: 1px solid var(--app-border);
}
.side-title {
  display: block;
  padding: 16px 18px;
}
aside .q-item {
  border-top: 1px solid var(--app-border);
  padding: 14px 18px;
}
.selected {
  box-shadow: inset 3px 0 var(--q-primary);
  background: color-mix(in srgb, var(--q-primary) 8%, transparent);
}
.note {
  overflow-wrap: anywhere;
  font-weight: 500;
  line-height: 1.45 !important;
}
small,
footer {
  color: var(--app-text-muted);
  font-size: 12px;
  font-weight: 400;
}
main {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
}
.compare {
  display: grid;
  grid-template-columns: minmax(0, 1fr) auto minmax(0, 1fr);
  padding: 16px 20px;
}
.compare :deep(.q-field__native > span) {
  white-space: nowrap;
  overflow: hidden;
  text-overflow: ellipsis;
}
.q-tabs {
  border-bottom: 1px solid var(--app-border);
  padding: 0 8px;
  flex: none;
}
table {
  width: 100%;
  table-layout: fixed;
  border-spacing: 0;
  font-size: 13px;
}
th,
td {
  padding: 12px 16px;
  text-align: left;
  border-bottom: 1px solid var(--app-border);
  overflow-wrap: anywhere;
  white-space: pre-wrap;
}
th {
  font-weight: 500;
}
th:first-child {
  width: 36%;
}
thead th {
  position: sticky;
  top: 0;
  background: var(--app-surface-muted);
  z-index: 1;
}
.area {
  font-size: 12px;
  color: var(--q-primary);
  display: inline-block;
  margin-right: 9px;
}
tbody td:last-child {
  background: color-mix(in srgb, var(--q-positive) 4%, transparent);
}
tr:hover {
  background: var(--app-surface-muted);
}
.problem {
  padding: 10px 18px;
  overflow-wrap: anywhere;
}
.empty {
  flex: 1;
  justify-content: center;
  flex-direction: column;
  color: var(--app-text-muted);
  padding: 18px;
}
footer {
  margin-top: auto;
  border-top: 1px solid var(--app-border);
  padding: 14px 18px;
  flex-wrap: wrap;
}
footer span {
  flex: 1;
  min-width: 180px;
}
.narrow {
  display: none;
}
@media (max-width: 800px) {
  .versions {
    height: 92vh;
  }
  header {
    font-size: 14px;
    padding: 10px;
    gap: 6px;
    flex-wrap: nowrap;
  }
  header strong {
    min-width: 0;
    white-space: nowrap;
    text-overflow: ellipsis;
    overflow: hidden;
  }
  header .bookmark {
    padding: 4px 8px;
  }
  .bookmark :deep(.q-icon) {
    margin: 0;
  }
  .bookmark :deep(.block) {
    display: none;
  }
  .workspace {
    display: flex;
    flex-direction: column;
  }
  aside,
  .side-title {
    display: none;
  }
  main {
    flex: 1;
  }
  .compare {
    padding: 12px 10px;
    gap: 4px;
    grid-template-columns: minmax(0, 1fr);
  }
  .compare .q-icon {
    display: none;
  }
  .narrow {
    display: block;
    margin-bottom: 3px;
  }
  thead {
    display: none;
  }
  tr {
    display: grid;
    grid-template-columns: 1fr 1fr;
  }
  th:first-child {
    width: 100%;
    grid-column: 1/-1;
  }
  th,
  td {
    padding: 8px 10px;
  }
  footer {
    padding: 10px;
    justify-content: flex-end;
  }
}
</style>

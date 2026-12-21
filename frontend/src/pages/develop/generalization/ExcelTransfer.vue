<template>
  <q-dialog v-model="open" :persistent="busy" @hide="emit('close')">
    <q-card class="excel-dialog column no-wrap">
      <q-card-section class="row items-center no-wrap q-gutter-x-sm">
        <q-icon name="table_view" color="positive" size="24px" />
        <div class="col text-subtitle1 text-weight-bold ellipsis">
          {{ tableName }} · {{ t('excel.title') }}
        </div>
        <q-btn
          icon="close"
          flat
          round
          dense
          :aria-label="t('excel.close')"
          :disable="busy"
          @click="open = false"
        />
      </q-card-section>
      <q-separator />
      <q-card-section class="col scroll excel-body">
        <div class="row items-center q-gutter-sm q-mb-md">
          <q-btn
            v-if="canImport"
            outline
            color="primary"
            icon="file_download"
            :label="t('excel.template')"
            :disable="busy"
            @click="download(false)"
          />
          <q-btn
            v-if="canExport"
            :outline="canImport"
            unelevated
            color="primary"
            icon="ios_share"
            :label="t('excel.export')"
            :disable="busy"
            @click="download(true)"
          />
        </div>
        <q-file
          v-if="canImport"
          :model-value="file"
          outlined
          dense
          clearable
          accept=".xlsx"
          :max-file-size="8388608"
          :disable="busy || locked"
          :label="t('excel.file')"
          @update:model-value="choose"
          @rejected="failure = t('excel.size')"
        >
          <template #prepend><q-icon name="upload_file" /></template>
          <template #after
            ><span class="text-caption text-grey-7">{{ t('excel.limit') }}</span></template
          >
        </q-file>
        <q-linear-progress v-if="busy" indeterminate class="q-mt-sm" />
        <div v-if="failure" class="q-mt-md text-negative" role="alert">{{ failure }}</div>
        <template v-if="inspection && current && binding">
          <q-tabs
            outside-arrows
            v-model="active"
            dense
            align="left"
            active-color="primary"
            indicator-color="primary"
            no-caps
            inline-label
            class="sheet-tabs q-mt-md"
          >
            <q-tab v-for="(target, i) in inspection.targets" :key="target.relation_id" :name="i">
              <span class="ellipsis">{{ target.name }}</span>
              <q-badge
                class="q-ml-sm"
                :color="tabErrors(i) ? 'negative' : i === active ? 'primary' : 'grey-6'"
                :label="tabErrors(i) || sourceFor(i)?.count || 0"
              />
            </q-tab>
          </q-tabs>
          <div class="row items-center q-gutter-x-sm q-my-md">
            <q-select
              class="col"
              dense
              outlined
              options-dense
              :label="t('excel.sheet')"
              :model-value="binding.sheet"
              :options="sheetOptions"
              map-options
              emit-value
              :disable="frozen"
              @update:model-value="switchSheet"
            />
            <q-btn
              flat
              dense
              color="primary"
              icon="auto_fix_high"
              :disable="frozen || !source"
              :aria-label="t('excel.auto')"
              @click="switchSheet(binding.sheet)"
            >
              <q-tooltip>{{ t('excel.auto') }}</q-tooltip>
            </q-btn>
          </div>
          <div v-if="source" class="map-table">
            <div class="map-row map-head">
              <span>{{ t('excel.target') }}</span
              ><span>{{ t('excel.column') }}</span
              ><span>{{ t('excel.sample') }}</span>
            </div>
            <div class="map-row" v-for="field in current.fields" :key="field.code">
              <div>
                <div class="text-weight-medium">
                  <span v-if="field.required" class="text-negative" :title="t('excel.required')"
                    >* </span
                  >{{ field.label }}
                </div>
                <div class="text-caption muted">
                  {{ field.code === '$document' ? t('excel.key') : field.code }}
                  <span v-if="field.relation"> · {{ t('excel.relation') }}</span>
                </div>
              </div>
              <q-select
                outlined
                dense
                options-dense
                hide-bottom-space
                :aria-label="field.label"
                :model-value="binding.columns[field.code]"
                :options="columnOptions"
                map-options
                emit-value
                :disable="frozen"
                @update:model-value="setColumn(field.code, $event)"
              />
              <div class="sample">
                {{ source.sample[(binding.columns[field.code] || 0) - 1] || '-' }}
              </div>
            </div>
          </div>
          <div v-if="unused.length" class="text-caption q-mt-sm muted">
            {{ t('excel.unused', { names: unused.join(', ') }) }}
          </div>
          <q-checkbox
            v-if="unassigned.length"
            v-model="ignore"
            :disable="frozen"
            class="q-mt-sm"
            :label="t('excel.ignore', { names: unassigned.join(', ') })"
            @update:model-value="resetCheck"
          />
          <div v-if="result" ref="status" class="q-mt-md" role="status">
            <template v-if="result.errors">
              <div class="row items-center justify-between q-mb-sm">
                <strong class="text-negative">{{ t('excel.issues', { n: result.errors }) }}</strong>
                <q-btn
                  dense
                  flat
                  color="primary"
                  icon="download"
                  :label="t('excel.csv')"
                  @click="downloadIssues"
                />
              </div>
              <q-markup-table dense flat bordered wrap-cells class="issue-table">
                <thead>
                  <tr>
                    <th v-for="h in issueHeaders" :key="h" class="text-left">{{ h }}</th>
                  </tr>
                </thead>
                <tbody>
                  <tr v-for="(item, i) in result.issues" :key="i">
                    <td>{{ item.sheet }}</td>
                    <td>{{ item.row }}</td>
                    <td>{{ item.field || '-' }}</td>
                    <td>{{ item.message }}</td>
                  </tr>
                </tbody>
              </q-markup-table>
              <div v-if="result.errors > result.issues.length" class="text-caption">
                {{ t('excel.truncated') }}
              </div>
            </template>
            <div v-else class="row items-center q-gutter-x-sm">
              <q-icon color="positive" name="check_circle" size="22px" />
              <strong>{{ t(result.imported ? 'excel.done' : 'excel.pass') }}</strong>
              <span>{{ t('excel.count', { n: result.count, m: result.details }) }}</span>
            </div>
          </div>
        </template>
      </q-card-section>
      <q-separator />
      <q-card-actions align="right" class="q-pa-md">
        <q-btn flat :label="t('excel.close')" :disable="busy" @click="open = false" />
        <template v-if="canImport && !locked">
          <q-btn
            v-if="validated"
            flat
            color="primary"
            :label="t('excel.edit')"
            :disable="busy"
            @click="resetCheck"
          />
          <q-btn
            unelevated
            color="primary"
            :loading="busy"
            :disable="!ready"
            :label="validated ? t('excel.commit', { n: result?.count }) : t('excel.check')"
            :icon="validated ? 'publish' : 'fact_check'"
            @click="run(validated)"
          />
        </template>
      </q-card-actions>
    </q-card>
  </q-dialog>
</template>

<script setup lang="ts">
import { computed, nextTick, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { exportFile } from 'quasar'
import type { Query } from '@/types/global'
import {
  downloadExcel,
  inspectExcel,
  submitExcel,
  type ExcelInspection,
  type SheetMapping,
  type ExcelResult,
} from '@/api/services/generalization-excel'
import { columnName, issueCsv, mapSheet, matchWorkbook } from './excel-mapping'

const props = defineProps<{
  tableCode: string
  tableName: string
  menuId: number
  query: Query
  canImport: boolean
  canExport: boolean
}>()
const emit = defineEmits<{ close: []; imported: [] }>()
const { t } = useI18n()
const open = ref(true)
const scope = { table_code: props.tableCode, menu_id: props.menuId }
const busy = ref(false)
const status = ref<HTMLElement>()
const failure = ref('')
const uncertain = ref(false)
const file = ref<File | null>(null)
const inspection = ref<ExcelInspection>()
const mappings = ref<SheetMapping[]>([])
const result = ref<ExcelResult>()
const active = ref(0)
const ignore = ref(false)
const binding = computed(() => mappings.value[active.value])
const current = computed(() => inspection.value?.targets[active.value])
const sourceFor = (index: number) =>
  inspection.value?.sources.find((s) => s.name === mappings.value[index]?.sheet)
const source = computed(() => sourceFor(active.value))
const unassigned = computed(
  () =>
    inspection.value?.sources
      .filter((s) => s.count && !mappings.value.some((m) => m.sheet === s.name))
      .map((s) => s.name) || [],
)
const ready = computed(
  () => !!mappings.value[0]?.sheet && (!unassigned.value.length || ignore.value),
)
const locked = computed(() => !!result.value?.imported || uncertain.value)
const validated = computed(() => result.value?.errors === 0)
const frozen = computed(() => busy.value || locked.value || validated.value)
const unused = computed(
  () =>
    source.value?.headers.filter(
      (_, i) => !Object.values(binding.value?.columns || {}).includes(i + 1),
    ) || [],
)
const tabErrors = (index: number) =>
  result.value?.issues.filter((item) => item.sheet === mappings.value[index]?.sheet).length
const issueHeaders = computed(() =>
  ['sheet', 'row', 'target', 'message'].map((k) => t('excel.' + k)),
)
const sheetOptions = computed(() => [
  { label: t(active.value ? 'excel.none' : 'excel.more'), value: '' },
  ...(inspection.value?.sources || []).map((s) => ({
    label: s.name + ' · ' + t('excel.rows', { n: s.count }),
    value: s.name,
    disable: mappings.value.some((m, i) => i !== active.value && m.sheet === s.name),
  })),
])
const columnOptions = computed(() => [
  { label: t('excel.none'), value: 0 },
  ...(source.value?.headers || []).map((h, i) => ({
    label: columnName(i + 1) + ' · ' + h,
    value: i + 1,
  })),
])

function resetCheck() {
  result.value = undefined
  failure.value = ''
}
function switchSheet(name: string) {
  if (!current.value) return
  mappings.value[active.value] = mapSheet(
    current.value,
    inspection.value?.sources.find((s) => s.name === name),
  )
  ignore.value = false
  resetCheck()
}
function setColumn(code: string, index: number) {
  if (binding.value) binding.value.columns[code] = index
  resetCheck()
}

async function request(fn: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try {
    await fn()
  } catch (error) {
    failure.value = error instanceof Error ? error.message : t('excel.failed')
  } finally {
    busy.value = false
  }
}

async function choose(selected: File | null) {
  file.value = selected
  inspection.value = undefined
  mappings.value = []
  active.value = 0
  ignore.value = false
  resetCheck()
  if (!selected) return
  await request(async () => {
    inspection.value = await inspectExcel(scope, selected)
    mappings.value = matchWorkbook(inspection.value)
  })
}

async function run(commit: boolean) {
  const selected = file.value
  if (!selected || !ready.value || locked.value || commit !== validated.value) return
  await request(async () => {
    result.value = await submitExcel(
      scope,
      selected,
      mappings.value,
      ignore.value ? unassigned.value : [],
      commit,
    )
    if (result.value.imported) emit('imported')
    const index = mappings.value.findIndex((_, i) => tabErrors(i))
    if (index >= 0) active.value = index
  })
  await nextTick()
  status.value?.scrollIntoView({ block: 'nearest' })
  if (commit && failure.value) {
    uncertain.value = true
    failure.value += ' ' + t('excel.retry')
  }
}
async function download(filtered: boolean) {
  await request(async () => {
    const blob = await downloadExcel(scope, filtered ? props.query : undefined)
    if (exportFile(props.tableCode + (filtered ? '' : '_template') + '.xlsx', blob) !== true)
      throw new Error(t('ui.exportFailed'))
  })
}
function downloadIssues() {
  if (result.value)
    exportFile(
      props.tableCode + '_errors.csv',
      issueCsv(issueHeaders.value, result.value.issues),
      'text/csv;charset=utf-8',
    )
}
</script>

<style scoped lang="scss">
.excel-dialog {
  width: 840px;
  max-width: 96vw;
  max-height: 92dvh;
  color: var(--app-text-strong);
  background: var(--app-surface);
}
.excel-body {
  flex: 0 1 auto;
  min-height: 0;
  overflow-wrap: anywhere;
}
.sheet-tabs {
  border-bottom: 1px solid var(--app-border);
}
.map-table {
  border: 1px solid var(--app-border);
  border-radius: 4px;
  overflow: hidden;
}
.map-row {
  display: grid;
  grid-template-columns: minmax(0, 1fr) minmax(0, 1.3fr) minmax(0, 1fr);
  gap: 16px;
  align-items: center;
  padding: 8px 14px;
  font-size: 14px;
}
.map-row + .map-row {
  border-top: 1px solid var(--app-border);
}
.map-head {
  background: var(--app-surface-muted);
  font-weight: 600;
  font-size: 13px;
  padding-block: 10px;
}
.map-row > * {
  min-width: 0;
}
.muted,
.sample {
  color: var(--app-text-muted);
}
.sample {
  max-height: 64px;
  overflow: auto;
}
.issue-table {
  max-height: 190px;
}
.issue-table th {
  position: sticky;
  top: 0;
  background: var(--app-surface-muted);
}
@media (max-width: 600px) {
  .map-row {
    grid-template-columns: minmax(0, 1fr) minmax(0, 1.5fr);
    gap: 4px 8px;
    padding: 8px;
  }
  .sample {
    grid-column: 2;
    font-size: 12px;
  }
  .map-head span:last-child {
    display: none;
  }
  .excel-body :deep(.q-field__after) {
    display: none;
  }
}
</style>

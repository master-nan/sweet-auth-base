<template>
  <q-dialog :model-value="true" :persistent="busy" @hide="emit('close')">
    <q-card flat class="transfer">
      <header>
        <q-icon name="inventory_2" size="23px" color="primary" />
        <div class="col">
          <strong>{{ table.table_name }} · {{ label('title') }}</strong>
          <div class="code">{{ table.table_code }}</div>
        </div>
        <q-btn
          flat
          round
          dense
          icon="close"
          :disable="busy"
          v-close-popup
          :aria-label="t('ui.close')"
        />
      </header>
      <div class="body">
        <div class="row items-center q-gutter-sm">
          <q-btn-toggle
            v-model="scope"
            :disable="busy"
            unelevated
            no-caps
            toggle-color="primary"
            color="grey-2"
            text-color="grey-9"
            :options="[
              { label: label('design'), value: 'design' },
              { label: label('module'), value: 'module' },
              { label: label('install'), value: 'install' },
            ]"
          />
          <q-space />
          <q-btn
            outline
            color="primary"
            icon="file_download"
            :label="label('export')"
            :disable="busy"
            @click="downloadCurrent"
          />
        </div>
        <div class="code q-mt-sm">{{ label(scope + 'Scope') }}</div>
        <template v-if="canImport">
          <q-separator class="q-my-md" />
          <div class="row items-center no-wrap q-gutter-sm">
            <q-file
              class="col"
              outlined
              dense
              clearable
              :model-value="file"
              :label="label('file')"
              :disable="busy"
              accept=".json,application/json"
              @update:model-value="selectFile"
            >
              <template #prepend><q-icon name="upload_file" /></template>
            </q-file>
            <q-btn
              color="primary"
              unelevated
              icon="fact_check"
              :label="label('check')"
              :disable="!file || busy"
              @click="check"
            />
          </div>
        </template>
        <q-linear-progress v-if="busy" indeterminate class="q-mt-md" />
        <q-banner v-if="failure" dense class="q-mt-md text-negative" role="alert">
          <template #avatar><q-icon name="error_outline" color="negative" /></template>
          {{ failure }}
        </q-banner>
        <template v-if="review && incoming">
          <div class="result">
            <q-icon
              size="20px"
              :name="review.applied || !diff.length ? 'check_circle' : 'compare_arrows'"
              :color="review.applied || !diff.length ? 'positive' : 'primary'"
            />
            <strong>{{
              review.applied
                ? label('success')
                : diff.length
                  ? label('changes', { n: diff.length })
                  : label('unchanged')
            }}</strong>
            <q-badge outline color="primary">
              {{ label(incoming.format === 'sweet.design/2' ? 'module' : 'design') }}
            </q-badge>
          </div>
          <template v-if="diff.length">
            <p
              v-if="!review.applied && !incoming.layout && review.backup.layout"
              class="text-negative"
            >
              {{ label('reset') }}
            </p>
            <p v-else-if="!review.applied && review.changes.includes('rules')">
              <q-icon name="warning_amber" color="warning" size="18px" />
              {{ label('rulesWarning') }}
            </p>
            <q-markup-table flat bordered wrap-cells separator="cell" class="difference">
              <thead>
                <tr>
                  <th>{{ label('area') }}</th>
                  <th>{{ label('before') }}</th>
                  <th>{{ label('after') }}</th>
                </tr>
              </thead>
              <tbody>
                <tr v-for="(row, index) in diff" :key="row.area + index">
                  <th scope="row">
                    {{ label(row.area) }}
                    <div v-if="row.key" class="code">{{ row.key }}</div>
                  </th>
                  <td v-for="side in sides" :key="side" :data-side="label(side)">
                    <div
                      v-for="(line, i) in row[side]"
                      :key="i"
                      :class="{ changed: side === 'after' && line !== row.before[i] }"
                    >
                      {{ line }}
                    </div>
                    <span v-if="!row[side].length" class="code">{{ label('none') }}</span>
                  </td>
                </tr>
              </tbody>
            </q-markup-table>
          </template>
        </template>
      </div>
      <footer v-if="review && diff.length">
        <q-btn
          outline
          color="primary"
          :disable="busy"
          :icon="backedUp ? 'done' : 'file_download'"
          :label="label('backup')"
          @click="backup"
        />
        <q-btn
          v-if="!review.applied"
          unelevated
          color="primary"
          icon="publish"
          :label="label('apply')"
          :disable="!backedUp || busy || !canImport"
          @click="confirm"
        />
        <q-btn v-else color="primary" :label="t('ui.close')" v-close-popup unelevated />
      </footer>
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { ref, computed, shallowRef } from 'vue'
import { exportFile, useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import {
  useTableApi,
  type Table,
  type DesignReview,
  type DesignPackage,
  type ModuleManifest,
} from '@/api/services/sys-table'
import { designDiff, maxSize, parsePackage } from './design-transfer'
const props = defineProps<{ table: Table; canImport: boolean }>()
const emit = defineEmits<{ close: [] }>()
const { t } = useI18n()
const label = (key: string, values: Record<string, string | number> = {}) =>
  t('transfer.' + key, values)
const api = useTableApi(),
  q = useQuasar()
const file = shallowRef<File | null>(null)
const scope = ref<'design' | 'module' | 'install'>('design')
const busy = ref(false),
  failure = ref(''),
  backedUp = ref(false)
const incoming = shallowRef<DesignPackage>()
const review = shallowRef<DesignReview>()
const sides = ['before', 'after'] as const
const diff = computed(() =>
  review.value && incoming.value ? designDiff(review.value, incoming.value, label) : [],
)
function selectFile(value: File | null) {
  file.value = value
  failure.value = ''
  review.value = undefined
  incoming.value = undefined
  backedUp.value = false
}
async function run(action: () => Promise<void>) {
  if (busy.value) return
  busy.value = true
  failure.value = ''
  try {
    await action()
  } catch (e) {
    failure.value = e instanceof Error ? e.message : label('error')
  } finally {
    busy.value = false
  }
}
function download(dataPackage: DesignPackage | ModuleManifest, kind: string) {
  const pkg = dataPackage?.format === 'sweet.install/1' ? dataPackage.design : dataPackage
  if (
    !['sweet.design/1', 'sweet.design/2'].includes(pkg?.format) ||
    pkg.table_code !== props.table.table_code
  )
    throw new Error(label('invalid'))
  const data = JSON.stringify(dataPackage)
  if (new Blob([data]).size > maxSize) throw new Error(label('limit'))
  const result = exportFile(
    pkg.table_code +
      (dataPackage.format === 'sweet.install/1'
        ? '-install-'
        : pkg.format === 'sweet.design/2'
          ? '-module-'
          : '-design-') +
      kind +
      '-' +
      new Date().toISOString().replaceAll(':', '-') +
      '.json',
    data,
    'application/json',
  )
  if (result !== true) throw new Error(label('blocked'))
}
function downloadCurrent() {
  return run(async () =>
    download(
      scope.value === 'install'
        ? await api.exportInstallation(props.table.id)
        : await api.exportDesign(props.table.id, scope.value === 'module'),
      'export',
    ),
  )
}
function backup() {
  if (!review.value) return
  try {
    download(review.value.backup, 'backup')
    backedUp.value = true
    failure.value = ''
  } catch (e) {
    failure.value = e instanceof Error ? e.message : label('blocked')
  }
}
function check() {
  const selected = file.value
  if (!selected || !props.canImport || busy.value) return
  selectFile(selected)
  return run(async () => {
    if (selected.size > maxSize) throw new Error(label('limit'))
    const pkg = parsePackage(await selected.text(), props.table.table_code, label)
    const result = await api.importDesign(props.table, pkg)
    if (!result?.revision || !result.backup) throw new Error(label('invalid'))
    incoming.value = pkg
    review.value = result
  })
}
function confirm() {
  const pkg = incoming.value,
    checked = review.value
  if (
    !props.canImport ||
    !pkg ||
    !checked ||
    checked.applied ||
    !backedUp.value ||
    !diff.value.length ||
    busy.value
  )
    return
  q.dialog({
    title: label('confirm'),
    message: label(pkg.format === 'sweet.design/2' ? 'replaceModule' : 'replace', {
      name: props.table.table_name,
    }),
    cancel: true,
    ok: { label: label('apply'), color: 'primary' },
  }).onOk(() => {
    if (review.value !== checked || !props.canImport) return
    void run(async () => {
      review.value = undefined
      const result = await api.importDesign(props.table, pkg, checked.revision)
      if (!result?.applied) throw new Error(label('error'))
      review.value = result
    })
  })
}
</script>
<style scoped lang="scss">
.transfer {
  width: 860px;
  max-width: 96vw;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--app-surface);
  color: var(--app-text-strong);
}
header,
footer,
.result {
  display: flex;
  align-items: center;
  gap: 12px;
}
header,
footer,
.body {
  padding: 16px 20px;
}
header {
  font-size: 16px;
  border-bottom: 1px solid var(--app-border);
}
footer {
  border-top: 1px solid var(--app-border);
  justify-content: flex-end;
  flex-wrap: wrap;
}
.body {
  overflow: auto;
  overflow-wrap: anywhere;
}
.code {
  font-size: 12px;
  color: var(--app-text-muted);
}
.result {
  margin: 18px 0 12px;
  flex-wrap: wrap;
}
.difference :deep(table) {
  table-layout: fixed;
  min-width: 480px;
}
.difference th,
.difference td {
  vertical-align: top;
  text-align: left;
  white-space: normal;
  padding: 10px 12px;
  line-height: 1.7;
  height: auto;
}
.difference th:first-child {
  width: 33%;
  border-bottom: 1px solid var(--app-border);
}
.difference th .code {
  font-weight: 400;
  overflow-wrap: anywhere;
}
.difference th {
  font-weight: 600;
  background: var(--app-surface-muted);
}
.changed {
  font-weight: 600;
  color: var(--q-primary);
}
.difference td > div + div {
  margin-top: 6px;
}
.difference td > div {
  white-space: pre-line;
}
@media (max-width: 550px) {
  .difference :deep(table),
  .difference tbody,
  .difference tr,
  .difference td,
  .difference th:first-child {
    display: block;
    min-width: 0;
    width: 100%;
    height: auto;
  }
  .difference thead {
    display: none;
  }
  .difference td::before {
    content: attr(data-side);
    display: block;
    color: var(--app-text-muted);
    position: static;
    background: none;
    font-size: 12px;
  }
  header,
  footer,
  .body {
    padding: 12px;
  }
}
</style>

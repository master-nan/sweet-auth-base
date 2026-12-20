<template>
  <q-dialog :model-value="true" :persistent="busy" @hide="emit('close')">
    <q-card flat class="installer">
      <header>
        <q-icon name="post_add" size="24px" color="primary" />
        <strong>{{ label('initialize') }}</strong>
        <q-space />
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
      <section>
        <div class="controls">
          <q-file
            :model-value="file"
            @update:model-value="select"
            outlined
            dense
            clearable
            accept=".json,application/json"
            :disable="busy"
            :label="label('installFile')"
          >
            <template #prepend><q-icon name="upload_file" /></template>
          </q-file>
          <q-select
            v-model="parent"
            :options="parents"
            outlined
            dense
            emit-value
            map-options
            :label="label('destination')"
            :disable="busy"
            @update:model-value="reset"
          />
          <q-btn
            color="primary"
            unelevated
            icon="fact_check"
            :label="label('check')"
            :disable="!file || busy"
            @click="run(false)"
          />
        </div>
        <q-checkbox
          v-model="dependencies"
          dense
          class="q-mt-md"
          :disable="busy"
          :label="label('dependencies')"
          @update:model-value="reset"
        />
        <div v-if="dependencies" class="code q-mt-xs">{{ label('dependencyScope') }}</div>
        <q-linear-progress v-if="busy" indeterminate class="q-mt-md" />
        <q-banner v-if="failure" dense class="q-mt-md text-negative" role="alert">
          <template #avatar><q-icon name="error_outline" color="negative" /></template>
          {{ failure }}
        </q-banner>
        <template v-if="review && manifest">
          <div class="heading">
            <q-icon
              :name="pending ? 'playlist_add' : 'check_circle'"
              :color="pending ? 'primary' : 'positive'"
              size="21px"
            />
            <strong>{{ title }}</strong>
            <span>{{ review.table_code }}</span>
            <q-space />
            <q-badge outline :color="pending ? 'primary' : 'positive'">
              {{ label(review.applied ? 'installed' : pending ? 'addOnly' : 'complete') }}
            </q-badge>
          </div>
          <q-list v-if="groups.length" bordered separator>
            <q-expansion-item
              v-for="group in groups"
              :key="group.code"
              dense
              :icon="group.fresh ? 'table_chart' : 'view_column'"
              :label="group.name + ' · ' + group.code"
              :caption="label(group.fresh ? 'newTable' : 'extendTable', { n: group.fields.length })"
            >
              <div class="columns-list">{{ group.fields.join('、') }}</div>
            </q-expansion-item>
          </q-list>
          <div class="info" v-for="item in summary" :key="item.label">
            <strong>{{ item.label }}</strong>
            <div>
              <div v-for="line in item.lines" :key="line">{{ line }}</div>
            </div>
          </div>
        </template>
        <p>
          {{
            label(
              review?.applied &&
                (review.menu || review.detail_menus?.length || review.lookup_menus?.length)
                ? 'grant'
                : 'installNotice',
            )
          }}
        </p>
      </section>
      <footer>
        <q-btn flat v-close-popup :disable="busy" :label="t('ui.close')" />
        <q-btn
          v-if="pending"
          unelevated
          color="primary"
          icon="playlist_add_check"
          :disable="busy"
          :label="label('applyInstall')"
          @click="confirm"
        />
      </footer>
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { computed, onMounted, ref, shallowRef } from 'vue'
import { useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import { useTableApi, type InstallReview, type ModuleManifest } from '@/api/services/sys-table'
import { parseInstallation, maxSize } from './design-transfer'

type Directory = { label: string; value: string }
const props = defineProps<{ loadParents: () => Promise<{ items: Directory[]; model: string }> }>()
const emit = defineEmits<{ close: []; installed: [code: string] }>()
const { t } = useI18n()
const label = (key: string, values: Record<string, string | number> = {}) =>
  t('transfer.' + key, values)
const api = useTableApi(),
  q = useQuasar()
const parents = ref<Directory[]>([]),
  parent = ref('0'),
  busy = ref(true),
  failure = ref('')
const file = shallowRef<File | null>(null)
const dependencies = ref(false)
const manifest = shallowRef<ModuleManifest>(),
  review = shallowRef<InstallReview>()
const title = computed(
  () => manifest.value?.tables.find((t) => t.table_code === review.value?.table_code)?.table_name,
)
const groups = computed(() =>
  (manifest.value?.tables ?? [])
    .map((table) => ({
      name: table.table_name,
      code: table.table_code,
      fresh: review.value?.tables?.includes(table.table_code),
      fields: (review.value?.fields ?? [])
        .filter((f) => f.startsWith(table.table_code + '.'))
        .map((f) => f.slice(table.table_code.length + 1)),
    }))
    .filter((row) => row.fresh || row.fields.length),
)
const displayPath = (path: string) => path.replace(/^router\.[\w.]+(?= \/ )/, (key) => t(key))
const summary = computed(() => {
  const result = review.value
  if (!result) return []
  const items: { label: string; lines: string[] }[] = []
  if (result.relations?.length) items.push({ label: label('relations'), lines: result.relations })
  if (result.design || result.repair)
    items.push({ label: label('form'), lines: [label(result.repair ? 'repair' : 'newDesign')] })
  if (result.menu)
    items.push({
      label: label('menus'),
      lines: [displayPath(result.menu) + ' · ' + label('buttonCount', { n: result.buttons })],
    })
  if (result.detail_menus?.length)
    items.push({
      label: label('detailMenus'),
      lines: [displayPath(result.detail_folder), ...result.detail_menus],
    })
  if (result.lookup_menus?.length)
    items.push({ label: label('lookupMenus'), lines: result.lookup_menus.map(displayPath) })
  return items
})
const pending = computed(
  () =>
    !!review.value &&
    !review.value.applied &&
    (groups.value.length > 0 || summary.value.length > 0),
)
onMounted(async () => {
  try {
    const options = await props.loadParents()
    parents.value = options.items
    parent.value = options.model
  } finally {
    busy.value = false
  }
})
function reset() {
  review.value = undefined
  manifest.value = undefined
  failure.value = ''
}
function select(value: File | null) {
  reset()
  file.value = value
}
async function run(apply: boolean) {
  if (busy.value || !file.value) return
  const revision = apply ? review.value?.revision : undefined
  if (apply && (!pending.value || !revision)) return
  busy.value = true
  try {
    if (!apply) {
      reset()
      if (file.value.size > maxSize) throw new Error(label('limit'))
      manifest.value = parseInstallation(await file.value.text(), label)
    }
    const result = await api.installModule(
      manifest.value!,
      parent.value,
      dependencies.value,
      revision,
    )
    if (
      !result?.revision ||
      result.table_code !== manifest.value?.design.table_code ||
      (apply && !result.applied)
    )
      throw new Error(label('error'))
    review.value = result
    if (result.applied) emit('installed', result.table_code)
  } catch (error) {
    reset()
    failure.value = error instanceof Error ? error.message : label('error')
  } finally {
    busy.value = false
  }
}
function confirm() {
  const checked = review.value
  q.dialog({
    title: label('applyInstall'),
    message: label('installConfirm', { name: title.value ?? '' }),
    cancel: true,
    ok: { label: label('applyInstall'), color: 'primary' },
  }).onOk(() => {
    if (checked === review.value) void run(true)
  })
}
</script>
<style scoped lang="scss">
.installer {
  width: 760px;
  max-width: 96vw;
  display: flex;
  flex-direction: column;
  overflow: hidden;
  background: var(--app-surface);
  color: var(--app-text-strong);
}
header,
footer,
.heading {
  display: flex;
  gap: 10px;
  align-items: center;
  flex-wrap: wrap;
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
  justify-content: flex-end;
}
section {
  overflow: auto;
  overflow-wrap: anywhere;
}
.controls {
  display: grid;
  grid-template-columns: minmax(0, 1.6fr) minmax(0, 1fr) auto;
  gap: 10px;
}
.heading {
  margin: 22px 0 12px;
}
.heading span,
.code,
p,
.columns-list {
  color: var(--app-text-muted);
  font-size: 13px;
}
.columns-list {
  padding: 6px 16px 12px 72px;
}
.info {
  display: grid;
  grid-template-columns: 100px 1fr;
  gap: 10px;
  padding: 12px 0;
  border-bottom: 1px solid var(--app-border);
  line-height: 1.8;
}
p {
  margin: 16px 0 0;
}
@media (max-width: 600px) {
  .controls {
    grid-template-columns: minmax(0, 1fr) auto;
  }
  .controls .q-file {
    grid-column: 1/-1;
  }
  header,
  footer,
  section {
    padding: 12px;
  }
  .info {
    grid-template-columns: 1fr;
    gap: 2px;
  }
}
</style>

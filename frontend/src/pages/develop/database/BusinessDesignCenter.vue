<template>
  <q-dialog :model-value="true" maximized @hide="emit('close')">
    <q-card flat class="catalog">
      <header>
        <q-icon color="primary" name="apps" size="24px" />
        <strong>{{ t('listStudio.center') }}</strong>
        <q-space />
        <q-input v-model="keyword" outlined dense clearable :placeholder="t('listStudio.search')">
          <template #prepend><q-icon name="search" /></template>
        </q-input>
        <q-btn flat round dense v-close-popup icon="close" :aria-label="t('ui.close')" />
      </header>
      <div class="body-area">
        <aside>
          <div class="q-pa-md text-weight-bold">{{ t('listStudio.folders') }}</div>
          <q-list class="q-px-sm">
            <q-item
              v-for="group in groups"
              :key="group.name"
              clickable
              :active="directory === group.name"
              active-class="chosen"
              @click="directory = group.name"
            >
              <q-item-section side
                ><q-icon :name="group.name ? 'folder_open' : 'grid_view'" size="18px"
              /></q-item-section>
              <q-item-section>{{ group.name || t('listStudio.all') }}</q-item-section>
              <q-item-section side>{{ group.count }}</q-item-section>
            </q-item>
          </q-list>
        </aside>
        <main>
          <div class="title">
            <strong>{{ directory || t('listStudio.all') }}</strong>
            <q-badge color="primary" outline>{{ items.length }}</q-badge>
            <q-space />
            <q-btn
              v-if="canInstall && canPublish"
              outline
              color="primary"
              icon="post_add"
              :label="t('transfer.initialize')"
              :disable="busy"
              @click="installing = true"
            />
          </div>
          <q-table
            flat
            bordered
            :columns="columns"
            :rows="items"
            row-key="id"
            :loading="busy"
            :pagination="{ rowsPerPage: 15 }"
            :rows-per-page-options="[15, 30, 50]"
          >
            <template #body-cell-object="p">
              <q-td :props="p"
                ><strong>{{ p.row.table_name }}</strong>
                <div class="code">{{ p.row.table_code }}</div></q-td
              >
            </template>
            <template #body-cell-group="p">
              <q-td :props="p">
                <span :class="{ code: !p.row.is_published }">{{ folder(p.row) }}</span>
                <q-btn
                  v-if="canPublish && !p.row.is_published"
                  :disable="busy"
                  flat
                  dense
                  round
                  icon="publish"
                  size="sm"
                  color="primary"
                  :aria-label="t('listStudio.publish')"
                  @click="emit('publish', p.row)"
                >
                  <q-tooltip>{{ t('listStudio.publish') }}</q-tooltip>
                </q-btn>
              </q-td>
            </template>
            <template #body-cell-design="p">
              <q-td :props="p">
                <div class="row design-actions">
                  <q-btn
                    v-for="entry in entries"
                    :key="entry.key"
                    flat
                    dense
                    no-caps
                    color="primary"
                    :icon="entry.icon"
                    :label="t('listStudio.' + entry.key)"
                    :disable="busy"
                    @click="entry.open(p.row)"
                  />
                  <q-btn
                    flat
                    dense
                    no-caps
                    icon="history"
                    :label="t('versions.title')"
                    :disable="busy"
                    @click="historyTable = p.row"
                  />
                  <q-btn
                    flat
                    dense
                    no-caps
                    icon="inventory_2"
                    :label="t('transfer.title')"
                    :disable="busy"
                    @click="selected = p.row"
                  />
                  <q-btn
                    flat
                    dense
                    no-caps
                    icon="fact_check"
                    color="primary"
                    :label="t('readiness.title')"
                    :disable="busy"
                    @click="checking = p.row"
                  />
                </div>
              </q-td>
            </template>
          </q-table>
        </main>
      </div>
    </q-card>
  </q-dialog>
  <design-transfer
    v-if="selected"
    :table="selected"
    :can-import="canImport"
    @close="selected = null"
  />
  <design-versions
    v-if="historyTable"
    :table="historyTable"
    :can-edit="canImport"
    @close="historyTable = null"
    @restored="emit('installed')"
  />
  <module-readiness v-if="checking" :table="checking" @close="checking = null" />
  <module-install
    v-if="installing"
    :load-parents="loadParents"
    @close="installing = false"
    @installed="onInstalled"
  />
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import type { QTableProps } from 'quasar'
import { useI18n } from 'vue-i18n'
import type { Table } from '@/api/services/sys-table'
import type { DesignerMode } from './form-design'
import DesignTransfer from './DesignTransfer.vue'
import DesignVersions from './DesignVersions.vue'
const historyTable = ref<Table | null>(null)
import ModuleInstall from './ModuleInstall.vue'
import ModuleReadiness from './ModuleReadiness.vue'
const checking = ref<Table | null>(null)
const installing = ref(false)
function onInstalled(code: string) {
  directory.value = ''
  keyword.value = code
  emit('installed')
}
const selected = ref<Table | null>(null)
type Item = Table & { directory: string; is_published?: boolean }
const props = defineProps<{
  tables: Item[]
  busy: boolean
  canPublish: boolean
  canImport: boolean
  canInstall: boolean
  loadParents: () => Promise<{ items: { label: string; value: string }[]; model: string }>
}>()
const emit = defineEmits<{
  close: []
  installed: []
  structure: [row: Table, tab: 'fields' | 'relations']
  design: [row: Table, mode: DesignerMode, detail?: boolean]
  publish: [row: Table]
}>()
const { t } = useI18n()
const keyword = ref(''),
  directory = ref('')
function folder(row: Item) {
  return row.is_published ? row.directory || t('listStudio.root') : t('listStudio.unbound')
}
const groups = computed(() => {
  const byName = new Map<string, number>()
  for (const table of props.tables) {
    const name = folder(table)
    byName.set(name, (byName.get(name) ?? 0) + 1)
  }
  return [
    { name: '', count: props.tables.length },
    ...Array.from(byName, ([name, count]) => ({ name, count })).sort(
      (a, b) =>
        Number(a.name === t('listStudio.unbound')) - Number(b.name === t('listStudio.unbound')) ||
        a.name.localeCompare(b.name),
    ),
  ]
})
watch(groups, (list) => {
  if (!list.some((g) => g.name === directory.value)) directory.value = ''
})
const items = computed(() => {
  const text = keyword.value?.trim().toLowerCase() || ''
  return props.tables
    .filter(
      (row) =>
        (!directory.value || folder(row) === directory.value) &&
        [row.table_name, row.table_code, folder(row)].some((name) =>
          name.toLowerCase().includes(text),
        ),
    )
    .sort(
      (a, b) =>
        Number(!!b.is_published) - Number(!!a.is_published) ||
        folder(a).localeCompare(folder(b)) ||
        a.table_name.localeCompare(b.table_name),
    )
})
const columns = computed<QTableProps['columns']>(() => [
  {
    name: 'object',
    field: 'table_name',
    label: t('listStudio.object'),
    align: 'left',
    sortable: true,
  },
  { name: 'group', field: folder, label: t('listStudio.folders'), align: 'left', sortable: true },
  { name: 'design', field: 'id', label: t('listStudio.configure'), align: 'left' },
])
const entries = [
  { key: 'fields', icon: 'tune', open: (row: Table) => emit('structure', row, 'fields') },
  { key: 'list', icon: 'view_list', open: (row: Table) => emit('design', row, 'list') },
  { key: 'form', icon: 'view_quilt', open: (row: Table) => emit('design', row, 'design') },
  { key: 'detail', icon: 'article', open: (row: Table) => emit('design', row, 'design', true) },
  { key: 'rules', icon: 'account_tree', open: (row: Table) => emit('design', row, 'rules') },
  { key: 'relations', icon: 'link', open: (row: Table) => emit('structure', row, 'relations') },
]
</script>
<style scoped lang="scss">
.design-actions {
  min-width: 310px;
  white-space: normal;
}
.catalog {
  display: flex;
  flex-direction: column;
  background: var(--app-surface);
  color: var(--app-text-strong);
  overflow: hidden;
}
header,
.title {
  display: flex;
  align-items: center;
  gap: 12px;
  font-size: 16px;
}
header {
  padding: 12px 20px;
  border-bottom: 1px solid var(--app-border);
  flex-wrap: wrap;
}
header .q-input {
  width: min(310px, 100%);
}
.body-area {
  display: grid;
  grid-template-columns: clamp(200px, 18%, 295px) minmax(0, 1fr);
  flex: 1;
  min-height: 0;
}
aside {
  background: var(--app-surface-muted);
  border-right: 1px solid var(--app-border);
  overflow: auto;
}
.q-item {
  padding: 8px 12px;
  min-height: 42px;
  border-radius: 5px;
}
.chosen {
  background: color-mix(in srgb, var(--q-primary) 10%, transparent);
  color: var(--q-primary);
}
.chosen .q-item__section {
  color: inherit;
}
main {
  display: flex;
  flex-direction: column;
  min-height: 0;
  min-width: 0;
  padding: 20px;
}
.title {
  margin-bottom: 16px;
  flex-wrap: wrap;
}
.q-table__container {
  min-height: 0;
}
.code {
  font-size: 12px;
  color: var(--app-text-muted);
  margin-top: 3px;
}
td .q-btn {
  padding: 4px 10px;
  font-size: 13px;
}
td :deep(.q-icon) {
  font-size: 17px;
  margin-right: 5px;
}
@media (max-width: 750px) {
  .body-area {
    grid-template-columns: 100%;
    grid-template-rows: auto minmax(0, 1fr);
  }
  aside {
    max-height: 160px;
  }
  main {
    padding: 10px;
  }
  header {
    padding: 8px;
    gap: 6px;
  }
  header .q-input {
    order: 1;
    width: 100%;
  }
}
</style>

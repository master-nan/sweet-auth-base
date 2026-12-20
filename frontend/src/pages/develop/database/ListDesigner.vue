<template>
  <div class="list-studio" :class="{ preview }">
    <aside v-if="!preview">
      <div class="heading">
        <strong>{{ t('listStudio.columns') }}</strong>
        <span>{{ visible.length }} / {{ view.columns.length }}</span>
        <q-space />
        <q-btn
          flat
          dense
          round
          icon="restart_alt"
          :aria-label="t('listStudio.reset')"
          @click="reset"
        >
          <q-tooltip>{{ t('listStudio.reset') }}</q-tooltip>
        </q-btn>
      </div>
      <q-list class="q-pa-sm">
        <q-item
          v-for="(c, i) in view.columns"
          :key="c.code"
          clickable
          :active="c === active"
          active-class="chosen"
          draggable="true"
          @click="code = c.code"
          @dragstart="drag = i"
          @dragend="drag = -1"
          @dragover.prevent
          @drop.prevent="move(drag, i)"
        >
          <q-item-section side><q-icon name="drag_indicator" size="17px" /></q-item-section>
          <q-item-section class="overflow-hidden">
            <q-item-label class="ellipsis">{{ names.get(c.code)?.field_name }}</q-item-label>
            <q-item-label caption class="ellipsis">{{ c.code }}</q-item-label>
          </q-item-section>
          <q-item-section side
            ><q-btn
              flat
              dense
              round
              size="sm"
              :icon="c.hidden ? 'visibility_off' : 'visibility'"
              :aria-label="t(c.hidden ? 'listStudio.show' : 'listStudio.hide')"
              :disable="!c.hidden && visible.length === 1"
              @click.stop="update({ hidden: !c.hidden }, c)"
            >
              <q-tooltip>{{ t(c.hidden ? 'listStudio.show' : 'listStudio.hide') }}</q-tooltip>
            </q-btn></q-item-section
          >
        </q-item>
      </q-list>
    </aside>
    <main>
      <div class="heading">
        <q-icon name="table_rows" color="primary" size="18px" />
        <strong>{{ t('listStudio.preview') }}</strong>
        <q-badge outline color="primary" :label="t('studio.sample')" />
        <q-space />
        <template v-if="!preview">
          <q-toggle
            dense
            :label="t('listStudio.pin')"
            :model-value="view.pin_first"
            @update:model-value="emit('change', { ...view, pin_first: !view.pin_first })"
          />
          <q-toggle
            dense
            :label="t('listStudio.dense')"
            :model-value="view.dense"
            @update:model-value="emit('change', { ...view, dense: !view.dense })"
          />
        </template>
      </div>
      <q-table
        v-if="columns.length"
        flat
        bordered
        separator="cell"
        :columns="columns"
        :rows="samples"
        row-key="__sample"
        :visible-columns="visible"
        :dense="view.dense"
        hide-bottom
        :pagination="{ rowsPerPage: 0 }"
      >
        <template #header-cell="p">
          <q-th
            :props="p"
            :class="{ highlight: !preview && p.col.name === active?.code }"
            @click="code = p.col.name"
            >{{ p.col.label }}</q-th
          >
        </template>
        <template #bottom-row>
          <list-totals :view="view" :columns="columns" :visible="visible" :rows="samples" />
        </template>
      </q-table>
      <div v-else class="q-pa-xl text-center">{{ t('listStudio.empty') }}</div>
    </main>
    <aside v-if="!preview && active && field">
      <div class="heading">
        <strong>{{ t('listStudio.properties') }}</strong>
      </div>
      <div class="properties" :key="active.code">
        <div>
          <strong>{{ field.field_name }}</strong>
          <div class="text-caption">{{ field.field_code }}</div>
        </div>
        <order-buttons
          :position="position"
          :count="view.columns.length"
          @move="move(position, position + $event)"
        />
        <q-input
          outlined
          dense
          :model-value="active.label"
          :label="t('listStudio.label')"
          :placeholder="field.field_name"
          maxlength="64"
          @update:model-value="update({ label: String($event ?? '') })"
        />
        <q-input
          outlined
          dense
          type="number"
          min="80"
          max="640"
          :label="t('listStudio.width')"
          :placeholder="t('listStudio.auto')"
          suffix="px"
          :model-value="active.width || ''"
          @change="setWidth"
        />
        <div>
          <div class="q-mb-sm">{{ t('listStudio.align') }}</div>
          <q-btn-toggle
            spread
            unelevated
            no-caps
            toggle-color="primary"
            :options="alignments"
            :model-value="active.align"
            @update:model-value="update({ align: $event })"
          />
        </div>
        <q-toggle
          dense
          :label="t('listStudio.bold')"
          :model-value="active.bold"
          @update:model-value="update({ bold: !active.bold })"
        />
        <q-separator />
        <q-select
          outlined
          dense
          emit-value
          map-options
          :options="summaries"
          :model-value="active.summary"
          :label="t('listStudio.pageTotal')"
          @update:model-value="update({ summary: $event })"
        />
        <q-btn
          outline
          no-caps
          color="primary"
          icon="tune"
          :label="t('listStudio.field')"
          @click="emit('field', field)"
        />
      </div>
    </aside>
  </div>
</template>
<script setup lang="ts">
import { computed, ref } from 'vue'
import { useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import type { ListColumn, ListView, TableField } from '@/api/services/sys-table'
import { defaultColumns, isNumeric, listColumns, reconcileList } from '../generalization/list-view'
import ListTotals from '../generalization/ListTotals.vue'
import OrderButtons from './OrderButtons.vue'
import { moveItem } from './form-design'
const props = defineProps<{ fields: TableField[]; view?: ListView | undefined; preview: boolean }>()
const emit = defineEmits<{ change: [view: ListView]; field: [field: TableField] }>()
const { t } = useI18n()
const q = useQuasar()
const code = ref(''),
  drag = ref(-1)
const view = computed(() => reconcileList(props.fields, props.view))
const names = computed(() => new Map(props.fields.map((f) => [f.field_code, f])))
const active = computed(
  () => view.value.columns.find((c) => c.code === code.value) ?? view.value.columns[0],
)
const field = computed(() => names.value.get(active.value?.code ?? ''))
const position = computed(() => (active.value ? view.value.columns.indexOf(active.value) : -1))
const visible = computed(() => defaultColumns(view.value))
const columns = computed(() => listColumns(props.fields, view.value, visible.value))
const alignments = computed(() =>
  ['', 'left', 'center', 'right'].map((value) =>
    value
      ? {
          value,
          icon: 'format_align_' + value,
          'aria-label': t('listStudio.' + (value === 'center' ? 'centered' : value)),
        }
      : { value, label: t('listStudio.auto') },
  ),
)
const summaries = computed(() =>
  ['', 'count', ...(field.value && isNumeric(field.value) ? ['sum'] : [])].map((value) => ({
    value,
    label: t('listStudio.' + (value || 'none')),
  })),
)
const samples = computed(() =>
  Array.from({ length: 6 }, (_, i) => {
    const row: Record<string, string | number> = { __sample: i }
    for (const col of view.value.columns) {
      const f = names.value.get(col.code)!
      row[col.code] = isNumeric(f)
        ? (i + 1) * 10
        : f.field_name + ' ' + String(i + 1).padStart(2, '0')
    }
    return row
  }),
)
function update(part: Partial<ListColumn>, target = active.value) {
  emit('change', {
    ...view.value,
    columns: view.value.columns.map((c) => (c === target ? { ...c, ...part } : c)),
  })
}
function setWidth(raw: string | number) {
  const n = Number(raw)
  if (!n || (Number.isInteger(n) && n >= 80 && n <= 640)) update({ width: n || 0 })
  else {
    q.notify({ type: 'warning', message: t('listStudio.invalidWidth') })
    update({ width: Math.min(640, Math.max(80, Math.round(n))) })
  }
}
function move(from: number, to: number) {
  const columns = [...view.value.columns]
  if (!columns[from] || !columns[to] || from === to) return
  code.value = columns[from].code
  moveItem(columns, from, to)
  emit('change', { ...view.value, columns })
}
function reset() {
  q.dialog({ message: t('listStudio.confirm'), cancel: true }).onOk(() =>
    emit('change', reconcileList(props.fields)),
  )
}
</script>
<style scoped lang="scss">
.list-studio {
  display: grid;
  grid-template-columns: clamp(205px, 18%, 280px) minmax(0, 1fr) clamp(235px, 20%, 316px);
  flex: 1;
  min-height: 0;
}
.preview {
  grid-template-columns: minmax(0, 1fr);
}
aside,
main {
  min-width: 0;
  overflow: auto;
}
aside:first-child {
  border-right: 1px solid var(--app-border);
}
aside:last-child {
  border-left: 1px solid var(--app-border);
}
main {
  background: var(--app-surface-muted);
  padding: 18px;
}
.heading {
  display: flex;
  align-items: center;
  gap: 10px;
  min-height: 50px;
  flex-wrap: wrap;
}
aside .heading {
  position: sticky;
  top: 0;
  z-index: 2;
  background: var(--app-surface);
  border-bottom: 1px solid var(--app-border);
  padding: 0 16px;
}
.properties {
  display: grid;
  gap: 16px;
  padding: 16px;
  overflow-wrap: anywhere;
}
.q-item {
  padding: 8px;
  border-radius: 5px;
  margin-bottom: 4px;
}
.q-item__section--side {
  padding: 0 5px;
}
.chosen {
  background: color-mix(in srgb, var(--q-primary) 10%, transparent);
  color: var(--q-primary);
}
.highlight {
  box-shadow: inset 0 -2px var(--q-primary);
  color: var(--q-primary);
}
th {
  cursor: pointer;
}
.text-caption,
.heading span {
  color: var(--app-text-muted);
}
@media (max-width: 900px) {
  .list-studio:not(.preview) {
    display: flex;
    flex-wrap: wrap;
    align-content: flex-start;
    overflow: auto;
  }
  main {
    width: 100%;
    order: -1;
    padding: 8px;
  }
  aside {
    flex: 1 1 245px;
    max-height: 65vh;
  }
}
</style>

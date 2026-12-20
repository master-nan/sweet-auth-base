<template>
  <div v-if="locks.length" class="q-pa-sm text-warning">
    <q-icon name="lock_outline" /> {{ locks.map((r) => r.name).join(' / ') }}
  </div>
  <q-markup-table flat dense square class="line-preview">
    <thead>
      <tr>
        <th>#</th>
        <th
          v-for="f in columns"
          :key="f.id"
          :class="{ numeric: numeric(f) }"
          :draggable="!preview"
          @dragstart.stop="drag = f.id"
          @dragend="drag = null"
          @dragover.prevent
          @drop.prevent.stop="drop(f.id)"
        >
          <span
            v-if="!f.is_null && modes.some((m) => fieldAccess(f, m) === 'editable')"
            class="text-negative"
            >*</span
          >
          {{ f.field_name }}
          <q-icon
            v-if="scene !== 'detail' && fieldAccess(f, scene) === 'readonly'"
            name="lock_outline"
          />
        </th>
        <th v-if="edit" />
      </tr>
    </thead>
    <tbody>
      <tr v-for="(row, i) in rows" :key="row.key">
        <td>{{ i + 1 }}</td>
        <td v-for="f in columns" :key="f.id" :class="{ numeric: numeric(f) }">
          <template v-if="fieldAccess(f, row.scene) !== 'hidden'">
            <form-design-input
              v-if="preview"
              :scene="row.scene"
              :field="f"
              v-model="row.data[f.field_code]"
            />
            <template v-else>{{ row.data[f.field_code] }}</template>
          </template>
        </td>
        <td v-if="edit">
          <q-btn
            flat
            round
            dense
            icon="delete_outline"
            color="negative"
            :aria-label="t('document.delRow')"
            @click="rows.splice(i, 1)"
          >
            <q-tooltip>{{ t('document.delRow') }}</q-tooltip>
          </q-btn>
        </td>
      </tr>
    </tbody>
  </q-markup-table>
  <div class="summary">
    <q-btn
      v-if="edit && fields.some((f) => f.is_insert_show)"
      flat
      dense
      color="primary"
      icon="add"
      :label="t('document.newRow')"
      @click="addRow"
    />
    <span>{{ t('document.lines', { count: rows.length }) }}</span>
    <q-space />
    <span v-if="visible(relation.quantity_field)"
      >{{ t('document.qtyTotal') }} <b>{{ totals.quantity }}</b></span
    >
    <span
      v-if="
        relation.amount_field
          ? visible(relation.amount_field)
          : visible(relation.quantity_field) && visible(relation.price_field)
      "
      >{{ t('document.amountTotal') }} <b>{{ totals.amount }}</b></span
    >
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DocumentRule, TableField, TableRelation } from '@/api/services/sys-table'
import { activeLocks, applyLineDefaults, type RuleGroup } from '@/pages/detail/document-rules'
import { getFieldControlType } from '@/utils/field-metadata'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
import { documentTotals } from '@/pages/detail/document-lines'
import FormDesignInput from './FormDesignInput.vue'
const props = defineProps<{
  fields: TableField[]
  relation: TableRelation
  scene: FieldScene
  preview: boolean
  rules?: DocumentRule[]
  master?: Record<string, string>
  masterFields?: TableField[]
}>()
const emit = defineEmits<{ move: [id: number, target: number]; sample: [group: RuleGroup] }>()
const { t } = useI18n()
const locks = computed(() =>
  props.preview
    ? activeLocks(
        props.rules ?? [],
        props.relation.id,
        props.masterFields ?? [],
        props.master ?? {},
        {},
        props.scene,
      )
    : [],
)
const edit = computed(() => props.preview && props.scene !== 'detail' && !locks.value.length)
const drag = ref<number | null>(null)
function drop(target: number) {
  if (drag.value !== null) emit('move', drag.value, target)
  drag.value = null
}
const numeric = (f: TableField) =>
  getFieldControlType(f) === 'number' ||
  [props.relation.quantity_field, props.relation.amount_field, props.relation.price_field].includes(
    f.field_code,
  )
type Row = { key: string; scene: FieldScene; data: Record<string, string> }
const rows = ref<Row[]>(
  [1, 2].map((n) => ({
    key: String(n),
    scene: props.scene,
    data: Object.fromEntries(
      props.fields.map((f) => [f.field_code, numeric(f) ? String(n * 10) : f.field_name + ' ' + n]),
    ),
  })),
)
let next = 2
function addRow() {
  const data = {}
  const master = props.master ?? {}
  // The design preview uses labels as sample values, not live relation records.
  const options = Object.fromEntries(
    Object.entries(master).map(([k, value]) => [k, [{ value, label: value }]]),
  )
  applyLineDefaults(
    props.rules ?? [],
    props.relation.id,
    props.fields,
    props.masterFields ?? [],
    master,
    data,
    props.scene,
    options,
  )
  rows.value.push({ key: String(++next), scene: 'insert', data })
}
const modes = computed(() =>
  rows.value.length ? [...new Set(rows.value.map((r) => r.scene))] : [props.scene],
)
const columns = computed(() =>
  props.fields
    .filter((f) => modes.value.some((m) => fieldAccess(f, m) !== 'hidden'))
    .map((f) =>
      locks.value.some((r) => !r.field_id || r.field_id === f.id)
        ? { ...f, is_insert_readonly: true, is_update_readonly: true }
        : f,
    ),
)
if (props.preview)
  watch(
    modes,
    () =>
      emit('sample', {
        relation: props.relation,
        lines: rows.value,
        columns: props.fields,
        scenes: modes.value,
      }),
    { immediate: true },
  )
const visible = (code?: string) =>
  columns.value.some(
    (f) => f.field_code === code && modes.value.every((m) => fieldAccess(f, m) !== 'hidden'),
  )
const totals = computed(() => documentTotals(props.relation, rows.value))
</script>
<style scoped lang="scss">
.line-preview {
  overflow-x: auto;
  :is(th, td) {
    text-align: start;
    padding: 6px 12px;
    border-color: var(--app-border);
  }
  th {
    background: var(--app-surface-muted);
    color: var(--app-text-muted);
    font-weight: 600;
  }
  [draggable='true'] {
    cursor: grab;
  }
  :is(th, td):first-child {
    width: 36px;
    text-align: center;
    color: var(--app-text-muted);
  }
  .numeric {
    text-align: end;
    font-variant-numeric: tabular-nums;
  }
  :deep(.q-field) {
    min-width: 110px;
  }
}
.summary {
  display: flex;
  align-items: center;
  gap: 12px;
  flex-wrap: wrap;
  font-size: 12px;
  padding: 9px 14px;
  background: var(--app-surface-muted);
  color: var(--app-text-muted);
}
.summary b {
  color: var(--app-text-strong);
  font-size: 14px;
  margin-inline-start: 4px;
}
</style>

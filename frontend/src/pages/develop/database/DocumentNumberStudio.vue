<template>
  <div class="number-studio">
    <section class="settings">
      <header>
        <strong><q-icon name="pin" color="primary" size="21px" />{{ t('numbering.title') }}</strong>
        <q-toggle
          dense
          color="primary"
          :label="t('numbering.enabled')"
          :model-value="rule.enabled"
          @update:model-value="set({ enabled: $event })"
        />
      </header>
      <div class="form-fields">
        <q-select
          class="wide"
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :options="options"
          :model-value="rule.field_id || null"
          :label="t('numbering.field')"
          @update:model-value="set({ field_id: $event })"
        />
        <q-input
          dense
          outlined
          hide-bottom-space
          maxlength="24"
          :label="t('numbering.prefix')"
          :model-value="rule.prefix"
          @update:model-value="set({ prefix: String($event ?? '') })"
        />
        <q-select
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :label="t('numbering.digits')"
          :options="widths"
          :model-value="rule.digits"
          @update:model-value="set({ digits: $event })"
        />
        <q-select
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :label="t('numbering.date')"
          :options="formats"
          :model-value="rule.date_format"
          @update:model-value="changeFormat"
        />
        <q-select
          dense
          outlined
          hide-bottom-space
          emit-value
          map-options
          :label="t('numbering.reset')"
          :options="cycles"
          :model-value="rule.reset"
          @update:model-value="set({ reset: $event })"
        />
        <q-toggle
          class="wide"
          dense
          color="primary"
          :label="t('numbering.manual')"
          :model-value="rule.allow_manual"
          @update:model-value="set({ allow_manual: $event })"
        />
      </div>
      <q-banner v-if="problem" dense class="problem">
        <template #avatar><q-icon name="error_outline" color="negative" /></template>
        {{ problem }}
      </q-banner>
      <footer v-if="numbering?.field_id">
        <q-btn
          dense
          flat
          icon="delete_outline"
          color="negative"
          :label="t('numbering.clear')"
          @click="clear"
        />
      </footer>
    </section>
    <section class="preview-area">
      <header>
        <strong>{{ t('numbering.preview') }}</strong>
        <q-input
          class="date"
          outlined
          dense
          hide-bottom-space
          type="date"
          :label="t('numbering.sampleDate')"
          :model-value="day"
          min="1900-01-01"
          max="9998-12-31"
          @update:model-value="changeDay"
        />
      </header>
      <div class="segments">
        <template v-for="(part, i) in parts" :key="i">
          <div v-if="part" :class="'piece piece-' + i">
            <b>{{ part }}</b>
            <span>{{ t('numbering.' + ['prefix', 'date', 'serial'][i]) }}</span>
          </div>
        </template>
      </div>
      <q-markup-table flat bordered wrap-cells separator="horizontal" class="samples">
        <thead>
          <tr>
            <th>{{ t('numbering.event') }}</th>
            <th>{{ t('numbering.sampleDate') }}</th>
            <th>{{ selected?.field_name || t('numbering.field') }}</th>
          </tr>
        </thead>
        <tbody>
          <tr v-for="item in examples" :key="item.label">
            <td>{{ item.label }}</td>
            <td>{{ item.date }}</td>
            <td>{{ item.value }}</td>
          </tr>
        </tbody>
      </q-markup-table>
      <div class="hint"><q-icon name="info_outline" size="16px" />{{ t('numbering.sample') }}</div>
    </section>
  </div>
</template>

<script setup lang="ts">
import { computed, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import type { DocumentNumbering, NumberPeriod, TableField } from '@/api/services/sys-table'
import { businessDate, canNumber, nextPeriod, numberParts, numberPeriods } from './document-number'

const props = defineProps<{
  fields: TableField[]
  numbering?: DocumentNumbering | undefined
  flowField?: number | undefined
}>()
const emit = defineEmits<{ change: [rule: DocumentNumbering] }>()
const { t } = useI18n()
const day = ref(businessDate())
const fields = computed(() => props.fields.filter((f) => canNumber(f, props.flowField)))
const options = computed(() =>
  fields.value.map((f) => ({ label: f.field_name + ' (' + f.field_code + ')', value: f.id })),
)
const empty: DocumentNumbering = {
  enabled: false,
  field_id: 0,
  prefix: '',
  date_format: 'day',
  reset: 'day',
  digits: 4,
  allow_manual: true,
}
const rule = computed(() => props.numbering ?? empty)
const selected = computed(() => fields.value.find((f) => f.id === rule.value.field_id))
const widths = computed(() =>
  Array.from({ length: 8 }, (_, i) => ({
    label: t('transfer.serialDigits', { n: i + 2 }),
    value: i + 2,
  })),
)
const formats = computed(() =>
  numberPeriods.map((value) => ({ label: t('transfer.date_' + value), value })),
)
const cycles = computed(() =>
  numberPeriods
    .slice(0, numberPeriods.indexOf(rule.value.date_format) + 1)
    .map((value) => ({ label: t('transfer.reset_' + value), value })),
)
const parts = computed(() => numberParts(rule.value, day.value))
const problem = computed(() => {
  if (!fields.value.length) return t('numbering.noFields')
  if (!selected.value && (rule.value.enabled || rule.value.field_id)) return t('numbering.choose')
  const length = selected.value?.field_length
  if (length && Array.from(parts.value.join('')).length > length)
    return t('numbering.overflow', { n: length })
  return ''
})
const examples = computed(() => {
  const n = rule.value
  const next = nextPeriod(day.value, n.reset)
  return [
    { label: t('numbering.first'), date: day.value, value: parts.value.join('') },
    { label: t('numbering.second'), date: day.value, value: numberParts(n, day.value, 2).join('') },
    {
      label: t(n.reset === 'none' ? 'numbering.tomorrow' : 'numbering.next'),
      date: next,
      value: numberParts(n, next, n.reset === 'none' ? 3 : 1).join(''),
    },
  ]
})
function set(change: Partial<DocumentNumbering>) {
  emit('change', { ...rule.value, ...change })
}
function clear() {
  emit('change', { ...empty })
}
function changeFormat(value: NumberPeriod) {
  const reset =
    numberPeriods.indexOf(rule.value.reset) > numberPeriods.indexOf(value)
      ? value
      : rule.value.reset
  set({ date_format: value, reset })
}
function changeDay(value: string | number | null) {
  if (
    typeof value === 'string' &&
    /^\d{4}-\d\d-\d\d$/.test(value) &&
    value >= '1900-01-01' &&
    value <= '9998-12-31'
  )
    day.value = value
}
</script>
<style scoped lang="scss">
.number-studio {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(340px, 390px) minmax(0, 1fr);
  background: var(--app-surface);
  color: var(--app-text-strong);
  overflow: auto;
  section {
    padding: 24px;
    min-width: 0;
  }
  header,
  strong,
  .hint {
    display: flex;
    align-items: center;
    gap: 8px;
  }
  header {
    min-height: 40px;
    justify-content: space-between;
    flex-wrap: wrap;
  }
  strong {
    font-size: 16px;
  }
}
.settings {
  border-right: 1px solid var(--app-border);
  background: var(--app-surface-muted);
}
.form-fields {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 20px 12px;
  margin: 22px 0;
}
.wide {
  grid-column: 1/-1;
}
.problem {
  color: var(--q-negative);
  background: transparent;
}
footer {
  padding-top: 14px;
  border-top: 1px solid var(--app-border);
}
.preview-area {
  width: min(100%, 900px);
  margin: 0 auto;
}
.date {
  width: 184px;
}
.segments {
  display: flex;
  gap: 8px;
  justify-content: center;
  align-items: end;
  flex-wrap: wrap;
  margin: 40px 0;
}
.piece {
  display: grid;
  text-align: center;
  gap: 8px;
  min-width: 62px;
  max-width: 100%;
}
.piece b {
  padding: 6px 8px;
  border-bottom: 2px solid currentColor;
  font:
    600 24px/1.35 ui-monospace,
    monospace;
  overflow-wrap: anywhere;
}
.piece-0 b {
  color: var(--q-primary);
}
.piece-2 b {
  color: #118270;
}
.hint,
.piece span {
  font-size: 13px;
  color: var(--app-text-muted);
}
.hint {
  margin-top: 16px;
  align-items: flex-start;
}
.samples {
  th,
  td {
    white-space: normal;
    text-align: left;
    overflow-wrap: anywhere;
  }
  th {
    background: var(--app-surface-muted);
    color: var(--app-text-muted);
  }
  td:last-child {
    font:
      600 14px ui-monospace,
      monospace;
  }
}
@media (max-width: 850px) {
  .number-studio {
    display: block;
    section {
      padding: 16px;
    }
  }
  .settings {
    border-right: 0;
    border-bottom: 1px solid var(--app-border);
  }
  .segments {
    margin: 22px 0;
    gap: 5px;
  }
  .piece b {
    font-size: 18px;
  }
  .samples th,
  .samples td {
    padding: 8px;
  }
}
</style>

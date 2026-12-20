<template>
  <div class="rule-workspace">
    <aside class="catalog">
      <div class="heading">
        {{ t('rules.list') }} <q-space />
        <q-btn-dropdown
          flat
          dense
          color="primary"
          icon="add"
          :label="t('rules.add')"
          no-caps
          :disable="!tabs.length || rules.length >= 64"
        >
          <q-list dense>
            <q-item v-for="kind in kinds" :key="kind" clickable v-close-popup @click="add(kind)">
              <q-item-section avatar><q-icon :name="icons[kind]" color="primary" /></q-item-section>
              <q-item-section>{{ t('rules.' + kind) }}</q-item-section>
            </q-item>
          </q-list>
        </q-btn-dropdown>
      </div>
      <q-list class="q-px-sm q-pb-md">
        <q-item v-for="(r, i) in rules" :key="i" clickable :active="i === index" @click="index = i">
          <q-item-section avatar><q-icon :name="icons[r.kind]" size="19px" /></q-item-section>
          <q-item-section
            ><q-item-label class="ellipsis">{{ r.name || t('rules.' + r.kind) }}</q-item-label>
            <q-item-label caption>{{ t('rules.' + r.kind) }}</q-item-label></q-item-section
          >
          <q-item-section side
            ><q-icon
              :name="r.enabled ? 'check_circle' : 'pause_circle_outline'"
              size="15px"
              :color="r.enabled ? 'positive' : 'grey'"
          /></q-item-section>
        </q-item>
      </q-list>
      <q-separator />
      <div class="heading">{{ t('rules.linkages') }}</div>
      <q-list dense class="q-px-sm q-pb-md">
        <q-item v-for="f in linked" :key="f.id" clickable @click="emit('field', f)">
          <q-item-section avatar><q-icon name="link" /></q-item-section>
          <q-item-section
            >{{ f.field_name
            }}<q-item-label caption>{{
              parseLinkageConfig(f)?.tableCode
            }}</q-item-label></q-item-section
          >
          <q-item-section side><q-icon name="open_in_new" size="15px" /></q-item-section>
        </q-item>
        <div v-if="!linked.length" class="caption q-pl-sm">{{ t('rules.none') }}</div>
      </q-list>
      <q-separator />
      <div class="heading">
        {{ t('rules.totals') }}<q-space /><q-btn
          dense
          flat
          round
          color="primary"
          icon="add"
          :aria-label="t('studio.relation')"
          @click="emit('addRelation')"
          ><q-tooltip>{{ t('studio.relation') }}</q-tooltip></q-btn
        >
      </div>
      <q-list dense class="q-px-sm">
        <q-item v-for="r in tabs" :key="r.id" clickable @click="emit('relation', r)">
          <q-item-section avatar><q-icon name="table_rows" /></q-item-section>
          <q-item-section
            >{{ r.document_tab
            }}<q-item-label caption>{{ metricLabel(r) }}</q-item-label></q-item-section
          >
          <q-item-section side><q-icon name="open_in_new" size="15px" /></q-item-section>
        </q-item>
      </q-list>
    </aside>
    <main class="editor">
      <div v-if="!rule" class="blank">
        <q-icon name="account_tree" size="32px" color="primary" />
        <strong>{{ tabs.length ? t('rules.add') : t('rules.noTabs') }}</strong>
        <q-btn
          v-if="!tabs.length"
          color="primary"
          icon="add"
          :label="t('studio.relation')"
          @click="emit('addRelation')"
        />
        <template v-else>
          <q-btn
            v-for="k in kinds"
            :key="k"
            outline
            color="primary"
            no-caps
            :icon="icons[k]"
            :label="t('rules.' + k)"
            @click="add(k)"
          />
        </template>
      </div>
      <template v-else>
        <div class="toolbar">
          <q-icon :name="icons[rule.kind]" size="22px" color="primary" />
          <q-input
            dense
            borderless
            class="col"
            input-class="text-weight-bold"
            :model-value="rule.name"
            maxlength="64"
            :aria-label="t('rules.name')"
            :placeholder="t('rules.name')"
            @update:model-value="patch({ name: String($event ?? '') })"
            ><template #append><q-icon name="edit" size="15px" /></template
          ></q-input>
          <q-toggle
            dense
            color="primary"
            :label="t(rule.enabled ? 'rules.enabled' : 'rules.disabled')"
            :model-value="rule.enabled"
            @update:model-value="patch({ enabled: $event })"
          />
          <q-btn
            dense
            flat
            round
            icon="delete_outline"
            :aria-label="t('rules.remove')"
            @click="remove"
            ><q-tooltip>{{ t('rules.remove') }}</q-tooltip></q-btn
          >
        </div>
        <template v-if="rule.kind === 'calculate' || rule.kind === 'validate'">
          <section>
            <div class="heading">
              <q-icon name="functions" />{{
                t(rule.kind === 'calculate' ? 'rules.formula' : 'rules.condition')
              }}<q-space />
              <q-btn-toggle
                dense
                no-caps
                unelevated
                toggle-color="primary"
                color="grey-2"
                text-color="grey-9"
                :model-value="rule.metric"
                :options="metrics"
                @update:model-value="changeMetric"
              />
            </div>
            <div class="formula">
              <q-select
                v-bind="selectProps"
                :model-value="rule.left_id || null"
                :options="operands"
                :label="t('rules.left')"
                @update:model-value="selectLeft"
              />
              <q-select
                v-if="rule.kind === 'calculate'"
                v-bind="selectProps"
                :options="options(['subtract', 'add'])"
                :model-value="rule.operation"
                :label="t('rules.operator')"
                @update:model-value="patch({ operation: $event })"
              />
              <strong v-else class="text-center text-primary">{{ t('rules.gt') }}</strong>
              <q-select
                v-bind="selectProps"
                :model-value="rule.right_id || null"
                :options="operands.filter((o) => o.value !== rule?.left_id)"
                :label="t('rules.right')"
                @update:model-value="patch({ right_id: $event })"
              />
            </div>
            <div v-if="!validPair" class="text-negative q-mt-md">{{ t('rules.invalidPair') }}</div>
            <div v-else class="expression">
              {{ operandName(rule.left_id) }}
              {{ rule.kind === 'validate' ? '>' : rule.operation === 'add' ? '+' : '−' }}
              {{ operandName(rule.right_id) }}
              <template v-if="rule.kind === 'calculate'">
                = <b>{{ rule.name }}</b></template
              >
            </div>
          </section>
          <section v-if="rule.kind === 'calculate'">
            <div class="heading"><q-icon name="tune" />{{ t('rules.result') }}</div>
            <div class="pair">
              <q-select
                v-bind="selectProps"
                :label="t('rules.position')"
                :options="options(['header', 'footer'])"
                :model-value="rule.position"
                @update:model-value="patch({ position: $event })"
              />
              <q-select
                dense
                outlined
                :label="t('rules.precision')"
                :options="[0, 1, 2, 3, 4, 5, 6]"
                :model-value="rule.precision ?? 0"
                @update:model-value="patch({ precision: $event })"
              />
            </div>
            <div class="choices">
              <span>{{ t('rules.scenes') }}</span>
              <q-checkbox
                v-for="s in scenes"
                :key="s"
                dense
                size="sm"
                :label="t('studio.' + s)"
                :model-value="rule.scenes ?? []"
                :val="s"
                :disable="rule.scenes?.length === 1 && rule.scenes.includes(s)"
                @update:model-value="patch({ scenes: $event })"
              />
            </div>
            <div class="note"><q-icon name="info_outline" />{{ t('rules.display') }}</div>
          </section>
          <section v-else>
            <div class="heading"><q-icon name="verified_user" />{{ t('rules.validate') }}</div>
            <q-select
              v-bind="selectProps"
              :label="t('rules.policy')"
              :options="options(['block', 'warn'])"
              :model-value="rule.operation"
              @update:model-value="patch({ operation: $event })"
            />
            <q-input
              dense
              outlined
              class="q-mt-md"
              :label="t('rules.message')"
              maxlength="160"
              :model-value="rule.message"
              @update:model-value="patch({ message: String($event ?? '') })"
            />
          </section>
        </template>
        <template v-else>
          <section>
            <div class="heading">
              <q-icon name="link" />{{
                t(rule.kind === 'lock' ? 'rules.condition' : 'rules.mapping')
              }}
            </div>
            <div class="pair">
              <q-select
                v-bind="selectProps"
                :label="t('rules.source')"
                :options="sources"
                :model-value="rule.source_id"
                @update:model-value="patch({ source_id: $event })"
              />
              <q-input
                v-if="rule.kind === 'lock'"
                dense
                outlined
                :label="t('rules.equals')"
                maxlength="128"
                :model-value="rule.match"
                @update:model-value="patch({ match: String($event ?? '') })"
              />
            </div>
          </section>
          <section>
            <div class="heading">
              <q-icon :name="icons[rule.kind]" />{{ t('rules.' + rule.kind) }}
            </div>
            <div class="pair">
              <q-select
                v-bind="selectProps"
                :options="tabOptions"
                :model-value="rule.relation_id"
                :label="t('rules.tab')"
                @update:model-value="patch({ relation_id: $event, field_id: 0 })"
              />
              <q-select
                v-bind="selectProps"
                :options="targets"
                :model-value="rule.field_id || (rule.kind === 'lock' ? 0 : null)"
                :label="t('rules.target')"
                @update:model-value="patch({ field_id: $event })"
              />
            </div>
            <div class="note">
              <q-icon name="info_outline" />{{
                t(rule.kind === 'lock' ? 'rules.lockPolicy' : 'rules.fillPolicy')
              }}
            </div>
          </section>
        </template>
      </template>
    </main>
    <aside class="trial">
      <div class="heading">
        <q-icon name="play_circle_outline" />{{ t('rules.trial') }}<q-space />
        <q-btn flat round dense icon="restart_alt" :aria-label="t('rules.reset')" @click="reset"
          ><q-tooltip>{{ t('rules.reset') }}</q-tooltip></q-btn
        >
      </div>
      <q-btn-toggle
        class="scene"
        spread
        dense
        no-caps
        unelevated
        toggle-color="primary"
        :options="scenes.map((value) => ({ value, label: t('studio.' + value) }))"
        v-model="scene"
      />
      <div class="inputs">
        <label v-for="f in sampleFields" :key="f.id">
          {{ f.field_name }}
          <form-design-input :field="f" :scene="scene" v-model="master[f.field_code]" />
        </label>
      </div>
      <q-tabs v-model="active" align="left" dense no-caps active-color="primary">
        <q-tab v-for="tab in tabs" :key="tab.id" :name="tab.id" :label="tab.document_tab || ''" />
      </q-tabs>
      <div
        v-for="tab in tabs"
        v-show="tab.id === active"
        :key="[tab.id, scene, revision].join('-')"
      >
        <form-design-lines
          preview
          :fields="columns(tab)"
          :relation="tab"
          :scene="scene"
          :master="master"
          :master-fields="table.table_fields"
          :rules="rules"
          @sample="samples[tab.id] = $event"
        />
      </div>
      <div class="totals" aria-live="polite">
        <template v-for="total in trialTotals" :key="total.relation.id">
          <div v-if="total.qtyColumn">
            {{ total.relation.document_tab }} · {{ t('document.qtyTotal') }}
            <b>{{ total.quantity }}</b>
          </div>
          <div v-if="total.amountColumn">
            {{ total.relation.document_tab }} · {{ t('document.amountTotal') }}
            <b>{{ total.amount }}</b>
          </div>
        </template>
        <div v-for="s in result.summaries" :key="s.name" class="result">
          {{ s.name }}<b>{{ s.value }}</b>
        </div>
        <div v-for="message in result.errors" :key="message" class="text-negative">
          {{ message }}
        </div>
        <div v-for="message in result.warnings" :key="message" class="text-warning">
          {{ message }}
        </div>
      </div>
    </aside>
  </div>
</template>
<script setup lang="ts">
import { computed, ref, watch } from 'vue'
import { useQuasar } from 'quasar'
import { useI18n } from 'vue-i18n'
import type {
  DocumentRule,
  DocumentRuleKind,
  FormLayout,
  RuntimeTableMetadata,
  TableRelation,
  TableField,
} from '@/api/services/sys-table'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
import { parseLinkageConfig } from '@/utils/field-metadata'
import { SysTableFieldType } from '@/types/enum'
import { documentFields } from '@/pages/detail/document-lines'
import { runDocumentRules, visibleTotals, type RuleGroup } from '@/pages/detail/document-rules'
import { scenes, type ChildSchemas } from './form-design'
import FormDesignLines from './FormDesignLines.vue'
import FormDesignInput from './FormDesignInput.vue'

const props = defineProps<{
  table: RuntimeTableMetadata
  tabs: TableRelation[]
  layout: FormLayout
  children: ChildSchemas
}>()
const emit = defineEmits<{
  change: [rules: DocumentRule[]]
  field: [field: TableField]
  relation: [tab: TableRelation]
  addRelation: []
}>()
const scene = defineModel<FieldScene>('scene', { required: true })
const index = defineModel<number>('index', { required: true })
const { t } = useI18n()
const q = useQuasar()
const selectProps = {
  dense: true,
  outlined: true,
  emitValue: true,
  mapOptions: true,
  hideBottomSpace: true,
}
const icons = {
  calculate: 'calculate',
  fill: 'input',
  lock: 'lock_outline',
  validate: 'verified_user',
}
const kinds = Object.keys(icons) as DocumentRuleKind[]
const rules = computed(() => props.layout.rules ?? [])
const rule = computed(() => rules.value[index.value])
watch(
  () => rules.value.length,
  (n) => {
    if (index.value >= n) index.value = Math.max(0, n - 1)
  },
  { immediate: true },
)
const linked = computed(() => props.table.table_fields.filter((f) => parseLinkageConfig(f)))
const columns = (r: TableRelation) =>
  documentFields(props.children[r.id]?.table_fields ?? [], r, scenes, props.layout)
const options = (keys: string[]) =>
  keys.map((value) => ({ value, label: t('rules.' + (value === 'add' ? 'addOp' : value)) }))
const metrics = computed(() => options(['amount', 'quantity']))
function metricLabel(r: TableRelation) {
  return (
    [
      r.quantity_field && t('document.qtyTotal'),
      (r.amount_field || (r.quantity_field && r.price_field)) && t('document.amountTotal'),
    ]
      .filter(Boolean)
      .join(' / ') || t('studio.noSum')
  )
}
function choices(metric: DocumentRule['metric']) {
  return props.tabs
    .filter((r) => {
      const totals = visibleTotals({
        relation: r,
        lines: [],
        columns: columns(r),
        scenes: ['insert', 'update'],
      })
      return metric === 'amount' ? totals.amountColumn : totals.qtyColumn
    })
    .map((r) => ({ label: r.document_tab, value: r.id }))
}
const operands = computed(() => choices(rule.value?.metric))
const operandName = (id?: number) => operands.value.find((o) => o.value === id)?.label
const validPair = computed(
  () =>
    operandName(rule.value?.left_id) &&
    operandName(rule.value?.right_id) &&
    rule.value?.left_id !== rule.value?.right_id,
)
function changeMetric(metric: 'amount' | 'quantity') {
  const list = choices(metric)
  patch({ metric, left_id: list[0]?.value ?? 0, right_id: list[1]?.value ?? 0 })
}
function selectLeft(id: number) {
  const current = rule.value
  if (!current) return
  patch({
    left_id: id,
    ...(current.right_id === id && { right_id: current.left_id ?? 0 }),
  })
}
const textField = (f: TableField) =>
  [SysTableFieldType.VARCHAR, SysTableFieldType.TEXT].includes(f.field_type)
const fieldOption = (f: TableField) => ({ value: f.id, label: f.field_name })
const sources = computed(() =>
  props.table.table_fields
    .filter(
      (f) =>
        !f.is_primary_key &&
        !f.system_managed &&
        f.is_insert_show &&
        f.is_update_show &&
        (rule.value?.kind === 'lock' || textField(f) || parseLinkageConfig(f)?.mode === 'relation'),
    )
    .map(fieldOption),
)
const tabOptions = computed(() => props.tabs.map((r) => ({ value: r.id, label: r.document_tab })))
const targets = computed(() => {
  const tab = props.tabs.find((r) => r.id === rule.value?.relation_id)
  const fields = tab ? columns(tab) : []
  if (rule.value?.kind === 'lock')
    return [
      { value: 0, label: t('rules.all') },
      ...fields.filter((f) => f.is_update_show).map(fieldOption),
    ]
  return fields
    .filter(
      (f) =>
        fieldAccess(f, 'insert') === 'editable' &&
        textField(f) &&
        parseLinkageConfig(f)?.mode !== 'relation',
    )
    .map(fieldOption)
})
function patch(changes: Partial<DocumentRule>) {
  emit(
    'change',
    rules.value.map((r, i) => (i === index.value ? { ...r, ...changes } : r)),
  )
}
function add(kind: DocumentRuleKind) {
  let n = 1
  const base = t('rules.' + kind)
  while (rules.value.some((r) => r.name === base + ' ' + n)) n++
  const entry: DocumentRule = { name: base + ' ' + n, enabled: true, kind }
  if (kind === 'calculate' || kind === 'validate') {
    const metric = choices('amount').length >= 2 ? 'amount' : 'quantity'
    const list = choices(metric)
    Object.assign(
      entry,
      { metric, left_id: list[0]?.value ?? 0, right_id: list[1]?.value ?? 0 },
      kind === 'calculate'
        ? { operation: 'subtract', position: 'header', precision: 2, scenes: [...scenes] }
        : { operation: 'block', message: '' },
    )
  } else {
    entry.relation_id = props.tabs[0]!.id
  }
  index.value = rules.value.length
  emit('change', [...rules.value, entry])
}
function remove() {
  const i = index.value
  q.dialog({ title: t('rules.remove'), message: rule.value?.name ?? '', cancel: true }).onOk(() =>
    emit(
      'change',
      rules.value.filter((_, j) => i !== j),
    ),
  )
}
const master = ref<Record<string, string>>({})
const active = ref(props.tabs[0]?.id ?? 0)
const samples = ref<Record<number, RuleGroup>>({})
const revision = ref(0)
const sampleFields = computed(() =>
  props.table.table_fields.filter(
    (f) =>
      fieldAccess(f, scene.value) !== 'hidden' &&
      (rules.value.some((r) => r.source_id === f.id) || parseLinkageConfig(f)),
  ),
)
const trialGroups = computed(() => props.tabs.flatMap((r) => samples.value[r.id] ?? []))
const trialTotals = computed(() =>
  trialGroups.value.map((g) => ({ relation: g.relation, ...visibleTotals(g) })),
)
const result = computed(() => runDocumentRules(rules.value, trialGroups.value, scene.value))
watch(
  () => [index.value, rule.value?.relation_id, rule.value?.left_id],
  () => {
    const id = rule.value?.relation_id || rule.value?.left_id
    if (!props.tabs.some((r) => r.id === active.value) || id)
      active.value = id || props.tabs[0]?.id || 0
  },
  { immediate: true },
)
function reset() {
  master.value = {}
  samples.value = {}
  revision.value++
}
</script>
<style scoped lang="scss">
.rule-workspace {
  flex: 1;
  min-height: 0;
  display: grid;
  grid-template-columns: minmax(205px, 16%) minmax(440px, 1fr) minmax(395px, 35%);
  overflow: auto;
  background: var(--app-surface-muted);
  > * {
    min-width: 0;
    overflow: auto;
  }
  aside {
    background: var(--app-surface);
  }
  .heading,
  .toolbar,
  .choices,
  .note {
    display: flex;
    gap: 9px;
    align-items: center;
  }
  .heading {
    font-size: 14px;
    font-weight: 600;
    min-height: 50px;
    padding: 0 16px;
  }
  .heading > .q-icon {
    color: var(--q-primary);
    font-size: 18px;
  }
  .caption,
  .note {
    font-size: 12px;
    color: var(--app-text-muted);
  }
}
.catalog {
  border-right: 1px solid var(--app-border);
  .q-item {
    border-radius: 5px;
    padding: 9px 10px;
    min-height: 44px;
  }
  .q-item--active {
    background: color-mix(in srgb, var(--q-primary) 9%, transparent);
  }
  .q-item__section--avatar {
    min-width: 26px;
    padding-right: 6px;
    :deep(.q-icon) {
      font-size: 18px;
    }
  }
}
.editor {
  padding: 16px 20px;
  .toolbar {
    gap: 14px;
    margin-bottom: 16px;
  }
  .toolbar .q-input {
    font-size: 17px;
    min-width: 80px;
  }
  section {
    background: var(--app-surface);
    padding: 0 18px 20px;
    margin-bottom: 14px;
    border-radius: 6px;
    border: 1px solid var(--app-border);
  }
  section .heading {
    padding: 0;
    margin-bottom: 6px;
    min-height: 56px;
  }
  .formula,
  .pair {
    display: grid;
    gap: 10px;
    align-items: center;
    grid-template-columns: minmax(0, 1fr) minmax(0, 1fr);
  }
  .formula {
    grid-template-columns: minmax(0, 1fr) 100px minmax(0, 1fr);
  }
  .expression {
    background: var(--app-surface-muted);
    padding: 14px;
    margin-top: 16px;
    border-radius: 4px;
    overflow-wrap: anywhere;
    b {
      color: var(--q-primary);
    }
  }
  .choices {
    gap: 20px;
    flex-wrap: wrap;
    margin-top: 20px;
  }
  .note {
    margin-top: 18px;
    line-height: 1.6;
  }
  .blank {
    display: flex;
    align-items: center;
    flex-direction: column;
    gap: 16px;
    padding: 60px 12px;
  }
}
.trial {
  border-left: 1px solid var(--app-border);
  padding: 0 16px;
  .heading {
    padding: 0;
  }
  .scene {
    background: var(--app-surface-muted);
    padding: 3px;
  }
  .inputs {
    display: grid;
    grid-template-columns: repeat(2, minmax(0, 1fr));
    gap: 12px;
    margin-block: 16px;
  }
  label {
    display: grid;
    gap: 5px;
    font-size: 12px;
    color: var(--app-text-muted);
  }
  .q-tabs {
    border-bottom: 1px solid var(--app-border);
  }
  :deep(.q-tab__label) {
    font-size: 13px;
  }
  :deep(.line-preview :is(td, th)) {
    padding-inline: 4px;
  }
  :deep(.line-preview .q-field) {
    min-width: 82px;
  }
  :deep(.line-preview .q-field__control) {
    padding-inline: 5px;
  }
  .totals {
    margin: 14px 0;
    font-variant-numeric: tabular-nums;
  }
  .totals > div {
    display: flex;
    justify-content: space-between;
    gap: 12px;
    padding: 8px;
    overflow-wrap: anywhere;
  }
  .result {
    border-top: 1px solid var(--app-border);
    font-weight: 600;
    align-items: center;
    b {
      font-size: 19px;
      color: var(--q-primary);
    }
  }
}
@media (max-width: 1110px) {
  .rule-workspace {
    grid-template-columns: 200px minmax(0, 1fr);
    grid-template-rows: auto auto;
    display: grid;
    align-content: start;
  }
  .catalog {
    grid-row: span 2;
  }
  .trial {
    grid-column: 2;
    padding-bottom: 12px;
  }
}
@media (max-width: 720px) {
  .rule-workspace {
    display: block;
  }
  .catalog {
    max-height: 215px;
  }
  .editor {
    padding: 12px;
    .formula,
    .pair {
      grid-template-columns: 1fr;
    }
    .heading {
      flex-wrap: wrap;
    }
  }
}
</style>

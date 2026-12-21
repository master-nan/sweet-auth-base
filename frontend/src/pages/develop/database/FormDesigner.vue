<template>
  <q-dialog :model-value="true" maximized persistent @escape-key="close">
    <q-card class="studio" flat>
      <header class="studio-bar">
        <div class="identity">
          <q-icon name="dashboard_customize" /><strong class="ellipsis"
            >{{ table?.table_name || tableCode }}<q-tooltip>{{ tableCode }}</q-tooltip></strong
          >
        </div>
        <q-tabs v-if="!preview" dense no-caps inline-label active-color="primary" v-model="mode">
          <q-tab
            name="config"
            icon="tune"
            :label="t('studio.config')"
            @click="source = selectedTab ? active : 0"
          />
          <q-tab name="list" icon="view_list" :label="t('listStudio.title')" />
          <q-tab name="design" icon="view_quilt" :label="t('studio.design')" />
          <q-tab name="numbering" icon="pin" :label="t('numbering.title')" />
          <q-tab name="rules" icon="account_tree" :label="t('rules.title')" />
          <q-tab name="flow" icon="alt_route" :label="t('flow.title')" />
        </q-tabs>
        <span v-else class="muted">{{ t('studio.sample') }}</span>
        <q-space />
        <div class="actions" v-if="table && !failure">
          <q-btn
            v-if="preview"
            unelevated
            color="primary"
            icon="arrow_back"
            :label="t('studio.back')"
            @click="mode = previousMode"
          />
          <template v-else>
            <q-btn
              flat
              dense
              round
              icon="undo"
              :aria-label="t('studio.undo')"
              :disable="!undo.length"
              @click="restore(undo, redo)"
              ><q-tooltip>{{ t('studio.undo') }}</q-tooltip></q-btn
            >
            <q-btn
              flat
              dense
              round
              icon="redo"
              :aria-label="t('studio.redo')"
              :disable="!redo.length"
              @click="restore(redo, undo)"
              ><q-tooltip>{{ t('studio.redo') }}</q-tooltip></q-btn
            >
            <q-btn
              outline
              no-caps
              color="primary"
              icon="visibility"
              :label="t('studio.preview')"
              @click="openPreview"
            />
            <q-btn-dropdown
              outline
              no-caps
              color="primary"
              icon="save_as"
              :label="t('studio.draft')"
              split
              @click="saveDraft"
            >
              <q-list
                ><q-item clickable v-close-popup :disable="!hasDraft" @click="loadDraft"
                  ><q-item-section>{{ t('studio.restore') }}</q-item-section></q-item
                ></q-list
              >
            </q-btn-dropdown>
            <q-btn
              unelevated
              color="primary"
              icon="save"
              :label="t('rules.save')"
              @click="save"
            />
          </template>
        </div>
        <q-btn flat round dense icon="close" :aria-label="t('ui.close')" @click="close"
          ><q-tooltip>{{ t('ui.close') }}</q-tooltip></q-btn
        >
      </header>
      <q-banner v-if="failure" class="text-negative"
        >{{ failure
        }}<template #action
          ><q-btn flat icon="refresh" :label="t('studio.reload')" @click="refresh()" /></template
      ></q-banner>
      <template v-else-if="table">
        <list-designer
          v-if="mode === 'list' || (preview && previousMode === 'list')"
          :fields="table.table_fields"
          :view="layout.list_view"
          :preview="preview"
          @change="updateList"
          @field="emit('field', $event, tableCode)"
        />
        <document-number-studio
          v-else-if="mode === 'numbering'"
          :fields="table.table_fields"
          :flow-field="layout.flow?.field_id"
          :numbering="layout.numbering"
          @change="setNumbering"
        />
        <document-flow-studio
          v-else-if="mode === 'flow'"
          :table="table"
          :tabs="tabs"
          :flow="layout.flow"
          :rules="layout.rules ?? []"
          @change="setFlow"
        />
        <document-rule-studio
          v-else-if="mode === 'rules'"
          :table="table"
          :tabs="tabs"
          :layout="layout"
          :children="children"
          v-model:scene="scene"
          v-model:index="ruleIndex"
          @change="setRules"
          @field="emit('field', $event, tableCode)"
          @relation="emit('relation', $event)"
          @add-relation="emit('addRelation')"
        />
        <div v-else-if="mode === 'config'" class="config">
          <q-tabs v-model="source" align="left" active-color="primary" inline-label no-caps dense>
            <q-tab :name="0" :label="table.table_name" />
            <q-tab
              v-for="r in tabs"
              :key="r.id"
              :name="r.id"
              :label="r.document_tab || ''"
              @click="selectTab(r.id)"
            />
          </q-tabs>
          <q-markup-table flat dense class="matrix">
            <thead>
              <tr>
                <th>{{ t('studio.field') }}</th>
                <th>{{ t('studio.type') }}</th>
                <th>{{ t('studio.list') }}</th>
                <th v-for="s in scenes" :key="s">{{ t('studio.' + s) }}</th>
                <th>{{ t('studio.position') }}</th>
                <th>{{ t('ui.actions') }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="f in configFields" :key="f.id" :class="{ chosen: fieldId === f.id }">
                <td>
                  {{ f.field_name }}<small>{{ f.field_code }}</small>
                </td>
                <td>{{ SysTableFieldInputTypeMap[f.input_type] }}</td>
                <td>
                  <q-icon
                    :name="f.is_list_show ? 'check_box' : 'check_box_outline_blank'"
                    :color="f.is_list_show ? 'primary' : 'grey-6'"
                  />
                </td>
                <td v-for="s in scenes" :key="s">
                  <span
                    :class="fieldAccess(f, s) === 'hidden' ? 'hidden-mode' : fieldAccess(f, s)"
                    >{{ t('document.' + fieldAccess(f, s)) }}</span
                  >
                </td>
                <td>
                  <q-btn
                    v-if="canLocate(f)"
                    dense
                    flat
                    no-caps
                    color="primary"
                    icon-right="north_east"
                    :label="
                      source ? activeRel?.document_tab || '' : groups[groupFor(f.id)]?.title || ''
                    "
                    @click="locate(f)"
                  />
                  <span v-else class="muted">{{
                    f.is_list_show && !scenes.some((s) => fieldAccess(f, s) !== 'hidden')
                      ? t('studio.onlyList')
                      : '—'
                  }}</span>
                </td>
                <td>
                  <q-btn
                    dense
                    flat
                    round
                    color="primary"
                    icon="edit"
                    :aria-label="t('ui.editFields')"
                    @click="editField(f)"
                    ><q-tooltip>{{ t('ui.editFields') }}</q-tooltip></q-btn
                  >
                </td>
              </tr>
            </tbody>
          </q-markup-table>
        </div>
        <div v-else class="workspace" :class="{ preview, drawer }">
          <aside v-if="!preview" class="library">
            <div class="panel-head">
              {{ t('studio.library')
              }}<q-btn
                flat
                dense
                round
                icon="tune"
                @click="config(0)"
                :aria-label="t('studio.config')"
                ><q-tooltip>{{ t('studio.config') }}</q-tooltip></q-btn
              >
            </div>
            <div class="panel-part">
              <div class="part-title">
                {{ t('studio.master') }}<span class="muted">{{ visible.length }}</span>
              </div>
              <button
                v-for="f in visible"
                :key="f.id"
                class="lib-item"
                type="button"
                :class="{ chosen: f.id === fieldId }"
                draggable="true"
                @dragstart="start($event, 'field', f.id)"
                @dragend="stop"
                @click="pick(f.id)"
              >
                <q-icon :name="symbol(f)" /><span class="ellipsis">{{ f.field_name }}</span
                ><q-icon name="drag_indicator" />
                <q-tooltip>{{ f.field_code }}</q-tooltip>
              </button>
            </div>
            <div class="panel-part">
              <div class="part-title">
                {{ t('studio.tabs')
                }}<q-btn
                  dense
                  flat
                  round
                  size="sm"
                  icon="add"
                  :aria-label="t('studio.addRelation')"
                  @click="emit('addRelation')"
                  ><q-tooltip>{{ t('studio.addRelation') }}</q-tooltip></q-btn
                >
              </div>
              <button
                v-for="r in tabs"
                :key="r.id"
                class="lib-item"
                type="button"
                :class="{ chosen: selectedTab && active === r.id }"
                draggable="true"
                @dragstart="start($event, 'tab', r.id)"
                @dragend="stop"
                @dragover.prevent
                @drop.prevent="dropTab(r.id)"
                @click="selectTab(r.id)"
              >
                <q-icon name="table_chart" color="primary" /><span class="ellipsis">{{
                  r.document_tab
                }}</span
                ><small>1:N</small>
              </button>
            </div>
          </aside>
          <main>
            <div class="canvas-tools">
              <q-btn
                v-if="!preview"
                class="library-toggle"
                flat
                dense
                icon="view_sidebar"
                :aria-label="t('studio.library')"
                @click="drawer = !drawer"
                ><q-tooltip>{{ t('studio.library') }}</q-tooltip></q-btn
              >
              <q-btn-toggle
                v-model="scene"
                dense
                unelevated
                no-caps
                class="segment"
                :options="sceneOptions"
              />
              <q-space />
              <template v-if="scene !== 'detail'">
                <span class="muted">{{ t('studio.columns') }}</span>
                <q-btn-group flat class="segment">
                  <q-btn
                    v-for="(icon, i) in columnIcons"
                    :key="i"
                    flat
                    dense
                    :icon="icon"
                    :aria-pressed="columns === i + 1"
                    :aria-label="t('ui.formColumnChoice', { count: i + 1 })"
                    @click="setColumns(i + 1)"
                  >
                    <q-tooltip>{{ t('ui.formColumnChoice', { count: i + 1 }) }}</q-tooltip>
                  </q-btn>
                </q-btn-group>
              </template>
              <q-btn
                v-if="!preview"
                flat
                dense
                icon="add"
                color="primary"
                :label="t('studio.section')"
                @click="addGroup"
              />
            </div>
            <div ref="canvas" class="canvas">
              <section
                v-for="(g, i) in groups"
                v-show="!preview || g.fields.length"
                :key="g.key"
                class="paper"
                :class="{
                  selected: !preview && !selectedTab && !fieldId && groupIndex === i,
                  target: over === 'g' + i,
                }"
                @dragover.prevent="hover('g' + i, 'field')"
                @drop.prevent="dropField(i)"
              >
                <header>
                  <button
                    type="button"
                    class="section-name"
                    @click="preview ? toggle(i) : selectGroup(i)"
                  >
                    {{ g.title || t('studio.newSection') }}
                  </button>
                  <q-space /><span v-if="!preview" class="muted">{{
                    t('studio.count', { count: g.fields.length })
                  }}</span>
                  <q-btn
                    dense
                    round
                    flat
                    :icon="folded.has(i) ? 'expand_more' : 'expand_less'"
                    :aria-label="g.title"
                    :aria-expanded="!folded.has(i)"
                    @click="toggle(i)"
                  />
                </header>
                <div
                  v-show="!folded.has(i)"
                  class="fields"
                  :style="{ '--cols': scene === 'detail' ? 4 : columns }"
                >
                  <div
                    v-for="f in g.fields"
                    :key="f.id"
                    class="field"
                    :style="spanStyle(f)"
                    :class="{ selected: !preview && fieldId === f.id, target: over === 'f' + f.id }"
                    :draggable="!preview"
                    @dragstart="start($event, 'field', f.id)"
                    @dragend="stop"
                    @dragover.stop.prevent="hover('f' + f.id, 'field')"
                    @drop.stop.prevent="dropField(i, f.id)"
                  >
                    <component
                      :is="preview ? 'div' : 'button'"
                      class="field-body"
                      @click="!preview && pick(f.id)"
                    >
                      <span class="caption"
                        ><span
                          v-if="!f.is_null && fieldAccess(f, scene) === 'editable'"
                          class="text-negative"
                          >*</span
                        >{{ f.field_name }}
                        <q-icon
                          v-if="fieldAccess(f, scene) === 'readonly' && scene !== 'detail'"
                          name="lock_outline"
                        />
                        <q-icon
                          v-if="!preview && fieldId === f.id"
                          name="drag_indicator"
                          class="q-ml-auto"
                        />
                      </span>
                      <form-design-input
                        v-if="preview"
                        v-model="values[f.field_code]"
                        :scene="scene"
                        :field="f"
                      />
                      <span
                        v-else
                        class="control"
                        :class="{
                          locked: fieldAccess(f, scene) === 'readonly',
                          detail: scene === 'detail',
                        }"
                      >
                        <span class="ellipsis">{{
                          scene === 'detail' ? '—' : SysTableFieldInputTypeMap[f.input_type]
                        }}</span>
                        <q-icon v-if="scene !== 'detail'" :name="symbol(f)" />
                      </span>
                    </component>
                  </div>
                  <span v-if="!g.fields.length" class="empty">{{ t('studio.empty') }}</span>
                </div>
              </section>
              <section
                v-if="tabs.length"
                class="paper lines"
                :class="{ selected: !preview && selectedTab }"
              >
                <div v-if="preview" class="trial-summary">
                  <span
                    v-for="s in sampleResult.summaries.filter((x) => x.position === 'header')"
                    :key="s.name"
                    >{{ s.name }} <b>{{ s.value }}</b></span
                  >
                </div>
                <q-tabs
                  dense
                  no-caps
                  inline-label
                  align="left"
                  active-color="primary"
                  :model-value="active"
                  @update:model-value="selectTab"
                >
                  <q-tab
                    v-for="r in tabs"
                    :key="r.id"
                    :name="r.id"
                    :draggable="!preview"
                    :label="r.document_tab || ''"
                    @click="selectTab(r.id)"
                    @dragstart="start($event, 'tab', r.id)"
                    @dragend="stop"
                    @dragover.prevent="hover('t' + r.id, 'tab')"
                    @drop.prevent="dropTab(r.id)"
                    :class="{ target: over === 't' + r.id }"
                  />
                </q-tabs>
                <div
                  v-for="r in tabs"
                  v-show="r.id === active"
                  :key="r.id + '-' + scene + '-' + preview"
                >
                  <form-design-lines
                    :fields="allColumns(r)"
                    :relation="r"
                    :scene="scene"
                    :preview="preview"
                    :rules="layout.rules ?? []"
                    :master="values"
                    :master-fields="table.table_fields"
                    @sample="samples[r.id] = $event"
                    @move="moveColumn"
                  />
                </div>
                <div v-if="preview" class="trial-summary">
                  <span
                    v-for="s in sampleResult.summaries.filter((x) => x.position === 'footer')"
                    :key="s.name"
                    >{{ s.name }} <b>{{ s.value }}</b></span
                  >
                  <span v-for="m in sampleResult.errors" :key="m" class="text-negative">{{
                    m
                  }}</span>
                  <span v-for="m in sampleResult.warnings" :key="m" class="text-warning">{{
                    m
                  }}</span>
                </div>
              </section>
            </div>
          </main>
          <aside v-if="!preview" class="properties">
            <div class="panel-head">
              {{
                t(selectedTab ? 'studio.tabProps' : field ? 'studio.props' : 'studio.sectionProps')
              }}
            </div>
            <template v-if="selectedTab && activeRel">
              <div class="panel-part">
                <div class="reference">
                  <q-icon color="primary" name="table_chart" />
                  <div>
                    {{ activeRel.document_tab }}<small>{{ activeRel.related_table_code }}</small>
                  </div>
                </div>
                <div class="pair">
                  {{ t('studio.key') }}<span>{{ activeRel.foreign_key }}</span>
                </div>
                <div class="pair">
                  {{ t('studio.summary') }}<span>{{ summary }}</span>
                </div>
                <q-btn
                  flat
                  dense
                  icon-right="north_east"
                  color="primary"
                  :label="t('studio.relation')"
                  @click="emit('relation', activeRel)"
                />
                <order-buttons
                  :position="tabs.indexOf(activeRel)"
                  :count="tabs.length"
                  @move="shiftTab"
                />
              </div>
              <div class="panel-part">
                <div class="part-title">
                  {{ t('studio.order')
                  }}<q-btn
                    flat
                    dense
                    icon-right="north_east"
                    color="primary"
                    :label="t('studio.config')"
                    @click="config(active)"
                  />
                </div>
                <div
                  v-for="(f, i) in columnsView"
                  :key="f.id"
                  draggable="true"
                  class="column-item"
                  :class="{ target: over === 'c' + f.id }"
                  @dragstart="start($event, 'column', f.id)"
                  @dragend="stop"
                  @dragover.prevent="hover('c' + f.id, 'column')"
                  @drop.prevent="dropColumn(f.id)"
                >
                  <q-icon name="drag_indicator" /><span class="ellipsis"
                    >{{ f.field_name }}<q-tooltip>{{ f.field_name }}</q-tooltip></span
                  >
                  <small>{{ t('document.' + fieldAccess(f, scene)) }}</small>
                  <order-buttons
                    :position="i"
                    :count="columnsView.length"
                    compact
                    @move="moveColumn(f.id, columnsView[i + $event]!.id)"
                  />
                </div>
                <p v-if="!columnsView.length">{{ t('studio.none') }}</p>
                <p class="muted">{{ t('studio.rule') }}</p>
              </div>
            </template>
            <template v-else-if="field">
              <div class="panel-part">
                <div class="reference">
                  <q-icon color="primary" :name="symbol(field)" />
                  <div>
                    {{ field.field_name }}<small>{{ field.field_code }}</small>
                  </div>
                </div>
                <div class="pair">
                  {{ t('studio.type')
                  }}<span>{{ SysTableFieldInputTypeMap[field.input_type] }}</span>
                </div>
                <div class="pair">
                  {{ t('studio.required') }}<span>{{ t(field.is_null ? 'ui.no' : 'ui.yes') }}</span>
                </div>
              </div>
              <div class="panel-part">
                <div class="part-title">{{ t('studio.layout') }}</div>
                <label>{{ t('studio.move') }}</label>
                <q-select
                  dense
                  outlined
                  emit-value
                  map-options
                  :model-value="groupIndex"
                  :options="groupOptions"
                  @update:model-value="moveField"
                />
                <label>{{ t(scene === 'detail' ? 'studio.detailWidth' : 'studio.width') }}</label>
                <q-btn-toggle
                  dense
                  no-caps
                  unelevated
                  spread
                  class="segment"
                  :model-value="width"
                  :options="widthOptions"
                  @update:model-value="setWidth"
                />
                <order-buttons :position="fieldIndex" :count="members.length" @move="shiftField" />
              </div>
              <div class="panel-part">
                <div class="part-title">
                  {{ t('studio.origin')
                  }}<q-btn
                    flat
                    dense
                    icon-right="north_east"
                    color="primary"
                    :label="t('studio.config')"
                    @click="config(0)"
                  />
                </div>
                <div class="pair">
                  {{ t('studio.list')
                  }}<span>{{ t(field.is_list_show ? 'studio.shown' : 'document.hidden') }}</span>
                </div>
                <div class="pair" v-for="s in scenes" :key="s">
                  {{ t('studio.' + s)
                  }}<span
                    :class="
                      fieldAccess(field, s) === 'hidden' ? 'hidden-mode' : fieldAccess(field, s)
                    "
                    >{{ t('document.' + fieldAccess(field, s)) }}</span
                  >
                </div>
                <q-btn
                  flat
                  dense
                  color="primary"
                  icon="edit"
                  :label="t('ui.editFields')"
                  @click="editField(field)"
                />
              </div>
            </template>
            <div v-else-if="group" class="panel-part">
              <label>{{ t('studio.title') }}</label>
              <q-input
                ref="titleInput"
                outlined
                dense
                maxlength="64"
                :model-value="group.title"
                @change="rename"
                @keyup.enter="($event.target as HTMLInputElement).blur()"
              />
              <order-buttons :position="groupIndex" :count="groups.length" @move="shiftGroup" />
              <q-btn
                v-if="groups.length > 1"
                flat
                dense
                icon="delete_outline"
                color="negative"
                :disable="!!group.field_ids.length"
                :label="t('studio.remove')"
                @click="removeGroup"
              />
              <small v-if="groups.length > 1 && group.field_ids.length">{{
                t('studio.emptyOnly')
              }}</small>
              <button
                v-for="f in members"
                :key="f.id"
                type="button"
                class="lib-item"
                @click="pick(f.id)"
              >
                <q-icon :name="symbol(f)" />{{ f.field_name }}
              </button>
            </div>
            <div v-if="relatedRules.length" class="panel-part">
              <strong>{{ t('rules.related') }}</strong>
              <button
                v-for="item in relatedRules"
                :key="item.index"
                class="lib-item"
                type="button"
                @click="openRule(item.index)"
              >
                <q-icon name="account_tree" />{{ item.rule.name }}<q-space /><q-icon
                  name="chevron_right"
                />
              </button>
            </div>
          </aside>
        </div>
      </template>
      <q-inner-loading :showing="busy" />
    </q-card>
  </q-dialog>
</template>
<script setup lang="ts">
import { computed, onMounted, nextTick, ref, watch, shallowRef } from 'vue'
import { LocalStorage, useQuasar, type QInput } from 'quasar'
import { useI18n } from 'vue-i18n'
import { biSquare, biLayoutSplit, biLayoutThreeColumns } from '@quasar/extras/bootstrap-icons'
import cloneDeep from 'lodash/cloneDeep'
import isEqual from 'lodash/isEqual'
import {
  useTableApi,
  type DocumentRule,
  type TableField,
  type TableRelation,
  type RuntimeTableMetadata,
} from '@/api/services/sys-table'
import { useUserStore } from '@/stores/user'
import { SysTableFieldInputTypeMap } from '@/types/enum'
import { getFieldControlType } from '@/utils/field-metadata'
import {
  fieldAccess,
  getFieldDetailSpan,
  getFieldFormSpan,
  type FieldScene,
} from '@/utils/field-layout'
import { formSections } from '@/utils/form-layout'
import { documentFields, documentRelations } from '@/pages/detail/document-lines'
import {
  reconcileLayout,
  scenes,
  placeField,
  moveItem,
  type Draft,
  type ChildSchemas,
  type DesignerMode,
} from './form-design'
import type { ListView } from '@/api/services/sys-table'
import ListDesigner from './ListDesigner.vue'
import OrderButtons from './OrderButtons.vue'
import FormDesignLines from './FormDesignLines.vue'
import FormDesignInput from './FormDesignInput.vue'
import DocumentRuleStudio from './DocumentRuleStudio.vue'
import DocumentFlowStudio from './DocumentFlowStudio.vue'
import type { DocumentFlow, DocumentNumbering } from '@/api/services/sys-table'
import DocumentNumberStudio from './DocumentNumberStudio.vue'
import { numberParts, numberingField } from './document-number'
import { runDocumentRules, type RuleGroup } from '@/pages/detail/document-rules'

const props = defineProps<{ tableCode: string; initialMode?: DesignerMode; initialDetail?: boolean }>()
const emit = defineEmits<{
  close: []
  saved: []
  field: [f: TableField, code: string]
  relation: [r: TableRelation]
  addRelation: []
}>()
const { t } = useI18n()
const api = useTableApi(),
  q = useQuasar(),
  user = useUserStore()
const table = shallowRef<RuntimeTableMetadata>()
const children = shallowRef<ChildSchemas>({})
const initial: Draft = { layout: { columns: 2, sections: [], tabs: [] }, widths: [] }
const draft = ref<Draft>(cloneDeep(initial)),
  saved = ref<Draft>(initial)
const busy = ref(false),
  failure = ref(''),
  mode = ref<DesignerMode | 'preview'>(props.initialMode ?? 'design')
const previousMode = ref<DesignerMode>('design')
const ruleIndex = ref(0)
const samples = ref<Record<number, RuleGroup>>({})
const sampleResult = computed(() =>
  runDocumentRules(layout.value.rules ?? [], Object.values(samples.value), scene.value),
)
function openPreview() {
  previousMode.value = mode.value === 'preview' ? 'design' : mode.value
  samples.value = {}
  mode.value = 'preview'
}
function updateList(view: ListView) {
  change(() => {
    layout.value.list_view = view
  })
}
function openRule(index: number) {
  ruleIndex.value = index
  mode.value = 'rules'
}
function setNumbering(rule: DocumentNumbering) {
  change(() => { layout.value.numbering = rule })
}
function setFlow(flow: DocumentFlow) {
  change(() => {
    layout.value.flow = flow
  })
}
function setRules(rules: DocumentRule[]) {
  change(() => {
    layout.value.rules = rules
  })
}
const preview = computed(() => mode.value === 'preview')
const scene = ref<FieldScene>('update'),
  active = ref(0),
  source = ref(0),
  selectedTab = ref(false)
const fieldId = ref(0),
  sectionIndex = ref(0),
  drawer = ref(false),
  folded = ref(new Set<number>())
const titleInput = ref<QInput>()
const values = ref<Record<string, string>>({})
const undo = ref<Draft[]>([]),
  redo = ref<Draft[]>([])
const hasDraft = ref(false)
const draftKey = computed(() => 'sweet-admin.form-draft.' + user.user_name + '.' + table.value?.id)
const layout = computed(() => draft.value.layout)
const previewColumns = ref(2)
const columns = computed(() => (preview.value ? previewColumns.value : layout.value.columns))
const tabs = computed(() => documentRelations(table.value?.table_relations, layout.value))
const activeRel = computed(() => tabs.value.find((r) => r.id === active.value))
const relatedRules = computed(() =>
  (layout.value.rules ?? []).flatMap((rule, index) => {
    const matches = selectedTab.value
      ? [rule.relation_id, rule.left_id, rule.right_id].includes(active.value)
      : fieldId.value && fieldId.value === rule.source_id
    return matches ? [{ rule, index }] : []
  }),
)
const configFields = computed(() =>
  source.value
    ? (children.value[source.value]?.table_fields ?? [])
    : (table.value?.table_fields ?? []),
)
const visible = computed(() =>
  (table.value?.table_fields ?? [])
    .filter((f) => fieldAccess(f, scene.value) !== 'hidden')
    .map((f) => ({
      ...f,
      ...draft.value.widths.find((w) => w.field_id === f.id),
      ...numberingField(f, layout.value.numbering, scene.value === 'insert'),
      ...(layout.value.flow?.enabled && layout.value.flow.field_id === f.id
        ? { is_insert_readonly: true, is_update_readonly: true }
        : {}),
    })),
)
const groups = computed(() => formSections(visible.value, layout.value, t('ui.basicInfo'), true))
const field = computed(() => visible.value.find((f) => f.id === fieldId.value))
const groupFor = (id: number) => layout.value.sections.findIndex((g) => g.field_ids.includes(id))
const groupIndex = computed(() => (field.value ? groupFor(field.value.id) : sectionIndex.value))
const group = computed(() => layout.value.sections[groupIndex.value])
const members = computed(() => groups.value[groupIndex.value]?.fields ?? [])
const fieldIndex = computed(() => members.value.findIndex((f) => f.id === fieldId.value))
const columnIcons = [biSquare, biLayoutSplit, biLayoutThreeColumns]
const sceneOptions = computed(() => scenes.map((value) => ({ value, label: t('studio.' + value) })))
const groupOptions = computed(() => groups.value.map((g, value) => ({ value, label: g.title })))
const widthKey = computed(() => (scene.value === 'detail' ? 'detail_span' : 'form_span'))
const width = computed(() => field.value?.[widthKey.value] || 0)
const widthOptions = computed(() =>
  (scene.value === 'detail'
    ? ['auto', 'single', 'double', 'full']
    : ['auto', 'single', 'full']
  ).map((label, i) => ({ value: i === 3 ? 4 : i, label: t('studio.' + label) })),
)
function spanStyle(f: TableField) {
  const span = scene.value === 'detail' ? getFieldDetailSpan(f) : getFieldFormSpan(f)
  if (span === (scene.value === 'detail' ? 4 : 2)) return { gridColumn: '1/-1' }
  return { gridColumn: span === 2 ? 'span 2' : 'auto' }
}
const symbols: Record<string, string> = {
  number: 'tag',
  boolean: 'toggle_on',
  select: 'expand_more',
  cascader: 'account_tree',
  date: 'calendar_today',
  datetime: 'event',
  time: 'schedule',
  textarea: 'notes',
  file: 'attach_file',
}
function symbol(f: TableField) {
  return symbols[getFieldControlType(f)] || 'text_fields'
}
const allColumns = (r: TableRelation) =>
  documentFields(children.value[r.id]?.table_fields ?? [], r, scenes, layout.value)
const columnsView = computed(() =>
  activeRel.value
    ? allColumns(activeRel.value).filter((f) => fieldAccess(f, scene.value) !== 'hidden')
    : [],
)
const summary = computed(() => {
  const r = activeRel.value
  if (!r) return ''
  const label = (code?: string) =>
    allColumns(r).find((f) => f.field_code === code)?.field_name || ''
  const qty = label(r.quantity_field),
    amount = label(r.amount_field),
    price = label(r.price_field)
  return (
    [qty, amount || (qty && price ? qty + ' × ' + price : '')].filter(Boolean).join(' / ') ||
    t('studio.noSum')
  )
})
function config(id: number) {
  source.value = id
  mode.value = 'config'
}
function canLocate(f: TableField) {
  return source.value
    ? activeRel.value && allColumns(activeRel.value).some((x) => x.id === f.id)
    : groupFor(f.id) >= 0
}
function locate(f: TableField) {
  if (fieldAccess(f, scene.value) === 'hidden')
    scene.value = scenes.find((s) => fieldAccess(f, s) !== 'hidden') ?? scene.value
  mode.value = 'design'
  if (source.value) selectTab(source.value)
  else pick(f.id)
}
function editField(f: TableField) {
  emit(
    'field',
    f,
    mode.value === 'config' && source.value
      ? children.value[source.value]!.table_code
      : props.tableCode,
  )
}
function selectTab(id: number) {
  active.value = id
  selectedTab.value = true
  fieldId.value = 0
  drawer.value = false
}
function pick(id: number) {
  fieldId.value = id
  selectedTab.value = false
  drawer.value = false
  sectionIndex.value = Math.max(0, groupFor(id))
  folded.value.delete(sectionIndex.value)
  void nextTick(() =>
    canvas.value?.querySelector('.field.selected')?.scrollIntoView({ block: 'nearest' }),
  )
}
const canvas = ref<HTMLElement>()
function selectGroup(i: number) {
  sectionIndex.value = i
  fieldId.value = 0
  selectedTab.value = false
  drawer.value = false
}
function toggle(i: number) {
  if (folded.value.has(i)) folded.value.delete(i)
  else folded.value.add(i)
}
function normalize() {
  folded.value.clear()
  if (!activeRel.value) active.value = tabs.value[0]?.id ?? 0
  if (!active.value) selectedTab.value = false
  if (!children.value[source.value]) source.value = 0
  if (!field.value) fieldId.value = 0
  if (!group.value) sectionIndex.value = 0
}
watch(scene, normalize)
watch(mode, () => {
  folded.value.clear()
  previewColumns.value = layout.value.columns
  values.value = {}
  const flow = layout.value.flow
  const status = visible.value.find(f => flow?.enabled && f.id === flow.field_id)
  if (status && flow) values.value[status.field_code] = flow.initial
  const numbering = layout.value.numbering
  const number = visible.value.find(f => numbering?.enabled && f.id === numbering.field_id)
  if (number && numbering) values.value[number.field_code] = numberParts(numbering).join('')
  drawer.value = false
})
function change(fn: () => void) {
  const before = cloneDeep(draft.value)
  fn()
  if (isEqual(before, draft.value)) return
  undo.value.push(before)
  if (undo.value.length > 50) undo.value.shift()
  redo.value = []
}
function restore(from: Draft[], to: Draft[]) {
  const last = from.pop()
  if (!last) return
  to.push(draft.value)
  draft.value = last
  normalize()
}
function setColumns(n: number) {
  if (n !== 1 && n !== 2 && n !== 3) return
  if (preview.value) previewColumns.value = n
  else
    change(() => {
      layout.value.columns = n
    })
}
function setWidth(n: number) {
  const key = widthKey.value,
    id = fieldId.value
  change(() => {
    const list = draft.value.widths
    let w = list.find((x) => x.field_id === id)
    if (!w) {
      w = { field_id: id }
      list.push(w)
    }
    w[key] = n
  })
}
function addGroup() {
  if (groups.value.length >= 64) {
    q.notify(t('studio.max'))
    return
  }
  change(() =>
    layout.value.sections.push({
      title: t('studio.newSection') + ' ' + (groups.value.length + 1),
      field_ids: [],
    }),
  )
  selectGroup(layout.value.sections.length - 1)
  void nextTick(() => {
    titleInput.value?.select()
    canvas.value?.querySelector('.paper.selected')?.scrollIntoView({ block: 'nearest' })
  })
}
function rename(value: string) {
  if (group.value)
    change(() => {
      group.value!.title = String(value ?? '').trim()
    })
}
function removeGroup() {
  if (!group.value || group.value.field_ids.length || groups.value.length < 2) return
  change(() => layout.value.sections.splice(groupIndex.value, 1))
  selectGroup(0)
  folded.value.clear()
}
function shiftGroup(d: number) {
  const i = groupIndex.value
  change(() => moveItem(layout.value.sections, i, i + d))
  selectGroup(i + d)
  folded.value.clear()
}
function moveField(i: number, id = fieldId.value, target?: number) {
  change(() => placeField(layout.value, id, i, target))
  pick(id)
}
function shiftField(d: number) {
  moveField(groupIndex.value, fieldId.value, members.value[fieldIndex.value + d]?.id)
}
function moveColumn(id: number, target: number) {
  const ids = layout.value.tabs.find((x) => x.relation_id === active.value)?.field_ids
  if (ids) change(() => moveItem(ids, ids.indexOf(id), ids.indexOf(target)))
  selectTab(active.value)
}
function shiftTab(d: number) {
  const i = tabs.value.findIndex((r) => r.id === active.value)
  change(() => moveItem(layout.value.tabs, i, i + d))
}
type DragKind = 'tab' | 'field' | 'column'
let dragging: { kind: DragKind; id: number } | undefined
const over = ref('')
function start(e: DragEvent, kind: DragKind, id: number) {
  if (preview.value) return
  dragging = { kind, id }
  e.dataTransfer?.setData('text/plain', String(id))
}
function hover(key: string, kind: DragKind) {
  if (dragging?.kind === kind) over.value = key
}
function stop() {
  dragging = undefined
  over.value = ''
}
function dropField(group: number, target?: number) {
  if (dragging?.kind === 'field') moveField(group, dragging.id, target)
  stop()
}
function dropTab(id: number) {
  if (dragging?.kind === 'tab') {
    selectTab(dragging.id)
    shiftTab(
      tabs.value.findIndex((r) => r.id === id) - tabs.value.findIndex((r) => r.id === active.value),
    )
  }
  stop()
}
function dropColumn(target: number) {
  if (dragging?.kind === 'column') moveColumn(dragging.id, target)
  stop()
}

async function refresh(changedField?: number) {
  busy.value = true
  failure.value = ''
  try {
    const res = await api.queryTableByCode(props.tableCode)
    if (!res.success || !res.data) throw new Error(res.message)
    const schemas: ChildSchemas = {}
    await Promise.all(
      documentRelations(res.data.table_relations).map(async (r) => {
        if (!r.related_table_code) throw new Error(t('studio.loadingError'))
        const child = await api.queryTableByCode(r.related_table_code)
        if (!child.success || !child.data) throw new Error(child.message)
        schemas[r.id] = child.data
      }),
    )
    const first = !table.value
    const original = reconcileLayout(res.data, schemas, t('ui.basicInfo'))
    if (changedField)
      draft.value.widths = draft.value.widths.filter((w) => w.field_id !== changedField)
    const pending = first
      ? cloneDeep(original)
      : reconcileLayout(res.data, schemas, t('ui.basicInfo'), draft.value)
    children.value = schemas
    table.value = res.data
    saved.value = original
    draft.value = pending
    hasDraft.value = LocalStorage.has(draftKey.value)
    undo.value = []
    redo.value = []
    if (first) {
      scene.value =
        scenes.find(
          (s) =>
            s === 'update' && res.data.table_fields.some((f) => fieldAccess(f, s) !== 'hidden'),
        ) ?? (res.data.table_fields.some((f) => f.is_insert_show) ? 'insert' : 'detail')
      if (props.initialDetail) scene.value = 'detail'
      fieldId.value = visible.value[0]?.id ?? 0
    }
    normalize()
  } catch (e) {
    failure.value = (e instanceof Error && e.message) || t('studio.loadingError')
  } finally {
    busy.value = false
  }
}
defineExpose({ refresh })
onMounted(() => refresh())
function close() {
  if (busy.value) return
  if (
    isEqual(draft.value, saved.value) ||
    isEqual(LocalStorage.getItem(draftKey.value), draft.value)
  )
    emit('close')
  else q.dialog({ message: t('studio.discard'), cancel: true }).onOk(() => emit('close'))
}
function saveDraft() {
  LocalStorage.set(draftKey.value, draft.value)
  hasDraft.value = true
  q.notify({ type: 'positive', message: t('studio.local') })
}
function loadDraft() {
  q.dialog({ message: t('studio.draftWarning'), cancel: true }).onOk(() => {
    const d = LocalStorage.getItem<Draft>(draftKey.value)
    if (!table.value || !d?.layout?.sections?.length || !Array.isArray(d.widths)) return
    const next = reconcileLayout(table.value, children.value, t('ui.basicInfo'), d)
    change(() => {
      draft.value = next
    })
    normalize()
  })
}
async function save() {
  if (!table.value || busy.value) return
  if (layout.value.sections.some((g) => !g.title.trim())) {
    q.notify({ type: 'warning', message: t('studio.invalid') })
    return
  }
  busy.value = true
  try {
    const result = await api.saveFormLayout(table.value, layout.value, draft.value.widths)
    if (!result.success) {
      q.notify({ type: 'negative', message: result.message || t('studio.invalid') })
      return
    }
    LocalStorage.remove(draftKey.value)
    saved.value = cloneDeep(draft.value)
    draft.value.widths = []
    await refresh()
    emit('saved')
    q.notify({ type: 'positive', message: t('studio.saved') })
  } finally {
    busy.value = false
  }
}
</script>
<style scoped lang="scss">
.trial-summary:not(:empty) {
  display: flex;
  flex-wrap: wrap;
  justify-content: flex-end;
  padding: 12px;
  gap: 12px;
  b {
    color: var(--q-primary);
    font-size: 16px;
    margin-left: 6px;
  }
}
.studio {
  display: flex;
  flex-direction: column;
  color: var(--app-text-strong);
  background: var(--app-surface);
  font-size: 13px;
  overflow: hidden;
  button:not(.q-btn) {
    font: inherit;
    cursor: pointer;
    background: transparent;
    color: inherit;
    border: 0;
    text-align: start;
    padding: 0;
  }
  small,
  .muted,
  label {
    color: var(--app-text-muted);
    font-size: 12px;
    font-weight: 400;
  }
  small {
    display: block;
    overflow-wrap: anywhere;
  }
  label {
    display: block;
    margin: 10px 0 5px;
  }
  :deep(.q-btn) {
    font-size: 13px;
    text-transform: none;
  }
  :deep(.q-tab__label) {
    font-size: 13px;
  }
  :deep(.q-tab__icon) {
    font-size: 18px;
  }
  :deep(.q-field--dense:not(.q-textarea) .q-field__control),
  :deep(.q-field--dense .q-field__marginal) {
    min-height: 34px;
    height: 34px;
    font-size: 13px;
  }
  .editable {
    color: var(--q-positive);
  }
  .hidden-mode {
    color: var(--app-text-muted);
  }
  .chosen,
  .lib-item.chosen,
  .lib-item:hover {
    color: var(--q-primary);
    background: var(--app-primary-soft);
  }
}
.studio-bar,
.actions,
.identity,
.panel-head,
.part-title,
.pair,
.reference,
.column-item,
.canvas-tools,
.lib-item,
.paper header,
.caption,
.control {
  display: flex;
  align-items: center;
  gap: 8px;
  min-width: 0;
}
.studio-bar {
  padding: 0 16px;
  min-height: 58px;
  border-bottom: 1px solid var(--app-border);
  flex-wrap: wrap;
  gap: 12px;
}
.studio-bar .q-tabs {
  align-self: stretch;
}
.actions {
  flex-wrap: wrap;
}
.identity {
  font-size: 15px;
  max-width: 260px;
  margin-inline-end: 8px;
}
.identity .q-icon {
  font-size: 20px;
  padding: 7px;
  border-radius: 6px;
  background: var(--q-primary);
  color: white;
}
.workspace {
  display: grid;
  grid-template-columns: clamp(186px, 17%, 268px) minmax(0, 1fr) clamp(254px, 21%, 324px);
  min-height: 0;
  flex: 1;
}
.workspace.preview {
  grid-template-columns: minmax(0, 1fr);
}
.library,
.properties,
.config,
.canvas {
  overflow: auto;
  min-width: 0;
  min-height: 0;
}
.library {
  border-inline-end: 1px solid var(--app-border);
}
.properties {
  border-inline-start: 1px solid var(--app-border);
}
.panel-head,
.part-title,
.pair,
.control {
  justify-content: space-between;
}
.panel-head {
  min-height: 50px;
  padding-inline: 16px;
  font-weight: 600;
  font-size: 14px;
  border-bottom: 1px solid var(--app-border);
}
.panel-part {
  padding: 14px;
  border-bottom: 1px solid var(--app-border);
}
.part-title {
  font-weight: 600;
  margin-bottom: 8px;
}
.studio .lib-item {
  width: 100%;
  min-height: 36px;
  padding: 5px 8px;
  border-radius: 4px;
}
.lib-item .q-icon,
.column-item .q-icon,
.control .q-icon {
  color: var(--app-text-muted);
  font-size: 16px;
}
.lib-item :last-child,
.column-item small {
  margin-inline-start: auto;
}
.reference {
  font-size: 14px;
  font-weight: 600;
  margin-bottom: 12px;
  overflow-wrap: anywhere;
}
.reference .q-icon {
  padding: 8px;
  font-size: 18px;
  background: var(--app-primary-soft);
  border-radius: 6px;
}
.pair {
  margin: 9px 0;
  color: var(--app-text-muted);
}
.pair span {
  text-align: end;
  color: var(--app-text-strong);
  overflow-wrap: anywhere;
}
.column-item {
  min-height: 36px;
  gap: 4px;
}
.column-item small {
  flex-shrink: 0;
}
.column-item :deep(.q-btn) {
  font-size: 11px;
}
main {
  display: flex;
  flex-direction: column;
  min-width: 0;
  min-height: 0;
}
.canvas-tools {
  min-height: 50px;
  padding: 8px 14px;
  flex-wrap: wrap;
  border-bottom: 1px solid var(--app-border);
}
.segment {
  padding: 3px;
  border-radius: 5px;
  background: var(--app-surface-muted);
  box-shadow: none;
}
.segment :deep(.q-btn) {
  min-width: 32px;
  padding: 3px 8px;
  font-size: 12px;
  border-radius: 4px !important;
}
.segment :deep(.q-btn[aria-pressed='true']) {
  color: var(--q-primary) !important;
  background: var(--app-surface) !important;
  box-shadow: 0 1px 4px rgba(44, 53, 80, 0.13);
  font-weight: 600;
}
.segment :deep(.q-icon) {
  font-size: 17px;
}
.canvas {
  flex: 1;
  padding: 16px;
  background: var(--app-surface-muted);
}
.paper {
  border-radius: 6px;
  background: var(--app-surface);
  border: 1px solid var(--app-border);
  margin: 0 auto 14px;
  min-width: 0;
}
.preview .paper {
  max-width: 1100px;
}
.paper header {
  padding: 6px 14px;
  min-height: 42px;
}
.studio button.section-name {
  font-weight: 650;
  font-size: 14px;
  border-inline-start: 3px solid var(--q-primary);
  padding-inline-start: 8px;
  line-height: 1.2;
  overflow-wrap: anywhere;
}
.fields {
  display: grid;
  grid-template-columns: repeat(var(--cols), minmax(0, 1fr));
  gap: 5px 10px;
  padding: 0 9px 10px;
}
.field {
  border: 1px solid transparent;
  padding: 5px;
  border-radius: 5px;
  min-width: 0;
}
.field-body {
  width: 100%;
  display: block;
}
.caption {
  margin-bottom: 5px;
  gap: 3px;
  overflow-wrap: anywhere;
  font-size: 13px;
  min-height: 20px;
}
.control {
  border: 1px solid var(--app-border);
  color: var(--app-text-muted);
  min-height: 34px;
  padding: 5px 10px;
  border-radius: 4px;
}
.locked {
  background: var(--app-surface-muted);
}
.detail {
  background: transparent;
  border: 0;
  border-radius: 0;
  border-bottom: 1px solid var(--app-border);
}
.empty {
  grid-column: 1/-1;
  border: 1px dashed var(--app-border);
  padding: 16px;
  text-align: center;
  color: var(--app-text-muted);
}
[draggable='true'],
.field[draggable='true'] button {
  cursor: grab;
}
.field[draggable='true']:hover {
  border-color: var(--q-primary);
}
.field.selected {
  background: var(--app-primary-soft);
}
.selected {
  border-color: var(--q-primary);
}
.target {
  outline: 2px dashed var(--q-primary);
  outline-offset: -2px;
}
.config {
  margin: 16px;
  border: 1px solid var(--app-border);
  border-radius: 6px;
}
.matrix {
  overflow: visible;
}
.matrix th,
.matrix td {
  text-align: start;
  padding: 9px 14px;
}
.matrix th {
  background: var(--app-surface-muted);
  position: sticky;
  top: 0;
  z-index: 2;
}
.library-toggle {
  display: none;
}
@media (max-width: 1040px) {
  .workspace {
    grid-template-columns: minmax(0, 1fr) 246px;
  }
  .library-toggle {
    display: inline-flex;
  }
  .library,
  .drawer .properties {
    display: none;
  }
  .drawer .library {
    display: block;
    order: 2;
    border-inline-start: 1px solid var(--app-border);
  }
  .studio-bar {
    padding: 6px 10px;
    gap: 5px;
  }
  .canvas {
    padding: 10px;
  }
}
@media (max-width: 760px) {
  .workspace {
    display: flex;
    flex-direction: column;
    overflow: auto;
  }
  .workspace > * {
    flex: none;
    overflow: visible;
  }
  .drawer .library {
    order: -1;
  }
  .canvas {
    overflow: visible;
  }
  .studio-bar {
    max-height: 40%;
    overflow: auto;
  }
  .studio-bar .q-tabs,
  .studio-bar .actions {
    flex: 0 0 100%;
    min-width: 0;
    order: 1;
  }
  .studio-bar .actions {
    gap: 4px;
  }
  .studio-bar .actions :deep(.q-btn) {
    font-size: 12px;
    padding: 4px 6px;
  }
  .studio-bar .q-tabs :deep(.q-tab) {
    padding: 0 6px;
  }
  .studio-bar .q-tabs :deep(.q-tab__icon) {
    display: none;
  }
  .fields {
    grid-template-columns: 1fr;
  }
  .field {
    grid-column: auto !important;
  }
}
</style>

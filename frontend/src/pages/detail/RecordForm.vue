<template>
  <base-content class="q-pa-sm record-form-page" :class="{ 'is-document': hasDetails }">
    <dynamic-form-dialog
      v-if="initialized && !loadError"
      v-model="formVisible"
      embedded
      adjustable-columns
      :layout="table?.form_layout"
      :edit-data="editData"
      :title="pageTitle"
      :fields="tableFields"
      :menu-id="resolvedMenuId"
      :table-code="tableCode"
      :submit-btn-text="submitText"
      :fields-heading="hasDetails ? t('ui.basicInfo') : ''"
      @submit="handleSubmit"
    >
      <template v-if="hasDetails" #custom-fields="{ formData, fieldOptions }">
        <document-details
          ref="detailEditor"
          :master-data="formData"
          :original="originalHeader"
          :master-fields="tableFields"
          :field-options="fieldOptions"
          :layout="table?.form_layout"
          :relations="table?.table_relations || []"
          :table-code="tableCode"
          :master-id="mode === 'edit' ? recordId : 0"
          :initial-relation="lineEdit?.relationId"
          :menu-id="resolvedMenuId"
        />
      </template>
    </dynamic-form-dialog>

    <q-inner-loading :showing="loading">
      <q-spinner color="primary" size="42px" />
    </q-inner-loading>

    <q-banner v-if="loadError" rounded class="record-form-error">
      <template #avatar>
        <q-icon name="error_outline" color="negative" />
      </template>
      {{ loadError }}
      <template #action>
        <q-btn flat color="primary" icon="arrow_back" :label="t(lineEdit ? 'flow.backDetail' : 'ui.backToList')" @click="goBackToList" />
      </template>
    </q-banner>
  </base-content>
</template>

<script setup lang="ts">
import { useI18n } from 'vue-i18n'

defineOptions({ name: 'record_form_page' })

import { computed, onMounted, ref, watch } from 'vue'
import { storeToRefs } from 'pinia'
import { useQuasar } from 'quasar'
import DocumentDetails from './DocumentDetails.vue'
import { useLineEdit } from '@/components/Toolbar/task-return'
import { documentRelations } from './document-lines'
import { actionBlocked } from './document-flow'
import { fieldAccess } from '@/utils/field-layout'
import cloneDeep from 'lodash/cloneDeep'
import isEqual from 'lodash/isEqual'
import { useRoute, useRouter } from 'vue-router'
import BaseContent from '@/components/BaseContent/BaseContent.vue'
import DynamicFormDialog from '@/components/FormDialog/DynamicFormDialog.vue'
import { isRevisionConflict, useGeneralizationApi } from '@/api/services/generalization'
import { compareRevision } from './revision'
import RevisionConflict from './RevisionConflict.vue'
import { useTableApi, type RuntimeTableMetadata, type TableField } from '@/api/services/sys-table'
import type { RouteData } from '@/types'
import { useUserStore } from '@/stores/user'
import { useTagViewStore } from '@/stores/tagView'
import { useBreadcrumbsStore } from '@/stores/breadcrumbs'
import { useLoadingStore } from '@/stores/loading'
import {
  findMenuByTableCode,
  findMenuPathByTableCode,
  findMenuTrailById,
} from '@/utils/menu-context'

const { t } = useI18n({ useScope: 'global' })

type FormMode = 'create' | 'edit' | 'copy'

const route = useRoute()
const router = useRouter()
const lineEdit = useLineEdit()
const userStore = useUserStore()
const tagViewStore = useTagViewStore()
const breadcrumbsStore = useBreadcrumbsStore()
const loadingStore = useLoadingStore()
const { loading } = storeToRefs(loadingStore)
const tableApi = useTableApi()
const generalizationApi = useGeneralizationApi()

const $q = useQuasar()
const detailEditor = ref<InstanceType<typeof DocumentDetails>>()
const saving = ref(false),
  initialized = ref(false)
const loadError = ref('')
const formVisible = ref(true)
const table = ref<RuntimeTableMetadata | null>(null)
const tableFields = ref<TableField[]>([])
const editData = ref<Record<string, any> | null>(null)
let originalHeader: Record<string, any> = {}

const hasDetails = computed(() => documentRelations(table.value?.table_relations).length > 0)
const mode = computed<FormMode>(() => {
  const value = String(route.params.mode || 'create')
  return value === 'edit' || value === 'copy' ? value : 'create'
})
const tableCode = computed(() => String(route.params.table_code || ''))
const recordId = computed(() => Number(route.params.id || 0))
const resolvedMenuId = computed(() => {
  return findMenuByTableCode(userStore.menus, tableCode.value)?.id || 0
})
const currentMenu = computed(() => findMenuByTableCode(userStore.menus, tableCode.value))

const pageTitle = computed(() => {
  const tableName = table.value?.table_name || tableCode.value || t('ui.record')
  if (mode.value === 'edit') return t('ui.editNamedRecordTitle', { tableName: tableName })
  if (mode.value === 'copy') return t('ui.copyNamedRecordTitle', { tableName: tableName })
  return t('ui.addNamedRecordTitle', { tableName: tableName })
})

const submitText = computed(() => hasDetails.value ? t('document.save') : mode.value === 'edit' ? t('ui.save') : t('ui.createRecord'))
const sourceListPath = computed(() => {
  return (
    findMenuPathByTableCode(userStore.menus, tableCode.value) ||
    `/admin/develop/generalization/${tableCode.value}`
  )
})

watch(formVisible, (value) => {
  if (!value) {
    goBackToList()
  }
})

onMounted(() => {
  void loadForm()
})

watch(
  () => [mode.value, tableCode.value, recordId.value],
  () => {
    void loadForm()
  },
)

watch(
  pageTitle,
  (title) => {
    syncPageChromeTitle(title)
  },
  { immediate: true },
)

function syncPageChromeTitle(title = pageTitle.value) {
  tagViewStore.updateTagViewTitle(route.fullPath, title)
  breadcrumbsStore.setBreadcrumbItems(buildFormBreadcrumbs(title))
}

function buildFormBreadcrumbs(title: string): RouteData[] {
  const formCrumb: RouteData = {
    title,
    fullPath: route.fullPath,
    name: route.name,
    icon: 'edit_note',
    keepAlive: false,
  }
  const menuTrail = findMenuTrailById(userStore.menus, currentMenu.value?.id || 0)
  const menuCrumbs = menuTrail.map<RouteData>(({ menu, fullPath }) => {
    const crumb: RouteData = {
      title: menu.title || menu.name || fullPath,
      fullPath,
      name: menu.name || fullPath,
    }
    if (menu.icon) {
      crumb.icon = menu.icon
    }
    return crumb
  })
  if (menuCrumbs.length) return [...menuCrumbs, formCrumb]
  return [
    {
      title: table.value?.table_name || tableCode.value || t('ui.record'),
      fullPath: sourceListPath.value,
      name: currentMenu.value?.name || sourceListPath.value,
      icon: currentMenu.value?.icon || 'dynamic_form',
    },
    formCrumb,
  ]
}

let formRequest = 0
let revision = ''
async function loadForm() {
  generalizationApi.resetAttempt()
  const request = ++formRequest
  initialized.value = false
  if (!tableCode.value) {
    loadError.value = t('ui.couldNotOpenFormWithoutTableEncoding')
    return
  }

  loadError.value = ''
  originalHeader = {}
  editData.value = null
  formVisible.value = true

  try {
    const tableRes = await tableApi.queryRuntimeTableByCode(tableCode.value)
    if (!tableRes.success || !tableRes.data) {
      throw new Error(tableRes.message || t('ui.tableMetadataDoesNotExist'))
    }
    if (request !== formRequest) return
    table.value = tableRes.data
    tableFields.value = tableRes.data.table_fields || []
    syncPageChromeTitle()

    if (mode.value === 'edit' || mode.value === 'copy') {
      if (!recordId.value) {
        throw new Error(t('ui.missingLogIdUnableToLoadFormData'))
      }
      const res = await loadRecord(recordId.value)
      if (request !== formRequest) return
      revision = res.revision
      const row = res.data
      if (mode.value === 'edit' && actionBlocked(table.value, row, 'update')) {
        loadError.value = t('flow.protectedEdit')
        return
      }
      originalHeader = mode.value === 'edit' ? cloneDeep(row) : {}
      editData.value = mode.value === 'copy' ? stripRecordIdentity(row) : row
    }
    initialized.value = true
  } catch (error) {
    if (request !== formRequest) return
    const message = error instanceof Error ? error.message : t('ui.formLoadingFailed')
    loadError.value = message
  }
}

async function loadRecord(id: number) {
  const res = await generalizationApi.getGeneralizationDetailByCode(
    tableCode.value,
    id,
    resolvedMenuId.value,
  )
  if (!res.success || !res.data) {
    throw new Error(res.message || t('ui.recordDoesNotExist'))
  }
  return res
}

function stripRecordIdentity(row: Record<string, any>) {
  const copied = cloneDeep(row)
  ;[
    'id',
    'gmt_create',
    'gmt_modify',
    'gmt_delete',
    'create_user',
    'modify_user',
    'delete_user',
    'createUser',
    'modifyUser',
    'deleteUser',
    'createName',
    'modifyName',
    'deleteName',
  ].forEach((key) => delete copied[key])
  return copied
}

async function handleSubmit(formPayload: {
  data: Record<string, any>
  isEdit: boolean
  id?: number
}) {
  if (!tableCode.value || !initialized.value || loadError.value || saving.value) return
  const editingPath = route.fullPath
  saving.value = true
  try {
    if (hasDetails.value && !detailEditor.value) throw new Error(t('document.notReady'))
    const changes = hasDetails.value ? detailEditor.value!.changes() : undefined
    const warnings = detailEditor.value?.warnings?.() ?? []
    if (warnings.length) {
      const confirmed = await new Promise<boolean>(resolve => {
        $q.dialog({ title: t('rules.confirm'), message: warnings.join('；'), cancel: true })
          .onOk(() => resolve(true)).onDismiss(() => resolve(false))
      })
      if (!confirmed || route.fullPath !== editingPath) return
    }
    const details = changes ? { details: changes, ...(warnings.length && { confirm_warnings: true }) } : {}
    const result =
      mode.value === 'edit' && recordId.value
        ? await generalizationApi.updateGeneralization({
            revision,
            ...details,
            id: recordId.value,
            table_code: tableCode.value,
            data: hasDetails.value
              ? Object.fromEntries(
                  tableFields.value
                    .filter(
                      (f) =>
                        fieldAccess(f, 'update') === 'editable' &&
                        Object.hasOwn(formPayload.data, f.field_code) &&
                        !f.system_managed &&
                        !isEqual(formPayload.data[f.field_code], originalHeader[f.field_code]),
                    )
                    .map((f) => [f.field_code, formPayload.data[f.field_code]]),
                )
              : formPayload.data,
            menu_id: resolvedMenuId.value,
          })
        : await generalizationApi.createGeneralization({
            ...details,
            table_code: tableCode.value,
            data: formPayload.data,
            menu_id: resolvedMenuId.value,
          })

    if (result.success && route.fullPath === editingPath) goBackToList()
  } catch (error) {
    if (isRevisionConflict(error) && recordId.value) {
      const request = formRequest
      const rows = []
      try {
        const latest = await loadRecord(recordId.value)
        rows.push(...compareRevision(tableFields.value, originalHeader, formPayload.data, latest.data))
        if (detailEditor.value) rows.push(...await detailEditor.value.compareLatest())
      } catch { /* The record or its permissions may have changed again. */ }
      if (request === formRequest) {
        $q.dialog({ component: RevisionConflict, componentProps: {rows} }).onOk(() => void loadForm())
      }
      return
    }
    $q.notify({
      type: 'negative',
      message: error instanceof Error ? error.message : t('ui.formLoadingFailed'),
    })
  } finally {
    saving.value = false
  }
}

function goBackToList() {
  const visit = lineEdit?.value
  if (visit && visit.form === route.fullPath) {
    void router.replace(visit.detail).then((failure) => {
      if (!failure) tagViewStore.forgetTagView(visit.form)
    })
    return
  }
  const from =
    typeof window !== 'undefined' && typeof window.history.state?.recordFormFrom === 'string'
      ? window.history.state.recordFormFrom
      : ''
  if (from) {
    void router.push(String(from))
    return
  }
  void router.push(sourceListPath.value)
}
</script>

<style scoped lang="scss">
.record-form-page {
  display: flex;
  flex-direction: column;
  min-height: 0 !important;
  overflow: hidden;
  background: #f6f7fb;
}

.record-form-page :deep(.form-dialog-shell--embedded) {
  flex: 1 1 auto;
  width: 100%;
  min-height: 0;
  max-height: none;
}

.record-form-error {
  margin-top: 10px;
  color: $negative;
  background: rgba($negative, 0.08);
}
.record-form-page.is-document {
  --document-gutter: 20px;
  background: var(--app-surface-muted);
  :deep(.form-dialog-shell--embedded) { border: 1px solid var(--app-border); border-radius: 6px; }
  :deep(.form-dialog-shell__body) { background: var(--app-surface); }
  :deep(.form-dialog-shell__main) { padding: 0; }
  :deep(.form-dialog-shell__mark) { background: var(--q-primary); box-shadow: none; }
  :deep(.form-dialog-shell__submit) { border-radius: 4px; box-shadow: none; }
}
@media (max-width: 600px) {
  .record-form-page.is-document { --document-gutter: 12px; }
}
@media (pointer: coarse) {
  .record-form-page.is-document :deep(.form-dialog-shell__footer .q-btn) { min-height: 44px; }
}
</style>

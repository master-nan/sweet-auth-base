import { instance } from '@/boot/axios'
import { localLoadingRequestConfig } from '@/api/request-config'
import type { Basic, Query, ResponseData } from '@/types/global'
import type {
  ExpressionType,
  SysTableFieldType,
  SysTableType,
  SysTableFieldInputType,
  SysTableRelationType,
  SysMasterDetailMode,
  SysFormOpenMode,
  SysDetailOpenMode,
} from '@/types/enum'

export type TableFieldLogicalType =
  | 'plain'
  | 'integer'
  | 'decimal'
  | 'money'
  | 'percent'
  | 'boolean'
  | 'enum'
  | 'date'
  | 'datetime'
  | 'relation'

export type TableFieldDisplayFormat =
  | 'plain'
  | 'integer'
  | 'decimal'
  | 'money'
  | 'percent'
  | 'date'
  | 'datetime'
  | 'dictionary'
  | 'relation'

export interface RuntimeRelationDisplay {
  target_table_code: string
  value_field: string
  display_field: string
  parent_field?: string
}

export interface TableField extends Basic {
  table_id: number
  field_name: string
  field_code: string
  field_type: SysTableFieldType
  field_length: number
  field_decimal_length: number
  numeric_precision?: number
  numeric_scale?: number
  logical_type?: TableFieldLogicalType
  display_format?: TableFieldDisplayFormat
  list_width?: number | null
  allowed_operators?: ExpressionType[]
  relation?: RuntimeRelationDisplay
  input_type: SysTableFieldInputType
  form_span?: number
  detail_span?: number
  default_value: string
  dict_code: string
  is_primary_key: boolean
  is_index: boolean
  is_quick_search: boolean
  is_advanced_search: boolean
  is_sort: boolean
  is_null: boolean
  is_list_show: boolean
  detail_visible?: boolean | null
  is_insert_show: boolean
  is_update_show: boolean
  is_insert_readonly?: boolean
  is_update_readonly?: boolean
  sequence: number
  original_field_id: number
  binding: string
  field_category?: string
  expression?: string
  tag?: string
  linkage_config?: string
  system_managed?: boolean
}

export interface TableIndex extends Basic {
  table_id: number
  index_name: string
  is_unique: boolean
  index_fields: Array<TableField>
}

export interface TableIndexFieldReq {
  table_id: number
  field_id: number
  field_code: string
}

export interface TableIndexCreateReq {
  table_id: number
  index_name: string
  is_unique: boolean
  index_fields: Array<TableIndexFieldReq>
}

export interface TableIndexUpdateReq extends TableIndexCreateReq {
  id: number
}

export interface DocumentTabSettings {
  document_tab?: string
  quantity_field?: string
  price_field?: string
  amount_field?: string
}

export interface TableRelation extends Basic, DocumentTabSettings {
  related_table_code?: string
  table_id: number
  related_table_id: number
  reference_key: string
  foreign_key: string
  relation_type: SysTableRelationType
  many_table_code: string
}

export interface TableRelationCreateReq extends DocumentTabSettings {
  table_id: number
  related_table_id: number
  reference_key: string
  foreign_key: string
  relation_type: SysTableRelationType
  manyTableCode?: string
}

export interface TableRelationUpdateReq extends TableRelationCreateReq {
  id: number
}

export type DocumentRuleKind = 'calculate' | 'fill' | 'lock' | 'validate'
export interface DocumentRule {
  kind: DocumentRuleKind
  name: string
  enabled: boolean
  source_id?: number
  relation_id?: number
  field_id?: number
  match?: string
  left_id?: number
  right_id?: number
  metric?: 'amount' | 'quantity'
  operation?: 'add' | 'subtract' | 'warn' | 'block'
  precision?: number
  position?: 'header' | 'footer'
  scenes?: ('insert' | 'update' | 'detail')[]
  message?: string
}

export interface ListColumn {
  code: string
  width: number
  label: string
  align: '' | 'left' | 'center' | 'right'
  hidden: boolean
  bold: boolean
  summary: '' | 'count' | 'sum'
}

export interface ListView {
  columns: ListColumn[]
  pin_first: boolean
  dense: boolean
}

export type HandlerKind = 'user' | 'role' | 'department'
export interface DocumentHandler {
  kind: HandlerKind
  id: number
  label: string
}

export interface DocumentReminder {
  deadline: boolean
  field_id: number
  days: number
  advance: number
  missing: boolean
}

export interface DocumentAction {
  reminder?: DocumentReminder | undefined
  handlers?: DocumentHandler[]
  name: string
  from: string
  to: string
  require_id?: number
  button_code?: string
}

export interface DocumentProtection {
  state: string
  deny_edit: boolean
  deny_delete: boolean
}

export interface DocumentFlow {
  enabled: boolean
  field_id: number
  initial: string
  actions: DocumentAction[]
  protections?: DocumentProtection[]
}

export type NumberPeriod = 'none' | 'year' | 'month' | 'day'
export interface DocumentNumbering {
  enabled: boolean
  field_id: number
  prefix: string
  date_format: NumberPeriod
  reset: NumberPeriod
  digits: number
  allow_manual: boolean
}

export interface FormLayout {
  numbering?: DocumentNumbering
  flow?: DocumentFlow
  list_view?: ListView
  rules?: DocumentRule[]
  columns: 1 | 2 | 3
  sections: { title: string; field_ids: number[] }[]
  tabs: { relation_id: number; field_ids: number[] }[]
}

export interface FormWidthChange {
  field_id: number
  form_span?: number
  detail_span?: number
}

interface DesignField {
  code: string
  list: boolean
  insert: 'hidden' | 'readonly' | 'edit'
  update: 'hidden' | 'readonly' | 'edit'
  detail: boolean
  display?: { name: string; sequence: number; inherit_detail: boolean }
}

interface DesignMenu {
  name: string
  title: string
  icon: string | null
  sequence: number
  buttons: {
    code: string
    name: string
    icon: string
    color: string
    sequence: number
    display_mode: 'auto' | 'icon' | 'text' | 'icon_text'
  }[]
}

export interface DesignPackage {
  format: 'sweet.design/1' | 'sweet.design/2'
  table_code: string
  fields: DesignField[] | null
  relations: {
    table_code: string
    document_tab: string
    foreign_key: string
    quantity_field: string
    price_field: string
    amount_field: string
    fields: DesignField[] | null
  }[] | null
  menus?: DesignMenu[]
  widths: Record<string, { form_span: number; detail_span: number }>
  layout: FormLayout | null
}

export type DesignArea = 'list' | 'form' | 'tabs' | 'widths' | 'rules' | 'flow' | 'numbering' | 'fields' | 'relations' | 'menus' | 'buttons'

export interface DesignReview {
  labels: Record<string, string>
  backup: DesignPackage
  revision: string
  changes: DesignArea[]
  applied: boolean
}

export interface ModuleManifest {
  format: 'sweet.install/1'
  design: DesignPackage
  tables: { table_name: string; table_code: string }[]
}

export type ModuleAccessStatus = 'ok' | 'denied' | 'disabled' | 'missing' | 'unconfigured' | 'unavailable' | 'viaUpdate'
export type ModuleAction = 'query' | 'detail' | 'create' | 'update' | 'delete'
export interface ModuleReadinessQuery {
  role_id?: number
  scene?: Exclude<ModuleAction, 'query'>
  add_lines?: boolean
  remove_lines?: boolean
}
export interface DesignVersion {
  number: number
  reason: string
  note: string
  source: number
  createName?: string | null
  gmt_create: string
}
export interface DesignVersionPage {
  versions: DesignVersion[]
  active: number
  more: boolean
}
export interface VersionComparison {
  compatible: boolean
  revision: string
  changes: { area: string; object: string; key: string; before: string; after: string }[]
}

export interface ModuleAccess {
  table_code: string
  table_name: string
  kind: 'master' | 'detail' | 'lookup'
  menu: string
  menu_code: string
  required: ModuleAction[]
  status: ModuleAccessStatus
  actions: Partial<Record<ModuleAction, ModuleAccessStatus>> | null
}

export interface InstallReview {
  detail_menus: string[] | null
  lookup_menus: string[] | null
  detail_folder: string
  table_code: string
  tables: string[] | null
  fields: string[] | null
  relations: string[] | null
  menu: string
  buttons: number
  design: boolean
  repair: boolean
  applied: boolean
  revision: string
}

export interface Table extends Basic {
  form_layout?: FormLayout
  table_name: string
  table_code: string
  table_type: SysTableType
  master_detail_mode: SysMasterDetailMode
  form_open_mode: SysFormOpenMode
  detail_open_mode: SysDetailOpenMode
  parent_id: number
  table_fields: Array<TableField>
  sql: string
  table_indexes: Array<TableIndex>
  table_relations: Array<TableRelation>
}

export interface RuntimeTableMetadata extends Basic {
  form_layout?: FormLayout
  table_name: string
  table_code: string
  table_type: SysTableType
  master_detail_mode: SysMasterDetailMode
  form_open_mode: SysFormOpenMode
  detail_open_mode: SysDetailOpenMode
  table_fields: Array<TableField>
  table_relations: Array<TableRelation>
}

export interface TablePublishReq {
  parent_id?: number
}

export interface TableCreateReq {
  table_name: string
  table_code: string
  table_type: SysTableType
  master_detail_mode?: SysMasterDetailMode
  form_open_mode?: SysFormOpenMode
  detail_open_mode?: SysDetailOpenMode
  parent_id: number
  sql?: string
}

export interface TableUpdateReq {
  table_name: string
  table_code: string
  table_type: SysTableType
  master_detail_mode?: SysMasterDetailMode
  form_open_mode?: SysFormOpenMode
  detail_open_mode?: SysDetailOpenMode
  parent_id: number
  sql?: string
  id: number
}

export interface TableFieldCreateReq {
  table_id: number
  field_name: string
  field_code: string
  type: SysTableFieldType
  field_length: number
  field_decimal_length: number
  numeric_precision: number
  numeric_scale: number
  logical_type: TableFieldLogicalType | ''
  display_format: TableFieldDisplayFormat | ''
  list_width?: number | null
  input_type: SysTableFieldInputType
  form_span?: number
  detail_span?: number
  default_value: string
  dict_code: string
  is_primary_key: boolean
  is_index: boolean
  is_quick_search: boolean
  is_advanced_search: boolean
  is_sort: boolean
  is_null: boolean
  is_list_show: boolean
  is_insert_show: boolean
  is_update_show: boolean
  detail_visible?: boolean | null
  is_insert_readonly?: boolean
  is_update_readonly?: boolean
  sequence: number
  original_field_id: number
  binding: string
  field_category?: string
  expression?: string
  linkage_config?: string
}

export interface TableFieldUpdateReq {
  table_id: number
  field_name: string
  field_code: string
  type: SysTableFieldType
  field_length: number
  field_decimal_length: number
  numeric_precision: number
  numeric_scale: number
  logical_type: TableFieldLogicalType | ''
  display_format: TableFieldDisplayFormat | ''
  list_width?: number | null
  input_type: SysTableFieldInputType
  form_span?: number
  detail_span?: number
  default_value: string
  dict_code: string
  is_primary_key: boolean
  is_index: boolean
  is_quick_search: boolean
  is_advanced_search: boolean
  is_sort: boolean
  is_null: boolean
  is_list_show: boolean
  is_insert_show: boolean
  is_update_show: boolean
  detail_visible?: boolean | null
  is_insert_readonly?: boolean
  is_update_readonly?: boolean
  sequence: number
  original_field_id: number
  binding: string
  field_category?: string
  expression?: string
  linkage_config?: string
  id: number
}

export const useTableApi = () => {
  const queryTable = async (params: Query) => {
    return instance.post<ResponseData<Array<Table>>>('/admin/table/query', params).then((res) => {
      return res.data
    })
  }

  const queryTableById = async (id: number) => {
    return instance.get<ResponseData<Table>>(`/admin/table/id/${id}`).then((res) => {
      return res.data
    })
  }

  const queryTableByCode = async (code: string) => {
    return instance
      .get<ResponseData<RuntimeTableMetadata>>(
        `/admin/table/code/${code}`,
        localLoadingRequestConfig,
      )
      .then((res) => res.data)
  }

  const queryRuntimeTableByCode = async (code: string) => {
    return instance
      .get<ResponseData<RuntimeTableMetadata>>(
        `/admin/runtime/table/${code}`,
        localLoadingRequestConfig,
      )
      .then((res) => res.data)
  }

  const createTable = async (req: TableCreateReq) => {
    return instance.post<ResponseData<BigInteger>>('/admin/table', req).then((res) => {
      return res.data
    })
  }

  const updateTable = async (req: TableUpdateReq) => {
    return instance.put<ResponseData<BigInteger>>(`/admin/table/${req.id}`, req).then((res) => {
      return res.data
    })
  }

  const saveFormLayout = async (table: Pick<Table, 'id' | 'table_name'>, layout: FormLayout, widths: FormWidthChange[]) =>
    (await instance.put<ResponseData<BigInteger>>(`/admin/table/${table.id}`, {
      id: table.id,
      table_name: table.table_name,
      layout_edit: { layout, widths },
    })).data

  const exportInstallation = async (id: number) =>
    (await instance.get<ResponseData<ModuleManifest>>(
      `/admin/table/id/${id}?view=design-package&scope=install`, localLoadingRequestConfig,
    )).data.data

  const designVersions = async (id: number, before = 0) =>
    (await instance.get<ResponseData<DesignVersionPage>>(
      `/admin/table/id/${id}?view=design-versions&before=${before}`, localLoadingRequestConfig,
    )).data.data

  const compareDesignVersions = async (id: number, from: number, to: number) =>
    (await instance.get<ResponseData<VersionComparison>>(
      `/admin/table/id/${id}?view=design-versions&from=${from}&to=${to}`, localLoadingRequestConfig,
    )).data.data

  const saveDesignVersion = async (
    table: Pick<Table, 'id' | 'table_name'>,
    version: { mode: 'manual'; note: string } | { mode: 'restore'; number: number; revision: string },
  ) => (await instance.put<ResponseData<boolean>>(`/admin/table/${table.id}`, {
    id: table.id, table_name: table.table_name, layout_edit: { version },
  }, localLoadingRequestConfig)).data.data

  const moduleReadiness = async (id: number, params: ModuleReadinessQuery) =>
    (await instance.get<ResponseData<ModuleAccess[]>>(
      `/admin/table/id/${id}?view=module-readiness`, { ...localLoadingRequestConfig, params },
    )).data.data

  const installModule = async (data: ModuleManifest, parent: string, dependencies: boolean, revision?: string) =>
    (await instance.post<ResponseData<InstallReview>>('/admin/table?view=module-install', {
      mode: revision ? 'apply' : 'check', package: data, parent_id: Number(parent), dependencies, revision,
    }, localLoadingRequestConfig)).data.data

  const exportDesign = async (id: number, module = false) =>
    (await instance.get<ResponseData<DesignPackage>>(
      `/admin/table/id/${id}?view=design-package${module ? '&scope=module' : ''}`, localLoadingRequestConfig,
    )).data.data

  const importDesign = async (
    table: Pick<Table, 'id' | 'table_name'>,
    data: DesignPackage,
    revision?: string,
  ) => (await instance.put<ResponseData<DesignReview>>(`/admin/table/${table.id}`, {
    id: table.id,
    table_name: table.table_name,
    layout_edit: { transfer: {
      mode: revision ? 'apply' : 'check', package: data, revision,
      scope: data.format === 'sweet.design/2' ? 'module' : undefined,
    } },
  }, localLoadingRequestConfig)).data.data

  const deleteTable = async (id: number) => {
    return instance.delete<ResponseData<BigInteger>>(`/admin/table/${id}`).then((res) => {
      return res.data
    })
  }

  const initTable = async (code: string) => {
    return instance.get<ResponseData<BigInteger>>(`/admin/table/init/${code}`).then((res) => {
      return res.data
    })
  }

  const syncTable = async (code: string) => {
    return instance.post<ResponseData<boolean>>(`/admin/table/sync/${code}`).then((res) => {
      return res.data
    })
  }

  const syncTableIndexes = async (code: string) => {
    return instance.post<ResponseData<boolean>>(`/admin/table/sync/index/${code}`).then((res) => {
      return res.data
    })
  }

  const publishTable = async (code: string, req: TablePublishReq = {}) => {
    return instance.post<ResponseData<boolean>>(`/admin/table/publish/${code}`, req).then((res) => {
      return res.data
    })
  }

  const unpublishTable = async (code: string) => {
    return instance.post<ResponseData<boolean>>(`/admin/table/unpublish/${code}`).then((res) => {
      return res.data
    })
  }

  const queryTableFieldsByTableId = async (id: number) => {
    return instance
      .get<ResponseData<Array<TableField>>>(`/admin/table/fields/${id}`)
      .then((res) => {
        return res.data
      })
  }

  const queryTableFieldById = async (id: number) => {
    return instance.get<ResponseData<TableField>>(`/admin/table/field/${id}`).then((res) => {
      return res.data
    })
  }

  const createTableField = async (req: TableFieldCreateReq) => {
    return instance.post<ResponseData<BigInteger>>('/admin/table/field', req).then((res) => {
      return res.data
    })
  }

  const updateTableField = async (req: TableFieldUpdateReq) => {
    return instance
      .put<ResponseData<BigInteger>>(`/admin/table/field/${req.id}`, req)
      .then((res) => {
        return res.data
      })
  }

  const deleteTableField = async (id: number) => {
    return await instance
      .delete<ResponseData<BigInteger>>(`/admin/table/field/${id}`)
      .then((res) => {
        return res.data
      })
  }

  const queryTableIndexByTableId = async (id: number) => {
    return instance
      .get<ResponseData<Array<TableIndex>>>(`/admin/table/indexes/${id}`)
      .then((res) => {
        return res.data
      })
  }

  const createTableIndex = async (req: TableIndexCreateReq) => {
    return instance.post<ResponseData<BigInteger>>('/admin/table/index', req).then((res) => {
      return res.data
    })
  }

  const updateTableIndex = async (req: TableIndexUpdateReq) => {
    return instance
      .put<ResponseData<BigInteger>>(`/admin/table/index/${req.id}`, req)
      .then((res) => {
        return res.data
      })
  }

  const deleteTableIndex = async (id: number) => {
    return instance.delete<ResponseData<BigInteger>>(`/admin/table/index/${id}`).then((res) => {
      return res.data
    })
  }

  const queryTableRelationsByTableId = async (id: number) => {
    return instance
      .get<ResponseData<Array<TableRelation>>>(`/admin/table/relations/${id}`)
      .then((res) => {
        return res.data
      })
  }

  const createTableRelation = async (req: TableRelationCreateReq) => {
    return instance.post<ResponseData<BigInteger>>('/admin/table/relation', req).then((res) => {
      return res.data
    })
  }

  const updateTableRelation = async (req: TableRelationUpdateReq) => {
    return instance
      .put<ResponseData<BigInteger>>(`/admin/table/relation/${req.id}`, req)
      .then((res) => {
        return res.data
      })
  }

  const deleteTableRelation = async (id: number) => {
    return instance.delete<ResponseData<BigInteger>>(`/admin/table/relation/${id}`).then((res) => {
      return res.data
    })
  }

  return {
    queryTable,
    queryTableById,
    queryTableByCode,
    queryRuntimeTableByCode,
    createTable,
    updateTable,
    saveFormLayout,
    exportDesign,
    exportInstallation,
    installModule,
    moduleReadiness,
    designVersions,
    compareDesignVersions,
    saveDesignVersion,
    importDesign,
    deleteTable,
    initTable,
    syncTable,
    syncTableIndexes,
    publishTable,
    unpublishTable,
    queryTableFieldsByTableId,
    queryTableFieldById,
    createTableField,
    updateTableField,
    deleteTableField,
    queryTableIndexByTableId,
    createTableIndex,
    updateTableIndex,
    deleteTableIndex,
    queryTableRelationsByTableId,
    createTableRelation,
    updateTableRelation,
    deleteTableRelation,
  }
}

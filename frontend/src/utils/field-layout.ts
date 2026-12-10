import type { TableField } from '@/api/services/sys-table'
import { SysTableFieldInputType, SysTableFieldType } from '@/types/enum'

const normalizeSpan = (value: unknown, max: number) => {
  const num = Number(value)
  if (!Number.isFinite(num) || num <= 0) return 0
  return Math.min(Math.max(Math.trunc(num), 1), max)
}

export const normalizeFieldLabel = (value: unknown) => {
  let text = ''
  if (typeof value === 'string') {
    text = value.trim()
  } else if (typeof value === 'number' || typeof value === 'boolean') {
    text = String(value).trim()
  }
  if (text.length < 2) return text
  const first = text[0]
  const last = text[text.length - 1]
  if ((first === "'" || first === '"' || first === '`') && first === last) {
    const inner = text.slice(1, -1).trim()
    return inner || text
  }
  return text
}

export const getFieldFormSpan = (field: TableField) => {
  const configured = normalizeSpan(field.form_span, 2)
  if (configured > 0) return configured

  switch (field.input_type) {
    case SysTableFieldInputType.TEXTAREA:
    case SysTableFieldInputType.FILE_PICKER:
    case SysTableFieldInputType.JSON_EDITOR:
    case SysTableFieldInputType.ARRAY_INPUT:
    case SysTableFieldInputType.KEY_VALUE_EDITOR:
    case SysTableFieldInputType.CASCADER:
    case SysTableFieldInputType.RICH_TEXT:
      return 2
    default:
      return 1
  }
}

export const getFieldDetailSpan = (field: TableField) => {
  const configured = normalizeSpan(field.detail_span, 4)
  if (configured > 0) return configured

  switch (field.input_type) {
    case SysTableFieldInputType.RICH_TEXT:
    case SysTableFieldInputType.JSON_EDITOR:
    case SysTableFieldInputType.ARRAY_INPUT:
    case SysTableFieldInputType.KEY_VALUE_EDITOR:
    case SysTableFieldInputType.TEXTAREA:
      return 4
    case SysTableFieldInputType.FILE_PICKER:
      return 2
    default:
      if (field.field_type === SysTableFieldType.TEXT || field.field_type === SysTableFieldType.JSON) {
        return 4
      }
      return 1
  }
}

type SceneFlags = Pick<TableField, 'detail_visible' | 'is_insert_show' | 'is_update_show' | 'is_insert_readonly' | 'is_update_readonly'>

export const isDetailFieldVisible = (field: SceneFlags) =>
  field.detail_visible ?? (field.is_insert_show || field.is_update_show)

export type FieldScene = 'insert' | 'update' | 'detail'

export function fieldAccess(field: SceneFlags, scene: FieldScene, readonly = false) {
  if (scene === 'detail') return isDetailFieldVisible(field) ? 'readonly' : 'hidden'
  const insert = scene === 'insert'
  if (!(insert ? field.is_insert_show : field.is_update_show)) return 'hidden'
  return readonly || (insert ? field.is_insert_readonly : field.is_update_readonly)
    ? 'readonly' : 'editable'
}

export type FormColumnCount = 1 | 2 | 3

export const getFieldFormGridClass = (field: TableField, columns: FormColumnCount = 2) => {
  if (columns === 1 || getFieldFormSpan(field) === 2) return 'col-12'
  return columns === 3 ? 'col-12 col-sm-4' : 'col-12 col-sm-6'
}

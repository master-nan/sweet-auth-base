import { instance } from '@/boot/axios'
import { localLoadingRequestConfig } from '@/api/request-config'
import { translate as t } from '@/boot/i18n'
import type { ResponseData, Query } from '@/types/global'
import { invalidateQueue } from './queue-refresh'

export interface ExcelSource {
  name: string
  headers: string[]
  sample: string[]
  count: number
}
export interface ExcelTarget {
  name: string
  relation_id: number
  fields: { code: string; label: string; required: boolean; relation?: boolean }[]
}
export interface ExcelInspection {
  sources: ExcelSource[]
  targets: ExcelTarget[]
}
export interface SheetMapping {
  sheet: string
  relation_id: number
  columns: Record<string, number>
}
export interface ExcelResult {
  count: number
  details: number
  errors: number
  issues: { sheet: string; row: number; field: string; message: string }[]
  imported: boolean
}

interface Scope {
  table_code: string
  menu_id: number
}

const endpoint = '/admin/generalization/import'

async function upload<T>(
  scope: Scope,
  file: File,
  mode: 'inspect' | 'check' | 'commit',
  mapping?: { sheets: SheetMapping[]; ignored: string[] },
) {
  const body = new FormData()
  body.append('file', file)
  if (mapping) body.append('mapping', JSON.stringify(mapping))
  const { data } = await instance.post<ResponseData<T>>(endpoint, body, {
    params: { ...scope, mode },
    headers: { ...localLoadingRequestConfig.headers, 'Content-Type': 'multipart/form-data' },
  })
  return data.data
}
export const inspectExcel = (scope: Scope, file: File) =>
  upload<ExcelInspection>(scope, file, 'inspect')

export async function submitExcel(
  scope: Scope,
  file: File,
  sheets: SheetMapping[],
  ignored: string[],
  commit: boolean,
) {
  const result = await upload<ExcelResult>(scope, file, commit ? 'commit' : 'check', {
    sheets: sheets.filter((m) => m.sheet),
    ignored,
  })
  if (result.imported) invalidateQueue('document')
  return result
}

export async function downloadExcel(scope: Scope, query?: Query) {
  let blob: Blob
  try {
    const res = await instance.post<Blob>(
      query ? '/admin/generalization/export' : endpoint,
      query ? { ...query, ...scope } : null,
      {
        ...localLoadingRequestConfig,
        params: query ? { format: 'xlsx' } : { ...scope, mode: 'template' },
        responseType: 'blob',
      },
    )
    blob = res.data
  } catch (error) {
    const response = (error as { response?: { data?: unknown } }).response
    if (!(response?.data instanceof Blob)) throw error
    blob = response.data
  }
  if (blob.type.includes('json')) {
    const data = JSON.parse(await blob.text()) as ResponseData<unknown>
    throw new Error(data.error_message || t('ui.exportFailed'))
  }
  if (!blob.type.includes('spreadsheetml')) throw new Error(t('ui.exportFailed'))
  return blob
}

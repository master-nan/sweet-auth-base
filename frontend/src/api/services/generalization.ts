import { translate as t } from '@/boot/i18n'
import type { Query, ResponseData } from '@/types/global'
import { instance } from '@/boot/axios'
import { localLoadingRequestConfig } from '@/api/request-config'
import type { AxiosRequestConfig, AxiosResponse, Method } from 'axios'
import type { HandlerKind } from './sys-table'
import { invalidateQueue } from './queue-refresh'
import { uid } from 'quasar'
import { isAxiosError } from 'axios'

export function isRevisionConflict(error: unknown) {
  return isAxiosError(error) && error.response?.data?.error_code === 170101
}

export type ReminderFilter = 'all' | 'upcoming' | 'today' | 'overdue' | 'missing'
export type ReminderState = 'active' | 'confirmed' | 'later'
export interface ReminderEvent {
  decision: ReminderState
  handled_at: number
  until_time?: number
}

export interface DocumentTask {
  number?: string
  reminder?: {
    kind: 'upcoming' | 'today' | 'overdue' | ''
    due_on: string
    missing: string
    follow: ReminderState
    stamp: string
    until_time?: number
    history?: ReminderEvent[]
  }
  id: number
  table_code: string
  table_name: string
  title: string
  status: string
  actions: { name: string; to: string; via: HandlerKind }[]
}

export interface TaskPage {
  total: number
  page_size: number
  tables: Record<string, string>
  items: DocumentTask[]
}

export async function getDocumentTasks(params: {
  search?: string
  missing_first?: boolean
  reminder?: ReminderFilter
  follow?: ReminderState | 'all'
  action?: string
  history?: boolean
  page?: number
  table_code?: string
  record_id?: number
  via?: HandlerKind
  count_only?: boolean
}) {
  const { data } = await instance.get<ResponseData<TaskPage>>('/admin/runtime/document-tasks', {
    ...localLoadingRequestConfig, params,
  })
  if (!data.success) throw new Error(data.message || t('tasks.failed'))
  return data.data
}

export async function followReminder(task: DocumentTask, decision: ReminderState) {
  if (!task.reminder || !task.actions[0]) throw new Error(t('tasks.failed'))
  const { data } = await instance.post<ResponseData<boolean>>('/admin/runtime/document-tasks', {
    table_code: task.table_code,
    record_id: task.id,
    action: task.actions[0].name,
    stamp: task.reminder.stamp,
    decision,
  }, localLoadingRequestConfig)
  if (!data.success) throw new Error(data.message || t('tasks.failed'))
  invalidateQueue('receipt')
}

export interface GeneralizationListResult {
  data: Array<Record<string, any>>
  total: number
}

export interface DocumentSummary {
  count: number
  quantity?: string
  amount?: string
}

export interface DocumentHistoryEvent {
  id: string
  actor: string
  time: string
  created: boolean
  changes: {
    relation_id?: number
    tab: string
    label?: string
    transition?: string
    row_id: string
    position?: number
    action: 'create' | 'update' | 'delete'
    fields: { name: string; before: string | null; after: string | null }[]
  }[]
}

export interface DocumentHistoryPage {
  items: DocumentHistoryEvent[]
  next?: string
}

export interface DocumentChanges {
  relation_id: number
  added: Record<string, any>[]
  updated: { id: number; data: Record<string, any> }[]
  deleted: number[]
}

export interface GeneralizationCreateReq {
  confirm_warnings?: boolean
  details?: DocumentChanges[]
  table_code: string
  data: Record<string, any>
  menu_id?: number
}

export interface GeneralizationUpdateReq {
  revision: string
  transition?: { field_id: number; name: string; from: string; to: string }
  confirm_warnings?: boolean
  details?: DocumentChanges[]
  id: number
  table_code: string
  data: Record<string, any>
  menu_id?: number
}

export interface GeneralizationDeleteReq {
  id: number
  table_code: string
  menu_id?: number
}

export type RuntimeActionMethod = 'GET' | 'POST' | 'PUT' | 'PATCH' | 'DELETE'

export interface RuntimeActionRequest<TPayload = Record<string, unknown>> {
  path: string
  method?: string
  payload?: TPayload
  responseType?: AxiosRequestConfig['responseType']
}

const allowedRuntimeActionMethods = new Set<RuntimeActionMethod>([
  'GET',
  'POST',
  'PUT',
  'PATCH',
  'DELETE',
])

export const assertControlledRuntimePath = (path: string): string => {
  const value = path.trim()
  if (!value.startsWith('/admin/') || value.startsWith('//') || value.includes('\\')) {
    throw new Error(t('ui.invalidActionPathWhenRunning'))
  }
  const parsed = new URL(value, 'https://runtime.invalid')
  if (
    parsed.origin !== 'https://runtime.invalid' ||
    !parsed.pathname.startsWith('/admin/') ||
    parsed.pathname.includes('..')
  ) {
    throw new Error(t('ui.invalidActionPathWhenRunning'))
  }
  return `${parsed.pathname}${parsed.search}`
}

export const executeControlledRuntimeAction = async <
  TResponse = unknown,
  TPayload = Record<string, unknown>,
>(
  request: RuntimeActionRequest<TPayload>,
): Promise<AxiosResponse<TResponse>> => {
  const method = String(request.method || 'POST').toUpperCase() as RuntimeActionMethod
  if (!allowedRuntimeActionMethods.has(method)) {
    throw new Error(t('ui.runtimeActionMethodNotSupported'))
  }
  const path = assertControlledRuntimePath(request.path)
  const config: AxiosRequestConfig = {
    url: path,
    method: method as Method,
    ...(method === 'GET' ? { params: request.payload } : { data: request.payload }),
  }
  if (request.responseType) config.responseType = request.responseType
  const response = await instance.request(config)
  return response as AxiosResponse<TResponse>
}

export const useGeneralizationApi = () => {
  const queryGeneralizationByCode = async (tableCode: string, params: Query) => {
    const data: Query = {
      table_code: tableCode,
      ...params,
    }
    return instance
      .post<ResponseData<Array<Record<string, any>>>>(
        `/admin/generalization/query/code/${tableCode}`,
        data,
      )
      .then((res) => res.data)
  }

  const getGeneralizationDetailByCode = async (tableCode: string, id: number, menuId?: number) => {
    return instance
      .get<ResponseData<Record<string, any>> & {revision: string}>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        {
          params: menuId ? { menu_id: menuId } : undefined,
        },
      )
      .then((res) => res.data)
  }

  const getDocumentHistory = async (
    tableCode: string,
    id: number,
    menuId?: number,
    before?: string,
    line?: { relationId: number; rowId: string },
  ) =>
    instance
      .get<ResponseData<DocumentHistoryPage>>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        {
          ...localLoadingRequestConfig,
          params: {
            view: 'history', menu_id: menuId || undefined, before,
            relation_id: line?.relationId, row_id: line?.rowId,
          },
        },
      )
      .then((res) => res.data)

  const getDocumentSummary = async (tableCode: string, id: number, relationId: number, menuId: number) =>
    instance
      .get<ResponseData<DocumentSummary>>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        { params: { relation_id: relationId, menu_id: menuId, view: 'summary' } },
      )
      .then((res) => res.data)

  const getDocumentRows = async (
    tableCode: string,
    id: number,
    relationId: number,
    menuId: number,
    scene: 'detail' | 'update',
    page?: number,
  ) =>
    instance
      .get<ResponseData<Record<string, any>[]>>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        { ...localLoadingRequestConfig, params: { relation_id: relationId, menu_id: menuId, scene, page } },
      )
      .then((res) => res.data)

  // Keep the token across a lost response, but not across form sessions.
  let attempt: { signature: string; id: string } | undefined
  const resetAttempt = () => { attempt = undefined }
  const save = async (method: 'post' | 'put', req: GeneralizationCreateReq | GeneralizationUpdateReq) => {
    const signature = JSON.stringify([method, req])
    if (attempt?.signature !== signature) attempt = { signature, id: uid() }
    const current = attempt
    const path = method === 'post' ? 'create' : 'update'
    const { data } = await instance[method]<ResponseData<boolean>>('/admin/generalization/' + path, {
      ...req, request_id: current.id,
    })
    if (data.success && current === attempt) {
      resetAttempt()
      invalidateQueue('document')
    }
    return data
  }
  const createGeneralization = (req: GeneralizationCreateReq) => save('post', req)
  const updateGeneralization = (req: GeneralizationUpdateReq) => save('put', req)
  const batchDeleteGeneralization = async (req: Omit<GeneralizationDeleteReq, 'id'> & { ids: number[] }) => {
    const { data } = await instance.delete<ResponseData<boolean>>('/admin/generalization/batch-delete', { data: req })
    if (data.success) invalidateQueue('document')
    return data
  }

  const deleteGeneralization = async (req: GeneralizationDeleteReq) => {
    return instance
      .delete<ResponseData<boolean>>('/admin/generalization/delete', { data: req })
      .then((res) => {
        if (res.data.success) invalidateQueue('document')
        return res.data
      })
  }

  return {
    queryGeneralizationByCode,
    resetAttempt,
    batchDeleteGeneralization,
    getDocumentHistory,
    getDocumentSummary,
    getDocumentRows,
    getGeneralizationDetailByCode,
    createGeneralization,
    updateGeneralization,
    deleteGeneralization,
    executeRuntimeAction: executeControlledRuntimeAction,
  }
}

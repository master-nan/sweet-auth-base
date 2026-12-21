import { translate as t } from '@/boot/i18n'
import type { Query, ResponseData } from '@/types/global'
import { instance } from '@/boot/axios'
import { localLoadingRequestConfig } from '@/api/request-config'
import type { AxiosRequestConfig, AxiosResponse, Method } from 'axios'
import type { HandlerKind } from './sys-table'
import { ref } from 'vue'

export const taskRevision = ref(0)

export interface DocumentTask {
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

export interface GeneralizationListResult {
  data: Array<Record<string, any>>
  total: number
}

export interface DocumentHistoryEvent {
  id: string
  actor: string
  time: string
  created: boolean
  changes: {
    tab: string
    label?: string
    transition?: string
    row_id: string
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
      .get<ResponseData<Record<string, any>>>(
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
  ) =>
    instance
      .get<ResponseData<DocumentHistoryPage>>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        {
          ...localLoadingRequestConfig,
          params: { view: 'history', menu_id: menuId || undefined, before },
        },
      )
      .then((res) => res.data)

  const getDocumentRows = async (
    tableCode: string,
    id: number,
    relationId: number,
    menuId: number,
    scene: 'detail' | 'update',
  ) =>
    instance
      .get<ResponseData<Record<string, any>[]>>(
        `/admin/generalization/detail/code/${tableCode}/${id}`,
        { params: { relation_id: relationId, menu_id: menuId, scene } },
      )
      .then((res) => res.data)

  const createGeneralization = async (req: GeneralizationCreateReq) => {
    return instance.post<ResponseData<boolean>>('/admin/generalization/create', req).then((res) => {
      if (res.data.success) taskRevision.value++
      return res.data
    })
  }

  const updateGeneralization = async (req: GeneralizationUpdateReq) => {
    return instance.put<ResponseData<boolean>>('/admin/generalization/update', req).then((res) => {
      if (res.data.success) taskRevision.value++
      return res.data
    })
  }

  const deleteGeneralization = async (req: GeneralizationDeleteReq) => {
    return instance
      .delete<ResponseData<boolean>>('/admin/generalization/delete', { data: req })
      .then((res) => {
        if (res.data.success) taskRevision.value++
        return res.data
      })
  }

  return {
    queryGeneralizationByCode,
    getDocumentHistory,
    getDocumentRows,
    getGeneralizationDetailByCode,
    createGeneralization,
    updateGeneralization,
    deleteGeneralization,
    executeRuntimeAction: executeControlledRuntimeAction,
  }
}

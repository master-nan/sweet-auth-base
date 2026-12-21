import isEqual from 'lodash/isEqual'
import { fieldAccess } from '@/utils/field-layout'
import type { TableField } from '@/api/services/sys-table'
import type { LineDraft } from './document-lines'

type Row = Record<string, unknown>
export type RevisionRow = {
  field: string
  before: string
  draft: string
  latest: string
  overlap: boolean
}

function display(value: unknown): string {
  if (value == null || value === '') return '–'
  if (typeof value === 'string') return value
  if (typeof value === 'bigint') return value.toString()
  return JSON.stringify(value) ?? '–'
}

export function compareRevision(
  fields: TableField[],
  before: Row,
  draft: Row,
  latest: Row,
  prefix = '',
  scene: 'update' | 'detail' | 'insert' = 'update',
): RevisionRow[] {
  return fields.flatMap((f) => {
    const key = f.field_code
    if (f.system_managed || f.is_primary_key || fieldAccess(f, scene) === 'hidden') return []
    const old = before[key],
      next = latest[key]
    const local = Object.hasOwn(draft, key) ? draft[key] : old
    const remoteChanged = !isEqual(old, next)
    const localChanged = !isEqual(old, local)
    if (!remoteChanged && !localChanged) return []
    return [
      {
        field: prefix + (f.field_name || key),
        before: display(old),
        draft: display(local),
        latest: display(next),
        overlap: remoteChanged && localChanged && !isEqual(local, next),
      },
    ]
  })
}

export function compareLines(
  tab: string,
  fields: TableField[],
  group: LineDraft,
  latest: Row[],
  scene: 'update' | 'detail',
) {
  const local = new Map(group.lines.map((l) => [Number(l.data.id), l.data]))
  const remote = new Map(latest.map((row) => [Number(row.id), row]))
  const ids = new Set([...Object.keys(group.originals).map(Number), ...remote.keys()])
  const rows = [...ids].flatMap((id, i) => {
    const before = group.originals[id] ?? {}
    const draft = local.get(id) ?? Object.fromEntries(Object.keys(before).map((k) => [k, null]))
    return compareRevision(
      fields,
      before,
      draft,
      remote.get(id) ?? {},
      tab + ' #' + (i + 1) + ' · ',
      scene,
    )
  })
  for (const [i, line] of group.lines.entries()) {
    if (!line.data.id) {
      rows.push(
        ...compareRevision(fields, {}, line.data, {}, tab + ' +' + (i + 1) + ' · ', 'insert'),
      )
    }
  }
  return rows
}

import Decimal from 'decimal.js'
import type { QTableProps } from 'quasar'
import type { ListColumn, ListView, TableField } from '@/api/services/sys-table'
import { SysTableFieldType } from '@/types/enum'
import { primitiveText } from '@/utils/primitive-text'

type Column = NonNullable<QTableProps['columns']>[number]
type Row = Record<string, unknown>
const Exact = Decimal.clone({ precision: 100 })

export function isNumeric(field: TableField) {
  return [
    SysTableFieldType.INT,
    SysTableFieldType.SMALLINT,
    SysTableFieldType.BIGINT,
    SysTableFieldType.DECIMAL,
  ].includes(field.field_type)
}

// Layout is a preference, not an allowlist. Recheck the runtime projection on every load.
export function reconcileList(fields: TableField[], view?: ListView): ListView {
  const available = new Map(
    fields.filter((f) => f.is_list_show && !f.system_managed).map((f) => [f.field_code, f]),
  )
  const columns: ListColumn[] = []
  function append(f: TableField, col?: ListColumn) {
    columns.push({
      code: f.field_code,
      label: '',
      width: 0,
      hidden: false,
      bold: false,
      align: '',
      summary: '',
      ...col,
      ...(col?.summary === 'sum' && !isNumeric(f) && { summary: '' as const }),
    })
  }
  for (const col of view?.columns ?? []) {
    const f = available.get(col.code)
    if (!f) continue
    append(f, col)
    available.delete(col.code)
  }
  for (const f of available.values()) append(f)
  if (columns.length && columns.every((c) => c.hidden)) columns[0]!.hidden = false
  return { columns, pin_first: view?.pin_first ?? false, dense: view?.dense ?? false }
}

export function defaultColumns(view: ListView, actions = false) {
  const names = view.columns.filter((c) => !c.hidden).map((c) => c.code)
  if (actions) names.push('actions')
  return names
}

export function listColumns(
  fields: TableField[],
  view: ListView,
  visible: string[],
  format?: (f: TableField) => Column['format'],
): Column[] {
  const byCode = new Map(fields.map((f) => [f.field_code, f]))
  const first = view.pin_first ? view.columns.find((c) => visible.includes(c.code)) : null
  return view.columns.map((c) => {
    const field = byCode.get(c.code)!
    const size = c.width
      ? `width:${c.width}px;min-width:${c.width}px;max-width:${c.width}px;overflow:hidden;text-overflow:ellipsis;`
      : ''
    const pin =
      first === c
        ? 'position:sticky;left:0;background-color:var(--app-surface);box-shadow:1px 0 var(--app-border);'
        : ''
    const formatter = format?.(field)
    return {
      name: c.code,
      field: c.code,
      label: c.label.trim() || field.field_name,
      sortable: field.is_sort,
      ...(c.align && { align: c.align }),
      ...(formatter && { format: formatter }),
      style: size + pin + (pin ? 'z-index:1;' : '') + (c.bold ? 'font-weight:600;' : ''),
      headerStyle: size + pin + (pin ? 'z-index:4;' : ''),
    }
  })
}

export function pageTotals(view: ListView, columns: Column[], visible: string[], rows: Row[]) {
  const labels = new Map(columns.map((c) => [c.name, c.label]))
  return view.columns.flatMap((c) => {
    if (!c.summary || !visible.includes(c.code)) return []
    const values = rows.map((r) => r[c.code]).filter((v) => v != null && v !== '')
    let result = String(values.length)
    if (c.summary === 'sum') {
      let sum = new Exact(0)
      for (const value of values) {
        if (
          (typeof value !== 'number' && typeof value !== 'string') ||
          !/^[-+]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(String(value))
        ) {
          return [{ code: c.code, label: labels.get(c.code), summary: c.summary, result: '—' }]
        }
        const amount = new Exact(value)
        if (!amount.isFinite() || Math.abs(amount.e) > 1000)
          return [{ code: c.code, label: labels.get(c.code), summary: c.summary, result: '—' }]
        sum = sum.plus(amount)
      }
      result = sum.toFixed()
    }
    return [{ code: c.code, label: labels.get(c.code), summary: c.summary, result }]
  })
}

export function pageCsv(columns: Column[], visible: string[], rows: Row[]) {
  const selected = columns.filter((c) => c.name !== 'actions' && visible.includes(c.name))
  const quote = (v: unknown) => {
    const text = typeof v === 'object' && v !== null ? JSON.stringify(v) : primitiveText(v)
    const safe =
      typeof v === 'string' && /^[\s]*[=+@-]/.test(text) && !/^[-+]?\d+(?:\.\d+)?$/.test(text)
        ? "'" + text
        : text
    return '"' + safe.replaceAll('"', '""') + '"'
  }
  return [
    selected.map((c) => quote(c.label)).join(','),
    ...rows.map((row) => selected.map((c) => quote(row[c.name])).join(',')),
  ].join('\r\n')
}

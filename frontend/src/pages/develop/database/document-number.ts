import type { DocumentNumbering, NumberPeriod, TableField } from '@/api/services/sys-table'
import { SysTableFieldCategory, SysTableFieldInputType, SysTableFieldType } from '@/types/enum'

export const numberPeriods: NumberPeriod[] = ['none', 'year', 'month', 'day']

export function canNumber(f: TableField, flowField?: number) {
  return (
    f.id !== flowField &&
    !f.is_primary_key &&
    !f.system_managed &&
    !f.relation &&
    f.is_insert_show &&
    !f.is_insert_readonly &&
    !f.default_value &&
    f.field_type === SysTableFieldType.VARCHAR &&
    f.input_type === SysTableFieldInputType.INPUT &&
    (!f.field_category || f.field_category === String(SysTableFieldCategory.NORMAL))
  )
}

export function numberingField(
  f: TableField,
  rule: DocumentNumbering | undefined,
  insert: boolean,
): Partial<TableField> {
  if (!rule?.enabled || rule.field_id !== f.id) return {}
  return {
    is_update_readonly: true,
    is_insert_readonly: !rule.allow_manual,
    ...(insert && { is_null: true }),
  }
}

export function businessDate(now = new Date()) {
  return new Intl.DateTimeFormat('sv-SE', {
    timeZone: 'Asia/Shanghai',
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  }).format(now)
}

export function nextPeriod(day: string, period: NumberPeriod) {
  const date = new Date(day + 'T00:00:00Z')
  if (period === 'year') date.setUTCFullYear(date.getUTCFullYear() + 1, 0, 1)
  else if (period === 'month') date.setUTCMonth(date.getUTCMonth() + 1, 1)
  else date.setUTCDate(date.getUTCDate() + 1)
  return date.toISOString().slice(0, 10)
}

export function numberParts(rule: DocumentNumbering, day = businessDate(), serial = 1) {
  const size = { none: 0, year: 4, month: 6, day: 8 }[rule.date_format]
  return [
    rule.prefix,
    day.replaceAll('-', '').slice(0, size),
    String(serial).padStart(rule.digits, '0'),
  ]
}

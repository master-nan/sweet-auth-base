import Decimal from 'decimal.js'
import type { DocumentSummary } from '@/api/services/generalization'
import type { DocumentRule, TableField, TableRelation } from '@/api/services/sys-table'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
import { parseLinkageConfig } from '@/utils/field-metadata'
import { documentTotals, type DocumentLine } from './document-lines'

type Row = Record<string, unknown>
export type FieldOptions = Record<string, { label: string; value: unknown }[]>
export type RuleGroup = {
  summary?: DocumentSummary | undefined
  relation: TableRelation
  lines: DocumentLine[]
  columns: TableField[]
  scenes: FieldScene[]
}
const Exact = Decimal.clone({ precision: 100 })
const text = (v: unknown) =>
  typeof v === 'string' || typeof v === 'number' || typeof v === 'boolean' ? String(v).trim() : ''

// All consumers, including cross-tab summaries, observe the same visibility checks.
export function visibleTotals(group: RuleGroup, matches?: DocumentLine[]) {
  const visible = (code?: string) =>
    group.columns.some(
      (f) => f.field_code === code && group.scenes.every((s) => fieldAccess(f, s) !== 'hidden'),
    )
  const { quantity_field: qty, amount_field: amount, price_field: price } = group.relation
  const summary = matches ? undefined : group.summary
  const qtyColumn = visible(qty) && (!summary || summary.quantity !== undefined) ? qty : undefined
  const amountColumn = amount
    ? visible(amount) && (!summary || summary.amount !== undefined)
      ? amount
      : undefined
    : qtyColumn && visible(price) && (!summary || summary.amount !== undefined)
      ? price
      : undefined
  const settings = {
    ...(qtyColumn && { quantity_field: qtyColumn }),
    ...(amountColumn && (amount ? { amount_field: amountColumn } : { price_field: amountColumn })),
  }
  if (summary) {
    const sum = new Exact(summary.amount ?? '0')
    return { quantity: new Exact(summary.quantity ?? '0').toFixed(), amount: sum.toFixed(Math.max(2, sum.decimalPlaces())), qtyColumn, amountColumn }
  }
  return { ...documentTotals(settings, matches ?? group.lines), qtyColumn, amountColumn }
}

export function runDocumentRules(
  rules: DocumentRule[], groups: RuleGroup[], scene: FieldScene,
  byID = new Map(groups.map((g) => [g.relation.id, visibleTotals(g)])),
) {
  const summaries: { name: string; value: string; position: 'header' | 'footer' }[] = []
  const errors: string[] = [],
    warnings: string[] = []
  for (const r of rules) {
    if (!r.enabled || (r.kind !== 'calculate' && r.kind !== 'validate')) continue
    const left = byID.get(r.left_id ?? 0),
      right = byID.get(r.right_id ?? 0)
    const metric = r.metric ?? 'amount'
    const column = metric === 'amount' ? 'amountColumn' : 'qtyColumn'
    if (!left?.[column] || !right?.[column]) continue
    const a = new Exact(left[metric]),
      b = new Exact(right[metric])
    if (r.kind === 'calculate' && r.scenes?.includes(scene)) {
      const result = r.operation === 'add' ? a.plus(b) : a.minus(b)
      summaries.push({
        name: r.name,
        value: result.toFixed(r.precision ?? 2),
        position: r.position ?? 'header',
      })
    }
    if (r.kind === 'validate' && scene !== 'detail' && a.gt(b)) {
      const messages = r.operation === 'warn' ? warnings : errors
      messages.push(r.message || r.name)
    }
  }
  return { summaries, errors, warnings }
}

export function applyLineDefaults(
  rules: DocumentRule[],
  relationId: number,
  fields: TableField[],
  masterFields: TableField[],
  master: Row,
  row: Row,
  scene: FieldScene,
  options: FieldOptions,
) {
  for (const r of rules) {
    if (!r.enabled || r.kind !== 'fill' || r.relation_id !== relationId) continue
    const dest = fields.find((f) => f.id === r.field_id),
      src = masterFields.find((f) => f.id === r.source_id)
    if (
      !src ||
      !dest ||
      fieldAccess(dest, 'insert') !== 'editable' ||
      fieldAccess(src, scene) === 'hidden' ||
      text(row[dest.field_code])
    )
      continue
    const value = text(master[src.field_code])
    const label =
      parseLinkageConfig(src)?.mode === 'relation'
        ? options[src.field_code]?.find((o) => text(o.value) === value)?.label
        : value
    if (label) row[dest.field_code] = label
  }
}

export function activeLocks(
  rules: DocumentRule[],
  id: number,
  fields: TableField[],
  master: Row,
  original: Row,
  scene: FieldScene,
) {
  return rules.filter((r) => {
    if (!r.enabled || r.kind !== 'lock' || r.relation_id !== id || scene === 'detail') return false
    const src = fields.find((f) => f.id === r.source_id)
    if (!src || fieldAccess(src, scene) === 'hidden') return true
    return [master, original].some((row) => text(row[src.field_code]) === text(r.match))
  })
}

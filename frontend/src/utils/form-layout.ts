import type { FormLayout, TableField } from '@/api/services/sys-table'

// Layout never grants access. Start from the fields/relations allowed in this scene.
export function inLayoutOrder<T extends { id: number }>(items: T[], order?: number[]) {
  if (!order?.length) return items
  const rest = new Map(items.map((item) => [item.id, item]))
  const result: T[] = []
  for (const id of order) {
    const item = rest.get(id)
    if (item) {
      result.push(item)
      rest.delete(id)
    }
  }
  return result.concat([...rest.values()])
}

export function formSections(
  fields: TableField[],
  layout: FormLayout | undefined,
  fallback: string,
  keepEmpty = false,
) {
  if (!layout?.sections?.length) return [{ key: 'base', title: fallback, fields }]
  const remaining = new Map(fields.map((f) => [f.id, f]))
  const sections = layout.sections.map((section, i) => {
    const members: TableField[] = []
    for (const id of section.field_ids || []) {
      const field = remaining.get(id)
      if (field) {
        members.push(field)
        remaining.delete(id)
      }
    }
    return { key: String(i), title: section.title, fields: members }
  })
  // Newly configured fields (including required ones) remain reachable before the next design save.
  sections[0]!.fields.push(...remaining.values())
  return keepEmpty ? sections : sections.filter((section) => section.fields.length)
}

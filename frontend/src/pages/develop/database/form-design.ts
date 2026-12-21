import type {
  FormLayout,
  FormWidthChange,
  RuntimeTableMetadata,
  TableField,
} from '@/api/services/sys-table'
import { fieldAccess, type FieldScene } from '@/utils/field-layout'
import { formSections } from '@/utils/form-layout'
import { documentFields, documentRelations } from '@/pages/detail/document-lines'
import { reconcileList } from '../generalization/list-view'

export const scenes: FieldScene[] = ['insert', 'update', 'detail']
export type Draft = { layout: FormLayout; widths: FormWidthChange[] }
export type ChildSchemas = Record<number, RuntimeTableMetadata>
export type DesignerMode = 'list' | 'config' | 'design' | 'rules' | 'flow' | 'numbering'

export function formFields(fields: TableField[]) {
  return fields.filter((f) => scenes.some((scene) => fieldAccess(f, scene) !== 'hidden'))
}

export function reconcileLayout(
  table: RuntimeTableMetadata,
  children: ChildSchemas,
  title: string,
  draft?: Draft,
): Draft {
  const previous = draft?.layout ?? table.form_layout
  const flow = previous?.flow ?? table.form_layout?.flow
  const numbering = previous?.numbering ?? table.form_layout?.numbering
  const list = previous?.list_view ?? table.form_layout?.list_view
  const fields = formFields(table.table_fields)
  const sections = formSections(fields, previous, title, true).map((g) => ({
    title: g.title,
    field_ids: g.fields.map((f) => f.id),
  }))
  const tabs = documentRelations(table.table_relations, previous).map((rel) => ({
    relation_id: rel.id,
    field_ids: documentFields(children[rel.id]!.table_fields, rel, scenes, previous).map(
      (f) => f.id,
    ),
  }))
  return {
    layout: {
      ...(list && { list_view: reconcileList(table.table_fields, list) }),
      columns: previous?.columns ?? 2,
      sections,
      tabs,
      rules: previous?.rules ?? table.form_layout?.rules ?? [],
      ...(flow && { flow }),
      ...(numbering && { numbering }),
    },
    widths: (draft?.widths ?? []).filter((w) => fields.some((f) => f.id === w.field_id)),
  }
}

export function placeField(layout: FormLayout, id: number, group: number, target?: number) {
  const dest = layout.sections[group]
  if (!dest || id === target) return
  const src = layout.sections.find((g) => g.field_ids.includes(id))
  if (!src) return
  const position = target === undefined ? dest.field_ids.length : dest.field_ids.indexOf(target)
  if (position < 0) return
  src.field_ids.splice(src.field_ids.indexOf(id), 1)
  dest.field_ids.splice(position, 0, id)
}

export function moveItem<T>(items: T[], from: number, to: number) {
  if (from < 0 || to < 0 || from >= items.length || to >= items.length || from === to) return
  items.splice(to, 0, items.splice(from, 1)[0]!)
}

import type {
  DesignPackage,
  DesignReview,
  DesignArea,
  DocumentRule,
} from '@/api/services/sys-table'
type Label = (key: string, values?: Record<string, string | number>) => string
export const maxSize = 2 * 1024 * 1024

export function parsePackage(text: string, tableCode: string, label: Label): DesignPackage {
  let pkg: DesignPackage
  try {
    pkg = JSON.parse(text) as DesignPackage
  } catch {
    throw new Error(label('invalid'))
  }
  if (pkg?.format !== 'sweet.design/1' || !pkg.table_code || !('layout' in pkg))
    throw new Error(label('invalid'))
  if (pkg.table_code !== tableCode) throw new Error(label('wrongTable'))
  return pkg
}

// Only render a server-validated package. Layout references index into this
// package's own manifests (one-based), not the currently loaded database.
export function designDiff(review: DesignReview, incoming: DesignPackage, label: Label) {
  const changedWidths = Object.keys(incoming.widths).filter((code) => {
    const a = review.backup.widths[code]!,
      b = incoming.widths[code]!
    return a.form_span !== b.form_span || a.detail_span !== b.detail_span
  })
  function describe(pkg: DesignPackage, area: DesignArea): string[] {
    const layout = pkg.layout
    const title = (code: string, table = pkg.table_code) =>
      review.labels[table + '.' + code] || code
    const field = (id: number) => title(pkg.fields![id - 1]!.code)
    const rel = (id: number) => pkg.relations?.[id - 1]
    const name = (id: number) => rel(id)?.document_tab
    const child = (id: number, key: number) =>
      title(rel(id)!.fields![key - 1]!.code, rel(id)!.table_code)
    const summary = (r: DocumentRule) => {
      const head = r.name + (!r.enabled ? ' (' + label('disabled') + ')' : '') + ' · '
      if (r.kind === 'lock' || r.kind === 'fill') {
        const target = [name(r.relation_id!), r.field_id ? child(r.relation_id!, r.field_id) : '']
          .filter(Boolean)
          .join('.')
        return (
          head +
          [field(r.source_id!), r.kind === 'lock' ? '= ' + r.match : '', label(r.kind), target]
            .filter(Boolean)
            .join(' ')
        )
      }
      const compare = r.kind === 'validate'
      return (
        head +
        [
          name(r.left_id!),
          compare ? '>' : label(r.operation!),
          name(r.right_id!),
          label(r.metric!),
          compare ? label(r.operation!) : label(r.position!),
          compare ? r.message : label('precision', { n: r.precision ?? 0 }),
          ...(r.scenes ?? []).map((s) => label(s)),
        ]
          .filter(Boolean)
          .join(' · ')
      )
    }
    switch (area) {
      case 'widths':
        return changedWidths.map((code) => {
          const w = pkg.widths[code]!
          return (
            title(code) +
            ' · ' +
            label('widthInfo', {
              form: w.form_span || label('none'),
              detail: w.detail_span || label('none'),
            })
          )
        })
      case 'list': {
        const list = layout?.list_view
        return [
          list?.dense ? label('dense') : '',
          list?.pin_first ? label('pin') : '',
          ...(list?.columns ?? []).map((c) =>
            [
              title(c.code),
              c.label,
              c.width ? c.width + 'px' : '',
              c.hidden ? label('hidden') : '',
              c.bold ? label('bold') : '',
              c.align ? label(c.align) : '',
              c.summary ? label(c.summary) : '',
            ]
              .filter(Boolean)
              .join(' · '),
          ),
        ].filter(Boolean)
      }
      case 'form':
        return layout
          ? [
              label('columns', { n: layout.columns }),
              ...layout.sections.map(
                (s) => s.title + ' · ' + (s.field_ids ?? []).map(field).join(', '),
              ),
            ]
          : []
      case 'tabs':
        return (layout?.tabs ?? []).map(
          (t) =>
            name(t.relation_id) +
            ' · ' +
            (t.field_ids ?? []).map((f) => child(t.relation_id, f)).join(', '),
        )
      case 'rules':
        return (layout?.rules ?? []).map(summary)
    }
  }
  return review.changes.map((area) => ({
    area,
    before: describe(review.backup, area),
    after: describe(incoming, area),
  }))
}

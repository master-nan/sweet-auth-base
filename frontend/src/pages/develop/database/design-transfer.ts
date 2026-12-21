import type {
  DesignPackage,
  DesignReview,
  ModuleManifest,
  DesignArea,
  DocumentRule,
} from '@/api/services/sys-table'
type Label = (key: string, values?: Record<string, string | number>) => string
export const maxSize = 2 * 1024 * 1024

export function parseInstallation(text: string, label: Label): ModuleManifest {
  try {
    const pkg = JSON.parse(text) as ModuleManifest
    if (
      pkg?.format === 'sweet.install/1' &&
      pkg.design?.format === 'sweet.design/2' &&
      pkg.design.table_code &&
      Array.isArray(pkg.tables) &&
      pkg.tables.some((t) => t.table_code === pkg.design.table_code)
    )
      return pkg
  } catch {
    // Malformed files and plain design packages share the same actionable error.
  }
  throw new Error(label('invalidInstall'))
}

export function parsePackage(text: string, tableCode: string, label: Label): DesignPackage {
  let pkg: DesignPackage
  try {
    const parsed = JSON.parse(text) as DesignPackage | ModuleManifest
    pkg = parsed?.format === 'sweet.install/1' ? parsed.design : parsed
  } catch {
    throw new Error(label('invalid'))
  }
  if (
    !['sweet.design/1', 'sweet.design/2'].includes(pkg?.format) ||
    !pkg.table_code ||
    !('layout' in pkg)
  )
    throw new Error(label('invalid'))
  if (pkg.table_code !== tableCode) throw new Error(label('wrongTable'))
  return pkg
}

interface ChangeRow {
  area: DesignArea
  key?: string
  before: string[]
  after: string[]
}
type ModuleArea = 'fields' | 'relations' | 'menus' | 'buttons'
type Item = { key: string; values: Record<string, string | number | null> }

// Both manifests have already been matched and ordered by the server.
function moduleItems(pkg: DesignPackage, label: Label) {
  const items: Record<ModuleArea, Item[]> = { fields: [], relations: [], menus: [], buttons: [] }
  const show = (visible: boolean) => label(visible ? 'visible' : 'hidden')
  const names = new Map<string, string>()
  function addFields(table: string, fields: DesignPackage['fields']) {
    for (const f of fields ?? []) {
      const key = table + '.' + f.code
      if (!f.display || names.has(key)) continue
      names.set(key, f.display.name)
      items.fields.push({
        key,
        values: {
          caption: f.display.name,
          sequence: f.display.sequence,
          listScene: show(f.list),
          insert: label(f.insert),
          update: label(f.update),
          detail: show(f.detail) + (f.display.inherit_detail ? label('inherit') : ''),
        },
      })
    }
  }
  addFields(pkg.table_code, pkg.fields)
  for (const r of pkg.relations ?? []) {
    addFields(r.table_code, r.fields)
    items.relations.push({
      key: r.table_code + '.' + r.foreign_key,
      values: {
        caption: r.document_tab,
        quantity: r.quantity_field,
        price: r.price_field,
        amount: r.amount_field,
      },
    })
  }
  for (const m of pkg.menus ?? []) {
    items.menus.push({
      key: m.name,
      values: { caption: m.title, icon: m.icon, sequence: m.sequence },
    })
    for (const b of m.buttons) {
      items.buttons.push({
        key: m.name + ' / ' + b.code,
        values: {
          caption: b.name,
          mode: label(b.display_mode),
          icon: b.icon,
          color: b.color,
          sequence: b.sequence,
        },
      })
    }
  }
  return { items, names }
}

// Only render a server-validated package. Layout references index into this
// package's own manifests (one-based), not the currently loaded database.
export function designDiff(review: DesignReview, incoming: DesignPackage, label: Label) {
  const oldModule = moduleItems(review.backup, label)
  const nextModule = moduleItems(incoming, label)
  const changedWidths = Object.keys(incoming.widths).filter((code) => {
    const a = review.backup.widths[code]!,
      b = incoming.widths[code]!
    return a.form_span !== b.form_span || a.detail_span !== b.detail_span
  })
  function describe(pkg: DesignPackage, area: Exclude<DesignArea, ModuleArea>): string[] {
    const layout = pkg.layout
    const module = pkg === incoming ? nextModule : oldModule
    const title = (code: string, table = pkg.table_code) =>
      module.names.get(table + '.' + code) || review.labels[table + '.' + code] || code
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
      case 'numbering': {
        const n = layout?.numbering
        if (!n?.field_id) return []
        return [
          [field(n.field_id), n.prefix, label('date_' + n.date_format), label('serialDigits', { n: n.digits })]
            .filter(Boolean).join(' · '),
          [label('reset_' + n.reset), label(n.allow_manual ? 'manualNumber' : 'autoNumber'),
            !n.enabled && label('disabled')].filter(Boolean).join(' · '),
        ]
      }
      case 'flow': {
        const flow = layout?.flow
        if (!flow?.field_id) return []
        return [
          [field(flow.field_id), flow.initial, !flow.enabled && label('disabled')].filter(Boolean).join(' · '),
          ...(flow.protections ?? []).map((p) =>
            [p.state, p.deny_edit && label('denyEdit'), p.deny_delete && label('denyDelete')].filter(Boolean).join(' · '),
          ),
          ...flow.actions.map((a) =>
            [
              a.name, a.from + ' → ' + a.to, a.require_id && name(a.require_id), a.button_code,
              a.reminder?.deadline && label('deadline', {
                date: a.reminder.field_id ? field(a.reminder.field_id) : label('created'),
                days: a.reminder.days, advance: a.reminder.advance,
              }),
              a.reminder?.missing && label('missing'),
              ...((a.handlers ?? []).map(h => h.kind + ': ' + h.label + ' (#' + h.id + ')')),
            ].filter(Boolean).join(' · '),
          ),
        ]
      }
      case 'rules':
        return (layout?.rules ?? []).map(summary)
    }
  }
  return review.changes.flatMap<ChangeRow>((area) => {
    if (area === 'fields' || area === 'relations' || area === 'menus' || area === 'buttons') {
      return nextModule.items[area].flatMap(({ key, values }, i) => {
        const old = oldModule.items[area][i]!.values
        const changed = Object.keys(values).filter((k) => old[k] !== values[k])
        if (!changed.length) return []
        const lines = (data: Item['values']) =>
          changed.map(
            (k) =>
              label(k) +
              ': ' +
              (data[k] === '' || data[k] == null ? label('none') : String(data[k])),
          )
        return [{ area, key, before: lines(old), after: lines(values) }]
      })
    }
    return [{ area, before: describe(review.backup, area), after: describe(incoming, area) }]
  })
}

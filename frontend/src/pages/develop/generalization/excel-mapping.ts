import type {
  ExcelInspection,
  ExcelSource,
  ExcelTarget,
  SheetMapping,
  ExcelResult,
} from '@/api/services/generalization-excel'

const normalize = (value: string) => value.trim().toLowerCase()

export function mapSheet(target: ExcelTarget, source?: ExcelSource): SheetMapping {
  const columns: Record<string, number> = {}
  for (const field of target.fields) {
    const aliases = [normalize(field.label), normalize(field.code)]
    const matches =
      source?.headers.flatMap((label, index) =>
        aliases.includes(normalize(label)) ? [index + 1] : [],
      ) || []
    columns[field.code] = matches.length === 1 ? matches[0]! : 0
  }
  return { sheet: source?.name || '', relation_id: target.relation_id, columns }
}

export function matchWorkbook({ targets, sources }: ExcelInspection) {
  return targets.map((target) => {
    const source = sources.find((item) => normalize(item.name) === normalize(target.name))
    const single =
      target.relation_id === 0 &&
      sources.length === 1 &&
      !targets.some((t) => normalize(t.name) === normalize(sources[0]!.name))
    return mapSheet(target, source || (single ? sources[0] : undefined))
  })
}

export function issueCsv(headers: string[], issues: ExcelResult['issues']) {
  const quote = (value: string) => {
    const safe = /^[\s]*[=+\-@]/.test(value) ? "'" + value : value
    return '"' + safe.replaceAll('"', '""') + '"'
  }
  return (
    '\uFEFF' +
    [headers, ...issues.map((i) => [i.sheet, String(i.row), i.field, i.message])]
      .map((row) => row.map(quote).join(','))
      .join('\r\n')
  )
}

export function columnName(index: number) {
  let result = ''
  while (index > 0) {
    index--
    result = String.fromCharCode(65 + (index % 26)) + result
    index = Math.floor(index / 26)
  }
  return result
}

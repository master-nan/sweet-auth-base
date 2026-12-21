package service

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"unicode/utf8"

	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/sheetio"
	"backend/internal/utils"
	"backend/model"
	"backend/repository"
	"github.com/xuri/excelize/v2"
	"gorm.io/gorm"
)

type ExcelMapping struct {
	Sheets  []ExcelSheetMapping `json:"sheets"`
	Ignored []string            `json:"ignored"`
}
type ExcelSheetMapping struct {
	RelationID int            `json:"relation_id"`
	Sheet      string         `json:"sheet"`
	Columns    map[string]int `json:"columns"` // one-based; 0 means unmapped
}
type ExcelIssue struct {
	Sheet   string `json:"sheet"`
	Row     int    `json:"row"`
	Field   string `json:"field"`
	Message string `json:"message"`
}
type ExcelResult struct {
	Count    int          `json:"count"`
	Details  int          `json:"details"`
	Errors   int          `json:"errors"`
	Issues   []ExcelIssue `json:"issues"`
	Imported bool         `json:"imported"`
}

func (r *ExcelResult) fail(sheet string, row int, field, message string) {
	r.Errors++
	if len(r.Issues) < 200 {
		r.Issues = append(r.Issues, ExcelIssue{sheet, row, field, message})
	}
}

type mappedSheet struct {
	target  ExcelTarget
	source  sheetio.Sheet
	columns map[string]int
}

func (r *ExcelResult) bind(targets []ExcelTarget, sheets []sheetio.Sheet, mapping ExcelMapping) []mappedSheet {
	byName := map[string]sheetio.Sheet{}
	for _, s := range sheets {
		byName[s.Name] = s
	}
	byRelation := map[int]ExcelSheetMapping{}
	used := map[string]bool{}
	for _, m := range mapping.Sheets {
		if _, ok := byRelation[m.RelationID]; ok || used[m.Sheet] || byName[m.Sheet].Name == "" {
			r.fail(m.Sheet, 1, "", "工作表或目标重复，或工作表不存在")
			continue
		}
		byRelation[m.RelationID] = m
		used[m.Sheet] = true
	}
	for _, name := range mapping.Ignored {
		if used[name] || byName[name].Name == "" {
			r.fail(name, 1, "", "忽略的工作表无效")
		}
		used[name] = true
	}
	for _, s := range sheets {
		if !used[s.Name] && s.Count > 0 {
			r.fail(s.Name, 1, "", "请映射或确认忽略此工作表")
		}
	}
	var mapped []mappedSheet
	for _, t := range targets {
		m, ok := byRelation[t.RelationID]
		if !ok {
			if t.RelationID == 0 {
				r.fail(t.Name, 1, "", "请指定主表")
			}
			continue
		}
		delete(byRelation, t.RelationID)
		source := byName[m.Sheet]
		if source.Count == 0 && t.RelationID != 0 {
			continue
		}
		if source.Count == 0 || source.Count > ExcelMasterLimit {
			r.fail(m.Sheet, 1, "", "主表应包含 1 至 500 行数据")
		}
		allowed := map[string]bool{}
		assigned := map[int]bool{}
		for _, f := range t.Fields {
			allowed[f.Code] = true
			col := m.Columns[f.Code]
			switch {
			case col == 0:
				if f.Required {
					r.fail(m.Sheet, 1, f.Label, "请映射必填字段")
				}
			case col < 0 || col > len(source.Headers):
				r.fail(m.Sheet, 1, f.Label, "来源列不存在")
			case f.Code != excelKey:
				if assigned[col] {
					r.fail(m.Sheet, 1, f.Label, "同一来源列不能映射到多个业务字段")
				}
				assigned[col] = true
			}
		}
		if len(assigned) == 0 {
			r.fail(m.Sheet, 1, "", "至少映射一个可填写的业务字段")
		}
		for code := range m.Columns {
			if !allowed[code] {
				r.fail(m.Sheet, 1, code, "字段不存在或不允许新增，请重新匹配")
			}
		}
		mapped = append(mapped, mappedSheet{t, source, m.Columns})
	}
	for _, m := range byRelation {
		r.fail(m.Sheet, 1, "", "明细关系不存在或无新增权限")
	}
	return mapped
}

type excelDocument struct {
	row      int
	data     map[string]any
	sections []DocumentSection
	lines    map[int][]int
}

func (r *ExcelResult) group(ctx context.Context, reader optionReader, mapped []mappedSheet) []*excelDocument {
	var docs []*excelDocument
	lookup := map[string]*excelDocument{}
	for i, m := range mapped {
		for _, row := range m.source.Rows {
			before := r.Errors
			record := map[string]any{}
			key := ""
			for _, f := range m.target.Fields {
				col := m.columns[f.Code]
				if col == 0 {
					continue
				}
				raw := ""
				if col <= len(row.Values) {
					raw = row.Values[col-1]
				}
				if raw == "" {
					if f.Required {
						r.fail(m.source.Name, row.Number, f.Label, "不能为空")
					}
					continue
				}
				if f.Code == excelKey {
					key = raw
					continue
				}
				record[f.Code] = raw
			}
			for _, f := range m.target.Fields {
				raw, ok := record[f.Code].(string)
				if !ok {
					continue
				}
				if f.Relation {
					resolved, err := resolveExcelOption(ctx, reader, f, raw, record)
					if err != nil {
						r.fail(m.source.Name, row.Number, f.Label, myerrors.SafeMessageOf(err))
						continue
					}
					raw = resolved
				}
				value, err := excelValue(f, raw, m.source.Date1904)
				if err != nil {
					r.fail(m.source.Name, row.Number, f.Label, myerrors.SafeMessageOf(err))
					continue
				}
				record[f.Code] = value
			}
			if len(record) == 0 && r.Errors == before {
				r.fail(m.source.Name, row.Number, "", "该行没有可导入的业务数据")
			}
			if i == 0 {
				if key != "" && lookup[key] != nil {
					r.fail(m.source.Name, row.Number, "单据标识", fmt.Sprintf("与主表第 %d 行重复", lookup[key].row))
					continue
				}
				doc := &excelDocument{row: row.Number, data: record, lines: map[int][]int{}}
				lookup[key] = doc
				docs = append(docs, doc)
				r.Count++
				continue
			}
			if key == "" {
				continue
			}
			doc := lookup[key]
			if doc == nil {
				r.fail(m.source.Name, row.Number, "单据标识", "在主表中找不到对应单据")
				continue
			}
			id := m.target.RelationID
			if len(doc.lines[id]) == 0 {
				section := m.target.section
				section.Changes.RelationID = id
				doc.sections = append(doc.sections, section)
			}
			last := &doc.sections[len(doc.sections)-1]
			last.Changes.Added = append(last.Changes.Added, record)
			doc.lines[id] = append(doc.lines[id], row.Number)
			r.Details++
		}
	}
	return docs
}

// Resolve against the form's option source and filters. A partial label must never select a row.
func resolveExcelOption(ctx context.Context, reader optionReader, f ExcelField, raw string, values map[string]any) (string, error) {
	if reader == nil {
		return "", myerrors.ErrDataPermissionRuntimeFailed
	}
	req := request.RuntimeRelationOptionsReq{SourceValues: values, SelectedValues: []string{raw}}
	options, err := reader.QueryRelationOptions(ctx, f.field.Id, req)
	if err != nil {
		return "", err
	}
	if options.Total == 1 && len(options.Data) == 1 && options.Data[0].Value == raw {
		return raw, nil
	}
	req.SelectedValues = nil
	req.Keyword = raw
	req.Num = 200
	options, err = reader.QueryRelationOptions(ctx, f.field.Id, req)
	if err != nil {
		return "", err
	}
	ambiguous := myerrors.NewValidationError("关联选项不唯一，请填写 ID")
	if options.Total > len(options.Data) {
		return "", ambiguous
	}
	var found string
	for _, item := range options.Data {
		if item.Label != raw {
			continue
		}
		if found != "" {
			return "", ambiguous
		}
		found = item.Value
	}
	if found == "" {
		return "", myerrors.NewValidationError("没有匹配的关联选项，请核对 ID 或完整名称")
	}
	return found, nil
}

func excelValue(f ExcelField, raw string, date1904 bool) (any, error) {
	field := f.field
	field.FieldName = f.Label
	switch field.FieldType {
	case enum.DateFieldType, enum.DatetimeFieldType, enum.TimeFieldType:
		if serial, err := strconv.ParseFloat(raw, 64); err == nil && serial >= 0 && serial < 2958466 {
			if date, e := excelize.ExcelDateToTime(serial, date1904); e == nil {
				raw = excelText(date, field)
			}
		}
	case enum.VarcharFieldType:
		if field.FieldLength > 0 && utf8.RuneCountInString(raw) > field.FieldLength {
			return nil, myerrors.NewValidationError(fmt.Sprintf("长度不能超过 %d 个字符", field.FieldLength))
		}
	}
	if err := validateValueType(field, raw); err != nil {
		return nil, err
	}
	return raw, validateValueByBindings(field, raw, parseBindings(field.Binding))
}

// Both modes run the same document saves. A savepoint isolates each failing
// document; the outer transaction commits only when the whole file succeeds.
func (gs *GeneralizationService) ImportExcel(ctx context.Context, targets []ExcelTarget, sheets []sheetio.Sheet, mapping ExcelMapping, commit bool) (ExcelResult, error) {
	result := ExcelResult{Issues: []ExcelIssue{}}
	if len(targets) == 0 {
		return result, myerrors.ErrParamInvalid
	}
	mapped := result.bind(targets, sheets, mapping)
	if result.Errors > 0 {
		return result, nil
	}
	reader, _ := gs.metadataRuntime.(optionReader)
	docs := result.group(ctx, reader, mapped)
	if result.Errors > 0 {
		return result, nil
	}
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return result, myerrors.ErrDataPermissionRuntimeFailed
	}
	rollback := errors.New("excel validation rollback")
	identity, err := excelFingerprint(targets, docs)
	if err != nil {
		return result, err
	}
	// Reserve explicit numbers first, even if a blank row precedes them.
	// Keep the spreadsheet order within each group and the original row for errors.
	if n := activeNumbering(targets[0].section.Table); n != nil && n.AllowManual {
		for _, field := range targets[0].Fields {
			if field.field.Id == n.FieldID {
				sort.SliceStable(docs, func(i, j int) bool {
					return !isEmptyValue(docs[i].data[field.Code], true) && isEmptyValue(docs[j].data[field.Code], true)
				})
				break
			}
		}
	}
	actor, err := generalizationActorID(ctx)
	if err != nil {
		return result, err
	}
	err = RunInTransaction(ctx, repo.DBWithContext(ctx), func(tx *gorm.DB) error {
		fresh, err := reserveWrite(tx, &model.SysWriteReceipt{Identity: identity, PayloadHash: identity, ActorID: actor, TableID: targets[0].section.Table.Id, Kind: "excel"})
		if err != nil {
			return err
		}
		if !fresh {
			result.fail(mapped[0].source.Name, 1, "", "此批业务数据已成功导入，请勿重复提交")
			return rollback
		}
		service := *gs
		if err := service.loadReferences(ctx); err != nil {
			return err
		}
		records := repo.WithDocumentDB(tx)
		service.generalizationRepo, service.permissionRepo = records, records
		for _, doc := range docs {
			if err := ctx.Err(); err != nil {
				return err
			}
			table := targets[0].section.Table
			var err error
			if utils.HasTableField(table, "id") || len(doc.sections) > 0 || (table.FormLayout != nil && len(table.FormLayout.Rules) > 0) {
				_, err = service.SaveDocument(ctx, table, 0, doc.data, doc.sections)
			} else {
				// Plain tables without an id use the same create path as the single-row form.
				err = RunInTransaction(ctx, tx, func(rowTx *gorm.DB) error {
					single := service
					single.generalizationRepo = records.WithDocumentDB(rowTx)
					return single.Create(ctx, table, doc.data)
				})
			}
			if err == nil {
				continue
			}
			sheet, row := mapped[0].source.Name, doc.row
			var line *documentInsertError
			if errors.As(err, &line) {
				for _, m := range mapped {
					if m.target.RelationID == line.relationID {
						sheet, row = m.source.Name, doc.lines[line.relationID][line.index]
						break
					}
				}
			}
			message := myerrors.SafeMessageOf(err)
			var unique *uniqueViolation
			if errors.As(err, &unique) {
				result.fail(sheet, row, unique.fields, message)
			} else {
				result.fail(sheet, row, "", message)
			}
		}
		if !commit || result.Errors > 0 {
			return rollback
		}
		return nil
	})
	if err == rollback {
		return result, nil
	}
	result.Imported = err == nil
	return result, err
}

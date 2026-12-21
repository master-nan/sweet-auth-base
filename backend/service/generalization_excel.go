package service

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/security"
	"backend/internal/sheetio"
	"backend/model"
	"backend/repository"
)

const excelKey = "$document"
const ExcelMasterLimit = 500

type ExcelField struct {
	Code     string `json:"code"`
	Label    string `json:"label"`
	Required bool   `json:"required"`
	Relation bool   `json:"relation,omitempty"`
	field    model.SysTableField
}
type ExcelTarget struct {
	RelationID int          `json:"relation_id"`
	Name       string       `json:"name"`
	Fields     []ExcelField `json:"fields"`
	section    DocumentSection
}

func (s *SysMenuService) CanTransferExcel(userID, menuID int, action enum.SysMenuButtonEventAction) (bool, error) {
	// File upload and progress APIs can carry create/query without granting either page operation.
	canQuery, canTransfer := action == enum.ButtonActionExport, false
	return s.matchUserMenuButtons(userID, menuID, func(button model.SysMenuButton) bool {
		if menuButtonAllowsAction(button, menuID, enum.ButtonActionQuery) && (button.IsButton || button.Path == "/admin/generalization/query/code/:code") {
			canQuery = true
		}
		if button.IsButton && !button.IsHidden && menuButtonAllowsAction(button, menuID, action) {
			canTransfer = true
		}
		return canQuery && canTransfer
	})
}

// Resolve all columns from current server metadata, never from a client-provided table definition.
func (gs *GeneralizationService) ExcelTargets(ctx context.Context, master model.SysTable, export bool, authorizeChild func(model.SysTable) error) ([]ExcelTarget, error) {
	sections := []DocumentSection{{Table: master}}
	for _, rel := range master.TableRelations {
		if rel.DocumentTab == "" || rel.RelationType != enum.OneToMany || rel.TableId != master.Id {
			continue
		}
		section, err := gs.ResolveDocumentSection(ctx, master, rel.Id)
		if err != nil {
			return nil, err
		}
		if err = authorizeChild(section.Table); err != nil {
			if err == myerrors.ErrPermissionDenied {
				continue
			}
			return nil, err
		}
		sections = append(sections, section)
	}
	return buildExcelTargets(master, sections, export)
}

func buildExcelTargets(master model.SysTable, sections []DocumentSection, export bool) ([]ExcelTarget, error) {
	fieldOrder := map[int][]int{}
	order := map[int]int{}
	fills := map[[2]int]bool{}
	if layout := master.FormLayout; layout != nil {
		for _, group := range layout.Sections {
			fieldOrder[0] = append(fieldOrder[0], group.FieldIDs...)
		}
		for i, tab := range layout.Tabs {
			order[tab.RelationID] = i + 1
			fieldOrder[tab.RelationID] = tab.FieldIDs
		}
		for _, rule := range layout.Rules {
			if rule.Enabled && rule.Kind == "fill" {
				fills[[2]int{rule.RelationID, rule.FieldID}] = true
			}
		}
	}
	rank := func(n int) int {
		if n <= 0 {
			return 1 << 30
		}
		return n
	}
	slices.SortStableFunc(sections[1:], func(a, b DocumentSection) int { return rank(order[a.Relation.Id]) - rank(order[b.Relation.Id]) })
	used := map[string]bool{}
	targets := make([]ExcelTarget, 0, len(sections))
	for _, s := range sections {
		rel := s.Relation
		label := rel.DocumentTab
		if rel.Id == 0 {
			label = master.TableName
		}
		target := ExcelTarget{RelationID: rel.Id, Name: sheetio.SheetName(label, used), section: s}
		flow := activeFlow(s.Table)
		numbering := activeNumbering(master)
		for _, f := range s.Table.TableFields {
			auto := rel.Id == 0 && numbering != nil && numbering.FieldID == f.Id
			if !export && auto && !numbering.AllowManual {
				continue
			}
			if f.FieldCode == rel.ForeignKey || f.IsPrimaryKey || isManagedField(f.FieldCode) || security.IsSensitiveFieldName(f.FieldCode) {
				continue
			}
			if export {
				if !f.IsListShow {
					continue
				}
			} else if !f.IsInsertShow || f.IsInsertReadonly || f.InputType == enum.FilePickerInputType || f.FieldCategory == enum.VirtualField || f.FieldCategory == enum.CalculatedField || (flow != nil && f.Id == flow.FieldID) {
				continue
			}
			name := strings.TrimSpace(f.FieldName)
			if name == "" {
				name = f.FieldCode
			}
			required := !auto && !f.IsNull && (f.DefaultValue == nil || *f.DefaultValue == "") && !fills[[2]int{rel.Id, f.Id}]
			meta, _ := metadata.ProjectField(f)
			target.Fields = append(target.Fields, ExcelField{Code: f.FieldCode, Label: name, Required: required, Relation: meta.Relation != nil, field: f})
		}
		if len(target.Fields) == 0 {
			if rel.Id == 0 {
				return nil, myerrors.NewValidationError("当前表没有可用的 Excel 字段")
			}
			continue
		}
		ids := fieldOrder[rel.Id]
		slices.SortStableFunc(target.Fields, func(a, b ExcelField) int {
			return rank(slices.Index(ids, a.field.Id)+1) - rank(slices.Index(ids, b.field.Id)+1)
		})
		targets = append(targets, target)
	}
	if len(targets) > 1 {
		for i, t := range targets {
			targets[i].Fields = append([]ExcelField{{Code: excelKey, Label: "单据标识", Required: true}}, t.Fields...)
		}
	}
	for _, target := range targets {
		names := map[string]int{}
		for _, f := range target.Fields {
			names[strings.ToLower(f.Label)]++
		}
		for j, f := range target.Fields {
			if names[strings.ToLower(f.Label)] > 1 && f.Code != excelKey {
				target.Fields[j].Label += " (" + f.Code + ")"
			}
		}
	}
	return targets, nil
}

func ExcelTemplate(targets []ExcelTarget) []sheetio.Sheet {
	sheets := make([]sheetio.Sheet, len(targets))
	for i, t := range targets {
		sheets[i].Name = t.Name
		for _, f := range t.Fields {
			sheets[i].Headers = append(sheets[i].Headers, f.Label)
		}
	}
	return sheets
}

func excelText(v any, field model.SysTableField) string {
	switch value := v.(type) {
	case nil:
		return ""
	case []byte:
		return string(value)
	case time.Time:
		if field.FieldType == enum.DateFieldType {
			return value.Format("2006-01-02")
		}
		if field.FieldType == enum.TimeFieldType {
			return value.Format("15:04:05")
		}
		return value.Format("2006-01-02 15:04:05")
	}
	return fmt.Sprint(v)
}

// Fetch each authorized child tab once, scoped to the filtered masters AND its own export grant.
func (gs *GeneralizationService) ExportExcel(ctx context.Context, targets []ExcelTarget, masters []map[string]any) ([]byte, error) {
	sheets := ExcelTemplate(targets)
	remaining := sheetio.MaxRows
	for i, t := range targets {
		rows := masters
		keys := map[string]string{}
		rel := t.section.Relation
		if i > 0 && len(masters) > 0 {
			refs := make([]any, 0, len(masters))
			for j, row := range masters {
				ref := row[rel.ReferenceKey]
				if ref == nil || ref == "" {
					return nil, myerrors.NewValidationError("列表缺少主表关联列：" + rel.ReferenceKey)
				}
				key := fmt.Sprint(ref)
				if keys[key] != "" {
					return nil, myerrors.NewValidationError("主表关联列不唯一，无法区分明细")
				}
				keys[key] = fmt.Sprintf("D%d", j+1)
				refs = append(refs, ref)
			}
			repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
			if !ok {
				return nil, myerrors.ErrDataPermissionRuntimeFailed
			}
			permission, err := gs.ResolveDataPermission(ctx, t.section.Table, model.DataPermissionOperationExport)
			if err != nil {
				return nil, err
			}
			rows, err = repo.ExportDocumentRows(ctx, t.section.Table, rel.ForeignKey, refs, permission, remaining+1)
			if err != nil {
				return nil, err
			}
		}
		remaining -= len(rows)
		if remaining < 0 {
			return nil, myerrors.NewValidationError("导出超过 5000 行，请缩小查询范围")
		}
		for j, row := range rows {
			values := make([]string, len(t.Fields))
			for k, f := range t.Fields {
				if f.Code != excelKey {
					values[k] = excelText(row[f.Code], f.field)
					continue
				}
				values[k] = fmt.Sprintf("D%d", j+1)
				if i > 0 {
					values[k] = keys[fmt.Sprint(row[rel.ForeignKey])]
					if values[k] == "" {
						return nil, myerrors.NewValidationError("无法匹配明细关联列")
					}
				}
			}
			sheets[i].Rows = append(sheets[i].Rows, sheetio.Row{Values: values})
		}
	}
	return sheetio.Write(sheets)
}

package service

import (
	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"gorm.io/gorm"
)

// A layout-only update never rewrites table options, view SQL or field permissions.
func (s *SysTableService) updateFormLayout(ctx context.Context, id int, edit *request.FormLayoutEdit) error {
	table, err := s.sysTableRepo.GetTableById(ctx, id)
	if err != nil {
		return err
	}
	if table.FormLayout != nil {
		if edit.Layout.Numbering == nil {
			edit.Layout.Numbering = table.FormLayout.Numbering
		}
		if edit.Layout.Flow == nil {
			edit.Layout.Flow = table.FormLayout.Flow
		}
		if edit.Layout.Rules == nil {
			edit.Layout.Rules = table.FormLayout.Rules
		}
		if edit.Layout.ListView == nil {
			edit.Layout.ListView = table.FormLayout.ListView
		}
	}
	if n := edit.Layout.Numbering; n != nil && !n.Enabled && n.FieldID == 0 {
		edit.Layout.Numbering = nil
	}
	if flow := edit.Layout.Flow; flow != nil && !flow.Enabled && flow.FieldID == 0 && len(flow.Actions) == 0 && len(flow.Protections) == 0 && flow.Initial == "" {
		edit.Layout.Flow = nil
	}
	if err := validateFormLayout(edit, metadata.ProjectTable(table), func(childID int) (metadata.TableMetadata, error) {
		child, err := s.sysTableRepo.GetTableById(ctx, childID)
		return metadata.ProjectTable(child), err
	}); err != nil {
		return err
	}
	encoded, err := json.Marshal(edit.Layout)
	if err != nil {
		return err
	}
	err = s.editDesign(ctx, id, "layout", func(tx *gorm.DB) error {
		if err := validateHandlerReferences(tx, &edit.Layout); err != nil {
			return err
		}
		if err := s.sysTableRepo.Update(tx, map[string]any{"form_layout": string(encoded)}, id); err != nil {
			return err
		}
		for _, width := range edit.Widths {
			patch := map[string]any{}
			if width.FormSpan != nil {
				patch["form_span"] = *width.FormSpan
			}
			if width.DetailSpan != nil {
				patch["detail_span"] = *width.DetailSpan
			}
			if err := s.sysTableFieldRepo.Update(tx, patch, width.FieldID); err != nil {
				return err
			}
		}
		return nil
	})
	if err == nil {
		s.metadataRuntime.deleteCachedTable(table)
		s.RefreshCache(id)
	}
	return err
}

func validateFormLayout(edit *request.FormLayoutEdit, table metadata.TableMetadata, child func(int) (metadata.TableMetadata, error)) error {
	layout := &edit.Layout
	if _, err := validateNumbering(layout, table); err != nil {
		return err
	}
	if err := validateListView(layout.ListView, table); err != nil {
		return err
	}
	if layout.Columns < 1 || layout.Columns > 3 || len(layout.Sections) == 0 || len(layout.Sections) > 64 {
		return myerrors.NewValidationError("表单列数应为 1 至 3，分区数应为 1 至 64")
	}
	allowed := make(map[int]bool)
	for _, f := range table.Fields {
		if f.TableID == table.ID && (f.InsertVisible || f.UpdateVisible || f.DetailVisible) {
			allowed[f.ID] = true
		}
	}
	placed := make(map[int]bool)
	for i := range layout.Sections {
		section := &layout.Sections[i]
		section.Title = strings.TrimSpace(section.Title)
		if section.Title == "" || utf8.RuneCountInString(section.Title) > 64 {
			return myerrors.NewValidationError("分区名称不能为空或超过 64 个字符")
		}
		for _, id := range section.FieldIDs {
			if !allowed[id] || placed[id] {
				return myerrors.NewValidationError("分区字段重复或不可用，请检查字段配置")
			}
			placed[id] = true
		}
	}
	resized := make(map[int]bool)
	for _, w := range edit.Widths {
		if !placed[w.FieldID] || resized[w.FieldID] || (w.FormSpan == nil && w.DetailSpan == nil) ||
			(w.FormSpan != nil && *w.FormSpan > 2) || (w.DetailSpan != nil && (*w.DetailSpan > 4 || *w.DetailSpan == 3)) {
			return myerrors.NewValidationError("字段或占宽配置无效")
		}
		resized[w.FieldID] = true
	}
	tabs := map[int]metadata.RelationMetadata{}
	for _, r := range table.Relations {
		if r.TableID == table.ID && r.RelationType == enum.OneToMany && strings.TrimSpace(r.DocumentTab) != "" {
			tabs[r.ID] = r
		}
	}
	children := map[int]metadata.TableMetadata{}
	for _, tab := range layout.Tabs {
		relation, ok := tabs[tab.RelationID]
		if !ok {
			return myerrors.NewValidationError("明细页签重复或不可用，请检查关联配置")
		}
		delete(tabs, tab.RelationID)
		target, err := child(relation.RelatedTableID)
		if err != nil {
			return err
		}
		columns := map[int]bool{}
		children[tab.RelationID] = target
		for _, f := range target.Fields {
			if f.TableID == relation.RelatedTableID && !f.SystemManaged && !f.PrimaryKey && f.Code != relation.ForeignKey &&
				(f.InsertVisible || f.UpdateVisible || f.DetailVisible) {
				columns[f.ID] = true
			}
		}
		for _, id := range tab.FieldIDs {
			if !columns[id] {
				return myerrors.NewValidationError("明细列重复或不可用，请检查子表字段配置")
			}
			delete(columns, id)
		}
	}
	if _, err := validateDocumentFlow(layout.Flow, table, children); err != nil {
		return err
	}
	return validateDocumentRules(layout.Rules, table, children)
}

func validateListView(view *model.ListView, table metadata.TableMetadata) error {
	if view == nil {
		return nil
	}
	available := make(map[string]metadata.FieldMetadata)
	for _, f := range table.Fields {
		if f.TableID == table.ID && f.ListVisible && !f.SystemManaged {
			available[f.Code] = f
		}
	}
	visible := 0
	for i := range view.Columns {
		col := &view.Columns[i]
		field, ok := available[col.Code]
		if !ok {
			return myerrors.NewValidationError("列表列重复或不可用，请刷新字段配置")
		}
		delete(available, col.Code)
		col.Label = strings.TrimSpace(col.Label)
		if utf8.RuneCountInString(col.Label) > 64 || (col.Width != 0 && (col.Width < 80 || col.Width > 640)) {
			return myerrors.NewValidationError("列表标题不能超过 64 字，列宽应为自动或 80 至 640 像素")
		}
		switch col.Align {
		case "", "left", "right", "center":
		default:
			return myerrors.NewValidationError("列表对齐方式无效")
		}
		switch col.Summary {
		case "", "count":
		case "sum":
			switch field.StorageType {
			case enum.IntFieldType, enum.BigIntFieldType, enum.SmallIntFieldType, enum.DecimalFieldType:
			default:
				return myerrors.NewValidationError("只有数值列可以求和")
			}
		default:
			return myerrors.NewValidationError("列表汇总方式无效")
		}
		if !col.Hidden {
			visible++
		}
	}
	// Omitted fields (including newly added ones) follow their field settings.
	if visible == 0 && len(available) == 0 && len(view.Columns) > 0 {
		return myerrors.NewValidationError("至少保留一列默认显示")
	}
	return nil
}

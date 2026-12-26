package service

import (
	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/security"
	"backend/model"
	"backend/repository"
	"context"
	"fmt"
	"maps"

	"gorm.io/gorm"
)

type DocumentSection struct {
	Relation model.SysTableRelation
	Table    model.SysTable
	Changes  request.DocumentChanges
}

// Retain the offending detail index for batch import without exposing row values.
type documentInsertError struct {
	relationID, index int
	error
}

func (e *documentInsertError) Unwrap() error { return e.error }

func (gs *GeneralizationService) ResolveDocumentSection(ctx context.Context, master model.SysTable, relationID int) (DocumentSection, error) {
	for _, relation := range master.TableRelations {
		if relation.Id != relationID || relation.DocumentTab == "" || relation.RelationType != enum.OneToMany {
			continue
		}
		child, err := gs.metadataRuntime.GetTableByID(ctx, relation.RelatedTableId)
		if err != nil {
			return DocumentSection{}, err
		}
		return DocumentSection{Relation: relation, Table: child.QueryModel()}, nil
	}
	return DocumentSection{}, myerrors.NewValidationError("单据明细关系无效，请刷新页面")
}

func (gs *GeneralizationService) ReadDocumentRows(ctx context.Context, section DocumentSection, master map[string]interface{}, forUpdate bool) ([]map[string]interface{}, error) {
	return gs.readDocumentRows(ctx, section, master, forUpdate, 0, -1)
}

const documentPageSize = 10

func (gs *GeneralizationService) ReadDocumentPage(ctx context.Context, section DocumentSection, master map[string]any, page int) ([]map[string]any, error) {
	if page <= 0 || page > int(^uint(0)>>1)/documentPageSize {
		return nil, myerrors.ErrParamInvalid
	}
	return gs.readDocumentRows(ctx, section, master, false, (page-1)*documentPageSize, documentPageSize)
}

func documentVisibleFields(section DocumentSection, forUpdate bool) map[string]bool {
	visible := map[string]bool{"id": true}
	for _, f := range section.Table.TableFields {
		if f.FieldCode == section.Relation.ForeignKey || f.IsPrimaryKey || security.IsManagedMetadataField(f.FieldCode) || security.IsSensitiveFieldName(f.FieldCode) {
			continue
		}
		if forUpdate {
			visible[f.FieldCode] = f.IsUpdateShow
		} else {
			visible[f.FieldCode] = documentDetailVisible(f)
		}
	}
	return visible
}

func (gs *GeneralizationService) ReadDocumentSummary(ctx context.Context, section DocumentSection, master map[string]any) (repository.DocumentSummary, error) {
	var empty repository.DocumentSummary
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return empty, myerrors.ErrDataPermissionRuntimeFailed
	}
	rel := section.Relation
	visible := documentVisibleFields(section, false)
	metric := func(code string) string {
		for _, f := range section.Table.TableFields {
			if f.FieldCode == code && visible[code] && !f.IsPrimaryKey && f.FieldCategory != enum.CalculatedField && f.FieldCategory != enum.VirtualField {
				return code
			}
		}
		return ""
	}
	rel.QuantityField = metric(rel.QuantityField)
	if rel.AmountField != "" {
		// A hidden configured amount must not fall back to price times quantity.
		rel.AmountField, rel.PriceField = metric(rel.AmountField), ""
	} else {
		rel.PriceField = metric(rel.PriceField)
	}
	value := master[rel.ReferenceKey]
	if value == nil || value == "" {
		if rel.QuantityField != "" {
			empty.Quantity = "0"
		}
		if rel.AmountField != "" || (rel.QuantityField != "" && rel.PriceField != "") {
			empty.Amount = "0"
		}
		return empty, nil
	}
	access, err := gs.ResolveDataPermission(ctx, section.Table, model.DataPermissionOperationDetail)
	if err != nil {
		return empty, err
	}
	return repo.DocumentSummary(ctx, section.Table, rel, value, access)
}

func (gs *GeneralizationService) readDocumentRows(ctx context.Context, section DocumentSection, master map[string]any, forUpdate bool, offset, limit int) ([]map[string]any, error) {
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return nil, myerrors.ErrDataPermissionRuntimeFailed
	}
	value := master[section.Relation.ReferenceKey]
	if value == nil || value == "" {
		return []map[string]interface{}{}, nil
	}
	access, err := gs.ResolveDataPermission(ctx, section.Table, model.DataPermissionOperationDetail)
	if err != nil {
		return nil, err
	}
	rows, err := repo.DocumentPage(ctx, section.Table, section.Relation.ForeignKey, value, access, offset, limit)
	if err != nil {
		return nil, err
	}
	visible := documentVisibleFields(section, forUpdate)
	for _, row := range rows {
		maps.DeleteFunc(row, func(k string, _ any) bool { return !visible[k] })
	}
	return rows, nil
}

func (gs *GeneralizationService) SaveDocument(ctx context.Context, table model.SysTable, id int, data map[string]interface{}, sections []DocumentSection) (int, error) {
	return gs.SaveDocumentConfirmed(ctx, table, id, data, sections, false)
}

func (gs *GeneralizationService) SaveDocumentConfirmed(ctx context.Context, table model.SysTable, id int, data map[string]interface{}, sections []DocumentSection, confirmed bool) (int, error) {
	return gs.saveDocument(ctx, table, id, data, sections, confirmed, nil)
}

func (gs *GeneralizationService) saveDocument(ctx context.Context, table model.SysTable, id int, data map[string]interface{}, sections []DocumentSection, confirmed bool, action *documentAction) (int, error) {
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return 0, myerrors.ErrDataPermissionRuntimeFailed
	}
	rules, err := gs.resolveDocumentRules(ctx, table)
	if err != nil {
		return 0, err
	}
	numbering := activeNumbering(table)
	var numberField string
	if numbering != nil {
		numberField, err = validateNumbering(table.FormLayout, metadata.ProjectTable(table))
		if err != nil {
			return 0, err
		}
	}
	flow := activeFlow(table)
	var status string
	if flow != nil {
		status, err = validateDocumentFlow(flow, metadata.ProjectTable(table), nil)
		if err != nil {
			return 0, err
		}
	}
	err = RunInTransaction(ctx, repo.DBWithContext(ctx), func(tx *gorm.DB) error {
		records := repo.WithDocumentDB(tx)
		service := *gs
		service.generalizationRepo, service.permissionRepo = records, records
		var before map[string]any
		if id == 0 {
			if flow != nil || numbering != nil {
				input := make(map[string]any, len(data)+2)
				maps.Copy(input, data)
				data = input
			}
			if flow != nil {
				if value, ok := data[status]; ok && value != flow.Initial {
					return myerrors.NewValidationError("新增单据必须使用初始状态")
				}
				data[status] = flow.Initial
			}
			if numbering != nil {
				number, err := allocateNumber(tx, table, numberField, data[numberField], model.Now())
				if err != nil {
					return err
				}
				data[numberField] = number
			}
			newID, err := service.createRow(ctx, table, data, nil)
			if err != nil {
				return err
			}
			id = newID
		} else {
			operation := model.DataPermissionOperationDetail
			if sections == nil && len(rules.active) == 0 && action == nil {
				operation = model.DataPermissionOperationUpdate
			}
			access, err := service.ResolveDataPermission(ctx, table, operation)
			if err != nil {
				return err
			}
			original, err := records.LockDocumentRow(ctx, table, id, nil, access)
			if err != nil {
				return err
			}
			before = original
			if gs.expectedRevision != "" {
				revision, err := service.DocumentRevision(ctx, table, original, true)
				if err != nil {
					return err
				}
				if revision != gs.expectedRevision {
					return myerrors.WrapApplicationError(nil, myerrors.KindConflict, myerrors.CategoryBusiness, RevisionConflictCode, "单据已被其他人修改，请核对最新内容后重新保存")
				}
			}
			if numbering != nil {
				if value, present := data[numberField]; present && value != original[numberField] {
					return myerrors.NewValidationError("已保存的单据编号不能修改")
				}
			}
			if action != nil {
				if err := service.checkDocumentAction(ctx, action, original, status); err != nil {
					return err
				}
				data = map[string]any{status: action.step.To}
			} else if flow != nil {
				if protectionAt(flow, original[status]).DenyEdit {
					return myerrors.NewValidationError("当前状态禁止编辑整单及明细，请刷新后查看单据")
				}
				if value, ok := data[status]; ok && value != original[status] {
					return myerrors.NewValidationError("请在单据详情中使用流转动作修改状态")
				}
			}
			for _, relation := range table.TableRelations {
				if relation.DocumentTab == "" {
					continue
				}
				key := relation.ReferenceKey
				if v, exists := data[key]; exists && fmt.Sprint(v) != fmt.Sprint(original[key]) {
					return myerrors.NewValidationError("单据关联键不能在编辑时更改")
				}
			}
			if err := service.UpdateWithDataPermission(ctx, table, id, data); err != nil {
				return err
			}
		}
		master, err := records.GetById(ctx, table, id)
		if err != nil {
			return err
		}
		var history documentChanges
		history.record(DocumentSection{Table: table}, id, before, master)
		if action != nil {
			if master[status] != action.step.To || len(history) == 0 {
				return myerrors.NewValidationError("流转状态写入失败，请检查字段配置")
			}
			history[0].Transition = action.step.Name
		}
		for _, section := range sections {
			if err := rules.prepare(ctx, &service, before, master, &section); err != nil {
				return err
			}
			if err := service.saveDocumentSection(ctx, records, section, master, &history); err != nil {
				return err
			}
		}
		if err := rules.validate(ctx, &service, records, master, confirmed); err != nil {
			return err
		}
		return service.appendDocumentHistory(ctx, tx, table.Id, id, before == nil, history)
	})
	if err != nil {
		return 0, err
	}
	return id, nil
}

func (gs *GeneralizationService) saveDocumentSection(ctx context.Context, records repository.DocumentRepository, section DocumentSection, master map[string]interface{}, history *documentChanges) error {
	relation, child, changes := section.Relation, section.Table, section.Changes
	if activeFlow(child) != nil && len(changes.Added)+len(changes.Updated)+len(changes.Deleted) > 0 {
		return myerrors.NewValidationError("明细已启用独立流转，请从该单据入口操作")
	}
	key := master[relation.ReferenceKey]
	if key == nil || key == "" {
		return myerrors.NewValidationError("主表关联字段不能为空")
	}
	linked := map[string]interface{}{relation.ForeignKey: key}
	recordSaved := func(id int, before map[string]any) error {
		after, err := records.GetById(ctx, child, id)
		if err != nil {
			return err
		}
		history.record(section, id, before, after)
		return nil
	}
	for i, row := range changes.Added {
		id, err := gs.createRow(ctx, child, row, linked)
		if err != nil {
			return &documentInsertError{relation.Id, i, err}
		}
		if err := recordSaved(id, nil); err != nil {
			return err
		}
	}
	if len(changes.Updated)+len(changes.Deleted) == 0 {
		return nil
	}
	access, err := gs.ResolveDataPermission(ctx, child, model.DataPermissionOperationDetail)
	if err != nil {
		return err
	}
	seen := make(map[int]bool)
	lock := func(id int) (map[string]any, error) {
		if id <= 0 || seen[id] {
			return nil, myerrors.ErrParamInvalid
		}
		seen[id] = true
		return records.LockDocumentRow(ctx, child, id, linked, access)
	}
	for _, row := range changes.Updated {
		before, err := lock(row.ID)
		if err != nil {
			return err
		}
		data := maps.Clone(row.Data)
		delete(data, relation.ForeignKey)
		if err := gs.UpdateWithDataPermission(ctx, child, row.ID, data); err != nil {
			return err
		}
		if err := recordSaved(row.ID, before); err != nil {
			return err
		}
	}
	for _, id := range changes.Deleted {
		before, err := lock(id)
		if err != nil {
			return err
		}
		if err := gs.DeleteWithDataPermission(ctx, child, id); err != nil {
			return err
		}
		history.record(section, id, before, nil)
	}
	return nil
}

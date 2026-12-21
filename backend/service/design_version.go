package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/audit"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/security"
	"backend/model"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"

	"github.com/jinzhu/copier"
	"gorm.io/gorm"
)

// Local snapshots retain exact identities, unlike portable design packages.
// Only allow-listed options can be written back; no SQL, scripts or grants.
type designSnapshot struct {
	Table     string
	Mode      enum.SysMasterDetailMode
	Form      enum.SysFormOpenMode
	Detail    enum.SysDetailOpenMode
	Layout    *model.FormLayout
	Fields    []versionField
	Relations []versionRelation
}
type fieldIdentity struct {
	Id, TableId                                                     int
	FieldCode                                                       string
	FieldType                                                       enum.SysTableFieldType
	Table                                                           string
	FieldLength, FieldDecimalLength, NumericPrecision, NumericScale int
	IsNull                                                          bool
}
type versionField struct {
	fieldIdentity
	FieldName                                                                  string
	Sequence, FormSpan, DetailSpan                                             uint8
	IsListShow, IsInsertShow, IsUpdateShow, IsInsertReadonly, IsUpdateReadonly bool
	DetailVisible                                                              *bool
	InputType                                                                  enum.SysTableFieldInputType
	LogicalType                                                                enum.SysTableFieldLogicalType
	DisplayFormat                                                              enum.SysTableFieldDisplayFormat
	ListWidth                                                                  *int
	IsQuickSearch, IsAdvancedSearch, IsSort                                    bool
	DictCode, LinkageConfig                                                    *string
}
type relationIdentity struct {
	Id, RelatedTableId              int
	Table, ForeignKey, ReferenceKey string
}
type versionRelation struct {
	relationIdentity
	DocumentTab, QuantityField, PriceField, AmountField string
}

func (f versionField) settings() map[string]any {
	return map[string]any{
		"field_name": f.FieldName, "sequence": f.Sequence, "form_span": f.FormSpan, "detail_span": f.DetailSpan,
		"is_list_show": f.IsListShow, "is_insert_show": f.IsInsertShow, "is_update_show": f.IsUpdateShow,
		"is_insert_readonly": f.IsInsertReadonly, "is_update_readonly": f.IsUpdateReadonly, "detail_visible": f.DetailVisible,
		"input_type": f.InputType, "logical_type": f.LogicalType, "display_format": f.DisplayFormat, "list_width": f.ListWidth,
		"is_quick_search": f.IsQuickSearch, "is_advanced_search": f.IsAdvancedSearch, "is_sort": f.IsSort,
		"dict_code": f.DictCode, "linkage_config": f.LinkageConfig,
	}
}
func (r versionRelation) settings() map[string]any {
	return map[string]any{"document_tab": r.DocumentTab, "quantity_field": r.QuantityField, "price_field": r.PriceField, "amount_field": r.AmountField}
}

type versionState struct {
	designSnapshot
	tables      map[int]model.SysTable
	raw, digest string
}

func versionDigest(value string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(value))) }

func currentDesign(tx *gorm.DB, id int, lock bool) (*versionState, error) {
	var t model.SysTable
	ordered := func(q *gorm.DB) *gorm.DB { return installLock(q, lock).Order("id") }
	query := func() *gorm.DB {
		return installLock(tx, lock).Preload("TableFields", ordered).Preload("TableIndexes.IndexFields").Preload("TableIndexes")
	}
	if err := query().Preload("TableRelations", ordered).First(&t, id).Error; err != nil {
		return nil, err
	}
	state := &versionState{tables: map[int]model.SysTable{id: t}, designSnapshot: designSnapshot{Table: t.TableCode, Mode: t.MasterDetailMode, Form: t.FormOpenMode, Detail: t.DetailOpenMode, Layout: t.FormLayout}}
	var children []int
	for _, rel := range t.TableRelations {
		if rel.State && rel.RelationType == enum.OneToMany && strings.TrimSpace(rel.DocumentTab) != "" {
			children = append(children, rel.RelatedTableId)
		}
	}
	tables := []model.SysTable{t}
	if len(children) > 0 {
		var found []model.SysTable
		if err := query().Where("id IN ? AND id <> ?", children, id).Order("id").Find(&found).Error; err != nil {
			return nil, err
		}
		tables = append(tables, found...)
	}
	for _, table := range tables {
		state.tables[table.Id] = table
		for _, f := range table.TableFields {
			if !f.State || f.IsPrimaryKey || security.IsManagedMetadataField(f.FieldCode) || security.IsSensitiveFieldName(f.FieldCode) || (f.FieldCategory != "" && f.FieldCategory != enum.NormalField) {
				continue
			}
			item := versionField{fieldIdentity: fieldIdentity{
				Id: f.Id, TableId: f.TableId, FieldCode: f.FieldCode, FieldType: f.FieldType, Table: table.TableCode,
				FieldLength: f.FieldLength, FieldDecimalLength: f.FieldDecimalLength, NumericPrecision: f.NumericPrecision, NumericScale: f.NumericScale, IsNull: f.IsNull,
			}}
			if err := copier.Copy(&item, &f); err != nil {
				return nil, err
			}
			state.Fields = append(state.Fields, item)
		}
	}
	for _, r := range t.TableRelations {
		if !r.State || r.RelationType != enum.OneToMany || strings.TrimSpace(r.DocumentTab) == "" {
			continue
		}
		state.Relations = append(state.Relations, versionRelation{relationIdentity{r.Id, r.RelatedTableId, state.tables[r.RelatedTableId].TableCode, r.ForeignKey, r.ReferenceKey}, r.DocumentTab, r.QuantityField, r.PriceField, r.AmountField})
	}
	raw, err := json.Marshal(state.designSnapshot)
	if err != nil {
		return nil, err
	}
	state.raw = string(raw)
	state.digest = versionDigest(state.raw)
	return state, nil
}

func (s *SysTableService) appendVersion(tx *gorm.DB, id int, state *versionState, reason, note string, source int) error {
	var last model.SysDesignVersion
	if err := tx.Select("number", "digest").Where("table_id = ?", id).Order("number DESC").Limit(1).Find(&last).Error; err != nil {
		return err
	}
	if reason != "manual" && last.Digest == state.digest {
		return nil
	}
	key, err := s.installID()
	if err != nil {
		return err
	}
	record := model.SysDesignVersion{Basic: model.Basic{Id: key, State: true}, TableID: id, Number: last.Number + 1, Reason: reason, Note: note, Source: source, Digest: state.digest, Snapshot: state.raw}
	if actor, ok := audit.GetAuditSubject(tx.Statement.Context); ok {
		record.CreateName = &actor.UserName
	}
	return tx.Create(&record).Error
}

// Lock owners in a stable order, including documents sharing a changed detail
// table. The pre-image, edit and resulting versions commit or roll back together.
func (s *SysTableService) trackDesign(tx *gorm.DB, ids []int, reason string, source int, write func() error) error {
	var parents []int
	if err := tx.Model(&model.SysTableRelation{}).Where("related_table_id IN ? AND relation_type = ? AND document_tab <> '' AND state = ?", ids, enum.OneToMany, true).Pluck("table_id", &parents).Error; err != nil {
		return err
	}
	root := ids[0]
	ids = append(slices.Clone(ids), parents...)
	slices.Sort(ids)
	var locked []int
	if err := installLock(tx, true).Model(&model.SysTable{}).Where("id IN ?", ids).Order("id").Pluck("id", &locked).Error; err != nil {
		return err
	}
	before := map[int]*versionState{}
	for _, id := range locked {
		state, err := currentDesign(tx, id, false)
		if err != nil {
			return err
		}
		before[id] = state
	}
	if err := write(); err != nil {
		return err
	}
	for _, id := range locked {
		after, err := currentDesign(tx, id, false)
		if err != nil {
			return err
		}
		if before[id].digest == after.digest {
			continue
		}
		if err = s.appendVersion(tx, id, before[id], "baseline", "", 0); err != nil {
			return err
		}
		kind, from := reason, source
		if id != root {
			kind, from = "related", 0
		}
		if err = s.appendVersion(tx, id, after, kind, "", from); err != nil {
			return err
		}
	}
	return nil
}

func (s *SysTableService) editDesign(ctx context.Context, id int, reason string, write func(*gorm.DB) error) error {
	return RunInTransaction(ctx, s.sysTableRepo.DBWithContext(ctx), func(tx *gorm.DB) error {
		return s.trackDesign(tx, []int{id}, reason, 0, func() error { return write(tx) })
	})
}

type DesignVersionList struct {
	Versions []model.SysDesignVersion `json:"versions"`
	Active   int                      `json:"active"`
	More     bool                     `json:"more"`
}

func (s *SysTableService) DesignVersions(ctx context.Context, id, before int) (DesignVersionList, error) {
	var result DesignVersionList
	if id <= 0 || before < 0 {
		return result, myerrors.ErrParamInvalid
	}
	tx := s.sysTableRepo.DBWithContext(ctx)
	state, err := currentDesign(tx, id, false)
	if err != nil {
		return result, err
	}
	query := tx.Omit("snapshot").Where("table_id = ?", id)
	if before > 0 {
		query = query.Where("number < ?", before)
	}
	const page = 40
	if err := query.Order("number DESC").Limit(page + 1).Find(&result.Versions).Error; err != nil {
		return result, err
	}
	if len(result.Versions) > page {
		result.More = true
		result.Versions = result.Versions[:page]
	}
	if before == 0 && len(result.Versions) > 0 && result.Versions[0].Digest == state.digest {
		result.Active = result.Versions[0].Number
	}
	return result, nil
}

func storedDesign(tx *gorm.DB, id, number int) (*versionState, error) {
	var r model.SysDesignVersion
	if err := tx.Where("table_id = ? AND number = ?", id, number).First(&r).Error; err != nil {
		return nil, err
	}
	state := &versionState{raw: r.Snapshot, digest: r.Digest}
	if versionDigest(r.Snapshot) != r.Digest || json.Unmarshal([]byte(r.Snapshot), &state.designSnapshot) != nil {
		return nil, myerrors.NewValidationError("版本快照校验失败")
	}
	return state, nil
}

func (a designSnapshot) compatible(b designSnapshot) bool {
	if a.Table != b.Table || len(a.Fields) != len(b.Fields) || len(a.Relations) != len(b.Relations) {
		return false
	}
	for i, f := range a.Fields {
		if f.fieldIdentity != b.Fields[i].fieldIdentity {
			return false
		}
	}
	for i, r := range a.Relations {
		if r.relationIdentity != b.Relations[i].relationIdentity {
			return false
		}
	}
	return true
}

func (s *SysTableService) SaveDesignVersion(ctx context.Context, id int, edit request.DesignVersionEdit) error {
	edit.Note = strings.TrimSpace(edit.Note)
	if id <= 0 || (edit.Mode != "manual" && edit.Mode != "restore") || (edit.Mode == "manual" && !validLabel(edit.Note, 120)) || (edit.Mode == "restore" && (edit.Number < 1 || edit.Revision == "")) {
		return myerrors.ErrParamInvalid
	}
	var ids []int
	err := RunInTransaction(ctx, s.sysTableRepo.DBWithContext(ctx), func(tx *gorm.DB) error {
		live, err := currentDesign(tx, id, true)
		if err != nil {
			return err
		}
		if edit.Mode == "manual" {
			return s.appendVersion(tx, id, live, "manual", edit.Note, 0)
		}
		target, err := storedDesign(tx, id, edit.Number)
		if err != nil {
			return err
		}
		if edit.Revision != versionDigest(live.digest+target.digest) {
			return myerrors.NewValidationError("当前配置已变更，请刷新并重新对比")
		}
		if !live.compatible(target.designSnapshot) {
			return myerrors.NewValidationError("字段或主子表结构已变化，不能直接恢复")
		}
		if live.digest == target.digest {
			return nil
		}
		ids = []int{id}
		for child := range live.tables {
			if child != id {
				ids = append(ids, child)
			}
		}
		return s.trackDesign(tx, ids, "restore", edit.Number, func() error {
			return restoreDesign(tx, id, live, target)
		})
	})
	if err == nil {
		for _, key := range ids {
			s.RefreshCache(key)
		}
	}
	return err
}

func restoreDesign(tx *gorm.DB, id int, live, target *versionState) error {
	if err := validateHandlerReferences(tx, target.Layout); err != nil {
		return err
	}
	var layout any
	if target.Layout != nil {
		data, err := json.Marshal(target.Layout)
		if err != nil {
			return err
		}
		layout = string(data)
	}
	if err := tx.Model(&model.SysTable{}).Where("id = ?", id).Updates(map[string]any{
		"form_layout": layout, "master_detail_mode": target.Mode, "form_open_mode": target.Form, "detail_open_mode": target.Detail,
	}).Error; err != nil {
		return err
	}
	for i, f := range target.Fields {
		if reflect.DeepEqual(f, live.Fields[i]) {
			continue
		}
		if err := tx.Model(&model.SysTableField{}).Where("id = ? AND table_id = ?", f.Id, f.TableId).Updates(f.settings()).Error; err != nil {
			return err
		}
	}
	for i, r := range target.Relations {
		if r == live.Relations[i] {
			continue
		}
		if err := tx.Model(&model.SysTableRelation{}).Where("id = ? AND table_id = ?", r.Id, id).Updates(r.settings()).Error; err != nil {
			return err
		}
	}
	// Validate the fully reconstructed state before commit, including settings
	// that may now depend on a changed dictionary, lookup or field type.
	saved, err := currentDesign(tx, id, false)
	if err != nil {
		return err
	}
	if saved.digest != target.digest {
		return myerrors.NewValidationError("恢复后的配置与目标版本不一致")
	}
	for i, f := range saved.Fields {
		if reflect.DeepEqual(f, live.Fields[i]) {
			continue
		}
		t := saved.tables[f.TableId]
		field := tableFieldByCode(t.TableFields)[f.FieldCode]
		if err := validateMetadataFieldDefinition(&field, int(f.Sequence)); err != nil {
			return err
		}
		if f.DictCode != nil && *f.DictCode != "" {
			var n int64
			if err := tx.Model(&model.SysDict{}).Where("dict_code = ? AND state = ?", *f.DictCode, true).Count(&n).Error; err != nil {
				return err
			}
			if n != 1 {
				return myerrors.NewValidationError("字典不可用：" + *f.DictCode)
			}
		}
		if f.LinkageConfig != nil {
			_, err := normalizeTableFieldLinkageConfig(*f.LinkageConfig, t, f.FieldCode, func(cfg tableFieldLinkageConfig) (model.SysTable, error) {
				var related model.SysTable
				err := tx.Preload("TableFields").Where("table_code = ? AND state = ?", cfg.TableCode, true).First(&related).Error
				if err == nil && !metadata.StorageTypesCompatible(f.FieldType, tableFieldByCode(related.TableFields)[cfg.ValueKey].FieldType) {
					err = myerrors.NewValidationError("联动字段类型不兼容：" + f.FieldCode)
				}
				return related, err
			})
			if err != nil {
				return err
			}
		}
	}
	for _, r := range saved.Relations {
		if err := validateRelationFields(saved.tables[id], saved.tables[r.RelatedTableId], r.ReferenceKey, r.ForeignKey, enum.OneToMany, r.DocumentTab, r.QuantityField, r.PriceField, r.AmountField); err != nil {
			return err
		}
	}
	if saved.Layout == nil {
		return nil
	}
	return validateFormLayout(&request.FormLayoutEdit{Layout: *saved.Layout}, metadata.ProjectTable(saved.tables[id]), func(childID int) (metadata.TableMetadata, error) {
		return metadata.ProjectTable(saved.tables[childID]), nil
	})
}

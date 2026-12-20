/**
 * @Author: Nan
 * @Date: 2024/7/20 下午3:34
 */

package impl

import (
	"backend/internal/audit"
	"backend/internal/database"
	"backend/model"
	"context"

	"gorm.io/gorm"
)

type SysTableFieldRepositoryImpl struct {
	db *gorm.DB
	*BasicRepositoryImpl[model.SysTableField]
}

func NewSysTableFieldRepositoryImpl(PrimaryDB *database.PrimaryDB) *SysTableFieldRepositoryImpl {
	return &SysTableFieldRepositoryImpl{
		PrimaryDB.DB,
		NewBasicRepositoryImpl(PrimaryDB.DB, &model.SysTableField{}),
	}
}

func (s *SysTableFieldRepositoryImpl) Create(tx *gorm.DB, entity interface{}) error {
	tableName := tableNameForModel(tx, &model.SysTableField{})
	switch fields := entity.(type) {
	case *model.SysTableField:
		return tx.Table(tableName).Create(sysTableFieldCreateMap(tx, fields)).Error
	case *[]model.SysTableField:
		rows := make([]map[string]interface{}, 0, len(*fields))
		for i := range *fields {
			rows = append(rows, sysTableFieldCreateMap(tx, &(*fields)[i]))
		}
		return tx.Table(tableName).Create(rows).Error
	case []model.SysTableField:
		rows := make([]map[string]interface{}, 0, len(fields))
		for i := range fields {
			rows = append(rows, sysTableFieldCreateMap(tx, &fields[i]))
		}
		return tx.Table(tableName).Create(rows).Error
	default:
		return tx.Model(&model.SysTableField{}).Create(entity).Error
	}
}

func (s *SysTableFieldRepositoryImpl) GetTableFieldsByTableId(ctx context.Context, id int) ([]model.SysTableField, error) {
	var items []model.SysTableField
	err := s.db.WithContext(ctx).Where("table_id = ?", id).Order("sequence, field_code").Find(&items).Error
	return items, err
}

func (s *SysTableFieldRepositoryImpl) FindMetadataSecurityField(db *gorm.DB, id int) (model.SysTableField, error) {
	if db == nil {
		db = s.db
	}
	var field model.SysTableField
	err := db.Select(
		"id", "state", "gmt_delete", "table_id", "field_code", "field_type", "input_type",
		"field_category", "expression", "is_primary_key", "is_advanced_search",
	).Unscoped().Where("id = ?", id).First(&field).Error
	return field, err
}

func sysTableFieldCreateMap(tx *gorm.DB, field *model.SysTableField) map[string]interface{} {
	now := model.Now()
	gmtCreate := field.GmtCreate
	if gmtCreate.IsZero() {
		gmtCreate = model.CustomTime(now)
	}
	gmtModify := field.GmtModify
	if gmtModify.IsZero() {
		gmtModify = model.CustomTime(now)
	}
	row := map[string]interface{}{
		"id":                   field.Id,
		"gmt_create":           gmtCreate,
		"gmt_modify":           gmtModify,
		"state":                true,
		"table_id":             field.TableId,
		"field_name":           field.FieldName,
		"field_code":           field.FieldCode,
		"field_type":           field.FieldType,
		"field_length":         field.FieldLength,
		"field_decimal_length": field.FieldDecimalLength,
		"numeric_precision":    field.NumericPrecision,
		"numeric_scale":        field.NumericScale,
		"logical_type":         field.LogicalType,
		"display_format":       field.DisplayFormat,
		"list_width":           field.ListWidth,
		"input_type":           field.InputType,
		"form_span":            field.FormSpan,
		"detail_span":          field.DetailSpan,
		"default_value":        field.DefaultValue,
		"dict_code":            field.DictCode,
		"is_primary_key":       field.IsPrimaryKey,
		"is_index":             field.IsIndex,
		"is_quick_search":      field.IsQuickSearch,
		"is_advanced_search":   field.IsAdvancedSearch,
		"is_sort":              field.IsSort,
		"is_null":              field.IsNull,
		"is_list_show":         field.IsListShow,
		"is_insert_show":       field.IsInsertShow,
		"is_update_show":       field.IsUpdateShow,
		"detail_visible":       field.DetailVisible,
		"is_insert_readonly":   field.IsInsertReadonly,
		"is_update_readonly":   field.IsUpdateReadonly,
		"sequence":             field.Sequence,
		"original_field_id":    field.OriginalFieldId,
		"binding":              field.Binding,
		"field_category":       field.FieldCategory,
		"expression":           field.Expression,
		"tag":                  field.Tag,
		"linkage_config":       field.LinkageConfig,
	}
	if field.State {
		row["state"] = field.State
	}
	if field.CreateUser != nil {
		row["create_user"] = field.CreateUser
	}
	if field.ModifyUser != nil {
		row["modify_user"] = field.ModifyUser
	}
	if subject, ok := audit.GetAuditSubject(tx.Statement.Context); ok {
		row["create_user"] = subject.UserID
	}
	return row
}

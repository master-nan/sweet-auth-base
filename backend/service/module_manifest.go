package service

import (
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/migration"
	"backend/internal/security"
	"backend/model"
	"context"
	"encoding/json"
	"slices"
	"strings"

	"gorm.io/gorm"
)

const installFormat = "sweet.install/1"

// Structural packages are opt-in. Never serialize a SysTable or a raw GORM
// definition: IDs, scripts, SQL, arbitrary tags and grants are environment-local.
type ModuleManifest struct {
	Format string         `json:"format"`
	Design DesignPackage  `json:"design"`
	Tables []installTable `json:"tables"`
}

type installTable struct {
	Code   string                   `json:"table_code"`
	Name   string                   `json:"table_name"`
	Mode   enum.SysMasterDetailMode `json:"master_detail_mode"`
	Form   enum.SysFormOpenMode     `json:"form_open_mode"`
	Detail enum.SysDetailOpenMode   `json:"detail_open_mode"`
	Fields []installField           `json:"fields"`
}

type installField struct {
	Code           string                          `json:"code"`
	Name           string                          `json:"name"`
	Type           enum.SysTableFieldType          `json:"type"`
	Input          enum.SysTableFieldInputType     `json:"input"`
	Length         int                             `json:"length"`
	Decimals       int                             `json:"decimals"`
	Precision      int                             `json:"precision"`
	Scale          int                             `json:"scale"`
	Logical        enum.SysTableFieldLogicalType   `json:"logical"`
	Format         enum.SysTableFieldDisplayFormat `json:"display_format"`
	Width          *int                            `json:"list_width"`
	Span           designWidth                     `json:"span"`
	Nullable       bool                            `json:"nullable"`
	Default        *string                         `json:"default"`
	Dict           *string                         `json:"dictionary"`
	Link           *tableFieldLinkageConfig        `json:"linkage"`
	Quick          bool                            `json:"quick"`
	Advanced       bool                            `json:"advanced"`
	Sort           bool                            `json:"sort"`
	List           bool                            `json:"list"`
	Insert         bool                            `json:"insert"`
	Update         bool                            `json:"update"`
	InsertReadonly bool                            `json:"insert_readonly"`
	UpdateReadonly bool                            `json:"update_readonly"`
	Detail         *bool                           `json:"detail"`
	Sequence       uint8                           `json:"sequence"`
}

func installableCode(code string) bool {
	return validMetadataIdentifier(code) && len(code) <= 63 && code == strings.ToLower(code) && !isProtectedTable(code) &&
		!strings.HasPrefix(code, "pg_") && code != migration.LedgerTable && !slices.Contains(migration.ManagedTables(), code)
}

func describeInstallTable(t model.SysTable) (installTable, error) {
	spec := installTable{Code: t.TableCode, Name: t.TableName, Mode: t.MasterDetailMode, Form: t.FormOpenMode, Detail: t.DetailOpenMode}
	if !installableCode(t.TableCode) || !t.State || t.TableType != enum.System || t.SQL != "" {
		return spec, myerrors.NewValidationError("只能初始化启用的普通业务表：" + t.TableCode)
	}
	if len(t.TableIndexes) > 0 {
		return spec, myerrors.NewValidationError("含自定义索引，请在目标环境手工建表后使用业务模块包：" + t.TableCode)
	}
	for _, f := range t.TableFields {
		if security.IsManagedMetadataField(f.FieldCode) {
			continue
		}
		if !f.State || f.IsPrimaryKey || security.IsSensitiveFieldName(f.FieldCode) || (f.FieldCategory != "" && f.FieldCategory != enum.NormalField) || f.Expression != nil && *f.Expression != "" {
			return spec, myerrors.NewValidationError("包含不可迁移的字段：" + t.TableCode + "." + f.FieldCode)
		}
		var env tableFieldLinkageEnvelope
		if f.LinkageConfig != nil && *f.LinkageConfig != "" {
			if err := json.Unmarshal([]byte(*f.LinkageConfig), &env); err != nil {
				return spec, myerrors.NewValidationError("联动配置无效：" + f.FieldCode)
			}
		}
		// Older numeric columns may only carry precision/scale and a legacy scale.
		if f.FieldType == enum.DecimalFieldType && f.NumericPrecision > 0 && f.FieldLength == 0 {
			f.FieldLength = f.NumericPrecision
		}
		if f.LogicalType == enum.LogicalTypePlain && env.Linkage != nil && env.Linkage.Enabled && f.FieldType == enum.BigIntFieldType {
			f.LogicalType = enum.LogicalTypeRelation
		}
		spec.Fields = append(spec.Fields, installField{
			Code: f.FieldCode, Name: f.FieldName, Type: f.FieldType, Input: f.InputType,
			Length: f.FieldLength, Decimals: f.FieldDecimalLength, Precision: f.NumericPrecision, Scale: f.NumericScale,
			Logical: f.LogicalType, Format: f.DisplayFormat, Width: f.ListWidth, Span: designWidth{f.FormSpan, f.DetailSpan},
			Nullable: f.IsNull, Default: f.DefaultValue, Dict: f.DictCode, Link: env.Linkage,
			Quick: f.IsQuickSearch, Advanced: f.IsAdvancedSearch, Sort: f.IsSort, List: f.IsListShow,
			Insert: f.IsInsertShow, Update: f.IsUpdateShow, Detail: f.DetailVisible,
			InsertReadonly: f.IsInsertReadonly, UpdateReadonly: f.IsUpdateReadonly, Sequence: f.Sequence,
		})
	}
	slices.SortFunc(spec.Fields, func(a, b installField) int { return strings.Compare(a.Code, b.Code) })
	return spec, nil
}

func (f installField) definition() (model.SysTableField, error) {
	column := model.SysTableField{
		Basic: model.Basic{State: true}, FieldCode: f.Code, FieldName: f.Name, FieldType: f.Type, InputType: f.Input,
		FieldLength: f.Length, FieldDecimalLength: f.Decimals, NumericPrecision: f.Precision, NumericScale: f.Scale,
		LogicalType: f.Logical, DisplayFormat: f.Format, ListWidth: f.Width, FormSpan: f.Span.Form, DetailSpan: f.Span.Detail,
		IsNull: f.Nullable, DefaultValue: f.Default, DictCode: f.Dict, FieldCategory: enum.NormalField,
		IsQuickSearch: f.Quick, IsAdvancedSearch: f.Advanced, IsSort: f.Sort, IsListShow: f.List,
		IsInsertShow: f.Insert, IsUpdateShow: f.Update, DetailVisible: f.Detail,
		IsInsertReadonly: f.InsertReadonly, IsUpdateReadonly: f.UpdateReadonly, Sequence: f.Sequence,
	}
	if !validMetadataIdentifier(f.Code) || len(f.Code) > 63 || security.IsManagedMetadataField(f.Code) || security.IsSensitiveFieldName(f.Code) ||
		!validLabel(f.Name, 128) || f.Span.Form > 2 || f.Span.Detail == 3 || f.Span.Detail > 4 || f.Default != nil && len(*f.Default) > 128 {
		return column, myerrors.NewValidationError("初始化字段无效：" + f.Code)
	}
	if f.Code == "state" && (f.Type != enum.BooleanFieldType || f.Nullable || f.Link != nil) {
		return column, myerrors.NewValidationError("不能变更基础状态列结构")
	}
	if f.Link != nil {
		raw, err := json.Marshal(tableFieldLinkageEnvelope{Linkage: f.Link})
		if err != nil {
			return column, err
		}
		column.LinkageConfig = optionalMetadataString(string(raw))
	}
	err := validateMetadataFieldDefinition(&column, int(f.Sequence))
	return column, err
}

func (s *SysTableService) ExportInstallation(ctx context.Context, id int) (ModuleManifest, error) {
	var manifest ModuleManifest
	err := RunInTransaction(ctx, s.sysTableRepo.DBWithContext(ctx), func(tx *gorm.DB) error {
		d, err := readDesign(tx, id, false, "module")
		if err != nil {
			return err
		}
		for _, menu := range d.menus {
			if !menu.State || menu.IsHidden || menu.Name != lowCodeMenuName(d.master.Code) {
				return myerrors.NewValidationError("初始化包只支持已启用、可见的标准低代码菜单")
			}
		}
		manifest = ModuleManifest{Format: installFormat, Design: d.packageData}
		queue := []string{manifest.Design.Table}
		for _, rel := range manifest.Design.Relations {
			queue = append(queue, rel.Table)
		}
		seen := map[string]bool{}
		for len(queue) > 0 {
			code := queue[0]
			queue = queue[1:]
			if seen[code] {
				continue
			}
			if len(seen) >= 32 || !installableCode(code) {
				return myerrors.NewValidationError("依赖表不支持初始化或数量超过 32：" + code)
			}
			seen[code] = true
			var table model.SysTable
			if err := tx.Preload("TableFields").Preload("TableIndexes").Where("table_code = ?", code).First(&table).Error; err != nil {
				return err
			}
			spec, err := describeInstallTable(table)
			if err != nil {
				return err
			}
			manifest.Tables = append(manifest.Tables, spec)
			for _, f := range spec.Fields {
				if f.Link != nil && f.Link.Enabled {
					queue = append(queue, f.Link.TableCode)
				}
			}
		}
		return manifest.validate()
	})
	return manifest, err
}

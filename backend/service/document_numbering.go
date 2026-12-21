package service

import (
	"fmt"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"backend/repository/util"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

var numberDates = map[string]string{"none": "", "year": "2006", "month": "200601", "day": "20060102"}

func validateNumbering(layout *model.FormLayout, table metadata.TableMetadata) (string, error) {
	if layout == nil || layout.Numbering == nil {
		return "", nil
	}
	n := layout.Numbering
	if !n.Enabled && n.FieldID == 0 {
		return "", nil
	}
	f := ruleField(table, n.FieldID)
	hasID := false
	for _, field := range table.Fields {
		if field.Code == "id" {
			hasID = true
			break
		}
	}
	if !hasID || table.TableType == enum.View || isProtectedTable(table.Code) || f.ID == 0 || !f.InsertVisible || f.InsertReadonly ||
		f.StorageType != enum.VarcharFieldType || f.UIComponent != enum.InputType || f.Relation != nil ||
		(f.Category != "" && f.Category != enum.NormalField) || (f.DefaultValue != nil && *f.DefaultValue != "") {
		return "", myerrors.NewValidationError("单据编号需要带 ID 的业务表，请选择新增可写、无默认值的普通文本字段")
	}
	if layout.Flow != nil && layout.Flow.FieldID == n.FieldID {
		return "", myerrors.NewValidationError("单据编号与流转状态不能使用同一个字段")
	}
	if utf8.RuneCountInString(n.Prefix) > 24 || strings.TrimSpace(n.Prefix) != n.Prefix || strings.IndexFunc(n.Prefix, unicode.IsControl) >= 0 {
		return "", myerrors.NewValidationError("编号前缀不能超过 24 个字符或包含控制字符、首尾空格")
	}
	date, ok := numberDates[n.DateFormat]
	period, valid := numberDates[n.Reset]
	if !ok || !valid || len(period) > len(date) || n.Digits < 2 || n.Digits > 9 {
		return "", myerrors.NewValidationError("请选择有效的编号日期与重置周期，流水位数须为 2 至 9 位")
	}
	if f.Length > 0 && utf8.RuneCountInString(n.Prefix)+len(date)+n.Digits > f.Length {
		return "", myerrors.NewValidationError("生成的单据编号将超出字段长度")
	}
	return f.Code, nil
}

func activeNumbering(t model.SysTable) *model.DocumentNumbering {
	if t.FormLayout == nil || t.FormLayout.Numbering == nil || !t.FormLayout.Numbering.Enabled {
		return nil
	}
	return t.FormLayout.Numbering
}

// Serialize both manual and generated numbers within the same series. Unlike
// nextval, a counter update rolls back on preview, failed validation or a bad line.
func allocateNumber(tx *gorm.DB, table model.SysTable, field string, raw any, now time.Time) (string, error) {
	n := table.FormLayout.Numbering
	manual := ""
	if !isEmptyValue(raw, true) {
		value, ok := raw.(string)
		if !ok || !n.AllowManual {
			return "", myerrors.NewValidationError("单据编号由系统生成，请留空")
		}
		manual = strings.TrimSpace(value)
	}
	local := now.In(model.AppLocation())
	period := local.Format(numberDates[n.Reset])
	series := model.SysDocumentSequence{TableID: table.Id, FieldID: n.FieldID, Period: period}
	if err := tx.Clauses(clause.OnConflict{DoNothing: true}).Create(&series).Error; err != nil {
		return "", err
	}
	counter := tx.Model(&model.SysDocumentSequence{}).Where("table_id = ? AND field_id = ? AND period = ?", table.Id, n.FieldID, period)
	if err := counter.Session(&gorm.Session{}).Clauses(clause.Locking{Strength: "UPDATE"}).Take(&series).Error; err != nil {
		return "", err
	}

	// Include soft-deleted rows, as a regular unique index does. Probe in
	// blocks only on collisions to skip large runs of imported numbers.
	prefix := n.Prefix + local.Format(numberDates[n.DateFormat])
	limit := int64(1)
	for range n.Digits {
		limit *= 10
	}
	for size := int64(1); ; size = 128 {
		var candidates []string
		if manual != "" {
			candidates = []string{manual}
		} else {
			for i := series.LastValue + 1; i < limit && i <= series.LastValue+size; i++ {
				candidates = append(candidates, fmt.Sprintf("%s%0*d", prefix, n.Digits, i))
			}
		}
		if len(candidates) == 0 {
			return "", myerrors.NewValidationError("当前周期的单据编号已用完，请增加流水位数")
		}
		var used []string
		if err := tx.Table(table.TableCode).Where(util.QuoteIdentifier(field)+" IN ?", candidates).Pluck(field, &used).Error; err != nil {
			return "", err
		}
		occupied := map[string]bool{}
		for _, value := range used {
			occupied[value] = true
		}
		if manual != "" {
			if len(used) > 0 {
				label := field
				for _, f := range table.TableFields {
					if f.FieldCode == field && f.FieldName != "" {
						label = f.FieldName
						break
					}
				}
				return "", &uniqueViolation{myerrors.NewValidationError(label + "已存在，请更换编号或留空自动生成"), label}
			}
			return manual, nil
		}
		for _, candidate := range candidates {
			series.LastValue++
			if occupied[candidate] {
				continue
			}
			if err := counter.Update("last_value", series.LastValue).Error; err != nil {
				return "", err
			}
			return candidate, nil
		}
	}
}

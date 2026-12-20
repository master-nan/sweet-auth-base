package service

import (
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/security"
	"backend/model"
	"slices"
	"strings"
	"unicode/utf8"
)

func ruleField(table metadata.TableMetadata, id int) metadata.FieldMetadata {
	for _, f := range table.Fields {
		if f.ID == id && f.TableID == table.ID && !f.PrimaryKey && !f.SystemManaged && !security.IsSensitiveFieldName(f.Code) {
			return f
		}
	}
	return metadata.FieldMetadata{}
}

func validRuleMetric(r metadata.RelationMetadata, child metadata.TableMetadata, metric string) bool {
	numeric := func(code string) bool {
		for _, f := range child.Fields {
			if code != "" && f.Code == code && f.Code != r.ForeignKey && !security.IsSensitiveFieldName(code) && !f.SystemManaged && !f.PrimaryKey && f.InsertVisible && f.UpdateVisible {
				switch f.StorageType {
				case enum.IntFieldType, enum.BigIntFieldType, enum.SmallIntFieldType, enum.DecimalFieldType:
					return true
				}
			}
		}
		return false
	}
	if metric == "quantity" {
		return numeric(r.QuantityField)
	}
	if metric != "amount" {
		return false
	}
	if r.AmountField != "" {
		return numeric(r.AmountField)
	}
	return numeric(r.QuantityField) && numeric(r.PriceField)
}

func validateDocumentRules(rules []model.DocumentRule, table metadata.TableMetadata, children map[int]metadata.TableMetadata) error {
	if len(rules) > 64 {
		return myerrors.NewValidationError("单据规则不能超过 64 条")
	}
	relations := map[int]metadata.RelationMetadata{}
	for _, r := range table.Relations {
		if r.RelationType == enum.OneToMany && r.DocumentTab != "" && r.TableID == table.ID && children[r.ID].ID == r.RelatedTableID {
			relations[r.ID] = r
		}
	}
	names := map[string]bool{}
	fills := map[[2]int]bool{}
	for _, r := range rules {
		name := strings.TrimSpace(r.Name)
		if name == "" || names[name] || utf8.RuneCountInString(name) > 64 {
			return myerrors.NewValidationError("单据规则名称不能为空、重复或超过 64 个字符")
		}
		names[name] = true
		invalid := func(reason string) error { return myerrors.NewValidationError(name + "：" + reason) }
		switch r.Kind {
		case "calculate", "validate":
			if r.LeftID == r.RightID || !validRuleMetric(relations[r.LeftID], children[r.LeftID], r.Metric) || !validRuleMetric(relations[r.RightID], children[r.RightID], r.Metric) {
				return invalid("请选择两个有效且不同的同类子表合计")
			}
			if r.Kind == "validate" {
				if (r.Operation != "block" && r.Operation != "warn") || strings.TrimSpace(r.Message) == "" || utf8.RuneCountInString(r.Message) > 160 {
					return invalid("请选择校验方式并填写提示信息")
				}
				continue
			}
			if (r.Operation != "add" && r.Operation != "subtract") || (r.Position != "header" && r.Position != "footer") || r.Precision < 0 || r.Precision > 6 || len(r.Scenes) == 0 || len(r.Scenes) > 3 {
				return invalid("计算方式、精度或显示场景无效")
			}
			for _, scene := range r.Scenes {
				if !slices.Contains([]string{"insert", "update", "detail"}, scene) {
					return invalid("显示场景无效")
				}
			}
		case "fill", "lock":
			source := ruleField(table, r.SourceID)
			rel, ok := relations[r.RelationID]
			if !ok || !source.InsertVisible || !source.UpdateVisible {
				return invalid("请选择新增和编辑可见的主表字段及有效子表")
			}
			target := ruleField(children[r.RelationID], r.FieldID)
			if r.Kind == "lock" {
				if strings.TrimSpace(r.Match) == "" || utf8.RuneCountInString(r.Match) > 128 {
					return invalid("请填写触发只读的字段值")
				}
				if r.FieldID == 0 {
					continue
				}
				if !target.UpdateVisible || target.Code == rel.ForeignKey {
					return invalid("锁定列不可用")
				}
				continue
			}
			if !target.InsertVisible || target.InsertReadonly || target.Code == rel.ForeignKey || target.Relation != nil ||
				(target.StorageType != enum.VarcharFieldType && target.StorageType != enum.TextFieldType) {
				return invalid("带入目标必须是新增可编辑的文本列")
			}
			if source.Relation == nil && source.StorageType != enum.VarcharFieldType && source.StorageType != enum.TextFieldType {
				return invalid("带入来源必须是文本或关联字段")
			}
			key := [2]int{r.RelationID, r.FieldID}
			if r.Enabled && fills[key] {
				return invalid("不能重复给同一列带值")
			}
			if r.Enabled {
				fills[key] = true
			}
		default:
			return invalid("未知规则类型")
		}
	}
	return nil
}

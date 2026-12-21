package service

import (
	"backend/dto/request"
	"backend/dto/response"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"backend/repository"
	"context"
	"fmt"
	"maps"
	"math/big"
	"strings"
)

type documentRules struct {
	active   []model.DocumentRule
	master   metadata.TableMetadata
	targets  map[int]DocumentSection
	children map[int]metadata.TableMetadata
}

// A standalone child write must not bypass a parent lock or a cross-tab check.
// Ordinary relations and display-only formulas keep the original CRUD behavior.
func (s *MetadataRuntimeService) CheckDocumentOwner(ctx context.Context, childID, ownerID int) error {
	var links []model.SysTableRelation
	if err := s.tables.DBWithContext(ctx).Select("id, table_id").Where("related_table_id = ? AND table_id <> ? AND state = ? AND document_tab <> ''", childID, ownerID, true).Find(&links).Error; err != nil {
		return err
	}
	for _, link := range links {
		t, err := s.configTableByID(ctx, link.TableId)
		if err != nil {
			return err
		}
		if !t.State || t.FormLayout == nil {
			continue
		}
		if flow := activeFlow(t); flow != nil {
			for _, p := range flow.Protections {
				if p.DenyEdit {
					return myerrors.NewValidationError("明细受单据状态保护，请从主表整单保存")
				}
			}
			for _, action := range flow.Actions {
				if action.RequireID == link.Id {
					return myerrors.NewValidationError("明细受单据流转约束，请从主表整单保存")
				}
			}
		}
		for _, r := range t.FormLayout.Rules {
			if r.Enabled && ((r.Kind == "lock" && r.RelationID == link.Id) || (r.Kind == "validate" && (r.LeftID == link.Id || r.RightID == link.Id))) {
				return myerrors.NewValidationError("明细受单据规则约束，请从主表整单保存")
			}
		}
	}
	return nil
}

func (gs *GeneralizationService) CheckDocumentOwner(ctx context.Context, childID, ownerID int) error {
	if reader, ok := gs.metadataRuntime.(interface {
		CheckDocumentOwner(context.Context, int, int) error
	}); ok {
		return reader.CheckDocumentOwner(ctx, childID, ownerID)
	}
	return nil
}

func (gs *GeneralizationService) resolveDocumentRules(ctx context.Context, table model.SysTable) (documentRules, error) {
	var set documentRules
	if table.FormLayout == nil || len(table.FormLayout.Rules) == 0 {
		return set, nil
	}
	set.master = metadata.ProjectTable(table)
	set.children = map[int]metadata.TableMetadata{}
	set.targets = map[int]DocumentSection{}
	for _, rule := range table.FormLayout.Rules {
		if !rule.Enabled {
			continue
		}
		set.active = append(set.active, rule)
		ids := []int{rule.RelationID}
		if rule.Kind == "calculate" || rule.Kind == "validate" {
			ids = []int{rule.LeftID, rule.RightID}
		}
		for _, id := range ids {
			if _, ok := set.targets[id]; ok {
				continue
			}
			section, err := gs.ResolveDocumentSection(ctx, table, id)
			if err != nil {
				return set, err
			}
			set.targets[id] = section
			set.children[id] = metadata.ProjectTable(section.Table)
		}
	}
	return set, validateDocumentRules(set.active, set.master, set.children)
}

type optionReader interface {
	QueryRelationOptions(context.Context, int, request.RuntimeRelationOptionsReq) (response.ListResult[response.RuntimeRelationOptionRes], error)
}

func ruleValue(v any) string {
	if v == nil {
		return ""
	}
	return strings.TrimSpace(fmt.Sprint(v))
}

// The same linkage labels and filter mappings as the existing field control.
func (gs *GeneralizationService) fillValue(ctx context.Context, f metadata.FieldMetadata, master map[string]any) (string, error) {
	val := ruleValue(master[f.Code])
	if val == "" || f.Relation == nil {
		return val, nil
	}
	reader, ok := gs.metadataRuntime.(optionReader)
	if !ok {
		return "", myerrors.ErrDataPermissionRuntimeFailed
	}
	res, err := reader.QueryRelationOptions(ctx, f.ID, request.RuntimeRelationOptionsReq{SelectedValues: []string{val}, SourceValues: master})
	if err != nil {
		return "", err
	}
	for _, item := range res.Data {
		if item.Value == val {
			return item.Label, nil
		}
	}
	return "", myerrors.NewValidationError(f.DisplayName + "：无法读取关联选项")
}

func (set documentRules) prepare(ctx context.Context, gs *GeneralizationService, before, master map[string]any, section *DocumentSection) error {
	c := &section.Changes
	if len(c.Added)+len(c.Updated)+len(c.Deleted) == 0 {
		return nil
	}
	for _, r := range set.active {
		if r.RelationID != section.Relation.Id {
			continue
		}
		source := ruleField(set.master, r.SourceID)
		target := ruleField(set.children[r.RelationID], r.FieldID)
		switch r.Kind {
		case "lock":
			if ruleValue(master[source.Code]) != strings.TrimSpace(r.Match) && ruleValue(before[source.Code]) != strings.TrimSpace(r.Match) {
				continue
			}
			// Never allow deleting/reinserting a locked column to circumvent the lock.
			blocked := r.FieldID == 0 || len(c.Added) > 0 || len(c.Deleted) > 0
			for _, update := range c.Updated {
				if _, changed := update.Data[target.Code]; changed {
					blocked = true
				}
			}
			if blocked {
				return myerrors.NewValidationError(r.Name + "：" + section.Relation.DocumentTab + "已锁定")
			}
		case "fill":
			var value *string
			for i, row := range c.Added {
				if row == nil {
					return myerrors.ErrParamInvalid
				}
				if ruleValue(row[target.Code]) != "" {
					continue
				}
				if value == nil {
					v, err := gs.fillValue(ctx, source, master)
					if err != nil {
						return err
					}
					value = &v
				}
				if *value != "" {
					c.Added[i] = maps.Clone(row)
					c.Added[i][target.Code] = *value
				}
			}
		}
	}
	return nil
}

func ruleNumber(row map[string]any, key string) (*big.Rat, error) {
	raw, exists := row[key]
	if !exists {
		return nil, myerrors.NewValidationError("单据合计字段不可用")
	}
	if raw == nil {
		return new(big.Rat), nil
	}
	value, ok := new(big.Rat).SetString(ruleValue(raw))
	if !ok {
		return nil, myerrors.NewValidationError("单据合计字段不是有效数字")
	}
	return value, nil
}

func sumDocumentRows(rows []map[string]any, r model.SysTableRelation, metric string) (*big.Rat, error) {
	total := new(big.Rat)
	for _, row := range rows {
		key := r.QuantityField
		if metric == "amount" && r.AmountField != "" {
			key = r.AmountField
		}
		value, err := ruleNumber(row, key)
		if err != nil {
			return nil, err
		}
		if metric == "amount" && r.AmountField == "" {
			price, err := ruleNumber(row, r.PriceField)
			if err != nil {
				return nil, err
			}
			value.Mul(value, price)
		}
		total.Add(total, value)
	}
	return total, nil
}

// Check persisted values in the writer transaction, not totals supplied by the browser.
func (set documentRules) validate(ctx context.Context, gs *GeneralizationService, repo repository.DocumentRepository, master map[string]any, confirmed bool) error {
	rows := map[int][]map[string]any{}
	total := func(id int, metric string) (*big.Rat, error) {
		section := set.targets[id]
		r, child := section.Relation, section.Table
		if _, ok := rows[id]; !ok {
			key := master[r.ReferenceKey]
			if ruleValue(key) == "" {
				return nil, myerrors.NewValidationError("单据合计关联键不能为空")
			}
			access, err := gs.ResolveDataPermission(ctx, child, model.DataPermissionOperationDetail)
			if err != nil {
				return nil, err
			}
			items, err := repo.DocumentRows(ctx, child, r.ForeignKey, key, access)
			if err != nil {
				return nil, err
			}
			count, err := repo.DocumentRowCount(ctx, child, r.ForeignKey, key)
			if err != nil {
				return nil, err
			}
			if int64(len(items)) != count {
				return nil, myerrors.ErrPermissionDenied
			}
			rows[id] = items
		}
		return sumDocumentRows(rows[id], r, metric)
	}
	for _, r := range set.active {
		if r.Kind != "validate" {
			continue
		}
		left, err := total(r.LeftID, r.Metric)
		if err != nil {
			return err
		}
		right, err := total(r.RightID, r.Metric)
		if err != nil {
			return err
		}
		if left.Cmp(right) > 0 && (r.Operation == "block" || !confirmed) {
			return myerrors.NewValidationError(r.Message)
		}
	}
	return nil
}

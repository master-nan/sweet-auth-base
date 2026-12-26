package service

import (
	"context"
	"strings"
	"unicode/utf8"

	"backend/dto/request"
	"backend/enum"
	"backend/internal/audit"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"backend/repository"

	"gorm.io/gorm"
)

func activeFlow(table model.SysTable) *model.DocumentFlow {
	if table.FormLayout == nil || table.FormLayout.Flow == nil || !table.FormLayout.Flow.Enabled {
		return nil
	}
	return table.FormLayout.Flow
}

// Configuration and runtime share validation so deleted or repurposed fields
// cannot turn a status action into a write to a different business column.
func validateDocumentFlow(flow *model.DocumentFlow, table metadata.TableMetadata, children map[int]metadata.TableMetadata) (string, error) {
	if flow == nil || (!flow.Enabled && flow.FieldID == 0 && len(flow.Actions) == 0 && len(flow.Protections) == 0 && flow.Initial == "") {
		return "", nil
	}
	f := ruleField(table, flow.FieldID)
	if f.ID == 0 || !f.InsertVisible || !f.UpdateVisible || !f.DetailVisible || f.InsertReadonly || f.UpdateReadonly ||
		f.Relation != nil || f.StorageType != enum.VarcharFieldType || f.UIComponent != enum.InputType ||
		(f.Category != "" && f.Category != enum.NormalField) {
		return "", myerrors.NewValidationError("流转状态必须使用新增、编辑可写且详情可见的普通文本字段")
	}
	tabs := map[int]bool{}
	for _, rel := range table.Relations {
		if rel.DocumentTab == "" || rel.TableID != table.ID || rel.RelationType != enum.OneToMany {
			continue
		}
		if rel.ReferenceKey == f.Code {
			return "", myerrors.NewValidationError("流转状态不能作为明细关联键")
		}
		tabs[rel.ID] = children == nil || children[rel.ID].ID == rel.RelatedTableID
	}
	valid := func(s string, limit int) bool {
		return s != "" && strings.TrimSpace(s) == s && utf8.RuneCountInString(s) <= limit
	}
	limit := 128
	if f.Length > 0 {
		limit = min(limit, f.Length)
	}
	if !valid(flow.Initial, limit) || len(flow.Actions) == 0 || len(flow.Actions) > 32 {
		return "", myerrors.NewValidationError("请填写有效初始状态并配置 1 至 32 个动作")
	}
	names := map[string]bool{}
	states := map[string]bool{}
	initialAction := false
	for _, a := range flow.Actions {
		if !valid(a.Name, 64) || names[a.Name] || !valid(a.From, limit) || !valid(a.To, limit) || a.From == a.To {
			return "", myerrors.NewValidationError("动作名称须唯一，来源和目标状态须有效且不同")
		}
		if a.ButtonCode != "" && !valid(a.ButtonCode, 128) || a.RequireID != 0 && !tabs[a.RequireID] {
			return "", myerrors.NewValidationError(a.Name + "：请核对权限编码和必需明细")
		}
		names[a.Name] = true
		states[a.From], states[a.To] = true, true
		if a.Reminder != nil {
			if _, err := reminderField(a, table); err != nil {
				return "", err
			}
		}
		if len(a.Handlers) > 64 {
			return "", myerrors.NewValidationError(a.Name + "：办理范围最多 64 项")
		}
		seen := repository.DocumentMemberships{"user": {}, "role": {}, "department": {}}
		for _, h := range a.Handlers {
			group := seen[h.Kind]
			if group == nil || h.ID <= 0 || !valid(h.Label, 255) || group[h.ID] {
				return "", myerrors.NewValidationError(a.Name + "：办理范围无效或重复")
			}
			group[h.ID] = true
		}
		initialAction = initialAction || a.From == flow.Initial
	}
	if !initialAction {
		return "", myerrors.NewValidationError("初始状态至少需要一个可执行动作")
	}
	for _, p := range flow.Protections {
		if !states[p.State] || (!p.DenyEdit && !p.DenyDelete) {
			return "", myerrors.NewValidationError("请检查状态保护：状态须在流转中存在、不能重复，并至少限制一项操作")
		}
		delete(states, p.State)
	}
	return f.Code, nil
}

// Only match the state read under the document row lock, never a submitted value.
func protectionAt(flow *model.DocumentFlow, value any) model.DocumentProtection {
	state, ok := value.(string)
	if flow != nil && ok {
		for _, p := range flow.Protections {
			if p.State == state {
				return p
			}
		}
	}
	return model.DocumentProtection{}
}

type documentAction struct {
	step     model.DocumentAction
	required *DocumentSection
}

func (gs *GeneralizationService) TransitionDocument(ctx context.Context, table model.SysTable, id int, req request.DocumentTransition, confirmed bool, authorize func(buttonCode, childCode string) error) error {
	flow := activeFlow(table)
	stale := myerrors.NewValidationError("流转动作或状态已变化，请刷新单据")
	if id <= 0 || flow == nil || req.FieldID != flow.FieldID {
		return stale
	}
	for _, step := range flow.Actions {
		if step.Name != req.Name || step.From != req.From || step.To != req.To {
			continue
		}
		action := documentAction{step: step}
		child := ""
		if step.RequireID != 0 {
			section, err := gs.ResolveDocumentSection(ctx, table, step.RequireID)
			if err != nil {
				return err
			}
			action.required = &section
			child = section.Table.TableCode
		}
		if authorize == nil {
			return myerrors.ErrPermissionDenied
		}
		if err := authorize(step.ButtonCode, child); err != nil {
			return err
		}
		_, err := gs.saveDocument(ctx, table, id, nil, nil, confirmed, &action)
		return err
	}
	return stale
}

func (gs *GeneralizationService) checkDocumentAction(ctx context.Context, action *documentAction, original map[string]any, code string) error {
	if len(action.step.Handlers) > 0 {
		memberships, err := gs.documentMemberships(ctx)
		if err != nil {
			return err
		}
		if handlerMatch(action.step, memberships) == "" {
			return myerrors.ErrPermissionDenied
		}
	}
	if original[code] != action.step.From {
		return myerrors.NewValidationError("单据状态已变化，请刷新后再操作")
	}
	if action.required != nil {
		found, err := gs.hasVisibleDocumentRow(ctx, *action.required, original)
		if err != nil {
			return err
		}
		if !found {
			return myerrors.NewValidationError(action.step.Name + "：至少需要一行可见的" + action.required.Relation.DocumentTab)
		}
	}
	return nil
}

func (gs *GeneralizationService) hasVisibleDocumentRow(ctx context.Context, section DocumentSection, master map[string]any) (bool, error) {
	key := master[section.Relation.ReferenceKey]
	if key == nil || key == "" {
		return false, nil
	}
	repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok {
		return false, myerrors.ErrDataPermissionRuntimeFailed
	}
	access, err := gs.ResolveDataPermission(ctx, section.Table, model.DataPermissionOperationDetail)
	if err != nil {
		return false, err
	}
	return repo.HasDocumentRow(ctx, section.Table, section.Relation.ForeignKey, key, access)
}

func (gs *GeneralizationService) documentMemberships(ctx context.Context) (repository.DocumentMemberships, error) {
	subject, ok := audit.GetAuditSubject(ctx)
	repo, supports := gs.generalizationRepo.(repository.DocumentRepository)
	if !ok || !supports {
		return nil, myerrors.ErrPermissionDenied
	}
	return repo.DocumentMemberships(ctx, subject.UserID)
}

func handlerMatch(step model.DocumentAction, memberships repository.DocumentMemberships) string {
	for _, h := range step.Handlers {
		if memberships[h.Kind][h.ID] {
			return h.Kind
		}
	}
	return ""
}

// Import must never silently bind an ID to a differently named recipient.
func validateHandlerReferences(db *gorm.DB, layout *model.FormLayout) error {
	if layout == nil || layout.Flow == nil || !layout.Flow.Enabled {
		return nil
	}
	groups := map[string][]model.DocumentHandler{}
	for _, step := range layout.Flow.Actions {
		for _, h := range step.Handlers {
			groups[h.Kind] = append(groups[h.Kind], h)
		}
	}
	for kind, group := range groups {
		var ids []int
		for _, h := range group {
			ids = append(ids, h.ID)
		}
		q := db.Where("id IN ? AND state = ?", ids, true)
		switch kind {
		case "user":
			q = q.Model(&model.SysUser{}).Select("id,user_name AS label")
		case "role":
			q = q.Model(&model.SysRole{}).Select("id,name AS label")
		case "department":
			q = q.Model(&model.OrgUnit{}).Select("id,name AS label").
				Where("unit_type = ? AND status = ? AND source_deleted = ?", "department", "enabled", false)
		default:
			return myerrors.ErrParamInvalid
		}
		var rows []model.DocumentHandler
		if err := q.Find(&rows).Error; err != nil {
			return err
		}
		names := map[int]string{}
		for _, row := range rows {
			names[row.ID] = row.Label
		}
		for _, h := range group {
			if names[h.ID] != h.Label {
				return myerrors.NewValidationError("请重新选择办理范围：" + h.Label)
			}
		}
	}
	return nil
}

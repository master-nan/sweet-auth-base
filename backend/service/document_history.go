package service

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strconv"

	"backend/enum"
	"backend/internal/audit"
	"backend/internal/datapermission"
	myerrors "backend/internal/errors"
	"backend/internal/security"
	"backend/model"
	"backend/repository"
	"backend/repository/util"
	"gorm.io/gorm"
)

const historyPageSize = 20

type documentChanges []storedRowChange

type storedRowChange struct {
	Transition   string `json:",omitempty"`
	TableID      int
	RelationID   int
	ForeignKey   string
	ReferenceKey string
	RowID        int
	Action       string
	Label        *storedFieldChange
	Fields       []storedFieldChange
}

type storedFieldChange struct {
	ID     int
	Code   string
	Before *string
	After  *string
}

func documentDetailVisible(f model.SysTableField) bool {
	if f.DetailVisible != nil {
		return *f.DetailVisible
	}
	return f.IsInsertShow || f.IsUpdateShow
}

func historyField(f model.SysTableField, foreignKey string) bool {
	return f.FieldCode != "" && f.FieldCode != foreignKey && !f.IsPrimaryKey &&
		!security.IsManagedMetadataField(f.FieldCode) && !security.IsSensitiveFieldName(f.FieldCode) &&
		f.FieldCategory != enum.CalculatedField && f.FieldCategory != enum.VirtualField && documentDetailVisible(f)
}

// Preserve SQL NULL separately from an empty string. Decimal and bigint values
// travel as text so a browser never rounds them through a JS number.
func historyValue(value any) *string {
	if value == nil {
		return nil
	}
	text := fmt.Sprint(value)
	return &text
}

func (changes *documentChanges) record(section DocumentSection, id int, before, after map[string]any) {
	r := section.Relation
	row := storedRowChange{TableID: section.Table.Id, RelationID: r.Id, ForeignKey: r.ForeignKey, ReferenceKey: r.ReferenceKey, RowID: id, Action: "update"}
	if before == nil {
		row.Action = "create"
	} else if after == nil {
		row.Action = "delete"
	}
	for _, f := range section.Table.TableFields {
		if !historyField(f, r.ForeignKey) {
			continue
		}
		old, next := historyValue(before[f.FieldCode]), historyValue(after[f.FieldCode])
		// Keep a recognizable line caption even when only a number changed.
		if r.Id != 0 && row.Label == nil && f.FieldType == enum.VarcharFieldType {
			value := next
			if after == nil {
				value = old
			}
			if value != nil && *value != "" {
				row.Label = &storedFieldChange{ID: f.Id, Code: f.FieldCode, After: value}
			}
		}
		if (old == nil && next == nil) || (old != nil && next != nil && *old == *next) {
			continue
		}
		row.Fields = append(row.Fields, storedFieldChange{ID: f.Id, Code: f.FieldCode, Before: old, After: next})
	}
	if len(row.Fields) > 0 {
		*changes = append(*changes, row)
	}
}

func (gs *GeneralizationService) appendDocumentHistory(ctx context.Context, tx *gorm.DB, tableID, id int, created bool, changes documentChanges) error {
	if len(changes) == 0 {
		return nil
	}
	actor, ok := audit.GetAuditSubject(ctx)
	if !ok {
		return myerrors.ErrDataPermissionSubjectContextInvalid
	}
	body, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	key, err := gs.sf.GenerateUniqueID()
	if err != nil {
		return err
	}
	return tx.WithContext(ctx).Create(&model.SysDocumentHistory{
		ID: int(key), TableID: tableID, RecordID: id, Created: created,
		ActorID: actor.UserID, ActorName: actor.UserName, Payload: string(body),
	}).Error
}

type DocumentHistoryQuery struct {
	Before     int
	RelationID int
	RowID      int
}

type DocumentHistoryPage struct {
	Items []historyEvent `json:"items"`
	Next  string         `json:"next,omitempty"`
}

type historyEvent struct {
	ID      int              `json:"id,string"`
	Actor   string           `json:"actor"`
	Time    model.CustomTime `json:"time"`
	Created bool             `json:"created"`
	Changes []historyRow     `json:"changes"`
}

type historyRow struct {
	Position   int                 `json:"position,omitempty"`
	RelationID int                 `json:"relation_id,omitempty"`
	Transition string              `json:"transition,omitempty"`
	Tab        string              `json:"tab"`
	Label      string              `json:"label,omitempty"`
	RowID      int                 `json:"row_id,string"`
	Action     string              `json:"action"`
	Fields     []historyFieldValue `json:"fields"`
}

type historyFieldValue struct {
	Name   string  `json:"name"`
	Before *string `json:"before"`
	After  *string `json:"after"`
}

type historyScope struct {
	positions map[int]int
	section   DocumentSection
	fields    map[string]model.SysTableField
	allowed   map[int]bool
}

func newHistoryScope(section DocumentSection) historyScope {
	scope := historyScope{section: section, fields: map[string]model.SysTableField{}}
	for _, f := range section.Table.TableFields {
		if historyField(f, section.Relation.ForeignKey) {
			scope.fields[f.FieldCode] = f
		}
	}
	return scope
}

func (scope historyScope) project(row storedRowChange) historyRow {
	rel := scope.section.Relation
	if scope.section.Table.Id != row.TableID || rel.ForeignKey != row.ForeignKey || rel.ReferenceKey != row.ReferenceKey ||
		(scope.allowed != nil && !scope.allowed[row.RowID]) {
		return historyRow{}
	}
	out := historyRow{RelationID: rel.Id, Tab: rel.DocumentTab, RowID: row.RowID, Action: row.Action, Transition: row.Transition}
	if row.Action != "delete" {
		out.Position = scope.positions[row.RowID]
	}
	if label := row.Label; label != nil && label.After != nil {
		if f, ok := scope.fields[label.Code]; ok && f.Id == label.ID {
			out.Label = *label.After
		}
	}
	for _, field := range row.Fields {
		f, ok := scope.fields[field.Code]
		if !ok || f.Id != field.ID {
			continue
		}
		name := f.FieldName
		if name == "" {
			name = f.FieldCode
		}
		out.Fields = append(out.Fields, historyFieldValue{Name: name, Before: field.Before, After: field.After})
	}
	return out
}

// Apply row permissions in batches per relation, including soft-deleted rows.
// Under a restricted scope, a physically deleted row cannot prove access.
func (gs *GeneralizationService) historyScopeForLines(ctx context.Context, section DocumentSection, master map[string]any, ids []int) (historyScope, error) {
	access, err := gs.ResolveDataPermission(ctx, section.Table, model.DataPermissionOperationDetail)
	if err != nil {
		return historyScope{}, err
	}
	execution := access.AdapterExecution
	if execution == nil || execution.Validate() != nil {
		return historyScope{}, myerrors.ErrDataPermissionRuntimeFailed
	}
	if execution.Mode() == datapermission.AdapterExecutionModeDenyAll {
		return historyScope{}, nil
	}
	rel := section.Relation
	key := master[rel.ReferenceKey]
	scope := newHistoryScope(section)
	if key != nil && key != "" {
		repo, ok := gs.generalizationRepo.(repository.DocumentRepository)
		if !ok {
			return historyScope{}, myerrors.ErrDataPermissionRuntimeFailed
		}
		slices.Sort(ids)
		ids = slices.Compact(ids)
		scope.positions, err = repo.DocumentPositions(ctx, section.Table, rel.ForeignKey, key, access, ids)
		if err != nil {
			return historyScope{}, err
		}
	}
	if execution.Mode() == datapermission.AdapterExecutionModeAllowAll || execution.Mode() == datapermission.AdapterExecutionModeNotApplicable {
		return scope, nil
	}
	if key == nil || key == "" {
		return historyScope{}, nil
	}
	scope.allowed = map[int]bool{}
	for len(ids) > 0 {
		size := min(len(ids), 500)
		query, err := util.ApplyGeneralizationPermission(gs.permissionRepo.DBWithContext(ctx).Table(section.Table.TableCode), access, section.Table)
		if err != nil {
			return historyScope{}, err
		}
		var visible []int
		if err := query.Where(map[string]any{rel.ForeignKey: key}).Where("id IN ?", ids[:size]).Pluck("id", &visible).Error; err != nil {
			return historyScope{}, err
		}
		for _, id := range visible {
			scope.allowed[id] = true
		}
		ids = ids[size:]
	}
	return scope, nil
}

func (gs *GeneralizationService) DocumentHistory(ctx context.Context, table model.SysTable, id int, filter DocumentHistoryQuery, canRead func(string) (bool, error)) (DocumentHistoryPage, error) {
	page := DocumentHistoryPage{Items: []historyEvent{}}
	if filter.Before < 0 || filter.RelationID < 0 || filter.RowID < 0 || (filter.RelationID == 0) != (filter.RowID == 0) {
		return page, myerrors.ErrParamInvalid
	}
	master, err := gs.GetByIdWithDataPermission(ctx, table, id, model.DataPermissionOperationDetail)
	if err != nil {
		return page, err
	}
	query := gs.permissionRepo.DBWithContext(ctx).Where("table_id = ? AND record_id = ?", table.Id, id)
	if filter.Before > 0 {
		query = query.Where("id < ?", filter.Before)
	}
	var entries []model.SysDocumentHistory
	if err := query.Order("id DESC").Limit(historyPageSize + 1).Find(&entries).Error; err != nil {
		return page, err
	}
	if len(entries) > historyPageSize {
		entries = entries[:historyPageSize]
		page.Next = strconv.Itoa(entries[historyPageSize-1].ID)
	}
	rows := make([]documentChanges, len(entries))
	lines := map[int][]int{}
	relations := make(map[int]model.SysTableRelation, len(table.TableRelations))
	for _, rel := range table.TableRelations {
		relations[rel.Id] = rel
	}
	for i, entry := range entries {
		if err := json.Unmarshal([]byte(entry.Payload), &rows[i]); err != nil {
			return page, err
		}
		// Keep the document cursor: a batch without this line can still have older matches.
		// The remaining changes go through the same current permission and field checks.
		if filter.RelationID != 0 {
			rows[i] = slices.DeleteFunc(rows[i], func(row storedRowChange) bool {
				return row.RelationID != filter.RelationID || row.RowID != filter.RowID
			})
		}
		for _, row := range rows[i] {
			if rel, ok := relations[row.RelationID]; ok && rel.RelatedTableId == row.TableID &&
				rel.ForeignKey == row.ForeignKey && rel.ReferenceKey == row.ReferenceKey {
				lines[row.RelationID] = append(lines[row.RelationID], row.RowID)
			}
		}
	}
	scopes := map[int]historyScope{0: newHistoryScope(DocumentSection{Table: table})}
	for _, rel := range table.TableRelations {
		if len(lines[rel.Id]) == 0 || rel.DocumentTab == "" || rel.RelationType != enum.OneToMany {
			continue
		}
		section, err := gs.ResolveDocumentSection(ctx, table, rel.Id)
		if err != nil {
			return page, err
		}
		ok, err := canRead(section.Table.TableCode)
		if err != nil {
			return page, err
		}
		if !ok {
			continue
		}
		scope, err := gs.historyScopeForLines(ctx, section, master, lines[rel.Id])
		if err != nil {
			return page, err
		}
		scopes[rel.Id] = scope
	}
	for i, entry := range entries {
		event := historyEvent{ID: entry.ID, Actor: entry.ActorName, Time: entry.CreatedAt, Created: entry.Created}
		if event.Actor == "" {
			event.Actor = "#" + strconv.Itoa(entry.ActorID)
		}
		for _, row := range rows[i] {
			out := scopes[row.RelationID].project(row)
			if len(out.Fields) > 0 {
				event.Changes = append(event.Changes, out)
			}
		}
		if len(event.Changes) > 0 {
			page.Items = append(page.Items, event)
		}
	}
	return page, nil
}

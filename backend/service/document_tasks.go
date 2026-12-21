package service

import (
	"context"
	"strconv"
	"strings"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
	"backend/repository"
	"backend/repository/util"

	"gorm.io/gorm"
)

const taskPageSize = 20

type TaskQuery struct {
	Search       string `form:"search" binding:"max=128"`
	MissingFirst bool   `form:"missing_first"`
	TableCode    string `form:"table_code" binding:"max=128"`
	RecordID     int    `form:"record_id" binding:"min=0"`
	Page         int    `form:"page,default=1" binding:"min=1,max=1000000"`
	Via          string `form:"via" binding:"omitempty,oneof=user role department"`
	CountOnly    bool   `form:"count_only"`
	History      bool   `form:"history"`
	Reminder     string `form:"reminder" binding:"omitempty,oneof=all upcoming today overdue missing"`
	Follow       string `form:"follow" binding:"omitempty,oneof=active confirmed later all"`
	Action       string `form:"action" binding:"max=64"`
}

type TaskAction struct {
	Name string `json:"name"`
	To   string `json:"to"`
	Via  string `json:"via"`
}
type DocumentTask struct {
	Reminder  *TaskReminder `json:"reminder,omitempty"`
	ID        int           `json:"id"`
	TableCode string        `json:"table_code"`
	TableName string        `json:"table_name"`
	Title     string        `json:"title"`
	Number    string        `json:"number,omitempty"`
	Status    string        `json:"status"`
	Actions   []TaskAction  `json:"actions"`
}
type TaskPage struct {
	Items    []DocumentTask    `json:"items"`
	Tables   map[string]string `json:"tables"`
	Total    int               `json:"total"`
	PageSize int               `json:"page_size"`
}

type TaskGrant func(tableCode, button, child string) (bool, error)

type taskResults struct {
	TaskPage
	sources []reminderSource
}

// Searches use exactly the same projection as the list. An explicit #ID
// bypasses text matching; LIKE wildcards in a reference are literal.
type taskFields struct{ title, number string }

func (fields taskFields) filter(q *gorm.DB, search string) *gorm.DB {
	word := strings.TrimSpace(search)
	if word == "" {
		return q
	}
	var terms []string
	var args []any
	if id, err := strconv.Atoi(strings.TrimPrefix(word, "#")); err == nil && id > 0 {
		if strings.HasPrefix(word, "#") {
			return q.Where("id = ?", id)
		}
		terms = append(terms, "id = ?")
		args = append(args, id)
	}
	pattern := "%" + strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(word) + "%"
	for _, code := range []string{fields.title, fields.number} {
		if code == "" {
			continue
		}
		terms = append(terms, "LOWER("+util.QuoteIdentifier(code)+") LIKE LOWER(?) ESCAPE '!'")
		args = append(args, pattern)
	}
	if len(terms) == 0 {
		return q.Where("1=0")
	}
	return q.Where("("+strings.Join(terms, " OR ")+")", args...)
}

func (fields taskFields) projection() string {
	col := func(code string) string {
		if code == "" {
			return "''"
		}
		return util.QuoteIdentifier(code)
	}
	return "id, " + col(fields.title) + " AS title, " + col(fields.number) + " AS number"
}

// Only explicitly assigned actions create work. Recompute from live rows instead
// of maintaining copies which drift after reassignment, rollback or deletion.
func (gs *GeneralizationService) DocumentTasks(ctx context.Context, req TaskQuery, grant TaskGrant) (TaskPage, error) {
	page := TaskPage{Items: []DocumentTask{}, Tables: map[string]string{}, PageSize: taskPageSize}
	if req.RecordID > 0 && req.TableCode == "" || req.Page < 1 || grant == nil {
		return page, myerrors.ErrParamInvalid
	}
	if gs.permissionRepo == nil {
		return page, myerrors.ErrDataPermissionRuntimeFailed
	}
	q := gs.permissionRepo.DBWithContext(ctx).Model(&model.SysTable{}).
		Where("state = ? AND form_layout LIKE ?", true, `%"handlers"%`)
	if req.TableCode != "" {
		q = q.Where("table_code = ?", req.TableCode)
	}
	var codes []string
	if err := q.Order("table_code").Pluck("table_code", &codes).Error; err != nil || len(codes) == 0 {
		return page, err
	}
	members, err := gs.documentMemberships(ctx)
	if err != nil || len(members) == 0 {
		return page, err
	}
	results := taskResults{TaskPage: page}
	for _, code := range codes {
		ok, err := grant(code, "", "")
		if err != nil {
			return page, err
		}
		if !ok {
			continue
		}
		table, err := gs.ResolveRuntimeTable(ctx, code)
		if err != nil {
			return page, err
		}
		if activeFlow(table) == nil {
			continue
		}
		if err = gs.addTableTasks(ctx, table, req, members, grant, &results); err != nil {
			return page, err
		}
	}
	if len(results.sources) > 0 {
		if err := gs.readReminderQueue(ctx, req, &results); err != nil {
			return page, err
		}
	}
	return results.TaskPage, nil
}

func (gs *GeneralizationService) addTableTasks(ctx context.Context, table model.SysTable, req TaskQuery, members repository.DocumentMemberships, grant TaskGrant, page *taskResults) error {
	meta := metadata.ProjectTable(table)
	flow := activeFlow(table)
	code, err := validateDocumentFlow(flow, meta, nil)
	if err != nil {
		return err
	}
	byState := map[string][]TaskAction{}
	var reminders []reminderAction
	states := []string{}
	if req.Via != "" {
		members = repository.DocumentMemberships{req.Via: members[req.Via]}
	}
	for _, action := range flow.Actions {
		if req.Reminder != "" && (action.Reminder == nil || req.Action != "" && req.Action != action.Name) {
			continue
		}
		via := handlerMatch(action, members)
		if via == "" {
			continue
		}
		child := ""
		var section DocumentSection
		if action.RequireID != 0 {
			section, err = gs.ResolveDocumentSection(ctx, table, action.RequireID)
			if err != nil {
				return err
			}
			child = section.Table.TableCode
		}
		if child != "" || action.ButtonCode != "" {
			ok, err := grant(table.TableCode, action.ButtonCode, child)
			if err != nil {
				return err
			}
			if !ok {
				continue
			}
		}
		if len(byState[action.From]) == 0 {
			states = append(states, action.From)
		}
		if req.Reminder != "" {
			reminders = append(reminders, reminderAction{action, via, section})
		}
		byState[action.From] = append(byState[action.From], TaskAction{Name: action.Name, To: action.To, Via: via})
	}
	if len(states) == 0 {
		return nil
	}
	page.Tables[table.TableCode] = table.TableName
	query := gs.permissionRepo.DBWithContext(ctx).Table(table.TableCode).Where(map[string]any{code: states})
	if req.RecordID > 0 {
		query = query.Where("id = ?", req.RecordID)
	}
	var fields taskFields
	numbering := activeNumbering(table)
	for _, f := range meta.Fields {
		if f.Code == "gmt_delete" {
			query = query.Where("gmt_delete IS NULL")
		}
		if f.ListVisible && f.DetailVisible && f.Code != code && f.StorageType == enum.VarcharFieldType &&
			f.UIComponent == enum.InputType && (f.Category == "" || f.Category == enum.NormalField) &&
			f.Relation == nil && ruleField(meta, f.ID).ID != 0 {
			if numbering != nil && f.ID == numbering.FieldID {
				fields.number = f.Code
			} else if fields.title == "" {
				fields.title = f.Code
			}
		}
	}
	// Each operation can have a different row filter. Intersect before counting or paging.
	for _, op := range []string{model.DataPermissionOperationQuery, model.DataPermissionOperationDetail, model.DataPermissionOperationUpdate} {
		scope, err := gs.ResolveDataPermission(ctx, table, op)
		if err != nil {
			return err
		}
		query, err = util.ApplyGeneralizationPermission(query, scope, table)
		if err != nil {
			return err
		}
	}
	if fields.title == "" {
		fields.title, fields.number = fields.number, ""
	}
	query = fields.filter(query, req.Search)
	if req.Reminder != "" {
		return gs.addReminders(ctx, table, query, code, fields, reminders, req, page)
	}
	var count int64
	if err = query.Count(&count).Error; err != nil {
		return err
	}
	skip := max(0, (req.Page-1)*taskPageSize-page.Total)
	page.Total += int(count)
	if req.CountOnly || skip >= int(count) || len(page.Items) >= taskPageSize {
		return nil
	}
	var rows []struct {
		ID                    int
		Status, Title, Number string
	}
	err = query.Select(fields.projection() + ", " + util.QuoteIdentifier(code) + " AS status").
		Order("id DESC").Offset(skip).Limit(taskPageSize - len(page.Items)).Find(&rows).Error
	if err != nil {
		return err
	}
	for _, row := range rows {
		page.Items = append(page.Items, DocumentTask{ID: row.ID, TableCode: table.TableCode, TableName: table.TableName, Title: strings.TrimSpace(row.Title), Number: strings.TrimSpace(row.Number), Status: row.Status, Actions: byState[row.Status]})
	}
	return nil
}

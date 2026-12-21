package service

import (
	"context"
	"fmt"
	"strings"
	"time"

	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/utils"
	"backend/model"
	"backend/repository/util"

	"gorm.io/gorm"
)

type TaskReminder struct {
	Kind      string          `json:"kind"`
	DueOn     string          `json:"due_on"`
	Missing   string          `json:"missing"`
	Follow    string          `json:"follow"`
	Stamp     string          `json:"stamp"`
	UntilTime int64           `json:"until_time,omitempty"`
	History   []ReminderEvent `json:"history,omitempty"`
	receipt   model.SysReminderReceipt
}

type reminderAction struct {
	action  model.DocumentAction
	via     string
	section DocumentSection
}

type reminderSource struct {
	query      *gorm.DB
	tableID    int
	code, name string
	item       reminderAction
}

func reminderField(a model.DocumentAction, table metadata.TableMetadata) (string, error) {
	r := a.Reminder
	invalid := func(s string) (string, error) { return "", myerrors.NewValidationError(a.Name + "：" + s) }
	if len(a.Handlers) == 0 {
		return invalid("请先指定提醒的办理范围")
	}
	if r.Missing && a.RequireID == 0 {
		return invalid("缺少明细提醒需要选择必需明细")
	}
	if !r.Deadline {
		if !r.Missing || r.FieldID != 0 || r.Days != 0 || r.Advance != 0 {
			return invalid("请检查提醒条件")
		}
		return "", nil
	}
	if r.Days < 0 || r.Days > 3650 || r.Advance < 0 || r.Advance > 365 {
		return invalid("期限须为 0 至 3650 天，提前提醒须为 0 至 365 天")
	}
	if r.FieldID == 0 {
		for _, f := range table.Fields {
			if f.Code == "gmt_create" && f.StorageType == enum.DatetimeFieldType {
				return f.Code, nil
			}
		}
	} else {
		f := ruleField(table, r.FieldID)
		if f.ID != 0 && f.ListVisible && f.DetailVisible && f.Relation == nil && (f.StorageType == enum.DateFieldType || f.StorageType == enum.DatetimeFieldType) {
			return f.Code, nil
		}
	}
	return invalid("请选择创建时间或在列表和详情可见的日期字段")
}

// Calendar days in the application's time zone. A local timestamp and a DATE
// already describe the business day; only timestamptz needs zone conversion.
func reminderDate(dialect, code string, days int) string {
	if code == "" {
		return "''"
	}
	col := util.QuoteIdentifier(code)
	if dialect == "sqlite" {
		return fmt.Sprintf("coalesce(date(%s, '+%d days'), '')", col, days)
	}
	return fmt.Sprintf("coalesce(to_char((CASE WHEN pg_typeof(%[1]s) = 'timestamptz'::regtype THEN (%[1]s AT TIME ZONE 'Asia/Shanghai')::date ELSE %[1]s::date END) + %[2]d, 'YYYY-MM-DD'), '')", col, days)
}

func (gs *GeneralizationService) visibleLinks(ctx context.Context, section DocumentSection) (*gorm.DB, error) {
	child := section.Table
	scope, err := gs.ResolveDataPermission(ctx, child, model.DataPermissionOperationDetail)
	if err != nil {
		return nil, err
	}
	q := gs.permissionRepo.DBWithContext(ctx).Table(child.TableCode)
	if utils.HasTableField(child, "gmt_delete") {
		q = q.Where("gmt_delete IS NULL")
	}
	q, err = util.ApplyGeneralizationPermission(q, scope, child)
	if err != nil {
		return nil, err
	}
	return q.Select(util.QuoteIdentifier(section.Relation.ForeignKey) + " AS link_id"), nil
}

// One reminder per assigned action. Filter both levels before counting or
// paging, including for missing lines (invisible lines do not count).
func (gs *GeneralizationService) addReminders(ctx context.Context, table model.SysTable, base *gorm.DB, status string, fields taskFields, actions []reminderAction, req TaskQuery, page *taskResults) error {
	now := model.Now().In(model.AppLocation())
	today := now.Format(time.DateOnly)
	db := gs.permissionRepo.DBWithContext(ctx)
	meta := metadata.ProjectTable(table)
	user, err := generalizationActorID(ctx)
	if err != nil {
		return err
	}
	changed := "''"
	if utils.HasTableField(table, "gmt_modify") {
		changed = "COALESCE(CAST(gmt_modify AS text), '')"
	}
	for _, item := range actions {
		a := item.action
		r := a.Reminder
		code, err := reminderField(a, meta)
		if err != nil {
			return err
		}
		end := now.AddDate(0, 0, r.Advance).Format(time.DateOnly)
		if req.Reminder == "missing" && !r.Missing || req.Reminder != "all" && req.Reminder != "missing" && !r.Deadline {
			continue
		}
		missing := "false"
		var args []any
		if r.Missing {
			links, err := gs.visibleLinks(ctx, item.section)
			if err != nil {
				return err
			}
			key := util.QuoteIdentifier(table.TableCode) + "." + util.QuoteIdentifier(item.section.Relation.ReferenceKey)
			missing = "NOT EXISTS (SELECT 1 FROM (?) AS reminder_lines WHERE reminder_lines.link_id = " + key + ")"
			args = append(args, links)
		}
		dates := reminderDate(db.Dialector.Name(), code, r.Days)
		projected := base.Session(&gorm.Session{}).Where(map[string]any{status: a.From}).
			Select(fields.projection()+", "+dates+" AS due_on, "+missing+" AS missing, "+changed+" AS changed", args...)
		hits := db.Table("(?) AS reminder_rows", projected)
		switch req.Reminder {
		case "overdue":
			hits = hits.Where("due_on <> '' AND due_on < ?", today)
		case "today":
			hits = hits.Where("due_on = ?", today)
		case "upcoming":
			hits = hits.Where("due_on > ? AND due_on <= ?", today, end)
		case "missing":
			hits = hits.Where("missing")
		case "all":
			hits = hits.Where("missing OR (due_on <> '' AND due_on <= ?)", end)
		default:
			return myerrors.ErrParamInvalid
		}
		hits = withReminderStatus(db, hits, user, table.Id, a, now, end, req.Follow)
		page.sources = append(page.sources, reminderSource{query: hits, tableID: table.Id, code: table.TableCode, name: table.TableName, item: item})
	}
	return nil
}

// Merge only already-authorized rows. Apply a single stable order before
// LIMIT, so later actions and other objects can reach page one.
func (gs *GeneralizationService) readReminderQueue(ctx context.Context, req TaskQuery, page *taskResults) error {
	db := gs.permissionRepo.DBWithContext(ctx)
	user, err := generalizationActorID(ctx)
	if err != nil {
		return err
	}
	parts := make([]string, len(page.sources))
	args := make([]any, len(parts))
	for i, s := range page.sources {
		parts[i] = fmt.Sprintf("SELECT %d AS source_index, items.* FROM (?) AS items", i)
		args[i] = s.query
	}
	queue := db.Table("("+strings.Join(parts, " UNION ALL ")+") AS queue", args...)
	var count int64
	if err := queue.Session(&gorm.Session{}).Count(&count).Error; err != nil {
		return err
	}
	page.Total = int(count)
	offset := (req.Page - 1) * taskPageSize
	if req.CountOnly || offset >= page.Total {
		return nil
	}
	order := "CASE kind WHEN 'overdue' THEN 0 WHEN 'today' THEN 1 WHEN 'upcoming' THEN 2 ELSE 3 END, CASE WHEN due_on = '' THEN 1 ELSE 0 END, due_on, id DESC, source_index"
	if req.MissingFirst {
		order = "missing DESC, " + order
	}
	var rows []struct {
		SourceIndex, ID        int
		Title, Number, DueOn   string
		Missing                bool
		Follow, Kind, Incident string
		UntilTime, PreviousID  int64
	}
	if err := queue.Order(order).Offset(offset).Limit(taskPageSize).Find(&rows).Error; err != nil {
		return err
	}
	for _, row := range rows {
		source := page.sources[row.SourceIndex]
		a := source.item.action
		info := &TaskReminder{DueOn: row.DueOn, Kind: row.Kind, Follow: row.Follow}
		info.setReceipt(user, source.tableID, row.ID, a.Name, row.Incident, row.PreviousID)
		if row.Follow == "later" {
			info.UntilTime = row.UntilTime
		}
		if req.History && req.RecordID > 0 && req.Action != "" {
			if err := info.history(db); err != nil {
				return err
			}
		}
		if row.Missing {
			info.Missing = source.item.section.Relation.DocumentTab
		}
		page.Items = append(page.Items, DocumentTask{ID: row.ID, TableCode: source.code, TableName: source.name, Title: strings.TrimSpace(row.Title), Number: strings.TrimSpace(row.Number), Status: a.From, Actions: []TaskAction{{Name: a.Name, To: a.To, Via: source.item.via}}, Reminder: info})
	}
	return nil
}

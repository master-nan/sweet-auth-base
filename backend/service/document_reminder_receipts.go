package service

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	myerrors "backend/internal/errors"
	"backend/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type ReminderDecision struct {
	TableCode string `json:"table_code" binding:"required,max=128"`
	RecordID  int    `json:"record_id" binding:"gt=0"`
	Action    string `json:"action" binding:"required,max=64"`
	Stamp     string `json:"stamp" binding:"required,len=64"`
	Decision  string `json:"decision" binding:"required,oneof=active confirmed later"`
}

type ReminderEvent struct {
	Decision  string `json:"decision"`
	HandledAt int64  `json:"handled_at"`
	UntilTime int64  `json:"until_time,omitempty"`
}

// Join only the latest decision, never an older matching incident. Filtering
// before pagination keeps badges, counts and page boundaries consistent.
func withReminderStatus(db, hits *gorm.DB, user, table int, action model.DocumentAction, now time.Time, end, follow string) *gorm.DB {
	today := now.Format(time.DateOnly)
	config, _ := json.Marshal(action)
	classified := db.Table("(?) AS hits", hits).Select(`hits.*,
 CASE WHEN due_on = '' OR due_on > ? THEN ''
 WHEN due_on < ? THEN 'overdue' WHEN due_on = ? THEN 'today' ELSE 'upcoming' END AS kind`, end, today, today)
	incidents := db.Table("(?) AS classified", classified).Select(`classified.*,
 ? || ':' || kind || ':' || due_on || CASE WHEN missing THEN ':1:' ELSE ':0:' END || changed AS incident`, versionDigest(string(config)))
	latest := db.Model(&model.SysReminderReceipt{}).Select("id").
		Where("user_id = ? AND table_id = ? AND record_id = x.id AND action = ?", user, table, action.Name).
		Order("previous_id DESC").Limit(1)
	status := db.Table("(?) AS x", incidents).
		Joins("LEFT JOIN sys_reminder_receipt AS r ON r.id = (?)", latest).
		Select(`x.*, COALESCE(r.id,0) AS previous_id, COALESCE(r.until_time,0) AS until_time,
 CASE WHEN r.incident = x.incident AND (r.decision <> 'later' OR r.until_time > ?) THEN r.decision ELSE 'active' END AS follow`, now.Unix())
	result := db.Table("(?) AS live", status)
	if follow == "" {
		follow = "active"
	}
	if follow != "all" {
		result = result.Where("follow = ?", follow)
	}
	return result
}

func (r *TaskReminder) setReceipt(user, table, record int, action, incident string, previous int64) {
	r.receipt = model.SysReminderReceipt{UserID: user, TableID: table, RecordID: record, Action: action, Incident: incident, PreviousID: previous}
	r.Stamp = versionDigest(fmt.Sprintf("%d:%d:%d:%s:%d:%s", user, table, record, incident, previous, r.Follow))
}

func (r *TaskReminder) history(db *gorm.DB) error {
	v := r.receipt
	return db.Model(&model.SysReminderReceipt{}).Select("decision, handled_at, until_time").
		Where("user_id = ? AND table_id = ? AND record_id = ? AND action = ?", v.UserID, v.TableID, v.RecordID, v.Action).
		Order("previous_id DESC").Limit(20).Scan(&r.History).Error
}

// Reuse the full live authorization and incident lookup. No recipient, date,
// duration or document values are accepted from the client.
func (gs *GeneralizationService) FollowReminder(ctx context.Context, req ReminderDecision, grant TaskGrant) error {
	if req.TableCode == "" || req.RecordID <= 0 || req.Action == "" || req.Stamp == "" ||
		(req.Decision != "active" && req.Decision != "confirmed" && req.Decision != "later") {
		return myerrors.ErrParamInvalid
	}
	page, err := gs.DocumentTasks(ctx, TaskQuery{Page: 1, TableCode: req.TableCode, RecordID: req.RecordID, Action: req.Action, Reminder: "all", Follow: "all"}, grant)
	if err != nil {
		return err
	}
	stale := myerrors.NewValidationError("提醒已变化或不可用，请刷新后重试")
	if len(page.Items) != 1 || page.Items[0].Reminder.Stamp != req.Stamp {
		return stale
	}
	r := page.Items[0].Reminder
	if r.Follow == req.Decision {
		return nil
	}
	receipt := r.receipt
	receipt.Decision = req.Decision
	receipt.HandledAt = model.Now().Unix()
	if req.Decision == "later" {
		receipt.UntilTime = receipt.HandledAt + 3600
	}
	result := gs.permissionRepo.DBWithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(&receipt)
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected != 1 {
		return stale
	}
	return nil
}

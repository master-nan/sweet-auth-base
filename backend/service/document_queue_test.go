package service

import (
	"backend/enum"
	"backend/internal/metadata"
	"backend/model"
	"context"
	"testing"
	"time"
)

type queueReader struct {
	taskReader
	second model.SysTable
}

func (r queueReader) GetTable(ctx context.Context, code string) (metadata.TableMetadata, error) {
	if code == r.second.TableCode {
		return metadata.ProjectTable(r.second), nil
	}
	return r.taskReader.GetTable(ctx, code)
}

func TestTaskSearchAndGlobalReminderOrder(t *testing.T) {
	f, exec := taskFixture(t)
	visible, hidden := true, false
	exec("ALTER TABLE doc_masters ADD COLUMN due DATE")
	exec("ALTER TABLE doc_masters ADD COLUMN reference TEXT")
	exec("ALTER TABLE doc_masters ADD COLUMN caption TEXT")
	exec("ALTER TABLE doc_masters ADD COLUMN private_note TEXT")
	field := func(id int, code string) model.SysTableField {
		return model.SysTableField{Basic: model.Basic{Id: id, State: true}, FieldCode: code, TableId: 1, FieldType: enum.VarcharFieldType, InputType: enum.InputType, IsListShow: true, DetailVisible: &visible}
	}
	due, private := field(12, "due"), field(15, "private_note")
	due.FieldType = enum.DateFieldType
	private.DetailVisible = &hidden
	f.master.TableFields = append(f.master.TableFields, due, field(13, "reference"), field(14, "caption"), private)
	f.master.FormLayout.Numbering = &model.DocumentNumbering{Enabled: true, FieldID: 13}
	f.master.FormLayout.Flow.Actions[0].Reminder = &model.DocumentReminder{FieldID: 12, Deadline: true}
	second := f.master
	second.TableCode = "other_orders"
	second.Id = 8
	second.TableFields = append([]model.SysTableField(nil), f.master.TableFields...)
	for i := range second.TableFields {
		second.TableFields[i].TableId = 8
	}
	f.svc.metadataRuntime = queueReader{taskReader{f.svc.metadataRuntime.(taskReader).ruleReader, f.master}, second}
	exec("INSERT INTO sys_table SELECT 'other_orders',state,NULL,form_layout FROM sys_table")
	exec("CREATE TABLE other_orders AS SELECT * FROM doc_masters")
	today := model.Now().In(model.AppLocation())
	for i := 1; i <= 20; i++ {
		exec("INSERT INTO doc_masters VALUES(?, 'open', ?, ?, 'bulk','secret')", i, today.Format(time.DateOnly), "YD-ordinary")
	}
	exec("INSERT INTO other_orders VALUES(77,'open',?,'YD_10%!','北区调拨','secret')", today.AddDate(0, 0, -3).Format(time.DateOnly))
	exec("INSERT INTO other_orders VALUES(78,'closed',?,'YD_10%!','北区调拨','secret')", today.Format(time.DateOnly))
	grantOther := true
	query := func(req TaskQuery, total int) TaskPage {
		t.Helper()
		if req.Page == 0 {
			req.Page = 1
		}
		p, err := f.svc.DocumentTasks(f.ctx, req, func(code, _, _ string) (bool, error) { return code != second.TableCode || grantOther, nil })
		if err != nil || p.Total != total {
			t.Fatalf("query %+v: want %d got %d: %v", req, total, p.Total, err)
		}
		return p
	}
	first := query(TaskQuery{Reminder: "all"}, 21)
	if len(first.Items) != 20 || first.Items[0].ID != 77 || first.Items[19].ID != 2 || first.Items[0].Number != "YD_10%!" || first.Items[0].Title != "北区调拨" {
		t.Fatalf("first: %+v", first.Items)
	}
	next := query(TaskQuery{Page: 2, Reminder: "all"}, 21)
	if len(next.Items) != 1 || next.Items[0].ID != 1 {
		t.Fatal(next.Items)
	}
	for _, mode := range []string{"", "all"} {
		for _, word := range []string{" yd_10%! ", "北区", "#77", "77", "%", "_"} {
			query(TaskQuery{Search: word, Reminder: mode}, 1)
		}
		query(TaskQuery{Search: "secret", Reminder: mode}, 0)
		query(TaskQuery{Search: "#78", Reminder: mode}, 0)
		query(TaskQuery{Search: "bulk", CountOnly: true, Reminder: mode}, 20)
	}
	grantOther = false
	query(TaskQuery{Search: "#77", Reminder: "all"}, 0)
	query(TaskQuery{Search: "YD", Reminder: "all"}, 20)
}

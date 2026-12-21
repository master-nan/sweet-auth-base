package service

import (
	"context"
	"testing"
	"time"

	"backend/dto/request"
	"backend/enum"
	"backend/internal/audit"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/model"
)

type taskReader struct {
	ruleReader
	master model.SysTable
}

func (r taskReader) GetTable(_ context.Context, code string) (metadata.TableMetadata, error) {
	if code != r.master.TableCode {
		return metadata.TableMetadata{}, myerrors.ErrDataNotFound
	}
	return metadata.ProjectTable(r.master), nil
}

func taskFixture(t *testing.T) (documentFixture, func(string, ...any)) {
	f := ruleFixture(t)
	if err := f.db.AutoMigrate(&model.SysReminderReceipt{}); err != nil {
		t.Fatal(err)
	}
	f.ctx = audit.WithAuditSubject(f.ctx, audit.NewAuditSubject(7, "tester"))
	exec := func(statement string, args ...any) {
		t.Helper()
		if err := f.db.Exec(statement, args...).Error; err != nil {
			t.Fatal(err)
		}
	}
	exec("CREATE TABLE sys_table (table_code TEXT, state BOOLEAN, gmt_delete TIMESTAMP, form_layout TEXT)")
	exec("INSERT INTO sys_table VALUES ('doc_masters',true,NULL,?)", `{"flow":{"actions":[{"handlers":[]}]}}`)
	exec("CREATE TABLE sys_user (id INT,user_name TEXT,state BOOLEAN,gmt_delete TIMESTAMP)")
	exec("INSERT INTO sys_user VALUES (7,'tester',true,NULL)")
	exec("CREATE TABLE sys_role (id INT,name TEXT,state BOOLEAN,gmt_delete TIMESTAMP)")
	exec("INSERT INTO sys_role VALUES (9,'dispatch',true,NULL)")
	exec("CREATE TABLE sys_user_role (user_id INT,role_id INT)")
	exec("INSERT INTO sys_user_role VALUES (7,9)")
	common := "state BOOLEAN DEFAULT true,source_deleted BOOLEAN DEFAULT false,valid_from TIMESTAMP,valid_to TIMESTAMP,gmt_delete TIMESTAMP"
	exec("CREATE TABLE org_employee (id INT,user_id INT,employment_status TEXT," + common + ")")
	exec("CREATE TABLE org_unit (id INT,name TEXT,unit_type TEXT,status TEXT," + common + ")")
	exec("CREATE TABLE org_assignment (id INT,employee_id INT,org_unit_id INT,status TEXT," + common + ")")
	exec("INSERT INTO org_employee(id,user_id,employment_status) VALUES(42,7,'active')")
	exec("INSERT INTO org_unit(id,name,unit_type,status) VALUES(25,'finance','department','enabled')")
	exec("INSERT INTO org_assignment(id,employee_id,org_unit_id,status) VALUES(1,42,25,'enabled')")
	f.master.TableFields[1].InputType = enum.InputType
	flow := testDocumentFlow(11, 0)
	flow.Actions[0].ButtonCode = ""
	person := model.DocumentHandler{Kind: "user", ID: 7, Label: "tester"}
	role := model.DocumentHandler{Kind: "role", ID: 9, Label: "dispatch"}
	dept := model.DocumentHandler{Kind: "department", ID: 25, Label: "finance"}
	flow.Actions[0].Handlers = []model.DocumentHandler{role, person, dept}
	flow.Actions = append(flow.Actions, model.DocumentAction{Name: "reject", From: "open", To: "rejected", Handlers: []model.DocumentHandler{dept}})
	f.master.FormLayout.Flow = flow
	f.svc.metadataRuntime = taskReader{f.svc.metadataRuntime.(ruleReader), f.master}
	return f, exec
}

func TestDocumentTasks(t *testing.T) {
	f, exec := taskFixture(t)
	flow := f.master.FormLayout.Flow
	if err := validateHandlerReferences(f.db, f.master.FormLayout); err != nil {
		t.Fatal(err)
	}
	role := flow.Actions[0].Handlers[0]
	flow.Actions[0].Handlers[0].Label = "unrelated"
	if validateHandlerReferences(f.db, f.master.FormLayout) == nil {
		t.Fatal("accepted unrelated target on import")
	}
	flow.Actions[0].Handlers[0] = role
	exec("INSERT INTO doc_masters VALUES(123,'open'),(456,'closed')")
	allowed := true
	query := func(via string, want int) TaskPage {
		t.Helper()
		page, err := f.svc.DocumentTasks(f.ctx, TaskQuery{Page: 1, Via: via}, func(string, string, string) (bool, error) { return allowed, nil })
		if err != nil || page.Total != want || len(page.Items) != min(taskPageSize, want) {
			t.Fatalf("via=%q want %d: %+v %v", via, want, page, err)
		}
		return page
	}
	if item := query("", 1).Items[0]; item.ID != 123 || len(item.Actions) != 2 || item.Actions[0].Via != "role" {
		t.Fatalf("bad grouping: %+v", item)
	}
	query("user", 1)
	query("department", 1)
	query("role", 1)
	allowed = false
	query("", 0)
	allowed = true
	exec("UPDATE sys_role SET state=false")
	query("role", 0)
	exec("UPDATE org_assignment SET valid_to='2015-01-01'")
	query("department", 0)
	apply := func() error {
		return f.svc.TransitionDocument(f.ctx, f.master, 123, request.DocumentTransition{FieldID: 11, Name: "reject", From: "open", To: "rejected"}, false, func(string, string) error { return nil })
	}
	if err := apply(); err != myerrors.ErrPermissionDenied {
		t.Fatalf("expired assignment accepted: %v", err)
	}
	exec("UPDATE org_assignment SET valid_to=NULL")
	exec("UPDATE org_employee SET source_deleted=true")
	query("department", 0)
	exec("UPDATE org_employee SET source_deleted=false")
	if err := apply(); err != nil {
		t.Fatal(err)
	}
	query("", 0)
	for i := 1; i <= 21; i++ {
		exec("INSERT INTO doc_masters VALUES(?, 'open')", i)
	}
	query("", 21)
	grant := func(string, string, string) (bool, error) { return true, nil }
	page, err := f.svc.DocumentTasks(f.ctx, TaskQuery{Page: 2}, grant)
	if err != nil || page.Total != 21 || len(page.Items) != 1 || page.Items[0].ID != 1 {
		t.Fatalf("page two: %+v, %v", page, err)
	}
	page, err = f.svc.DocumentTasks(f.ctx, TaskQuery{Page: 1, RecordID: 2, TableCode: "doc_masters"}, grant)
	if err != nil || page.Total != 1 || page.Items[0].ID != 2 {
		t.Fatalf("per-record scope: %+v, %v", page, err)
	}
	exec("UPDATE sys_user SET state=false")
	query("", 0)
}

func TestReminderReappearsOnEscalation(t *testing.T) {
	f, _ := taskFixture(t)
	day := time.Date(2026, 12, 21, 10, 0, 0, 0, model.AppLocation())
	a := f.master.FormLayout.Flow.Actions[0]
	read := func(now time.Time) TaskReminder {
		t.Helper()
		hits := f.db.Raw("SELECT 42 AS id, '2026-12-21' AS due_on, false AS missing, '' AS changed")
		var row struct {
			Incident, Follow, Kind string
			PreviousID             int64
		}
		if err := withReminderStatus(f.db, hits, 7, 1, a, now, now.Format(time.DateOnly), "all").Scan(&row).Error; err != nil {
			t.Fatal(err)
		}
		info := TaskReminder{Follow: row.Follow, Kind: row.Kind}
		info.setReceipt(7, 1, 42, a.Name, row.Incident, row.PreviousID)
		return info
	}
	info := read(day)
	if info.Kind != "today" {
		t.Fatal(info)
	}
	info.receipt.Decision = "confirmed"
	if err := f.db.Create(&info.receipt).Error; err != nil {
		t.Fatal(err)
	}
	if read(day).Follow != "confirmed" {
		t.Fatal("confirmation lost")
	}
	overdue := read(day.AddDate(0, 0, 1))
	if overdue.Kind != "overdue" || overdue.Follow != "active" {
		t.Fatal(overdue)
	}
}

func TestReminderDecisions(t *testing.T) {
	f, exec := taskFixture(t)
	exec("INSERT INTO sys_user VALUES(8,'other',true,NULL)")
	exec("INSERT INTO sys_user_role VALUES(8,9)")
	exec("INSERT INTO doc_masters VALUES(1,'open'),(2,'open')")
	a := &f.master.FormLayout.Flow.Actions[0]
	a.RequireID = 2
	a.Reminder = &model.DocumentReminder{Missing: true}
	other := audit.WithAuditSubject(f.ctx, audit.NewAuditSubject(8, "other"))
	allowed := true
	grant := func(_, _, child string) (bool, error) { return child == "" || allowed, nil }
	query := func(ctx context.Context, status string, n int) TaskPage {
		t.Helper()
		p, err := f.svc.DocumentTasks(ctx, TaskQuery{Page: 1, Reminder: "all", Follow: status}, grant)
		if err != nil || p.Total != n || len(p.Items) != n {
			t.Fatalf("%s expected %d: %+v %v", status, n, p, err)
		}
		return p
	}
	item := query(f.ctx, "", 2).Items[0]
	req := ReminderDecision{TableCode: item.TableCode, RecordID: item.ID, Action: a.Name, Stamp: item.Reminder.Stamp, Decision: "confirmed"}
	follow := func(ctx context.Context, ok bool) {
		t.Helper()
		if err := f.svc.FollowReminder(ctx, req, grant); (err == nil) != ok {
			t.Fatalf("%s expected success %t, got %v", req.Decision, ok, err)
		}
	}
	follow(other, false)
	allowed = false
	follow(f.ctx, false)
	allowed = true
	follow(f.ctx, true)
	follow(f.ctx, false)
	query(other, "active", 2)
	query(f.ctx, "active", 1)
	req.Stamp = query(f.ctx, "confirmed", 1).Items[0].Reminder.Stamp
	req.Decision = "active"
	follow(f.ctx, true)
	req.Stamp = query(f.ctx, "active", 2).Items[0].Reminder.Stamp
	req.Decision = "later"
	follow(f.ctx, true)
	if query(f.ctx, "later", 1).Items[0].Reminder.UntilTime <= model.Now().Unix() {
		t.Fatal("not snoozed")
	}
	history := func(ctx context.Context, expected int) {
		t.Helper()
		p, err := f.svc.DocumentTasks(ctx, TaskQuery{Page: 1, TableCode: req.TableCode, RecordID: req.RecordID, Action: req.Action, Reminder: "all", Follow: "all", History: true}, grant)
		if err != nil || p.Total != 1 || len(p.Items[0].Reminder.History) != expected {
			t.Fatalf("bad history %+v %v", p, err)
		}
		if expected > 0 && p.Items[0].Reminder.History[0].Decision != "later" {
			t.Fatal("wrong order")
		}
	}
	history(f.ctx, 3)
	history(other, 0)
	exec("UPDATE sys_reminder_receipt SET until_time=1 WHERE decision='later'")
	req.Stamp = query(f.ctx, "active", 2).Items[0].Reminder.Stamp
	query(f.ctx, "later", 0)
	req.Decision = "confirmed"
	follow(f.ctx, true)
	a.Reminder = &model.DocumentReminder{Missing: true}
	a.To = "adjusted"
	req.Stamp = query(f.ctx, "active", 2).Items[0].Reminder.Stamp
	exec("INSERT INTO doc_lines(id,master_id,label) VALUES(1,?,'done')", req.RecordID)
	follow(f.ctx, false)
	query(f.ctx, "all", 1)
}

func TestDocumentReminders(t *testing.T) {
	f, exec := taskFixture(t)
	exec("ALTER TABLE doc_masters ADD COLUMN target DATE")
	show := true
	f.master.TableFields = append(f.master.TableFields, model.SysTableField{Basic: model.Basic{Id: 19, State: true}, TableId: 1, FieldCode: "target", FieldType: enum.DateFieldType, IsListShow: true, DetailVisible: &show})
	flow := f.master.FormLayout.Flow
	action := &flow.Actions[0]
	action.RequireID = 2
	action.Reminder = &model.DocumentReminder{Deadline: true, FieldID: 19, Days: 2, Advance: 1, Missing: true}
	noHandler := *action
	noHandler.Handlers = nil
	if _, err := reminderField(noHandler, metadata.ProjectTable(f.master)); err == nil {
		t.Fatal("missing handler")
	}
	show = false
	if _, err := reminderField(*action, metadata.ProjectTable(f.master)); err == nil {
		t.Fatal("hidden date exposed")
	}
	show = true
	f.svc.metadataRuntime = taskReader{f.svc.metadataRuntime.(taskReader).ruleReader, f.master}
	now := model.Now().In(model.AppLocation())
	for i := 1; i <= 4; i++ {
		exec("INSERT INTO doc_masters VALUES(?, 'open', ?)", i, now.AddDate(0, 0, i-4).Format(time.DateOnly))
	}
	exec("INSERT INTO doc_lines(id,master_id,label) VALUES(1,2,'row'),(2,3,'row'),(3,4,'row')")
	allowed := true
	check := func(filter string, want int) TaskPage {
		t.Helper()
		res, e := f.svc.DocumentTasks(f.ctx, TaskQuery{Page: 1, Reminder: filter, Via: "role"}, func(_, _, child string) (bool, error) { return child == "" || allowed, nil })
		if e != nil || res.Total != want || len(res.Items) != want {
			t.Fatalf("%s %+v %v", filter, res, e)
		}
		return res
	}
	check("", 4)
	all := check("all", 3)
	if r := all.Items[0].Reminder; r.Kind != "overdue" || r.Missing != "doc_lines" {
		t.Fatalf("expected one reminder with two causes: %+v", r)
	}
	for _, filter := range []string{"today", "overdue", "upcoming", "missing"} {
		check(filter, 1)
	}
	allowed = false
	check("all", 0)
	allowed = true
	exec("INSERT INTO doc_lines(id,master_id,label) VALUES(4,1,'added')")
	check("missing", 0)
	check("all", 3)
	exec("UPDATE doc_masters SET label='closed' WHERE id=1")
	check("all", 2)
	exec("UPDATE sys_role SET state=false")
	check("all", 0)
	for _, r := range []model.DocumentReminder{{Deadline: true, FieldID: 11}, {Deadline: true, FieldID: 19, Advance: -1}, {Deadline: true, FieldID: 19, Days: 3651}, {Missing: true}, {}} {
		bad := *action
		bad.RequireID = 0
		bad.Reminder = &r
		if _, err := reminderField(bad, metadata.ProjectTable(f.master)); err == nil {
			t.Fatal("invalid reminder", r)
		}
	}
}

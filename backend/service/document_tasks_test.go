package service

import (
	"context"
	"testing"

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

func TestDocumentTasks(t *testing.T) {
	f := ruleFixture(t)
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
	if err := validateHandlerReferences(f.db, f.master.FormLayout); err != nil {
		t.Fatal(err)
	}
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

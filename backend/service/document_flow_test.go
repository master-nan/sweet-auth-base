package service

import (
	"backend/dto/request"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	testutil "backend/internal/test"
	"backend/model"
	"strings"
	"testing"
)

func testDocumentFlow(field, relation int) *model.DocumentFlow {
	return &model.DocumentFlow{Enabled: true, FieldID: field, Initial: "open", Actions: []model.DocumentAction{
		{Name: "close", From: "open", To: "closed", RequireID: relation, ButtonCode: "orders_close"},
		{Name: "return", From: "closed", To: "open"},
	}}
}

func TestDocumentFlowTransaction(t *testing.T) {
	f := ruleFixture(t)
	f.master.TableFields[1].InputType = enum.InputType
	f.master.FormLayout.Flow = testDocumentFlow(11, f.fees.Relation.Id)
	empty := request.DocumentChanges{}
	if _, err := f.save(0, "closed", empty, empty); err == nil {
		t.Fatal("forged initial state")
	}
	id, err := f.svc.SaveDocument(f.ctx, f.master, 0, map[string]any{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.save(id, "closed", empty, empty); err == nil {
		t.Fatal("direct update bypass")
	}
	req := request.DocumentTransition{FieldID: 11, Name: "close", From: "open", To: "closed"}
	allowed := false
	run := func() error {
		return f.svc.TransitionDocument(f.ctx, f.master, id, req, false, func(code, child string) error {
			if code != "orders_close" || child != "doc_fees" {
				t.Fatal("wrong permission")
			}
			if !allowed {
				return myerrors.ErrPermissionDenied
			}
			return nil
		})
	}
	if err = run(); err != myerrors.ErrPermissionDenied {
		t.Fatalf("permission bypass: %v", err)
	}
	allowed = true
	if err = run(); err == nil || !strings.Contains(err.Error(), "doc_fees") {
		t.Fatalf("missing lines: %v", err)
	}
	fee := request.DocumentChanges{Added: []map[string]any{{"label": "tax", "amount": "2.20"}}}
	_, err = f.save(id, "open", request.DocumentChanges{Added: []map[string]any{{"label": "income", "amount": "4.00"}}}, fee)
	if err != nil {
		t.Fatal(err)
	}
	req.To = "forged"
	if err = run(); err == nil {
		t.Fatal("unconfigured action accepted")
	}
	req.To = "closed"
	if err = f.db.Exec("UPDATE doc_fees SET amount = '8.00'").Error; err != nil {
		t.Fatal(err)
	}
	if err = run(); err == nil || !strings.Contains(err.Error(), "超额") {
		t.Fatalf("rule bypass: %v", err)
	}
	if err = f.db.Exec("UPDATE doc_fees SET amount = '2.20'").Error; err != nil {
		t.Fatal(err)
	}
	if err = run(); err != nil {
		t.Fatal(err)
	}
	if err = run(); err == nil {
		t.Fatal("duplicate action")
	}
	if _, err = f.save(id, "closed", empty, fee); err == nil || !strings.Contains(err.Error(), "锁定") {
		t.Fatalf("no lock: %v", err)
	}
	page, err := f.svc.DocumentHistory(f.ctx, f.master, id, DocumentHistoryQuery{}, allowHistory)
	if err != nil || len(page.Items) != 3 {
		t.Fatalf("unexpected history %+v %v", page, err)
	}
	row := page.Items[0].Changes[0]
	if row.Transition != "close" || *row.Fields[0].Before != "open" || *row.Fields[0].After != "closed" {
		t.Fatalf("bad transition: %+v", row)
	}
}

func TestStateProtection(t *testing.T) {
	f := newDocumentFixture(t, testutil.OpenSQLite(t))
	field := &f.master.TableFields[1]
	field.Basic = model.Basic{Id: 11, State: true}
	field.TableId, field.InputType = f.master.Id, enum.InputType
	flow := testDocumentFlow(11, 0)
	flow.Protections = []model.DocumentProtection{{State: "closed", DenyEdit: true, DenyDelete: true}}
	f.master.FormLayout = &model.FormLayout{Flow: flow}
	if err := f.db.Exec("INSERT INTO doc_masters(id,label) VALUES(1,'open'), (2,'closed')").Error; err != nil {
		t.Fatal(err)
	}
	before := f.snapshot(t)
	expect := func(err error, message string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error(), message) {
			t.Fatalf("expected %s, got %v", message, err)
		}
	}
	_, err := f.svc.SaveDocument(f.ctx, f.master, 2, map[string]any{"label": "open"}, nil)
	expect(err, "禁止编辑")
	add := request.DocumentChanges{Added: []map[string]any{{"label": "line"}}}
	_, err = f.save(2, "closed", add, request.DocumentChanges{})
	expect(err, "禁止编辑")
	expect(f.svc.DeleteWithDataPermission(f.ctx, f.master, 2), "禁止删除")
	expect(f.svc.BatchDeleteWithDataPermission(f.ctx, f.master, []int{1, 2}), "禁止删除")
	f.assertUnchanged(t, before)

	// Only an authorized configured action may take a protected record back to open.
	back := request.DocumentTransition{FieldID: 11, Name: "return", From: "closed", To: "open"}
	if err := f.svc.TransitionDocument(f.ctx, f.master, 2, back, false, nil); err != myerrors.ErrPermissionDenied {
		t.Fatal(err)
	}
	if err := f.svc.TransitionDocument(f.ctx, f.master, 2, back, false, func(string, string) error { return nil }); err != nil {
		t.Fatal(err)
	}
	flow.Protections = []model.DocumentProtection{{State: "open", DenyDelete: true}}
	if _, err = f.save(2, "open", add, request.DocumentChanges{}); err != nil {
		t.Fatal(err)
	}
	expect(f.svc.DeleteWithDataPermission(f.ctx, f.master, 1), "禁止删除")
	flow.Protections = []model.DocumentProtection{{State: "open", DenyEdit: true}}
	if err := f.svc.DeleteWithDataPermission(f.ctx, f.master, 1); err != nil {
		t.Fatal(err)
	}
	flow.Enabled = false
	if _, err := f.save(2, "edited", request.DocumentChanges{}, request.DocumentChanges{}); err != nil {
		t.Fatal(err)
	}
}

func TestFlowConfigurationAndTransfer(t *testing.T) {
	const id = 123001
	s, db := moduleFixture(t, id-1, true)
	ctx := testUserContext()
	current, err := currentDesign(db, id, false)
	if err != nil {
		t.Fatal(err)
	}
	current.Layout.Flow = testDocumentFlow(id+10, id+30)
	current.Layout.Flow.Protections = []model.DocumentProtection{{State: "closed", DenyEdit: true}}
	if err = s.updateFormLayout(ctx, id, &request.FormLayoutEdit{Layout: *current.Layout}); err != nil {
		t.Fatal(err)
	}
	diff, err := s.CompareDesignVersions(ctx, id, 1, 2)
	if err != nil || !diff.Compatible || len(diff.Changes) == 0 {
		t.Fatalf("diff: %+v %v", diff, err)
	}
	hasProtection := false
	for _, change := range diff.Changes {
		if change.Key == "deny_edit" && change.Object == "closed" {
			hasProtection = true
		}
		if change.Area != "flow" {
			t.Fatalf("unrelated diff: %+v", change)
		}
	}
	if !hasProtection {
		t.Fatal("protection missing from diff")
	}
	if err := s.metadataRuntime.CheckDocumentOwner(ctx, id+1, 0); err == nil || !strings.Contains(err.Error(), "状态保护") {
		t.Fatal("standalone child write", err)
	}
	if err := s.metadataRuntime.CheckDocumentOwner(ctx, id+1, id); err != nil {
		t.Fatal(err)
	}
	pkg, err := s.ExportDesign(ctx, id, "")
	if err != nil {
		t.Fatal(err)
	}
	_, targetDB := moduleFixture(t, 991000, false)
	dest, err := readDesign(targetDB, 991001, false, "")
	if err != nil {
		t.Fatal(err)
	}
	layout, err := dest.translate(pkg.Layout, false)
	if err != nil || layout.Flow.FieldID != 991011 || layout.Flow.Actions[0].RequireID != 991031 || layout.Flow.Actions[0].ButtonCode != "orders_close" {
		t.Fatalf("flow not remapped: %+v %v", layout, err)
	}
	if err = dest.validate(layout); err != nil {
		t.Fatal(err)
	}
	if len(layout.Flow.Protections) != 1 || layout.Flow.Protections[0] != current.Layout.Flow.Protections[0] {
		t.Fatal("protection not transferred")
	}
	check, err := s.CompareDesignVersions(ctx, id, 0, 1)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.SaveDesignVersion(ctx, id, request.DesignVersionEdit{Mode: "restore", Number: 1, Revision: check.Revision}); err != nil {
		t.Fatal(err)
	}
	restored, err := currentDesign(db, id, false)
	if err != nil || restored.Layout.Flow != nil {
		t.Fatal("old layout not restored")
	}
}

func TestDocumentFlowRejectsBrokenBindings(t *testing.T) {
	f := newDocumentFixture(t, testutil.OpenSQLite(t))
	field := &f.master.TableFields[1]
	field.Basic = model.Basic{Id: 11, State: true}
	field.TableId = 1
	field.InputType = enum.InputType
	for _, change := range []func(*model.DocumentFlow){
		func(flow *model.DocumentFlow) { flow.FieldID = 99 },
		func(flow *model.DocumentFlow) { flow.Actions[0].RequireID = 99 },
		func(flow *model.DocumentFlow) { flow.Actions[0].To = "open" },
		func(flow *model.DocumentFlow) { flow.Actions[1].Name = "close" },
		func(flow *model.DocumentFlow) { flow.Initial = "unreachable" },
		func(flow *model.DocumentFlow) {
			flow.Protections = []model.DocumentProtection{{State: "unknown", DenyEdit: true}}
		},
		func(flow *model.DocumentFlow) { flow.Protections = []model.DocumentProtection{{State: "closed"}} },
		func(flow *model.DocumentFlow) {
			flow.Protections = []model.DocumentProtection{{State: "open", DenyEdit: true}, {State: "open", DenyDelete: true}}
		},
		func(flow *model.DocumentFlow) { field.IsUpdateReadonly = true },
	} {
		flow := testDocumentFlow(11, 2)
		change(flow)
		if _, err := validateDocumentFlow(flow, metadata.ProjectTable(f.master), nil); err == nil {
			t.Fatalf("invalid flow accepted: %+v", flow)
		}
	}
}

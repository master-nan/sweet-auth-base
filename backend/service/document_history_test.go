package service

import (
	"backend/dto/request"
	"backend/internal/datapermission"
	"backend/internal/metadata"
	testutil "backend/internal/test"
	"backend/model"
	"context"
	"encoding/json"
	"strconv"
	"strings"
	"testing"
)

func allowHistory(string) (bool, error) { return true, nil }

func TestDocumentHistoryTracksSavedValuesAndCurrentVisibility(t *testing.T) {
	f := ruleFixture(t)
	id, err := f.save(0, "client", request.DocumentChanges{Added: []map[string]any{
		{"amount": "100.25"}, {"label": "remove", "amount": "3.00"},
	}}, request.DocumentChanges{})
	if err != nil {
		t.Fatal(err)
	}
	read := func(allow func(string) (bool, error)) []historyEvent {
		t.Helper()
		p, err := f.svc.DocumentHistory(f.ctx, f.master, id, DocumentHistoryQuery{}, allow)
		if err != nil {
			t.Fatal(err)
		}
		return p.Items
	}
	items := read(allowHistory)
	if len(items) != 1 || !items[0].Created || items[0].Actor != "generalization-test" || len(items[0].Changes) != 3 {
		t.Fatalf("create: %+v", items)
	}
	first, second := items[0].Changes[1], items[0].Changes[2]
	if first.Action != "create" || first.Label != "client" || len(first.Fields) != 2 || *first.Fields[0].After != "client" || first.Fields[0].Before != nil {
		t.Fatalf("expected rule-filled value, not foreign key: %+v", first)
	}
	_, err = f.save(id, "updated", request.DocumentChanges{
		Updated: []request.DocumentUpdate{{ID: first.RowID, Data: map[string]any{"amount": "200.50"}}},
		Deleted: []int{second.RowID},
	}, request.DocumentChanges{Added: []map[string]any{{"label": "shipping", "amount": "10.00"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = f.save(id, "updated", request.DocumentChanges{}, request.DocumentChanges{}); err != nil {
		t.Fatal(err)
	}
	if _, err = f.save(id, "blocked", request.DocumentChanges{}, request.DocumentChanges{Added: []map[string]any{{"label": "over", "amount": "300.00"}}}); err == nil {
		t.Fatal("invalid document accepted")
	}
	items = read(allowHistory)
	if len(items) != 2 || items[0].Created || len(items[0].Changes) != 4 {
		t.Fatalf("edit, no-op, reject: %+v", items)
	}
	changes := items[0].Changes
	if changes[0].RelationID != 0 || changes[1].RelationID != f.lines.Relation.Id ||
		changes[2].RelationID != f.lines.Relation.Id || changes[3].RelationID != f.fees.Relation.Id {
		t.Fatalf("unexpected history relations: %+v", changes)
	}
	if *changes[0].Fields[0].Before != "client" || *changes[0].Fields[0].After != "updated" ||
		changes[1].Action != "update" || len(changes[1].Fields) != 1 || *changes[1].Fields[0].Before != "100.25" || *changes[1].Fields[0].After != "200.50" ||
		changes[2].Action != "delete" || *changes[2].Fields[0].Before != "remove" || changes[2].Fields[0].After != nil ||
		changes[3].Action != "create" || changes[3].Tab != "doc_fees" {
		t.Fatalf("bad diff: %+v", changes)
	}

	no := false
	f.master.TableFields[1].DetailVisible = &no
	if got := read(func(string) (bool, error) { return false, nil }); len(got) != 0 {
		t.Fatalf("hidden changes leaked: %+v", got)
	}
	f.lines.Table.TableFields[1].DetailVisible = &no
	f.svc.metadataRuntime = ruleReader{children: map[int]metadata.TableMetadata{2: metadata.ProjectTable(f.lines.Table), 3: metadata.ProjectTable(f.fees.Table)}}
	f.master.TableRelations = f.master.TableRelations[:1]
	out, err := json.Marshal(read(allowHistory))
	if err != nil || strings.Contains(string(out), "client") || strings.Contains(string(out), "remove") || strings.Contains(string(out), "shipping") || !strings.Contains(string(out), "200.50") {
		t.Fatalf("recheck label, field and tab: %s / %v", out, err)
	}
	f.master.TableRelations[0].ForeignKey = "changed"
	if len(read(allowHistory)) != 0 {
		t.Fatal("remapped tab exposed previous data")
	}
}

func TestDocumentHistoryLineScopeAndCursor(t *testing.T) {
	f := ruleFixture(t)
	f.master.FormLayout = nil
	for _, sql := range []string{
		"INSERT INTO doc_masters VALUES (10, 'first')",
		"INSERT INTO doc_lines VALUES (11, 10, 'one', '1.00'), (12, 10, 'two', '2.00')",
		"INSERT INTO doc_fees VALUES (11, 10, 'another tab', '1.00')",
	} {
		if err := f.db.Exec(sql).Error; err != nil {
			t.Fatal(err)
		}
	}
	change := func(id int, label string) request.DocumentUpdate {
		return request.DocumentUpdate{ID: id, Data: map[string]any{"label": label}}
	}
	_, err := f.save(10, "changed",
		request.DocumentChanges{Updated: []request.DocumentUpdate{change(11, "match"), change(12, "other")}},
		request.DocumentChanges{Updated: []request.DocumentUpdate{change(11, "same id")}})
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < historyPageSize; i++ {
		if _, err := f.svc.SaveDocument(f.ctx, f.master, 10, map[string]any{"label": strconv.Itoa(i)}, nil); err != nil {
			t.Fatal(err)
		}
	}
	filter := DocumentHistoryQuery{RelationID: f.lines.Relation.Id, RowID: 11}
	page, err := f.svc.DocumentHistory(f.ctx, f.master, 10, filter, allowHistory)
	if err != nil || len(page.Items) != 0 || page.Next == "" {
		t.Fatalf("missing cursor across unrelated changes: %+v %v", page, err)
	}
	filter.Before, err = strconv.Atoi(page.Next)
	if err != nil {
		t.Fatal(err)
	}
	page, err = f.svc.DocumentHistory(f.ctx, f.master, 10, filter, allowHistory)
	if err != nil || page.Next != "" || len(page.Items) != 1 || len(page.Items[0].Changes) != 1 ||
		page.Items[0].Changes[0].Label != "match" {
		t.Fatalf("mixed lines: %+v %v", page, err)
	}
	page, err = f.svc.DocumentHistory(f.ctx, f.master, 10, filter, func(string) (bool, error) { return false, nil })
	if err != nil || len(page.Items) != 0 {
		t.Fatalf("denied tab returned changes: %+v %v", page, err)
	}
	for _, bad := range []DocumentHistoryQuery{{RelationID: 2}, {RowID: 11}, {RelationID: 2, RowID: -1}} {
		if _, err := f.svc.DocumentHistory(f.ctx, f.master, 10, bad, allowHistory); err == nil {
			t.Fatalf("invalid filter returned document history: %+v", bad)
		}
	}
}

func TestDocumentHistoryRollbackAndCursor(t *testing.T) {
	f := newDocumentFixture(t, testutil.OpenSQLite(t))
	f.seedTwoDocuments(t)
	for i := 0; i <= historyPageSize; i++ {
		_, err := f.svc.SaveDocument(f.ctx, f.master, 10, map[string]any{"label": strconv.Itoa(i)}, nil)
		if err != nil {
			t.Fatal(err)
		}
	}
	read := func(id, before int) DocumentHistoryPage {
		t.Helper()
		p, err := f.svc.DocumentHistory(f.ctx, f.master, id, DocumentHistoryQuery{Before: before}, allowHistory)
		if err != nil {
			t.Fatal(err)
		}
		return p
	}
	page := read(10, 0)
	cursor, err := strconv.Atoi(page.Next)
	if err != nil || len(page.Items) != historyPageSize || page.Items[len(page.Items)-1].ID != cursor {
		t.Fatalf("bad first page: %+v", page)
	}
	last := read(10, cursor)
	if last.Next != "" || len(last.Items) != 1 || *last.Items[0].Changes[0].Fields[0].After != "0" || len(read(20, 0).Items) != 0 {
		t.Fatal("cursor skipped, duplicated or mixed records")
	}
	if _, err := f.svc.DocumentHistory(f.ctx, f.master, 999, DocumentHistoryQuery{}, allowHistory); err == nil {
		t.Fatal("missing record bypassed detail check")
	}
	before := f.snapshot(t)
	if err := f.db.Migrator().DropTable(&model.SysDocumentHistory{}); err != nil {
		t.Fatal(err)
	}
	_, err = f.save(10, "rollback", request.DocumentChanges{Deleted: []int{11}}, request.DocumentChanges{})
	if err == nil {
		t.Fatal("document saved without history")
	}
	f.assertUnchanged(t, before)
}

func TestDocumentHistoryRechecksRowPermissions(t *testing.T) {
	f := ruleFixture(t)
	f.master.FormLayout = nil
	if err := f.db.Exec("ALTER TABLE doc_lines ADD COLUMN owner_org_id BIGINT").Error; err != nil {
		t.Fatal(err)
	}
	id, err := f.save(0, "master", request.DocumentChanges{Added: []map[string]any{{"label": "visible", "amount": "1.00"}, {"label": "hidden", "amount": "2.00"}}}, request.DocumentChanges{})
	if err != nil {
		t.Fatal(err)
	}
	if err = f.db.Exec("UPDATE doc_lines SET owner_org_id = CASE WHEN label='visible' THEN 11 ELSE 99 END").Error; err != nil {
		t.Fatal(err)
	}
	owner := lowCodeRuntimeTestTable().TableFields[0]
	owner.TableId = f.lines.Table.Id
	f.lines.Table.TableFields = append(f.lines.Table.TableFields, owner)
	f.svc.metadataRuntime = ruleReader{children: map[int]metadata.TableMetadata{2: metadata.ProjectTable(f.lines.Table)}}
	runtime := f.svc.permissionRuntime
	restricted := f.lines.Table.Id
	runtime.findResources = func(_ context.Context, tableID int) ([]model.DataResource, error) {
		if tableID != restricted {
			return nil, nil
		}
		return []model.DataResource{lowCodeRuntimeResource(tableID, true)}, nil
	}
	runtime.findOwnerships = func(_ context.Context, resource int) ([]model.DataOwnershipField, error) {
		return []model.DataOwnershipField{lowCodeRuntimeOwnership(resource)}, nil
	}
	runtime.buildSubject = func(_ context.Context, user int) (datapermission.SubjectContext, error) {
		return lowCodeRuntimeSubject(t, user), nil
	}
	runtime.resolveScope = func(_ context.Context, in datapermission.ResolverInput) (datapermission.DataScopeResult, error) {
		return lowCodeRuntimeFilteredResult(t, in.ResourceCode(), in.Operation()), nil
	}
	read := func() (DocumentHistoryPage, error) {
		return f.svc.DocumentHistory(f.ctx, f.master, id, DocumentHistoryQuery{}, allowHistory)
	}
	p, err := read()
	if err != nil || len(p.Items) != 1 || len(p.Items[0].Changes) != 2 || p.Items[0].Changes[1].Label != "visible" {
		t.Fatalf("filtered lines: %+v %v", p, err)
	}
	summary, err := f.svc.ReadDocumentSummary(f.ctx, f.lines, map[string]any{"id": id})
	if err != nil || summary.Count != 1 || summary.Amount != "1.0" && summary.Amount != "1" || p.Items[0].Changes[1].Position != 1 {
		t.Fatalf("summary and location must exclude hidden rows: %+v %+v %v", summary, p, err)
	}
	var hiddenID int
	if err := f.db.Table("doc_lines").Select("id").Where("label = ?", "hidden").Scan(&hiddenID).Error; err != nil {
		t.Fatal(err)
	}
	filter := DocumentHistoryQuery{RelationID: f.lines.Relation.Id, RowID: hiddenID}
	hidden, err := f.svc.DocumentHistory(f.ctx, f.master, id, filter, allowHistory)
	if err != nil || len(hidden.Items) != 0 {
		t.Fatalf("explicit row ID bypassed data rights: %+v %v", hidden, err)
	}
	master := map[string]any{"id": id}
	if found, err := f.svc.hasVisibleDocumentRow(f.ctx, f.lines, master); err != nil || !found {
		t.Fatalf("required visible line missed: %v %v", found, err)
	}
	if err := f.db.Exec("UPDATE doc_lines SET owner_org_id = 99").Error; err != nil {
		t.Fatal(err)
	}
	if found, err := f.svc.hasVisibleDocumentRow(f.ctx, f.lines, master); err != nil || found {
		t.Fatalf("hidden rows must not satisfy transition requirements: %v %v", found, err)
	}
	if err = f.db.Exec("ALTER TABLE doc_masters ADD COLUMN owner_org_id BIGINT DEFAULT 99").Error; err != nil {
		t.Fatal(err)
	}
	restricted = f.master.Id
	owner.TableId = restricted
	f.master.TableFields = append(f.master.TableFields, owner)
	if _, err = read(); err == nil {
		t.Fatal("filtered master still accessible")
	}
}

func TestHistoryExcludesSecretsAndDistinguishesNull(t *testing.T) {
	var history documentChanges
	section := DocumentSection{}
	for _, key := range []string{"id", "gmt_modify", "password", "client_secret", "history_payload", "field", "zero"} {
		section.Table.TableFields = append(section.Table.TableFields, model.SysTableField{FieldCode: key, IsUpdateShow: true})
	}
	history.record(section, 1, map[string]any{"field": nil}, map[string]any{"id": 5, "password": "private", "client_secret": "private", "history_payload": "private", "gmt_modify": "private", "field": "", "zero": 0})
	if len(history) != 1 || len(history[0].Fields) != 2 || history[0].Fields[0].Before != nil || *history[0].Fields[0].After != "" || *history[0].Fields[1].After != "0" {
		t.Fatalf("bad delta: %+v", history)
	}
}

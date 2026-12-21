package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/metadata"
	testutil "backend/internal/test"
	"backend/model"
	"context"
	"strings"
	"testing"
)

type ruleReader struct {
	metadata.RuntimeReader
	children map[int]metadata.TableMetadata
}

func (r ruleReader) ListTables(context.Context) ([]metadata.TableMetadata, error) {
	var tables []metadata.TableMetadata
	for _, t := range r.children {
		tables = append(tables, t)
	}
	return tables, nil
}

func (r ruleReader) GetTableByID(_ context.Context, id int) (metadata.TableMetadata, error) {
	return r.children[id], nil
}

func ruleFixture(t *testing.T) documentFixture {
	t.Helper()
	f := newDocumentFixture(t, testutil.OpenSQLite(t))
	children := map[int]metadata.TableMetadata{}
	for _, s := range []*DocumentSection{&f.lines, &f.fees} {
		if err := f.db.Exec("ALTER TABLE " + s.Table.TableCode + " ADD COLUMN amount TEXT").Error; err != nil {
			t.Fatal(err)
		}
		s.Table.TableFields = append(s.Table.TableFields, model.SysTableField{FieldCode: "amount", FieldType: enum.DecimalFieldType, NumericPrecision: 16, NumericScale: 2, IsInsertShow: true, IsUpdateShow: true})
		s.Relation.AmountField = "amount"
	}
	for _, m := range []*model.SysTable{&f.master, &f.lines.Table, &f.fees.Table} {
		for i := range m.TableFields {
			m.TableFields[i].TableId = m.Id
			m.TableFields[i].Basic = model.Basic{Id: m.Id*10 + i, State: true}
		}
		children[m.Id] = metadata.ProjectTable(*m)
	}
	f.svc.metadataRuntime = ruleReader{children: children}
	f.master.TableRelations = []model.SysTableRelation{f.lines.Relation, f.fees.Relation}
	f.master.FormLayout = &model.FormLayout{Rules: []model.DocumentRule{
		{Kind: "lock", Name: "锁定", Enabled: true, RelationID: 3, SourceID: 11, Match: "closed"},
		{Kind: "fill", Name: "带入", Enabled: true, SourceID: 11, RelationID: 2, FieldID: 21},
		{Kind: "validate", Name: "费用", Enabled: true, Metric: "amount", LeftID: 3, RightID: 2, Operation: "block", Message: "超额"},
	}}
	return f
}

func TestDocumentRuleTransaction(t *testing.T) {
	f := ruleFixture(t)
	id, err := f.save(0, "client", request.DocumentChanges{Added: []map[string]any{{"amount": "0.1"}, {"amount": "0.2", "label": "manual"}}}, request.DocumentChanges{Added: []map[string]any{{"amount": "0.30", "label": "fee"}}})
	if err != nil {
		t.Fatal(err)
	}
	rows, err := f.svc.ReadDocumentRows(f.ctx, f.lines, map[string]any{"id": id}, true)
	if err != nil || len(rows) != 2 || rows[0]["label"] != "client" || rows[1]["label"] != "manual" {
		t.Fatalf("fill: %v %v", rows, err)
	}
	fee := f.fees
	fee.Changes.Added = []map[string]any{{"label": "extra", "amount": "0.01"}}
	save := func(state string, confirmed bool) error {
		_, e := f.svc.SaveDocumentConfirmed(f.ctx, f.master, id, map[string]any{"label": state}, []DocumentSection{fee}, confirmed)
		return e
	}
	if err := save("changed", true); err == nil || !strings.Contains(err.Error(), "超额") {
		t.Fatalf("expected hard block: %v", err)
	}
	var count int64
	var label string
	f.db.Table("doc_fees").Count(&count)
	f.db.Table("doc_masters").Select("label").Scan(&label)
	if count != 1 || label != "client" {
		t.Fatalf("failed rollback %v %v", count, label)
	}
	f.master.FormLayout.Rules[2].Operation = "warn"
	if save("changed", false) == nil {
		t.Fatal("warning bypassed")
	}
	if err := save("changed", true); err != nil {
		t.Fatal(err)
	}
	if err := save("closed", true); err == nil || !strings.Contains(err.Error(), "锁定") {
		t.Fatalf("missing final state lock: %v", err)
	}
	if _, err := f.svc.SaveDocumentConfirmed(f.ctx, f.master, id, map[string]any{"label": "closed"}, nil, true); err != nil {
		t.Fatal(err)
	}
	if err := save("opened", true); err == nil || !strings.Contains(err.Error(), "锁定") {
		t.Fatal("original lock bypassed")
	}
}

func TestRuleReferencesAndProducts(t *testing.T) {
	f := ruleFixture(t)
	for _, r := range []model.DocumentRule{
		{Kind: "fill", Name: "wrong table", SourceID: 11, RelationID: 3, FieldID: 21},
		{Kind: "lock", Name: "invalid master", SourceID: 21, RelationID: 3, Match: "x"},
		{Kind: "validate", Name: "invalid sum", LeftID: 2, RightID: 99, Metric: "amount", Operation: "block", Message: "x"},
		{Kind: "script", Name: "invalid type"},
	} {
		r.Enabled = true
		f.master.FormLayout.Rules = []model.DocumentRule{r}
		if _, err := f.svc.resolveDocumentRules(f.ctx, f.master); err == nil {
			t.Fatalf("accepted %+v", r)
		}
	}
	v, err := sumDocumentRows([]map[string]any{{"q": "1.5", "p": "0.03"}}, model.SysTableRelation{QuantityField: "q", PriceField: "p"}, "amount")
	if err != nil || v.FloatString(3) != "0.045" {
		t.Fatalf("sum %v %v", v, err)
	}
}

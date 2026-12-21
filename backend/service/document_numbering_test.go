package service

import (
	"encoding/json"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"

	"backend/dto/request"
	"backend/enum"
	"backend/internal/metadata"
	testutil "backend/internal/test"
	"backend/model"
	"gorm.io/gorm"
)

func numberedFixture(t *testing.T, db *gorm.DB) documentFixture {
	t.Helper()
	f := newDocumentFixture(t, db)
	if err := db.AutoMigrate(&model.SysDocumentSequence{}); err != nil {
		t.Fatal(err)
	}
	for i := range f.master.TableFields {
		field := &f.master.TableFields[i]
		field.TableId = f.master.Id
		field.Basic = model.Basic{Id: 10 + i, State: true}
	}
	f.master.TableFields[1].InputType = enum.InputType
	f.master.FormLayout = &model.FormLayout{Numbering: &model.DocumentNumbering{Enabled: true, FieldID: 11, Prefix: "YD", DateFormat: "none", Reset: "none", Digits: 4, AllowManual: true}}
	return f
}

func TestNumberWithSaveAndReplay(t *testing.T) {
	f := numberedFixture(t, testutil.OpenSQLite(t))
	label := func(id int) string {
		var s string
		if err := f.db.Table("doc_masters").Where("id = ?", id).Pluck("label", &s).Error; err != nil {
			t.Fatal(err)
		}
		return s
	}
	id, err := f.submit(0, "manual-001", "", "YD0001")
	if err != nil || label(id) != "YD0001" {
		t.Fatal(err)
	}
	bad := request.DocumentChanges{Added: []map[string]any{{"label": "same"}, {"label": "same"}}}
	if _, err = f.save(0, "", request.DocumentChanges{}, bad); err == nil || !strings.Contains(err.Error(), "组合") {
		t.Fatal(err)
	}
	id, err = f.submit(0, "retry-001", "", "")
	if err != nil || label(id) != "YD0002" {
		t.Fatal(id, err)
	}
	if again, err := f.submit(0, "retry-001", "", ""); err != nil || again != id {
		t.Fatal(again, err)
	}
	if _, err = f.svc.SaveDocument(f.ctx, f.master, id, map[string]any{"label": "changed"}, nil); err == nil || label(id) != "YD0002" {
		t.Fatal("number changed", err)
	}
	f.master.FormLayout.Numbering.AllowManual = false
	if _, err = f.submit(0, "manual-002", "", "manual"); err == nil {
		t.Fatal("manual number accepted")
	}
	last, err := f.submit(0, "retry-002", "", "")
	if err != nil || label(last) != "YD0003" {
		t.Fatal(last, err)
	}
}

func TestNumberPeriodsAndLimit(t *testing.T) {
	f := numberedFixture(t, testutil.OpenSQLite(t))
	n := f.master.FormLayout.Numbering
	n.Reset, n.DateFormat, n.Digits = "day", "day", 2
	before := time.Date(2026, 12, 31, 15, 59, 59, 0, time.UTC)
	for i, expected := range []string{"YD2026123101", "YD2027010101", "YD2027010102"} {
		got, err := allocateNumber(f.db, f.master, "label", nil, before.Add(time.Duration(i)*time.Second))
		if err != nil || got != expected {
			t.Fatal(got, err)
		}
	}
	if err := f.db.Model(&model.SysDocumentSequence{}).Where("period = ?", "20270101").Update("last_value", 99).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := allocateNumber(f.db, f.master, "label", nil, before.Add(time.Minute)); err == nil {
		t.Fatal("overflow wrapped")
	}
	for _, change := range []func(*model.DocumentNumbering){
		func(n *model.DocumentNumbering) { n.DateFormat = "year" },
		func(n *model.DocumentNumbering) { n.Digits = 0 },
		func(n *model.DocumentNumbering) { n.FieldID = 10 },
		func(n *model.DocumentNumbering) { n.Prefix = "invalid\n" },
	} {
		copy := *n
		change(&copy)
		if _, err := validateNumbering(&model.FormLayout{Numbering: &copy}, metadata.ProjectTable(f.master)); err == nil {
			t.Fatal("accepted", copy)
		}
	}
}

func TestExcelGeneratedNumbers(t *testing.T) {
	f, _, sheets, mapping := excelFixture(t)
	if err := f.db.AutoMigrate(&model.SysDocumentSequence{}); err != nil {
		t.Fatal(err)
	}
	if err := f.db.Exec("ALTER TABLE doc_masters ADD COLUMN doc_no TEXT").Error; err != nil {
		t.Fatal(err)
	}
	f.master.TableFields = append(f.master.TableFields, model.SysTableField{
		Basic: model.Basic{Id: 19, State: true}, TableId: f.master.Id, FieldCode: "doc_no",
		FieldName: "编号", FieldType: enum.VarcharFieldType, InputType: enum.InputType, IsInsertShow: true,
	})
	f.master.FormLayout.Numbering = &model.DocumentNumbering{Enabled: true, FieldID: 19, Prefix: "E", DateFormat: "none", Reset: "none", Digits: 3, AllowManual: true}
	targets, err := f.svc.ExcelTargets(f.ctx, f.master, false, func(model.SysTable) error { return nil })
	if err != nil {
		t.Fatal(err)
	}
	sheets[2].Rows[0].Values[2] = "99"
	bad, err := f.svc.ImportExcel(f.ctx, targets, sheets, mapping, true)
	if err != nil || bad.Errors == 0 || bad.Imported {
		t.Fatal(bad, err)
	}
	sheets[2].Rows[0].Values[2] = "2"
	for _, commit := range []bool{false, true} {
		result, err := f.svc.ImportExcel(f.ctx, targets, sheets, mapping, commit)
		if err != nil || result.Errors != 0 || result.Imported != commit {
			t.Fatal(result, err)
		}
	}
	var numbers []string
	if err := f.db.Table("doc_masters").Order("doc_no").Pluck("doc_no", &numbers).Error; err != nil || strings.Join(numbers, ",") != "E001,E002" {
		t.Fatal(numbers, err)
	}
	again, err := f.svc.ImportExcel(f.ctx, targets, sheets, mapping, true)
	if err != nil || again.Imported || again.Errors != 1 || !strings.Contains(again.Issues[0].Message, "重复") {
		t.Fatal(again, err)
	}

	// The second row supplies the next candidate. It must not be taken by the first row.
	sheets[0].Headers = append(sheets[0].Headers, "单号")
	mapping.Sheets[1].Columns["doc_no"] = 3
	sheets[0].Rows[1].Values = append(sheets[0].Rows[1].Values, "E001")
	conflict, err := f.svc.ImportExcel(f.ctx, targets, sheets, mapping, true)
	if err != nil || conflict.Errors != 1 || conflict.Issues[0].Row != 3 || conflict.Issues[0].Field != "编号" {
		t.Fatal(conflict, err)
	}
	sheets[0].Rows[1].Values[2] = "E003"
	mixed, err := f.svc.ImportExcel(f.ctx, targets, sheets, mapping, true)
	if err != nil || !mixed.Imported {
		t.Fatal(mixed, err)
	}
	var labels []string
	if err := f.db.Table("doc_masters").Where("doc_no IN ?", []string{"E003", "E004"}).Order("doc_no").Pluck("label", &labels).Error; err != nil || strings.Join(labels, ",") != "乙,甲" {
		t.Fatal(labels, err)
	}
}

func TestNumberingDesignTransferAndRestore(t *testing.T) {
	ctx := testUserContext()
	src, db := moduleFixture(t, 1234000, true)
	dst, _ := moduleFixture(t, 9876000, true)
	const id = 1234001
	state, err := currentDesign(db, id, false)
	if err != nil {
		t.Fatal(err)
	}
	state.Layout.Numbering = &model.DocumentNumbering{Enabled: true, FieldID: 1234010, Prefix: "SO", DateFormat: "month", Reset: "month", Digits: 5}
	if err := src.updateFormLayout(ctx, id, &request.FormLayoutEdit{Layout: *state.Layout}); err != nil {
		t.Fatal(err)
	}
	pkg, err := src.ExportDesign(ctx, id, "")
	if err != nil || pkg.Layout.Numbering.FieldID == 1234010 {
		t.Fatal("unmapped source", err)
	}
	raw, err := json.Marshal(pkg)
	if err != nil {
		t.Fatal(err)
	}
	review, err := dst.ImportDesign(ctx, 9876001, request.DesignTransfer{Mode: "check", Package: raw})
	if err != nil || strings.Join(review.Changes, ",") != "numbering" {
		t.Fatal(review, err)
	}
	if _, err := dst.ImportDesign(ctx, 9876001, request.DesignTransfer{Mode: "apply", Package: raw, Revision: review.Revision}); err != nil {
		t.Fatal(err)
	}
	out, err := dst.metadataRuntime.GetTableResponse(ctx, "waybill")
	if err != nil || out.FormLayout.Numbering.FieldID != 9876010 {
		t.Fatal(err)
	}
	diff, err := src.CompareDesignVersions(ctx, id, 0, 1)
	if err != nil || len(diff.Changes) == 0 || diff.Changes[0].Area != "numbering" {
		t.Fatal(diff, err)
	}
	if err := src.SaveDesignVersion(ctx, id, request.DesignVersionEdit{Mode: "restore", Number: 1, Revision: diff.Revision}); err != nil {
		t.Fatal(err)
	}
	state, err = currentDesign(db, id, false)
	if err != nil || state.Layout.Numbering != nil {
		t.Fatal(err)
	}
}

func TestNumberingConcurrentPostgreSQL(t *testing.T) {
	f := numberedFixture(t, openSysTableRelationPostgreSQL(t))
	const count = 12
	var wg sync.WaitGroup
	gate := make(chan struct{})
	for i := range count {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-gate
			if _, err := f.submit(0, fmt.Sprintf("number-%03d", i), "", ""); err != nil {
				t.Error(err)
			}
		}()
	}
	close(gate)
	wg.Wait()
	var numbers []string
	if err := f.db.Table("doc_masters").Order("label").Pluck("label", &numbers).Error; err != nil || len(numbers) != count {
		t.Fatal(numbers, err)
	}
	for i, value := range numbers {
		if value != fmt.Sprintf("YD%04d", i+1) {
			t.Fatal(numbers)
		}
	}
}

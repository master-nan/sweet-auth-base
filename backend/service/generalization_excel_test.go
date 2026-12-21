package service

import (
	"backend/dto/request"
	"backend/dto/response"
	"backend/enum"
	myerrors "backend/internal/errors"
	"backend/internal/sheetio"
	"backend/model"
	"context"
	"testing"
)

func excelFixture(t *testing.T) (documentFixture, []ExcelTarget, []sheetio.Sheet, ExcelMapping) {
	t.Helper()
	f := ruleFixture(t)
	f.master.FormLayout.Tabs = []model.FormTab{{RelationID: 3}, {RelationID: 2}}
	targets, err := f.svc.ExcelTargets(f.ctx, f.master, false, func(model.SysTable) error { return nil })
	if err != nil || len(targets) != 3 || targets[1].RelationID != 3 {
		t.Fatal("tabs", err, targets)
	}
	raw := []sheetio.Sheet{
		{Name: "单据", Headers: []string{"客户", "编号"}, Rows: []sheetio.Row{{Values: []string{"甲", "A"}}, {Values: []string{"乙", "B"}}}},
		{Name: "项目", Headers: []string{"单号", "金额", "名称"}, Rows: []sheetio.Row{{Values: []string{"B", "3.5"}}, {Values: []string{"A", "4"}}, {Values: []string{"A", "6", "手填"}}}},
		{Name: "支出", Headers: []string{"单号", "费用", "金额"}, Rows: []sheetio.Row{{Values: []string{"B", "收费", "2"}}}},
	}
	data, err := sheetio.Write(raw)
	if err != nil {
		t.Fatal(err)
	}
	ss, err := sheetio.Read(data)
	if err != nil {
		t.Fatal(err)
	}
	mapping := ExcelMapping{Sheets: []ExcelSheetMapping{
		{2, "项目", map[string]int{excelKey: 1, "amount": 2, "label": 3}},
		{0, "单据", map[string]int{excelKey: 2, "label": 1}},
		{3, "支出", map[string]int{excelKey: 1, "label": 2, "amount": 3}},
	}}
	return f, targets, ss, mapping
}

func TestExcelDocumentRoundTrip(t *testing.T) {
	f, targets, ss, mapping := excelFixture(t)
	for _, commit := range []bool{false, true} {
		result, err := f.svc.ImportExcel(f.ctx, targets, ss, mapping, commit)
		if err != nil || result.Errors != 0 || result.Count != 2 || result.Details != 4 || result.Imported != commit {
			t.Fatal(result, err)
		}
		snap := f.snapshot(t)
		if !commit {
			if len(snap.Masters)+len(snap.Lines)+len(snap.Fees) != 0 {
				t.Fatal("check persisted records")
			}
			continue
		}
		if len(snap.Masters) != 2 || len(snap.Lines) != 3 || len(snap.Fees) != 1 {
			t.Fatal(snap)
		}
		var firstID int
		for _, master := range snap.Masters {
			var lines []documentTestRow
			for _, line := range snap.Lines {
				if line.MasterID == master.ID {
					lines = append(lines, line)
				}
			}
			if master.Label == "甲" {
				firstID = master.ID
				assertDocumentChildren(t, lines, master.ID, "手填", "甲")
			} else {
				assertDocumentChildren(t, lines, master.ID, "乙")
				assertDocumentChildren(t, snap.Fees, master.ID, "收费")
			}
		}
		var sections []DocumentSection
		for _, target := range targets {
			s := target.section
			for i := range s.Table.TableFields {
				s.Table.TableFields[i].IsListShow = true
			}
			sections = append(sections, s)
		}
		out, err := buildExcelTargets(f.master, sections, true)
		if err != nil {
			t.Fatal(err)
		}
		b, err := f.svc.ExportExcel(f.ctx, out, []map[string]any{{"id": firstID, "label": "甲"}})
		if err != nil {
			t.Fatal(err)
		}
		exported, err := sheetio.Read(b)
		if err != nil || len(exported) != 3 || exported[1].Count != 0 || exported[2].Count != 2 || exported[2].Rows[0].Values[0] != "D1" {
			t.Fatal(err, exported)
		}
	}
}

func TestExcelRejectsWholeBatch(t *testing.T) {
	for _, tc := range []struct {
		name, sheet string
		row         int
		change      func([]sheetio.Sheet, *ExcelMapping)
	}{
		{"rule", "单据", 3, func(ss []sheetio.Sheet, _ *ExcelMapping) { ss[2].Rows[0].Values[2] = "99" }},
		{"orphan", "项目", 2, func(ss []sheetio.Sheet, _ *ExcelMapping) { ss[1].Rows[0].Values[0] = "missing" }},
		{"amount", "项目", 4, func(ss []sheetio.Sheet, _ *ExcelMapping) { ss[1].Rows[2].Values[1] = "x" }},
		{"duplicate", "单据", 3, func(ss []sheetio.Sheet, _ *ExcelMapping) { ss[0].Rows[1].Values[1] = "A" }},
		{"forged field", "项目", 1, func(_ []sheetio.Sheet, m *ExcelMapping) { m.Sheets[0].Columns["master_id"] = 2 }},
		{"unknown relation", "项目", 1, func(_ []sheetio.Sheet, m *ExcelMapping) { m.Sheets[0].RelationID = 9 }},
		{"missing sheet", "支出", 1, func(_ []sheetio.Sheet, m *ExcelMapping) { m.Sheets = m.Sheets[:2] }},
		{"detail conflict", "支出", 5, func(ss []sheetio.Sheet, _ *ExcelMapping) {
			ss[2].Rows = append(ss[2].Rows, sheetio.Row{Number: 5, Values: []string{"B", "收费", "1"}})
			ss[2].Count++
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f, targets, ss, mapping := excelFixture(t)
			tc.change(ss, &mapping)
			result, err := f.svc.ImportExcel(f.ctx, targets, ss, mapping, true)
			if err != nil || result.Imported || result.Errors == 0 || result.Issues[0].Sheet != tc.sheet || result.Issues[0].Row != tc.row {
				t.Fatal(err, result)
			}
			snap := f.snapshot(t)
			if len(snap.Masters)+len(snap.Fees)+len(snap.Lines) != 0 {
				t.Fatal("partially committed", snap)
			}
		})
	}
}

func TestExcelSingleTableWithoutID(t *testing.T) {
	f := ruleFixture(t)
	if err := f.db.Exec("CREATE TABLE plain_labels(label TEXT NOT NULL UNIQUE)").Error; err != nil {
		t.Fatal(err)
	}
	table := model.SysTable{TableCode: "plain_labels", TableName: "名称", TableFields: []model.SysTableField{{FieldCode: "label", IsInsertShow: true, FieldType: enum.VarcharFieldType}}}
	targets, err := f.svc.ExcelTargets(f.ctx, table, false, nil)
	if err != nil {
		t.Fatal(err)
	}
	ss := []sheetio.Sheet{{Name: "来源", Headers: []string{"名称"}, Rows: []sheetio.Row{{Number: 2, Values: []string{"甲"}}, {Number: 3, Values: []string{"乙"}}}, Count: 2}}
	mapping := ExcelMapping{Sheets: []ExcelSheetMapping{{Sheet: "来源", Columns: map[string]int{"label": 1}}}}
	for _, commit := range []bool{false, true} {
		result, err := f.svc.ImportExcel(f.ctx, targets, ss, mapping, commit)
		var count int64
		if e := f.db.Table("plain_labels").Count(&count).Error; e != nil {
			t.Fatal(e)
		}
		if err != nil || result.Errors > 0 || result.Imported != commit || (!commit && count != 0) || (commit && count != 2) {
			t.Fatal(result, err, count)
		}
	}
}

func TestExcelFieldsAndAuthorization(t *testing.T) {
	f := ruleFixture(t)
	f.master.TableFields = append(f.master.TableFields,
		model.SysTableField{FieldCode: "only_list", IsListShow: true}, model.SysTableField{FieldCode: "password", IsInsertShow: true},
		model.SysTableField{FieldCode: "ro", IsInsertShow: true, IsInsertReadonly: true},
		model.SysTableField{FieldCode: "status", Basic: model.Basic{Id: 100}, IsInsertShow: true})
	f.master.FormLayout.Flow = &model.DocumentFlow{Enabled: true, FieldID: 100}
	targets, err := f.svc.ExcelTargets(f.ctx, f.master, false, func(model.SysTable) error { return myerrors.ErrPermissionDenied })
	if err != nil || len(targets) != 1 || len(targets[0].Fields) != 1 || targets[0].Fields[0].Code != "label" {
		t.Fatal(err, targets)
	}
}

type excelOptions []response.RuntimeRelationOptionRes

func (o excelOptions) QueryRelationOptions(_ context.Context, _ int, req request.RuntimeRelationOptionsReq) (response.ListResult[response.RuntimeRelationOptionRes], error) {
	if len(req.SelectedValues) > 0 {
		return response.ListResult[response.RuntimeRelationOptionRes]{}, nil
	}
	return response.ListResult[response.RuntimeRelationOptionRes]{Data: o, Total: len(o)}, nil
}
func TestExcelOptionMustBeUnique(t *testing.T) {
	options := excelOptions{{Label: "同名", Value: "1"}, {Label: "同名", Value: "2"}}
	for _, name := range []string{"同名", "同"} {
		if _, err := resolveExcelOption(context.Background(), options, ExcelField{}, name, nil); err == nil {
			t.Fatal("accepted ambiguous or partial match")
		}
	}
	if v, err := resolveExcelOption(context.Background(), options[:1], ExcelField{}, "同名", nil); err != nil || v != "1" {
		t.Fatal(v, err)
	}
	date := ExcelField{field: model.SysTableField{FieldType: enum.DateFieldType}}
	if v, err := excelValue(date, "1", true); err != nil || v != "1904-01-02" {
		t.Fatal(v, err)
	}
}

package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/model"
	"encoding/json"
	"gorm.io/gorm"
	"reflect"
	"strings"
	"testing"
)

func packageFixture(t *testing.T, base int, designed bool) (*SysTableService, *gorm.DB) {
	t.Helper()
	db := sysTableCacheTestDB(t)
	basic := func(n int) model.Basic { return model.Basic{Id: base + n, State: true} }
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	table := model.SysTable{Basic: basic(1), TableName: "运单", TableCode: "waybill", TableType: enum.System, SQL: "private sql not for export"}
	if designed {
		table.FormLayout = &model.FormLayout{
			Columns: 2, Sections: []model.FormSection{{Title: "基本", FieldIDs: []int{base + 11, base + 10}}},
			ListView: &model.ListView{Dense: true, Columns: []model.ListColumn{{Code: "status", Width: 125}}},
			Tabs:     []model.FormTab{{RelationID: base + 31, FieldIDs: []int{base + 21}}, {RelationID: base + 30, FieldIDs: []int{base + 23, base + 22}}},
			Rules: []model.DocumentRule{
				{Kind: "calculate", Name: "毛利", LeftID: base + 30, RightID: base + 31, Metric: "amount", Operation: "subtract", Position: "header", Scenes: []string{"detail"}, Enabled: true},
				{Kind: "fill", Name: "付款方", SourceID: base + 10, RelationID: base + 30, FieldID: base + 22, Enabled: true},
				{Kind: "lock", Name: "锁定", SourceID: base + 11, RelationID: base + 31, Match: "settled", Enabled: true},
				{Kind: "validate", Name: "校验", LeftID: base + 30, RightID: base + 31, Metric: "amount", Operation: "block", Message: "费用过高", Enabled: true},
			},
		}
	}
	must(db.Create(&table).Error)
	field := func(id, tid int, code string, number bool) {
		f := model.SysTableField{Basic: basic(id), TableId: base + tid, FieldCode: code, FieldName: code, FieldType: enum.VarcharFieldType, InputType: enum.InputType, IsUpdateShow: true, IsInsertShow: true, IsListShow: true}
		if number {
			f.FieldType = enum.DecimalFieldType
		}
		if designed && id == 10 {
			f.FormSpan = 2
			f.DetailSpan = 4
		}
		must(db.Create(&f).Error)
	}
	field(10, 1, "customer", false)
	field(11, 1, "status", false)
	field(12, 1, "password", false)
	for i, name := range []string{"income", "cost"} {
		must(db.Create(&model.SysTable{Basic: basic(i + 2), TableName: name, TableCode: name, TableType: enum.System}).Error)
		must(db.Create(&model.SysTableRelation{Basic: basic(30 + i), TableId: base + 1, RelatedTableId: base + 2 + i, DocumentTab: name, ReferenceKey: "id", ForeignKey: "waybill_id", AmountField: "amount", RelationType: enum.OneToMany}).Error)
	}
	field(21, 3, "amount", true)
	field(22, 2, "payer", false)
	field(23, 2, "amount", true)
	svc, _, _ := newSysTableCacheTestService(db)
	return svc, db
}

func TestDesignPackageMigration(t *testing.T) {
	ctx := ginTestContext()
	source, _ := packageFixture(t, 1234000, true)
	target, db := packageFixture(t, 9876000, false)
	const id = 9876001
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	encode := func(v any) json.RawMessage { data, err := json.Marshal(v); must(err); return data }
	pkg, e := source.ExportDesign(ctx, 1234001, "")
	must(e)
	raw := encode(pkg)
	for _, forbidden := range []string{"private sql", "password", "12340", "gmt_create"} {
		if strings.Contains(string(raw), forbidden) {
			t.Fatal(forbidden)
		}
	}
	check := request.DesignTransfer{Mode: "check", Package: raw}
	review, e := target.ImportDesign(ctx, id, check)
	must(e)
	if review.Applied || review.Backup.Layout != nil || len(review.Changes) != 5 {
		t.Fatalf("bad preview: %+v", review)
	}
	original, e := target.ExportDesign(ctx, id, "")
	must(e)
	if !reflect.DeepEqual(original, review.Backup) {
		t.Fatal("check modified target")
	}
	apply := request.DesignTransfer{Mode: "apply", Package: raw, Revision: review.Revision}
	must(db.Model(&model.SysTableField{}).Where("id = ?", 9876010).Update("form_span", 1).Error)
	if _, e = target.ImportDesign(ctx, id, apply); e == nil {
		t.Fatal("stale revision accepted")
	}
	must(db.Model(&model.SysTableField{}).Where("id = ?", 9876010).Update("form_span", 0).Error)
	must(db.Exec("CREATE TRIGGER refuse_width BEFORE UPDATE ON sys_table_field BEGIN SELECT RAISE(ABORT, 'test failure'); END").Error)
	if _, e = target.ImportDesign(ctx, id, apply); e == nil {
		t.Fatal("expected width error")
	}
	must(db.Exec("DROP TRIGGER refuse_width").Error)
	after, e := target.ExportDesign(ctx, id, "")
	must(e)
	if !reflect.DeepEqual(original, after) {
		t.Fatal("partial application")
	}
	result, e := target.ImportDesign(ctx, id, apply)
	must(e)
	if !result.Applied {
		t.Fatal("not applied")
	}
	runtime, e := target.metadataRuntime.GetTableResponse(ctx, "waybill")
	must(e)
	l := runtime.FormLayout
	if l == nil || l.Sections[0].FieldIDs[0] != 9876011 || l.Tabs[0].RelationID != 9876031 || l.Tabs[1].FieldIDs[0] != 9876023 || l.Rules[0].LeftID != 9876030 || l.Rules[0].RightID != 9876031 || l.Rules[1].SourceID != 9876010 || l.Rules[1].FieldID != 9876022 || l.Rules[2].FieldID != 0 || l.ListView.Columns[0].Width != 125 {
		t.Fatalf("wrong target identifiers: %+v", l)
	}
	repeat, e := target.ImportDesign(ctx, id, check)
	must(e)
	if len(repeat.Changes) != 0 {
		t.Fatal("identical package not recognized")
	}
	restore := request.DesignTransfer{Mode: "check", Package: encode(review.Backup)}
	backup, e := target.ImportDesign(ctx, id, restore)
	must(e)
	restore.Mode = "apply"
	restore.Revision = backup.Revision
	_, e = target.ImportDesign(ctx, id, restore)
	must(e)
	restored, e := target.ExportDesign(ctx, id, "")
	must(e)
	if !reflect.DeepEqual(original, restored) {
		t.Fatal("restore failed")
	}
}

func TestDesignPackageRejections(t *testing.T) {
	ctx := ginTestContext()
	svc, _ := packageFixture(t, 2000, true)
	for _, mutate := range []func(*DesignPackage){
		func(p *DesignPackage) { p.Format = "future" },
		func(p *DesignPackage) { p.Table = "another" },
		func(p *DesignPackage) { p.Fields[0].Type = enum.DecimalFieldType },
		func(p *DesignPackage) { p.Relations[0].Foreign = "another_id" },
		func(p *DesignPackage) { p.Layout.Rules[1].FieldID = 9999 },
		func(p *DesignPackage) { p.Layout.ListView.Columns[0].Code = "password" },
		func(p *DesignPackage) { p.Widths["customer"] = designWidth{Detail: 3} },
		func(p *DesignPackage) { p.Layout.Tabs[0].RelationID = 0 },
		func(p *DesignPackage) { p.Layout.Sections[0].FieldIDs = []int{1, 1} },
	} {
		pkg, e := svc.ExportDesign(ctx, 2001, "")
		if e != nil {
			t.Fatal(e)
		}
		mutate(&pkg)
		raw, e := json.Marshal(pkg)
		if e != nil {
			t.Fatal(e)
		}
		if _, e = svc.ImportDesign(ctx, 2001, request.DesignTransfer{Mode: "check", Package: raw}); e == nil {
			t.Fatalf("invalid package accepted: %s", raw)
		}
	}
	for _, raw := range []string{`{"format":"sweet.design/1","table_code":"waybill","sql":"no"}`, `{"format":"sweet.design/1","table_code":"waybill"}`, strings.Repeat(" ", designSizeLimit+1)} {
		if _, e := parseDesign([]byte(raw)); e == nil {
			t.Fatal("incomplete or oversized package accepted")
		}
	}
}

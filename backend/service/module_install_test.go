package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/database"
	"backend/internal/utils"
	"backend/model"
	"backend/repository/impl"
	"encoding/json"
	"reflect"
	"testing"
)

func installFixture() ModuleManifest {
	state := installField{Code: "state", Name: "状态", Type: enum.BooleanFieldType, Input: enum.SelectInputType, Sequence: 8}
	amount := installField{Code: "amount", Name: "金额", Type: enum.DecimalFieldType, Input: enum.InputNumberInputType, Precision: 18, Scale: 2, Logical: enum.LogicalTypeMoney, Format: enum.DisplayFormatMoney, Sequence: 9, Insert: true, Update: true}
	width := 156
	amount.Width = &width
	return ModuleManifest{
		Format: installFormat, Design: DesignPackage{
			Format: moduleFormat, Table: "shipment",
			Relations: []designRelation{{Table: "shipment_cost", Foreign: "shipment_id", Reference: "id", Tab: "费用", Amount: "amount", Fields: []designField{{Code: "amount", Type: amount.Type, Input: amount.Input}}}},
			Layout:    &model.FormLayout{Columns: 2, Sections: []model.FormSection{{Title: "基础"}}, Tabs: []model.FormTab{{RelationID: 1, FieldIDs: []int{1}}}},
		},
		Tables: []installTable{
			{Code: "shipment", Name: "运单", Fields: []installField{state}},
			{Code: "shipment_cost", Name: "费用", Fields: []installField{state, amount, {Code: "shipment_id", Name: "运单", Type: enum.BigIntFieldType, Input: enum.InputNumberInputType, Sequence: 10}}},
		},
	}
}

func TestModuleInstallation(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := sysTableCacheTestDB(t)
	s, _, _ := newSysTableCacheTestService(db)
	s.sysTableRelationRepo = impl.NewSysTableRelationRepositoryImpl(&database.PrimaryDB{DB: db})
	var err error
	s.sf, err = utils.NewSnowflake(3)
	must(err)
	ctx := ginTestContext()
	install := func(pkg ModuleManifest, revision string) (InstallReview, error) {
		raw, e := json.Marshal(pkg)
		must(e)
		req := request.ModuleInstall{Package: raw, Mode: "check"}
		if revision != "" {
			req.Mode = "apply"
			req.Revision = revision
		}
		return s.InstallModule(ctx, nil, req)
	}
	pkg := installFixture()
	review, e := install(pkg, "")
	must(e)
	if len(review.Tables) != 2 || len(review.Fields) != 2 || len(review.Relations) != 1 || !review.Design || db.Migrator().HasTable("shipment") {
		t.Fatalf("unexpected preview %+v", review)
	}
	if _, e = install(pkg, "bad"); e == nil {
		t.Fatal("stale revision accepted")
	}
	must(db.Exec("CREATE TRIGGER reject_link BEFORE INSERT ON sys_table_relation BEGIN SELECT RAISE(ABORT, 'reject link'); END").Error)
	if _, e = install(pkg, review.Revision); e == nil || db.Migrator().HasTable("shipment") {
		t.Fatal("DDL not rolled back")
	}
	must(db.Exec("DROP TRIGGER reject_link").Error)
	done, e := install(pkg, review.Revision)
	must(e)
	if !done.Applied || !db.Migrator().HasColumn("shipment_cost", "amount") {
		t.Fatal("missing physical column")
	}
	var f model.SysTableField
	must(db.First(&f, "field_code = ?", "amount").Error)
	if f.NumericPrecision != 18 || f.NumericScale != 2 || f.LogicalType != enum.LogicalTypeMoney || f.DisplayFormat != enum.DisplayFormatMoney || f.ListWidth == nil || *f.ListWidth != 156 || f.IsNull || f.IsListShow {
		t.Fatalf("wrong numeric metadata: %+v", f)
	}
	var root model.SysTable
	must(db.First(&root, "table_code = ?", "shipment").Error)
	versions, e := s.DesignVersions(ctx, root.Id, 0)
	must(e)
	if versions.Active != 1 || versions.Versions[0].Reason != "install" {
		t.Fatal("installation did not capture initial version")
	}
	if root.FormLayout.Tabs[0].FieldIDs[0] != f.Id {
		t.Fatal("layout ID was not rebound")
	}
	again, e := install(pkg, "")
	must(e)
	if len(again.Tables)+len(again.Fields)+len(again.Relations) != 0 || again.Design {
		t.Fatal("duplicate creation")
	}
	must(db.Exec("DELETE FROM sys_table_relation WHERE table_id = ?", root.Id).Error)
	partial, e := install(pkg, "")
	must(e)
	if !partial.Repair || len(partial.Relations) != 1 || len(partial.Tables) > 0 {
		t.Fatal("missing repair")
	}
	if _, e = install(pkg, review.Revision); e == nil {
		t.Fatal("initial revision reused")
	}
	if _, e = install(pkg, partial.Revision); e != nil {
		t.Fatal(e)
	}
	var repaired model.SysTable
	must(db.First(&repaired, root.Id).Error)
	if reflect.DeepEqual(repaired.FormLayout, root.FormLayout) || repaired.FormLayout.Tabs[0].FieldIDs[0] != f.Id {
		t.Fatal("lost field or failed to repair tab")
	}
	must(db.Exec("DELETE FROM sys_table_relation WHERE table_id = ?", root.Id).Error)
	pkg.Design.Layout.Columns = 1
	if _, e = install(pkg, ""); e == nil {
		t.Fatal("custom design overwritten")
	}
}

func TestModuleManifestBoundaries(t *testing.T) {
	s, db := moduleFixture(t, 87000, true)
	if err := db.Model(&model.SysMenu{}).Where("id = ?", 87050).Updates(map[string]any{"name": "lowcode_waybill", "is_hidden": true}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := s.ExportInstallation(ginTestContext(), 87001); err == nil {
		t.Fatal("hidden menu exported for initialization")
	}
	for _, code := range []string{"sys_user", "casbin_rule", "access_log", "schema_migration", "pg_authid", "../bad", "UPPER"} {
		if installableCode(code) {
			t.Fatalf("allowed %s", code)
		}
	}
	pkg := installFixture()
	pkg.Tables = append(pkg.Tables, installTable{Code: "other", Name: "unrelated"})
	if pkg.validate() == nil {
		t.Fatal("unrelated table accepted")
	}
	pkg = installFixture()
	pkg.Tables[1].Fields[1].Link = &tableFieldLinkageConfig{Enabled: true, TableCode: "external"}
	if pkg.validate() == nil {
		t.Fatal("missing dependency accepted")
	}
	for _, code := range []string{"id", "password", "gmt_create", "bad column"} {
		f := pkg.Tables[1].Fields[1]
		f.Code = code
		if _, err := f.definition(); err == nil {
			t.Fatal("protected column accepted", code)
		}
	}
}

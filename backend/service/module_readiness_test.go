package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/database"
	"backend/internal/metadata"
	"backend/internal/utils"
	"backend/model"
	"backend/repository/impl"
	"encoding/json"
	"testing"
)

func TestModuleDependencyMenus(t *testing.T) {
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	db := sysTableCacheTestDB(t)
	must(db.AutoMigrate(&model.SysMenu{}, &model.SysMenuButton{}, &model.SysMenuButtonTemplate{}))
	s, _, _ := newSysTableCacheTestService(db)
	var err error
	s.sf, err = utils.NewSnowflake(3)
	must(err)
	pub := newSysTablePublishTestService(db)
	ctx := ginTestContext()
	basic := func(id int) model.Basic { return model.Basic{Id: id, State: true} }
	must(db.Create(&model.SysMenu{Basic: basic(10), Name: "develop", Title: "开发", PageType: enum.MenuPageTypeDirectory}).Error)
	must(db.Create(&model.SysMenu{Basic: basic(11), Name: "lowcode_shipment", Title: "本地单据", TableCode: "shipment", PageType: enum.MenuPageTypeLowCode, Pid: 10, Path: "local"}).Error)
	templates := lowCodeDefaultButtonTemplates()
	for i := range templates {
		tpl := templates[i]
		tpl.Scene = lowCodeCrudButtonTemplateScene
		tpl.Basic = basic(100 + i)
		must(db.Create(&tpl).Error)
		if !templates[i].IsButton {
			must(db.Model(&tpl).Update("is_button", false).Error)
		}
	}
	pkg := installFixture()
	raw, e := json.Marshal(pkg)
	must(e)
	req := request.ModuleInstall{Mode: "check", Dependencies: true, Package: raw}
	if _, e = s.InstallModule(ctx, pub, req); e == nil {
		t.Fatal("accepted package without published root")
	}
	pkg.Design.Menus = []designMenu{{Name: "lowcode_shipment", Title: "运单"}}
	req.Package, e = json.Marshal(pkg)
	must(e)
	req.Dependencies = false
	s.sysTableRelationRepo = impl.NewSysTableRelationRepositoryImpl(&database.PrimaryDB{DB: db})
	original, e := s.InstallModule(ctx, pub, req)
	must(e)
	if len(original.DetailMenus) != 0 || original.Menu != "" {
		t.Fatal("changed default behavior")
	}
	req.Revision, req.Mode = original.Revision, "apply"
	_, e = s.InstallModule(ctx, pub, req)
	must(e)
	req.Dependencies = true
	if _, e = s.InstallModule(ctx, pub, req); e == nil {
		t.Fatal("changed scope accepted")
	}
	req.Mode = "check"
	review, e := s.InstallModule(ctx, pub, req)
	must(e)
	if len(review.DetailMenus) != 1 || review.DetailFolder == "" || len(review.Tables)+len(review.Menu) > 0 {
		t.Fatalf("unexpected plan: %+v", review)
	}
	var count int64
	must(db.Model(&model.SysMenu{}).Count(&count).Error)
	if count != 2 {
		t.Fatal("preflight wrote menus")
	}
	req.Mode, req.Revision = "apply", review.Revision
	done, e := s.InstallModule(ctx, pub, req)
	must(e)
	if !done.Applied {
		t.Fatal("skipped menu-only plan")
	}
	var folder, child, root model.SysMenu
	must(db.First(&root, 11).Error)
	must(db.Preload("MenuButtons").First(&child, "table_code = ?", "shipment_cost").Error)
	must(db.First(&folder, child.Pid).Error)
	if root.Path != "local" || root.Title != "本地单据" || child.IsHidden || !folder.IsHidden || folder.Pid != 10 || len(child.MenuButtons) != len(templates) {
		t.Fatal("wrong menu tree or template")
	}
	for _, b := range child.MenuButtons {
		if b.EventAction == "query" && b.IsButton {
			t.Fatal("API-only action became a page button")
		}
	}
	req.Mode = "check"
	again, e := s.InstallModule(ctx, pub, req)
	must(e)
	if len(again.DetailMenus) != 0 || again.DetailFolder != "" {
		t.Fatal("non-idempotent dependency setup")
	}
	must(db.Delete(&child).Error)
	must(db.Model(&folder).Update("is_hidden", false).Error)
	if _, e = s.InstallModule(ctx, pub, req); e == nil {
		t.Fatal("reused visible folder for detail menus")
	}
}

func TestModuleReadinessScopes(t *testing.T) {
	db := sysTableCacheTestDB(t)
	if e := db.AutoMigrate(&model.SysMenu{}, &model.SysMenuButton{}); e != nil {
		t.Fatal(e)
	}
	relation := func(code string) metadata.FieldMetadata {
		return metadata.FieldMetadata{Relation: &metadata.RelationDisplayMetadata{TargetTableCode: code}}
	}
	d := designContext{master: metadata.TableMetadata{Code: "shipment", Fields: []metadata.FieldMetadata{relation("company"), relation("shipment")}}, children: map[int]metadata.TableMetadata{2: {Code: "cost", Fields: []metadata.FieldMetadata{relation("shipment"), relation("company"), relation("absent")}}}}
	basic := func(id int) model.Basic { return model.Basic{Id: id, State: true} }
	must := func(e error) {
		t.Helper()
		if e != nil {
			t.Fatal(e)
		}
	}
	must(db.Create(&model.SysTable{Basic: basic(3), TableCode: "company", TableName: "公司"}).Error)
	for i, code := range []string{"shipment", "shipment", "company"} {
		must(db.Create(&model.SysMenu{Basic: basic(i + 10), Name: code + string(rune('a'+i)), PageType: enum.MenuPageTypeLowCode, TableCode: code}).Error)
	}
	grants := moduleGrants{menus: map[int]bool{10: true, 12: true}, buttons: map[[2]int]bool{{10, 21}: true, {11, 22}: true, {12, 23}: true}}
	must(db.Create(&model.SysMenuButton{Basic: basic(21), MenuId: 10, Code: "shipment_file_upload", EventAction: "create", Path: "/admin/file/upload", Method: "POST"}).Error)
	must(db.Create(&model.SysMenuButton{Basic: basic(22), MenuId: 11, Code: "second_create", EventAction: "create", Path: "/admin/generalization/create", Method: "POST"}).Error)
	must(db.Create(&model.SysMenuButton{Basic: basic(23), MenuId: 12, Code: "company_query", EventAction: "query", Path: "/admin/generalization/query/code/:code", Method: "POST"}).Error)
	rows, e := d.checkModuleAccess(db, grants)
	must(e)
	if len(rows) != 5 || rows[0].Actions["create"] != "unconfigured" || rows[1].Status != "denied" || rows[2].Status != "missing" || rows[3].Status != "unavailable" || len(rows[4].Actions) != 1 || rows[4].Actions["query"] != "ok" {
		t.Fatalf("unexpected menu grants: %+v", rows)
	}
	child := model.SysMenu{Basic: basic(10), PageType: enum.MenuPageTypeLowCode, TableCode: "cost", MenuButtons: []model.SysMenuButton{
		{Basic: basic(21), MenuId: 10, EventAction: "update", Path: "/admin/generalization/update", Method: "PUT", IsButton: true},
		{Basic: basic(24), MenuId: 10, EventAction: "delete", Path: "/admin/generalization/delete", Method: "DELETE", IsButton: true, IsDisabled: true},
		{Basic: basic(25), MenuId: 10, EventAction: "create", Path: "/admin/generalization/create", Method: "POST", IsButton: true},
	}}
	r := grants.check(ModuleAccess{Kind: "detail"}, child, false)
	if len(r.Actions) != 4 || r.Actions["detail"] != "viaUpdate" || r.Actions["delete"] != "disabled" || r.Actions["create"] != "denied" {
		t.Fatalf("incorrect detail access: %+v", r)
	}
	child.IsHidden = true
	if grants.check(ModuleAccess{}, child, false).Status != "disabled" {
		t.Fatal("hidden page reported available")
	}
}

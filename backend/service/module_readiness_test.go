package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/internal/database"
	myerrors "backend/internal/errors"
	"backend/internal/metadata"
	"backend/internal/utils"
	"backend/model"
	"backend/repository/impl"
	"context"
	"encoding/json"
	"slices"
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
	rows, e := d.checkModuleAccess(db, grants, request.ModuleReadinessQuery{})
	must(e)
	if len(rows) != 5 || rows[0].Actions["create"] != "unconfigured" || rows[1].Status != "denied" || rows[2].Status != "missing" || rows[3].Status != "unavailable" || len(rows[4].Actions) != 1 || rows[4].Actions["query"] != "ok" {
		t.Fatalf("unexpected menu grants: %+v", rows)
	}
	child := model.SysMenu{Basic: basic(10), PageType: enum.MenuPageTypeLowCode, TableCode: "cost", MenuButtons: []model.SysMenuButton{
		{Basic: basic(21), MenuId: 10, EventAction: "update", Path: "/admin/generalization/update", Method: "PUT", IsButton: true},
		{Basic: basic(24), MenuId: 10, EventAction: "delete", Path: "/admin/generalization/delete", Method: "DELETE", IsButton: true, IsDisabled: true},
		{Basic: basic(25), MenuId: 10, EventAction: "create", Path: "/admin/generalization/create", Method: "POST", IsButton: true},
	}}
	r := grants.check(ModuleAccess{Kind: "detail"}, child, false, request.ModuleReadinessQuery{})
	if len(r.Actions) != 4 || r.Actions["detail"] != "viaUpdate" || r.Actions["delete"] != "disabled" || r.Actions["create"] != "denied" {
		t.Fatalf("incorrect detail access: %+v", r)
	}
	child.IsHidden = true
	if grants.check(ModuleAccess{}, child, false, request.ModuleReadinessQuery{}).Status != "disabled" {
		t.Fatal("hidden page reported available")
	}
}

func TestModuleReadinessScenes(t *testing.T) {
	db := sysTableCacheTestDB(t)
	if err := db.AutoMigrate(&model.SysMenu{}, &model.SysMenuButton{}); err != nil {
		t.Fatal(err)
	}
	lookup := func(code string) *metadata.RelationDisplayMetadata {
		return &metadata.RelationDisplayMetadata{TargetTableCode: code}
	}
	d := designContext{master: metadata.TableMetadata{Code: "shipment"}, children: map[int]metadata.TableMetadata{
		2: {Code: "cost", Fields: []metadata.FieldMetadata{
			{Code: "parent_id", DetailVisible: true, Relation: lookup("hidden_parent")},
			{Code: "fee_id", InsertVisible: true, Relation: lookup("fees")},
			{Code: "payer_id", UpdateVisible: true, Relation: lookup("payers")},
		}},
	}}
	d.packageData.Relations = []designRelation{{Table: "cost", Foreign: "parent_id"}}
	menu := model.SysMenu{Basic: model.Basic{Id: 10, State: true}, Name: "cost_entry", TableCode: "cost", PageType: enum.MenuPageTypeLowCode}
	button := model.SysMenuButton{Basic: model.Basic{Id: 11, State: true}, MenuId: 10, Code: "cost_update", EventAction: "update", Path: "/admin/generalization/update", Method: "PUT", IsButton: true}
	if err := db.Create(&menu).Error; err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&button).Error; err != nil {
		t.Fatal(err)
	}
	g := moduleGrants{menus: map[int]bool{10: true}, buttons: map[[2]int]bool{{10, 11}: true}}
	for _, tc := range []struct {
		opts          request.ModuleReadinessQuery
		tables, child []string
	}{
		{request.ModuleReadinessQuery{Scene: "detail"}, []string{"shipment", "cost"}, []string{"detail"}},
		{request.ModuleReadinessQuery{Scene: "create"}, []string{"shipment", "cost", "fees"}, []string{"create"}},
		{request.ModuleReadinessQuery{Scene: "update"}, []string{"shipment", "cost", "payers"}, []string{"update"}},
		{request.ModuleReadinessQuery{Scene: "update", AddLines: true, RemoveLines: true}, []string{"shipment", "cost", "fees", "payers"}, []string{"update", "create", "delete"}},
		{request.ModuleReadinessQuery{Scene: "delete"}, []string{"shipment"}, nil},
	} {
		rows, err := d.checkModuleAccess(db, g, tc.opts)
		if err != nil {
			t.Fatal(err)
		}
		var tables []string
		for _, r := range rows {
			tables = append(tables, r.Table)
			if r.Kind == "master" && !slices.Equal(r.Required, []string{"query", tc.opts.Scene}) {
				t.Fatalf("wrong master: %+v", r)
			}
			if r.Kind == "detail" {
				if !slices.Equal(r.Required, tc.child) || len(r.Actions) != len(tc.child) || r.MenuCode != "cost_entry" {
					t.Fatalf("wrong detail: %+v", r)
				}
				if tc.opts.Scene == "detail" && r.Actions["detail"] != "viaUpdate" {
					t.Fatal("missing update fallback")
				}
			}
			if r.Kind == "lookup" && !slices.Equal(r.Required, []string{"query"}) {
				t.Fatalf("wrong lookup: %+v", r)
			}
		}
		if !slices.Equal(tables, tc.tables) {
			t.Fatalf("%+v: got %v", tc.opts, tables)
		}
	}
}

func TestModuleReadinessRoleIsolation(t *testing.T) {
	db := sysTableCacheTestDB(t)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.SysRole{}, &model.SysUserRole{}, &model.SysMenu{}, &model.SysMenuButton{}, &model.SysRoleMenu{}, &model.SysRoleMenuButton{}))
	p := &database.PrimaryDB{DB: db}
	menus := NewSysMenuService(impl.NewSysMenuRepositoryImpl(p), impl.NewSysRoleMenuRepositoryImpl(p), impl.NewSysRoleRepositoryImpl(p), impl.NewSysRoleMenuButtonRepositoryImpl(p), impl.NewSysUserRoleRepositoryImpl(p), impl.NewSysMenuButtonRepositoryImpl(p), nil, nil, nil)
	basic := func(id int) model.Basic { return model.Basic{Id: id, State: true} }
	must(db.Create(&model.SysRole{Basic: basic(1), Name: "designer"}).Error)
	must(db.Create(&model.SysRole{Basic: basic(2), Name: "viewer"}).Error)
	must(db.Create(&model.SysUserRole{UserId: 7, RoleId: 1}).Error)
	must(db.Create(&model.SysMenu{Basic: basic(10), Name: "system_role"}).Error)
	must(db.Create(&model.SysRoleMenu{RoleId: 1, MenuId: 10}).Error)
	for id, b := range map[int]model.SysMenuButton{
		11: {Code: "system_role_query", EventAction: "query"},
		12: {Code: "system_role_detail", EventAction: "detail"},
		13: {Code: "system_role_permission_button_query", EventAction: "query_button"},
	} {
		b.Basic = basic(id)
		b.MenuId = 10
		must(db.Create(&b).Error)
		if id != 13 {
			must(db.Create(&model.SysRoleMenuButton{RoleId: 1, MenuId: 10, ButtonId: id}).Error)
		}
	}
	role := 2
	if _, err := menus.moduleGrants(7, &role); err != myerrors.ErrPermissionDenied {
		t.Fatalf("simulated without role permission: %v", err)
	}
	must(db.Create(&model.SysRoleMenuButton{RoleId: 1, MenuId: 10, ButtonId: 13}).Error)
	current, err := menus.moduleGrants(7, nil)
	must(err)
	empty, err := menus.moduleGrants(7, &role)
	must(err)
	if !current.menus[10] || len(empty.menus)+len(empty.buttons) != 0 {
		t.Fatal("simulated grants inherited caller permissions")
	}
	must(db.Create(&model.SysRoleMenu{RoleId: 2, MenuId: 20}).Error)
	must(db.Create(&model.SysRoleMenuButton{RoleId: 2, MenuId: 20, ButtonId: 21}).Error)
	review, err := menus.moduleGrants(7, &role)
	must(err)
	if !review.menus[20] || !review.buttons[[2]int{20, 21}] || review.menus[10] || current.menus[20] {
		t.Fatal("role grants mixed")
	}
	must(db.Model(&model.SysRole{}).Where("id = ?", role).Update("state", false).Error)
	if _, err = menus.moduleGrants(7, &role); err == nil {
		t.Fatal("disabled role accepted")
	}
	role = 3
	if _, err = menus.moduleGrants(7, &role); err == nil {
		t.Fatal("missing role accepted")
	}
	s, _, _ := newSysTableCacheTestService(db)
	if _, err = s.ModuleReadiness(context.Background(), menus, 10, 7, request.ModuleReadinessQuery{Scene: "detail", AddLines: true}); err != myerrors.ErrParamInvalid {
		t.Fatal("line edits in read-only scene")
	}
}

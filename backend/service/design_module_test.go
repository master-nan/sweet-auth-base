package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/model"
	"encoding/json"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func moduleFixture(t *testing.T, base int, designed bool) (*SysTableService, *gorm.DB) {
	t.Helper()
	svc, db := packageFixture(t, base, designed)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(db.AutoMigrate(&model.SysMenu{}, &model.SysMenuButton{}))
	basic := func(n int) model.Basic { return model.Basic{Id: base + n, State: true} }
	must(db.Model(&model.SysTableField{}).Where("sequence = 0").Update("sequence", 1).Error)
	must(db.Model(&model.SysTableField{}).Where("field_type = ?", enum.DecimalFieldType).Update("numeric_precision", 18).Error)
	for i, code := range []string{"id", "waybill_id", "waybill_id"} {
		must(db.Create(&model.SysTableField{Basic: basic(40 + i), TableId: base + i + 1, FieldName: code, FieldCode: code, FieldType: enum.BigIntFieldType, IsPrimaryKey: i == 0}).Error)
	}
	must(db.Create(&model.SysMenu{Basic: basic(50), PageType: enum.MenuPageTypeLowCode, Name: "waybill_list", Title: "运单", TableCode: "waybill", Path: "/private-route"}).Error)
	must(db.Create(&model.SysMenu{Basic: basic(51), PageType: enum.MenuPageTypeLowCode, Name: "unrelated", TableCode: "waybill,other"}).Error)
	must(db.Create(&model.SysMenuButton{Basic: basic(60), MenuId: base + 50, Code: "waybill_edit", Name: "编辑", EventAction: "update", Color: "primary", DisplayMode: enum.ButtonDisplayAuto, Path: "/private-api", BeforeHooks: "private-hook"}).Error)
	must(db.Create(&model.SysMenuButton{Basic: basic(61), MenuId: base + 50, Code: "api_only"}).Error)
	must(db.Model(&model.SysMenuButton{}).Where("id = ?", base+61).Update("is_button", false).Error)
	if designed {
		must(db.Model(&model.SysTableField{}).Where("id = ?", base+10).Updates(map[string]any{"field_name": "客户名称", "sequence": 3, "is_update_readonly": true, "is_list_show": false}).Error)
		must(db.Model(&model.SysTableField{}).Where("id = ?", base+21).Updates(map[string]any{"field_name": "费用", "detail_visible": false}).Error)
		must(db.Model(&model.SysTableRelation{}).Where("id = ?", base+30).Updates(map[string]any{"document_tab": "运单收入", "quantity_field": "amount"}).Error)
		must(db.Model(&model.SysMenu{}).Where("id = ?", base+50).Updates(map[string]any{"title": "运单登记", "sequence": 5, "icon": "local_shipping"}).Error)
		must(db.Model(&model.SysMenuButton{}).Where("id = ?", base+60).Updates(map[string]any{"name": "修改", "color": "positive", "display_mode": "icon_text"}).Error)
	}
	return svc, db
}

func TestDesignModuleTransfer(t *testing.T) {
	ctx := ginTestContext()
	source, _ := moduleFixture(t, 313000, true)
	target, db := moduleFixture(t, 712000, false)
	const id = 712001
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	export := func(s *SysTableService, id int) DesignPackage {
		t.Helper()
		p, e := s.ExportDesign(ctx, id, "module")
		must(e)
		return p
	}
	encode := func(p DesignPackage) json.RawMessage { b, e := json.Marshal(p); must(e); return b }
	pkg := export(source, 313001)
	raw := encode(pkg)
	for _, value := range []string{"3130", "private", "api_only", "unrelated", "password", "before_hooks", "roles"} {
		if strings.Contains(string(raw), value) {
			t.Fatalf("package leaked %s", value)
		}
	}
	before := export(target, id)
	req := request.DesignTransfer{Mode: "check", Package: raw}
	if _, e := target.ImportDesign(ctx, id, req); e == nil {
		t.Fatal("module imported without explicit scope")
	}
	req.Scope = "module"
	review, e := target.ImportDesign(ctx, id, req)
	must(e)
	if len(review.Changes) != 9 || review.Applied || !reflect.DeepEqual(before, review.Backup) || !reflect.DeepEqual(before, export(target, id)) {
		t.Fatalf("bad preview %v", review.Changes)
	}
	req.Mode = "apply"
	req.Revision = review.Revision
	must(db.Model(&model.SysMenu{}).Where("id = ?", 712050).Update("title", "并发编辑").Error)
	if _, e := target.ImportDesign(ctx, id, req); e == nil {
		t.Fatal("stale menu accepted")
	}
	must(db.Model(&model.SysMenu{}).Where("id = ?", 712050).Update("title", "运单").Error)
	must(db.Exec("CREATE TRIGGER refuse_button BEFORE UPDATE ON sys_menu_button BEGIN SELECT RAISE(ABORT, 'button failure'); END").Error)
	if _, e := target.ImportDesign(ctx, id, req); e == nil || !strings.Contains(e.Error(), "button failure") {
		t.Fatalf("failure injection: %v", e)
	}
	must(db.Exec("DROP TRIGGER refuse_button").Error)
	if !reflect.DeepEqual(before, export(target, id)) {
		t.Fatal("partial writes after failure")
	}
	result, e := target.ImportDesign(ctx, id, req)
	must(e)
	if !result.Applied || !reflect.DeepEqual(pkg, export(target, id)) {
		t.Fatal("module did not round trip")
	}
	var b model.SysMenuButton
	must(db.First(&b, 712060).Error)
	if b.Path != "/private-api" || b.BeforeHooks != "private-hook" || b.MenuId != 712050 {
		t.Fatal("button permissions or binding changed")
	}
	restore := request.DesignTransfer{Scope: "module", Mode: "check", Package: encode(review.Backup)}
	check, e := target.ImportDesign(ctx, id, restore)
	must(e)
	restore.Mode = "apply"
	restore.Revision = check.Revision
	_, e = target.ImportDesign(ctx, id, restore)
	must(e)
	if !reflect.DeepEqual(before, export(target, id)) {
		t.Fatal("backup was not restorable")
	}
}

func TestDesignModuleRejectedChanges(t *testing.T) {
	svc, _ := moduleFixture(t, 95000, true)
	ctx := ginTestContext()
	for name, edit := range map[string]func(*DesignPackage){
		"action": func(p *DesignPackage) { p.Menus[0].Buttons[0].Action = "delete" },
		"button": func(p *DesignPackage) { p.Menus[0].Buttons = nil },
		"menu":   func(p *DesignPackage) { p.Menus[0].Name = "system_menu" },
		"icon":   func(p *DesignPackage) { p.Menus[0].Buttons[0].Icon = "img:external" },
		"field":  func(p *DesignPackage) { p.Fields[0].Update = "unknown" },
		"protected": func(p *DesignPackage) {
			for i, f := range p.Fields {
				if f.Code == "id" {
					p.Fields[i].Insert = "edit"
				}
			}
		},
		"invalid list": func(p *DesignPackage) {
			for i, f := range p.Fields {
				if f.Code == "status" {
					p.Fields[i].List = false
				}
			}
		},
		"foreign key":        func(p *DesignPackage) { p.Relations[0].Foreign = "other_id" },
		"invalid metric":     func(p *DesignPackage) { p.Relations[0].Amount = "waybill_id" },
		"broken calculation": func(p *DesignPackage) { p.Relations[0].Amount = "" },
	} {
		t.Run(name, func(t *testing.T) {
			p, e := svc.ExportDesign(ctx, 95001, "module")
			if e != nil {
				t.Fatal(e)
			}
			edit(&p)
			raw, e := json.Marshal(p)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = svc.ImportDesign(ctx, 95001, request.DesignTransfer{Mode: "check", Scope: "module", Package: raw}); e == nil {
				t.Fatal("invalid module accepted")
			}
		})
	}
}

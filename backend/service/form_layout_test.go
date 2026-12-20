package service

import (
	"backend/dto/request"
	"backend/enum"
	"backend/model"
	"testing"
)

func TestFormLayoutRoundTrip(t *testing.T) {
	db := sysTableCacheTestDB(t)
	makeTable := func(id int, code, name string, fields ...string) model.SysTable {
		table := model.SysTable{Basic: model.Basic{Id: id, State: true}, TableCode: code, TableName: name, TableType: enum.System}
		for i, key := range fields {
			table.TableFields = append(table.TableFields, model.SysTableField{Basic: model.Basic{Id: id*10 + i, State: true}, TableId: id, FieldCode: key, FieldName: key, Sequence: uint8(i + 1), FieldType: enum.VarcharFieldType, InputType: enum.InputType, IsInsertShow: true, IsUpdateShow: true})
		}
		if err := db.Create(&table).Error; err != nil {
			t.Fatal(err)
		}
		return table
	}
	master := makeTable(10, "tms_waybill", "TMS运单", "waybill_no", "company_id", "customer_name", "status")
	child := makeTable(11, "demo_way_goods", "货物明细", "waybill_id", "goods_name", "pieces")
	rel := model.SysTableRelation{Basic: model.Basic{Id: 300, State: true}, TableId: master.Id, RelatedTableId: child.Id, ReferenceKey: "id", ForeignKey: "waybill_id", RelationType: enum.OneToMany, DocumentTab: "货物明细", QuantityField: "pieces"}
	if err := db.Create(&rel).Error; err != nil {
		t.Fatal(err)
	}
	svc, _, _ := newSysTableCacheTestService(db)
	ctx := ginTestContext()
	if _, err := svc.GetTableById(master.Id); err != nil {
		t.Fatal(err)
	}
	span := uint8(2)
	edit := request.FormLayoutEdit{Layout: model.FormLayout{Columns: 3, Sections: []model.FormSection{
		{Title: "基本信息", FieldIDs: []int{100, 103}}, {Title: "客户信息", FieldIDs: []int{102, 101}},
	}, Tabs: []model.FormTab{{RelationID: 300, FieldIDs: []int{112, 111}}}}, Widths: []request.FormWidthChange{{FieldID: 102, FormSpan: &span}}}
	save := func() error {
		return svc.UpdateTable(ctx, request.TableUpdateReq{Id: master.Id, TableName: "ignored", LayoutEdit: &edit})
	}
	if err := save(); err != nil {
		t.Fatal(err)
	}
	conf, err := svc.GetTableByIdResponse(master.Id)
	if err != nil || conf.FormLayout == nil || conf.TableName != master.TableName || conf.TableFields[2].FormSpan != 2 || conf.TableFields[2].DetailSpan != 0 {
		t.Fatalf("config not refreshed: %+v, %v", conf, err)
	}
	if err := svc.UpdateTable(ctx, request.TableUpdateReq{Id: master.Id, TableName: "运单"}); err != nil {
		t.Fatal(err)
	}
	rt, err := svc.metadataRuntime.GetTableResponse(ctx, master.TableCode)
	if err != nil || rt.FormLayout == nil || rt.FormLayout.Columns != 3 || rt.FormLayout.Sections[1].FieldIDs[0] != 102 || rt.FormLayout.Tabs[0].FieldIDs[0] != 112 || rt.TableRelations[0].QuantityField != "pieces" {
		t.Fatalf("lost runtime layout: %+v, %v", rt, err)
	}
	for _, ids := range [][]int{{111, 111}, {110}, {100}, {999}} {
		edit.Layout.Tabs[0].FieldIDs = ids
		if save() == nil {
			t.Fatalf("accepted invalid child fields %v", ids)
		}
	}
	edit.Layout.Tabs = nil
	edit.Widths[0].FieldID = 111
	if save() == nil {
		t.Fatal("accepted another table's width")
	}
	edit.Widths = nil
	edit.Layout.Sections[1].FieldIDs = []int{100}
	if save() == nil {
		t.Fatal("duplicate field across sections")
	}
}

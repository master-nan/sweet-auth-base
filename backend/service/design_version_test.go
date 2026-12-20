package service

import (
	"backend/dto/request"
	"backend/internal/audit"
	"backend/model"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"gorm.io/gorm"
)

func TestDesignVersions(t *testing.T) {
	const id = 835001
	svc, db := moduleFixture(t, id-1, true)
	ctx := audit.WithAuditSubject(context.Background(), audit.NewAuditSubject(9, "tester"))
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	list := func() DesignVersionList { v, e := svc.DesignVersions(ctx, id, 0); must(e); return v }
	compare := func(from, to int) VersionComparison {
		diff, e := svc.CompareDesignVersions(ctx, id, from, to)
		must(e)
		return diff
	}
	restore := func(n int, rev string) error {
		return svc.SaveDesignVersion(ctx, id, request.DesignVersionEdit{Mode: "restore", Number: n, Revision: rev})
	}
	get := func() *versionState { v, e := currentDesign(db, id, false); must(e); return v }
	original := get()
	if strings.Contains(original.raw, "private") || strings.Contains(original.raw, "password") {
		t.Fatal("sensitive metadata in history")
	}
	must(svc.SaveDesignVersion(ctx, id, request.DesignVersionEdit{Mode: "manual", Note: "基线"}))
	changed := get()
	changed.Layout.Sections[0].Title = "客户信息"
	changed.Layout.Rules[0].Enabled = false
	changed.Layout.Tabs[0], changed.Layout.Tabs[1] = changed.Layout.Tabs[1], changed.Layout.Tabs[0]
	changed.Layout.ListView.Dense = false
	must(svc.updateFormLayout(ctx, id, &request.FormLayoutEdit{Layout: *changed.Layout}))
	must(svc.editDesign(ctx, id+1, "fields", func(tx *gorm.DB) error {
		return tx.Model(&model.SysTableField{}).Where("id = ?", id+21).Updates(map[string]any{"field_name": "客户", "is_update_readonly": true, "is_quick_search": true}).Error
	}))
	must(svc.editDesign(ctx, id, "relations", func(tx *gorm.DB) error {
		return tx.Model(&model.SysTableRelation{}).Where("id = ?", id+29).Update("document_tab", "收入明细").Error
	}))
	v := list()
	if v.Active != 4 || len(v.Versions) != 4 || v.Versions[1].Reason != "related" || v.Versions[2].CreateName == nil || *v.Versions[2].CreateName != "tester" {
		t.Fatalf("bad version list %+v", v)
	}
	encoded, _ := json.Marshal(v)
	if strings.Contains(string(encoded), "customer") {
		t.Fatal("snapshot exposed in list")
	}
	diff := compare(1, 4)
	areas := map[string]bool{}
	for _, c := range diff.Changes {
		areas[c.Area] = true
	}
	if !diff.Compatible || len(areas) != 6 {
		t.Fatalf("wrong diff %+v", diff)
	}
	before := get()
	check := compare(0, 1)
	if restore(1, diff.Revision) == nil || get().digest != before.digest {
		t.Fatal("stale request applied")
	}
	if _, err := svc.CompareDesignVersions(ctx, id+2, 0, 4); err == nil {
		t.Fatal("cross-table history read")
	}
	must(db.Exec("CREATE TRIGGER reject_restore BEFORE INSERT ON sys_design_version WHEN NEW.reason = 'restore' BEGIN SELECT RAISE(ABORT, 'failed snapshot'); END").Error)
	if restore(1, check.Revision) == nil || get().digest != before.digest || list().Active != 4 {
		t.Fatal("failed to roll back")
	}
	must(db.Exec("DROP TRIGGER reject_restore").Error)
	must(restore(1, check.Revision))
	if get().digest != original.digest || list().Active != 5 || list().Versions[0].Source != 1 {
		t.Fatal("incomplete restoration")
	}
	must(restore(4, compare(0, 4).Revision))
	if get().digest != before.digest || list().Active != 6 {
		t.Fatal("undo failed")
	}
	must(db.Model(&model.SysTableField{}).Where("id = ?", id+21).Update("field_code", "payer_changed").Error)
	blocked := compare(0, 1)
	if blocked.Compatible || restore(1, blocked.Revision) == nil {
		t.Fatal("schema drift ignored")
	}
	must(db.Model(&model.SysDesignVersion{}).Where("table_id=? AND number=?", id, 1).Update("snapshot", "{}").Error)
	if _, err := svc.CompareDesignVersions(ctx, id, 0, 1); err == nil {
		t.Fatal("damaged snapshot accepted")
	}
}

package service

import (
	myerrors "backend/internal/errors"
	"backend/model"
	"strings"
	"sync"
	"testing"
)

func (f documentFixture) revision(t *testing.T, id int) string {
	t.Helper()
	row, err := f.svc.GetByIdWithDataPermission(f.ctx, f.master, id, model.DataPermissionOperationDetail)
	if err != nil {
		t.Fatal(err)
	}
	revision, err := f.svc.DocumentRevision(f.ctx, f.master, row, false)
	if err != nil {
		t.Fatal(err)
	}
	return revision
}

func (f documentFixture) submit(id int, token, revision, label string) (int, error) {
	data := map[string]any{"label": label}
	return f.svc.WriteOnce(f.ctx, f.master, id, token, revision, data, func(s *GeneralizationService) (int, error) {
		return s.SaveDocument(f.ctx, f.master, id, data, nil)
	})
}

func TestWriteReceiptAndRevision(t *testing.T) {
	f := ruleFixture(t)
	f.master.FormLayout = nil
	if err := f.db.Exec("CREATE UNIQUE INDEX uq_label ON doc_masters(label)").Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.submit(0, "", "", "first"); err == nil {
		t.Fatal("missing token")
	}
	id, err := f.submit(0, "create-01", "", "first")
	if err != nil || id == 0 {
		t.Fatal(id, err)
	}
	if again, err := f.submit(0, "create-01", "", "first"); err != nil || again != id {
		t.Fatal(again, err)
	}
	if _, err := f.submit(0, "create-01", "", "different"); err == nil {
		t.Fatal("same token changed content")
	}
	if _, err := f.submit(0, "create-02", "", "first"); err == nil || !strings.Contains(myerrors.SafeMessageOf(err), "label已存在") {
		t.Fatal(err)
	}
	// A failed write must not consume a token.
	if _, err := f.submit(0, "create-02", "", "free"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.submit(id, "update-01", "", "edited"); err == nil {
		t.Fatal("missing version")
	}
	rev := f.revision(t, id)
	for range 2 {
		if _, err := f.submit(id, "update-01", rev, "edited"); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.submit(id, "update-02", rev, "lost"); myerrors.KindOf(err) != myerrors.KindConflict {
		t.Fatal(err)
	}
	rev = f.revision(t, id)
	if err := f.db.Exec("INSERT INTO doc_lines(id,master_id,label) VALUES (10,?,'line')", id).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := f.submit(id, "update-03", rev, "lost"); myerrors.KindOf(err) != myerrors.KindConflict {
		t.Fatal(err)
	}
	var n int64
	if err := f.db.Model(&model.SysWriteReceipt{}).Count(&n).Error; err != nil || n != 3 {
		t.Fatal(n, err)
	}
	if err := f.db.Model(&model.SysDocumentHistory{}).Count(&n).Error; err != nil || n != 3 {
		t.Fatal(n, err)
	}
}

func TestUnopenedLineEditRejectsOldDocument(t *testing.T) {
	f := ruleFixture(t)
	f.master.FormLayout = nil
	if err := f.db.Exec("INSERT INTO doc_masters VALUES (10, 'first')").Error; err != nil {
		t.Fatal(err)
	}
	for i := 1; i <= 21; i++ {
		if err := f.db.Exec("INSERT INTO doc_lines VALUES (?,10,'income','10.01')", i).Error; err != nil {
			t.Fatal(err)
		}
	}
	old := f.revision(t, 10)
	if err := f.db.Exec("UPDATE doc_lines SET amount='15.01' WHERE id=21").Error; err != nil {
		t.Fatal(err)
	}
	before := f.snapshot(t)
	if _, err := f.submit(10, "stale-header", old, "modified"); myerrors.KindOf(err) != myerrors.KindConflict {
		t.Fatalf("last page change ignored: %v", err)
	}
	f.assertUnchanged(t, before)
	if _, err := f.submit(10, "new-header", f.revision(t, 10), "modified"); err != nil {
		t.Fatal(err)
	}
}

func TestRelatedDeleteAndBatchAtomicity(t *testing.T) {
	f := ruleFixture(t)
	for _, stmt := range []string{
		"INSERT INTO doc_masters VALUES(1,'free'),(2,'linked')",
		"INSERT INTO doc_lines(id,master_id,label) VALUES(3,2,'line')",
	} {
		if err := f.db.Exec(stmt).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, err := range []error{f.svc.DeleteWithDataPermission(f.ctx, f.master, 2), f.svc.BatchDeleteWithDataPermission(f.ctx, f.master, []int{1, 2})} {
		if !strings.Contains(myerrors.SafeMessageOf(err), "仍有关联") {
			t.Fatal(err)
		}
	}
	if len(f.snapshot(t).Masters) != 2 {
		t.Fatal("partial delete")
	}
	if err := f.svc.DeleteWithDataPermission(f.ctx, f.lines.Table, 3); err != nil {
		t.Fatal(err)
	}
	if err := f.svc.BatchDeleteWithDataPermission(f.ctx, f.master, []int{1, 2}); err != nil {
		t.Fatal(err)
	}
}

func TestExcelDuplicateMappedContent(t *testing.T) {
	f, targets, ss, mapping := excelFixture(t)
	result, err := f.svc.ImportExcel(f.ctx, targets, ss, mapping, true)
	if err != nil || !result.Imported {
		t.Fatal(result, err)
	}
	ss[0].Rows[0], ss[0].Rows[1] = ss[0].Rows[1], ss[0].Rows[0]
	ss[1].Rows[0], ss[1].Rows[2] = ss[1].Rows[2], ss[1].Rows[0]
	for i := range ss[0].Rows {
		v := ss[0].Rows[i].Values
		v[0], v[1] = "new-"+v[1], v[0]
	}
	mapping.Sheets[1].Columns = map[string]int{excelKey: 1, "label": 2}
	for _, s := range ss[1:] {
		for _, row := range s.Rows {
			row.Values[0] = "new-" + row.Values[0]
		}
	}
	for _, commit := range []bool{false, true} {
		res, err := f.svc.ImportExcel(f.ctx, targets, ss, mapping, commit)
		if err != nil || res.Imported || res.Errors != 1 || !strings.Contains(res.Issues[0].Message, "请勿重复") {
			t.Fatal(res, err)
		}
	}
	if len(f.snapshot(t).Masters) != 2 {
		t.Fatal("imported twice")
	}
}

func TestConcurrentDocumentWritesPostgreSQL(t *testing.T) {
	f := newDocumentFixture(t, openSysTableRelationPostgreSQL(t))
	f.master.TableRelations = nil
	var ids [2]int
	var errs [2]error
	run := func(fn func(int) (int, error)) {
		var wg sync.WaitGroup
		gate := make(chan struct{})
		for i := range 2 {
			wg.Add(1)
			go func() { defer wg.Done(); <-gate; ids[i], errs[i] = fn(i) }()
		}
		close(gate)
		wg.Wait()
	}
	run(func(int) (int, error) { return f.submit(0, "retry-0001", "", "first") })
	if ids[0] == 0 || ids[0] != ids[1] || errs[0] != nil || errs[1] != nil || len(f.snapshot(t).Masters) != 1 {
		t.Fatal(ids, errs)
	}
	id := ids[0]
	rev := f.revision(t, id)
	run(func(i int) (int, error) {
		name := []string{"editor-A", "editor-B"}[i]
		return f.submit(id, name, rev, name)
	})
	if errs[0] == nil {
		errs[0], errs[1] = errs[1], errs[0]
	}
	if errs[1] != nil || myerrors.KindOf(errs[0]) != myerrors.KindConflict {
		t.Fatal(errs)
	}
}

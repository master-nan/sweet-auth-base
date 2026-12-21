package sheetio

import (
	"github.com/xuri/excelize/v2"
	"testing"
)

func TestValueOnlyWorkbook(t *testing.T) {
	data, err := Write([]Sheet{{Name: "数据", Headers: []string{"编号", "备注"}, Rows: []Row{{}, {Values: []string{"001020304050607080", "=1+1"}}}}})
	if err != nil {
		t.Fatal(err)
	}
	ss, err := Read(data)
	if err != nil || len(ss) != 1 || ss[0].Count != 1 || ss[0].Rows[0].Number != 3 || ss[0].Sample[0] != "001020304050607080" || ss[0].Sample[1] != "=1+1" {
		t.Fatal(ss, err)
	}
	book := excelize.NewFile()
	defer book.Close()
	if err := book.SetCellFormula("Sheet1", "A1", "=1+1"); err != nil {
		t.Fatal(err)
	}
	buf, err := book.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	for _, invalid := range [][]byte{buf.Bytes(), []byte("broken"), make([]byte, MaxFile+1)} {
		if _, err := Read(invalid); err == nil {
			t.Fatal("accepted invalid workbook")
		}
	}
	used := map[string]bool{}
	if SheetName("收/入", used) != "收_入" || SheetName("收:入", used) != "收_入-2" {
		t.Fatal(used)
	}
}

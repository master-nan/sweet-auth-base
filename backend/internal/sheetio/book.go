// Package sheetio handles bounded, value-only Excel workbooks. It has no database access.
package sheetio

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	myerrors "backend/internal/errors"
	"github.com/xuri/excelize/v2"
)

const (
	MaxFile     = 8 << 20
	maxExpanded = 32 << 20
	MaxRows     = 5000
	MaxColumns  = 128
	MaxSheets   = 20
)

type Sheet struct {
	Name     string   `json:"name"`
	Headers  []string `json:"headers"`
	Sample   []string `json:"sample"`
	Count    int      `json:"count"`
	Rows     []Row    `json:"-"`
	Date1904 bool     `json:"-"`
}
type Row struct {
	Number int
	Values []string
}

func SheetName(label string, used map[string]bool) string {
	label = strings.Map(func(r rune) rune {
		if strings.ContainsRune(":/\\?*[]", r) || r < 32 {
			return '_'
		}
		return r
	}, strings.Trim(label, " '"))
	if label == "" {
		label = "数据"
	}
	for n := 1; ; n++ {
		suffix := ""
		if n > 1 {
			suffix = fmt.Sprintf("-%d", n)
		}
		name := strings.TrimRight(fmt.Sprintf("%.*s", 31-len(suffix), label), "'") + suffix
		if !used[strings.ToLower(name)] {
			used[strings.ToLower(name)] = true
			return name
		}
	}
}

// Check before reading shared strings or accepting cached formula results as business data.
func checkArchive(data []byte) error {
	invalid := myerrors.NewValidationError("请上传有效的 .xlsx 文件（不支持加密、宏或损坏的文件）")
	book, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil || len(book.File) > 512 {
		return invalid
	}
	remaining := uint64(maxExpanded)
	for _, entry := range book.File {
		if entry.UncompressedSize64 > remaining {
			return myerrors.NewValidationError("工作簿解压后不能超过 32 MB")
		}
		remaining -= entry.UncompressedSize64
		path := strings.ToLower(entry.Name)
		if strings.HasSuffix(path, "vbaproject.bin") {
			return invalid
		}
		if !strings.HasPrefix(path, "xl/worksheets/") || !strings.HasSuffix(path, ".xml") {
			continue
		}
		if err := checkSheet(entry); err != nil {
			return err
		}
	}
	return nil
}

func checkSheet(entry *zip.File) error {
	r, err := entry.Open()
	if err != nil {
		return myerrors.NewValidationError("工作表无法读取")
	}
	defer r.Close()
	decoder := xml.NewDecoder(r)
	var cell string
	for {
		token, err := decoder.Token()
		if err == io.EOF {
			return nil
		}
		if err != nil {
			return myerrors.NewValidationError("工作表内容已损坏")
		}
		start, ok := token.(xml.StartElement)
		if !ok {
			continue
		}
		switch start.Name.Local {
		case "c":
			for _, attr := range start.Attr {
				if attr.Name.Local == "r" {
					cell = attr.Value
				}
				if attr.Name.Local == "t" && attr.Value == "e" {
					return myerrors.NewValidationError("工作簿含 Excel 错误值，请修正后再导入")
				}
			}
		case "f":
			return myerrors.NewValidationError(fmt.Sprintf("工作簿含公式（%s），请复制并粘贴为值后导入", cell))
		}
	}
}

func Read(data []byte) ([]Sheet, error) {
	if len(data) > MaxFile {
		return nil, myerrors.NewValidationError("文件不能超过 8 MB")
	}
	if err := checkArchive(data); err != nil {
		return nil, err
	}
	f, err := excelize.OpenReader(bytes.NewReader(data), excelize.Options{UnzipSizeLimit: maxExpanded, UnzipXMLSizeLimit: maxExpanded, RawCellValue: true})
	if err != nil {
		return nil, myerrors.NewValidationError("无法打开 Excel 工作簿")
	}
	defer f.Close()
	props, err := f.GetWorkbookProps()
	if err != nil {
		return nil, myerrors.NewValidationError("无法读取工作簿日期设置")
	}
	names := f.GetSheetList()
	if len(names) > MaxSheets {
		return nil, myerrors.NewValidationError("工作表不能超过 20 张")
	}
	var sheets []Sheet
	total := 0
	for _, name := range names {
		sheet, err := readSheet(f, name)
		if err != nil {
			return nil, err
		}
		if len(sheet.Headers) == 0 {
			continue
		}
		sheet.Date1904 = props.Date1904 != nil && *props.Date1904
		total += sheet.Count
		if total > MaxRows {
			return nil, myerrors.NewValidationError("工作簿合计不能超过 5000 行数据")
		}
		sheets = append(sheets, sheet)
	}
	if len(sheets) == 0 {
		return nil, myerrors.NewValidationError("工作簿中没有表头")
	}
	return sheets, nil
}

func readSheet(f *excelize.File, name string) (Sheet, error) {
	sheet := Sheet{Name: name, Sample: []string{}}
	invalid := myerrors.NewValidationError(name + "：无法读取工作表")
	rows, err := f.Rows(name)
	if err != nil {
		return sheet, invalid
	}
	defer rows.Close()
	for n := 1; rows.Next(); n++ {
		if n > MaxRows+1 {
			return sheet, myerrors.NewValidationError(name + "：超过 5000 行，请删除多余空行或拆分文件")
		}
		cells, err := rows.Columns(excelize.Options{RawCellValue: true})
		if err != nil {
			return sheet, invalid
		}
		for i := range cells {
			cells[i] = strings.TrimSpace(cells[i])
		}
		for len(cells) > 0 && cells[len(cells)-1] == "" {
			cells = cells[:len(cells)-1]
		}
		if len(cells) == 0 {
			continue
		}
		if len(cells) > MaxColumns {
			return sheet, myerrors.NewValidationError(name + "：列数不能超过 128")
		}
		if n == 1 {
			sheet.Headers = cells
			continue
		}
		if len(cells) > len(sheet.Headers) {
			return sheet, myerrors.NewValidationError(fmt.Sprintf("%s 第 %d 行超出表头，请将列名放在第一行", name, n))
		}
		if sheet.Count == 0 {
			sheet.Sample = cells
		}
		sheet.Count++
		sheet.Rows = append(sheet.Rows, Row{n, cells})
	}
	if rows.Error() != nil {
		return sheet, invalid
	}
	return sheet, nil
}

func Write(sheets []Sheet) ([]byte, error) {
	if len(sheets) == 0 || len(sheets) > MaxSheets {
		return nil, myerrors.NewValidationError("需配置 1 至 20 张可用工作表")
	}
	f := excelize.NewFile()
	defer f.Close()
	head, err := f.NewStyle(&excelize.Style{Font: &excelize.Font{Color: "FFFFFF", Bold: true}, Fill: excelize.Fill{Type: "pattern", Pattern: 1, Color: []string{"405776"}}, Alignment: &excelize.Alignment{Vertical: "center", Horizontal: "center"}})
	if err != nil {
		return nil, err
	}
	text, err := f.NewStyle(&excelize.Style{NumFmt: 49})
	if err != nil {
		return nil, err
	}
	for i, s := range sheets {
		if len(s.Headers) == 0 || len(s.Headers) > MaxColumns {
			return nil, myerrors.NewValidationError(s.Name + "：需配置 1 至 128 个字段")
		}
		if i == 0 {
			err = f.SetSheetName("Sheet1", s.Name)
		} else {
			_, err = f.NewSheet(s.Name)
		}
		if err != nil {
			return nil, err
		}
		last, _ := excelize.ColumnNumberToName(len(s.Headers))
		if err = f.SetColWidth(s.Name, "A", last, 24); err != nil {
			return nil, err
		}
		if err = f.SetColStyle(s.Name, "A:"+last, text); err != nil {
			return nil, err
		}
		if err = f.SetRowHeight(s.Name, 1, 28); err != nil {
			return nil, err
		}
		if err = f.SetCellStyle(s.Name, "A1", last+"1", head); err != nil {
			return nil, err
		}
		if err = f.SetPanes(s.Name, &excelize.Panes{Freeze: true, YSplit: 1, TopLeftCell: "A2", ActivePane: "bottomLeft"}); err != nil {
			return nil, err
		}
		write := func(row int, values []string) error {
			for j, v := range values {
				if len([]rune(v)) > 32767 {
					return myerrors.NewValidationError(fmt.Sprintf("%s 第 %d 行内容超出 Excel 单元格长度", s.Name, row))
				}
				cell, _ := excelize.CoordinatesToCellName(j+1, row)
				if err := f.SetCellStr(s.Name, cell, v); err != nil {
					return err
				}
			}
			return nil
		}
		if err = write(1, s.Headers); err != nil {
			return nil, err
		}
		for j, row := range s.Rows {
			if err = write(j+2, row.Values); err != nil {
				return nil, err
			}
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

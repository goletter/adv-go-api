package excel_test

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"adv/pkg/excel"
	"github.com/xuri/excelize/v2"
)

func TestRoundTrip(t *testing.T) {
	table := excel.Table{
		Sheet: "账户需求", Headers: []string{"账户编号", "备注", "订单号"},
		Rows: [][]string{{"001", "=1+1", "12345678901234567890"}, {"002", "", "  保留空格 "}, {"003", "多行\n备注", ""}},
	}
	path := filepath.Join(t.TempDir(), "账户.xlsx")
	out, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := excel.Export(out, table); err != nil {
		out.Close()
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	book, err := excelize.OpenFile(path)
	if err != nil {
		t.Fatal(err)
	}
	defer book.Close()
	if formula, err := book.GetCellFormula(table.Sheet, "B2"); err != nil || formula != "" {
		t.Fatalf("formula %q: %v", formula, err)
	}
	in, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer in.Close()
	got, err := excel.Import(in, "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, table) {
		t.Fatalf("got %#v, want %#v", got, table)
	}
}

func TestSelectSheet(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	if _, err := f.NewSheet("数据"); err != nil {
		t.Fatal(err)
	}
	for cell, text := range map[string]string{"A1": "编号", "B1": "说明", "A3": "001"} {
		if err := f.SetCellStr("数据", cell, text); err != nil {
			t.Fatal(err)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	got, err := excel.Import(bytes.NewReader(buf.Bytes()), "数据")
	if err != nil || !reflect.DeepEqual(got.Rows, [][]string{{"001", ""}}) {
		t.Fatalf("%#v: %v", got, err)
	}
	for _, sheet := range []string{"", "不存在"} {
		if _, err := excel.Import(bytes.NewReader(buf.Bytes()), sheet); err == nil {
			t.Fatalf("accepted empty or missing sheet %q", sheet)
		}
	}
	if err := f.SetCellStr("数据", "C3", "extra"); err != nil {
		t.Fatal(err)
	}
	buf, err = f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	if _, err := excel.Import(buf, "数据"); err == nil || !strings.Contains(err.Error(), "row 3") {
		t.Fatalf("expected row 3 error, got %v", err)
	}
}

func TestInvalidTable(t *testing.T) {
	for _, table := range []excel.Table{
		{},
		{Headers: []string{"code", " "}},
		{Headers: []string{"code", " code "}},
		{Headers: []string{"code"}, Sheet: "a/b"},
		{Headers: []string{"code"}, Rows: [][]string{{"a", "b"}}},
		{Headers: []string{"code"}, Rows: [][]string{{strings.Repeat("x", 32768)}}},
	} {
		var buf bytes.Buffer
		if err := excel.Export(&buf, table); err == nil || buf.Len() != 0 {
			t.Fatalf("expected rejected export: %v", err)
		}
	}
	if _, err := excel.Import(strings.NewReader("invalid"), ""); err == nil {
		t.Fatal("accepted invalid workbook")
	}
}

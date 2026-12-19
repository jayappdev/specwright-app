package kbfiles

import (
	"archive/zip"
	"os"
	"path/filepath"
	"testing"
)

func workbook(t *testing.T, sheets map[string]string, order []string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "book.xlsx")
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	wb := `<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships"><sheets>`
	rels := `<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">`
	for i, name := range order {
		id := string(rune('1' + i))
		wb += `<sheet name="` + name + `" sheetId="` + id + `" r:id="rId` + id + `"/>`
		rels += `<Relationship Id="rId` + id + `" Target="worksheets/sheet` + id + `.xml"/>`
		w, _ := z.Create("xl/worksheets/sheet" + id + ".xml")
		_, _ = w.Write([]byte(`<worksheet><sheetData>` + sheets[name] + `</sheetData></worksheet>`))
	}
	w, _ := z.Create("xl/workbook.xml")
	_, _ = w.Write([]byte(wb + `</sheets></workbook>`))
	w, _ = z.Create("xl/_rels/workbook.xml.rels")
	_, _ = w.Write([]byte(rels + `</Relationships>`))
	_ = z.Close()
	_ = f.Close()
	return p
}

func TestExcelReadSheetsAndRange(t *testing.T) {
	row := func(r string, cells ...string) string {
		out := "<row>"
		for i, c := range cells {
			out += `<c r="` + string(rune('A'+i)) + r + `" t="inlineStr"><is><t>` + c + `</t></is></c>`
		}
		return out + "</row>"
	}
	p := workbook(t, map[string]string{
		"Sales": row("1", "Region", "Q1", "Q2", "Notes") + row("2", "North", "10", "12", "x") + row("3", "South", "8", "9", "y"),
		"Notes": row("1", "Ignore me"),
	}, []string{"Sales", "Notes"})
	names, err := ExcelSheets(p)
	if err != nil || len(names) != 2 || names[0] != "Sales" {
		t.Fatalf("%v %v", names, err)
	}
	got, err := ExcelRead(p, []string{"sales"}, "A1:C2")
	if err != nil {
		t.Fatal(err)
	}
	if want := "Region\tQ1\tQ2\nNorth\t10\t12"; got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	all, _ := ExcelRead(p, nil, "")
	if all != "## Sales\n\nRegion\tQ1\tQ2\tNotes\nNorth\t10\t12\tx\nSouth\t8\t9\ty\n\n## Notes\n\nIgnore me" {
		t.Fatalf("all: %q", all)
	}
	if cols, _ := ExcelRead(p, []string{"Sales"}, "B:C"); cols != "Q1\tQ2\n10\t12\n8\t9" {
		t.Fatalf("columns: %q", cols)
	}
	if rows, _ := ExcelRead(p, []string{"Sales"}, "2:3"); rows != "North\t10\t12\tx\nSouth\t8\t9\ty" {
		t.Fatalf("rows: %q", rows)
	}
	if _, err := ExcelRead(p, []string{"Q4"}, ""); err == nil {
		t.Fatal("a sheet that is not there")
	}
	for _, bad := range []string{"A0", "C1:A1", "1A", "!"} {
		if _, err := ParseRange(bad); err == nil {
			t.Errorf("%q is not a range", bad)
		}
	}
}

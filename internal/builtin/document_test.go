package builtin

import (
	"archive/zip"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// The documents export_doc writes read back with read_document: the PDF
// page by page, the Word file with its table as a table.
func TestReadDocumentRoundTrip(t *testing.T) {
	b, _ := box(t)
	md := "# Supplier terms\n\nPayment within **30 days**. Café prices – in EUR.\n\n| Item | Price |\n|---|---|\n| Tea | 4 |\n| Cake | 6 |\n"
	for _, to := range []string{"pdf", "docx"} {
		call(t, b, "export_doc", map[string]any{"markdown": md, "to": to, "out": "inbox/terms." + to})
	}
	pdf := call(t, b, "read_document", map[string]any{"path": "inbox/terms.pdf"})
	for _, want := range []string{"== inbox/terms.pdf (PDF, 1 page)", "## Page 1", "Supplier terms", "Payment within 30 days.", "Café prices – in EUR.", "Tea", "Cake"} {
		if !strings.Contains(pdf, want) {
			t.Errorf("PDF: missing %q in\n%s", want, pdf)
		}
	}
	doc := call(t, b, "read_document", map[string]any{"path": "inbox/terms.docx"})
	for _, want := range []string{"== inbox/terms.docx (Word)", "Supplier terms", "| Item | Price |", "| --- | --- |", "| Tea | 4 |"} {
		if !strings.Contains(doc, want) {
			t.Errorf("Word: missing %q in\n%s", want, doc)
		}
	}
	// read_file points to read_document instead of calling it binary
	if out := call(t, b, "read_file", map[string]any{"path": "inbox/terms.pdf"}); !strings.Contains(out, "read its text and tables with read_document") {
		t.Fatalf("read_file on a PDF: %s", out)
	}
	// both in one call
	both := call(t, b, "read_document", map[string]any{"paths": []any{"inbox/terms.pdf", "inbox/terms.docx", "README.md"}})
	if !strings.Contains(both, "(PDF, 1 page)") || !strings.Contains(both, "(Word)") || !strings.Contains(both, "== README.md: .md files are not documents") {
		t.Fatalf("several:\n%s", both)
	}
}

// xlsx writes a minimal workbook with named sheets.
func xlsx(t *testing.T, p string, sheets map[string]string, order []string) {
	t.Helper()
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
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
		w.Write([]byte(`<worksheet><sheetData>` + sheets[name] + `</sheetData></worksheet>`))
	}
	w, _ := z.Create("xl/workbook.xml")
	w.Write([]byte(wb + `</sheets></workbook>`))
	w, _ = z.Create("xl/_rels/workbook.xml.rels")
	w.Write([]byte(rels + `</Relationships>`))
	z.Close()
	f.Close()
}

func TestReadDocumentSheetsAndPages(t *testing.T) {
	b, root := box(t)
	row := func(r, a, c string) string {
		return `<row><c r="A` + r + `" t="inlineStr"><is><t>` + a + `</t></is></c><c r="B` + r + `"><v>` + c + `</v></c></row>`
	}
	xlsx(t, filepath.Join(root, "finance/budget.xlsx"), map[string]string{
		"Q3":      row("1", "Team", "1") + row("2", "Ops", "120"),
		"Summary": row("1", "Total", "120"),
	}, []string{"Summary", "Q3"})
	out := call(t, b, "read_document", map[string]any{"path": "finance/budget.xlsx", "sheet": "q3"})
	if !strings.Contains(out, "(Excel, 2 sheets; sheets shown: 2)") || !strings.Contains(out, "## Q3\n\nTeam\t1\nOps\t120") || strings.Contains(out, "Total") {
		t.Fatalf("sheet:\n%s", out)
	}
	if out := call(t, b, "read_document", map[string]any{"path": "finance/budget.xlsx", "sheet": "Q4"}); !strings.Contains(out, `No sheet named "Q4". Its sheets: Summary, Q3`) {
		t.Fatalf("missing sheet:\n%s", out)
	}
	if out := call(t, b, "read_document", map[string]any{"path": "finance/budget.xlsx", "outline": true}); !strings.Contains(out, `Summary: 9 characters — "Total 120"`) {
		t.Fatalf("outline:\n%s", out)
	}

	// a long PDF: pages picks, max_chars stops and says what is left
	md := ""
	for i := range 3 {
		md += "# Part " + string(rune('A'+i)) + "\n\n" + strings.Repeat("Words on this page. ", 200) + "\n\n---\n\n"
	}
	call(t, b, "export_doc", map[string]any{"markdown": md, "to": "pdf", "out": "long.pdf"})
	all := call(t, b, "read_document", map[string]any{"path": "long.pdf", "outline": true})
	if !strings.Contains(all, "(PDF, ") || !strings.Contains(all, "Page 1: ") {
		t.Fatalf("outline:\n%s", all)
	}
	cut := call(t, b, "read_document", map[string]any{"path": "long.pdf", "max_chars": 1000})
	if !strings.Contains(cut, "cut at max_chars (1000 of") || !strings.Contains(cut, "Not shown: ") || !strings.Contains(cut, "read them with pages=2") {
		t.Fatalf("cut:\n%s", cut)
	}
	two := call(t, b, "read_document", map[string]any{"path": "long.pdf", "pages": "2"})
	if !strings.Contains(two, "pages shown: 2)") || !strings.Contains(two, "## Page 2") || strings.Contains(two, "## Page 1") {
		t.Fatalf("pages=2:\n%s", two)
	}
}

func TestReadDocumentRefusals(t *testing.T) {
	b, root := box(t)
	_ = os.WriteFile(filepath.Join(root, "old.doc"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "fake.pdf"), []byte("not a pdf"), 0o644)
	for args, want := range map[string]string{
		"old.doc":     "old binary Office format: save it as .docx",
		"fake.pdf":    "not a PDF file",
		"README.md":   "read text files with read_file",
		"missing.pdf": "no such file",
		"../x.pdf":    "outside the workspace",
	} {
		if err := callErr(t, b, "read_document", map[string]any{"path": args}); !strings.Contains(err.Error(), want) {
			t.Errorf("%s: %v, want %q", args, err, want)
		}
	}
	if err := callErr(t, b, "read_document", map[string]any{"path": "x.pdf", "pages": "3-1"}); !strings.Contains(err.Error(), `"1-3,7"`) {
		t.Error(err)
	}
}

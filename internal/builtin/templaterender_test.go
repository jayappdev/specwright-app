package builtin

import (
	"archive/zip"
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTemplateRenderText(t *testing.T) {
	b, root := box(t)
	tpl := "# Invoice {{number}}\n\n{{#each rows}}\n- {{item}}: {{price}}\n{{/each}}\n{{#if paid}}\nPaid.\n{{else}}\nDue in {{days}} days.\n{{/if}}\n"
	out := call(t, b, "template_render", map[string]any{"template": tpl, "data": map[string]any{"number": 7, "days": 30, "rows": []any{map[string]any{"item": "Tea", "price": 4}}}})
	if out != "# Invoice 7\n\n- Tea: 4\nDue in 30 days.\n" {
		t.Fatalf("got %q", out)
	}

	// data from a CSV file, with inline data over it, written to a file
	os.WriteFile(filepath.Join(root, "orders.csv"), []byte("\xef\xbb\xbfitem,price\nTea,4\nCake,6\n"), 0o644)
	os.WriteFile(filepath.Join(root, "report.md"), []byte("# {{title}}\n\n{{#each rows}}\n| {{item}} | {{price}} |\n{{/each}}\n{{nmae}}"), 0o644)
	msg := call(t, b, "template_render", map[string]any{"template_path": "report.md", "data_path": "orders.csv", "data": `{"title":"Orders"}`, "out": "out/report"})
	if !strings.Contains(msg, "Wrote out/report.md") || !strings.Contains(msg, "left empty: nmae") {
		t.Fatalf("got %q", msg)
	}
	got, _ := os.ReadFile(filepath.Join(root, "out/report.md"))
	if string(got) != "# Orders\n\n| Tea | 4 |\n| Cake | 6 |\n" {
		t.Fatalf("file %q", got)
	}
	if err := callErr(t, b, "template_render", map[string]any{"template_path": "report.md", "data_path": "orders.csv", "strict": true}); err == nil || !strings.Contains(err.Error(), "not in the data: nmae, title") {
		t.Fatalf("strict: %v", err)
	}

	// HTML escapes values; Markdown can become a Word file
	h := call(t, b, "template_render", map[string]any{"template": "<p>{{x}}</p>", "format": "html", "data": map[string]any{"x": "<script>"}})
	if h != "<p>&lt;script&gt;</p>" {
		t.Fatalf("html %q", h)
	}
	call(t, b, "template_render", map[string]any{"template": tpl, "data": map[string]any{"number": 8, "paid": true}, "to": "docx", "out": "inv.docx"})
	doc := call(t, b, "read_document", map[string]any{"path": "inv.docx"})
	if !strings.Contains(doc, "Invoice 8") || !strings.Contains(doc, "Paid.") {
		t.Fatalf("docx:\n%s", doc)
	}

	for _, c := range []struct {
		a    map[string]any
		want string
	}{
		{map[string]any{}, "give template"},
		{map[string]any{"template": "{{#each x}}"}, "is not closed"},
		{map[string]any{"template": "x", "data": "{"}, "data is not JSON"},
		{map[string]any{"template": "x", "format": "html", "to": "pdf"}, "only a Markdown template"},
		{map[string]any{"template_path": "../x.md"}, ""},
		{map[string]any{"template_path": "report.md", "out": "report.md", "overwrite": true}, "the template itself"},
		{map[string]any{"template": "x", "to": "docx", "out": "inv.docx"}, "exists"},
	} {
		err := callErr(t, b, "template_render", c.a)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%v: %v, want %q", c.a, err, c.want)
		}
	}
}

// wordDoc makes a .docx whose body is the given XML.
func wordDoc(t *testing.T, body string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, data := range map[string]string{
		"[Content_Types].xml": `<?xml version="1.0"?><Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Default Extension="xml" ContentType="application/xml"/><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>`,
		"word/document.xml":   `<?xml version="1.0"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>` + body + `</w:body></w:document>`,
	} {
		w, _ := zw.Create(name)
		w.Write([]byte(data))
	}
	zw.Close()
	return buf.Bytes()
}

func para(runs ...string) string {
	var b strings.Builder
	b.WriteString("<w:p>")
	for _, r := range runs {
		b.WriteString(`<w:r><w:rPr><w:b/></w:rPr><w:t>` + r + `</w:t></w:r>`)
	}
	b.WriteString("</w:p>")
	return b.String()
}

func row(cells ...string) string {
	var b strings.Builder
	b.WriteString("<w:tr>")
	for _, c := range cells {
		b.WriteString("<w:tc>" + para(c) + "</w:tc>")
	}
	b.WriteString("</w:tr>")
	return b.String()
}

func TestTemplateRenderWord(t *testing.T) {
	b, root := box(t)
	body := para("Dear {{na", "me}},") + // Word split the tag over two runs
		para("{{#if vip}}") + para("Thank you &amp; welcome back.") + para("{{/if}}") +
		"<w:tbl>" + row("Item", "Price") + row("{{#each rows}}") + row("{{item}}", "{{price}}") + row("{{/each}}") + "</w:tbl>" +
		para("Notes: {{notes}}")
	os.WriteFile(filepath.Join(root, "letter.docx"), wordDoc(t, body), 0o644)
	msg := call(t, b, "template_render", map[string]any{"template_path": "letter.docx", "data": map[string]any{
		"name": "Ada <Lovelace>", "vip": true, "notes": "line one\nline two",
		"rows": []any{map[string]any{"item": "Tea", "price": 4}, map[string]any{"item": "Cake", "price": 6}},
	}})
	if !strings.HasPrefix(msg, "Wrote exports/letter.docx") {
		t.Fatalf("got %q", msg)
	}
	doc := call(t, b, "read_document", map[string]any{"path": "exports/letter.docx"})
	for _, want := range []string{"Dear Ada <Lovelace>,", "Thank you & welcome back.", "| Item | Price |", "| Tea | 4 |", "| Cake | 6 |", "line one"} {
		if !strings.Contains(doc, want) {
			t.Errorf("missing %q in\n%s", want, doc)
		}
	}
	if strings.Contains(doc, "{{") || strings.Contains(doc, "each") {
		t.Errorf("tags left in\n%s", doc)
	}
	raw, _ := os.ReadFile(filepath.Join(root, "exports/letter.docx"))
	zr, _ := zip.NewReader(bytes.NewReader(raw), int64(len(raw)))
	for _, f := range zr.File {
		if f.Name != "word/document.xml" {
			continue
		}
		rc, _ := f.Open()
		var x bytes.Buffer
		x.ReadFrom(rc)
		s := x.String()
		if strings.Count(s, "<w:tr>") != 3 || !strings.Contains(s, "<w:br/>") || !wellFormed(s) {
			t.Errorf("document.xml: %s", s)
		}
	}

	// tags at different levels would break the document: refused
	os.WriteFile(filepath.Join(root, "bad.docx"), wordDoc(t, para("{{#each rows}} x")+"<w:tbl>"+row("{{/each}} y")+"</w:tbl>"), 0o644)
	if err := callErr(t, b, "template_render", map[string]any{"template_path": "bad.docx", "data": map[string]any{"rows": []any{1, 2}}}); err == nil || !strings.Contains(err.Error(), "broke the Word layout") {
		t.Fatalf("bad: %v", err)
	}
	if err := callErr(t, b, "template_render", map[string]any{"template_path": "letter.docx", "to": "pdf"}); err == nil || !strings.Contains(err.Error(), "makes a Word file") {
		t.Fatalf("to pdf: %v", err)
	}
}

func TestJoinSplitTags(t *testing.T) {
	p := `<w:p><w:r><w:t>a {{</w:t></w:r><w:r><w:t xml:space="preserve">x}} b {{{</w:t></w:r><w:r><w:t>y}}}</w:t></w:r></w:p>`
	got := joinSplitTags(p)
	want := `<w:p><w:r><w:t xml:space="preserve">a {{x}}</w:t></w:r><w:r><w:t xml:space="preserve"> b {{{y}}}</w:t></w:r><w:r><w:t xml:space="preserve"></w:t></w:r></w:p>`
	if got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}

package core

import (
	"archive/zip"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf16"
)

// office writes a minimal Office Open XML document (a zip of XML parts).
func office(t *testing.T, p string, parts map[string]string) {
	t.Helper()
	f, err := os.Create(p)
	if err != nil {
		t.Fatal(err)
	}
	z := zip.NewWriter(f)
	for name, body := range parts {
		w, _ := z.Create(name)
		_, _ = w.Write([]byte(body))
	}
	_ = z.Close()
	_ = f.Close()
}

func TestKnowledgeReadsMoreThanText(t *testing.T) {
	h, ws := newHub(t)
	root := h.Root()
	write := func(p string, b []byte) {
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, b, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	docs := filepath.Join(root, "docs")
	// UTF-16 (as Windows tools save it), with its byte-order mark
	u := utf16.Encode([]rune("Refunds are paid within 14 days of the return."))
	b := []byte{0xFF, 0xFE}
	for _, c := range u {
		b = append(b, byte(c), byte(c>>8))
	}
	write(filepath.Join(docs, "refunds.txt"), b)
	write(filepath.Join(docs, "settings.conf"), []byte("warehouse = Rotterdam\n")) // not a known extension: read by its content
	write(filepath.Join(docs, "logo.png"), []byte{0x89, 'P', 'N', 'G', 0, 0, 0})
	write(filepath.Join(docs, "manual.pdf"), []byte("%PDF-1.7"))
	office(t, filepath.Join(docs, "policy.docx"), map[string]string{"word/document.xml": `<w:document xmlns:w="w"><w:body><w:p><w:r><w:t>Shipping</w:t></w:r><w:r><w:t xml:space="preserve"> is free over 50 EUR.</w:t></w:r></w:p><w:p><w:r><w:t>Returns take 30 days.</w:t></w:r></w:p></w:body></w:document>`})
	office(t, filepath.Join(docs, "prices.xlsx"), map[string]string{
		"xl/sharedStrings.xml":     `<sst><si><t>sku</t></si><si><t>price</t></si><si><t>KB-01</t></si></sst>`,
		"xl/worksheets/sheet1.xml": `<worksheet><sheetData><row><c r="A1" t="s"><v>0</v></c><c r="B1" t="s"><v>1</v></c></row><row><c r="A2" t="s"><v>2</v></c><c r="B2"><v>49</v></c></row></sheetData></worksheet>`,
	})
	office(t, filepath.Join(docs, "deck.pptx"), map[string]string{
		"ppt/slides/slide2.xml": `<p:sld xmlns:a="a" xmlns:p="p"><a:p><a:r><a:t>Second slide</a:t></a:r></a:p></p:sld>`,
		"ppt/slides/slide1.xml": `<p:sld xmlns:a="a" xmlns:p="p"><a:p><a:r><a:t>Roadmap 2027</a:t></a:r></a:p></p:sld>`,
	})
	_ = os.MkdirAll(filepath.Join(docs, "node_modules", "x"), 0o755)
	write(filepath.Join(docs, "node_modules", "x", "a.md"), []byte("noise"))

	// a folder outside the project, picked on this computer
	outside := filepath.Join(t.TempDir(), "Team Handbook")
	write(filepath.Join(outside, "leave.md"), []byte("# Leave\n\nTwenty-five days a year.\n"))

	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Nowhere", Sources: []KBSource{{Kind: "folder", Value: filepath.Join(t.TempDir(), "missing")}}}); err == nil {
		t.Fatal("a path that is not there")
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Office", Sources: []KBSource{{Kind: "folder", Value: "docs"}, {Kind: "folder", Value: outside}}})
	if err != nil {
		t.Fatal(err)
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	if err != nil {
		t.Fatal(err)
	}
	// refunds (UTF-16), settings.conf, policy.docx, prices.xlsx (a table), deck.pptx, and leave.md from outside
	if kb.Stats.Documents != 6 || kb.Stats.Tables != 1 {
		t.Fatalf("%+v", kb.Stats)
	}
	skipped := strings.Join(kb.Stats.Skipped, "\n")
	for _, want := range []string{"docs/logo.png: not text", "docs/manual.pdf: PDF, not read yet", "docs/node_modules/: in a folder that is left out"} {
		if !strings.Contains(skipped, want) {
			t.Errorf("missing %q in\n%s", want, skipped)
		}
	}
	ask := func(q string) string {
		out, err := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"query": q})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for q, want := range map[string]string{
		"refunds paid within days": "14 days",
		"shipping free":            "free over 50 EUR",
		"roadmap":                  "Roadmap 2027",
		"warehouse":                "Rotterdam",
		"leave days a year":        "Twenty-five days",
	} {
		if out := ask(q); !strings.Contains(out, want) {
			t.Errorf("%q: missing %q in %s", q, want, out)
		}
	}
	out, err := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"kb": kb.ID, "sql": "SELECT price FROM docs_prices WHERE sku = 'KB-01'"})
	if err != nil || !strings.Contains(out, "49") {
		t.Fatal(out, err)
	}
	if !strings.Contains(ask("leave"), filepath.Join(outside, "leave.md")) {
		t.Error("a document from outside shows where it is on this computer")
	}
	_ = ws
}

func TestDecodeTextAndColumns(t *testing.T) {
	if s, ok := decodeText([]byte{0xEF, 0xBB, 0xBF, 'h', 'i'}); !ok || s != "hi" {
		t.Fatal(s, ok)
	}
	if _, ok := decodeText([]byte{'a', 0, 'b'}); ok {
		t.Fatal("zero bytes without a byte-order mark: binary")
	}
	if s, ok := decodeText([]byte{0xFE, 0xFF, 0, 'O', 0, 'K'}); !ok || s != "OK" {
		t.Fatal("UTF-16 big-endian", s, ok)
	}
	if colIndex("A1") != 0 || colIndex("C7") != 2 || colIndex("AA3") != 26 || colIndex("") != -1 {
		t.Fatal("columns")
	}
}

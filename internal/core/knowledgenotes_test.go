package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveKnowledgeNotes(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	md := "# Late orders\n\nOrders ship late when the warehouse is closed.\n\n```sql\nSELECT id FROM orders WHERE shipped > promised;\n```\n"
	if _, _, err := h.SaveKnowledgeNotes(KnowledgeNotes{Name: "Orders", Markdown: "  "}); err == nil {
		t.Fatal("empty notes")
	}
	kb, file, err := h.SaveKnowledgeNotes(KnowledgeNotes{Name: "Orders", Desc: "Why orders are late", Title: "Late orders", Markdown: md})
	if err != nil {
		t.Fatal(err)
	}
	if file != ".codegen/knowledge/notes/late-orders.md" || kb.ID != "orders" || len(kb.Sources) != 1 || kb.Stats.Documents != 1 {
		t.Fatal(file, kb)
	}
	if b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(file))); !strings.Contains(string(b), "SELECT id") {
		t.Fatal(string(b))
	}
	if out, _ := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"query": "warehouse closed"}); !strings.Contains(out, "warehouse") {
		t.Fatal(out)
	}
	// saving again replaces the same file; a second conversation adds a file
	kb, again, err := h.SaveKnowledgeNotes(KnowledgeNotes{KB: kb.ID, File: file, Title: "Late orders", Markdown: md + "\nMore.\n"})
	if err != nil || again != file || len(kb.Sources) != 1 {
		t.Fatal(err, again, kb)
	}
	kb, other, err := h.SaveKnowledgeNotes(KnowledgeNotes{KB: kb.ID, Title: "Late orders", Markdown: "# Other\n"})
	if err != nil || other != ".codegen/knowledge/notes/late-orders-2.md" || len(kb.Sources) != 2 || kb.Stats.Documents != 2 {
		t.Fatal(err, other, kb)
	}
	if _, _, err := h.SaveKnowledgeNotes(KnowledgeNotes{KB: kb.ID, File: "src/main.go", Markdown: "x"}); err == nil {
		t.Fatal("only notes files are replaced")
	}
	if _, _, err := h.SaveKnowledgeNotes(KnowledgeNotes{KB: "nope", Markdown: "x"}); err == nil {
		t.Fatal("unknown knowledge base")
	}
}

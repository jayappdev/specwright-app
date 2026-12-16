package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestViewKnowledgeBase(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	write := func(p, c string) {
		abs := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/refunds.md", "# Refunds\n\n## Policy\n\nCustomers can get a refund within 30 days.\n\n## Exceptions\n\nGift cards are never refunded.\n")
	write("docs/prices.csv", "sku,price\nKB-01,49\nMS-07,19\n")
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Docs", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.KnowledgeDocuments(kb.ID); err == nil || !strings.Contains(err.Error(), "not indexed") {
		t.Fatal("not indexed yet", err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	// the index is in the knowledge base's own folder, though the project's
	// path has a "#" in it
	if _, err := os.Stat(filepath.Join(h.kbIndexDir(root, kb.ID), "index.db")); err != nil {
		t.Fatal(err)
	}
	docs, err := h.KnowledgeDocuments(kb.ID)
	if err != nil || len(docs) != 2 {
		t.Fatal(err, docs)
	}
	d, err := h.KnowledgeDocument(kb.ID, "docs/refunds.md")
	if err != nil || d.Kind != "text" || d.File != "docs/refunds.md" || len(d.Passages) < 2 {
		t.Fatal(err, d)
	}
	var all strings.Builder
	for _, p := range d.Passages {
		all.WriteString(p.Text)
	}
	if !strings.Contains(all.String(), "30 days") || !strings.Contains(all.String(), "Gift cards") {
		t.Fatal(all.String())
	}
	tb, err := h.KnowledgeDocument(kb.ID, "docs/prices.csv")
	if err != nil || tb.Kind != "table" || len(tb.Head) != 2 || len(tb.Rows) != 2 || tb.Rows[0][0] != "KB-01" {
		t.Fatal(err, tb)
	}
	if _, err := h.KnowledgeDocument(kb.ID, "nope.md"); err == nil {
		t.Fatal("unknown document")
	}
	hits, err := h.SearchKnowledgeBase(kb.ID, "gift card refund", "")
	if err != nil || len(hits) == 0 || !strings.Contains(hits[0].Text, "Gift cards") {
		t.Fatal(err, hits)
	}
	if _, err := h.KnowledgeDocuments("nope"); err == nil {
		t.Fatal("unknown knowledge base")
	}
}

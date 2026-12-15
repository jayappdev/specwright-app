package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
)

func TestKnowledgeBases(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	write := func(p, c string) {
		abs := filepath.Join(root, filepath.FromSlash(p))
		_ = os.MkdirAll(filepath.Dir(abs), 0o755)
		if err := os.WriteFile(abs, []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/refunds.md", "# Refunds\n\n## Policy\n\nCustomers can get a refund within 30 days of delivery when the item is unused.\n")
	write("docs/shipping.md", "# Shipping\n\nOrders ship within two working days.\n")
	write("docs/node_modules/x.md", "refund noise")
	write("docs/prices.csv", "sku,price\nKB-01,49\nMS-07,19\n")

	if _, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Support docs", Sources: []KBSource{{Kind: "folder", Value: "../outside"}}}); err == nil {
		t.Fatal("sources stay inside the project")
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Support docs", Desc: "Refund and shipping policy, prices", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil || kb.ID != "support-docs" {
		t.Fatal(err, kb)
	}
	// not searchable before it is indexed
	if out, _ := h.tools.Call(context.Background(), "search_knowledge", map[string]any{}); !strings.Contains(out, "no knowledge bases") {
		t.Fatal(out)
	}
	kb, err = h.IndexKnowledgeBase(kb.ID)
	if err != nil {
		t.Fatal(err)
	}
	if kb.Stats.Documents != 3 || kb.Stats.Tables != 1 || kb.Indexed.IsZero() {
		t.Fatalf("two documents and a table, not node_modules: %+v", kb.Stats)
	}
	out, err := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"query": "how long do customers have for a refund?"})
	if err != nil || !strings.Contains(out, "30 days") || !strings.Contains(out, "Support docs — docs/refunds.md") {
		t.Fatal(err, out)
	}
	if out, _ = h.tools.Call(context.Background(), "search_knowledge", map[string]any{}); !strings.Contains(out, `Support docs (kb "support-docs")`) || !strings.Contains(out, "docs_prices(sku, price)") {
		t.Fatal(out)
	}
	out, err = h.tools.Call(context.Background(), "search_knowledge", map[string]any{"kb": "support-docs", "sql": "SELECT sum(price) AS total FROM docs_prices"})
	if err != nil || !strings.Contains(out, `"total": 68`) {
		t.Fatal(err, out)
	}
	// a Context step's knowledge base source: the passages for its words
	label, parts, note := h.ctxKnowledge(root, flow.CtxSource{Kind: "kb", KB: kb.ID}, "refund within days")
	if label != "Knowledge base Support docs" || len(parts) == 0 || !strings.Contains(parts[0], "30 days") || !strings.HasPrefix(parts[0], "### ") || !strings.Contains(note, "passages for") {
		t.Fatal(label, parts, note)
	}
	if _, parts, note = h.ctxKnowledge(root, flow.CtxSource{Kind: "kb", KB: kb.ID}, ""); parts != nil || !strings.Contains(note, "nothing to look for") {
		t.Fatal(parts, note)
	}
	if _, _, note = h.ctxKnowledge(root, flow.CtxSource{Kind: "kb", KB: "gone"}, "x"); !strings.Contains(note, "no knowledge base gone") {
		t.Fatal(note)
	}
	if list, _ := h.KnowledgeBases(); len(list) != 1 || list[0].Stats.Documents != 3 {
		t.Fatal(list)
	}
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if list, _ := h.KnowledgeBases(); len(list) != 0 {
		t.Fatal(list)
	}
}

package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Condensing follows the knowledge skill: each section marked business or
// technical, the document's own index at its top; a knowledge base
// condensed in the old format ("What to do" and "How to do") is condensed
// again.
func TestCondenseInTheKnowledgeSkillFormat(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	os.WriteFile(filepath.Join(root, "policy", "refunds.md"), []byte("# Refunds\n\nCustomers must ask within 30 days. The refund service takes POST /v1/refunds.\n"), 0o644)
	kb, _ := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	var prompts []string
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		prompts = append(prompts, prompt)
		c.Started("run")
		if strings.HasPrefix(prompt, "Below are the condensed documents") {
			return "## Topics\n- Refunds\n\n## Key terms\nrefund (money back)", "run", store.Usage{}, nil
		}
		return "## Refund within 30 days\n<!-- kb: business rule | summary: The 30-day limit. | keywords: refund, money back -->\n**Rule:** Customers must ask within 30 days.\n\n" +
			"## Refund API\n<!-- kb: technical api | summary: Creating a refund. | keywords: refund service -->\nThe refund service takes `POST /v1/refunds`.", "run", store.Usage{}, nil
	}
	wait := func() CondenseState {
		t.Helper()
		for i := 0; i < 200; i++ {
			if st, _ := h.CondenseStatus(kb.ID); !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still condensing")
		return CondenseState{}
	}
	if _, err := h.CondenseKnowledgeBase(kb.ID, false); err != nil {
		t.Fatal(err)
	}
	st := wait()
	if len(prompts) == 0 || !strings.Contains(prompts[0], "Knowledge skill: business knowledge") || !strings.Contains(prompts[0], "Knowledge skill: technical knowledge") {
		t.Fatalf("the skill goes with the request: %.300s", prompts)
	}
	if len(st.Docs) != 1 || st.Docs[0].Format != condenseFormat {
		t.Fatalf("%+v", st.Docs)
	}
	doc, err := h.CondensedDocument(kb.ID, "policy/refunds.md")
	if err != nil || !strings.HasPrefix(doc.Markdown, "# ") {
		t.Fatalf("%v: a title first:\n%s", err, doc.Markdown)
	}
	for _, want := range []string{
		"| Holds | Business and technical |",
		"| [Refund within 30 days](#refund-within-30-days) | Business | rule | The 30-day limit. | refund, money back |",
		"| [Refund API](#refund-api) | Technical | api |",
	} {
		if !strings.Contains(doc.Markdown, want) {
			t.Fatalf("missing %q in\n%s", want, doc.Markdown)
		}
	}
	h.SetKnowledgeUse(kb.ID, "condensed")
	ctx := context.Background()
	out, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": "refund", "kb": kb.ID, "kind": "technical"})
	if !strings.Contains(out, "(technical api)") || strings.Contains(out, "30 days") || strings.Contains(out, "On this page") || strings.Contains(out, "<!--") {
		t.Fatalf("technical only, without the page's index or markers:\n%s", out)
	}
	contents, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"kb": kb.ID, "contents": true})
	if !strings.Contains(contents, "Refund within 30 days [business rule]") {
		t.Fatalf("contents with labels:\n%s", contents)
	}
	// condensed in the old format: condensed again
	cs := loadCondensed(root, kb.ID)
	cs.Docs[0].Format = 0
	saveCondensed(root, cs)
	if st, _ := h.CondenseStatus(kb.ID); st.OldFormat != 1 {
		t.Fatalf("counted as in the old format: %+v", st)
	}
	if p, _ := h.PlanCondense(kb.ID); p.ToDo != 1 {
		t.Fatalf("an old-format document is to do: %+v", p)
	}
}

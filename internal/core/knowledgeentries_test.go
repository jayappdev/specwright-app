package core

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/kbskill"
)

// testEntry: a term entry in the templates
func testEntry(title, summary string) string {
	return "---\nid: new-1\ntitle: " + title + "\ntype: term\nstatus: draft\nowner: Support\ntags: [support]\nupdated: 2026-12-18\nsource: Test\n---\n\n## Summary\n" + summary + "\n\n## Sources\nTest\n"
}

const twoEntries = `---
id: new-1
title: Refund window
type: policy
owner: Finance
tags: [refund]
source: Refund notes
effective: 2026-03-01
authority: Finance
related: [new-2]
---

## Summary
Customers can ask for a refund within 30 days of purchase.

## Rule
- R1: A refund request must be made within 30 days of purchase.

## Applies to
All customers.

## Effective date
2026-03-01

## Sources
Refund notes

---
id: new-2
title: How to process a refund
type: how-to
owner: Support
tags: [refund]
source: Refund notes
actor: Support agent
depends_on: [new-1]
---

## Summary
A support agent refunds an order in the billing system.

## When to use
A customer asks for a refund within 30 days.

## Prerequisites
Not stated in source.

## Steps
1. Open the order in the billing system.
2. Click Refund.

## Expected result
The money is back in 5 to 7 business days.

## Sources
Refund notes
`

func TestSaveKnowledgeEntries(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()

	// a save that does not follow the templates: nothing is written
	_, err := h.SaveKnowledgeEntries(KnowledgeEntries{Name: "Refunds", Markdown: "# Refunds\n\nWithin 30 days."}, false)
	var ee *ErrEntries
	if !errors.As(err, &ee) || !strings.Contains(err.Error(), "metadata block") || len(h.loadKBs(root)) != 0 {
		t.Fatal(err, h.loadKBs(root))
	}
	// a wrong heading: told what to fix, with that type's template only
	bad := strings.Replace(twoEntries, "## Expected result", "## Outcome", 1)
	if _, err = h.SaveKnowledgeEntries(KnowledgeEntries{Name: "Refunds", Markdown: bad}, false); err == nil ||
		!strings.Contains(err.Error(), "It lacks ## Expected result") || !strings.Contains(err.Error(), "### how-to") || strings.Contains(err.Error(), "### policy") {
		t.Fatal(err)
	}

	r, err := h.SaveKnowledgeEntries(KnowledgeEntries{Name: "Refunds", Markdown: twoEntries}, false)
	if errors.As(err, &ee) {
		t.Fatalf("%+v", ee.Problems)
	}
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Files) != 2 || r.IDs[0] != "kb-0001" || r.IDs[1] != "kb-0002" || r.KB.Stats.Documents != 2 || r.KB.Desc == "" {
		t.Fatalf("%+v", r)
	}
	b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(r.Files[1])))
	page := string(b)
	for _, want := range []string{"id: kb-0002\n", "depends_on: [kb-0001]", "status: draft", "updated: 20", "\n# How to process a refund\n", "<!-- kb: business how-to"} {
		if !strings.Contains(page, want) {
			t.Errorf("the page lacks %q:\n%s", want, page)
		}
	}
	if !strings.HasSuffix(r.Files[1], "/kb-0002-how-to-process-a-refund.md") {
		t.Error(r.Files[1])
	}
	// "Not stated in source." is left for a person to check
	if len(r.Problems) == 0 {
		t.Error("no warnings")
	}
	// searchable by kind and type at once
	out, _ := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"query": "refund billing", "kind": "business how-to"})
	if !strings.Contains(out, "How to process a refund") {
		t.Fatal(out)
	}

	// saved again from the same conversation: the same ids, a dropped
	// entry removed, a new one numbered on
	again := strings.Replace(twoEntries[:strings.Index(twoEntries, "---\nid: new-2")], "related: [new-2]\n", "", 1) +
		strings.NewReplacer("[support]", "[refund]", "new-1", "new-2").Replace(testEntry("Refund", "A refund is money paid back to a customer."))
	r2, err := h.SaveKnowledgeEntries(KnowledgeEntries{KB: r.KB.ID, Files: r.Files, Markdown: again}, true)
	if errors.As(err, &ee) {
		t.Fatalf("%+v", ee.Problems)
	}
	if err != nil {
		t.Fatal(err)
	}
	if r2.IDs[0] != "kb-0001" || r2.IDs[1] != "kb-0003" {
		t.Fatalf("ids %v", r2.IDs)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(r.Files[1]))); !os.IsNotExist(err) {
		t.Error("the dropped entry is still there")
	}
	if kb := h.loadKBs(root)[0]; len(kb.Sources) != 2 {
		t.Fatalf("%+v", kb.Sources)
	}
	// a link to a saved entry by its id is fine; to one that is not, not
	link := strings.Replace(testEntry("Chargeback", "A chargeback is a refund forced by the card issuer."), "source: Test\n", "source: Test\nrelated: [kb-0001]\n", 1)
	if ps, _ := h.CheckKnowledgeEntries(KnowledgeEntries{KB: r.KB.ID, Markdown: link}); hasBlock(ps) {
		t.Fatalf("%+v", ps)
	}
	if ps, _ := h.CheckKnowledgeEntries(KnowledgeEntries{Markdown: strings.Replace(link, "kb-0001", "kb-0099", 1)}); !hasBlock(ps) {
		t.Fatal("a link to no entry")
	}
	// new tags are pointed out against the knowledge base's own
	ps, _ := h.CheckKnowledgeEntries(KnowledgeEntries{KB: r.KB.ID, Markdown: testEntry("Chargeback", "A chargeback is a refund forced by the card issuer.")})
	if !strings.Contains(problemText(ps), "New tags for this knowledge base: support") {
		t.Fatal(problemText(ps))
	}
}

func hasBlock(ps []kbskill.Problem) bool { return kbskill.Blocking(ps) }

func problemText(ps []kbskill.Problem) string {
	var b strings.Builder
	for _, p := range ps {
		b.WriteString(p.Text + "\n")
	}
	return b.String()
}

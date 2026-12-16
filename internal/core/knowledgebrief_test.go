package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A question in Ask AI carries what the connected knowledge bases say about
// it, found by the app before the AI chooses a route.
func TestKnowledgeBriefSentWithAQuestion(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	abs := filepath.Join(root, "docs", "refunds.md")
	_ = os.MkdirAll(filepath.Dir(abs), 0o755)
	if err := os.WriteFile(abs, []byte("# Refunds\n\n## Policy\n\nCustomers can get a refund within 30 days.\n\n## Exceptions\n\nGift cards are never refunded.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Support docs", Desc: "Refund and returns policies", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	// not indexed yet: nothing to send
	if b, err := h.KnowledgeBrief([]string{kb.ID}, "Can gift cards be refunded?"); err != nil || b != "" {
		t.Fatal(err, b)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	b, err := h.KnowledgeBrief([]string{kb.ID, "no-such-kb"}, "Can gift cards be refunded?")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`- Support docs (kb "` + kb.ID + `"): Refund and returns policies`, // what it holds
		"before you use links, web pages or other sources",
		"[K1] Support docs · ", // a passage, with where it is from
		"Gift cards are never refunded.",
		"docs/refunds.md, original, business rule)", // with its kind and type
	} {
		if !strings.Contains(b, want) {
			t.Fatalf("missing %q in:\n%s", want, b)
		}
	}
	// nothing found: the AI is told to search in other words first
	b, _ = h.KnowledgeBrief([]string{kb.ID}, "zebra xylophone")
	if !strings.Contains(b, "found nothing") || strings.Contains(b, "[K1]") {
		t.Fatal(b)
	}
}

package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

func TestIndexKnowledgeIncremental(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	docs := filepath.Join(root, "kbdocs")
	os.MkdirAll(docs, 0o755)
	write := func(name, text string, at time.Time) {
		p := filepath.Join(docs, name)
		os.WriteFile(p, []byte(text), 0o644)
		os.Chtimes(p, at, at)
	}
	before := time.Now().Add(-time.Hour)
	write("refunds.md", "# Refunds\n\nOpened items come back within 30 days.\n", before)
	write("shipping.md", "# Shipping\n\nIslands take five days.\n", before)
	write("warranty.md", "# Warranty\n\nTwo years on electronics.\n", before)
	os.Chtimes(docs, before, before)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Support", Sources: []KBSource{{Kind: "folder", Value: "kbdocs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || kb.Stats.Documents != 3 || kb.Stats.Kept != 0 || kb.IndexVersion != kbIndexVersion {
		t.Fatalf("%v %+v", err, kb)
	}
	if ch, _ := h.KnowledgeChanged(); len(ch) != 0 {
		t.Fatal("nothing changed yet:", ch)
	}
	// again, nothing changed: every file is kept, none read
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || kb.Stats.Documents != 3 || kb.Stats.Kept != 3 || kb.Stats.Passages == 0 {
		t.Fatalf("%v %+v", err, kb.Stats)
	}
	// one edited, one new, one removed
	write("shipping.md", "# Shipping\n\nIslands now take two days by air.\n", time.Now())
	write("returns-form.md", "# Returns form\n\nPrint the label from the portal.\n", time.Now())
	os.Remove(filepath.Join(docs, "warranty.md"))
	if ch, _ := h.KnowledgeChanged(); !slices.Equal(ch, []string{kb.ID}) {
		t.Fatal("changed:", ch)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || kb.Stats.Documents != 3 || kb.Stats.Kept != 1 {
		t.Fatalf("%v %+v", err, kb.Stats)
	}
	search := func(q string) string {
		out, _ := h.tools.Call(context.Background(), "search_knowledge", map[string]any{"query": q, "kb": kb.ID})
		return out
	}
	if s := search("islands air"); !strings.Contains(s, "two days by air") || strings.Contains(s, "five days") {
		t.Fatal("the edit:", s)
	}
	if s := search("print label portal"); !strings.Contains(s, "Returns form") {
		t.Fatal("the new file:", s)
	}
	if s := search("electronics warranty"); strings.Contains(s, "Two years") {
		t.Fatal("the removed file is still there:", s)
	}
	if s := search("opened items 30 days"); !strings.Contains(s, "Refunds") {
		t.Fatal("the kept file:", s)
	}
	// an index of another version is rebuilt in full
	list := h.loadKBs(root)
	list[0].IndexVersion = 1
	h.saveKBs(root, list)
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil || kb.Stats.Kept != 0 || kb.Stats.Documents != 3 {
		t.Fatalf("%v %+v", err, kb.Stats)
	}
}

func TestSearchKnowledgeTogether(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	ctx := context.Background()
	for dir, files := range map[string]map[string]string{
		"kb-a": {"a1.md": "# Pallets\n\nPallets ship by freight on Mondays.\n", "a2.md": "# Holidays\n\nThe office closes in August.\n"},
		"kb-b": {"b1.md": "# Freight\n\nFreight pallets freight pallets: the freight carrier collects pallets daily.\n"},
		"kb-c": {"c1.md": "# Pallets elsewhere\n\nPallets in the other warehouse.\n"},
	} {
		os.MkdirAll(filepath.Join(root, dir), 0o755)
		for n, text := range files {
			os.WriteFile(filepath.Join(root, dir, n), []byte(text), 0o644)
		}
		kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: strings.ToUpper(dir), Sources: []KBSource{{Kind: "folder", Value: dir}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
			t.Fatal(err)
		}
	}
	call := func(a map[string]any) (string, error) { return h.tools.Call(ctx, "search_knowledge", a) }
	out, err := call(map[string]any{"query": "freight pallets", "kbs": []any{"kb-a", "KB-B"}})
	if err != nil || !strings.Contains(out, "KB-A") || !strings.Contains(out, "KB-B") || strings.Contains(out, "KB-C") {
		t.Fatal(err, out)
	}
	// best first: the passage that is all about freight pallets
	if strings.Index(out, "the freight carrier") > strings.Index(out, "on Mondays") {
		t.Fatal("not best first:", out)
	}
	if out2, err := call(map[string]any{"query": "freight pallets", "kb": "kb-a, kb-b"}); err != nil || out2 != out {
		t.Fatal("kb with commas:", err, out2)
	}
	if _, err := call(map[string]any{"query": "x", "kbs": []any{"kb-a", "nope"}}); err == nil || !strings.Contains(err.Error(), "nope") {
		t.Fatal("an unknown knowledge base:", err)
	}
	if _, err := call(map[string]any{"sql": "SELECT 1", "kbs": []any{"kb-a", "kb-b"}}); err == nil {
		t.Fatal("sql needs one knowledge base")
	}
}

func TestSearchKnowledgeAround(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	ctx := context.Background()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	var doc strings.Builder
	doc.WriteString("# Returns policy\n\n")
	for i, sec := range []string{"Eligibility", "Timeframe", "Refund method", "Exceptions"} {
		fmt.Fprintf(&doc, "## %s\n\n", sec)
		for j := 0; j < 12; j++ {
			fmt.Fprintf(&doc, "Section %d sentence %d keeps going with ordinary words about the policy. ", i, j)
		}
		if sec == "Refund method" {
			doc.WriteString("Money goes back to the original card within 5 days.")
		}
		doc.WriteString("\n\n")
	}
	os.WriteFile(filepath.Join(root, "policy", "returns.md"), []byte(doc.String()), 0o644)
	os.WriteFile(filepath.Join(root, "policy", "other.md"), []byte("# Other\n\nUnrelated words here.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if err != nil {
		t.Fatal(err)
	}
	call := func(around int) string {
		out, err := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": "original card", "kb": "policy", "max_results": 1, "around": around})
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	for round := 0; round < 2; round++ { // built, then incrementally (from a copy of the index)
		if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
			t.Fatal(err)
		}
		alone, with := call(0), call(1)
		if !strings.Contains(alone, "original card") || strings.Contains(alone, "Section 1 sentence") {
			t.Fatal(round, "alone:", alone)
		}
		// the passage before (Timeframe) and after (Exceptions), in order
		i1, i2, i3 := strings.Index(with, "Section 1 sentence"), strings.Index(with, "original card"), strings.Index(with, "Section 3 sentence")
		if i1 < 0 || i3 < 0 || !(i1 < i2 && i2 < i3) {
			t.Fatal(round, "around:", with)
		}
		if strings.Contains(with, "Unrelated words") {
			t.Fatal(round, "another document:", with)
		}
	}
	if kb.Stats.Kept != 2 {
		t.Fatalf("the second indexing kept both files: %+v", kb.Stats)
	}
}

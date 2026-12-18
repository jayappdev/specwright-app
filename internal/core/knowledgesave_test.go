package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveKnowledgeTool(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	ctx := context.Background()
	call := func(a map[string]any) (string, error) { return h.tools.Call(ctx, "save_knowledge", a) }
	os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	os.WriteFile(filepath.Join(root, "docs", "refunds.md"), []byte("# Refunds\n\nOpened items can be returned within 30 days.\n"), 0o644)

	// a new knowledge base from project files and notes, indexed at once
	out, err := call(map[string]any{"kb": "Support docs", "description": "Support policies", "paths": []any{"docs"},
		"title": "Shipping", "content": testEntry("Shipping to islands", "Parcels to islands take 5 days.")})
	if err != nil || !strings.Contains(out, `Made the knowledge base "Support docs" (kb "support-docs")`) || !strings.Contains(out, "added docs") {
		t.Fatal(err, out)
	}
	kbs := h.loadKBs(root)
	if len(kbs) != 1 || kbs[0].Desc != "Support policies" || len(kbs[0].Sources) != 2 || kbs[0].Stats.Documents != 2 {
		t.Fatalf("%+v", kbs)
	}
	for q, want := range map[string]string{"returned within 30 days": "Refunds", "islands": "Shipping"} {
		if s, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": q}); !strings.Contains(s, want) {
			t.Fatal(q, s)
		}
	}
	// by name, case aside: more notes go into the same knowledge base
	if out, err = call(map[string]any{"kb": "support DOCS", "title": "Warranty", "content": testEntry("Warranty period", "The warranty lasts two years.")}); err != nil || !strings.HasPrefix(out, "Saved to") {
		t.Fatal(err, out)
	}
	if kbs = h.loadKBs(root); len(kbs) != 1 || len(kbs[0].Sources) != 3 {
		t.Fatalf("%+v", kbs)
	}
	// a path it already has changes nothing
	if out, err = call(map[string]any{"kb": "support-docs", "paths": []any{"docs/"}}); err != nil || !strings.Contains(out, "nothing changed") {
		t.Fatal(err, out)
	}
	for name, a := range map[string]map[string]any{
		"no kb":          {"content": "x"},
		"not an entry":   {"kb": "x", "content": "# Notes\n\nfree text"},
		"nothing":        {"kb": "x"},
		"outside":        {"kb": "x", "paths": []any{"../secret.txt"}},
		"absolute":       {"kb": "x", "paths": []any{filepath.Join(filepath.Dir(root), "elsewhere")}},
		"the app's own":  {"kb": "x", "paths": []any{".codegen/knowledge"}},
		"no such folder": {"kb": "x", "paths": []any{"nope"}},
	} {
		if _, err := call(a); err == nil {
			t.Fatal(name)
		}
	}
	if kbs = h.loadKBs(root); len(kbs) != 1 {
		t.Fatalf("a failed call made a knowledge base: %+v", kbs)
	}
}

// check only checks: what the templates refuse fails with what to fix, what
// passes is said to pass, and neither saves a thing.
func TestSaveKnowledgeToolCheckSavesNothing(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	call := func(a map[string]any) (string, error) { return h.tools.Call(context.Background(), "save_knowledge", a) }
	broken := strings.Replace(twoEntries, "## Rule\n- R1: A refund request must be made within 30 days of purchase.\n\n", "", 1)
	if _, err := call(map[string]any{"kb": "Refunds", "content": broken, "check": true}); err == nil || !strings.Contains(err.Error(), "Rule") {
		t.Fatal("a refused entry must fail with what to fix:", err)
	}
	out, err := call(map[string]any{"kb": "Refunds", "content": twoEntries, "check": true})
	if err != nil || !strings.Contains(out, "All 2 entries pass") {
		t.Fatal(out, err)
	}
	if len(savedEntries(root)) != 0 || len(h.loadKBs(root)) != 0 {
		t.Fatal("check must save nothing")
	}
}

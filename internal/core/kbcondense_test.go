package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"codegen/internal/store"
)

func TestCondenseMissing(t *testing.T) {
	orig := "Refunds within 30 days, up to 1,000 EUR (15%). See FR-012 and `refund_window` in src/policy/Refund.java, " +
		"orderId and https://example.com/rma; mail returns@example.com. Step 3 is optional."
	if m := condenseMissing(orig, orig); len(m) != 0 {
		t.Fatal("all kept:", m)
	}
	cond := "Refunds: 30 days, max 1000 EUR (15%). FR-012; `refund_window` (src/policy/Refund.java); orderId; RETURNS@example.com."
	got := condenseMissing(orig, cond)
	if !slices.Equal(got, []string{"https://example.com/rma"}) || len(condenseMissing("Ship in 2 days, 3 kg max.", "Ship in 2 days, max 3kg.")) != 0 ||
		!slices.Equal(condenseMissing("Ship in 2 days.", "Ship in 5 days."), []string{"2 days"}) {
		t.Fatal(got) // 1,000 = 1000, emails ignore case, "3" is too common to check
	}
}

func TestCondenseKnowledgeBase(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	os.MkdirAll(filepath.Join(root, "policy"), 0o755)
	write := func(n, s string) { os.WriteFile(filepath.Join(root, "policy", n), []byte(s), 0o644) }
	write("refunds.md", "# Refunds\n\nThank you for reading. Customers may return opened items within 30 days. Refunds over 500 EUR need approval by finance (rule FIN-7).\n\nTo refund:\n\n1. Open the order.\n2. Run `refund --order <id>`.\n")
	write("shipping.md", "# Shipping\n\nIslands take 5 days. Parcels over 30 kg go by freight.\n")
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Policy", Sources: []KBSource{{Kind: "folder", Value: "policy"}}})
	if err != nil {
		t.Fatal(err)
	}
	if kb, err = h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	// the AI: drops "FIN-7" the first time, puts it back when asked
	var calls atomic.Int32
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	script := func(prompt string) (string, store.Usage, error) {
		u := store.Usage{InputTokens: 100, OutputTokens: 20}
		switch {
		case strings.HasPrefix(prompt, "Below are the condensed documents"):
			return "## Topics\n- Refunds and shipping\n\n## Key terms\nrefund (money back), freight (pallet)\n\n## Answers questions like\n- Can I return an opened item?", u, nil
		case strings.Contains(prompt, "dropped these items"):
			return "## What to do\n- Opened items: return within 30 days.\n- Refunds over 500 EUR: finance approves (FIN-7).\n\n## How to do\n1. Open the order.\n2. Run `refund --order <id>`.", u, nil
		case strings.Contains(prompt, "DOCUMENT: refunds.md") || strings.Contains(prompt, "Refunds over 500"):
			return "```markdown\n## What to do\n- Opened items: return within 30 days.\n- Refunds over 500 EUR: finance approves.\n\n## How to do\n1. Open the order.\n2. Run `refund --order <id>`.\n```", u, nil
		default:
			return "## What to do\n- Islands: 5 days.\n- Over 30 kg: freight.", u, nil
		}
	}
	var pmu sync.Mutex
	var parents []string // each call continues the one before: one Ask AI conversation
	condenseCall = func(_ *Hub, _ context.Context, prompt string, c sideCall) (string, string, store.Usage, error) {
		id := fmt.Sprintf("run-%d", calls.Add(1))
		pmu.Lock()
		parents = append(parents, c.Parent)
		pmu.Unlock()
		c.Started(id)
		out, u, err := script(prompt)
		return out, id, u, err
	}
	wait := func() CondenseState {
		t.Helper()
		for i := 0; i < 200; i++ {
			st, _ := h.CondenseStatus(kb.ID)
			if !st.Running {
				return st
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatal("still condensing")
		return CondenseState{}
	}
	plan, err := h.PlanCondense(kb.ID)
	if err != nil || plan.Documents != 2 || plan.ToDo != 2 || plan.Calls != 3 {
		t.Fatalf("%v %+v", err, plan)
	}
	if _, err := h.CondenseKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	st := wait()
	if st.Error != "" || len(st.Docs) != 2 || st.Done != 2 || !strings.Contains(st.Summary, "## Key terms") || st.Usage.InputTokens == 0 {
		t.Fatalf("%+v", st)
	}
	if n := calls.Load(); n != 4 { // two documents, one retry, the summary
		t.Fatal("AI calls:", n)
	}
	if st.Conversation != "run-1" || st.Run != "run-4" || !slices.Equal(parents, []string{"", "run-1", "run-2", "run-3"}) {
		t.Fatalf("one Ask AI conversation: %s %s %v", st.Conversation, st.Run, parents)
	}
	for _, d := range st.Docs {
		if len(d.Missing) != 0 || d.Error != "" || d.Size == 0 {
			t.Fatalf("%+v", d)
		}
	}
	doc, err := h.CondensedDocument(kb.ID, "policy/refunds.md")
	if err != nil || !strings.Contains(doc.Markdown, "FIN-7") || strings.Contains(doc.Markdown, "```markdown") {
		t.Fatal(err, doc.Markdown)
	}
	// search reads the condensed versions once asked to; the key terms
	// help the AI pick the knowledge base
	ctx := context.Background()
	search := func(q string) string {
		out, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{"query": q, "kb": kb.ID})
		return out
	}
	if s := search("thank you for reading"); !strings.Contains(s, "Thank you") {
		t.Fatal("the originals first:", s)
	}
	if _, err := h.SetKnowledgeUse(kb.ID, "condensed"); err != nil {
		t.Fatal(err)
	}
	if s := search("thank you for reading"); strings.Contains(s, "Thank you") {
		t.Fatal("the filler is gone in the condensed versions:", s)
	}
	if s := search("finance approves"); !strings.Contains(s, "(condensed)") {
		t.Fatal(s)
	}
	if list, _ := h.tools.Call(ctx, "search_knowledge", map[string]any{}); !strings.Contains(list, "Key terms: refund (money back)") {
		t.Fatal(list)
	}
	if _, err := h.SetKnowledgeUse(kb.ID, "everything"); err == nil {
		t.Fatal("an unknown use")
	}
	// again, nothing changed: no AI call at all
	calls.Store(0)
	if p, _ := h.PlanCondense(kb.ID); p.ToDo != 0 {
		t.Fatalf("%+v", p)
	}
	h.CondenseKnowledgeBase(kb.ID)
	if st = wait(); st.Total != 0 || len(st.Docs) != 2 || calls.Load() != 0 {
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// one document changed (and indexed): only it, and the summary again
	write("shipping.md", "# Shipping\n\nIslands take 2 days now. Parcels over 30 kg go by freight.\n")
	h.IndexKnowledgeBase(kb.ID)
	h.CondenseKnowledgeBase(kb.ID)
	st = wait()
	if st.Total != 1 || calls.Load() != 3 { // the document, a retry for what it dropped, the summary
		t.Fatalf("%d calls %+v", calls.Load(), st)
	}
	// the AI's version of shipping still lacks "2 days": flagged for review
	for _, d := range st.Docs {
		if d.Name == "policy/shipping.md" && !slices.Contains(d.Missing, "2 days") {
			t.Fatalf("not flagged: %+v", d)
		}
	}
	// deleting the knowledge base takes its condensed versions too
	if err := h.DeleteKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(condenseDir(root, kb.ID)); !os.IsNotExist(err) {
		t.Fatal("condensed versions left:", err)
	}
}

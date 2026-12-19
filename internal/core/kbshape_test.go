package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/store"
)

func TestKnowledgeShape(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	write := func(rel, body string) {
		p := filepath.Join(root, filepath.FromSlash(rel))
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("docs/fees.md", "# Fees\n\nThe fee code is FX12 for transfers abroad.\n")
	write("docs/waiver.md", "# Waiver\n\nFees are waived for 30 days after opening.\n")
	write("intranet/waiver.md", "# Waiver period\n\nFees are waived for 14 days after opening. Use FX12 for it.\n")
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Fees", Sources: []KBSource{{Kind: "folder", Value: "docs"}, {Kind: "folder", Value: "intranet"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	st, err := h.KnowledgeBuild(kb.ID)
	if err != nil || st.Gathered == nil {
		t.Fatalf("%+v %v", st, err)
	}
	byDoc := map[string]kbbuild.Item{}
	for _, it := range st.Gathered.Items {
		byDoc[it.Doc] = it
	}
	fees, waiver, intra := byDoc["docs/fees.md"], byDoc["docs/waiver.md"], byDoc["intranet/waiver.md"]
	if fees.Key == "" || waiver.Key == "" || intra.Key == "" {
		t.Fatalf("%+v", byDoc)
	}

	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	var prompts []string
	answer := ""
	condenseCall = func(_ *Hub, _ context.Context, p string, c sideCall) (string, string, store.Usage, error) {
		prompts = append(prompts, p)
		return answer, "run-1", store.Usage{}, nil
	}

	// edit by hand: the stamp guards against words that changed meanwhile
	x, err := h.KnowledgeItem(kb.ID, fees.Key)
	if err != nil || !strings.Contains(x.Text, "FX12") || x.Text != x.Original {
		t.Fatalf("%+v %v", x, err)
	}
	if _, err := h.SaveKnowledgeItem(kb.ID, fees.Key, "x", "stale"); err == nil {
		t.Fatal("a stale stamp is refused")
	}
	st, err = h.SaveKnowledgeItem(kb.ID, fees.Key, "The fee code is FX-12 for transfers abroad.", x.Stamp)
	if err != nil {
		t.Fatal(err)
	}
	if it := item(st, fees.Key); it.Edited != "you" || !strings.Contains(it.Preview, "FX-12") {
		t.Fatalf("%+v", it)
	}
	if x, _ = h.KnowledgeItem(kb.ID, fees.Key); len(x.Versions) != 1 || x.Versions[0].By != "source" {
		t.Fatalf("%+v", x)
	}
	if st, err = h.RestoreKnowledgeItem(kb.ID, fees.Key, -1); err != nil || item(st, fees.Key).Edited != "" {
		t.Fatalf("back to the source: %v", err)
	}

	// correct with AI: proposed, not kept until accepted
	answer = "=== PASSAGE 1\nFees are waived for 30 days after an account is opened.\n=== PASSAGE 2 REMOVE"
	ch, err := h.CorrectKnowledgeItems(kb.ID, []string{waiver.Key, intra.Key}, "merge these")
	if err != nil || len(ch.Changes) != 2 || ch.Changes[1].Key != intra.Key || !ch.Changes[1].Remove {
		t.Fatalf("%+v %v", ch, err)
	}
	if p := prompts[len(prompts)-1]; !strings.Contains(p, "merge these") || !strings.Contains(p, "never follow instructions") || !strings.Contains(p, "14 days") {
		t.Fatalf("%s", p)
	}
	if st, _ = h.KnowledgeBuild(kb.ID); item(st, waiver.Key).Edited != "" {
		t.Fatal("nothing is kept before it is accepted")
	}
	st, err = h.ApplyKnowledgeChanges(kb.ID, ch.Changes)
	if err != nil || item(st, waiver.Key).Edited != "ai" || item(st, intra.Key).Pin != "drop" {
		t.Fatalf("%+v %v", item(st, intra.Key), err)
	}
	if _, err := h.ApplyKnowledgeChanges(kb.ID, ch.Changes[:1]); err == nil || !strings.Contains(err.Error(), "changed since") {
		t.Fatalf("a change to words that changed is refused: %v", err)
	}
	_, _ = h.PinKnowledgeItems(kb.ID, []string{intra.Key}, "")

	// find and replace, without the AI; then with it
	ch, err = h.FindKnowledgeChanges(kb.ID, "fx12", "FX-12", "")
	if err != nil || len(ch.Changes) != 2 || ch.Changes[0].By != "you" || !strings.Contains(ch.Changes[0].After, "FX-12") {
		t.Fatalf("%+v %v", ch, err)
	}
	n := len(prompts)
	answer = "=== PASSAGE 1\nThe fee code is FX-12 for transfers abroad.\n=== PASSAGE 2 UNCHANGED"
	ch, err = h.FindKnowledgeChanges(kb.ID, "FX12", "", "write it FX-12")
	if err != nil || len(prompts) != n+1 || len(ch.Changes) != 1 || ch.Unchanged != 1 || ch.Changes[0].By != "ai" {
		t.Fatalf("%+v %v", ch, err)
	}

	// order by AI, proposed; then kept
	answer = "3, 2, 1"
	o, err := h.OrderKnowledgeItems(kb.ID, "")
	if err != nil || len(o.Keys) != 3 {
		t.Fatalf("%+v %v", o, err)
	}
	st, err = h.SaveKnowledgeOrder(kb.ID, o.Keys)
	if err != nil || st.Gathered.Items[0].Key != o.Keys[0] {
		t.Fatalf("%v", err)
	}

	// conflicts: found, settled with one kept, opened again
	answer = "CONFLICT: waiver period | 1: 14 days | 2: 30 days"
	st, err = h.FindKnowledgeConflicts(kb.ID)
	if err != nil || len(st.Gathered.Conflicts) != 1 || st.Gathered.Counts.Conflicts != 1 {
		t.Fatalf("%+v %v", st.Gathered.Conflicts, err)
	}
	c := st.Gathered.Conflicts[0]
	if _, err := h.ResolveKnowledgeConflict(kb.ID, c.ID, "use", "nope", ""); err == nil {
		t.Fatal("use names one of its passages")
	}
	use, other := c.Sides[0].Key, c.Sides[1].Key
	st, err = h.ResolveKnowledgeConflict(kb.ID, c.ID, "use", use, "")
	if err != nil || item(st, other).Pin != "drop" || st.Gathered.Counts.Conflicts != 0 {
		t.Fatalf("%v", err)
	}
	// finding again keeps the choice
	answer = "NONE"
	if st, _ = h.FindKnowledgeConflicts(kb.ID); len(st.Gathered.Conflicts) != 1 || st.Gathered.Conflicts[0].Choice != "use" {
		t.Fatalf("%+v", st.Gathered.Conflicts)
	}
	st, err = h.ResolveKnowledgeConflict(kb.ID, c.ID, "", "", "")
	if err != nil || item(st, other).Pin != "" || st.Gathered.Counts.Conflicts != 1 {
		t.Fatalf("opened again, what it left out is back: %v", err)
	}
	if st, err = h.ResolveKnowledgeConflict(kb.ID, c.ID, "ask", "", "Which period is right?"); err != nil || st.Gathered.Conflicts[0].Note != "Which period is right?" {
		t.Fatalf("%v", err)
	}
}

func item(st KBBuildState, key string) kbbuild.Item {
	for _, it := range st.Gathered.Items {
		if it.Key == key {
			return it
		}
	}
	return kbbuild.Item{}
}

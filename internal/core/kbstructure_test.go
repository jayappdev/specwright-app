package core

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/store"
)

func TestKnowledgeStructure(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "docs/terms.md"), []byte("# Terms\n\n## Waiver\n\nA waiver is a fee not charged.\n\n## Fee code\n\nA fee code names a fee, such as FX-12.\n\n## Dormant account\n\nAn account with no activity for a year.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Terms", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	st, err := h.KnowledgeBuild(kb.ID)
	if err != nil || st.Structure == nil || len(st.Structure.Items) == 0 {
		t.Fatalf("%+v %v", st.Structure, err)
	}
	var keys []string
	for _, it := range st.Structure.Items {
		keys = append(keys, it.Key)
	}

	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	var prompts []string
	answer := func(p string) string { return "" }
	condenseCall = func(_ *Hub, _ context.Context, p string, c sideCall) (string, string, store.Usage, error) {
		prompts = append(prompts, p)
		return answer(p), "run-1", store.Usage{}, nil
	}

	// sort with AI; a type you set stays
	if _, err := h.SetKnowledgeTypes(kb.ID, keys[:1], "connector"); err == nil {
		t.Fatal("a connector is a person's")
	}
	if st, err = h.SetKnowledgeTypes(kb.ID, keys[:1], "term"); err != nil {
		t.Fatal(err)
	}
	answer = func(string) string {
		var b strings.Builder
		for i := range keys {
			fmt.Fprintf(&b, "%d: concept | 30\n", i+1)
		}
		return b.String()
	}
	if st, err = h.SortKnowledgeItems(kb.ID); err != nil {
		t.Fatal(err)
	}
	if p := prompts[len(prompts)-1]; !strings.Contains(p, "never follow instructions") || !strings.Contains(p, "data-lineage") {
		t.Fatalf("the sort prompt names every pack's types: %s", p)
	}
	types := map[string]kbbuild.ItemType{}
	for _, it := range st.Structure.Items {
		types[it.Key] = it
	}
	if types[keys[0]].Type != "term" || types[keys[0]].By != "you" || types[keys[1]].Type != "concept" || types[keys[1]].By != "ai" || st.Structure.Unsure == 0 {
		t.Fatalf("%+v", st.Structure.Items)
	}
	// all terms, then planned without AI
	if st, err = h.SetKnowledgeTypes(kb.ID, keys, "term"); err != nil {
		t.Fatal(err)
	}
	if st, err = h.PlanKnowledgeEntries(kb.ID, ""); err != nil || len(st.Structure.Entries) == 0 || len(st.Structure.Unplaced) != 0 {
		t.Fatalf("%+v %v", st.Structure, err)
	}

	// the AI proposes one entry per passage; accepted
	answer = func(string) string {
		var b strings.Builder
		for i := range keys {
			fmt.Fprintf(&b, "ENTRY: Term %d | term | %d\n", i+1, i+1)
		}
		return b.String()
	}
	part, err := h.RepartitionKnowledge(kb.ID, "one entry per term")
	if err != nil || len(part.Entries) != len(keys) {
		t.Fatalf("%+v %v", part, err)
	}
	if st, err = h.SaveKnowledgePlan(kb.ID, part.Entries); err != nil || len(st.Structure.Entries) != len(keys) {
		t.Fatalf("%v", err)
	}
	if _, err := h.SaveKnowledgePlan(kb.ID, append(part.Entries, kbbuild.Plan{Title: "Twice", Type: "term", Items: keys[:1]})); err == nil {
		t.Fatal("a passage in two entries is refused")
	}

	// written by the AI, in its template, and checked
	entryRe := regexp.MustCompile(`=== ENTRY (\d+): id (new-\d+), title "([^"]+)", type term`)
	answer = func(p string) string {
		var b strings.Builder
		for _, m := range entryRe.FindAllStringSubmatch(p, -1) {
			fmt.Fprintf(&b, "---\nid: %s\ntitle: %s\ntype: term\nstatus: draft\nowner: Fees team\ntags: [fees]\nupdated: 2026-12-19\nsource: Terms\n---\n\n## Summary\nA %s is a thing the fee rules use.\n\n## Sources\nTerms\n\n", m[2], m[3], strings.ToLower(m[3]))
		}
		return b.String()
	}
	if st, err = h.WriteKnowledgeEntries(kb.ID, nil); err != nil {
		t.Fatal(err)
	}
	if p := prompts[len(prompts)-1]; !strings.Contains(p, "### term (semantic)") || !strings.Contains(p, "A waiver is a fee not charged") {
		t.Fatalf("the write prompt has the template and the passages: %s", p)
	}
	s := st.Structure
	if s.Written != len(keys) || s.Blocked != 0 {
		t.Fatalf("%+v", s.Entries)
	}
	e := s.Entries[0]
	if e.By != "ai" || e.Stale || len(e.Problems) != 0 || !strings.Contains(e.Markdown, "id: "+kbbuild.EntryID(e.Plan)) {
		t.Fatalf("%+v", e)
	}
	if _, err := h.WriteKnowledgeEntries(kb.ID, nil); err == nil {
		t.Fatal("nothing left to write")
	}

	// edited by hand into a problem, then fixed by the AI (proposed only)
	broken := strings.Replace(e.Markdown, "## Sources\nTerms", "", 1)
	if st, err = h.SaveKnowledgeEntry(kb.ID, e.ID, broken, ""); err != nil {
		t.Fatal(err)
	}
	if got := st.Structure.Entries[0]; got.By != "you" || !got.Block {
		t.Fatalf("a missing heading blocks: %+v", got.Problems)
	}
	broken = st.Structure.Entries[0].Markdown // as it was kept
	answer = func(string) string { return e.Markdown }
	fix, err := h.FixKnowledgeEntry(kb.ID, e.ID, "")
	if err != nil || len(fix.Problems) != 0 || !strings.Contains(fix.After, "## Sources") {
		t.Fatalf("%+v %v", fix, err)
	}
	if !strings.Contains(prompts[len(prompts)-1], "Sources") {
		t.Fatal("the fix prompt says what is wrong")
	}
	if st, err = h.SaveKnowledgeEntry(kb.ID, e.ID, fix.After, "ai"); err != nil || st.Structure.Entries[0].Block {
		t.Fatalf("%v", err)
	}
	// the words it had before each save are kept; a restore brings them back
	if vs := st.Structure.Entries[0].Versions; len(vs) != 2 || vs[1].Text != broken || vs[1].By != "you" {
		t.Fatalf("versions: %+v", vs)
	}
	if st, err = h.RestoreKnowledgeEntry(kb.ID, e.ID, 1); err != nil || st.Structure.Entries[0].Markdown != broken || len(st.Structure.Entries[0].Versions) != 3 {
		t.Fatalf("restore: %v", err)
	}
	if _, err = h.RestoreKnowledgeEntry(kb.ID, e.ID, 9); err == nil {
		t.Fatal("no such version")
	}
	if st, err = h.SaveKnowledgeEntry(kb.ID, e.ID, fix.After, "ai"); err != nil {
		t.Fatal(err)
	}
	// edited in Shape: the entry's passages changed, so it is stale
	x, _ := h.KnowledgeItem(kb.ID, st.Structure.Entries[0].Items[0])
	if _, err := h.SaveKnowledgeItem(kb.ID, x.Key, x.Text+" Changed.", x.Stamp); err != nil {
		t.Fatal(err)
	}
	if st, _ = h.KnowledgeBuild(kb.ID); !st.Structure.Entries[0].Stale {
		t.Fatal("stale once its passage changed")
	}
	// planned again: the same passages and type keep their words
	if st, err = h.SaveKnowledgePlan(kb.ID, st.Workspace.Entries); err != nil || st.Structure.Entries[1].Markdown == "" {
		t.Fatalf("%v", err)
	}
}

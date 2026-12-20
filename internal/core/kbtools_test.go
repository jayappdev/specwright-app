package core

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/kbbuild"
	"workflowstudio/internal/store"
)

// kbToolCall runs one knowledge tool and reads its JSON answer.
func kbToolCall[T any](t *testing.T, h *Hub, tool string, a map[string]any) (T, error) {
	t.Helper()
	var out T
	s, err := h.knowledgeBuildForTool(context.Background(), tool, a)
	if err != nil {
		return out, err
	}
	if err := json.Unmarshal([]byte(s), &out); err != nil {
		t.Fatalf("%s: not JSON: %v\n%s", tool, err, s)
	}
	return out, nil
}

func TestKnowledgeTools(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	_ = os.MkdirAll(filepath.Join(root, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "docs/terms.md"), []byte("# Terms\n\n## Waiver\n\nA waiver is a fee not charged.\n\n## Fee code\n\nA fee code names a fee, such as FX-12.\n\n## Dormant account\n\nAn account with no activity for a year.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Terms", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.knowledgeBuildForTool(context.Background(), "knowledge_gather", map[string]any{"kb": "Nope"}); err == nil {
		t.Fatal("an unknown knowledge base")
	}

	// Gather: index by name, then settings, then pins
	g, err := kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": "terms", "action": "index", "items": true})
	if err != nil {
		t.Fatal(err)
	}
	if g.KB != kb.ID || !g.Indexed || len(g.Items) == 0 || len(g.Sources) != 1 || g.Used == 0 || g.Changed == "" {
		t.Fatalf("%+v", g)
	}
	g, err = kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "action": "settings", "goal": "fee words", "budget": float64(4000),
		"priority": map[string]any{g.Sources[0].Label: "high"}})
	if err != nil || g.Settings.Goal != "fee words" || g.Settings.Budget != 4000 || g.Sources[0].Priority != "high" {
		t.Fatalf("%+v %v", g, err)
	}
	if _, err := kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "action": "settings", "priority": map[string]any{"nowhere": "high"}}); err == nil {
		t.Fatal("an unknown source")
	}
	g, _ = kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "items": true})
	first := g.Items[0].Key
	g, err = kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "action": "pin", "keys": first, "pin": "drop", "items": true})
	if err != nil || g.Items[0].Kept || g.Items[0].Pin != "drop" || g.Counts.LeftByYou != 1 {
		t.Fatalf("%+v %v", g.Items, err)
	}
	if g, err = kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "action": "pin", "keys": []any{first}, "pin": "", "items": true}); err != nil || !g.Items[0].Kept {
		t.Fatalf("%+v %v", g.Items, err)
	}
	if _, err := kbToolCall[KBToolGathered](t, h, "knowledge_gather", map[string]any{"kb": kb.ID, "action": "nope"}); err == nil {
		t.Fatal("an unknown action")
	}

	// Structure: sort and write with AI, plan without
	old := condenseCall
	t.Cleanup(func() { condenseCall = old })
	calls := 0
	condenseCall = func(_ *Hub, _ context.Context, p string, c sideCall) (string, string, store.Usage, error) {
		calls++
		switch {
		case strings.Contains(p, "sort"), strings.Contains(p, "Sort"):
			var b strings.Builder
			for i := range g.Items {
				fmt.Fprintf(&b, "%d: term | 90\n", i+1)
			}
			return b.String(), "run-1", store.Usage{}, nil
		}
		return "", "run-1", store.Usage{}, nil
	}
	s, err := kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "action": "sort"})
	if err != nil || calls == 0 || s.Changed == "" {
		t.Fatalf("%+v %v", s, err)
	}
	s, err = kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "action": "plan", "group": "type"})
	if err != nil || s.Group != "type" || s.Planned == 0 || s.Written != 0 {
		t.Fatalf("%+v %v", s, err)
	}
	if _, err := kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "action": "plan", "group": "pages"}); err == nil {
		t.Fatal("a bad group")
	}
	// not said: planned as last time
	if s, _ = kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "action": "plan"}); s.Group != "type" {
		t.Fatalf("group %q", s.Group)
	}
	if _, err := kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "action": "fix"}); err == nil {
		t.Fatal("fix needs an entry")
	}

	// a person writes the entries; the tool publishes to the builder's targets
	st, _ := h.KnowledgeBuild(kb.ID)
	for _, e := range st.Structure.Entries {
		md := fmt.Sprintf("---\nid: %s\ntitle: %s\ntype: term\nstatus: draft\nowner: Fees team\ntags: [fees]\nupdated: 2026-12-19\nsource: Terms\n---\n\n## Summary\n%s is a word the fee rules use.\n\n## Sources\nTerms\n", kbbuild.EntryID(e.Plan), e.Title, e.Title)
		if _, err := h.SaveKnowledgeEntry(kb.ID, e.ID, md, "you"); err != nil {
			t.Fatal(err)
		}
	}
	if s, _ = kbToolCall[KBToolStructured](t, h, "knowledge_structure", map[string]any{"kb": kb.ID, "markdown": true}); s.Written != s.Planned || s.Entries[0].By != "you" || s.Entries[0].Markdown == "" {
		t.Fatalf("%+v", s)
	}
	if _, err := kbToolCall[kbbuild.Report](t, h, "knowledge_publish", map[string]any{"kb": kb.ID}); err == nil || !strings.Contains(err.Error(), "no target") {
		t.Fatalf("no target chosen yet: %v", err)
	}
	dir := t.TempDir()
	if _, err := h.PublishKnowledge(kb.ID, kbbuild.PublishSettings{Drafts: true, Path: filepath.Join(dir, "out")}, true, nil); err != nil {
		t.Fatal(err)
	}
	rep, err := kbToolCall[kbbuild.Report](t, h, "knowledge_publish", map[string]any{"kb": kb.ID, "preview": true, "only": "files"})
	if err != nil || !rep.Dry || rep.Counts["write"] != s.Planned || rep.Counts["save"] != 0 {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); err == nil {
		t.Fatal("a preview wrote")
	}
	// "only" is for this run: the saved targets stay
	if st, _ = h.KnowledgeBuild(kb.ID); !st.Workspace.Publish.Drafts {
		t.Fatal("only changed the saved targets")
	}
	if _, err := kbToolCall[kbbuild.Report](t, h, "knowledge_publish", map[string]any{"kb": kb.ID, "only": "ftp"}); err == nil {
		t.Fatal("an unknown target")
	}
	if rep, err = kbToolCall[kbbuild.Report](t, h, "knowledge_publish", map[string]any{"kb": kb.ID, "only": []any{"files"}, "all_ready": true}); err != nil || rep.Dry || rep.Counts["write"] != s.Planned {
		t.Fatalf("%+v %v", rep, err)
	}
	if _, err := os.Stat(filepath.Join(dir, "out")); err != nil {
		t.Fatal(err)
	}
}

func TestKnowledgeTrigger(t *testing.T) {
	h, ws := flowHub(t)
	_ = os.MkdirAll(filepath.Join(ws, "docs"), 0o755)
	_ = os.WriteFile(filepath.Join(ws, "docs/terms.md"), []byte("# Terms\n\n## Waiver\n\nA waiver is a fee not charged.\n"), 0o644)
	kb, err := h.SaveKnowledgeBase(KnowledgeBase{Name: "Terms", Sources: []KBSource{{Kind: "folder", Value: "docs"}}})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := flow.Load(ws, "notes")
	f.Triggers = []flow.Trigger{{ID: "kb", Kind: "knowledge", Name: "Terms changed", Enabled: true,
		Knowledge: &flow.OnKnowledge{KB: kb.ID, On: []string{"indexed"}},
		Inputs:    map[string]string{"version": "{{trigger.kbname}} {{trigger.event}}", "tickets": "{{trigger.entries}}"}}}
	f.Rev = ""
	if st, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	} else {
		for _, is := range st.Issues {
			if is.Level == "error" {
				t.Fatal(is.Message)
			}
		}
	}
	v, _ := h.FlowTriggers("notes")
	if len(v) != 1 || !strings.Contains(v[0].Describe, "when Terms is indexed") {
		t.Fatalf("%+v", v)
	}

	// published is not watched: nothing starts
	h.onKnowledgeEvent(ws, kb.ID, "published", nil)
	if v, _ = h.FlowTriggers("notes"); v[0].State.Runs != 0 {
		t.Fatalf("%+v", v[0].State)
	}
	if _, err := h.IndexKnowledgeBase(kb.ID); err != nil {
		t.Fatal(err)
	}
	v, _ = h.FlowTriggers("notes")
	if v[0].State.Runs != 1 || v[0].State.LastRunID == "" {
		t.Fatalf("%+v", v[0].State)
	}
	run := v[0].State.LastRunID
	// while that run goes, indexing again would loop: skipped and said
	h.onKnowledgeEvent(ws, kb.ID, "indexed", nil)
	v, _ = h.FlowTriggers("notes")
	if st, _ := h.FlowRun(run); slicesContains(flowLive, st.Status) {
		if v[0].State.Runs != 1 || !strings.Contains(v[0].State.LastError, "loop") {
			t.Fatalf("%+v", v[0].State)
		}
	}
	st := waitFlow(t, h, run, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Options.Inputs["version"] != "Terms indexed" || st.Options.Inputs["tickets"] != "1" || st.Options.Trigger == nil || st.Options.Trigger.Kind != "knowledge" {
		t.Fatalf("%+v %+v", st.Options.Inputs, st.Options.Trigger)
	}
	// another knowledge base does not start it
	h.onKnowledgeEvent(ws, "other", "indexed", nil)
	if v2, _ := h.FlowTriggers("notes"); v2[0].State.Runs != v[0].State.Runs {
		t.Fatalf("%+v", v2[0].State)
	}
}

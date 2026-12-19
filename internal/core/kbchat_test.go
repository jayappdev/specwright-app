package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/kbbuild"
)

func TestKnowledgeFromChat(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	if err := os.MkdirAll(filepath.Join(root, "docs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "docs", "fees.md"), []byte("# Fees\n\nThe transfer fee is 2 euros.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// the screen may hold only the start of an answer: the recorded one wins
	run := "20261219-100000-chat"
	for i, e := range []bus.Event{
		{Type: "model.text", Data: map[string]any{"text": "Fees are waived for 30 days after opening."}},
		{Type: "model.text", Data: map[string]any{"text": "# Details\n\nAsk the fees team for exceptions.\n\n```\n# not a heading\n```"}},
	} {
		e.RunID, e.Seq = run, i+1
		if err := h.Store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	turns := []KBChatTurn{
		{Run: run, Q: "When are fees waived?", Answer: "Fees are waived…"},
		{Q: "Still thinking"}, // no answer yet: left out
		{Q: "What is the transfer fee for payments sent abroad from a business account in the euro area, in euros, today?", Answer: "2 euros, see docs/fees.md."},
	}
	if _, err := h.KnowledgeFromChat(KBFromChat{Name: "Fees", Turns: []KBChatTurn{{Q: "Hi"}}}); err == nil {
		t.Fatal("a conversation without answers")
	}
	if _, err := h.KnowledgeFromChat(KBFromChat{Turns: turns}); err == nil {
		t.Fatal("a new knowledge base needs a name")
	}
	res, err := h.KnowledgeFromChat(KBFromChat{
		Name: "Fees", Turns: turns,
		Sources: []KBSource{{Kind: "folder", Value: "docs"}, {Kind: "kb", Value: "other"}},
	})
	if err != nil || res.Err != "" {
		t.Fatal(err, res.Err)
	}
	if res.File != ".codegen/knowledge/chats/when-are-fees-waived.md" || len(res.KB.Sources) != 2 || res.KB.Stats.Documents != 2 {
		t.Fatalf("%+v", res)
	}
	b, _ := os.ReadFile(filepath.Join(root, filepath.FromSlash(res.File)))
	md := string(b)
	for _, want := range []string{"# When are fees waived?\n", "Ask the fees team", "## Details", "\n# not a heading", "# What is the transfer fee", "> What is the transfer fee"} {
		if !strings.Contains(md, want) {
			t.Fatalf("no %q in\n%s", want, md)
		}
	}
	if strings.Contains(md, "Still thinking") || strings.Contains(md, "waived…") {
		t.Fatal(md)
	}

	// the builder opens at Shape, the conversation first and named
	st, err := h.KnowledgeBuild(res.KB.ID)
	if err != nil {
		t.Fatal(err)
	}
	ws := st.Workspace
	key := kbbuild.SourceKey("file", res.File)
	if ws.Step != "shape" || ws.From == nil || ws.From.Turns != 2 || ws.From.Source != key || ws.Settings.Priority[key] != "high" || ws.Settings.Goal != "When are fees waived?" {
		t.Fatalf("%+v", ws)
	}
	if st.Sources[0].Label != "Conversation: When are fees waived?" {
		t.Fatalf("%+v", st.Sources)
	}
	for _, it := range st.Gathered.Items {
		if it.Source == key && it.Title != "Conversation: When are fees waived?" {
			t.Fatalf("%+v", it)
		}
	}

	// again into the same knowledge base: its file is replaced, the goal
	// set meanwhile stays
	if _, err := h.SaveKnowledgeBuild(res.KB.ID, "gather", kbbuild.Settings{Goal: "Fees for customers"}); err != nil {
		t.Fatal(err)
	}
	again, err := h.KnowledgeFromChat(KBFromChat{KB: res.KB.ID, File: res.File, Title: "Fees", Turns: turns})
	if err != nil || again.File != res.File || len(again.KB.Sources) != 2 {
		t.Fatal(err, again)
	}
	if st, _ := h.KnowledgeBuild(res.KB.ID); st.Workspace.Step != "shape" || st.Workspace.Settings.Goal != "Fees for customers" {
		t.Fatalf("%+v", st.Workspace)
	}
	if _, err := h.KnowledgeFromChat(KBFromChat{KB: res.KB.ID, File: "docs/fees.md", Turns: turns}); err == nil {
		t.Fatal("only a saved conversation is replaced")
	}
}

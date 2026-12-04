package core

import (
	"strings"
	"testing"

	"codegen/internal/extension"
	"codegen/internal/flow"
	"codegen/internal/memory"
)

// a draft that uses an ai step: wrong when it must run without AI
const wizDraftWithAI = `{"options": [{"title": "Blockers, explained", "summary": "AI explains the blockers", "why": "ai", "flow": {"name": "Blockers",
  "nodes": [{"id": "start", "type": "start"}, {"id": "scan", "type": "tool", "tool": "gate-scan"},
    {"id": "explain", "type": "ai", "prompt": "Explain {{scan.buffer_output}}"},
    {"id": "out", "type": "output", "format": "md", "actions": [{"type": "show"}]}],
  "edges": [{"from": "start", "to": "scan"}, {"from": "scan", "to": "explain"}, {"from": "explain", "to": "out"}]},
  "test": {"mocks": {"scan": {"issues": []}, "explain": "No blockers"}, "expect": [{"step": "out", "notEmpty": true}]}}]}`

func TestWizardIntent(t *testing.T) {
	h, s := designHub(t)
	s.replies = []string{wizUnderstand1}
	ws, err := h.WizardStartWith("Tell me the blocking issues of the quality gate", "", WizIntent{Often: "many", NoAI: true, Chat: true})
	if err != nil {
		t.Fatal(err)
	}
	if ws.Intent == nil || !ws.Intent.NoAI || !strings.Contains(s.prompts[0], "HOW THE USER WANTS IT TO RUN") || !strings.Contains(s.prompts[0], "no AI steps at all") {
		t.Fatalf("the AI is told how it must run: %+v\n%s", ws.Intent, s.prompts[0])
	}
	// a draft with an AI step is an error, so the repair round replaces it
	s.replies = []string{wizDraftWithAI, wizDraftReply}
	ws, err = h.WizardDraft(ws.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.prompts[1], "NONE with an ai") || !strings.Contains(s.prompts[2], "must run without AI") {
		t.Fatal("the draft prompt and the repair round say: no AI")
	}
	d := ws.Drafts[0]
	if d.Errors != 0 || d.AISteps != 0 || len(aiSteps(&d.Flow)) != 0 {
		t.Fatalf("%+v", d)
	}
	// apply: the flow, and a Chatflow to chat about its results
	if _, err := h.WizardApply(ws.ID, d.ID, "Gate blockers"); err != nil {
		t.Fatal(err)
	}
	ws, _ = h.WizardLoad(ws.ID)
	c := ws.Applied[0].Chat
	if c == "" {
		t.Fatalf("no Chatflow: %+v %v", ws.Applied, ws.Notes)
	}
	cf, err := flow.Load(h.Root(), c)
	if err != nil || !cf.IsChatflow() || cf.Name != "Chat about Gate blockers" {
		t.Fatalf("%v %+v", err, cf)
	}
	for _, is := range h.ValidateFlow(*cf) {
		if is.Level == "error" {
			t.Fatalf("the Chatflow checks out: %+v", is)
		}
	}
	// without an intent, nothing changes
	if (*WizIntent)(nil).brief() != "" || (*WizIntent)(nil).noAI() {
		t.Fatal("no intent")
	}
}

func TestChatflowFrom(t *testing.T) {
	f := flow.Flow{ID: "f", Name: "Sales", Nodes: []flow.Node{{ID: "start", Type: "start"}, {ID: "q", Type: "tool", Tool: "x"},
		{ID: "out", Type: "output"}, {ID: "after", Type: "tool", Tool: "y"}, {ID: "chat", Type: "transform"}},
		Edges: []flow.Edge{{From: "start", To: "q"}, {From: "q", To: "out"}, {From: "out", To: "after"}, {From: "q", To: "chat"}}}
	c := flow.ChatflowFrom(f, "Chat about Sales")
	if c.Node("out") != nil || c.Node("after") != nil || c.Node("chat2") == nil || c.Node("chat2").Type != "chat" || c.ID != "" {
		t.Fatalf("%+v", c.Nodes)
	}
	fed := false
	for _, e := range c.Edges {
		fed = fed || (e.From == "q" && e.To == "chat2")
		if e.To == "out" || e.From == "out" {
			t.Fatal("no edge to a removed step")
		}
	}
	if !fed || len(f.Nodes) != 5 {
		t.Fatal("the steps that fed the output feed the chat; f is unchanged")
	}
}

func TestEverywhereMemory(t *testing.T) {
	h, _ := flowHub(t)
	root := h.Root()
	if h.everywhereMemory(root) != "" {
		t.Fatal("none yet")
	}
	db := h.memoryDB(root)
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: memory.Everywhere, Kind: memory.Preference, Text: "Amounts in €", Status: memory.Kept})
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Preference, Text: "Only EU rows", Status: memory.Kept})
	got := h.everywhereMemory(root)
	if !strings.Contains(got, "Amounts in €") || strings.Contains(got, "Only EU rows") {
		t.Fatal(got)
	}
}

func TestToolGuidePages(t *testing.T) {
	h, _ := designHub(t) // gate-scan, approved
	exts, _ := h.Extensions()
	for _, e := range exts {
		if e.Name == "gate-scan" {
			e.Guide = &extension.ToolGuide{Summary: "Lists the quality gate's issues.", When: []string{"Before a release"},
				Examples: []extension.ToolExample{{Title: "Blockers only", Args: map[string]string{"severity": "BLOCKER"}, Result: "[]"}}}
			if _, err := h.SaveExtension(e); err != nil {
				t.Fatal(err)
			}
			if _, err := h.ApproveExtension("gate-scan"); err != nil {
				t.Fatal(err)
			}
		}
	}
	p := h.toolGuidePages()
	if len(p) != 1 || !strings.Contains(p[0].Text, "## Tool gate-scan") || !strings.Contains(p[0].Text, "Before a release") || !strings.Contains(p[0].Text, "Example: Blockers only") {
		t.Fatalf("%+v", p)
	}
}

func TestAnswerStyle(t *testing.T) {
	// conversations: the key terms in bold, a few per paragraph, never whole sentences
	for _, w := range []string{"**bold**", "key terms", "numbers", "never whole sentences", "full path and extension"} {
		if !strings.Contains(answerStyle, w) {
			t.Fatalf("answerStyle says %q", w)
		}
	}
}

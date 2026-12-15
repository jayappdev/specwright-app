package core

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
)

// The person's preferences: stored with the app, given to flows' AI steps,
// chats and Ask AI (each switch apart), with the project's after them; a
// flow can turn them off; the timezone is {{date}} and {{now}}'s.
func TestUserPreferences(t *testing.T) {
	h, ws := flowHub(t)
	t.Cleanup(func() { flow.SetLocation(nil) })
	if p := h.UserPreferences(); p.Text != "" || !p.Chats || !p.Flows {
		t.Fatalf("defaults %+v", p)
	}
	if _, err := h.SaveUserPreferences(UserPreferences{Text: strings.Repeat("x", 2001), Chats: true, Flows: true}); err == nil || !strings.Contains(err.Error(), "under 2000") {
		t.Fatal(err)
	}
	if _, err := h.SaveUserPreferences(UserPreferences{Timezone: "Mars/Olympus"}); err == nil || !strings.Contains(err.Error(), "unknown timezone") {
		t.Fatal(err)
	}
	p, err := h.SaveUserPreferences(UserPreferences{Text: "  Currency: €\r\nTone: light, a bit funny  ", Timezone: "Asia/Kolkata", Chats: true, Flows: true})
	if err != nil || p.Text != "Currency: €\nTone: light, a bit funny" || p.Timezone != "Asia/Kolkata" {
		t.Fatalf("%+v %v", p, err)
	}
	if got := h.UserPreferences(); got != p {
		t.Fatalf("not stored: %+v", got)
	}
	// the timezone is {{now}}'s
	if now := flow.Render("{{now}}", flow.Data{}); !strings.HasSuffix(now, "+05:30") {
		t.Fatalf("now %q", now)
	}

	// a flow's AI step: the block, before the step's own instructions and the safety rule
	f, _ := h.LoadFlow("notes")
	n := f.Node("write")
	n.Instructions = "Keep it formal."
	suffix := h.aiSuffix(f, n, flow.Data{})
	i, j, k := strings.Index(suffix, "## The person's preferences"), strings.Index(suffix, "## Instructions for this step"), strings.Index(suffix, "## Safety")
	if i < 0 || !(i < j && j < k) || !strings.Contains(suffix, "Currency: €\nTone: light, a bit funny\nTimezone: Asia/Kolkata") {
		t.Fatalf("%s", suffix)
	}
	// the project's own, after the person's
	if err := os.WriteFile(filepath.Join(ws, ".codegen", "preferences.md"), []byte("Amounts are in USD here.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	suffix = h.aiSuffix(f, n, flow.Data{})
	if a, b := strings.Index(suffix, "## The person's preferences"), strings.Index(suffix, "## This project's preferences\nThey win over the person's where they differ.\nAmounts are in USD here."); a < 0 || b < a {
		t.Fatalf("%s", suffix)
	}
	if pp, _ := h.ProjectPreferences(); !pp.Exists || pp.Text != "Amounts are in USD here." {
		t.Fatalf("%+v", pp)
	}
	// a flow that turned them off, and the flows switch
	f.NoPreferences = true
	if s := h.aiSuffix(f, n, flow.Data{}); strings.Contains(s, "preferences") {
		t.Fatalf("%s", s)
	}
	f.NoPreferences = false
	p.Flows = false
	if _, err := h.SaveUserPreferences(p); err != nil {
		t.Fatal(err)
	}
	if s := h.aiSuffix(f, n, flow.Data{}); strings.Contains(s, "preferences") {
		t.Fatalf("flows off: %s", s)
	}
	if s := h.preferencesBlock(ws, nil, false); !strings.Contains(s, "Currency: €") { // chats and Ask AI still get them
		t.Fatalf("%q", s)
	}
}

// A chat's first prompt carries them; a Chatflow preference can move there.
func TestPreferencesInChatsAndFromMemory(t *testing.T) {
	h, ws := flowHub(t)
	ag := &chatScript{replies: []string{"Hello."}}
	h.Agents.Add(ag)
	if _, err := h.SaveUserPreferences(UserPreferences{Text: "Reply in short sentences.", Chats: true, Flows: true}); err != nil {
		t.Fatal(err)
	}
	f := flow.New("sales-qa", "Sales Q&A")
	f.Nodes = append(f.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	s, err := h.StartChatSession("sales-qa", nil)
	if err != nil {
		t.Fatal(err)
	}
	waitChat(t, h, "sales-qa", s.ID, func(x chat.Session) bool { return x.Status == "ready" })
	if _, err := h.SendChatMessage("sales-qa", s.ID, "Hi", nil); err != nil {
		t.Fatal(err)
	}
	waitAnswer(t, h, "sales-qa", s.ID, 2)
	ag.mu.Lock()
	first := ag.reqs[0].Prompt
	ag.mu.Unlock()
	if !strings.Contains(first, "## The person's preferences") || !strings.Contains(first, "Reply in short sentences.") {
		t.Fatalf("%s", first)
	}

	// moved from memory: a line in the person's preferences, forgotten in the Chatflow
	db := h.memoryDB(ws)
	id, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Preference, Text: "Amounts in €"})
	act, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Action, Text: "Query sales"})
	if _, err := h.MoveToUserPreferences("sales-qa", act); err == nil {
		t.Fatal("an action was moved")
	}
	p, err := h.MoveToUserPreferences("sales-qa", id)
	if err != nil || p.Text != "Reply in short sentences.\nAmounts in €" {
		t.Fatalf("%+v %v", p, err)
	}
	if m, _ := db.Get(id); m.Status != memory.Forgotten {
		t.Fatalf("%+v", m)
	}
	if p, _ := h.MoveToUserPreferences("sales-qa", id); p.Text != "Reply in short sentences.\nAmounts in €" {
		t.Fatalf("twice: %q", p.Text)
	}
}

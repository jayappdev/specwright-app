package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
)

func TestPreferenceClashes(t *testing.T) {
	for _, c := range []struct {
		a, b string
		want bool
	}{
		{"Amounts in €", "Amounts in $", true},
		{"Amounts in euros", "amounts in USD", true},
		{"Amounts in €", "Amounts in euros", false},
		{"Amounts in €", "amounts in €", false},
		{"Leave out test accounts", "Include test accounts", true},
		{"Leave out test accounts", "Show test accounts", true},
		{"The fiscal year starts in April", "The fiscal year starts in July", true},
		{"Weeks start on Monday", "Weeks start on Sunday", true},
		{"Show at most 10 rows", "Show at most 20 rows", true},
		// near misses: different subjects, different kinds of value
		{"Amounts in €", "Amounts with no decimals", false},
		{"Amounts in €", "Round amounts to 2 decimals", false},
		{"Amounts in €", "Dates as YYYY-MM-DD", false},
		{"Leave out test accounts", "Leave out cancelled orders", false},
		{"Revenue in €", "Costs in $", false},
		{"Leave out test accounts", "Test accounts are internal", false},
		{"The fiscal year starts in April", "Quarters end in March", false},
	} {
		if got := clashes(c.a, c.b); got != c.want {
			t.Errorf("%q vs %q: got %v", c.a, c.b, got)
		}
		if got := clashes(c.b, c.a); got != c.want {
			t.Errorf("%q vs %q (swapped): got %v", c.b, c.a, got)
		}
	}
}

// A new preference that clashes with an earlier one names it under the
// answer; until the person chooses, only the newer one goes to the AI, and
// one the person kept wins over a guess.
func TestPreferenceClashInMemory(t *testing.T) {
	h, ws := flowHub(t)
	f := flow.New("sales-qa", "Sales")
	f.Nodes = append(f.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	db := h.memoryDB(ws)
	old, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Session: "s1", Kind: memory.Preference, Text: "Amounts in $", Status: memory.Guessed})
	time.Sleep(10 * time.Millisecond)
	got := h.rememberPreferences(ws, f, chat.Session{ID: "s2", Flow: "sales-qa"}, "Show amounts in euros", []string{"Amounts in €"})
	if len(got) != 1 || got[0].ClashID != old || got[0].ClashText != "Amounts in $" {
		t.Fatalf("%+v", got)
	}
	txt := h.chatMemoryText(ws, f, chat.Session{})
	if !strings.Contains(txt, "Amounts in €") || strings.Contains(txt, "Amounts in $") {
		t.Fatalf("both, or the older, went to the AI:\n%s", txt)
	}
	// the person kept the older one: it wins over the newer guess
	kept := memory.Kept
	_ = db.Set(old, &kept, nil, nil)
	txt = h.chatMemoryText(ws, f, chat.Session{})
	if !strings.Contains(txt, "Amounts in $") || strings.Contains(txt, "Amounts in €") {
		t.Fatalf("the kept one lost:\n%s", txt)
	}
	// no clash: nothing named
	if got := h.rememberPreferences(ws, f, chat.Session{ID: "s3", Flow: "sales-qa"}, "Round amounts to 2 decimals", []string{"Round amounts to 2 decimals"}); len(got) != 1 || got[0].ClashID != "" {
		t.Fatalf("%+v", got)
	}
}

// Memory can be turned off for a Chatflow (nothing learned or sent),
// exported as Markdown, and cleared (its preferences for every Chatflow
// stay).
func TestChatMemoryOffExportClear(t *testing.T) {
	h, ws := flowHub(t)
	f := flow.New("sales-qa", "Sales")
	f.Nodes = append(f.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	db := h.memoryDB(ws)
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Preference, Text: "Amounts in €", Pinned: true})
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Recipe, Area: "data.query", Text: "Which region sells most?", Detail: "SELECT region, sum(amount) AS total\nFROM setup_sales GROUP BY region"})
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: memory.Everywhere, Kind: memory.Preference, Text: "Dates as YYYY-MM-DD"})
	_ = db.PutSummary(memory.Summary{Session: "s1", Flow: "sales-qa", Family: "sales-qa", Summary: "EU leads.", Open: []string{"Why did the US slow down?"}, Updated: time.Now()})

	// off: nothing sent, nothing learned, nothing offered
	if err := h.SetChatMemoryOff("sales-qa", true); err != nil {
		t.Fatal(err)
	}
	if off, _ := h.ChatMemoryOff("sales-qa"); !off {
		t.Fatal("not off")
	}
	if txt, used := h.chatMemory(ws, f, chat.Session{}); txt != "" || used.Preferences != 0 {
		t.Fatalf("%q %+v", txt, used)
	}
	h.rememberQuestion(ws, f, chat.Session{ID: "s2", Flow: "sales-qa"}, "How about last year?", nil)
	if got := h.rememberPreferences(ws, f, chat.Session{ID: "s2", Flow: "sales-qa"}, "Round to thousands", []string{"Round to thousands"}); got != nil {
		t.Fatalf("%+v", got)
	}
	if m, _ := h.ChatRecipeMatch("sales-qa", "which region sells most"); m != nil {
		t.Fatal("a saved query was offered")
	}
	if hs, _ := h.ChatMemoryHints("sales-qa"); len(hs.Open)+len(hs.Questions)+len(hs.Args) != 0 {
		t.Fatalf("%+v", hs)
	}
	if ok, _ := h.compactSession(ws, f, chat.Session{ID: "s1", Flow: "sales-qa"}); ok {
		t.Fatal("compacted")
	}
	// on again: as before, and nothing was learned while off
	_ = h.SetChatMemoryOff("sales-qa", false)
	if txt := h.chatMemoryText(ws, f, chat.Session{}); !strings.Contains(txt, "Amounts in €") || !strings.Contains(txt, "Dates as YYYY-MM-DD") {
		t.Fatalf("%q", txt)
	}
	if db.Has("sales-qa", memory.Question, "How about last year?") != "" || db.Has("sales-qa", memory.Preference, "Round to thousands") != "" {
		t.Fatal("learned while off")
	}

	// export
	md, err := h.ExportChatMemory("sales-qa")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"# What Sales remembers", "## Preferences\n\n- Amounts in € _(pinned", "## Preferences for every Chatflow\n\n- Dates as YYYY-MM-DD",
		"## Saved queries\n\n- **Which region sells most?**", "```sql\n  SELECT region, sum(amount) AS total\n  FROM setup_sales GROUP BY region\n  ```",
		"## Earlier sessions\n\n- ", "EU leads. Left open: Why did the US slow down?"} {
		if !strings.Contains(md, want) {
			t.Errorf("missing %q in:\n%s", want, md)
		}
	}

	// clear: the Chatflow's memory and summaries go; preferences for every Chatflow stay
	n, err := h.ClearChatMemory("sales-qa")
	if err != nil || n != 3 {
		t.Fatalf("%d %v", n, err)
	}
	if ms, _ := h.ChatMemory("sales-qa", ""); len(ms) != 1 || ms[0].Text != "Dates as YYYY-MM-DD" {
		t.Fatalf("%+v", ms)
	}
	if ss, _ := h.ChatSummaries("sales-qa"); len(ss) != 0 {
		t.Fatalf("%+v", ss)
	}
}

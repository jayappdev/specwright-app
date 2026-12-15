package core

import (
	"fmt"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
)

// A query that answered a question is offered again for a similar
// question in a later session, and runs on that session's data without
// the AI; what a session left open is offered when the next one starts.
func TestChatRecipeReplayAndOpenQuestions(t *testing.T) {
	h, ws := flowHub(t)
	ag := &chatScript{replies: []string{
		"```specwright-run\n{\"tool\": \"data.query\", \"args\": {\"sql\": \"SELECT region, sum(amount) AS total FROM setup_sales GROUP BY region ORDER BY total DESC\"}}\n```",
		"APAC sells most.",
	}}
	h.Agents.Add(ag)
	var rows strings.Builder
	rows.WriteString("region,amount\n")
	for i := 0; i < 30; i++ {
		fmt.Fprintf(&rows, "%s,%d\n", []string{"US", "EU", "APAC"}[i%3], 10+i%3*5)
	}
	f := flow.New("sales-qa", "Sales Q&A")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "sales", Type: "transform", Op: "template", Template: rows.String(), Title: "Sales rows"},
		flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "sales"}, {From: "sales", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	start := func() chat.Session {
		t.Helper()
		s, err := h.StartChatSession("sales-qa", nil)
		if err != nil {
			t.Fatal(err)
		}
		return waitChat(t, h, "sales-qa", s.ID, func(x chat.Session) bool { return x.Status == "ready" })
	}
	s1 := start()
	if _, err := h.SendChatMessage("sales-qa", s1.ID, "Which region has the highest sales total?", nil); err != nil {
		t.Fatal(err)
	}
	waitAnswer(t, h, "sales-qa", s1.ID, 2)

	// a similar question finds the saved query; another question does not
	m, err := h.ChatRecipeMatch("sales-qa", "which region has highest sales")
	if err != nil || m == nil || !strings.Contains(m.SQL, "GROUP BY region") || m.Question != "Which region has the highest sales total?" {
		t.Fatalf("%+v %v", m, err)
	}
	if other, _ := h.ChatRecipeMatch("sales-qa", "why did sales drop in March"); other != nil {
		t.Fatalf("a weak match was offered: %+v", other)
	}
	if none, _ := h.ChatRecipeMatch("sales-qa", "/memory"); none != nil {
		t.Fatal("a command matched")
	}

	// the next session: it runs without the AI, on that session's data
	s2 := start()
	ag.mu.Lock()
	calls := len(ag.reqs)
	ag.mu.Unlock()
	a, err := h.RunChatRecipe("sales-qa", s2.ID, m.ID)
	if err != nil {
		t.Fatal(err)
	}
	ms, _ := h.ChatMessages("sales-qa", s2.ID)
	if len(ms) != 2 || ms[0].Role != "user" || ms[0].Text != m.Question || ms[1].ID != a.ID {
		t.Fatalf("%+v", ms)
	}
	if !strings.Contains(a.Text, "without the AI") || !strings.Contains(a.Text, "| region | total |") || !strings.Contains(a.Text, "| APAC | 200 |") ||
		len(a.Steps) != 1 || a.Steps[0].Data == "" || a.Usage == nil || a.Usage.DataRuns != 1 || a.Usage.Recipes != 1 || a.Usage.Prompts != 0 {
		t.Fatalf("%q %+v", a.Text, a)
	}
	ag.mu.Lock()
	if len(ag.reqs) != calls {
		t.Fatal("the AI was called")
	}
	ag.mu.Unlock()
	if again, _ := h.ChatRecipeMatch("sales-qa", "which region has highest sales"); again == nil || again.Uses != 2 {
		t.Fatalf("not counted as used again: %+v", again)
	}

	if a.Recipe != m.ID {
		t.Fatalf("the answer does not name its saved query: %q", a.Recipe)
	}

	// a flow from the saved query: the setup step, then the query (its
	// tables renamed), a table and a report; it runs without the chat
	fid, err := h.FlowFromRecipe("sales-qa", m.ID)
	if err != nil {
		t.Fatal(err)
	}
	nf, err := h.LoadFlow(fid)
	if err != nil {
		t.Fatal(err)
	}
	if nf.ChatNode() != nil || nf.Node("sales") == nil || nf.Node("query") == nil || !strings.Contains(nf.Node("query").Template, "FROM sales") ||
		strings.Contains(nf.Node("query").Template, "setup_sales") || nf.Name != m.Question || !strings.Contains(nf.Description, "Sales Q&A") {
		t.Fatalf("%+v", nf)
	}
	st, steps := runFlowTest(t, h, nf, nil)
	if st.Status != "done" || !strings.Contains(steps["report"].Output, "# Which region has the highest sales total?") || !strings.Contains(steps["report"].Output, "| APAC | 200 |") {
		t.Fatalf("%s %s %q", st.Status, st.Error, steps["report"].Output)
	}
	if again, err := h.FlowFromRecipe("sales-qa", m.ID); err != nil || again != fid+"-2" {
		t.Fatalf("%q %v", again, err)
	}

	// another Chatflow's, or a recipe the compaction described in words: not run
	db := h.memoryDB(ws)
	words, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Recipe, Area: "summary", Text: "Compare regions", Detail: "Group by region"})
	if _, err := h.RunChatRecipe("sales-qa", s2.ID, words); err == nil {
		t.Fatal("a recipe in words was run")
	}
	if _, err := h.FlowFromRecipe("sales-qa", words); err == nil {
		t.Fatal("a flow was made from a recipe in words")
	}
	// a saved query that no longer runs says so, and asks for the question instead
	bad, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Recipe, Area: "data.query", Text: "Old report", Detail: "SELECT nope FROM gone"})
	b, err := h.RunChatRecipe("sales-qa", s2.ID, bad)
	if err != nil || !strings.Contains(b.Text, "did not run") || !strings.Contains(b.Text, "needs a check") || b.Usage.ToolErrors != 1 || b.Usage.Recipes != 0 {
		t.Fatalf("%+v %v", b, err)
	}
	// it needs a check: not offered or run again, not suggested to the AI
	if r, _ := db.Get(bad); r.Status != memory.Stale {
		t.Fatalf("status %q", r.Status)
	}
	if m, _ := h.ChatRecipeMatch("sales-qa", "old report"); m != nil {
		t.Fatalf("a stale query was offered: %+v", m)
	}
	if _, err := h.RunChatRecipe("sales-qa", s2.ID, bad); err == nil {
		t.Fatal("a stale query was run")
	}
	if hint := recipeHint(db, "sales-qa", "old report"); hint != "" {
		t.Fatalf("a stale query was suggested: %q", hint)
	}
	// the AI's query works again: it is kept again
	_, _ = db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Recipe, Area: "data.query", Text: "Old report", Detail: "SELECT nope FROM gone"})
	if r, _ := db.Get(bad); r.Status != memory.Kept {
		t.Fatalf("status %q", r.Status)
	}
	// the session counts what was answered from saved queries
	if s, _ := h.ChatSession("sales-qa", s2.ID); s.Usage.Recipes != 1 || s.Usage.DataRuns != 2 || s.Usage.Prompts != 0 {
		t.Fatalf("%+v", s.Usage)
	}

	// open questions: the newest first, no repeats
	_ = db.PutSummary(memory.Summary{Session: "old", Flow: "sales-qa", Family: "sales-qa", Summary: "Looked at Q1.", Open: []string{"Why did the US slow down?"}, Updated: time.Now().Add(-time.Hour)})
	_ = db.PutSummary(memory.Summary{Session: "new", Flow: "sales-qa", Family: "sales-qa", Summary: "Looked at Q2.", Open: []string{"Is APAC growing?", "why did the US slow down?"}, Updated: time.Now()})
	hs, err := h.ChatMemoryHints("sales-qa")
	if err != nil || len(hs.Open) != 2 || hs.Open[0].Text != "Is APAC growing?" || hs.Open[0].Session != "new" || hs.Open[1].Session != "new" {
		t.Fatalf("%+v %v", hs.Open, err)
	}
}

func TestCSVMarkdown(t *testing.T) {
	got := csvMarkdown("a,b\n1,x|y\n2,z\n3,w\n(only the first 3 rows: aggregate or filter for the rest)\n", 2)
	for _, want := range []string{"| a | b |\n| --- | --- |\n| 1 | x\\|y |\n| 2 | z |\n", "the first 2 of 3 rows", "(only the first 3 rows"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	if strings.Contains(got, "| 3 | w |") {
		t.Error("more rows than asked")
	}
}

// A preference can apply to every Chatflow: their first prompts and Memory
// sections have it, said again in another Chatflow it counts as used again,
// and it can go back to one Chatflow.
func TestPreferencesForAllChatflows(t *testing.T) {
	h, ws := flowHub(t)
	for _, id := range []string{"sales-qa", "ops-qa"} {
		f := flow.New(id, strings.ToUpper(id))
		f.Nodes = append(f.Nodes, flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
		f.Edges = []flow.Edge{{From: "start", To: "chat"}}
		if err := flow.Save(ws, f); err != nil {
			t.Fatal(err)
		}
	}
	db := h.memoryDB(ws)
	euro, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Preference, Text: "Amounts in €"})
	act, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Action, Text: "Query sales"})
	yes, no := true, false
	if _, err := h.UpdateChatMemory("sales-qa", act, MemoryChange{Everywhere: &yes}); err == nil {
		t.Fatal("an action was made to apply everywhere")
	}
	m, err := h.UpdateChatMemory("sales-qa", euro, MemoryChange{Everywhere: &yes})
	if err != nil || m.Family != memory.Everywhere {
		t.Fatalf("%+v %v", m, err)
	}
	ops, _ := h.chatflow(ws, "ops-qa")
	if txt := h.chatMemoryText(ws, ops, chat.Session{}); !strings.Contains(txt, "- Preference: Amounts in €") {
		t.Fatalf("not in the other Chatflow's prompt:\n%s", txt)
	}
	if ms, _ := h.ChatMemory("ops-qa", ""); len(ms) != 1 || ms[0].ID != euro {
		t.Fatalf("%+v", ms)
	}
	if ms, _ := h.ChatMemory("ops-qa", "kind:action"); len(ms) != 0 {
		t.Fatalf("%+v", ms)
	}
	// said again in the other Chatflow: the same one, used again
	got := h.rememberPreferences(ws, ops, chat.Session{ID: "s9", Flow: "ops-qa"}, "Show amounts in € please", []string{"amounts in €"})
	if len(got) != 1 || got[0].ID != euro || db.Has("ops-qa", memory.Preference, "Amounts in €") != "" {
		t.Fatalf("%+v", got)
	}
	if m, _ := db.Get(euro); m.Uses != 2 {
		t.Fatalf("uses %d", m.Uses)
	}
	// back to one Chatflow (the one where that was done)
	if m, err := h.UpdateChatMemory("ops-qa", euro, MemoryChange{Everywhere: &no}); err != nil || m.Family != "ops-qa" {
		t.Fatalf("%+v %v", m, err)
	}
	sales, _ := h.chatflow(ws, "sales-qa")
	if strings.Contains(h.chatMemoryText(ws, sales, chat.Session{}), "Amounts") {
		t.Fatal("still in the first Chatflow")
	}
	// the same preference in two Chatflows, both made general: one, uses added up
	a, _ := db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Preference, Text: "Round to thousands"})
	b, _ := db.Remember(memory.Memory{Flow: "ops-qa", Family: "ops-qa", Kind: memory.Preference, Text: "round to  thousands", Status: memory.Guessed})
	_, _ = h.UpdateChatMemory("ops-qa", b, MemoryChange{Everywhere: &yes})
	m, err = h.UpdateChatMemory("sales-qa", a, MemoryChange{Everywhere: &yes})
	if err != nil || m.ID != b || m.Uses != 2 || m.Status != memory.Kept {
		t.Fatalf("%+v %v", m, err)
	}
	if _, err := db.Get(a); err == nil {
		t.Fatal("two copies")
	}
}

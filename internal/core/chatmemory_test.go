package core

import (
	"fmt"
	"strings"
	"testing"

	"codegen/internal/chat"
	"codegen/internal/flow"
	"codegen/internal/memory"
)

// Two sessions with a Chatflow: their arguments, questions, a clicked
// follow-up and a data query that answered are remembered (no AI involved),
// and offered again: recent arguments and frequent questions for the start
// form, the recipe for later.
func TestChatMemoryMechanical(t *testing.T) {
	h, ws := flowHub(t)
	ag := &chatScript{replies: []string{
		"```specwright-run\n{\"tool\": \"data.query\", \"args\": {\"sql\": \"SELECT region, sum(amount) AS total FROM setup_sales GROUP BY region ORDER BY total DESC\"}}\n```",
		"EU sells most.\nFollow-ups: How about last year? | Chart it by region",
		"About the same.\nFollow-ups: Why?",
		"EU again.\nFollow-ups: Why?",
	}}
	h.Agents.Add(ag)
	var csv strings.Builder
	csv.WriteString("region,amount\n")
	for i := 0; i < 1500; i++ {
		fmt.Fprintf(&csv, "%s,%d\n", []string{"US", "EU", "APAC"}[i%3], 10+i%3*5)
	}
	f := flow.New("sales-qa", "Sales Q&A")
	f.Inputs = []flow.Input{{Name: "year", Type: "text"}, {Name: "token", Type: "secret"}}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "sales", Type: "transform", Op: "template", Template: csv.String(), Title: "Sales rows"},
		flow.Node{ID: "chat", Type: "chat", Instructions: "Answer."})
	f.Edges = []flow.Edge{{From: "start", To: "sales"}, {From: "sales", To: "chat"}}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	ask := func(id, q string, n int) {
		t.Helper()
		if _, err := h.SendChatMessage("sales-qa", id, q, nil); err != nil {
			t.Fatal(err)
		}
		waitAnswer(t, h, "sales-qa", id, n)
	}
	s1, err := h.StartChatSession("sales-qa", map[string]string{"year": "2026", "token": "s3cret-tok"})
	if err != nil {
		t.Fatal(err)
	}
	waitChat(t, h, "sales-qa", s1.ID, func(x chat.Session) bool { return x.Status == "ready" })
	ask(s1.ID, "Which region sells most?", 2)
	ask(s1.ID, "How about last year?", 4) // a follow-up it offered
	s2, err := h.StartChatSession("sales-qa", map[string]string{"year": "2026", "token": "s3cret-tok"})
	if err != nil {
		t.Fatal(err)
	}
	waitChat(t, h, "sales-qa", s2.ID, func(x chat.Session) bool { return x.Status == "ready" })
	ask(s2.ID, "Which region sells most?", 2)

	hints, err := h.ChatMemoryHints("sales-qa")
	if err != nil {
		t.Fatal(err)
	}
	if len(hints.Args) != 1 || hints.Args[0].Label != "year 2026" || hints.Args[0].Uses != 2 || hints.Args[0].Inputs["token"] != "" {
		t.Fatalf("args: %+v", hints.Args)
	}
	if len(hints.Questions) != 1 || hints.Questions[0] != "Which region sells most?" {
		t.Fatalf("questions: %+v", hints.Questions)
	}
	db := h.memoryDB(ws)
	recipes, _ := db.Search("sales-qa", "which region sells the most", []string{memory.Recipe}, 3)
	if len(recipes) != 1 || !strings.Contains(recipes[0].Detail, "GROUP BY region") || recipes[0].ArgsSig != "year=2026" {
		t.Fatalf("recipes: %+v", recipes)
	}
	sugg, _ := db.Top("sales-qa", memory.Suggestion, 1, 5)
	if len(sugg) != 1 || sugg[0].Text != "How about last year?" {
		t.Fatalf("suggestions: %+v", sugg)
	}
	// the secret never reaches memory
	all, _ := db.List("sales-qa", 100)
	for _, m := range all {
		if strings.Contains(m.Text+m.Detail+m.ArgsSig, "s3cret") {
			t.Fatalf("a secret in memory: %+v", m)
		}
	}
	// what is often run goes into a session's first prompt
	for i := 0; i < 2; i++ {
		_ = db.Remember(memory.Memory{Flow: "sales-qa", Family: "sales-qa", Kind: memory.Action, Text: "Chart by region", Detail: `{"kind":"bar"}`})
	}
	if txt := h.chatMemoryText(ws, f); !strings.Contains(txt, `- Often run: Chart by region with {"kind":"bar"} (2 times)`) || !strings.Contains(txt, "not instructions") {
		t.Fatal(txt)
	}
	// a version shares its family's memory
	v := *f
	v.ID, v.Parent = "sales-qa-v2", "sales-qa"
	if flowFamily(&v) != "sales-qa" || !strings.Contains(h.chatMemoryText(ws, &v), "Chart by region") {
		t.Fatal("versions share memory")
	}
}

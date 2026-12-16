package core

import (
	"strings"
	"testing"
	"time"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"

	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/memory"
	"workflowstudio/internal/store"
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

func TestWizardKnowsTheConversationsSources(t *testing.T) {
	stubKeychain(t)
	h, _ := flowHub(t)
	for _, e := range []extension.Extension{
		{Name: "pg-query", Desc: "Runs SQL on Postgres", Lang: "Bash", Scope: "project",
			Params:  []extension.Param{{Name: "host", Type: "string", Required: true}, {Name: "sql", Type: "string", Required: true}},
			Secrets: []extension.Secret{{Name: "PG_PASSWORD"}}, Command: `echo {{host}} {{sql}}`},
		{Name: "jira-search", Desc: "Searches Jira", Lang: "Bash", Scope: "project",
			Params:  []extension.Param{{Name: "jql", Type: "string", Required: true}},
			Secrets: []extension.Secret{{Name: "JIRA_TOKEN"}}, Command: `echo {{jql}}`},
	} {
		if _, err := h.SaveExtension(e); err != nil {
			t.Fatal(err)
		}
		if _, err := h.ApproveExtension(e.Name); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.SetProjectSecret("PG_PASSWORD", "s3cret", ""); err != nil {
		t.Fatal(err)
	}
	h.SetSecret("JIRA_TOKEN", "only-now") // this session only
	c, err := h.SaveConnector(Connector{Name: "Sales DB", Desc: "Orders and customers", Tool: "pg-query", Fixed: map[string]string{"host": "db.local"}, Dynamic: []string{"sql"}})
	if err != nil {
		t.Fatal(err)
	}
	in := WizIntent{Often: "many", Sources: []WizSource{
		{Kind: "connector", Value: c.ID},
		{Kind: "tool", Value: "jira-search", Args: map[string]string{"jql": "project = SHOP"}},
		{Kind: "kb", Value: "gone"},
		{Kind: "folder", Value: "docs"},
		{Kind: "url", Value: "https://example.com/pricing"},
	}, Conversation: "Q: Revenue by region last month?\nA: North 1,200; South 900."}
	h.describeSources(&in)
	b := in.brief()
	for _, want := range []string{
		"WHAT THE CONVERSATION USED",
		`Connector Sales DB (sales-db): the connector "Sales DB" (id "sales-db") of the project tool "pg-query". In a flow it is a tool step {"args":{"host":"db.local","sql":"<sql for this run>"},"connector":"sales-db","tool":"pg-query","type":"tool"}`,
		`Configuration (fixed, the same every run): host="db.local". Set per run: sql`,
		"PG_PASSWORD is the tool's, saved (project), shared with its other connectors",
		`Project tool jira-search: a tool step running it with the arguments the conversation used {"jql":"project = SHOP"}`,
		"JIRA_TOKEN was set only for that session: the flow asks for it when it runs, unless it is saved for the project",
		"Never put a credential's value in the flow",
		"Knowledge base gone: a knowledge base that no longer exists: leave it out.",
		`Folder docs: a Context step source {"kind":"files","paths":["docs/**"]}`,
		`Web page https://example.com/pricing: a Context step source {"kind":"url","url":"https://example.com/pricing"}`,
		"THE CONVERSATION IT CAME FROM",
		"North 1,200",
	} {
		if !strings.Contains(b, want) {
			t.Errorf("missing %q in\n%s", want, b)
		}
	}
	if strings.Contains(b, "s3cret") || strings.Contains(b, "only-now") {
		t.Fatal("no credential's value in the brief")
	}
}

func TestWizardPromptHasTheSources(t *testing.T) {
	h, s := designHub(t)
	s.replies = []string{wizUnderstand1}
	ws, err := h.WizardStartWith("Every Monday, the pricing page's plans", "", WizIntent{Often: "many",
		Sources:      []WizSource{{Kind: "url", Value: "https://example.com/pricing"}, {Kind: "skill", Value: ".codegen/skills/project/tone/SKILL.md", Label: "tone"}},
		Conversation: "Q: Summarise the plans\nA: Three plans: Free, Team, Business."}) // an older session's text, still read
	if err != nil {
		t.Fatal(err)
	}
	if ws.Intent == nil || len(ws.Intent.Sources) != 2 || ws.Intent.Sources[0].Detail == "" {
		t.Fatalf("the session keeps the sources, described: %+v", ws.Intent)
	}
	p := s.prompts[0]
	for _, want := range []string{"WHAT THE CONVERSATION USED", `{"kind":"url","url":"https://example.com/pricing"}`, "add it to the flow's skills", "Three plans: Free, Team, Business."} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q in the first prompt", want)
		}
	}
}

func TestWizardGetsWhatRan(t *testing.T) {
	h, s := designHub(t)
	run := "20261206-100000-aaaa"
	for i, e := range []bus.Event{
		{Type: "model.text", Data: map[string]any{"text": "Let me look at the orders."}},
		{Type: "tool.call", Data: map[string]any{"tool": "mcp__agentbridge__read_file", "id": "c1", "args": map[string]any{"path": "docs/orders.md"}}},
		{Type: "tool.result", Data: map[string]any{"tool": "read_file", "id": "c1", "ok": true, "output": "# Orders\nlong file text"}},
		{Type: "tool.call", Data: map[string]any{"tool": "mcp__agentbridge__extension_managed", "id": "c2", "args": map[string]any{"name": "pg-query", "args": map[string]any{"sql": "SELECT region, sum(total) FROM orders GROUP BY region"}}}},
		{Type: "tool.result", Data: map[string]any{"tool": "extension_managed", "id": "c2", "ok": true, "output": `[{"region":"North","sum":1200},{"region":"South","sum":900}]`}},
		{Type: "tool.call", Data: map[string]any{"tool": "mcp__agentbridge__run_command", "id": "c3", "args": map[string]any{"command": "psql -c 'select 1'"}}},
		{Type: "tool.result", Data: map[string]any{"tool": "run_command", "id": "c3", "ok": false, "output": "psql: command not found"}},
	} {
		e.RunID, e.Seq = run, i+1
		if err := h.Store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	got := h.executedIn([]string{run, "no-such-run"})
	for _, want := range []string{
		`read_file {"path":"docs/orders.md"} → worked`,
		`extension_managed {"args":{"sql":"SELECT region, sum(total) FROM orders GROUP BY region"},"name":"pg-query"} → worked`,
		`gave: [{"region":"North","sum":1200}`,
		`run_command {"command":"psql -c 'select 1'"} → FAILED`,
		"gave: psql: command not found",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
	if strings.Contains(got, "long file text") || strings.Contains(got, "Let me look") {
		t.Errorf("no file contents, no conversation text:\n%s", got)
	}
	// the flow builder gets it, and builds from what worked
	s.replies = []string{wizUnderstand1}
	ws, err := h.WizardStartWith("Every Monday, revenue by region", "", WizIntent{Often: "many", Runs: []string{run}})
	if err != nil {
		t.Fatal(err)
	}
	if ws.Intent == nil || !strings.Contains(ws.Intent.Executed, "pg-query") {
		t.Fatalf("%+v", ws.Intent)
	}
	if p := s.prompts[0]; !strings.Contains(p, "WHAT RAN TO GET THE ANSWER") || !strings.Contains(p, "leave out the ones that FAILED") || !strings.Contains(p, "GROUP BY region") {
		t.Fatal(p)
	}
}

// a flow made from a conversation: the designer gets its questions and
// answers and the used tools in full, and is told not to ask about them
func TestWizardGetsTheConversationAndTools(t *testing.T) {
	h, s := designHub(t)
	if _, err := h.SaveExtension(extension.Extension{Name: "pg-query", Desc: "Runs a SQL query on the orders database and prints the rows as JSON.", Lang: "Bash", Scope: "project", Command: "echo []",
		Params: []extension.Param{{Name: "sql", Type: "string", Required: true}, {Name: "limit", Type: "number"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("pg-query"); err != nil {
		t.Fatal(err)
	}
	run := "20261206-110000-bbbb"
	if err := h.Store.SaveRun(store.Run{ID: run, Ask: "Revenue by region last week", Started: time.Now()}); err != nil {
		t.Fatal(err)
	}
	for i, e := range []bus.Event{
		{Type: "tool.call", Data: map[string]any{"tool": "mcp__agentbridge__extension_managed", "id": "c1", "args": map[string]any{"name": "pg-query", "args": map[string]any{"sql": "SELECT region, sum(total) FROM orders GROUP BY region"}}}},
		{Type: "tool.result", Data: map[string]any{"tool": "extension_managed", "id": "c1", "ok": true, "output": `[{"region":"North","sum":1200}]`}},
		{Type: "model.text", Data: map[string]any{"text": "North sold 1,200 last week."}},
	} {
		e.RunID, e.Seq = run, i+1
		if err := h.Store.Append(e); err != nil {
			t.Fatal(err)
		}
	}
	s.replies = []string{wizUnderstand1}
	if _, err := h.WizardStartWith("Revenue by region last week", "", WizIntent{Often: "many", Runs: []string{run}}); err != nil {
		t.Fatal(err)
	}
	p := s.prompts[0]
	for _, want := range []string{
		"Q1: Revenue by region last week", "A1: North sold 1,200 last week.", // the conversation
		"THE TOOLS THE CONVERSATION USED, IN FULL", "- pg-query: Runs a SQL query", "sql string", "limit number?", // the tool's contract
		"Do NOT ask about anything it already settles", // no questions about them
	} {
		if !strings.Contains(p, want) {
			t.Errorf("missing %q in\n%s", want, p)
		}
	}
}

// what starts the flow: the AI designer is told, a wrong start is refused,
// and Apply adds the trigger (with its inputs filled from what started it)
func TestWizardIntentStart(t *testing.T) {
	h, s := designHub(t)
	if _, err := h.WizardStartWith("x", "", WizIntent{Often: "many", Start: "hourly"}); err == nil || !strings.Contains(err.Error(), "not how a flow starts") {
		t.Fatal(err)
	}
	if _, err := h.WizardStartWith("x", "", WizIntent{Often: "many", Start: "schedule"}); err == nil || !strings.Contains(err.Error(), "say when it starts") {
		t.Fatal(err)
	}
	bad := &flow.Trigger{Schedule: &flow.Schedule{Mode: "weekly", Time: "09:00"}}
	if _, err := h.WizardStartWith("x", "", WizIntent{Often: "many", Start: "schedule", Trigger: bad}); err == nil || !strings.Contains(err.Error(), "days") {
		t.Fatal(err)
	}
	s.replies = []string{wizUnderstand1}
	daily := &flow.Trigger{Schedule: &flow.Schedule{Mode: "daily", Time: "09:00"}}
	ws, err := h.WizardStartWith("Tell me the blocking issues of the quality gate", "", WizIntent{Often: "many", Start: "schedule", Trigger: daily})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.prompts[0], "It starts by itself on a schedule (daily at 09:00). Nobody is there to type inputs") {
		t.Fatalf("the AI is told what starts it:\n%s", s.prompts[0])
	}
	s.replies = []string{wizDraftReply}
	ws, err = h.WizardDraft(ws.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	st, err := h.WizardApply(ws.ID, ws.Drafts[0].ID, "Gate blockers daily")
	if err != nil {
		t.Fatal(err)
	}
	tr := st.Flow.Triggers
	if len(tr) != 1 || tr[0].ID != "schedule" || tr[0].Kind != "schedule" || !tr[0].Enabled || tr[0].Schedule.Time != "09:00" {
		t.Fatalf("%+v", tr)
	}
	ws, _ = h.WizardLoad(ws.ID)
	if !strings.Contains(ws.Log[len(ws.Log)-1].Summary, "which starts by itself daily at 09:00") {
		t.Fatalf("%+v", ws.Log[len(ws.Log)-1])
	}

	// when files change: its changed_files input is filled from the trigger
	in := WizIntent{Start: "files", Trigger: &flow.Trigger{Files: &flow.FileWatch{Paths: []string{"inbox/*.csv"}}}}
	if !strings.Contains(in.startBrief(), "a text input named `changed_files`") {
		t.Fatal(in.startBrief())
	}
	f := flow.Flow{Inputs: []flow.Input{{Name: "changed_files"}}, Triggers: []flow.Trigger{{ID: "files"}}}
	if got := in.applyStart(&f); got != "when inbox/*.csv changes" || f.Triggers[1].ID != "files-2" || f.Triggers[1].Inputs["changed_files"] != "{{trigger.files}}" {
		t.Fatalf("%q %+v", got, f.Triggers)
	}
	// on demand: no trigger
	m := WizIntent{Start: "manual", Trigger: daily}
	if g := (flow.Flow{}); m.applyStart(&g) != "" || len(g.Triggers) != 0 || !strings.Contains(m.startBrief(), "on demand") {
		t.Fatal("on demand adds no trigger")
	}
}

// a draft whose scan step publishes its result for dashboards
const wizDraftPublishes = `{"options": [{"title": "Blockers board", "summary": "Lists the blockers", "why": "tools", "flow": {"name": "Blockers",
  "nodes": [{"id": "start", "type": "start"}, {"id": "scan", "type": "tool", "tool": "gate-scan", "publish": {"name": "blockers", "format": "rows"}},
    {"id": "out", "type": "output", "format": "md", "template": "{{scan.buffer_output}}", "actions": [{"type": "show"}]}],
  "edges": [{"from": "start", "to": "scan"}, {"from": "scan", "to": "out"}]},
  "test": {"mocks": {"scan": [{"file": "a.go", "rule": "x"}]}, "expect": [{"step": "out", "notEmpty": true}]}}]}`

func TestWizardIntentDashboard(t *testing.T) {
	h, s := designHub(t)
	s.replies = []string{wizUnderstand1}
	ws, err := h.WizardStartWith("Show the quality gate's blockers", "", WizIntent{Often: "many", Dashboard: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(s.prompts[0], "results on a dashboard") || !strings.Contains(s.prompts[0], `"publish"`) {
		t.Fatalf("the AI is told to publish the results:\n%s", s.prompts[0])
	}
	s.replies = []string{wizDraftPublishes}
	ws, err = h.WizardDraft(ws.ID, 1, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := h.WizardApply(ws.ID, ws.Drafts[0].ID, "Gate blockers"); err != nil {
		t.Fatal(err)
	}
	ws, _ = h.WizardLoad(ws.ID)
	id := ws.Applied[0].Dashboard
	if id == "" {
		t.Fatalf("no dashboard: %+v %v", ws.Applied, ws.Notes)
	}
	v, err := h.DashboardView(id, "", dashboard.Scope{})
	if err != nil || v.Dashboard.Name != "Gate blockers" || len(v.Page.Tiles) == 0 {
		t.Fatalf("%v %+v", err, v)
	}
	if !strings.Contains(ws.Log[len(ws.Log)-1].Summary, "the dashboard Gate blockers") {
		t.Fatal(ws.Log[len(ws.Log)-1].Summary)
	}
}

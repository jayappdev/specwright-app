package core

// Chatflow memory, after the design's four steps: a saved query answers a
// question again without the AI (a recipe replayed), and what an earlier
// session left open is offered when the next one starts.

import (
	"context"
	"encoding/csv"
	"errors"
	"fmt"
	"strings"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/flowsql"
	"workflowstudio/internal/memory"
	"workflowstudio/internal/textutil"
)

// replayRows: how many rows of a replayed query the answer shows (the
// whole result is the step's data)
const replayRows = 20

// RecipeMatch is a saved query that answers a question being typed.
type RecipeMatch struct {
	ID       string    `json:"id"`
	Question string    `json:"question"` // the question it answered before
	SQL      string    `json:"sql"`
	Uses     int       `json:"uses"`
	LastUsed time.Time `json:"lastUsed"`
}

// replayable: a recipe the app can run again by itself (a data.query
// with its SQL), not one the compaction described in words
func replayable(r memory.Memory) bool {
	return r.Kind == memory.Recipe && r.Area == "data.query" && strings.TrimSpace(r.Detail) != "" &&
		r.Status != memory.Forgotten && r.Status != memory.Stale
}

// matchRecipe: the saved query whose question has most of this question's
// key words (two thirds of them, at least two), or false
func matchRecipe(db *memory.DB, fam, question string) (memory.Memory, bool) {
	qw := memory.Keywords(question)
	if len(qw) < 2 || strings.HasPrefix(strings.TrimSpace(question), "/") {
		return memory.Memory{}, false
	}
	rs, _ := db.Find(fam, memory.Query{Kinds: []string{memory.Recipe}, Text: question, Limit: 5})
	need := max(2, (2*len(qw)+2)/3)
	for _, r := range rs {
		if replayable(r) && overlap(qw, memory.Keywords(r.Text+" "+r.Topic)) >= need {
			return r, true
		}
	}
	return memory.Memory{}, false
}

// ChatRecipeMatch finds a saved query that answers question in a
// Chatflow, or nil (the composer offers to run it without the AI).
func (h *Hub) ChatRecipeMatch(flowID, question string) (*RecipeMatch, error) {
	_, root, err := h.chatStore()
	if err != nil {
		return nil, err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return nil, err
	}
	if h.memoryOff(root, f) {
		return nil, nil
	}
	r, ok := matchRecipe(h.memoryDB(root), flowFamily(f), question)
	if !ok {
		return nil, nil
	}
	return &RecipeMatch{ID: r.ID, Question: r.Text, SQL: r.Detail, Uses: r.Uses, LastUsed: r.LastUsed}, nil
}

// RunChatRecipe answers with a saved query, without the AI: the recipe's
// question goes in as the person's message, and the query's result, run
// on this session's data, is the answer.
func (h *Hub) RunChatRecipe(flowID, id, recipeID string) (chat.Message, error) {
	st, root, err := h.chatStore()
	if err != nil {
		return chat.Message{}, err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return chat.Message{}, err
	}
	s, err := st.Get(flowID, id)
	if err != nil {
		return chat.Message{}, err
	}
	if s.Status != "ready" {
		return chat.Message{}, errors.New("the session is not ready")
	}
	if h.memoryOff(root, f) {
		return chat.Message{}, errors.New("memory is off for this Chatflow")
	}
	db := h.memoryDB(root)
	r, err := db.Get(recipeID)
	if err != nil || r.Family != flowFamily(f) || !replayable(r) {
		return chat.Message{}, errors.New("that saved query is not this Chatflow's")
	}
	key := chatKey(flowID, id)
	h.chats.mu.Lock()
	h.chats.ready()
	if h.chats.answers[key] != nil {
		h.chats.mu.Unlock()
		return chat.Message{}, errors.New("the previous question is still being answered")
	}
	ctx, cancel := context.WithCancel(h.ctx)
	h.chats.answers[key] = cancel
	h.chats.mu.Unlock()
	defer func() {
		cancel()
		h.chats.mu.Lock()
		delete(h.chats.answers, key)
		h.chats.mu.Unlock()
	}()

	history, _ := st.Messages(flowID, id)
	if _, err := st.Append(flowID, id, chat.Message{Role: "user", Text: r.Text}); err != nil {
		return chat.Message{}, err
	}
	s, _ = st.Get(flowID, id)
	h.rememberQuestion(root, f, s, r.Text, history)
	h.chatPublish(s, "Question")

	data := h.openChatData(st, s)
	defer data.close()
	sql := strings.TrimSpace(r.Detail)
	run, out := data.runDataTool(ctx, chatCall{Tool: "data.query", Args: map[string]any{"sql": sql}, args: map[string]string{"sql": sql}}, s.Messages+1)
	run.Title = "Run the saved query"
	m := chat.Message{Role: "assistant", Steps: []chat.StepRun{run}, Usage: &chat.Usage{DataRuns: 1, DurationMS: run.DurationMS}}
	if run.Error != "" {
		m.Usage.ToolErrors = 1
		stale := memory.Stale
		_ = db.Set(r.ID, &stale, nil, nil) // not offered again until it runs or the person keeps it
		m.Text = "The saved query did not run on this session's data: " + h.Store.Redactor().String(run.Error) +
			"\n\nIt is marked “needs a check” in Memory and is not offered again. Ask the question in your own words and the AI will work it out again."
	} else {
		m.Usage.Recipes, m.Recipe = 1, r.ID
		m.Text = "Answered with a saved query, without the AI.\n\n" + csvMarkdown(out, replayRows)
		_, _ = db.Remember(memory.Memory{Flow: f.ID, Family: r.Family, Session: s.ID, Kind: memory.Recipe, Area: r.Area,
			ArgsSig: memory.ArgsSig(s.Inputs), Topic: r.Topic, Text: r.Text, Detail: r.Detail}) // used again
	}
	saved, err := st.Append(flowID, id, m)
	if err != nil {
		return chat.Message{}, err
	}
	upd, _ := st.Update(flowID, id, func(x *chat.Session) { x.Usage.Add(*m.Usage) })
	h.Bus.Publish(bus.Event{Type: "chat.message", Summary: textutil.ClipLine(m.Text, 120), Data: map[string]any{"flow": flowID, "session": id}})
	h.chatPublish(upd, "Answered")
	return saved, nil
}

// csvMarkdown turns a query's CSV result into a Markdown table of at most
// n rows (the notes after it, such as "(no rows)", stay as they are)
func csvMarkdown(out string, n int) string {
	body, notes := out, ""
	if i := strings.Index(out, "\n("); i >= 0 {
		body, notes = out[:i+1], strings.TrimSpace(out[i+1:])
	}
	recs, err := csv.NewReader(strings.NewReader(body)).ReadAll()
	if err != nil || len(recs) == 0 {
		return "```\n" + strings.TrimSpace(out) + "\n```"
	}
	cell := func(s string) string { return strings.ReplaceAll(strings.ReplaceAll(s, "|", `\|`), "\n", " ") }
	row := func(r []string) string {
		cs := make([]string, len(r))
		for i, c := range r {
			cs[i] = cell(c)
		}
		return "| " + strings.Join(cs, " | ") + " |\n"
	}
	var b strings.Builder
	b.WriteString(row(recs[0]))
	b.WriteString("|" + strings.Repeat(" --- |", len(recs[0])) + "\n")
	rest := recs[1:]
	for i, r := range rest {
		if i == n {
			fmt.Fprintf(&b, "\n(the first %d of %d rows: the whole result is the step's data)\n", n, len(rest))
			break
		}
		b.WriteString(row(r))
	}
	if notes != "" {
		b.WriteString("\n" + notes + "\n")
	}
	return b.String()
}

// OpenHint is a question an earlier session left open.
type OpenHint struct {
	Text    string    `json:"text"`
	Session string    `json:"session"`
	When    time.Time `json:"when"`
}

// openHints: what the latest sessions left open (newest first, no
// repeats, at most n)
func openHints(db *memory.DB, fam string, n int) []OpenHint {
	ss, _ := db.Summaries(fam, "", 6)
	out := []OpenHint{}
	seen := map[string]bool{}
	for _, s := range ss {
		for _, q := range s.Open {
			k := strings.ToLower(strings.TrimSpace(q))
			if k == "" || seen[k] || len(out) == n {
				continue
			}
			seen[k] = true
			out = append(out, OpenHint{Text: strings.TrimSpace(q), Session: s.Session, When: s.Updated})
		}
	}
	return out
}

// FlowFromRecipe makes a new flow from a Chatflow's saved query
// (docs/design/2026-12-02-chat-to-flow.md, step 2): the Chatflow's inputs,
// context and setup steps, then Query (the saved SQL over them), Table
// and Report. Nothing runs and nothing is scheduled. It returns the new
// flow's id.
func (h *Hub) FlowFromRecipe(flowID, recipeID string) (string, error) {
	_, root, err := h.chatStore()
	if err != nil {
		return "", err
	}
	f, err := h.chatflow(root, flowID)
	if err != nil {
		return "", err
	}
	r, err := h.memoryDB(root).Get(recipeID)
	if err != nil || r.Family != flowFamily(f) || r.Kind != memory.Recipe || r.Area != "data.query" || strings.TrimSpace(r.Detail) == "" {
		return "", errors.New("that saved query is not this Chatflow's")
	}
	setup := map[string]bool{}
	var steps []string // the setup steps (their outputs are the chat's tables)
	for _, id := range f.ChatSetup() {
		setup[id] = true
		if id != "start" {
			steps = append(steps, id)
		}
	}
	if len(steps) == 0 {
		return "", errors.New("this Chatflow has no setup steps: there is nothing for the query to read")
	}
	question := strings.TrimSpace(strings.ReplaceAll(strings.ReplaceAll(r.Text, "{{", "{ {"), "}}", "} }"))
	name := textutil.ClipLine(question, 80)
	id := flow.Slug(name)
	if id == "" {
		id = "query"
	}
	for base, i := id, 2; ; i++ { // an id of its own
		if _, err := flow.Load(root, id); err != nil {
			break
		}
		id = fmt.Sprintf("%s-%d", base, i)
	}
	nf := flow.New(id, name)
	nf.Description = fmt.Sprintf("Made from a saved query of the Chatflow “%s”: its setup steps, then the query, as a report.", textutil.FirstNonEmpty(f.Name, f.ID))
	nf.Group, nf.Tags = f.Group, append([]string{}, f.Tags...)
	nf.Inputs, nf.Context, nf.Skills = f.Inputs, f.Context, f.Skills
	nf.Nodes = nil
	maxX, sumY := 0.0, 0.0
	for _, n := range f.Nodes {
		if setup[n.ID] {
			nf.Nodes = append(nf.Nodes, n)
			maxX, sumY = max(maxX, n.X), sumY+n.Y
		}
	}
	for _, e := range f.Edges {
		if setup[e.From] && setup[e.To] {
			nf.Edges = append(nf.Edges, e)
		}
	}
	y := sumY / float64(len(nf.Nodes))
	nf.Nodes = append(nf.Nodes,
		flow.Node{ID: "query", Type: "transform", Op: "sql", Title: "Query", Template: flowsql.ChatTables(strings.TrimSpace(r.Detail), steps), X: maxX + 240, Y: y},
		flow.Node{ID: "table", Type: "transform", Op: "json-md-table", Title: "Table", X: maxX + 480, Y: y},
		flow.Node{ID: "report", Type: "output", Format: "md", Title: "Report", Template: "# " + question + "\n\n{{steps.table}}\n",
			Actions: []flow.Action{{Type: "save", Path: "out/" + id + ".md"}, {Type: "show"}}, X: maxX + 720, Y: y})
	for _, s := range steps {
		nf.Edges = append(nf.Edges, flow.Edge{From: s, To: "query"})
	}
	nf.Edges = append(nf.Edges, flow.Edge{From: "query", To: "table"}, flow.Edge{From: "table", To: "report"})
	if _, err := h.SaveFlow(*nf); err != nil {
		return "", err
	}
	return id, nil
}

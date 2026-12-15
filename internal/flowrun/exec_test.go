package flowrun

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
)

// fakeApp is every service a Runner needs, with no app behind it: tools and
// the agent answer from maps, files are kept in memory, and every call is
// recorded. "secret" is the one secret value it knows.
type fakeApp struct {
	mu        sync.Mutex
	tools     map[string]string         // tool name -> output
	toolErr   map[string]bool           // tool name -> fails
	answers   map[string]string         // step id -> the agent's answer
	toolArgs  map[string]map[string]any // step id -> the arguments the agent builds
	calls     []string                  // "tool:<name>", "cmd:<step>", "ask:<step>", …
	args      map[string]map[string]any // tool name -> the arguments it ran with
	inputs    map[string]Input          // tool name -> what it got
	conns     map[string]string         // tool name -> the connector it ran with
	prompts   map[string]string         // step id -> the prompt the agent got
	events    []string
	saved     map[string]string // SaveOutput: path -> content
	copied    []string
	files     map[string]string // InputFile / OutputFile: step -> content
	finished  []string          // final status, reason
	askSecret error
	answerFn  func(step, prompt string) (string, error) // when set, answers instead of answers
}

func newFakeApp() *fakeApp {
	return &fakeApp{tools: map[string]string{}, toolErr: map[string]bool{}, answers: map[string]string{}, toolArgs: map[string]map[string]any{},
		args: map[string]map[string]any{}, inputs: map[string]Input{}, conns: map[string]string{}, prompts: map[string]string{},
		saved: map[string]string{}, files: map[string]string{}}
}

func (a *fakeApp) runner() *Runner {
	return &Runner{Tools: a, Agent: a, Secrets: a, Results: a, Pub: a, Reviewer: a}
}

func (a *fakeApp) call(s string) {
	a.mu.Lock()
	a.calls = append(a.calls, s)
	a.mu.Unlock()
}

// Publisher
func (a *fakeApp) Publish(r *Run, typ, summary string, data map[string]any) {
	r.Mu.Lock()
	r.Seq++
	r.Mu.Unlock()
	a.mu.Lock()
	a.events = append(a.events, typ+": "+summary)
	a.mu.Unlock()
}
func (a *fakeApp) State(r *Run) {}

// SecretResolver
func (a *fakeApp) PromptSecrets(ctx context.Context, r *Run) error { return a.askSecret }
func (a *fakeApp) Redact(s string) string                          { return strings.ReplaceAll(s, "secret", "***") }
func (a *fakeApp) RedactArgs(args map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range args {
		out[k] = a.Redact(fmt.Sprint(v))
	}
	return out
}
func (a *fakeApp) Env(f *flow.Flow, o FlowRunOptions) map[string]string {
	return map[string]string{"HOME_TEAM": "blue"}
}

// ResultsSink
func (a *fakeApp) InputFile(r *Run, step, text string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.files[step+"/input"] = text
	return "/run/" + step + "/input.txt"
}
func (a *fakeApp) OutputFile(r *Run, step, out string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.files[step+"/output"] = out
	return "/run/" + step + "/output.txt"
}
func (a *fakeApp) ItemFile(r *Run, step string, index int, out string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.files[fmt.Sprintf("%s/items/%d", step, index)] = out
}
func (a *fakeApp) SaveOutput(rel, content string) (string, error) {
	if strings.HasPrefix(rel, "..") {
		return "", errors.New("outside")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.saved[rel] = content
	return rel, nil
}
func (a *fakeApp) Copy(text string) (bool, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.copied = append(a.copied, text)
	return true, nil
}
func (a *fakeApp) Finish(r *Run, final, reason string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.finished = []string{final, reason}
}

// ToolRunner
func (a *fakeApp) Tool(ctx context.Context, r *Run, step, name, connector string, args map[string]any, timeout time.Duration, in Input) (string, error) {
	a.call("tool:" + name)
	if _, ok := ctx.Deadline(); !ok {
		return "", errors.New("no deadline")
	}
	if run, s := StepFrom(ctx); run != r.St.ID || s != step {
		return "", fmt.Errorf("context is for %s/%s", run, s)
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	a.args[name], a.inputs[name], a.conns[name] = maps.Clone(args), in, connector
	if a.toolErr[name] {
		return "partial", errors.New(name + " broke")
	}
	return a.tools[name], nil
}
func (a *fakeApp) Command(ctx context.Context, r *Run, step, command, stdin string) (string, error) {
	a.call("cmd:" + command)
	return strings.ToUpper(stdin), nil
}
func (a *fakeApp) SQL(ctx context.Context, f *flow.Flow, n *flow.Node, d flow.Data) (string, error) {
	a.call("sql:" + n.ID)
	return `[{"n":1}]`, nil
}

// AgentRunner
func (a *fakeApp) Ask(ctx context.Context, r *Run, step, prompt, model string) (string, store.Usage, error) {
	a.call("ask:" + step)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prompts[step] = prompt
	if a.answerFn != nil {
		ans, err := a.answerFn(step, prompt)
		return ans, store.Usage{ModelCalls: 1}, err
	}
	ans, ok := a.answers[step]
	if !ok {
		return "", store.Usage{ModelCalls: 1}, errors.New("no answer")
	}
	return ans, store.Usage{ModelCalls: 1, InputTokens: 10}, nil
}
func (a *fakeApp) StepPrompt(f *flow.Flow, n *flow.Node, d flow.Data, parents int) string {
	return flow.Render(n.Prompt, d) + "\n[in]" + d.Input
}
func (a *fakeApp) Suffix(f *flow.Flow, n *flow.Node, d flow.Data) string { return "\n[suffix]" }
func (a *fakeApp) Skills(f *flow.Flow) string                            { return "skills/a" }
func (a *fakeApp) ToolArgs(ctx context.Context, r *Run, n *flow.Node, request string, fixed map[string]any, d flow.Data) (map[string]any, string, store.Usage, error) {
	a.call("toolargs:" + n.ID + ":" + request)
	got := maps.Clone(a.toolArgs[n.ID])
	for k, v := range fixed { // the agent gets the fixed ones masked, and hands them back as it saw them
		got[k] = v
	}
	return got, "because", store.Usage{ModelCalls: 1}, nil
}
func (a *fakeApp) Decide(ctx context.Context, r *Run, n *flow.Node, d flow.Data, in string) ([]string, store.Usage, error) {
	a.call("decide:" + n.ID)
	return []string{"yes"}, store.Usage{ModelCalls: 1}, nil
}
func (a *fakeApp) Context(ctx context.Context, r *Run, n *flow.Node, d flow.Data, parents []string) (string, store.Usage, error) {
	a.call("context:" + n.ID)
	return "ctx", store.Usage{}, nil
}
func (a *fakeApp) Improve(ctx context.Context, r *Run, n *flow.Node, d flow.Data, parents int) (string, store.Usage, error) {
	a.call("improve:" + n.ID)
	if _, ok := ctx.Deadline(); ok {
		return "", store.Usage{}, errors.New("an Improve step times its own calls")
	}
	return "improved", store.Usage{}, nil
}

// Reviewer
func (a *fakeApp) Review(ctx context.Context, r *Run, n *flow.Node, d flow.Data, item, out string) (string, error) {
	a.call("review:" + n.ID)
	return out, nil
}

// exec runs f to its end with options o and returns the final state.
func exec(t *testing.T, a *fakeApp, f *flow.Flow, o FlowRunOptions) FlowRunState {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	r := &Run{Flow: f, Cancel: cancel, Decide: make(chan FlowDecision, 1), Done: make(chan struct{}), T0: time.Now()}
	r.St = FlowRunState{ID: "run1", FlowID: f.ID, Status: "running", Started: time.Now(), Options: o, Steps: StepStates(f), Outputs: []FlowOutputState{}}
	a.runner().Exec(ctx, r)
	select {
	case <-r.Done:
	default:
		t.Fatal("Exec returned without closing Done")
	}
	return r.Snapshot()
}

// line builds start -> nodes[0] -> nodes[1] -> …
func line(nodes ...flow.Node) *flow.Flow {
	f := flow.New("f", "F")
	prev := "start"
	for _, n := range nodes {
		f.Nodes = append(f.Nodes, n)
		f.Edges = append(f.Edges, flow.Edge{From: prev, To: n.ID})
		prev = n.ID
	}
	return f
}

func stepIn(st FlowRunState, id string) FlowStepState {
	for _, s := range st.Steps {
		if s.ID == id {
			return s
		}
	}
	return FlowStepState{}
}

func TestExecRunsEachStepTypeThroughItsService(t *testing.T) {
	a := newFakeApp()
	a.tools["fetch"] = "rows for secret team"
	a.answers["sum"] = "```json\n{\"total\": 3}\n```"
	f := line(
		flow.Node{ID: "up", Type: "transform", Op: "uppercase"},
		flow.Node{ID: "fetch", Type: "tool", Tool: "fetch", Args: map[string]string{"team": "{{inputs.team}}", "file": "$SPECWRIGHT_INPUT_FILE"}, Connector: "crm"},
		flow.Node{ID: "sum", Type: "ai", Prompt: "Total {{env.HOME_TEAM}}", OutputSchema: &flow.Schema{Type: "object"}},
		flow.Node{ID: "out", Type: "output", Format: "txt", Actions: []flow.Action{{Type: "save", Path: "out/{{inputs.team}}.txt"}, {Type: "clipboard"}, {Type: "show"}}},
	)
	st := exec(t, a, f, FlowRunOptions{Review: "none", Inputs: map[string]string{"team": "red"}})
	if st.Status != "done" || !slices.Equal(a.finished, []string{"done", ""}) {
		t.Fatalf("status %s %q, finished %v", st.Status, st.Error, a.finished)
	}
	if !slices.Equal(a.calls, []string{"tool:fetch", "ask:sum"}) {
		t.Fatalf("calls %v", a.calls)
	}
	// the tool: its arguments filled in, the input file named, the connector passed on
	if got := a.args["fetch"]; got["team"] != "red" || got["file"] != "/run/fetch/input.txt" {
		t.Fatalf("fetch args %v", got)
	}
	if in := a.inputs["fetch"]; in.File != "/run/fetch/input.txt" || !strings.Contains(in.Text, "TEAM") || a.conns["fetch"] != "crm" {
		t.Fatalf("fetch input %+v, connector %q", in, a.conns["fetch"])
	}
	// secrets are masked in a step's output before anything else sees it
	if s := stepIn(st, "fetch"); s.Output != "rows for *** team" || s.Status != "done" || s.Usage.ToolCalls != 1 {
		t.Fatalf("fetch: %+v", s)
	}
	if p := a.prompts["sum"]; !strings.HasPrefix(p, "Total blue") || !strings.Contains(p, "rows for *** team") {
		t.Fatalf("sum prompt %q", p)
	}
	// an AI step with an expected shape gives the JSON alone
	if s := stepIn(st, "sum"); s.Output != `{"total": 3}` || s.Usage.ModelCalls != 1 {
		t.Fatalf("sum: %+v", s)
	}
	if a.saved["out/red.txt"] != `{"total": 3}` || len(a.copied) != 1 {
		t.Fatalf("saved %v, copied %v", a.saved, a.copied)
	}
	if len(st.Outputs) != 1 || !st.Outputs[0].Show || !st.Outputs[0].Copied || !slices.Equal(st.Outputs[0].Saved, []string{"out/red.txt"}) {
		t.Fatalf("outputs %+v", st.Outputs)
	}
	if st.Usage.ToolCalls != 1 || st.Usage.ModelCalls != 1 || st.Usage.InputTokens != 10 {
		t.Fatalf("usage %+v", st.Usage)
	}
	if a.files["sum/output"] != `{"total": 3}` {
		t.Fatalf("files %v", a.files)
	}
}

func TestExecAFailedToolFailsTheRun(t *testing.T) {
	a := newFakeApp()
	a.toolErr["fetch"] = true
	f := line(flow.Node{ID: "fetch", Type: "tool", Tool: "fetch", Title: "Fetch"}, flow.Node{ID: "after", Type: "transform", Op: "trim"})
	st := exec(t, a, f, FlowRunOptions{Review: "none"})
	if st.Status != "failed" || st.Error != "Fetch failed: fetch broke" || a.finished[0] != "failed" {
		t.Fatalf("status %s %q, finished %v", st.Status, st.Error, a.finished)
	}
	if s := stepIn(st, "fetch"); s.Status != "failed" || s.Usage.ToolErrors != 1 || s.Output != "partial" {
		t.Fatalf("fetch: %+v", s)
	}
	if s := stepIn(st, "after"); s.Status != "skipped" {
		t.Fatalf("after: %+v", s)
	}
}

func TestExecToolStepDescribedInWords(t *testing.T) {
	a := newFakeApp()
	a.toolArgs["find"] = map[string]any{"q": "open bugs", "path": "{{input_file}}"}
	f := line(flow.Node{ID: "find", Type: "tool", Tool: "search", Instruction: "Find {{inputs.what}}", Args: map[string]string{"token": "{{inputs.token}}", "empty": ""}})
	st := exec(t, a, f, FlowRunOptions{Review: "none", Inputs: map[string]string{"what": "bugs"}, Secrets: map[string]string{"token": "secret"}})
	if st.Status != "done" {
		t.Fatalf("status %s %q", st.Status, st.Error)
	}
	if !slices.Equal(a.calls, []string{"toolargs:find:Find bugs", "tool:search"}) {
		t.Fatalf("calls %v", a.calls)
	}
	// the agent saw the secret masked; the tool gets the real value back,
	// and an empty fixed argument is left to the agent
	got := a.args["search"]
	if got["token"] != "secret" || got["q"] != "open bugs" || got["path"] != "/run/find/input.txt" {
		t.Fatalf("args %v", got)
	}
	if _, ok := got["empty"]; ok {
		t.Fatalf("args %v", got)
	}
	s := stepIn(st, "find")
	if s.Why != "because" || s.Args["token"] != "***" || s.Usage.ModelCalls != 1 || s.Usage.ToolCalls != 1 {
		t.Fatalf("find: %+v", s)
	}
}

func TestExecCommandSQLDecisionContextAndImprove(t *testing.T) {
	a := newFakeApp()
	f := flow.New("f", "F")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "cmd", Type: "transform", Op: "command", Expr: "tr a-z A-Z"},
		flow.Node{ID: "q", Type: "transform", Op: "sql", Template: "select 1"},
		flow.Node{ID: "pick", Type: "decision", Decide: "ai", Branches: []flow.Branch{{ID: "yes", Label: "Yes"}}},
		flow.Node{ID: "ctx", Type: "context"},
		flow.Node{ID: "no", Type: "transform", Op: "trim"},
	)
	f.Edges = []flow.Edge{{From: "start", To: "cmd"}, {From: "cmd", To: "q"}, {From: "q", To: "pick"},
		{From: "pick", To: "ctx", Branch: "yes"}, {From: "pick", To: "no", Branch: "else"}}
	st := exec(t, a, f, FlowRunOptions{Review: "none"})
	if st.Status != "done" {
		t.Fatalf("status %s %q", st.Status, st.Error)
	}
	if !slices.Equal(a.calls, []string{"cmd:tr a-z A-Z", "sql:q", "decide:pick", "context:ctx"}) {
		t.Fatalf("calls %v", a.calls)
	}
	if s := stepIn(st, "pick"); !slices.Equal(s.Branches, []string{"yes"}) || s.Path == "" {
		t.Fatalf("pick: %+v", s)
	}
	if s := stepIn(st, "no"); s.Status != "skipped" {
		t.Fatalf("no: %+v", s)
	}
}

func TestExecImproveStepHasNoStepTimeout(t *testing.T) {
	a := newFakeApp()
	st := exec(t, a, line(flow.Node{ID: "imp", Type: "improve"}), FlowRunOptions{Review: "none"})
	if !slices.Contains(a.calls, "improve:imp") {
		t.Fatalf("calls %v", a.calls)
	}
	if s := stepIn(st, "imp"); s.Status != "done" || s.Output != "improved" {
		t.Fatalf("imp: %+v (run %s %q)", s, st.Status, st.Error)
	}
}

func TestExecOncePerItem(t *testing.T) {
	a := newFakeApp()
	f := line(flow.Node{ID: "up", Type: "transform", Op: "template", Template: "<{{inputs.name}}>"})
	st := exec(t, a, f, FlowRunOptions{Review: "none", Repeat: 2, Inputs: map[string]string{"name": "a\n\nb\nc"},
		ForEach: &ForEach{Input: "name", Filter: "^[ab]$"}})
	if st.Status != "done" || st.Passes != 2 || st.Items != 2 || st.Pass != 2 || st.Item != 2 || st.ItemLabel != "b" {
		t.Fatalf("state %+v", st)
	}
	var passes []string
	for _, e := range a.events {
		if strings.HasPrefix(e, "flow.pass: ") {
			passes = append(passes, strings.TrimPrefix(e, "flow.pass: "))
		}
	}
	want := []string{"Run 1 of 2 · item 1 of 2: a", "Run 1 of 2 · item 2 of 2: b", "Run 2 of 2 · item 1 of 2: a", "Run 2 of 2 · item 2 of 2: b"}
	if !slices.Equal(passes, want) {
		t.Fatalf("passes %q", passes)
	}
	if s := stepIn(st, "up"); s.Output != "<b>" {
		t.Fatalf("up: %+v", s)
	}
}

func TestExecFailsBeforeItStarts(t *testing.T) {
	a := newFakeApp()
	a.askSecret = errors.New("no token given")
	st := exec(t, a, line(flow.Node{ID: "x", Type: "transform", Op: "trim"}), FlowRunOptions{})
	if st.Status != "failed" || st.Error != "no token given" {
		t.Fatalf("state %s %q", st.Status, st.Error)
	}
	a = newFakeApp()
	st = exec(t, a, line(flow.Node{ID: "x", Type: "transform", Op: "trim"}), FlowRunOptions{ForEach: &ForEach{Input: "list"}})
	if st.Status != "failed" || st.Error != "no items in list" {
		t.Fatalf("state %s %q", st.Status, st.Error)
	}
}

func TestExecStoppedWhileScheduled(t *testing.T) {
	a := newFakeApp()
	f := line(flow.Node{ID: "x", Type: "transform", Op: "trim"})
	r := &Run{Flow: f, Decide: make(chan FlowDecision, 1), Done: make(chan struct{}), T0: time.Now()}
	_, r.Cancel = context.WithCancel(context.Background())
	r.St = FlowRunState{ID: "run1", Status: "running", Started: time.Now(), Options: FlowRunOptions{StartAt: time.Now().Add(time.Hour)}, Steps: StepStates(f)}
	r.Decide <- FlowDecision{Action: "stop"}
	a.runner().Exec(context.Background(), r)
	if st := r.Snapshot(); st.Status != "stopped" || st.Error != "stopped before it started" || len(a.calls) != 0 {
		t.Fatalf("state %s %q, calls %v", st.Status, st.Error, a.calls)
	}
}

func TestOutputStepCollectsActionErrors(t *testing.T) {
	a := newFakeApp()
	a.toolErr["post"] = true
	f := line(flow.Node{ID: "out", Type: "output", Format: "txt", Template: "hello",
		Actions: []flow.Action{{Type: "save", Path: "../x"}, {Type: "tool", Tool: "post", Args: map[string]string{"body": "{{output}} $SPECWRIGHT_INPUT_FILE"}}}})
	st := exec(t, a, f, FlowRunOptions{Review: "none"})
	s := stepIn(st, "out")
	if s.Status != "failed" || s.Error != "outside; post: post broke" || s.Usage.ToolCalls != 1 || s.Usage.ToolErrors != 1 {
		t.Fatalf("out: %+v", s)
	}
	if got := a.args["post"]["body"]; got != "hello /run/out-out/input.txt" {
		t.Fatalf("post body %q", got)
	}
	if len(st.Outputs) != 1 || st.Outputs[0].Content != "hello" {
		t.Fatalf("outputs %+v", st.Outputs)
	}
}

func TestItems(t *testing.T) {
	str := func(ps []*string) []string {
		var out []string
		for _, p := range ps {
			out = append(out, *p)
		}
		return out
	}
	if got, _ := Items(FlowRunOptions{}); len(got) != 1 || got[0] != nil {
		t.Fatalf("no ForEach: %v", got)
	}
	got, err := Items(FlowRunOptions{Inputs: map[string]string{"l": `["a", {"b": 1}, 2]`}, ForEach: &ForEach{Input: "l", Split: "json", Max: 2}})
	if err != nil || !slices.Equal(str(got), []string{"a", `{"b":1}`}) {
		t.Fatalf("json: %q %v", str(got), err)
	}
	got, err = Items(FlowRunOptions{Inputs: map[string]string{"l": "name,n\nx,1\ny,2\n"}, ForEach: &ForEach{Input: "l", Split: "csv"}})
	if err != nil || len(got) != 2 || !strings.Contains(*got[1], `"y"`) {
		t.Fatalf("csv: %q %v", str(got), err)
	}
	if _, err := Items(FlowRunOptions{Inputs: map[string]string{"l": "not json"}, ForEach: &ForEach{Input: "l", Split: "json"}}); err == nil {
		t.Fatal("json: no error")
	}
	if _, err := Items(FlowRunOptions{Inputs: map[string]string{"l": "a"}, ForEach: &ForEach{Input: "l", Filter: "z"}}); err == nil || err.Error() != "no items in l match the filter" {
		t.Fatalf("filter: %v", err)
	}
}

func TestStepHelpers(t *testing.T) {
	if d := StepTimeout(FlowRunOptions{StepTimeoutSeconds: 5}, &flow.Node{Type: "tool", Tool: AskUserTool}); d != 25*time.Hour {
		t.Fatalf("ask_user: %v", d)
	}
	if d := StepTimeout(FlowRunOptions{StepTimeoutSeconds: 5}, &flow.Node{Type: "ai"}); d != 5*time.Second {
		t.Fatalf("set: %v", d)
	}
	if d := StepTimeout(FlowRunOptions{}, &flow.Node{Type: "tool", Instruction: "x"}); d != 10*time.Minute {
		t.Fatalf("described: %v", d)
	}
	if d := StepTimeout(FlowRunOptions{}, &flow.Node{Type: "merge"}); d != 2*time.Minute {
		t.Fatalf("default: %v", d)
	}
	if d := ToolRunTimeout(FlowRunOptions{}); d != 2*time.Minute {
		t.Fatalf("tool: %v", d)
	}
	if got := ExpandInputFile("cat ${SPECWRIGHT_INPUT_FILE} $SPECWRIGHT_INPUT_FILE", "/f"); got != "cat /f /f" {
		t.Fatalf("expand: %q", got)
	}
	if got := ExpandInputFile("$SPECWRIGHT_INPUT_FILE", ""); got != "$SPECWRIGHT_INPUT_FILE" {
		t.Fatalf("no file: %q", got)
	}
	for in, want := range map[string]string{"Here:\n```json\n[1]\n```": "[1]", `It is {"a":1}.`: `{"a":1}`, "no json": "no json"} {
		if got := JSONReply(in); got != want {
			t.Fatalf("JSONReply(%q) = %q", in, got)
		}
	}
	if got := PassLabel(1, 1, 2, 3, "x"); got != "Item 2 of 3: x" {
		t.Fatalf("label %q", got)
	}
	if got := FlowContext(&flow.Flow{Context: flow.Context{Text: " notes ", Files: []string{"a.md"}}}); got != "notes\n\nContext files (read them): a.md" {
		t.Fatalf("context %q", got)
	}
	ctx := WithStep(context.Background(), "r", "s")
	if r, s := StepFrom(ctx); r != "r" || s != "s" {
		t.Fatalf("StepFrom %q %q", r, s)
	}
	if r, _ := StepFrom(context.Background()); r != "" {
		t.Fatal("no step")
	}
}

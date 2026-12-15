package flowrun

// Executing a run: passes, items, one step and what each step type does.
// The calls out of a step (tools, commands, the agent, files, events) go
// through the Runner's services (services.go).

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"time"

	"workflowstudio/internal/flow"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
)

// Runner runs flows with the app's services. It is the walk's Host.
type Runner struct {
	Tools    ToolRunner
	Agent    AgentRunner
	Secrets  SecretResolver
	Results  ResultsSink
	Pub      Publisher
	Reviewer Reviewer
}

type stepCtxKey struct{}
type stepCtxVal struct{ run, step string }

// WithStep tags ctx with the run and step it works for.
func WithStep(ctx context.Context, run, step string) context.Context {
	return context.WithValue(ctx, stepCtxKey{}, stepCtxVal{run, step})
}

// StepFrom returns the run and step a context belongs to.
func StepFrom(ctx context.Context) (string, string) {
	if ctx == nil {
		return "", ""
	}
	if v, ok := ctx.Value(stepCtxKey{}).(stepCtxVal); ok {
		return v.run, v.step
	}
	return "", ""
}

// Exec runs fr to its end: it waits for a start time, asks for secrets,
// runs every pass and item, and then records the run (Results.Finish).
// It closes fr.Done when it returns.
func (x *Runner) Exec(ctx context.Context, fr *Run) {
	defer close(fr.Done)
	defer fr.Cancel()
	o := fr.St.Options
	final, reason := "done", ""
	defer func() {
		fr.Update(func(st *FlowRunState) {
			st.Status, st.Error, st.Ended, st.Review = final, reason, time.Now(), nil
			st.Usage.DurationMS = time.Since(st.Started).Milliseconds()
		})
		st := fr.Snapshot()
		x.Pub.Publish(fr, "run.usage", fmt.Sprintf("Usage: %d in · %d out · %d tools · %d AI calls", st.Usage.InputTokens, st.Usage.OutputTokens, st.Usage.ToolCalls, st.Usage.ModelCalls),
			map[string]any{"input_tokens": st.Usage.InputTokens, "output_tokens": st.Usage.OutputTokens, "cost_usd": st.Usage.CostUSD, "premium_requests": st.Usage.PremiumRequests, "tool_calls": st.Usage.ToolCalls})
		x.Pub.State(fr)
		x.Pub.Publish(fr, "run.end", "Flow "+final, map[string]any{"state": final, "reason": reason})
		x.Results.Finish(fr, final, reason)
	}()

	if !o.StartAt.IsZero() && time.Until(o.StartAt) > 0 {
		fr.Update(func(st *FlowRunState) { st.Status = "scheduled" })
		x.Pub.State(fr)
		x.Pub.Publish(fr, "flow.scheduled", "Starts at "+o.StartAt.Local().Format("15:04, Jan 2"), nil)
		select {
		case <-time.After(time.Until(o.StartAt)):
		case <-ctx.Done():
			final, reason = "stopped", "stopped before it started"
			return
		case d := <-fr.Decide:
			if d.Action == "stop" {
				final, reason = "stopped", "stopped before it started"
				return
			}
		}
		fr.Update(func(st *FlowRunState) { st.Status = "running" })
	}
	if err := x.Secrets.PromptSecrets(ctx, fr); err != nil {
		final, reason = "failed", err.Error()
		return
	}
	o = fr.St.Options

	items, err := Items(o)
	if err != nil {
		final, reason = "failed", err.Error()
		return
	}
	passes := max(1, min(o.Repeat, 50))
	fr.Update(func(st *FlowRunState) { st.Passes, st.Items = passes, len(items) })
	failed := false
	for pass := 1; pass <= passes; pass++ {
		for i, item := range items {
			inputs := o.Values()
			label := ""
			if item != nil {
				inputs[o.ForEach.Input] = *item
				label = strings.TrimSpace(*item)
				if len(label) > 60 {
					label = label[:60] + "…"
				}
			}
			fr.Update(func(st *FlowRunState) {
				st.Pass, st.Item, st.ItemLabel, st.Status = pass, i+1, label, "running"
				st.Steps = StepStates(fr.Flow)
			})
			if passes > 1 || len(items) > 1 {
				x.Pub.Publish(fr, "flow.pass", PassLabel(pass, passes, i+1, len(items), label), nil)
			}
			x.Pub.State(fr)
			err := x.pass(ctx, fr, inputs, label)
			if errors.Is(err, ErrStopped) {
				final, reason = "stopped", "stopped by you"
				return
			}
			if ctx.Err() != nil {
				fr.Mu.Lock()
				costStop := fr.CostStop
				fr.Mu.Unlock()
				if costStop != "" {
					final, reason = "failed", costStop
				} else if errors.Is(ctx.Err(), context.DeadlineExceeded) {
					final, reason = "failed", fmt.Sprintf("the run took longer than %d minutes", o.TimeoutMinutes)
				} else {
					final, reason = "stopped", "stopped by you"
				}
				return
			}
			if err != nil {
				failed = true
				reason = err.Error()
			}
		}
	}
	if failed {
		final = "failed"
	}
}

// PassLabel names one pass and item of a run ("Run 2 of 3 · item 1 of 4: x").
func PassLabel(pass, passes, item, items int, label string) string {
	var parts []string
	if passes > 1 {
		parts = append(parts, fmt.Sprintf("run %d of %d", pass, passes))
	}
	if items > 1 {
		parts = append(parts, fmt.Sprintf("item %d of %d", item, items))
	}
	s := strings.Join(parts, " · ")
	if label != "" {
		s += ": " + label
	}
	return strings.ToUpper(s[:1]) + s[1:]
}

// Items expands "run once per item"; one nil item means a single run.
func Items(o FlowRunOptions) ([]*string, error) {
	fe := o.ForEach
	if fe == nil || fe.Input == "" {
		return []*string{nil}, nil
	}
	src := o.Inputs[fe.Input]
	var raw []string
	switch fe.Split {
	case "json":
		var arr []any
		if err := json.Unmarshal([]byte(strings.TrimSpace(src)), &arr); err != nil {
			return nil, fmt.Errorf("%s is not a JSON array: %v", fe.Input, err)
		}
		for _, v := range arr {
			if s, ok := v.(string); ok {
				raw = append(raw, s)
			} else {
				b, _ := json.Marshal(v)
				raw = append(raw, string(b))
			}
		}
	case "csv":
		rows, err := flow.Transform(flow.Node{Op: "csv-to-json"}, src, flow.Data{})
		if err != nil {
			return nil, err
		}
		var arr []map[string]any
		_ = json.Unmarshal([]byte(rows), &arr)
		for _, r := range arr {
			b, _ := json.Marshal(r)
			raw = append(raw, string(b))
		}
	default:
		for _, l := range strings.Split(src, "\n") {
			if strings.TrimSpace(l) != "" {
				raw = append(raw, strings.TrimRight(l, "\r"))
			}
		}
	}
	var re *regexp.Regexp
	if fe.Filter != "" {
		re = regexp.MustCompile(fe.Filter)
	}
	limit := fe.Max
	if limit <= 0 {
		limit = 100
	}
	var out []*string
	for i := range raw {
		if re != nil && !re.MatchString(raw[i]) {
			continue
		}
		out = append(out, &raw[i])
		if len(out) == limit {
			break
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("no items in %s%s", fe.Input, map[bool]string{true: " match the filter", false: ""}[re != nil])
	}
	return out, nil
}

// pass runs the flow's steps once with inputs.
func (x *Runner) pass(ctx context.Context, fr *Run, inputs map[string]string, item string) error {
	f := fr.Flow
	order, err := f.Order()
	if err != nil {
		return err
	}
	li, _ := f.Loops()
	d := flow.Data{Inputs: inputs, Steps: map[string]string{}, Context: FlowContext(f), Skills: x.Agent.Skills(f), Flow: f.Name,
		Files: map[string]string{}, Branches: map[string][]string{}, Env: x.Secrets.Env(f, fr.St.Options), Secrets: fr.RefSecrets}
	stopped := false
	return Walk(ctx, x, fr, order, li, &d, map[string]string{}, item, &stopped)
}

// FlowContext is {{context}}: the flow's context text and files.
func FlowContext(f *flow.Flow) string {
	var b strings.Builder
	b.WriteString(strings.TrimSpace(f.Context.Text))
	if len(f.Context.Files) > 0 {
		b.WriteString("\n\nContext files (read them): ")
		b.WriteString(strings.Join(f.Context.Files, ", "))
	}
	return strings.TrimSpace(b.String())
}

// --- Host ------------------------------------------------------------------------

// RunStep runs one step and records its state.
func (x *Runner) RunStep(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, item string) (string, error) {
	start := time.Now()
	fr.Update(func(st *FlowRunState) {
		s := fr.Step(n.ID)
		s.Status, s.Started, s.Error, s.Attempts = "running", start, "", s.Attempts+1
		if d.ItemCount > 0 {
			s.Iteration, s.Iterations = d.ItemIndex, d.ItemCount
		}
	})
	x.Pub.State(fr)
	x.Pub.Publish(fr, "flow.step", "Running "+textutil.FirstNonEmpty(n.Title, n.ID), map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": "running"})
	out, u, err := x.execStep(ctx, fr, n, d, item)
	// secret values never travel on: not to AI steps, files, outputs or the screen
	out = x.Secrets.Redact(out)
	if err != nil {
		err = errors.New(x.Secrets.Redact(err.Error()))
	}
	fr.Update(func(st *FlowRunState) {
		s := fr.Step(n.ID)
		s.Ended, s.DurationMS = time.Now(), time.Since(start).Milliseconds()
		s.Usage.Add(u)
		st.Usage.Add(u)
		if err != nil {
			s.Status, s.Error = "failed", err.Error()
		} else {
			s.Status = "done"
		}
		s.Output, s.Truncated = Clip(out)
	})
	summary := textutil.FirstNonEmpty(n.Title, n.ID) + " done"
	if err != nil {
		summary = textutil.FirstNonEmpty(n.Title, n.ID) + " failed: " + err.Error()
	}
	x.Pub.Publish(fr, "flow.step", summary, map[string]any{"_step": n.ID, "node": n.ID, "kind": n.Type, "status": map[bool]string{true: "failed", false: "done"}[err != nil], "duration_ms": time.Since(start).Milliseconds()})
	x.Pub.State(fr)
	x.checkCost(fr) // costlimit.go
	return out, err
}

func (x *Runner) Review(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, item, out string) (string, error) {
	return x.Reviewer.Review(ctx, fr, n, d, item, out)
}

func (x *Runner) State(fr *Run) { x.Pub.State(fr) }

func (x *Runner) Publish(fr *Run, typ, summary string, data map[string]any) {
	x.Pub.Publish(fr, typ, summary, data)
}

func (x *Runner) OutputFile(fr *Run, step, out string) string {
	return x.Results.OutputFile(fr, step, out)
}

func (x *Runner) ItemFile(fr *Run, step string, index int, out string) {
	x.Results.ItemFile(fr, step, index, out)
}

func (x *Runner) Redact(s string) string { return x.Secrets.Redact(s) }

// --- one step ----------------------------------------------------------------------

func (x *Runner) execStep(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, item string) (string, store.Usage, error) {
	var u store.Usage
	ctx = WithStep(ctx, fr.St.ID, n.ID)
	// An Improve step times its AI calls and tool runs one by one (and may
	// wait for you); a PerItem AI step times each batch.
	if n.Type != "improve" && !(n.Type == "ai" && n.PerItem) {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, StepTimeout(fr.St.Options, n))
		defer cancel()
	}
	f := fr.Flow
	parents := f.Parents(n.ID)
	if d.Live != nil { // only the steps on the path taken
		parents = d.Live
	}
	in := ""
	for i, p := range parents {
		if i > 0 {
			in += "\n\n"
		}
		in += d.Steps[p]
	}
	d.Input = in
	switch n.Type {
	case "start":
		b, _ := json.MarshalIndent(f.MaskSecrets(d.Inputs), "", "  ") // secrets: through {{inputs.name}} only
		return string(b), u, nil
	case "tool":
		return x.toolStep(ctx, fr, n, d, len(parents) > 0)
	case "improve":
		return x.Agent.Improve(ctx, fr, n, d, len(parents))
	case "context":
		return x.Agent.Context(ctx, fr, n, d, parents)
	case "ai":
		if n.PerItem {
			return x.perItemStep(ctx, fr, n, d, len(parents))
		}
		out, u, err := x.Agent.Ask(ctx, fr, n.ID, x.Agent.StepPrompt(f, n, d, len(parents)), textutil.FirstNonEmpty(n.Model, fr.St.Options.Model))
		if err == nil && n.OutputSchema != nil {
			out = JSONReply(out)
		}
		return out, u, err
	case "gather":
		fr.Mu.Lock()
		res := fr.Gathered[n.ID]
		fr.Mu.Unlock()
		out, err := flow.Gather(*n, res, d)
		return out, u, err
	case "loop":
		return "", u, errors.New("a loop runs through runLoop")
	case "merge":
		titles := map[string]string{}
		for _, p := range parents {
			if pn := f.Node(p); pn != nil && pn.Title != "" {
				titles[p] = pn.Title
			}
		}
		out, err := flow.Merge(*n, parents, d, titles)
		return out, u, err
	case "decision", "filter", "aggregate":
		if n.Source != "" {
			in = flow.Render(n.Source, d)
			d.Input = in
		}
		switch n.Type {
		case "filter":
			out, err := flow.FilterRows(*n, in, d)
			return out, u, err
		case "aggregate":
			out, err := flow.Aggregate(*n, in, d)
			return out, u, err
		}
		var bs []string
		var err error
		if flow.AIDecides(*n) { // the AI chooses the path
			var au store.Usage
			bs, au, err = x.Agent.Decide(ctx, fr, n, d, in)
			u.Add(au)
		} else {
			bs, err = flow.Decide(*n, in, d)
		}
		if err != nil {
			return "", u, err
		}
		var labels []string
		for _, b := range bs {
			labels = append(labels, flow.BranchLabel(*n, b))
		}
		fr.Update(func(st *FlowRunState) { s := fr.Step(n.ID); s.Branches, s.Path = bs, strings.Join(labels, ", ") })
		x.Pub.Publish(fr, "flow.decision", textutil.FirstNonEmpty(n.Title, n.ID)+" → "+strings.Join(labels, ", "), map[string]any{"_step": n.ID, "branches": bs})
		return in, u, nil // the data passes on along the path taken
	case "transform":
		if n.Source != "" {
			in = flow.Render(n.Source, d)
			d.Input = in
		}
		switch n.Op {
		case "ai":
			instr := flow.Render(n.Template, d)
			prompt := instr + "\n\nData:\n```\n" + in + "\n```\n\nReturn only the transformed data, with no explanation and no code fences." + x.Agent.Suffix(f, n, d)
			return x.Agent.Ask(ctx, fr, n.ID, prompt, fr.St.Options.Model)
		case "sql": // over the steps before it
			out, err := x.Tools.SQL(ctx, f, n, d)
			return out, u, err
		case "command":
			// the approved command, its values quoted so none can change it (flow/shell.go)
			cmdText, err := flow.RenderShell(n.Expr, d, runtime.GOOS == "windows")
			if err != nil {
				return "", u, err
			}
			out, err := x.Tools.Command(ctx, fr, n.ID, cmdText, in)
			return out, u, err
		}
		out, err := flow.Transform(*n, in, d)
		return out, u, err
	case "output":
		return x.outputStep(ctx, fr, n, d, item, in)
	}
	return "", u, fmt.Errorf("unknown step type %q", n.Type)
}

// outputStep converts the step's content to its format and carries out
// its actions: save, call a tool, copy, show.
func (x *Runner) outputStep(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, item, in string) (string, store.Usage, error) {
	var u store.Usage
	content := in
	if strings.TrimSpace(n.Template) != "" {
		content = flow.Render(n.Template, d)
	}
	conv, err := flow.Convert(x.Secrets.Redact(content), n.Format)
	if err != nil {
		return "", u, err
	}
	o := FlowOutputState{Node: n.ID, Title: textutil.FirstNonEmpty(n.Title, n.ID), Format: n.Format, Item: item}
	o.Content, _ = Clip(conv)
	d.Output = conv
	for _, a := range n.Actions {
		switch a.Type {
		case "save":
			p, err := x.Results.SaveOutput(flow.Render(a.Path, d), conv)
			if err != nil {
				o.Errors = append(o.Errors, err.Error())
			} else {
				o.Saved = append(o.Saved, p)
				x.Pub.Publish(fr, "fs.write", "Saved "+p, map[string]any{"_step": n.ID, "path": p})
			}
		case "tool":
			od := d
			if p := x.Results.InputFile(fr, n.ID+"-out", conv); p != "" {
				od.InputFile = p
			}
			args := map[string]any{}
			for k, v := range a.Args {
				args[k] = ExpandInputFile(flow.Render(v, od), od.InputFile)
			}
			_, err := x.Tools.Tool(ctx, fr, n.ID, a.Tool, "", args, StepTimeout(fr.St.Options, n), Input{conv, od.InputFile})
			u.ToolCalls++
			if err != nil {
				u.ToolErrors++
				o.Errors = append(o.Errors, a.Tool+": "+err.Error())
			} else {
				o.Tools = append(o.Tools, a.Tool)
			}
		case "clipboard":
			if copied, err := x.Results.Copy(conv); err != nil {
				o.Errors = append(o.Errors, "copy: "+err.Error())
			} else if copied {
				o.Copied = true
			}
		case "show":
			o.Show = true
		}
	}
	fr.Update(func(st *FlowRunState) { st.Outputs = append(st.Outputs, o) })
	x.Pub.Publish(fr, "flow.output", fmt.Sprintf("%s (%s)", o.Title, strings.ToUpper(n.Format)), map[string]any{"_step": n.ID, "node": n.ID, "format": n.Format, "saved": o.Saved})
	if len(o.Errors) > 0 {
		return conv, u, errors.New(strings.Join(o.Errors, "; "))
	}
	return conv, u, nil
}

// toolStep runs a tool step: its arguments from the templates, or built by
// the agent from the step's description; piped: steps are connected into it.
func (x *Runner) toolStep(ctx context.Context, fr *Run, n *flow.Node, d flow.Data, piped bool) (string, store.Usage, error) {
	var u store.Usage
	// the previous steps' output as a file, for {{input_file}} and
	// $SPECWRIGHT_INPUT_FILE; written even when they printed nothing, so
	// the path always names a real file
	if piped {
		if p := x.Results.InputFile(fr, ItemKey(n.ID, d), d.Input); p != "" {
			d.InputFile = p
		}
	}
	args := map[string]any{}
	for k, v := range n.Args {
		if r := ExpandInputFile(flow.Render(v, d), d.InputFile); strings.TrimSpace(r) != "" || strings.TrimSpace(n.Instruction) == "" {
			args[k] = r
		}
	}
	why := ""
	if req := strings.TrimSpace(flow.Render(n.Instruction, d)); req != "" {
		// described in words: the agent investigates and builds the rest
		actx, acancel := context.WithTimeout(ctx, 10*time.Minute)
		// the agent sees secrets masked; the fixed values that hold one go
		// back in after it answers
		got, w, au, err := x.Agent.ToolArgs(actx, fr, n, x.Secrets.Redact(req), x.Secrets.RedactArgs(args), d)
		acancel()
		u.Add(au)
		if err != nil {
			return "", u, err
		}
		for k, v := range got { // the agent may refer to the file as {{input_file}}
			if s, ok := v.(string); ok {
				got[k] = ExpandInputFile(flow.Render(s, d), d.InputFile)
			}
		}
		for k, v := range args {
			if s, ok := v.(string); ok && x.Secrets.Redact(s) != s {
				got[k] = v
			}
		}
		args, why = got, w
	}
	out, err := x.RunToolArgs(ctx, fr, n, args, why, d)
	u.ToolCalls++
	if err != nil {
		u.ToolErrors++
	}
	return out, u, err
}

// RunToolArgs runs a tool step's tool with args (secrets in place) and
// records them, masked, in the step's state; the values themselves are kept
// in memory for an Improve step that runs the tool again.
func (x *Runner) RunToolArgs(ctx context.Context, fr *Run, n *flow.Node, args map[string]any, why string, d flow.Data) (string, error) {
	shown := x.Secrets.RedactArgs(args) // the step as recorded: secrets masked
	fr.Update(func(st *FlowRunState) { s := fr.Step(n.ID); s.Args, s.Why = shown, why })
	fr.Mu.Lock()
	if fr.ToolArgs == nil {
		fr.ToolArgs = map[string]map[string]any{}
	}
	fr.ToolArgs[n.ID] = args
	fr.Mu.Unlock()
	run := ToolRunTimeout(fr.St.Options)
	if n.Tool == WaitUntilTool {
		run = max(run, waitUntilTimeout(n))
	}
	return x.Tools.Tool(ctx, fr, n.ID, n.Tool, n.Connector, args, run, Input{d.Input, d.InputFile})
}

// AskUserTool and HumanTaskTool are the built-in tools that wait for a
// person (each with its own timeout).
const (
	AskUserTool   = "builtin:ask_user"
	HumanTaskTool = "builtin:human_task"
	WaitUntilTool = "builtin:wait_until" // waits up to its own timeout_seconds
)

// waitUntilTimeout is how long a wait_until step may take: its own
// timeout_seconds (default 300) and a minute to spare.
func waitUntilTimeout(n *flow.Node) time.Duration {
	secs := 300
	if v, err := strconv.Atoi(strings.TrimSpace(n.Args["timeout_seconds"])); err == nil && v > 0 {
		secs = min(v, 3600)
	}
	return time.Duration(secs)*time.Second + time.Minute
}

// StepTimeout is how long step n may run.
func StepTimeout(o FlowRunOptions, n *flow.Node) time.Duration {
	if n.Type == "tool" && n.Tool == AskUserTool {
		return 25 * time.Hour // a person's time: ask_user has its own timeout_seconds (at most a day)
	}
	if n.Type == "tool" && n.Tool == HumanTaskTool {
		return 8 * 24 * time.Hour // a human task has its own timeout_minutes (at most 7 days)
	}
	if n.Type == "tool" && n.Tool == WaitUntilTool {
		return max(waitUntilTimeout(n), time.Duration(o.StepTimeoutSeconds)*time.Second)
	}
	if o.StepTimeoutSeconds > 0 {
		return time.Duration(o.StepTimeoutSeconds) * time.Second
	}
	if n.Type == "ai" || (n.Type == "transform" && n.Op == "ai") || (n.Type == "tool" && strings.TrimSpace(n.Instruction) != "") {
		return 10 * time.Minute // includes the agent's investigation
	}
	return 2 * time.Minute
}

// ToolRunTimeout is how long the tool itself may run.
func ToolRunTimeout(o FlowRunOptions) time.Duration {
	if o.StepTimeoutSeconds > 0 {
		return time.Duration(o.StepTimeoutSeconds) * time.Second
	}
	return 2 * time.Minute
}

var inputFileVar = regexp.MustCompile(`\$\{?SPECWRIGHT_INPUT_FILE\}?`)

// ExpandInputFile replaces a literal $SPECWRIGHT_INPUT_FILE typed into a
// field with the file's path: tools run without a shell, so nothing else
// would expand it.
func ExpandInputFile(s, path string) string {
	if path == "" || !strings.Contains(s, "SPECWRIGHT_INPUT_FILE") {
		return s
	}
	return inputFileVar.ReplaceAllLiteralString(s, path)
}

// JSONReply takes the JSON out of an AI reply that was asked for JSON
// only: without code fences or text around it, when the JSON is there.
func JSONReply(s string) string {
	t := strings.TrimSpace(s)
	if i := strings.Index(t, "```"); i >= 0 {
		rest := t[i+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:]
		}
		if j := strings.Index(rest, "```"); j >= 0 {
			t = strings.TrimSpace(rest[:j])
		}
	}
	if json.Valid([]byte(t)) {
		return t
	}
	for _, open := range []string{"{", "["} { // JSON with text around it
		i := strings.Index(t, open)
		j := strings.LastIndex(t, map[string]string{"{": "}", "[": "]"}[open])
		if i >= 0 && j > i && json.Valid([]byte(t[i:j+1])) {
			return t[i : j+1]
		}
	}
	return s
}

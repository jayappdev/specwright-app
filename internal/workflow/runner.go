package workflow

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"workflowstudio/internal/agent"
	"workflowstudio/internal/apphome"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/loop"
	"workflowstudio/internal/session"
	"workflowstudio/internal/store"
	"workflowstudio/internal/watch"
)

// Runner executes workflow steps. One step runs at a time per runner.
type Runner struct {
	Bus       *bus.Bus
	Store     *store.Store
	Agents    *agent.Registry
	Workspace string
	// MCPConfig, if set, returns a path to an MCP config for the run plus a
	// cleanup func. The bool says whether to offer project/admin tools
	// (extension_managed); Workflow Studio's built-in tools are always attached.
	// token, when set, is a bridge token of the run's own
	// (StartOptions.Scope), so its tool calls say which run they come from;
	// listTools are listed in full beside the core tools
	// (StartOptions.ListTools).
	MCPConfig func(extensions bool, token string, listTools []string) (string, func(), error)
	// Env returns extra child environment (session token, bridge address).
	Env func() []string
	// OnStatus is called whenever a step's status changes.
	OnStatus func(stepID, status, runID string)
	// LoopConfig tunes loop detection.
	LoopConfig loop.Config
	// Flush is called when the agent finishes, so file changes it made just
	// before exiting are attributed to this run (the watcher polls).
	Flush func()
	// ToolsReached says whether an agent reached Workflow Studio's tools since a
	// time (the bridge's last contact): a run that never did gets a
	// tools.unreachable event, as its CLI did not load the MCP server.
	ToolsReached func(since time.Time) bool
	// AskPermission, AutoAllow and AskUser let an interactive run's agent
	// put its permission questions and questions to the person in the app
	// (Copilot hosted through its SDK; see agent.Request).
	AskPermission func(ctx context.Context, agentID, tool string, input map[string]any) (bool, string)
	AutoAllow     func(dirs []string) func(tool string, input map[string]any) bool
	AskUser       func(ctx context.Context, question string, choices []string, freeform bool) (string, bool, error)

	mu     sync.Mutex
	active *Run            // the run started last
	live   map[string]*Run // every run not yet ended, by id
}

// Run is a live step run.
type Run struct {
	Session *session.Session
	cancel  context.CancelFunc
	mu      sync.Mutex
	seq     int
	usage   store.Usage
	model   string
	started time.Time
	files   map[string]string
	runner  *Runner
	done    chan struct{}
	// parallel: started with others of its kind (StartOptions.Parallel);
	// Key: the caller's name for it (StartOptions.Key)
	parallel bool
	Key      string
	// lateOver: a budget the agent's totals went over when they came in
	// after it had finished (Copilot reports usage only at the end)
	lateOver string
	// steering: the agent's current turn (stopped to take instructions),
	// the conversation it runs in, whether that can be continued, and the
	// instructions not yet given to it
	stopTurn  context.CancelCauseFunc
	convo     string
	resumable bool
	steer     []string
}

// Usage returns a copy of the run's usage so far.
func (r *Run) Usage() store.Usage { r.mu.Lock(); defer r.mu.Unlock(); return r.usage }

// AddUsage adds usage from outside the agent's own stream, e.g. the AI a
// tool the agent called used itself.
func (r *Run) AddUsage(u store.Usage) { r.mu.Lock(); r.usage.Add(u); r.mu.Unlock() }

// Done is closed when the run reaches a terminal state.
func (r *Run) Done() <-chan struct{} { return r.done }

// Cancel stops the run.
func (r *Run) Cancel() { r.cancel() }

// ErrNotSteerable: the run is not at a point where it takes instructions.
var ErrNotSteerable = errors.New("the step is not running: instructions can be given only while the agent works (use Request changes at its gate)")

// Steer gives the agent an instruction while it works: its current turn
// stops and the same conversation goes on with the instruction, so it keeps
// what it has done and read. Instructions sent close together go as one.
func (r *Run) Steer(text string) error {
	text = strings.TrimSpace(text)
	if text == "" {
		return errors.New("write the instruction first")
	}
	if r.Session.State() != session.Running {
		return ErrNotSteerable
	}
	r.mu.Lock()
	r.steer = append(r.steer, text)
	stop := r.stopTurn
	r.mu.Unlock()
	if stop != nil {
		stop(stopCause{"steer", text})
	}
	return nil
}

// takeSteer returns and clears the instructions waiting
func (r *Run) takeSteer() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	s := r.steer
	r.steer = nil
	return s
}

// steerPrompt: the instructions, for the conversation that goes on (or, when
// the agent cannot continue it, with the step's prompt again)
func steerPrompt(msgs []string, resumed bool, original string) string {
	var b strings.Builder
	b.WriteString("The person running this step sent ")
	if len(msgs) == 1 {
		b.WriteString("an instruction")
	} else {
		b.WriteString("instructions")
	}
	b.WriteString(" while you were working. Follow ")
	if len(msgs) == 1 {
		b.WriteString("it")
	} else {
		b.WriteString("them, in order")
	}
	b.WriteString(", then carry on with the step from where you were: your work so far is in the files.\n\n")
	for _, m := range msgs {
		b.WriteString("> " + strings.ReplaceAll(m, "\n", "\n> ") + "\n\n")
	}
	if !resumed {
		b.WriteString("The step you were working on:\n\n" + original)
	}
	return strings.TrimSpace(b.String())
}

// Active returns the live run, if any.
// With parallel runs going, it is the latest one started that has not
// ended.
func (rn *Runner) Active() *Run {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	if rn.active == nil || !rn.active.Session.State().Terminal() {
		return rn.active
	}
	var best *Run
	for _, r := range rn.live {
		if !r.Session.State().Terminal() && (best == nil || r.started.After(best.started)) {
			best = r
		}
	}
	if best != nil {
		return best
	}
	return rn.active
}

// StartOptions configure one step run.
type StartOptions struct {
	Agent  string
	Model  string
	Prompt string // composed prompt (Compose)
	// Recompose rebuilds the prompt with reviewer feedback for "request changes".
	Recompose func(feedback string) string
	Budget    Budget
	Retries   int
	Gate      bool
	NoTools   bool // do not offer the extension_managed MCP tool
	// Bare: a run that only reads its prompt and answers (the app's own
	// background work, e.g. condensing a document): no Workflow Studio tools
	// listed (their descriptions cost tokens every call), and read-only, as
	// an agent given no tools may otherwise use all of its own
	Bare bool
	// Ledger and LedgerStep, when set, are what the AI ledger (Metrics)
	// records the run as, in place of its workflow and step; Job names the
	// background job the run is one request of, so History shows the job
	// as one entry
	Ledger, LedgerStep, Job string
	// Title and Ask describe the run in history ("Specify", or the user's
	// playground prompt); Parents are earlier runs it continues from.
	Title   string
	Ask     string
	Parents []string
	// Dir is the agent's working directory when it is not the workspace
	// (a Spec Kit project folder inside it); AddDirs are opened to it too.
	Dir     string
	AddDirs []string
	// ReadDirs: folders it may read but not change (agent.Request.ReadDirs)
	ReadDirs []string
	// Interactive: a person answers permission questions in the app while
	// it runs (the Playground); see agent.Request.Interactive.
	Interactive bool
	// Parallel: the run may go alongside other parallel runs (a Spec
	// workflow step's open [P] items); a run that is not waits for all.
	// Scope is the bridge token its tools use (Bridge.NewScope), Key the
	// caller's name for it (Lookup, ByKey).
	Parallel bool
	Scope    string
	Key      string
	// ListTools are Workflow Studio tools listed to the agent in full beside
	// the core ones (extension.CoreTools): a Spec step's spec_index and
	// spec_report. The others it finds with find_tools.
	ListTools []string
	// Wrap, when set, stands in front of the agent: the app's own work
	// first (Verify slice runs the build and the tests itself), the agent
	// only when it is needed
	Wrap func(agent.Driver) agent.Driver
}

// NewRunID returns a unique, sortable run id: the local date and time the
// run started, then a random (version 4) UUID, e.g.
// 20261110-142233-3f2a8c1e-7b3d-4a60-9c1e-0b9d2f5e8a71.
func NewRunID() string {
	return time.Now().Format("20060102-150405") + "-" + NewUUID()
}

// NewUUID returns a random version 4 UUID.
func NewUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40 // version 4
	b[8] = b[8]&0x3f | 0x80 // RFC 4122 variant
	h := hex.EncodeToString(b)
	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:32]
}

// Start launches step (by id) of workflow wfID asynchronously.
func (rn *Runner) Start(ctx context.Context, wfID, stepID string, o StartOptions) (*Run, error) {
	drv, err := rn.Agents.Get(o.Agent)
	if err != nil {
		return nil, err
	}
	if o.Wrap != nil {
		drv = o.Wrap(drv)
	}
	rn.mu.Lock()
	for _, r := range rn.live {
		if !r.Session.State().Terminal() && !(o.Parallel && r.parallel && r.Session.Step == stepID) {
			rn.mu.Unlock()
			return nil, errors.New("another step is still running or waiting for approval")
		}
	}
	ctx, cancel := context.WithCancel(ctx)
	id := NewRunID()
	run := &Run{Session: session.New(id, wfID, stepID, o.Agent), cancel: cancel, started: time.Now(), files: map[string]string{}, runner: rn, done: make(chan struct{}),
		parallel: o.Parallel, Key: o.Key}
	rn.active = run
	if rn.live == nil {
		rn.live = map[string]*Run{}
	}
	rn.live[id] = run
	rn.mu.Unlock()

	sess := run.Session
	meta := func() store.Run {
		u := run.Usage()
		u.DurationMS = time.Since(run.started).Milliseconds()
		kind := "workflow"
		if wfID == "playground" {
			kind = "playground"
		}
		r := store.Run{ID: id, Workspace: rn.Workspace, Workflow: wfID, Step: stepID, Agent: o.Agent, Model: run.model, State: string(sess.State()), Reason: sess.Reason(), Started: run.started, Usage: u, Events: run.seq,
			Kind: kind, Title: o.Title, Ask: o.Ask, Parents: o.Parents, Job: o.Job}
		if sess.State().Terminal() {
			r.Ended = time.Now()
		}
		return r
	}
	sess.OnChange(func(t session.Transition) {
		_ = rn.Store.SaveRun(meta())
		if rn.OnStatus != nil {
			rn.OnStatus(stepID, string(t.To), id)
		}
	})
	go func() {
		rn.execute(ctx, run, drv, wfID, stepID, o, meta)
		rn.mu.Lock()
		delete(rn.live, id)
		rn.mu.Unlock()
	}()
	return run, nil
}

// Lookup is a live run by id (nil when it has ended).
func (rn *Runner) Lookup(id string) *Run {
	rn.mu.Lock()
	defer rn.mu.Unlock()
	return rn.live[id]
}

// ByKey is the live run a caller named key (StartOptions.Key).
func (rn *Runner) ByKey(key string) *Run {
	if key == "" {
		return nil
	}
	rn.mu.Lock()
	defer rn.mu.Unlock()
	for _, r := range rn.live {
		if r.Key == key {
			return r
		}
	}
	return nil
}

// Emit sends an event of run (a tool's result during the run, say) with the
// run's next sequence number, and records it, as the run's own events are.
func (rn *Runner) Emit(run *Run, typ, summary string, data map[string]any) bus.Event {
	return rn.publish(run, typ, summary, data)
}

// publish sends an event for run through the bus and records it.
func (rn *Runner) publish(run *Run, typ, summary string, data map[string]any) bus.Event {
	run.mu.Lock()
	run.seq++
	seq := run.seq
	run.mu.Unlock()
	if data == nil {
		data = map[string]any{}
	}
	data["dt"] = time.Since(run.started).Milliseconds()
	e := rn.Bus.Publish(bus.Event{Seq: seq, RunID: run.Session.ID, Step: run.Session.Step, Type: typ, Summary: summary, Data: data})
	_ = rn.Store.Append(e)
	return e
}

type stopCause struct{ kind, msg string }

func (c stopCause) Error() string { return c.msg }

func (rn *Runner) execute(ctx context.Context, run *Run, drv agent.Driver, wfID, stepID string, o StartOptions, meta func() store.Run) {
	defer close(run.done)
	defer run.cancel()
	sess := run.Session
	_ = sess.To(session.Running, "started")
	rn.publish(run, "run.start", "Started "+stepID+" with "+drv.Name(), map[string]any{"agent": drv.Name(), "model": o.Model, "cwd": rn.Workspace, "workflow": wfID})
	prompt := o.Prompt
	offered := rn.MCPConfig != nil && drv.Name() != "mock"
	if offered {
		prompt += ToolCommandNote
	}
	finish := func(state session.State, reason string) {
		if offered && rn.ToolsReached != nil && !rn.ToolsReached(run.started) && ctx.Err() == nil {
			rn.publish(run, "tools.unreachable", "Workflow Studio's tools did not reach "+drv.Name()+" in this run: neither its MCP server (agentbridge) nor its Copilot extension (~/.copilot/extensions/specwright) was loaded. A company policy, or the CLI, may block them. The agent can still run them with its shell (\"$CODEGEN_TOOL\" tool list), as the prompt tells it.", map[string]any{"agent": drv.Name()})
		}
		_ = sess.To(state, reason)
		u := run.Usage()
		u.DurationMS = time.Since(run.started).Milliseconds()
		rn.publish(run, "run.end", fmt.Sprintf("Run %s", state), map[string]any{"state": string(state), "reason": reason})
		_ = rn.Store.SaveRun(meta())
		lw, ls := wfID, stepID
		if o.Ledger != "" {
			lw, ls = o.Ledger, o.LedgerStep
		}
		_ = rn.Store.Ledger(store.LedgerEntry{At: time.Now(), RunID: sess.ID, Workspace: rn.Workspace, Workflow: lw, Step: ls, Agent: drv.Name(), Model: run.model, State: string(state), Usage: u})
	}

	resume := false
	for round := 0; ; round++ {
		rn.publish(run, "prompt.compose", fmt.Sprintf("Prompt composed (%d chars)", len(prompt)), map[string]any{"prompt": prompt, "round": round, "resume": resume})
		err := rn.attempts(ctx, run, drv, o, prompt, resume)
		if rn.Flush != nil {
			rn.Flush()
		}
		var cause stopCause
		if errors.As(err, &cause) && cause.kind == "steer" && ctx.Err() == nil {
			msgs := run.takeSteer()
			run.mu.Lock()
			resume = run.resumable
			run.mu.Unlock()
			if len(msgs) == 0 {
				msgs = []string{cause.msg}
			}
			rn.publish(run, "run.steer", "You steered the agent: "+short(strings.Join(msgs, " · "), 200),
				map[string]any{"instructions": msgs, "resumed": resume})
			prompt = steerPrompt(msgs, resume, o.Prompt)
			continue
		}
		resume = false
		switch {
		case errors.As(err, &cause) && cause.kind == "loop":
			if err := sess.Pause("loop", cause.msg); err == nil {
				rn.publish(run, "gate.wait", "Paused: the agent seems stuck in a loop", map[string]any{"gate": "loop", "reason": cause.msg})
			}
		case errors.As(err, &cause) && cause.kind == "budget":
			rn.publish(run, "budget.exceeded", cause.msg, nil)
			finish(session.Failed, cause.msg)
			return
		case ctx.Err() != nil:
			finish(session.Cancelled, "cancelled by you")
			return
		case err != nil:
			rn.publish(run, "error", err.Error(), map[string]any{"error": err.Error()})
			finish(session.Failed, err.Error())
			return
		default:
			run.mu.Lock()
			late := run.lateOver
			run.lateOver = ""
			run.mu.Unlock()
			if late != "" {
				rn.publish(run, "budget.exceeded", late+". The agent had already finished when its usage came in, so its work is kept: review it before approving, and raise the budget in Run settings if steps like this need more.",
					map[string]any{"finished": true})
			}
			u := run.Usage()
			rn.publish(run, "run.usage", fmt.Sprintf("Usage: %d in · %d out · %d tools · %d files", u.InputTokens, u.OutputTokens, u.ToolCalls, u.FilesCreated+u.FilesModified),
				map[string]any{"input_tokens": u.InputTokens, "output_tokens": u.OutputTokens, "cached_tokens": u.CachedTokens, "premium_requests": u.PremiumRequests, "cost_usd": u.CostUSD, "tool_calls": u.ToolCalls, "files_changed": u.FilesCreated + u.FilesModified})
			if !o.Gate {
				finish(session.Done, "completed")
				return
			}
			if err := sess.Pause("approval", "waiting for approval"); err == nil {
				rn.publish(run, "gate.wait", "Paused for human approval", map[string]any{"gate": "approval"})
			}
		}
		// wait at the gate
		var d session.Decision
		select {
		case <-ctx.Done():
			finish(session.Cancelled, "cancelled at the gate")
			return
		case d = <-sess.Decisions():
		}
		switch d.Kind {
		case "approve":
			rn.publish(run, "gate.approved", "Approved by you", nil)
			finish(session.Done, "approved")
			return
		case "reject":
			rn.publish(run, "gate.rejected", "Rejected by you", map[string]any{"feedback": d.Feedback})
			finish(session.Failed, "rejected")
			return
		default: // changes
			rn.publish(run, "gate.changes", "Changes requested", map[string]any{"feedback": d.Feedback})
			if o.Recompose != nil {
				prompt = o.Recompose(d.Feedback)
			}
			_ = sess.To(session.Running, "changes requested")
		}
	}
}

// attempts runs the agent with retries. Loop and budget stops are returned
// as stopCause and are not retried.
func (rn *Runner) attempts(ctx context.Context, run *Run, drv agent.Driver, o StartOptions, prompt string, resume bool) error {
	var last error
	for attempt := 0; attempt <= o.Retries; attempt++ {
		if attempt > 0 {
			wait := time.Duration(attempt) * 2 * time.Second
			rn.publish(run, "run.retry", fmt.Sprintf("Retry %d of %d in %s: %s", attempt, o.Retries, wait, last), map[string]any{"attempt": attempt, "error": last.Error()})
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(wait):
			}
		}
		last = rn.once(ctx, run, drv, o, prompt, resume && attempt == 0)
		var cause stopCause
		if last == nil || errors.As(last, &cause) || ctx.Err() != nil || errors.Is(last, agent.ErrNotInstalled) {
			return last
		}
	}
	return last
}

func (rn *Runner) once(parent context.Context, run *Run, drv agent.Driver, o StartOptions, prompt string, resume bool) error {
	ctx, cancel := context.WithCancelCause(parent)
	defer cancel(nil)
	// the conversation: a new one, or the one an instruction continues
	run.mu.Lock()
	if !resume || run.convo == "" {
		run.convo, resume = NewUUID(), false
	}
	convo := run.convo
	run.stopTurn = cancel
	pending := len(run.steer) > 0
	run.mu.Unlock()
	defer func() { run.mu.Lock(); run.stopTurn = nil; run.mu.Unlock() }()
	if pending { // sent while the turn was starting
		cancel(stopCause{"steer", ""})
	}
	det := loop.New(rn.LoopConfig)
	dir := rn.Workspace
	if o.Dir != "" {
		dir = o.Dir
	}
	req := agent.Request{Purpose: "step", Step: run.Session.Step, Prompt: prompt, Dir: dir, AddDirs: o.AddDirs, ReadDirs: o.ReadDirs, Model: o.Model,
		SessionID: convo, Resume: resume,
		AllowTools: []string{"mcp__agentbridge"}, Interactive: o.Interactive} // every agentbridge tool: built-ins + extension_managed
	if o.Bare {
		req.AllowTools, req.ReadOnly, req.Interactive = nil, true, false
	}
	if rn.Env != nil {
		req.Env = rn.Env()
	}
	if o.Interactive {
		req.AskPermission, req.AskUser = rn.AskPermission, rn.AskUser
		if rn.AutoAllow != nil {
			req.AutoAllow = rn.AutoAllow(append([]string{dir}, o.AddDirs...))
		}
	}
	if rn.MCPConfig != nil && !o.Bare {
		if p, done, err := rn.MCPConfig(!o.NoTools, o.Scope, o.ListTools); err == nil {
			req.MCPConfig = p
			defer done()
		}
		if o.Scope != "" { // tool calls that say which run they come from
			req.Env = append(req.Env, "CODEGEN_BRIDGE_TOKEN="+o.Scope) // the agent's shell: "$CODEGEN_TOOL" tool …
		}
	}
	emit := func(ev agent.Event) {
		if ctx.Err() != nil {
			return
		}
		run.mu.Lock()
		u := &run.usage
		switch ev.Type {
		case "model.request":
			u.InputTokens += toInt(ev.Data["input_tokens"])
			u.CachedTokens += toInt(ev.Data["cached_tokens"])
			u.ModelCalls++
			if m, _ := ev.Data["model"].(string); m != "" {
				run.model = m
			}
		case "model.response":
			u.OutputTokens += toInt(ev.Data["output_tokens"])
		case "tool.call":
			u.ToolCalls++
		case "tool.result":
			if ok, _ := ev.Data["ok"].(bool); !ok {
				u.ToolErrors++
			}
		case "run.usage":
			if c, ok := ev.Data["cost_usd"].(float64); ok && c > 0 {
				u.CostUSD += c
			}
			u.PremiumRequests += toInt(ev.Data["premium_requests"])
			if in := toInt(ev.Data["input_tokens"]); in > 0 {
				u.InputTokens += in
				u.OutputTokens += toInt(ev.Data["output_tokens"])
				u.CachedTokens += toInt(ev.Data["cached_tokens"])
			}
			if m, _ := ev.Data["model"].(string); m != "" {
				run.model = m
			}
		}
		snapshot := *u
		run.mu.Unlock()
		typ := ev.Type
		if typ == "run.usage" {
			typ = "model.usage" // the runner emits the step-level run.usage itself
		}
		rn.publish(run, typ, ev.Summary, ev.Data)

		if v := checkLoop(det, ev); v != nil {
			rn.publish(run, "loop.detected", "Loop detected: "+v.Reason, map[string]any{"action": v.Action, "count": v.Count, "reason": v.Reason, "recent": det.Recent()})
			cancel(stopCause{"loop", fmt.Sprintf("%s (%s)", v.Reason, v.Action)})
			return
		}
		if msg := overBudget(o.Budget, snapshot); msg != "" {
			if ev.Type == "run.usage" { // the totals, once the agent has finished: keep its work
				run.mu.Lock()
				run.lateOver = msg
				run.mu.Unlock()
				return
			}
			cancel(stopCause{"budget", msg})
		}
	}
	res, err := drv.Run(ctx, req, emit)
	run.mu.Lock()
	run.resumable = res.SessionID != "" && res.SessionID == convo // the agent can continue this conversation
	run.mu.Unlock()
	if c := context.Cause(ctx); c != nil {
		var sc stopCause
		if errors.As(c, &sc) {
			return sc
		}
	}
	return err
}

func checkLoop(d *loop.Detector, ev agent.Event) *loop.Verdict {
	if part, _ := ev.Data["part"].(string); part != "" {
		return nil // a part of a split step, run beside others: it has a loop check of its own
	}
	if by, _ := ev.Data["by"].(string); by == "app" {
		// the app's own commands (a slice's build and tests) are not the
		// agent repeating itself, and what the agent does after them
		// answers something new: a fresh start
		d.Reset()
		return nil
	}
	switch ev.Type {
	case "tool.call":
		name, _ := ev.Data["tool"].(string)
		id, _ := ev.Data["id"].(string)
		return d.Call(id, name, ev.Data["args"])
	case "tool.result":
		id, _ := ev.Data["id"].(string)
		ok, _ := ev.Data["ok"].(bool)
		out, _ := ev.Data["output"].(string)
		d.Result(id, ok, out)
	case "model.text":
		t, _ := ev.Data["text"].(string)
		return d.Reply(t)
	}
	return nil
}

func overBudget(b Budget, u store.Usage) string {
	switch {
	case b.MaxTokens > 0 && newTokens(u) > b.MaxTokens:
		return fmt.Sprintf("Token budget exceeded: %d new tokens of %d (%d more were cached context sent again, not counted)", newTokens(u), b.MaxTokens, cachedOf(u))
	case b.MaxUSD > 0 && u.CostUSD > b.MaxUSD:
		return fmt.Sprintf("Cost budget exceeded: $%.2f of $%.2f", u.CostUSD, b.MaxUSD)
	case b.MaxPremiumRequests > 0 && u.PremiumRequests > b.MaxPremiumRequests:
		return fmt.Sprintf("Premium request budget exceeded: %d of %d", u.PremiumRequests, b.MaxPremiumRequests)
	}
	return ""
}

// FileChanged attributes a watcher change to the active run (if running).
func (rn *Runner) FileChanged(c watch.Change) bool {
	run := rn.Active()
	if run == nil || run.Session.State() != session.Running || appOwned(c.Path) {
		return false
	}
	typ := map[string]string{"created": "fs.write", "modified": "fs.edit", "deleted": "fs.delete"}[c.Op]
	verb := map[string]string{"created": "Created", "modified": "Modified", "deleted": "Deleted"}[c.Op]
	run.mu.Lock()
	prev, seen := run.files[c.Path]
	if !seen {
		run.files[c.Path] = c.Op
		switch c.Op {
		case "created":
			run.usage.FilesCreated++
		case "modified":
			run.usage.FilesModified++
		}
	} else if prev == "deleted" && c.Op == "created" {
		run.files[c.Path] = "modified"
	}
	run.mu.Unlock()
	rn.publish(run, typ, verb+" "+c.Path, map[string]any{"path": c.Path, "added": c.Added, "removed": c.Removed, "op": c.Op})
	return true
}

func toInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	}
	return 0
}

// Exists reports whether path exists (small helper for callers).
func Exists(path string) bool { _, err := os.Stat(path); return err == nil }

// appOwned reports files the app itself writes, which are never agent work.
func appOwned(p string) bool {
	return strings.HasPrefix(p, apphome.ProjectDirName+"/workflows/") || p == apphome.ProjectDirName+"/profile.json" || p == apphome.ProjectDirName+"/extensions.json" || p == apphome.ProjectDirName+"/tools/extensions.json"
}

// ToolCommandNote tells the agent how to reach Workflow Studio's tools when its
// CLI did not load the agentbridge MCP server (extension/toolcli.go).
const ToolCommandNote = "\n\n(Workflow Studio's tools — save_flow, schedule_flow, run_flow, history_search, save_tool and its built-ins such as read_file or text_search — reach you in one of three ways; use the first one you have: " +
	"1) as agentbridge-<name> (Claude Code: mcp__agentbridge__<name>), from its MCP server, which lists only its core tools on their own: run any other through extension_managed ({\"name\": \"<tool>\", \"arguments\": {…}}), after find_tools with names gives its arguments; " +
	"2) as specwright_<name> and specwright_tool, from Workflow Studio's Copilot extension; " +
	"3) with your shell: \"$CODEGEN_TOOL\" tool list shows them, \"$CODEGEN_TOOL\" tool <name> --schema a tool's arguments, and \"$CODEGEN_TOOL\" tool <name> '<arguments as one JSON object>' runs it (exactly that form, nothing chained to it). " +
	"Search your tools for them if they are deferred. Never say a Workflow Studio tool is unavailable before trying 2 and 3.)"

// newTokens: the tokens a run used, without the cached context each model
// call sends again (counted in its input, billed at a fraction): a long
// step re-reads its whole conversation on every call, which counted would
// put any long step over its budget.
func newTokens(u store.Usage) int { return u.InputTokens - cachedOf(u) + u.OutputTokens }

func cachedOf(u store.Usage) int {
	if u.CachedTokens > u.InputTokens {
		return u.InputTokens
	}
	return u.CachedTokens
}

func short(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}

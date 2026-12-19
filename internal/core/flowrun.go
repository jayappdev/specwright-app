package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"strings"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
	"workflowstudio/internal/flowinputs"
	"workflowstudio/internal/flowrun"
	"workflowstudio/internal/store"
	"workflowstudio/internal/textutil"
	"workflowstudio/internal/workflow"
)

// Flow executor: runs a designed flow step by step.
//
//   - Options: inputs, repeat N times, run once per item of an input (split
//     by lines, a JSON array or CSV rows, kept by a filter pattern), a start
//     time, timeouts, steps to skip, a step to stop after, a model.
//   - Credentials: tools resolve their secrets as usual (session value,
//     environment variable, system keychain); a missing one pauses the run
//     and asks the user (a "secret.request" tagged with the run).
//   - Review: after AI steps, steps marked "pause for review", or every
//     step, the run waits for a decision: continue, stop, refine the output
//     with an AI prompt, run a command on it, edit it, or change the step's
//     settings and run it again. An improvement can be used once or saved
//     into the flow for later runs.
//   - Everything is published on the bus with the run's id ("flow.state"
//     snapshots plus the agent's and tools' events) and recorded in the
//     store and the usage ledger, so History, the Playground and Metrics
//     see flow runs.

var withFlowStep = flowrun.WithStep

// flowRunFrom returns the flow run and step a context belongs to.
func flowRunFrom(ctx context.Context) (string, string) { return flowrun.StepFrom(ctx) }

// --- API -------------------------------------------------------------------------

// RunFlow starts a flow run and returns its first state.
func (h *Hub) RunFlow(id string, o FlowRunOptions) (FlowRunState, error) {
	// The run keeps its own copy: the caller may change its map while the
	// run is still going (or recording itself when it ends).
	o.Inputs = maps.Clone(o.Inputs)
	root, err := h.need()
	if err != nil {
		return FlowRunState{}, err
	}
	f, err := flow.Load(root, id)
	if err != nil {
		return FlowRunState{}, err
	}
	if f.IsChatflow() { // a Chatflow runs its setup: for a chat (the default), or alone to try it
		if o.Chat != nil && o.Chat.Role == "setup-only" {
			return h.runChatSetupOnly(root, f, o)
		}
		_, run, err := h.startChat(root, f, o)
		return run, err
	}
	if o.Background && (o.Review == "" || o.Review == "ai") {
		o.Review = "marked" // nobody watches it: only the steps the flow insists on pause
	}
	if err := h.prepareRun(root, f, &o); err != nil {
		return FlowRunState{}, err
	}
	return h.startFlow(root, f, o, nil)
}

// prepareRun checks f and the run's inputs (types, required values,
// secrets) before it starts.
func (h *Hub) prepareRun(root string, f *flow.Flow, o *FlowRunOptions) error {
	var errs []string
	for _, is := range h.ValidateFlow(*f) {
		if is.Level == "error" {
			errs = append(errs, is.Message)
		}
	}
	if len(errs) > 0 {
		return fmt.Errorf("fix the flow first: %s", strings.Join(errs, " "))
	}
	if o.Inputs == nil {
		o.Inputs = map[string]string{}
	}
	for _, in := range f.Inputs {
		v, err := flowinputs.Value(root, in, o.Inputs[in.Name], o.Files[in.Name])
		if err != nil {
			return err
		}
		if in.Type == "secret" {
			if v, err = h.secretInput(in, v, o); err != nil {
				return err
			}
		}
		if in.Required && strings.TrimSpace(v) == "" && (o.ForEach == nil || o.ForEach.Input != in.Name) && !(in.Type == "secret" && in.SecretSource() == "prompt") {
			return fmt.Errorf("%s is required", textutil.FirstNonEmpty(in.Label, in.Name))
		}
		if in.Type == "secret" {
			if o.ForEach != nil && o.ForEach.Input == in.Name {
				return fmt.Errorf("%s is a secret: a run cannot repeat once per line of it", textutil.FirstNonEmpty(in.Label, in.Name))
			}
			if o.Secrets == nil {
				o.Secrets = map[string]string{}
			}
			o.Secrets[in.Name] = v
			if v != "" {
				v = flow.SecretMask
			}
		}
		o.Inputs[in.Name] = v
	}
	if o.ForEach != nil && o.ForEach.Filter != "" {
		if _, err := regexp.Compile(o.ForEach.Filter); err != nil {
			return fmt.Errorf("the filter is not a valid pattern: %v", err)
		}
	}
	return nil
}

// startFlow starts a run of f (a saved flow, or a trial copy).
func (h *Hub) startFlow(root string, f *flow.Flow, o FlowRunOptions, trial *FlowTrial) (FlowRunState, error) {
	// every way to run a flow (Run flows, trials, the built-in tool, headless) passes here
	if f.IsChatflow() {
		return FlowRunState{}, fmt.Errorf("%s is a Chatflow: chat with it on the Chats screen (it is not run as a flow)", f.Name)
	}
	if err := h.checkFlowCommands(root, f); err != nil {
		return FlowRunState{}, err
	}
	refs, err := h.refSecrets(root, f)
	if err != nil {
		return FlowRunState{}, err
	}
	h.mu.RLock()
	agentName, model := h.agentName, h.model
	h.mu.RUnlock()
	if o.Model != "" {
		model = o.Model
	}
	for _, v := range o.Secrets { // hidden from every output, event and saved file
		h.Store.Redactor().Add(v)
	}
	for _, k := range o.EnvSecret {
		if v := o.Env[k]; v != "" {
			h.Store.Redactor().Add(v)
		}
	}
	runID := workflow.NewRunID()
	fr := &flowRun{Flow: f, Decide: make(chan FlowDecision, 1), Done: make(chan struct{}), T0: time.Now(), RefSecrets: refs}
	fr.St = FlowRunState{ID: runID, FlowID: f.ID, FlowName: f.Name, Status: "running", Started: time.Now(), Options: o, Agent: agentName, Model: model,
		Outputs: []FlowOutputState{}, MinutesSaved: f.EstimatedMinutes(), MinutesFrom: minutesFrom(f), ReviewMinutes: max(0, f.ReviewMinutes), Trial: trial}
	fr.St.Steps = stepStates(f)
	h.keepRunSecrets(runRoot(fr.St), o.Secrets) // for trials on this run, this app session (flowrun_secrets.go)
	ctx, cancel := context.WithCancel(h.ctx)
	if o.TimeoutMinutes > 0 {
		ctx, cancel = context.WithTimeout(h.ctx, time.Duration(o.TimeoutMinutes)*time.Minute)
	}
	fr.Cancel = cancel
	h.mu.Lock()
	if h.flowRuns == nil {
		h.flowRuns = map[string]*flowRun{}
	}
	h.flowRuns[runID] = fr
	h.mu.Unlock()
	kind, title := "flow", f.Name
	if trial != nil {
		kind, title = "flow-trial", f.Name+" (trial)"
	}
	_ = h.Store.SaveRun(store.Run{ID: runID, Workspace: root, Workflow: f.ID, Step: "flow", Agent: agentName, Model: model, State: "running", Started: fr.St.Started, Kind: kind, Title: title, Ask: flowAsk(o.Inputs), Trigger: triggerTag(o.Trigger), TriggerName: triggerName(o.Trigger)})
	h.flowPublish(fr, "run.start", "Started flow "+f.Name, map[string]any{"flow": f.ID})
	h.flowState(fr)
	go h.execFlow(ctx, root, fr)
	return fr.Snapshot(), nil
}

// triggerTag is how a triggered run is tagged in history ("scheduled").
func triggerTag(t *RunTrigger) string {
	if t == nil {
		return ""
	}
	switch t.Kind {
	case "schedule":
		return "scheduled"
	case "flow":
		return "after flow"
	case "files":
		return "file change"
	case "watch":
		return "watch"
	case "agent":
		return "by an agent"
	case "dashboard":
		return "dashboard"
	case "alert":
		return "alert"
	case "step":
		return "from a flow step"
	}
	return t.Kind
}

func triggerName(t *RunTrigger) string {
	if t == nil {
		return ""
	}
	return t.Name
}

// FlowRun returns a run's current (or final) state.
func (h *Hub) FlowRun(id string) (FlowRunState, error) {
	h.mu.RLock()
	fr := h.flowRuns[id]
	h.mu.RUnlock()
	if fr != nil {
		return fr.Snapshot(), nil
	}
	evs, err := h.Store.Events(id)
	if err != nil {
		return FlowRunState{}, err
	}
	for i := len(evs) - 1; i >= 0; i-- {
		if evs[i].Type == "flow.state" {
			b, _ := json.Marshal(evs[i].Data["state"])
			var st FlowRunState
			if json.Unmarshal(b, &st) == nil {
				if st.Status == "running" || st.Status == "review" || st.Status == "scheduled" {
					st.Status = "interrupted"
				}
				return st, nil
			}
		}
	}
	return FlowRunState{}, fmt.Errorf("no flow run %q", id)
}

// FlowRuns lists recorded flow runs in this workspace, newest first.
func (h *Hub) FlowRuns(limit int) ([]store.Run, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	runs, err := h.Store.Runs(root, 500)
	if err != nil {
		return nil, err
	}
	out := []store.Run{}
	for _, r := range runs {
		if r.Step == "flow" && !r.Archived {
			out = append(out, r)
		}
	}
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// decideFlow answers a paused run.
func (h *Hub) decideFlow(runID string, d FlowDecision) error {
	h.mu.RLock()
	fr := h.flowRuns[runID]
	h.mu.RUnlock()
	if fr == nil {
		return fmt.Errorf("run %s is not live", runID)
	}
	fr.Mu.Lock()
	waiting := fr.St.Status == "review"
	fr.Mu.Unlock()
	if !waiting {
		return errors.New("the run is not waiting for a review")
	}
	select {
	case fr.Decide <- d:
		return nil
	default:
		return errors.New("a decision is already being applied")
	}
}

// StopFlowRun stops a run at once.
func (h *Hub) StopFlowRun(runID string) error {
	h.mu.RLock()
	fr := h.flowRuns[runID]
	h.mu.RUnlock()
	if fr == nil {
		return h.stopStuckRun(runID)
	}
	select {
	case fr.Decide <- FlowDecision{Action: "stop"}:
	default:
	}
	fr.Cancel()
	return nil
}

// FlowCredential is one secret a flow's tools need, and where it would come from.
type FlowCredential struct {
	SecretState
	Desc  string   `json:"desc"`
	Tools []string `json:"tools"`
}

// FlowCredentials lists the secrets the flow's tools need.
func (h *Hub) FlowCredentials(id string) ([]FlowCredential, error) {
	root, err := h.need()
	if err != nil {
		return nil, err
	}
	f, err := flow.Load(root, id)
	if err != nil {
		return nil, err
	}
	used := map[string]bool{}
	argsOf := map[string]map[string]any{} // a tool's arguments in every step (for ${DB_SALES} of a DB_* family)
	note := func(tool, at string, args map[string]string) {
		used[tool] = true
		if argsOf[tool] == nil {
			argsOf[tool] = map[string]any{}
		}
		for k, v := range args {
			argsOf[tool][at+"."+k] = v
		}
	}
	for _, n := range f.Nodes {
		if n.Type == "tool" {
			note(n.Tool, n.ID, n.Args)
		}
		for i, a := range n.Actions {
			if a.Type == "tool" {
				note(a.Tool, fmt.Sprintf("%s.action%d", n.ID, i), a.Args)
			}
		}
	}
	byName := map[string]*FlowCredential{}
	var order []string
	for _, e := range h.Callable() {
		if !used[e.Name] {
			continue
		}
		for _, s := range extension.WithArgSecrets(e, argsOf[e.Name]).Secrets {
			if extension.IsSecretFamily(s) { // its members are listed as the steps name them
				continue
			}
			c := byName[s.Name]
			if c == nil {
				st := h.SecretInfo([]extension.Secret{s})[0]
				c = &FlowCredential{SecretState: st, Desc: s.Desc}
				byName[s.Name] = c
				order = append(order, s.Name)
			}
			c.Tools = append(c.Tools, e.Name)
		}
	}
	out := make([]FlowCredential, 0, len(order))
	for _, n := range order {
		out = append(out, *byName[n])
	}
	return out, nil
}

// --- running ---------------------------------------------------------------------

func (h *Hub) flowPublish(fr *flowRun, typ, summary string, data map[string]any) {
	h.flowPublishSave(fr, typ, summary, data, true)
}

// flowPublishSave publishes; save says whether it also goes to the run's history.
func (h *Hub) flowPublishSave(fr *flowRun, typ, summary string, data map[string]any, save bool) {
	fr.Mu.Lock()
	fr.Seq++
	seq := fr.Seq
	fr.Mu.Unlock()
	if data == nil {
		data = map[string]any{}
	}
	data["dt"] = time.Since(fr.T0).Milliseconds()
	step, _ := data["_step"].(string)
	delete(data, "_step")
	e := h.Bus.Publish(bus.Event{Seq: seq, RunID: fr.St.ID, Step: step, Type: typ, Summary: summary, Data: data})
	if save {
		_ = h.Store.Append(e)
	}
}

// stateSaveEvery: while nothing else changes, a running flow's state is
// written to its history at most this often.
const stateSaveEvery = 2 * time.Second

// flowState publishes the run's whole state. Each one carries every step's
// output, so writing each to the history grew with the square of the steps
// (P5). While the run is running the history gets checkpoints only: when a
// step finishes, and otherwise at most every stateSaveEvery. Every state of
// a run that is not running (waiting for a review, finished) is written, so
// the last one, which FlowRun and the results read back, always is.
func (h *Hub) flowState(fr *flowRun) {
	st := fr.Snapshot()
	var key strings.Builder
	key.WriteString(st.Status)
	for _, s := range st.Steps {
		if s.Status != "pending" && s.Status != "running" {
			key.WriteString("|" + s.ID + "=" + s.Status)
		}
	}
	fr.Mu.Lock()
	save := st.Status != "running" || key.String() != fr.SavedKey || time.Since(fr.SavedAt) >= stateSaveEvery
	if save {
		fr.SavedKey, fr.SavedAt = key.String(), time.Now()
	}
	fr.Mu.Unlock()
	h.flowPublishSave(fr, "flow.state", st.Status, map[string]any{"state": st, "flow": st.FlowID}, save)
}

// minutesFrom says where a flow's minutes saved come from (Metrics).
func minutesFrom(f *flow.Flow) string {
	if f.MinutesSaved > 0 {
		return "owner"
	}
	return "estimate"
}

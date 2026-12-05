package core

// Item tracking in the Spec workflow (docs/design/2026-12-03-spec-
// traceability.md §3.4, §9a). Measured: one run per item costs about 2.4×
// a phase run for the same work, so a phase runs as it always did, and its
// items are tracked over that run:
//
//   - Clarify, Plan and Tasks track the requirements; a check on the
//     documents decides each (trace.Check: EARS without errors; a design
//     element; tasks and a test task).
//   - Implement tracks the tasks; a task is done when a run reports it
//     verified (spec_report: its build and tests passed) and the person
//     accepts it, or at once with Auto.
//   - The phase rule: the phase's approval gate refuses while an item is
//     open (not done or waived).
//   - Open items can be run apart from the phase's run (a redo, work left
//     over): together in one run, one run per requirement, or one per
//     item. Only those runs are scoped; each gets its items' context slice.
//
// The states live in the feature's trace.json (trace/queue.go).

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"codegen/internal/builtin"
	"codegen/internal/bus"
	"codegen/internal/speckit"
	"codegen/internal/trace"
	"codegen/internal/workflow"
)

// queueState is a run of open items going on now (one at a time).
type queueState struct {
	step     string
	feature  string
	run      string          // the current group's run
	group    []string        // the items it works on
	stop     bool            // stop after the current group
	starting bool            // a run is being started: the step's next run status is its
	tried    map[string]bool // items run in this pass: each runs once per pass
}

// StepQueueItem is one item in a step's queue view.
type StepQueueItem struct {
	ID       string    `json:"id"`
	Text     string    `json:"text"`
	Phase    string    `json:"phase,omitempty"` // a task's phase in tasks.md
	Links    []string  `json:"links,omitempty"`
	Test     bool      `json:"test,omitempty"`
	Ticked   bool      `json:"ticked,omitempty"` // [X] in tasks.md
	State    string    `json:"state"`
	Run      string    `json:"run,omitempty"`
	Runs     int       `json:"runs,omitempty"`
	Note     string    `json:"note,omitempty"`
	By       string    `json:"by,omitempty"`
	Verified bool      `json:"verified,omitempty"`
	Evidence string    `json:"evidence,omitempty"`
	At       time.Time `json:"at,omitzero"`
}

// StepQueueView is a step's items for the step page.
type StepQueueView struct {
	Step       string          `json:"step"`
	Tracked    bool            `json:"tracked"`        // the step tracks its items
	Kind       string          `json:"kind,omitempty"` // requirement | task
	Reports    bool            `json:"reports"`        // runs report its items (spec_report): Implement, Verify; a person may accept them
	Runs       string          `json:"runs"`           // how open items run: together | requirement | item
	Auto       bool            `json:"auto"`
	ItemUSD    float64         `json:"itemUsd"` // cap per item on runs of open items (0: the step's budget)
	ItemTokens int             `json:"itemTokens"`
	Feature    string          `json:"feature,omitempty"`
	Items      []StepQueueItem `json:"items"`
	Open       int             `json:"open"`     // not done or waived
	Complete   bool            `json:"complete"` // every item done or waived
	Running    bool            `json:"running"`  // open items are running now
	Current    []string        `json:"current,omitempty"`
	Stopping   bool            `json:"stopping,omitempty"`
	Approved   bool            `json:"approved"`
	Error      string          `json:"error,omitempty"`
}

func isTracked(step string) bool { return slices.Contains(trace.Tracked, step) }

// reports: the steps whose runs report their items (spec_report); the
// others are decided by checks on the documents.
func reports(step string) bool { return step == "implement" || step == "verify" }

func (h *Hub) queueSettings(stepID string) workflow.Queue {
	q := workflow.Queue{Runs: "together"}
	h.mu.RLock()
	defer h.mu.RUnlock()
	if i := h.wf.Index(stepID); i >= 0 && h.wf.Steps[i].Queue != nil {
		q = *h.wf.Steps[i].Queue
		if q.Runs == "" {
			q.Runs = "together"
		}
	}
	return q
}

// withTrace runs fn on a feature's trace, brought up to date with its
// documents and the phases' checks, and saves it when anything changed.
func (h *Hub) withTrace(feature string, fn func(t *trace.File, x *trace.Index) (bool, error)) (trace.Feature, error) {
	h.traceMu.Lock()
	defer h.traceMu.Unlock()
	x, dir, f, err := h.openSpecIndex(feature)
	if err != nil {
		return f, err
	}
	defer x.Close()
	now, _, err := x.Items()
	if err != nil {
		return f, err
	}
	ds, err := x.Docs()
	if err != nil {
		return f, err
	}
	has := map[string]bool{}
	for _, d := range ds {
		has[d.Name] = true
	}
	t, err := trace.Load(dir, f)
	if err != nil {
		return f, err
	}
	at := time.Now().UTC().Truncate(time.Second)
	changed := trace.Merge(&t, now, at)
	changed = trace.SyncDone(&t, at) || changed
	changed = applyChecks(&t, now, has, at) || changed
	if fn != nil {
		c, err := fn(&t, x)
		if err != nil {
			return f, err
		}
		changed = changed || c
		applyChecks(&t, now, has, at)
	}
	if changed {
		return f, trace.Save(dir, f, t)
	}
	return f, nil
}

// applyChecks sets the requirements' states in Clarify, Plan and Tasks
// from their checks: done when the check holds, open (with what is
// missing) when not. Waived and running items are left alone.
func applyChecks(t *trace.File, now []trace.Item, has map[string]bool, at time.Time) bool {
	ears := map[string]*trace.EARS{}
	for _, it := range now {
		ears[it.ID] = it.EARS
	}
	m := trace.Trace(t.Items, has["plan.md"], has["tasks.md"])
	rows := map[string]trace.Row{}
	for _, r := range m.Rows {
		rows[r.ID] = r
	}
	changed := false
	for _, phase := range []string{"clarify", "plan", "tasks"} {
		for _, it := range trace.QueueItems(*t, phase) {
			p := it.PhaseOf(phase)
			if p.State == trace.Waived || p.State == trace.Running {
				continue
			}
			ok, missing := trace.Check(phase, ears[it.ID], rows[it.ID], m)
			switch {
			case ok && p.State != trace.Done:
				t.SetPhase(it.ID, phase, trace.Phase{State: trace.Done, By: "the check", At: at})
				changed = true
			case !ok && p.By == "redo":
				// open, with the person's feedback for its next run
			case !ok && (p.State != trace.Queued || p.Note != missing):
				t.SetPhase(it.ID, phase, trace.Phase{State: trace.Queued, Note: missing, At: at})
				changed = true
			}
		}
	}
	return changed
}

// StepQueue is a step's items and where each stands.
func (h *Hub) StepQueue(stepID string) (StepQueueView, error) {
	q := h.queueSettings(stepID)
	v := StepQueueView{Step: stepID, Items: []StepQueueItem{}, Tracked: isTracked(stepID), Runs: q.Runs, Auto: q.Auto || stepID == "verify", Kind: "requirement",
		Reports: reports(stepID), ItemUSD: q.ItemUSD, ItemTokens: q.ItemTokens}
	if stepID == "implement" {
		v.Kind = "task"
	}
	h.mu.RLock()
	if i := h.wf.Index(stepID); i >= 0 {
		v.Approved = h.wf.Steps[i].Status == "done"
	}
	if s := h.queue; s != nil && s.step == stepID {
		v.Running, v.Current, v.Stopping = true, slices.Clone(s.group), s.stop
	}
	h.mu.RUnlock()
	if !v.Tracked {
		return v, nil
	}
	f, err := h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		items := trace.QueueItems(*t, stepID)
		for _, it := range items {
			p := it.PhaseOf(stepID)
			v.Items = append(v.Items, StepQueueItem{ID: it.ID, Text: it.Text, Phase: it.Phase, Links: it.Links, Test: it.Test, Ticked: it.Done,
				State: p.State, Run: p.Run, Runs: p.Runs, Note: p.Note, By: p.By, Verified: p.Verified, Evidence: p.Evidence, At: p.At})
		}
		v.Complete, v.Open = trace.Complete(items, stepID)
		v.Complete = v.Complete && len(items) > 0
		return false, nil
	})
	v.Feature = f.Name
	if err != nil {
		v.Error = err.Error()
	}
	return v, nil
}

// phaseOpen is how many items of a tracked step are still open: its
// approval waits for them. A step with no items (yet) is not held.
func (h *Hub) phaseOpen(stepID string) int {
	if !isTracked(stepID) {
		return 0
	}
	v, err := h.StepQueue(stepID)
	if err != nil || v.Error != "" || len(v.Items) == 0 {
		return 0
	}
	return v.Open
}

func openError(stepID string, n int) error {
	what := map[bool]string{true: "task", false: "requirement"}[stepID == "implement"]
	if n != 1 {
		what += "s"
	}
	return fmt.Errorf("%d %s still open in %s: each must be done or waived before the phase is approved (see the items on the step page)", n, what, stepID)
}

// SetStepQueue sets how a tracked step's open items run, and whether
// verified tasks are accepted without review.
func (h *Hub) SetStepQueue(stepID, runs string, auto bool) (StepQueueView, error) {
	if !isTracked(stepID) {
		return StepQueueView{}, fmt.Errorf("%s does not track items", stepID)
	}
	if runs == "" {
		runs = "together"
	}
	if !slices.Contains(workflow.QueueRuns, runs) || runs == "requirement" && stepID != "implement" {
		return StepQueueView{}, fmt.Errorf("open items run together, per requirement (Implement) or one per item, not %q", runs)
	}
	h.mu.Lock()
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.Unlock()
		return StepQueueView{}, fmt.Errorf("no step %q", stepID)
	}
	old := workflow.Queue{}
	if h.wf.Steps[i].Queue != nil {
		old = *h.wf.Steps[i].Queue
	}
	h.wf.Steps[i].Queue = &workflow.Queue{Runs: runs, Auto: auto && stepID == "implement", ItemUSD: old.ItemUSD, ItemTokens: old.ItemTokens}
	err := workflow.Save(h.root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return StepQueueView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue"})
	return h.StepQueue(stepID)
}

// SetItemBudget caps what a run of a tracked step's open items may spend per
// item (0: no cap but the step's budget).
func (h *Hub) SetItemBudget(stepID string, usd float64, tokens int) (StepQueueView, error) {
	if !isTracked(stepID) {
		return StepQueueView{}, fmt.Errorf("%s does not track items", stepID)
	}
	if usd < 0 || tokens < 0 {
		return StepQueueView{}, errors.New("a cap is zero (none) or more")
	}
	h.mu.Lock()
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.Unlock()
		return StepQueueView{}, fmt.Errorf("no step %q", stepID)
	}
	q := workflow.Queue{Runs: "together"}
	if h.wf.Steps[i].Queue != nil {
		q = *h.wf.Steps[i].Queue
	}
	q.ItemUSD, q.ItemTokens = usd, tokens
	h.wf.Steps[i].Queue = &q
	err := workflow.Save(h.root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return StepQueueView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue"})
	return h.StepQueue(stepID)
}

// RunQueue runs a tracked step's open items apart from its own run: a redo,
// or work its run left open.
func (h *Hub) RunQueue(stepID string) error {
	if _, err := h.need(); err != nil {
		return err
	}
	if !isTracked(stepID) {
		return fmt.Errorf("%s does not track items", stepID)
	}
	if a := h.activeRun(); a != nil { // (it takes the hub's lock itself)
		return errors.New("another step is running")
	}
	h.mu.Lock()
	i := h.wf.Index(stepID)
	switch {
	case i < 0:
		h.mu.Unlock()
		return fmt.Errorf("no step %q", stepID)
	case i > 0 && h.wf.Steps[i-1].Status != "done":
		h.mu.Unlock()
		return fmt.Errorf("cannot run %s: %s is not approved yet", h.wf.Steps[i].Title, h.wf.Steps[i-1].Title)
	case h.queue != nil:
		h.mu.Unlock()
		return errors.New("open items are already running")
	}
	h.queue = &queueState{step: stepID}
	h.mu.Unlock()
	if !speckit.Status(h.specDir()).Initialized {
		h.endQueue("")
		return errors.New("this project is not set up for Spec Kit yet: use Set up Spec Kit on Choose input first")
	}
	h.setStepStatus(stepID, "running", "")
	go h.queueNext()
	return nil
}

// StopQueue stops a step's open items after the run going on now.
func (h *Hub) StopQueue(stepID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if q := h.queue; q != nil && q.step == stepID {
		q.stop = true
		return nil
	}
	return errors.New("no open items are running")
}

// QueueItemAction acts on one item: accept (a task: done), redo (open
// again, with feedback for its next run), waive (left out, with a reason),
// or reopen.
func (h *Hub) QueueItemAction(stepID, id, action, note string) (StepQueueView, error) {
	h.mu.RLock()
	busy := h.queue != nil && h.queue.step == stepID && slices.Contains(h.queue.group, id)
	h.mu.RUnlock()
	if busy {
		return StepQueueView{}, fmt.Errorf("%s is running: wait for its run", id)
	}
	note = strings.TrimSpace(note)
	var p trace.Phase
	switch action {
	case "accept":
		if !reports(stepID) {
			return StepQueueView{}, errors.New("a requirement's check decides it here: redo it, or waive it")
		}
		p = trace.Phase{State: trace.Done, By: "you"}
	case "redo":
		p = trace.Phase{State: trace.Queued, Note: firstNonEmpty(note, "run again"), By: "redo"}
	case "reopen":
		p = trace.Phase{State: trace.Queued}
	case "waive":
		if note == "" {
			return StepQueueView{}, errors.New("say why it is waived")
		}
		p = trace.Phase{State: trace.Waived, Note: note, By: "you"}
	default:
		return StepQueueView{}, fmt.Errorf("unknown action %q", action)
	}
	p.At = time.Now().UTC().Truncate(time.Second)
	if _, err := h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		var old *trace.Item
		for i := range t.Items {
			if t.Items[i].ID == id {
				old = &t.Items[i]
			}
		}
		if old == nil {
			return false, fmt.Errorf("no item %s", id)
		}
		was := old.PhaseOf(stepID)
		p.Run = was.Run
		if action == "accept" {
			p.Verified, p.Evidence = was.Verified, was.Evidence
		}
		return t.SetPhase(id, stepID, p), nil
	}); err != nil {
		return StepQueueView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue " + action + " " + id})
	return h.StepQueue(stepID)
}

// ApproveQueue approves a tracked step once every item is done or waived:
// at its run's gate when one waits there, else directly.
func (h *Hub) ApproveQueue(stepID string) error {
	v, err := h.StepQueue(stepID)
	if err != nil {
		return err
	}
	if v.Running {
		return errors.New("open items are running")
	}
	if !v.Complete {
		return openError(stepID, v.Open)
	}
	h.mu.RLock()
	var waiting string
	for id, r := range h.runs {
		if r.Session.Step == stepID && string(r.Session.State()) == "paused" {
			waiting = id
		}
	}
	h.mu.RUnlock()
	if waiting != "" {
		return h.Decide(waiting, "approve", "")
	}
	h.setStepStatus(stepID, "done", "")
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "queue.approved", Step: stepID, Summary: fmt.Sprintf("%s approved: all %d items done or waived", stepID, len(v.Items))}))
	return nil
}

// setStepStatus records a step's status (as a run's would).
func (h *Hub) setStepStatus(stepID, status, runID string) {
	h.mu.Lock()
	if i := h.wf.Index(stepID); i >= 0 {
		h.wf.Steps[i].Status = status
		if runID != "" {
			h.wf.Steps[i].LastRun = runID
		}
		_ = workflow.Save(h.root, h.wf)
	}
	h.mu.Unlock()
	h.Bus.Publish(bus.Event{Type: "workflow.changed", RunID: runID, Step: stepID, Summary: status, Data: map[string]any{"status": status}})
}

// endQueue ends a run of open items: the step waits (for more, or for its
// approval).
func (h *Hub) endQueue(why string) {
	h.mu.Lock()
	q := h.queue
	h.queue = nil
	h.mu.Unlock()
	if q == nil {
		return
	}
	h.setStepStatus(q.step, "paused", "")
	if why != "" {
		_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "queue.stopped", Step: q.step, Summary: why}))
	}
}

// nextGroup is the next items to run together: every open one, the open
// tasks of the first open task's requirement, or one item.
func nextGroup(items []trace.Item, phase, runs string, all []trace.Item, tried map[string]bool) []trace.Item {
	var open []trace.Item
	for _, it := range items {
		if it.PhaseOf(phase).State == trace.Queued && !tried[it.ID] {
			open = append(open, it)
		}
	}
	if len(open) == 0 {
		return nil
	}
	switch runs {
	case "item":
		return open[:1]
	case "requirement":
		req := reqOf(open[0], all)
		var g []trace.Item
		for _, it := range open {
			if reqOf(it, all) == req {
				g = append(g, it)
			}
		}
		return g
	}
	return open
}

// reqOf is a task's first requirement: its own tag, else through its
// design elements ("" for none).
func reqOf(it trace.Item, all []trace.Item) string {
	for _, l := range it.Links {
		if strings.HasPrefix(l, "FR-") {
			return l
		}
	}
	for _, l := range it.Links {
		for _, d := range all {
			if d.ID == l && d.Kind == "design" {
				for _, r := range d.Links {
					if strings.HasPrefix(r, "FR-") {
						return r
					}
				}
			}
		}
	}
	return ""
}

// queueNext starts the next group's run, or ends.
func (h *Hub) queueNext() {
	h.mu.RLock()
	q := h.queue
	var stop bool
	var stepID string
	tried := map[string]bool{}
	if q != nil {
		stop, stepID = q.stop, q.step
		for k := range q.tried {
			tried[k] = true
		}
	}
	h.mu.RUnlock()
	if q == nil {
		return
	}
	if stop {
		h.endQueue("Stopped: the open items wait for you")
		return
	}
	runs := h.queueSettings(stepID).Runs
	var group []trace.Item
	var cuts, feedback []string
	sliceTokens, total := 0, 0
	f, err := h.withTrace("", func(t *trace.File, x *trace.Index) (bool, error) {
		group = nextGroup(trace.QueueItems(*t, stepID), stepID, runs, t.Items, tried)
		for _, it := range group {
			s, n, err := x.Slice(it.ID)
			if err != nil {
				return false, err
			}
			cuts = append(cuts, s)
			sliceTokens += n
			p := it.PhaseOf(stepID)
			if p.By == "redo" && p.Note != "run again" {
				feedback = append(feedback, it.ID+": "+p.Note)
			}
			t.SetPhase(it.ID, stepID, trace.Phase{State: trace.Running, Runs: p.Runs + 1, At: time.Now().UTC().Truncate(time.Second)})
		}
		total = x.Total()
		return len(group) > 0, nil
	})
	if err != nil {
		h.endQueue("The open items stopped: " + err.Error())
		return
	}
	if len(group) == 0 {
		h.endQueue("Every open item has had its run: approve the phase when each one is done or waived")
		return
	}
	ids := make([]string, len(group))
	for i, it := range group {
		ids[i] = it.ID
	}
	h.mu.Lock()
	if h.queue != nil {
		h.queue.group, h.queue.feature, h.queue.run, h.queue.starting = ids, f.Name, "", true
		if h.queue.tried == nil {
			h.queue.tried = map[string]bool{}
		}
		for _, id := range ids {
			h.queue.tried[id] = true
		}
	}
	h.mu.Unlock()
	h.trackRun("", ids) // claimed by the run's id when it reports (queueRunStatus)
	runID, err := h.startGroup(stepID, group, strings.Join(cuts, "\n"), strings.Join(feedback, "\n"))
	if err != nil {
		_, _ = h.withTrace(f.Name, func(t *trace.File, _ *trace.Index) (bool, error) {
			for _, id := range ids {
				t.SetPhase(id, stepID, trace.Phase{State: trace.Failed, Note: err.Error(), At: time.Now().UTC()})
			}
			return true, nil
		})
		h.endQueue("The open items stopped: " + err.Error())
		return
	}
	h.mu.Lock()
	if h.queue != nil && h.queue.starting {
		h.queue.run, h.queue.starting = runID, false
	}
	h.mu.Unlock()
	h.claimCover(runID)
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "spec.slice", RunID: runID, Step: stepID,
		Summary: fmt.Sprintf("%s: given %s of context slices, of the feature's %s", strings.Join(ids, ", "), tokensK(sliceTokens), tokensK(total)),
		Data:    map[string]any{"items": ids, "tokens": sliceTokens, "total": total}}))
	h.setStepStatus(stepID, "running", runID)
}

// phaseVerb is what a scoped run does to its items, per phase.
var phaseVerb = map[string]string{
	"clarify":   "Clarify only these requirements: rewrite each in EARS (keywords in capitals) and resolve its problems, asking where the answer is not in the spec. Change nothing else in spec.md.",
	"plan":      "Design only these requirements: add or update the design elements (### DES-###, with Satisfies) in plan.md and the data-model or contract entries they need. Change nothing else.",
	"tasks":     "Write tasks only for these requirements: tasks tagged [FR-…] [DES-…] in tasks.md, with at least one test task each. Change nothing else.",
	"implement": "Implement only these tasks, in order.",
	"verify":    "Verify only these requirements: run their tests and report each one.",
}

// startGroup starts the run of a group of open items.
func (h *Hub) startGroup(stepID string, group []trace.Item, slice, feedback string) (string, error) {
	h.prepareLibraries()
	h.mu.RLock()
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.RUnlock()
		return "", fmt.Errorf("no step %q", stepID)
	}
	st := h.wf.Steps[i]
	ids := make([]string, len(group))
	for k, it := range group {
		ids[k] = it.ID
	}
	q := workflow.Queue{}
	if st.Queue != nil {
		q = *st.Queue
	}
	o := workflow.StartOptions{Agent: h.agentName, Model: firstNonEmpty(h.wf.Model, h.model), Budget: workflow.ItemBudget(h.wf.Budget, q, len(group)), Retries: st.Retries,
		Title: st.Title + " · " + strings.Join(ids, ", "), Ask: group[0].Text}
	dir := h.specDir()
	if dir != h.root {
		o.Dir, o.AddDirs = dir, []string{h.root}
	}
	runner := h.runner
	h.mu.RUnlock()
	if runner == nil {
		return "", errors.New("no runner")
	}
	_, _ = h.writeAgentContext()
	prompt, err := h.composeGroup(stepID, group, slice, feedback)
	if err != nil {
		return "", err
	}
	o.Prompt = prompt
	o.Recompose = func(fb string) string {
		p, _ := h.composeGroup(stepID, group, slice, fb)
		return p
	}
	run, err := runner.Start(h.ctx, h.wf.ID, stepID, o)
	if err != nil {
		return "", err
	}
	h.mu.Lock()
	h.runs[run.Session.ID] = run
	h.mu.Unlock()
	go func() {
		<-run.Done()
		h.mu.Lock()
		delete(h.runs, run.Session.ID)
		h.mu.Unlock()
	}()
	return run.Session.ID, nil
}

// composeGroup is a scoped run's prompt: the step's instructions and
// context (rules, skills, tools), with its items and their context slices
// in place of the whole-phase Spec Kit command.
func (h *Hub) composeGroup(stepID string, group []trace.Item, slice, feedback string) (string, error) {
	root, err := h.need()
	if err != nil {
		return "", err
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	i := h.wf.Index(stepID)
	if i < 0 {
		return "", fmt.Errorf("no step %q", stepID)
	}
	w := *h.wf
	w.Steps = slices.Clone(h.wf.Steps)
	s := &w.Steps[i]
	project := h.profile.SpecProject
	var list []string
	for _, it := range group {
		list = append(list, "- "+it.ID+": "+it.Text)
	}
	s.Cmd = "Spec Kit, " + s.Title + ", for these items only:"
	s.Input = "\n" + strings.Join(list, "\n")
	g := []string{
		phaseVerb[stepID],
		"Work on no other item, even one that looks unfinished. Everything these items link to is below (from the feature's index); for anything else use the `spec_index` tool (outline, a section, an item) instead of reading the feature's documents whole.",
	}
	if stepID == "implement" {
		g = append(g, specReportGuide)
	}
	if stepID == "verify" {
		g = append(g, verifyReportGuide)
	}
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is): keep every file inside it.")
	}
	g = append(g, "You run without a person at the keyboard: where you would ask, make a reasonable assumption and say so.")
	s.Guide = strings.Join(g, "\n") + "\n\n## These items and what they link to\n" + slice
	libs, prof := rebased(project, h.libsFor(root, h.profile), h.profile)
	return workflow.Compose(&w, i, prof, libs, h.toolRefs(), feedback), nil
}

// specReportGuide: how Implement runs report each task (spec_report).
const specReportGuide = "For each task: build it, then run the build and the tests it names (or the project's tests for what you changed). " +
	"Then report it with the `spec_report` tool: the task id, outcome (done, partial or blocked), verified (true only when the build and those tests ran and passed), the evidence (the command and its result, e.g. \"mvn test: 14 passed\", or why it could not run) and the files you changed for it. " +
	"Tick it in tasks.md (`- [X]`) only when it is verified. A task counts as done only when it is reported verified and accepted."

// verifyReportGuide: how Verify runs report each requirement.
const verifyReportGuide = "For each requirement: run its tests (its test tasks below, and the tests of the code its tasks changed), and check its acceptance scenarios against the running behaviour where you can. " +
	"Then report it with the `spec_report` tool: the requirement id (FR-…), outcome (done when it holds, partial, or blocked), verified (true only when its tests ran and passed) and the evidence (the commands and their results). Change no code here: report what fails instead."

// verifyGuide is the Verify step's guide: every requirement with its test
// tasks and the code its tasks changed, from the feature's trace.
func verifyGuide(dir, project string) string {
	g := []string{"This is FlowWright's Verify step (after Spec Kit's Implement): it checks that every requirement of the current feature holds.", verifyReportGuide,
		"Read the feature's documents through `spec_index` (outline, a section, an item), not whole."}
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is).")
	}
	g = append(g, "You run without a person at the keyboard: where you would ask, make a reasonable assumption and say so.")
	if f, err := trace.Pick(dir, ""); err == nil {
		var items []trace.Item
		has := map[string]bool{}
		for _, d := range trace.Docs(dir, f) {
			has[d.Name] = true
			switch d.Name {
			case "spec.md":
				items = append(items, trace.Requirements(d)...)
			case "tasks.md":
				items = append(items, trace.Tasks(d)...)
			}
			items = append(items, trace.Designs(d)...)
		}
		if t, err := trace.Load(dir, f); err == nil { // the code links runs reported
			code := map[string][]string{}
			for _, it := range t.Items {
				code[it.ID] = it.Code
			}
			for i := range items {
				items[i].Code = code[items[i].ID]
			}
		}
		m := trace.Trace(items, has["plan.md"], has["tasks.md"])
		var rows []string
		for _, r := range m.Rows {
			line := "- " + r.ID + ": " + r.Text
			if len(r.Tests) > 0 {
				line += "\n  tests: " + strings.Join(r.Tests, ", ")
			} else {
				line += "\n  tests: none listed (find or write the check it needs, and say so)"
			}
			if len(r.Code) > 0 {
				line += "\n  code: " + strings.Join(r.Code, ", ")
			}
			rows = append(rows, line)
		}
		if len(rows) > 0 {
			g = append(g, "## The requirements of "+f.Name+"\n"+strings.Join(rows, "\n"))
		}
	}
	return strings.Join(g, "\n")
}

// ---- runs and their items ----

// trackRun records the items a run works on ("" = the scoped run being
// started; claimCover moves them to its id).
func (h *Hub) trackRun(runID string, ids []string) {
	h.mu.Lock()
	if h.runCover == nil {
		h.runCover = map[string][]string{}
	}
	h.runCover[runID] = ids
	h.mu.Unlock()
}

// claimCover gives the items of the scoped run being started to its id.
func (h *Hub) claimCover(runID string) {
	h.mu.Lock()
	if ids, ok := h.runCover[""]; ok {
		h.runCover[runID] = ids
		delete(h.runCover, "")
	}
	h.mu.Unlock()
}

// trackPhaseRun: a tracked step's own run (the whole phase) works on every
// open item.
func (h *Hub) trackPhaseRun(stepID, runID string) {
	var ids []string
	_, _ = h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		changed := false
		for _, it := range trace.QueueItems(*t, stepID) {
			p := it.PhaseOf(stepID)
			if trace.Closed(p.State) {
				continue
			}
			ids = append(ids, it.ID)
			changed = t.SetPhase(it.ID, stepID, trace.Phase{State: trace.Running, Run: runID, Runs: p.Runs + 1, At: time.Now().UTC().Truncate(time.Second)}) || changed
		}
		return changed, nil
	})
	h.trackRun(runID, ids)
}

// settleRun settles a run's items when it stops working (at its gate, or
// done): Clarify, Plan and Tasks by their checks; Implement's tasks by
// what the run reported (spec_report), else by their tick.
func (h *Hub) settleRun(stepID, runID, status string) {
	h.mu.Lock()
	ids := h.runCover[runID]
	if status != "paused" {
		delete(h.runCover, runID)
	}
	h.mu.Unlock()
	if len(ids) == 0 {
		return
	}
	now := time.Now().UTC().Truncate(time.Second)
	_, _ = h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		for _, id := range ids {
			var it trace.Item
			for _, x := range t.Items {
				if x.ID == id {
					it = x
				}
			}
			p := it.PhaseOf(stepID)
			if p.State != trace.Running {
				continue // reported, or acted on
			}
			np := trace.Phase{Run: runID, At: now}
			switch {
			case status == "cancelled" || status == "interrupted":
				np.State, np.Note = trace.Queued, "the run was "+status
			case stepID == "verify":
				np.State, np.Note = trace.Queued, "the run did not report it"
			case stepID != "implement":
				np.State = trace.Queued // the check decides (applyChecks)
			case it.Done:
				np.State, np.Note = trace.Review, "ticked, but the run did not report it verified"
			case status == "failed":
				np.State, np.Note = trace.Failed, "the run failed"
			default:
				np.State, np.Note = trace.Queued, "the run did not finish it"
			}
			t.SetPhase(id, stepID, np)
		}
		return true, nil
	})
}

// queueRunStatus takes a scoped run's status. It reports whether the run
// was one.
func (h *Hub) queueRunStatus(stepID, status, runID string) bool {
	h.mu.Lock()
	q := h.queue
	ours := q != nil && q.step == stepID && runID != "" && (q.run == runID || q.run == "" && q.starting)
	if ours && q.run == "" { // a run that reported before Start returned
		q.run, q.starting = runID, false
		if ids, ok := h.runCover[""]; ok {
			h.runCover[runID] = ids
			delete(h.runCover, "")
		}
	}
	h.mu.Unlock()
	if !ours {
		return false
	}
	if status == "running" {
		h.setStepStatus(stepID, "running", runID)
		return true
	}
	h.settleRun(stepID, runID, status)
	h.mu.Lock()
	if h.queue != nil {
		h.queue.run, h.queue.group = "", nil
		if status != "done" {
			h.queue.stop = true // a failed or stopped run stops the rest
		}
	}
	h.mu.Unlock()
	go h.queueNext()
	return true
}

// phaseRunStatus follows a tracked step's own run: its open items are
// running, then settled when it stops working.
func (h *Hub) phaseRunStatus(stepID, status, runID string) {
	if !isTracked(stepID) || runID == "" {
		return
	}
	h.mu.RLock()
	_, known := h.runCover[runID]
	h.mu.RUnlock()
	if status == "running" {
		if !known {
			h.trackPhaseRun(stepID, runID)
		}
		return
	}
	h.settleRun(stepID, runID, status)
}

// ---- spec_report ----

// SpecReport records what an Implement run reports about one task.
func (h *Hub) SpecReport(_ context.Context, r builtin.SpecReportArgs) (string, error) {
	a := h.activeRun()
	if a == nil {
		return "", errors.New("there is no Spec workflow run to report for")
	}
	stepID, runID := a.Session.Step, a.Session.ID
	if !reports(stepID) {
		return "", fmt.Errorf("only Implement and Verify report their items; in %s a check on the documents decides each one", stepID)
	}
	h.mu.RLock()
	covered := slices.Contains(h.runCover[runID], r.Item)
	auto := stepID == "verify" // Verify accepts verified requirements by itself (design §10, decision 4)
	if i := h.wf.Index(stepID); i >= 0 && h.wf.Steps[i].Queue != nil {
		auto = auto || h.wf.Steps[i].Queue.Auto
	}
	h.mu.RUnlock()
	if !covered {
		return "", fmt.Errorf("%s is not one of this run's items", r.Item)
	}
	p := trace.Phase{Run: runID, Verified: r.Verified, Evidence: strings.TrimSpace(r.Evidence), Files: r.Files, At: time.Now().UTC().Truncate(time.Second)}
	switch {
	case r.Outcome == "done" && r.Verified && auto:
		p.State, p.By = trace.Done, "the run's report (verified)"
	case r.Outcome == "done" && r.Verified:
		p.State, p.Note = trace.Review, "verified: accept it"
	case r.Outcome == "done":
		p.State, p.Note = trace.Review, "done, but not verified"
	case r.Outcome == "blocked":
		p.State, p.Note = trace.Failed, "blocked"
	default:
		p.State, p.Note = trace.Review, "partly done"
	}
	if _, err := h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		c := t.SetPhase(r.Item, stepID, p)
		return t.AddCode(r.Item, r.Files) || c, nil // the task's code links
	}); err != nil {
		return "", err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", RunID: runID, Step: stepID, Summary: "report " + r.Item})
	return fmt.Sprintf("Recorded %s: %s.", r.Item, firstNonEmpty(p.Note, p.By)), nil
}

// SpecWaiting is a tracked step's items that wait for a person: to review
// (accept or redo), or failed. Home lists them.
type SpecWaiting struct {
	Step   string `json:"step"`
	Title  string `json:"title"`
	Review int    `json:"review"`
	Failed int    `json:"failed"`
}

// SpecAttention lists the tracked steps with items waiting for a person.
func (h *Hub) SpecAttention() []SpecWaiting {
	out := []SpecWaiting{}
	if h.Root() == "" {
		return out
	}
	for _, step := range trace.Tracked {
		v, err := h.StepQueue(step)
		if err != nil || v.Error != "" || v.Approved {
			continue
		}
		w := SpecWaiting{Step: step, Title: step}
		h.mu.RLock()
		if i := h.wf.Index(step); i >= 0 {
			w.Title = h.wf.Steps[i].Title
		}
		h.mu.RUnlock()
		for _, x := range v.Items {
			switch x.State {
			case trace.Review:
				if !strings.HasPrefix(x.Note, "waiting") {
					w.Review++
				}
			case trace.Failed:
				w.Failed++
			}
		}
		if w.Review+w.Failed > 0 {
			out = append(out, w)
		}
	}
	return out
}

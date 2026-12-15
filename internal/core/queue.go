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
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"workflowstudio/internal/harness"
	"workflowstudio/internal/textutil"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/speckit"
	"workflowstudio/internal/trace"
	"workflowstudio/internal/workflow"
)

// queueState is a run of a tracked step's open items going on now: one
// group of items per run, several at once when they are [P] tasks and the
// step allows it (Queue.Parallel).
type queueState struct {
	step     string
	feature  string
	inflight map[string]*queueGroup // by key (StartOptions.Key)
	stop     bool                   // start no more groups
	tried    map[string]bool        // items run in this pass: each runs once per pass
	filling  bool                   // queueFill is choosing the next groups
	again    bool                   // a run ended while it was: look again before stopping
}

// queueGroup is one group of open items and its run.
type queueGroup struct {
	key      string
	run      string
	ids      []string
	parallel bool // every item is a [P] task
	end      func()
}

func (q *queueState) ids() []string {
	var out []string
	for _, g := range q.inflight {
		out = append(out, g.ids...)
	}
	sort.Strings(out)
	return out
}

// StepQueueItem is one item in a step's queue view.
type StepQueueItem struct {
	ID       string    `json:"id"`
	Text     string    `json:"text"`
	Phase    string    `json:"phase,omitempty"` // a task's phase in tasks.md
	Links    []string  `json:"links,omitempty"`
	Test     bool      `json:"test,omitempty"`
	P        bool      `json:"p,omitempty"`      // marked [P]: may run alongside other [P] tasks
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
	Parallel   int             `json:"parallel"` // runs of open [P] tasks at once (1: one at a time)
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

// isTracked: a step that tracks a feature's items (requirements, tasks).
// Only New feature's steps do: the other tracks reuse ids such as plan,
// implement and verify for their own work, which has no feature items.
func (h *Hub) isTracked(step string) bool {
	if !slices.Contains(trace.Tracked, step) {
		return false
	}
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.wf == nil || workflow.TrackOf(h.wf.ID) == workflow.TrackFeature
}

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
	changed := h.mergeTrace(dir, f, &t, now, at)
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
	v := StepQueueView{Step: stepID, Items: []StepQueueItem{}, Tracked: h.isTracked(stepID), Runs: q.Runs, Auto: q.Auto || stepID == "verify", Kind: "requirement",
		Reports: reports(stepID), ItemUSD: q.ItemUSD, ItemTokens: q.ItemTokens, Parallel: max(1, q.Parallel)}
	if stepID == "implement" {
		v.Kind = "task"
	}
	h.mu.RLock()
	if i := h.wf.Index(stepID); i >= 0 {
		v.Approved = h.wf.Steps[i].Status == "done"
	}
	if s := h.queue; s != nil && s.step == stepID {
		v.Running, v.Current, v.Stopping = true, s.ids(), s.stop
	}
	h.mu.RUnlock()
	if !v.Tracked {
		return v, nil
	}
	f, err := h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		items := trace.QueueItems(*t, stepID)
		for _, it := range items {
			p := it.PhaseOf(stepID)
			v.Items = append(v.Items, StepQueueItem{ID: it.ID, Text: it.Text, Phase: it.Phase, Links: it.Links, Test: it.Test, P: it.Parallel, Ticked: it.Done,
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
	if !h.isTracked(stepID) {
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
	if !h.isTracked(stepID) {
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
	h.wf.Steps[i].Queue = &workflow.Queue{Runs: runs, Auto: auto && stepID == "implement", ItemUSD: old.ItemUSD, ItemTokens: old.ItemTokens, Parallel: old.Parallel}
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
	if !h.isTracked(stepID) {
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

// SetQueueParallel sets how many runs of open [P] tasks may go at once
// (Implement; 1 = one at a time, at most workflow.MaxParallel).
func (h *Hub) SetQueueParallel(stepID string, n int) (StepQueueView, error) {
	if stepID != "implement" {
		return StepQueueView{}, errors.New("only Implement's [P] tasks run side by side")
	}
	if n < 1 || n > workflow.MaxParallel {
		return StepQueueView{}, fmt.Errorf("at once: 1 to %d", workflow.MaxParallel)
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
	q.Parallel = n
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
	if !h.isTracked(stepID) {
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
	h.queue = &queueState{step: stepID, inflight: map[string]*queueGroup{}, tried: map[string]bool{}}
	h.mu.Unlock()
	if !speckit.Status(h.specDir()).Initialized {
		h.endQueue("")
		return errors.New("this project is not set up for Spec Kit yet: use Set up Spec Kit on Spec workflow › Input first")
	}
	h.setStepStatus(stepID, "running", "")
	go h.queueFill()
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
	busy := h.queue != nil && h.queue.step == stepID && slices.Contains(h.queue.ids(), id)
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
		p = trace.Phase{State: trace.Done, By: h.me()}
	case "redo":
		p = trace.Phase{State: trace.Queued, Note: textutil.FirstNonEmpty(note, "run again"), By: "redo"}
	case "reopen":
		p = trace.Phase{State: trace.Queued}
	case "waive":
		if note == "" {
			return StepQueueView{}, errors.New("say why it is waived")
		}
		p = trace.Phase{State: trace.Waived, Note: note, By: h.me()}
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
	if a := map[string]string{"accept": harness.Accepted, "waive": harness.Waived}[action]; a != "" && h.harnessOn() {
		_, _, rec := h.recordFor(stepID)
		rule, _ := harness.Rule(stepID)
		_ = harness.Append(rec, harness.Entry{Step: stepID, Persona: rule.Lead, Person: p.By, Item: id, Action: a, Description: textutil.FirstNonEmpty(note, h.stepTitle(stepID)+": "+id+" "+a)})
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue " + action + " " + id})
	return h.StepQueue(stepID)
}

// ApproveQueue approves a tracked step once every item is done or waived:
// at its run's gate when one waits there, else directly.
func (h *Hub) ApproveQueue(stepID string) error { return h.ApproveQueueAs(stepID, "") }

// approveQueueAs is ApproveQueue as a named person ("" = git's user.name).
func (h *Hub) approveQueueAs(stepID, by string) error {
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
		return h.DecideAs(waiting, "approve", "", by)
	}
	if h.harnessOn() {
		if by = strings.TrimSpace(by); by == "" {
			by = h.me()
		}
		if err := h.recordDecision(stepID, "", "approve", fmt.Sprintf("All %d items done or waived", len(v.Items)), by); err != nil {
			return err
		}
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
		h.saveWorkflowNoted(h.root, h.wf)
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

// queueFill starts the next groups' runs: one at a time, or, for [P]
// tasks, as many at once as the step allows; it ends the run of open items
// when none is left and none is running.
func (h *Hub) queueFill() {
	h.mu.Lock()
	q := h.queue
	if q == nil {
		h.mu.Unlock()
		return
	}
	if q.filling {
		q.again = true // the filler looks again before it stops
		h.mu.Unlock()
		return
	}
	q.filling = true
	h.mu.Unlock()
	for h.fillOnce(q) {
	}
}

// fillOnce starts what can start now; it reports whether to look again (a
// run ended meanwhile).
func (h *Hub) fillOnce(q *queueState) bool {
	again := func() bool {
		h.mu.Lock()
		defer h.mu.Unlock()
		if q.again {
			q.again = false
			return true
		}
		q.filling = false
		return false
	}
	st := h.queueSettings(q.step)
	limit := max(1, min(st.Parallel, workflow.MaxParallel))
	for {
		h.mu.RLock()
		stop, n := q.stop, len(q.inflight)
		exclusive := false
		for _, g := range q.inflight {
			exclusive = exclusive || !g.parallel
		}
		tried := maps.Clone(q.tried)
		h.mu.RUnlock()
		if stop || exclusive || n >= limit {
			if n == 0 {
				h.endQueue(map[bool]string{true: "Stopped: the open items wait for you", false: ""}[stop])
				return false
			}
			return again()
		}
		g, err := h.nextQueueGroup(q, tried, st.Runs, n > 0, limit > 1)
		if err != nil || g == nil {
			if n == 0 {
				why := "Every open item has had its run: approve the phase when each one is done or waived"
				if err != nil {
					why = "The open items stopped: " + err.Error()
				}
				h.endQueue(why)
				return false
			}
			return again()
		}
	}
}

// nextQueueGroup picks the next group and starts its run; nil when there
// is none to start now (none left, or the next one must wait for the runs
// going on: only [P] tasks run alongside others).
func (h *Hub) nextQueueGroup(q *queueState, tried map[string]bool, runs string, busy, parallelOK bool) (*queueGroup, error) {
	stepID := q.step
	var group []trace.Item
	var cuts, feedback []string
	sliceTokens, total := 0, 0
	allP := false
	f, err := h.withTrace("", func(t *trace.File, x *trace.Index) (bool, error) {
		group = nextGroup(trace.QueueItems(*t, stepID), stepID, runs, t.Items, tried)
		if len(group) == 0 {
			return false, nil
		}
		allP = stepID == "implement" && parallelOK
		for _, it := range group {
			allP = allP && it.Parallel
		}
		if busy && !allP {
			group = nil // it runs alone, once the others are done
			return false, nil
		}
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
		return true, nil
	})
	if err != nil || len(group) == 0 {
		return nil, err
	}
	ids := make([]string, len(group))
	for i, it := range group {
		ids[i] = it.ID
	}
	// the run's own bridge token, so its tool calls say which run they
	// come from (runOf)
	g := &queueGroup{key: "spec:" + workflow.NewUUID(), ids: ids, parallel: allP}
	token, end := "", func() {}
	if h.Bridge != nil {
		token, end = h.Bridge.NewScope(g.key)
	}
	g.end = end
	h.mu.Lock()
	q.feature = f.Name
	q.inflight[g.key] = g
	for _, id := range ids {
		q.tried[id] = true
	}
	h.mu.Unlock()
	h.trackRun(g.key, ids)
	runID, err := h.startGroup(stepID, group, strings.Join(cuts, "\n"), strings.Join(feedback, "\n"), allP, token, g.key)
	if err != nil {
		_, _ = h.withTrace(f.Name, func(t *trace.File, _ *trace.Index) (bool, error) {
			for _, id := range ids {
				t.SetPhase(id, stepID, trace.Phase{State: trace.Failed, Note: err.Error(), At: time.Now().UTC()})
			}
			return true, nil
		})
		h.mu.Lock()
		delete(q.inflight, g.key)
		q.stop = true
		h.mu.Unlock()
		end()
		return nil, err
	}
	h.mu.Lock()
	g.run = runID
	h.mu.Unlock()
	h.claimCover(g.key, runID)
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "spec.slice", RunID: runID, Step: stepID,
		Summary: fmt.Sprintf("%s: given %s of context slices, of the feature's %s", strings.Join(ids, ", "), tokensK(sliceTokens), tokensK(total)),
		Data:    map[string]any{"items": ids, "tokens": sliceTokens, "total": total, "parallel": allP}}))
	h.setStepStatus(stepID, "running", runID)
	return g, nil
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
func (h *Hub) startGroup(stepID string, group []trace.Item, slice, feedback string, parallel bool, scope, key string) (string, error) {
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
	o := workflow.StartOptions{Agent: h.agentName, Model: textutil.FirstNonEmpty(h.wf.Model, h.model), Budget: workflow.ItemBudget(h.wf.Budget, q, len(group)), Retries: st.Retries,
		Title: st.Title + " · " + strings.Join(ids, ", "), Ask: group[0].Text, Parallel: parallel, Scope: scope, Key: key, ListTools: extension.SpecTools}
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
	// the step's persona (and its knowledge) shapes item runs as it does
	// the step's own
	extra, persona, used := h.personaPrompt(stepID)
	prompt, err := h.composeGroup(stepID, group, slice, feedback, extra)
	if err != nil {
		return "", err
	}
	o.Prompt = prompt
	o.Recompose = func(fb string) string {
		p, _ := h.composeGroup(stepID, group, slice, fb, extra)
		return p
	}
	run, err := runner.Start(h.ctx, h.wf.ID, stepID, o)
	if err != nil {
		return "", err
	}
	h.recordConsulted(stepID, run.Session.ID, persona, used)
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
func (h *Hub) composeGroup(stepID string, group []trace.Item, slice, feedback, extra string) (string, error) {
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
	if extra != "" {
		g = append(g, extra)
	}
	s.Guide = strings.Join(g, "\n") + "\n\n## These items and what they link to\n" + slice
	libs, prof := rebased(project, h.libsFor(root, h.profile), h.profile)
	return workflow.Compose(&w, i, prof, libs, h.toolRefs(), feedback), nil
}

// specReportGuide: how Implement runs report each task (spec_report).
var specReportGuide = "For each task: build it, then run the build and the tests it names (or the project's tests for what you changed). " +
	"Then report it with the `spec_report` tool (if it is not among your tools, " + builtin.HowToRun("spec_report") + "): the task id, outcome (done, partial or blocked), verified (true only when the build and those tests ran and passed), the evidence (the command and its result, e.g. \"mvn test: 14 passed\", or why it could not run) and the files you changed for it. " +
	"Tick it in tasks.md (`- [X]`) only when it is verified. A task counts as done only when it is reported verified and accepted."

// verifyReportGuide: how Verify runs report each requirement.
var verifyReportGuide = "For each requirement: run its tests (its test tasks below, and the tests of the code its tasks changed), and check its acceptance scenarios against the running behaviour where you can. " +
	"Then report it with the `spec_report` tool (if it is not among your tools, " + builtin.HowToRun("spec_report") + "): the requirement id (FR-…), outcome (done when it holds, partial, or blocked), verified (true only when its tests ran and passed) and the evidence (the commands and their results), tests (the tests you ran for it: test files or names) and coverage (the line coverage in percent of its code: the `coverage` tool with files set to the files its tasks changed gives it). A requirement with no tests named, or under the constitution's minimum coverage, is recorded as not verified. Change no product code, existing test or document here: you may add new test files (e.g. integration tests for a requirement that has none), and report what fails instead of fixing it."

// verifyGuide is the Verify step's guide: every requirement with its test
// tasks and the code its tasks changed, from the feature's trace.
// featureBaseline: a feature added to a project that has a baseline
// (Discover documented it) is added to the baseline once it is verified,
// so the next change starts from the code as it is.
const featureBaseline = "This project has a baseline (" + baselineDir + "/, written by Discover). When every requirement is verified, bring it up to date with the feature: add its requirements to " + baselineDir + "/requirements.md as EX- ids, each with the code units that do it and its tests; add its new code units to code-units/ and index.md; add its new terms to glossary.md; describe it in current-state.md; add to conventions.md only a pattern it introduced for the rest of the code to follow. Set commit.txt to the current commit when the feature is committed."

func verifyGuide(dir, project string) string {
	g := []string{"This is Workflow Studio's Verify step (after Spec Kit's Implement): it checks that every requirement of the current feature holds.", verifyReportGuide,
		"Read the feature's documents through `spec_index` (outline, a section, an item), not whole."}
	if min, ok := minCoverage(dir); ok {
		g = append(g, fmt.Sprintf("The constitution sets a minimum test coverage of %s%%: measure it with the `coverage` tool (files: the requirement's files) and report it for every requirement.", fmtPercent(min)))
	}
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is).")
	}
	g = append(g, "You run without a person at the keyboard: where you would ask, make a reasonable assumption and say so.")
	if fileExists(filepath.Join(dir, baselineDir, "requirements.md")) {
		g = append(g, featureBaseline)
	}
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

// trackRun records the items a run works on, by its id or (while it is
// being started) by its key; claimCover adds them under its id.
func (h *Hub) trackRun(runID string, ids []string) {
	h.mu.Lock()
	if h.runCover == nil {
		h.runCover = map[string][]string{}
	}
	h.runCover[runID] = ids
	h.mu.Unlock()
}

// claimCover gives the items recorded under a run's key to its id.
func (h *Hub) claimCover(key, runID string) {
	h.mu.Lock()
	if ids, ok := h.runCover[key]; ok {
		h.runCover[runID] = ids
		delete(h.runCover, key)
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

// queueRunStatus takes the status of a run of open items (found by the
// key it was started with). It reports whether the run was one.
func (h *Hub) queueRunStatus(stepID, status, runID string) bool {
	h.mu.RLock()
	q, runner := h.queue, h.runner
	h.mu.RUnlock()
	if q == nil || q.step != stepID || runID == "" || runner == nil {
		return false
	}
	r := runner.Lookup(runID)
	if r == nil || r.Key == "" {
		return false
	}
	h.mu.Lock()
	g := q.inflight[r.Key]
	if g != nil && g.run == "" {
		g.run = runID // it reported before Start returned
	}
	h.mu.Unlock()
	if g == nil {
		return false
	}
	h.claimCover(g.key, runID)
	if status == "running" {
		h.setStepStatus(stepID, "running", runID)
		return true
	}
	h.settleRun(stepID, runID, status)
	h.mu.Lock()
	delete(q.inflight, g.key)
	if status != "done" {
		q.stop = true // a failed or stopped run stops the rest (the others finish)
	}
	h.mu.Unlock()
	g.end()
	go h.queueFill()
	return true
}

// phaseRunStatus follows a tracked step's own run: its open items are
// running, then settled when it stops working.
func (h *Hub) phaseRunStatus(stepID, status, runID string) {
	if !h.isTracked(stepID) || runID == "" {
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
func (h *Hub) SpecReport(ctx context.Context, r builtin.SpecReportArgs) (string, error) {
	a := h.runOf(ctx)
	if a == nil {
		return "", errors.New("there is no Spec workflow run to report for")
	}
	stepID, runID := a.Session.Step, a.Session.ID
	if !reports(stepID) {
		return "", fmt.Errorf("only Implement and Verify report their items; in %s a check on the documents decides each one", stepID)
	}
	h.mu.RLock()
	covered := slices.Contains(h.runCover[runID], r.Item) || slices.Contains(h.runCover[a.Key], r.Item)
	auto := stepID == "verify" // Verify accepts verified requirements by itself (design §10, decision 4)
	if i := h.wf.Index(stepID); i >= 0 && h.wf.Steps[i].Queue != nil {
		auto = auto || h.wf.Steps[i].Queue.Auto
	}
	h.mu.RUnlock()
	if !covered {
		return "", fmt.Errorf("%s is not one of this run's items", r.Item)
	}
	p := trace.Phase{Run: runID, Verified: r.Verified, Evidence: strings.TrimSpace(r.Evidence), Files: r.Files, Tests: r.Tests, At: time.Now().UTC().Truncate(time.Second)}
	if r.Coverage >= 0 {
		p.Coverage = &r.Coverage
	}
	// Verify: a requirement is verified only by named tests that ran, at
	// the constitution's minimum coverage when it sets one (enforced here,
	// not left to the run)
	notMet := ""
	if stepID == "verify" && r.Outcome == "done" && r.Verified {
		notMet = h.verifyShortfall(r)
	}
	switch {
	case notMet != "":
		p.State, p.Note = trace.Failed, notMet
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
	if notMet != "" {
		return fmt.Sprintf("Recorded %s as not verified: %s. Report it as a defect (or a gap) in your summary.", r.Item, notMet), nil
	}
	return fmt.Sprintf("Recorded %s: %s.", r.Item, textutil.FirstNonEmpty(p.Note, p.By)), nil
}

// verifyShortfall is why a requirement Verify reported verified is not
// ("" when it is): no tests named, or coverage under the constitution's
// minimum.
func (h *Hub) verifyShortfall(r builtin.SpecReportArgs) string {
	if len(r.Tests) == 0 {
		return "no tests were named: a requirement is verified only by the tests that ran for it"
	}
	min, ok := minCoverage(h.specDir())
	switch {
	case !ok:
		return ""
	case r.Coverage < 0:
		return fmt.Sprintf("no coverage was reported: the constitution sets a minimum of %s%%", fmtPercent(min))
	case r.Coverage < min:
		return fmt.Sprintf("coverage %s%% is under the constitution's minimum of %s%%", fmtPercent(r.Coverage), fmtPercent(min))
	}
	return ""
}

// coverageRE finds the constitution's minimum coverage: "Minimum test
// coverage: 80%", "coverage of at least 85 %", "coverage >= 90%".
var coverageRE = []*regexp.Regexp{
	regexp.MustCompile(`(?i)minimum\s+(?:test\s+|line\s+|code\s+)?coverage[^\n\d%]{0,20}(\d{1,3}(?:\.\d+)?)\s*%`),
	regexp.MustCompile(`(?i)coverage[^\n\d%]{0,30}(?:at least|minimum(?: of)?|>=|≥|no less than)\s*(\d{1,3}(?:\.\d+)?)\s*%`),
}

// minCoverage is the minimum test coverage the project's constitution
// sets (ok false when it sets none).
func minCoverage(project string) (float64, bool) {
	b, err := os.ReadFile(filepath.Join(project, ".specify", "memory", "constitution.md"))
	if err != nil {
		return 0, false
	}
	for _, re := range coverageRE {
		if m := re.FindStringSubmatch(string(b)); m != nil {
			if f, err := strconv.ParseFloat(m[1], 64); err == nil && f > 0 && f <= 100 {
				return f, true
			}
		}
	}
	return 0, false
}

func fmtPercent(f float64) string { return strconv.FormatFloat(f, 'f', -1, 64) }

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
		if !h.isTracked(step) {
			continue // another track: no feature items
		}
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

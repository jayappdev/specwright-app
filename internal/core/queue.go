package core

// The Spec workflow queue (docs/design/2026-12-03-spec-traceability.md §4,
// M3): a step that runs one item per run instead of one run over
// everything. Implement goes first: one task per run, each given only its
// task, the requirements and design elements it links to (the context
// slice, from the index), and spec_index for anything else.
//
// The item states live in the feature's trace.json (trace/queue.go). Item
// runs are ordinary step runs; in "item" review mode each waits at the
// run's own gate (approve: done; request changes: redo with the feedback;
// reject: failed). The phase is approved from the queue only when every
// item is done or waived.

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"codegen/internal/bus"
	"codegen/internal/speckit"
	"codegen/internal/trace"
	"codegen/internal/workflow"
)

// queueState is the queue running now (one at a time, like step runs).
type queueState struct {
	step    string
	feature string
	run     string // the current item's run
	item    string
	stop    bool // stop after the current item
	// starting: an item's run is being started; the first run status of
	// this step is its (a quick run can end before Start returns)
	starting bool
}

// StepQueueItem is one item in a step's queue view.
type StepQueueItem struct {
	ID     string    `json:"id"`
	Text   string    `json:"text"`
	Phase  string    `json:"phase,omitempty"` // the task's phase in tasks.md
	Links  []string  `json:"links,omitempty"`
	Test   bool      `json:"test,omitempty"`
	Ticked bool      `json:"ticked,omitempty"` // [X] in tasks.md
	State  string    `json:"state"`
	Run    string    `json:"run,omitempty"`
	Runs   int       `json:"runs,omitempty"`
	Note   string    `json:"note,omitempty"`
	By     string    `json:"by,omitempty"`
	At     time.Time `json:"at,omitzero"`
}

// StepQueueView is a step's queue for the step page.
type StepQueueView struct {
	Step      string      `json:"step"`
	Supported bool        `json:"supported"` // the step can run as a queue (Implement, for now)
	On        bool        `json:"on"`
	Mode      string      `json:"mode"`
	Feature   string      `json:"feature,omitempty"`
	Items     []StepQueueItem `json:"items"`
	Open      int         `json:"open"`     // not done or waived
	Complete  bool        `json:"complete"` // every item done or waived: the phase can be approved
	Running   bool        `json:"running"`  // the queue is running
	Current   string      `json:"current,omitempty"`
	Stopping  bool        `json:"stopping,omitempty"`
	Approved  bool        `json:"approved"` // the step is done
	Error     string      `json:"error,omitempty"`
}

// queuePhases are the steps that can run as a queue.
var queuePhases = []string{"implement"}

// defaultQueueMode is each phase's review mode (design §10, decision 4).
var defaultQueueMode = map[string]string{"implement": "item"}

// withTrace runs fn on a feature's trace, brought up to date with its
// documents, and saves it when fn (or the update) changed it.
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
	t, err := trace.Load(dir, f)
	if err != nil {
		return f, err
	}
	at := time.Now().UTC().Truncate(time.Second)
	changed := trace.Merge(&t, now, at)
	changed = trace.SyncDone(&t, at) || changed
	if fn != nil {
		c, err := fn(&t, x)
		if err != nil {
			return f, err
		}
		changed = changed || c
	}
	if changed {
		return f, trace.Save(dir, f, t)
	}
	return f, nil
}

// StepQueue is a step's queue: its items and where each stands.
func (h *Hub) StepQueue(stepID string) (StepQueueView, error) {
	v := StepQueueView{Step: stepID, Items: []StepQueueItem{}, Supported: slices.Contains(queuePhases, stepID), Mode: defaultQueueMode[stepID]}
	h.mu.RLock()
	if i := h.wf.Index(stepID); i >= 0 {
		if q := h.wf.Steps[i].Queue; q != nil {
			v.On, v.Mode = q.On, firstNonEmpty(q.Mode, v.Mode)
		}
		v.Approved = h.wf.Steps[i].Status == "done"
	}
	if q := h.queue; q != nil && q.step == stepID {
		v.Running, v.Current, v.Stopping = true, q.item, q.stop
	}
	h.mu.RUnlock()
	if !v.Supported {
		return v, nil
	}
	f, err := h.withTrace("", func(t *trace.File, _ *trace.Index) (bool, error) {
		items := trace.QueueItems(*t, stepID)
		for _, it := range items {
			p := it.PhaseOf(stepID)
			v.Items = append(v.Items, StepQueueItem{ID: it.ID, Text: it.Text, Phase: it.Phase, Links: it.Links, Test: it.Test, Ticked: it.Done,
				State: p.State, Run: p.Run, Runs: p.Runs, Note: p.Note, By: p.By, At: p.At})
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

// SetStepQueue turns a step's queue on or off and sets its review mode.
func (h *Hub) SetStepQueue(stepID string, on bool, mode string) (StepQueueView, error) {
	if !slices.Contains(queuePhases, stepID) {
		return StepQueueView{}, fmt.Errorf("%s cannot run as a queue yet", stepID)
	}
	if mode == "" {
		mode = defaultQueueMode[stepID]
	}
	if !slices.Contains(workflow.QueueModes, mode) {
		return StepQueueView{}, fmt.Errorf("the review mode is item, batch or auto, not %q", mode)
	}
	h.mu.Lock()
	if q := h.queue; q != nil && q.step == stepID && !on {
		h.mu.Unlock()
		return StepQueueView{}, errors.New("the queue is running: stop it first")
	}
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.Unlock()
		return StepQueueView{}, fmt.Errorf("no step %q", stepID)
	}
	h.wf.Steps[i].Queue = &workflow.Queue{On: on, Mode: mode}
	err := workflow.Save(h.root, h.wf)
	h.mu.Unlock()
	if err != nil {
		return StepQueueView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue"})
	return h.StepQueue(stepID)
}

// RunQueue starts (or resumes) a step's queue: its items run one after
// another, each in its own run.
func (h *Hub) RunQueue(stepID string) error {
	if _, err := h.need(); err != nil {
		return err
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
	case h.wf.Steps[i].Queue == nil || !h.wf.Steps[i].Queue.On:
		h.mu.Unlock()
		return fmt.Errorf("%s does not run as a queue", h.wf.Steps[i].Title)
	case i > 0 && h.wf.Steps[i-1].Status != "done":
		h.mu.Unlock()
		return fmt.Errorf("cannot run %s: %s is not approved yet", h.wf.Steps[i].Title, h.wf.Steps[i-1].Title)
	case h.queue != nil:
		h.mu.Unlock()
		return errors.New("a queue is already running")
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

// StopQueue stops a step's queue after the item running now.
func (h *Hub) StopQueue(stepID string) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if q := h.queue; q != nil && q.step == stepID {
		q.stop = true
		return nil
	}
	return errors.New("the queue is not running")
}

// QueueItemAction acts on one item: accept (done), redo (queued again,
// with feedback for its next run), waive (left out, with a reason), or
// reopen (queued again).
func (h *Hub) QueueItemAction(stepID, id, action, note string) (StepQueueView, error) {
	h.mu.RLock()
	busy := h.queue != nil && h.queue.step == stepID && h.queue.item == id
	h.mu.RUnlock()
	if busy {
		return StepQueueView{}, fmt.Errorf("%s is running: wait for its run, or answer it at its gate", id)
	}
	note = strings.TrimSpace(note)
	var p trace.Phase
	switch action {
	case "accept":
		p = trace.Phase{State: trace.Done, By: "you"}
	case "redo":
		p = trace.Phase{State: trace.Queued, Note: firstNonEmpty(note, "run again")}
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
		old := trace.Item{}
		for _, it := range t.Items {
			if it.ID == id {
				old = it
			}
		}
		if old.ID == "" {
			return false, fmt.Errorf("no item %s", id)
		}
		p.Run = old.PhaseOf(stepID).Run
		return t.SetPhase(id, stepID, p), nil
	}); err != nil {
		return StepQueueView{}, err
	}
	h.Bus.Publish(bus.Event{Type: "workflow.changed", Step: stepID, Summary: "queue " + action + " " + id})
	return h.StepQueue(stepID)
}

// ApproveQueue approves a queued step: only when every item is done or
// waived (design §3.4).
func (h *Hub) ApproveQueue(stepID string) error {
	v, err := h.StepQueue(stepID)
	if err != nil {
		return err
	}
	if v.Running {
		return errors.New("the queue is running")
	}
	if !v.Complete {
		return fmt.Errorf("%d item%s still open: each must be done or waived before the phase is approved", v.Open, map[bool]string{true: "", false: "s"}[v.Open == 1])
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

// endQueue ends the queue: the step waits (for more runs, or for the
// phase's approval).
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

// queueNext starts the next item's run, or ends the queue.
func (h *Hub) queueNext() {
	h.mu.RLock()
	q := h.queue
	var stop bool
	var stepID string
	if q != nil {
		stop, stepID = q.stop, q.step
	}
	h.mu.RUnlock()
	if q == nil {
		return
	}
	if stop {
		h.endQueue("Stopped: the queue waits for you")
		return
	}
	var next trace.Item
	var slice, feedback string
	var sliceTokens, total int
	f, err := h.withTrace("", func(t *trace.File, x *trace.Index) (bool, error) {
		it, ok := trace.Next(trace.QueueItems(*t, stepID), stepID)
		if !ok {
			return false, nil
		}
		next = it
		feedback = it.PhaseOf(stepID).Note
		if strings.HasPrefix(feedback, "changed since") || feedback == "run again" {
			feedback = ""
		}
		s, n, err := x.Slice(it.ID)
		if err != nil {
			return false, err
		}
		slice, sliceTokens, total = s, n, x.Total()
		return false, nil
	})
	if err != nil {
		h.endQueue("The queue stopped: " + err.Error())
		return
	}
	if next.ID == "" {
		h.endQueue("Every item has run: approve the phase when each one is done or waived")
		return
	}
	_, _ = h.withTrace(f.Name, func(t *trace.File, _ *trace.Index) (bool, error) {
		runs := next.PhaseOf(stepID).Runs + 1
		return t.SetPhase(next.ID, stepID, trace.Phase{State: trace.Running, Runs: runs, At: time.Now().UTC().Truncate(time.Second)}), nil
	})
	h.mu.Lock()
	if h.queue != nil {
		h.queue.item, h.queue.feature, h.queue.run, h.queue.starting = next.ID, f.Name, "", true
	}
	h.mu.Unlock()
	runID, err := h.startItem(stepID, next, slice, feedback)
	if err != nil {
		_, _ = h.withTrace(f.Name, func(t *trace.File, _ *trace.Index) (bool, error) {
			return t.SetPhase(next.ID, stepID, trace.Phase{State: trace.Failed, Note: err.Error(), At: time.Now().UTC()}), nil
		})
		h.endQueue("The queue stopped: " + err.Error())
		return
	}
	h.mu.Lock()
	if h.queue != nil && h.queue.starting && h.queue.item == next.ID {
		h.queue.run, h.queue.starting = runID, false
	}
	h.mu.Unlock()
	_ = h.Store.Append(h.Bus.Publish(bus.Event{Type: "spec.slice", RunID: runID, Step: stepID,
		Summary: fmt.Sprintf("%s: given its context slice, %s of the feature's %s (the task, its requirements and design elements)", next.ID, tokensK(sliceTokens), tokensK(total)),
		Data:    map[string]any{"item": next.ID, "tokens": sliceTokens, "total": total}}))
	h.setStepStatus(stepID, "running", runID)
}

// startItem starts one item's run.
func (h *Hub) startItem(stepID string, it trace.Item, slice, feedback string) (string, error) {
	h.prepareLibraries()
	h.mu.RLock()
	i := h.wf.Index(stepID)
	if i < 0 {
		h.mu.RUnlock()
		return "", fmt.Errorf("no step %q", stepID)
	}
	st := h.wf.Steps[i]
	mode := defaultQueueMode[stepID]
	if st.Queue != nil && st.Queue.Mode != "" {
		mode = st.Queue.Mode
	}
	o := workflow.StartOptions{Agent: h.agentName, Model: firstNonEmpty(h.wf.Model, h.model), Budget: h.wf.Budget, Retries: st.Retries, Gate: mode == "item",
		Title: st.Title + " · " + it.ID, Ask: it.Text}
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
	prompt, err := h.composeItem(stepID, it, slice, feedback)
	if err != nil {
		return "", err
	}
	o.Prompt = prompt
	o.Recompose = func(fb string) string {
		p, _ := h.composeItem(stepID, it, slice, fb)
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

// composeItem is one item's prompt: the step's instructions and context
// (rules, skills, tools), with the item and its context slice in place of
// the whole-list Spec Kit command.
func (h *Hub) composeItem(stepID string, it trace.Item, slice, feedback string) (string, error) {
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
	s.Cmd = "Implement one task of this Spec Kit feature:"
	s.Input = it.ID + " — " + it.Text
	g := []string{
		"You implement ONLY " + it.ID + ". This replaces the whole-list /speckit-implement: do not work on any other task, even one that looks unfinished.",
		"Everything this task links to is below (its requirements and design elements, from the feature's index). For anything else, use the `spec_index` tool (outline, a section, an item) instead of reading spec.md, plan.md or tasks.md whole.",
		"Build it; run the build and the tests the task names (or the project's tests for what you changed) and fix what fails.",
		"When it is done and they pass, tick it in tasks.md: change `- [ ] " + it.ID + "` to `- [X] " + it.ID + "`, and change nothing else in that file. If you cannot finish it, leave it unticked and say why.",
	}
	if project != "" {
		g = append(g, "Your working directory is the project folder `"+project+"/` (where `.specify/` is): keep every file inside it.")
	}
	g = append(g, "You run without a person at the keyboard: where you would ask, make a reasonable assumption and say so.")
	s.Guide = strings.Join(g, "\n") + "\n\n## This task and what it links to\n" + slice
	libs, prof := rebased(project, h.libsFor(root, h.profile), h.profile)
	return workflow.Compose(&w, i, prof, libs, h.toolRefs(), feedback), nil
}

// queueRunStatus takes a queued item's run status: the item's state, and
// the next item when the run is over. It reports whether the run was one.
func (h *Hub) queueRunStatus(stepID, status, runID string) bool {
	h.mu.Lock()
	q := h.queue
	ours := q != nil && q.step == stepID && runID != "" && (q.run == runID || q.run == "" && q.starting)
	var item, feature string
	if ours {
		q.run, q.starting = runID, false // a run that reported before Start returned
		item, feature = q.item, q.feature
	}
	mode := defaultQueueMode[stepID]
	if i := h.wf.Index(stepID); i >= 0 && h.wf.Steps[i].Queue != nil && h.wf.Steps[i].Queue.Mode != "" {
		mode = h.wf.Steps[i].Queue.Mode
	}
	h.mu.Unlock()
	if !ours {
		return false
	}
	now := time.Now().UTC().Truncate(time.Second)
	set := func(p trace.Phase) {
		p.Run, p.At = runID, now
		_, _ = h.withTrace(feature, func(t *trace.File, _ *trace.Index) (bool, error) { return t.SetPhase(item, stepID, p), nil })
	}
	switch status {
	case "running":
		set(trace.Phase{State: trace.Running})
		h.setStepStatus(stepID, "running", runID)
		return true
	case "paused":
		set(trace.Phase{State: trace.Review, Note: "waiting for your approval at the run's gate"})
		h.setStepStatus(stepID, "paused", runID)
		return true
	case "done":
		switch mode {
		case "item":
			set(trace.Phase{State: trace.Done, By: "you"})
		case "auto":
			if h.ticked(feature, item) {
				set(trace.Phase{State: trace.Done, By: "the done check (ticked in tasks.md)"})
			} else {
				set(trace.Phase{State: trace.Review, Note: "the run ended but did not tick it in tasks.md"})
			}
		default:
			set(trace.Phase{State: trace.Review})
		}
	case "failed":
		set(trace.Phase{State: trace.Failed, Note: "the run failed or was rejected"})
	default: // cancelled, interrupted
		set(trace.Phase{State: trace.Queued, Note: "the run was " + status})
	}
	h.mu.Lock()
	if h.queue != nil {
		h.queue.run, h.queue.item = "", ""
		if status != "done" {
			h.queue.stop = true // a failed or stopped item stops the queue
		}
	}
	h.mu.Unlock()
	go h.queueNext()
	return true
}

// ticked reports whether a task is ticked [X] in tasks.md now.
func (h *Hub) ticked(feature, id string) bool {
	done := false
	_, _ = h.withTrace(feature, func(t *trace.File, _ *trace.Index) (bool, error) {
		for _, it := range t.Items {
			if it.ID == id {
				done = it.Done
			}
		}
		return false, nil
	})
	return done
}

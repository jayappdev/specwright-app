package core

import (
	"strings"
	"testing"
	"time"

	"flowwright/internal/store"
)

// A Copilot step costs its runs times what a run of its model costs:
// 1 with nothing known, the Settings multiplier, then the history.
func TestStepEstimate(t *testing.T) {
	stubCopilotMult(t, map[string]float64{"gpt-cheap": 0.5})
	h, ws := newHub(t)
	h.mu.Lock()
	h.agentName, h.model = "copilot", "gpt-x"
	h.mu.Unlock()
	e, err := h.StepEstimate("clarify")
	if err != nil {
		t.Fatal(err)
	}
	// Clarify: 1 run + 2 reviews (Architect, QA), 1 each
	if e.Unit != "premium" || e.Low != 3 || e.High != 3 || !strings.Contains(strings.Join(e.Runs, "; "), "2 reviews") {
		t.Fatalf("%+v", e)
	}
	if err := h.SaveModelMultipliers(map[string]float64{"gpt-x": 2, "gone": 0}); err != nil {
		t.Fatal(err)
	}
	if m := h.ModelMultipliers(); len(m) != 1 {
		t.Fatalf("0 removes: %v", m)
	}
	if e, _ := h.StepEstimate("clarify"); e.Low != 6 || !strings.Contains(e.Basis, "multiplier") {
		t.Fatalf("multiplier: %+v", e)
	}
	for i := 0; i < historyRuns; i++ {
		_ = h.Store.Ledger(store.LedgerEntry{At: time.Now(), Workspace: ws, Agent: "copilot", Model: "gpt-x", State: "done", Usage: store.Usage{PremiumRequests: 1}})
	}
	_ = h.Store.Ledger(store.LedgerEntry{At: time.Now(), Workspace: ws, Agent: "copilot", Model: "gpt-x", State: "cancelled", Usage: store.Usage{PremiumRequests: 9}})
	if e, _ := h.StepEstimate("clarify"); e.Low != 3 || !strings.Contains(e.Basis, "average of your last 3 runs") {
		t.Fatalf("history wins, stopped runs left out: %+v", e)
	}
	w, err := h.EstimateWorkflow()
	if err != nil || len(w.Steps) == 0 || w.Low < 3 || w.Unit != "premium" {
		t.Fatalf("%+v %v", w, err)
	}
	// Claude with no history: not known
	h.mu.Lock()
	h.agentName = "claude"
	h.mu.Unlock()
	if e, _ := h.StepEstimate("clarify"); e.Unit != "" {
		t.Fatalf("no history, no guess: %+v", e)
	}
}

func stubCopilotMult(t *testing.T, m map[string]float64) {
	old := copilotMultipliers
	copilotMultipliers = func() map[string]float64 { return m }
	t.Cleanup(func() { copilotMultipliers = old })
}

// The multiplier Copilot recorded for a model counts when Settings has
// none; the workflow's total is the sum of its rows as shown.
func TestEstimateCopilotRecorded(t *testing.T) {
	stubCopilotMult(t, map[string]float64{"gpt-cheap": 0.4})
	h, _ := newHub(t)
	h.mu.Lock()
	h.agentName, h.model = "copilot", "gpt-cheap"
	h.mu.Unlock()
	e, _ := h.StepEstimate("clarify")
	if e.Low != 1 || !strings.Contains(e.Basis, "as Copilot recorded it") { // 3 runs × 0.4, rounded
		t.Fatalf("%+v", e)
	}
	w, err := h.EstimateWorkflow()
	if err != nil {
		t.Fatal(err)
	}
	var low, high float64
	for _, s := range w.Steps {
		low, high = low+s.Low, high+s.High
	}
	if w.Low != low || w.High != high {
		t.Fatalf("total %v–%v, rows add up to %v–%v", w.Low, w.High, low, high)
	}
}

// What the workflow spent: every run of it (a rejected one and its rerun
// too), from when it was last started over; other workflows' runs not.
func TestWorkflowSpend(t *testing.T) {
	h, ws := newHub(t)
	h.mu.RLock()
	id := h.wf.ID
	h.mu.RUnlock()
	save := func(rid, wf string, at time.Time, p int) {
		if err := h.Store.SaveRun(store.Run{ID: rid, Workspace: ws, Workflow: wf, Step: "plan", State: "done", Started: at, Usage: store.Usage{PremiumRequests: p}}); err != nil {
			t.Fatal(err)
		}
	}
	old := time.Now().Add(-time.Hour)
	save("r1", id, old, 2) // rejected, then
	save("r2", id, old.Add(time.Minute), 1)
	save("r3", "other", old, 5)
	s, err := h.WorkflowSpend()
	if err != nil || s.Runs != 2 || s.PremiumRequests != 3 {
		t.Fatalf("%+v %v", s, err)
	}
	if err := h.ResetWorkflow(); err != nil {
		t.Fatal(err)
	}
	save("r4", id, time.Now().Add(time.Second), 1)
	if s, _ := h.WorkflowSpend(); s.Runs != 1 || s.PremiumRequests != 1 {
		t.Fatalf("after starting over: %+v", s)
	}
}

// Estimates are read under h.mu while other parts of the app take it to
// write. A second read lock on the way (harnessOn did that) deadlocks as soon
// as a writer queues between the two, which happened about once in ten test
// runs; with writers hammering the lock it happens at once.
func TestStepEstimateWithWritersWaiting(t *testing.T) {
	h, _ := newHub(t)
	stop := make(chan struct{})
	go func() {
		for {
			select {
			case <-stop:
				return
			default:
				h.mu.Lock()
				//lint:ignore SA2001 taking and giving back the lock is the point
				h.mu.Unlock()
			}
		}
	}()
	done := make(chan struct{})
	go func() {
		defer close(done)
		for end := time.Now().Add(300 * time.Millisecond); time.Now().Before(end); {
			if _, err := h.StepEstimate("clarify"); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	select {
	case <-done:
		close(stop)
	case <-time.After(10 * time.Second):
		// t.Fatal would wait for the hub's cleanup, which needs the same
		// lock; a panic ends the run now and prints every goroutine.
		panic("StepEstimate deadlocked: something under h.mu takes the read lock again")
	}
}

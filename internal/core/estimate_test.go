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

package core

import (
	"testing"

	"workflowstudio/internal/flow"
)

// The help page shows the very tables the totals use: every step that
// counts hours, and the flow estimate.
func TestHoursSavedRules(t *testing.T) {
	h, _ := newHub(t)
	r := h.HoursSavedRules()
	if len(r.StepHours) != len(HoursSaved) {
		t.Fatalf("every step that counts is listed: %+v", r.StepHours)
	}
	total := 0.0
	for _, s := range r.StepHours {
		if s.Hours != HoursSaved[s.Step] {
			t.Fatalf("%s: %v", s.Step, s.Hours)
		}
		total += s.Hours
	}
	if total != 26 {
		t.Fatalf("one feature end to end: %v h", total)
	}
	f := flow.Flow{Nodes: []flow.Node{{Type: "context"}, {Type: "ai"}, {Type: "tool"}, {Type: "output"}, {Type: "input"}}}
	if got := f.EstimatedMinutes(); got != 50 || r.FlowStepMinutes["ai"] != 20 {
		t.Fatalf("the estimate: %d", got)
	}
	f.MinutesSaved = 90
	if f.EstimatedMinutes() != 90 {
		t.Fatal("the owner's figure wins")
	}
}

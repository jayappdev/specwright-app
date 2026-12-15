package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Review time is taken off for the net figure; the team's hours per step
// replace the defaults; an Ask AI answer counts only when its asker says it
// saved time.
func TestHoursNetTeamAndSelf(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	now := time.Now()
	for _, e := range []store.LedgerEntry{
		{At: now.Add(-3 * time.Minute), RunID: "f1", Workspace: root, Workflow: "flow:triage", Step: "flow", State: "done", MinutesSaved: 600, MinutesEach: 50, Units: 12, MinutesFrom: "owner", ReviewMinutes: 120},
		{At: now.Add(-2 * time.Minute), RunID: "w1", Workspace: root, Workflow: "spec", Step: "specify", State: "done"},
		{At: now.Add(-1 * time.Minute), RunID: "a1", Workspace: root, Workflow: PlaygroundStep, Step: PlaygroundStep, State: "done"},
	} {
		if err := h.Store.Ledger(e); err != nil {
			t.Fatal(err)
		}
	}

	// team hours: specify 3 h → 5 h
	r, err := h.SaveStepHours(map[string]float64{"specify": 5})
	if err != nil {
		t.Fatal(err)
	}
	if r.StepHours[1].Hours != 5 || r.Defaults[1].Hours != 3 || r.SetAt.IsZero() {
		t.Fatalf("%+v", r)
	}
	if _, err := h.SaveStepHours(map[string]float64{"lunch": 1}); err == nil {
		t.Fatal("not a step")
	}
	if _, err := h.SaveStepHours(map[string]float64{"plan": -1}); err == nil {
		t.Fatal("negative hours")
	}

	// Ask AI: nothing until reported
	if rh, _ := h.RunHoursSaved("a1"); !rh.Ask || rh.Hours != 0 {
		t.Fatalf("%+v", rh)
	}
	rh, err := h.ReportTimeSaved("a1", 30)
	if err != nil || rh.Hours != 0.5 || rh.From != "self" || !strings.Contains(rh.How, "30 min") {
		t.Fatalf("%+v %v", rh, err)
	}
	if _, err := h.ReportTimeSaved("f1", 30); err == nil {
		t.Fatal("only Ask AI answers")
	}
	if _, err := h.ReportTimeSaved("a1", 9999); err == nil {
		t.Fatal("over the limit")
	}

	m, err := h.Metrics()
	if err != nil {
		t.Fatal(err)
	}
	// 10 (flow) + 5 (specify, the team's) + 0.5 (self-reported)
	if m.AllTime.HoursSaved != 15.5 || m.HoursSelf != 0.5 || m.Flows.HoursReview != 2 || m.PerStep[1].Hours != 5 {
		t.Fatalf("all %v self %v review %v", m.AllTime.HoursSaved, m.HoursSelf, m.Flows.HoursReview)
	}
	rows, _ := h.MetricsRows(MetricsRange{})
	sum, review := 0.0, 0.0
	for _, r := range rows {
		sum += r.Hours
		review += r.ReviewHours
		if r.RunID == "f1" && !strings.Contains(r.HoursHow, "less 120 min of review: 8 h net") {
			t.Errorf("%q", r.HoursHow)
		}
	}
	if sum != 15.5 || review != 2 {
		t.Fatalf("rows: %v h, %v review", sum, review)
	}

	// taken back, and the defaults again
	if rh, _ := h.ReportTimeSaved("a1", 0); rh.Hours != 0 {
		t.Fatalf("%+v", rh)
	}
	if r, _ := h.SaveStepHours(nil); r.StepHours[1].Hours != 3 || r.SetBy != "" {
		t.Fatalf("%+v", r)
	}
}

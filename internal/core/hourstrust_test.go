package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/store"
)

// Each flow run's hours can be traced: where its minutes came from and what
// they were multiplied by; Metrics splits owner-set from estimated hours.
func TestHoursTraceable(t *testing.T) {
	h, _ := newHub(t)
	root := h.Root()
	now := time.Now()
	for _, e := range []store.LedgerEntry{
		{At: now.Add(-4 * time.Minute), RunID: "r1", Workspace: root, Workflow: "flow:triage", Step: "flow", State: "done", MinutesSaved: 600, MinutesEach: 50, Units: 12, MinutesFrom: "estimate"},
		{At: now.Add(-3 * time.Minute), RunID: "r2", Workspace: root, Workflow: "flow:report", Step: "flow", State: "done", MinutesSaved: 30, MinutesEach: 30, Units: 1, MinutesFrom: "owner"},
		{At: now.Add(-2 * time.Minute), RunID: "r3", Workspace: root, Workflow: "flow:report", Step: "flow", State: "failed", MinutesEach: 30, Units: 1, MinutesFrom: "owner"},
		{At: now.Add(-1 * time.Minute), RunID: "r4", Workspace: root, Workflow: "flow:old", Step: "flow", State: "done", MinutesSaved: 60}, // before the parts were kept
		{At: now, RunID: "r5", Workspace: root, Workflow: "spec", Step: "analyze", State: "done"},
	} {
		if err := h.Store.Ledger(e); err != nil {
			t.Fatal(err)
		}
	}
	m, err := h.Metrics()
	if err != nil {
		t.Fatal(err)
	}
	if m.Flows.HoursEstimated != 10 || m.Flows.HoursOwnerSet != 0.5 || m.Flows.HoursSaved != 11.5 {
		t.Fatalf("owner-set %v, estimated %v, all %v", m.Flows.HoursOwnerSet, m.Flows.HoursEstimated, m.Flows.HoursSaved)
	}
	for _, f := range m.Flows.Top {
		if f.Flow == "report" && (f.MinutesFrom != "owner" || f.MinutesEach != 30) {
			t.Fatalf("the report flow's latest run: %+v", f)
		}
	}
	analyze := false
	for _, p := range m.PerStep {
		analyze = analyze || p.Step == "analyze"
	}
	if !analyze {
		t.Fatal("the step chart lists Analyze, which counts")
	}

	rows, err := h.MetricsRows(MetricsRange{})
	if err != nil {
		t.Fatal(err)
	}
	how := map[string]string{}
	for _, r := range rows {
		how[r.Name+"/"+r.State+"/"+r.Step] = r.HoursHow
	}
	for k, want := range map[string]string{
		"triage/done/flow":   "50 min × 12 items = 600 min = 10 h, estimated from the flow's steps",
		"report/done/flow":   "30 min = 0.5 h, set by the flow's owner",
		"report/failed/flow": "the run did not finish (failed): 0 h",
		"old/done/flow":      "60 min = 1 h",
	} {
		if how[k] != want {
			t.Errorf("%s: %q, want %q", k, how[k], want)
		}
	}
	if rh, err := h.RunHoursSaved("r1"); err != nil || !rh.Found || rh.Hours != 10 || rh.From != "estimate" || !strings.Contains(rh.How, "× 12 items") {
		t.Fatalf("one run's hours: %+v %v", rh, err)
	}
	if rh, _ := h.RunHoursSaved("nope"); rh.Found {
		t.Fatal("a run with no usage")
	}
	found := false
	for k, v := range how {
		if strings.HasSuffix(k, "/analyze") {
			found = strings.Contains(v, "Analyze approved for the first time: 1 h")
		}
	}
	if !found {
		t.Errorf("the analyze step's explanation: %v", how)
	}
}

func TestMetricsValueSettings(t *testing.T) {
	h, _ := newHub(t)
	if v := h.MetricsValue(); v.Currency != "USD" || v.PremiumPrice != defaultPremiumPrice || v.HourlyRate != 0 {
		t.Fatalf("defaults: %+v", v)
	}
	v, err := h.SaveMetricsValue(ValueSettings{HourlyRate: 85, Currency: "eur", PremiumPrice: 0.05, USDRate: 0.92})
	if err != nil || v.Currency != "EUR" || v.HourlyRate != 85 || v.USDRate != 0.92 {
		t.Fatalf("%+v %v", v, err)
	}
	for _, bad := range []ValueSettings{{HourlyRate: -1, Currency: "USD"}, {Currency: "dollars"}, {Currency: "USD", PremiumPrice: -2}} {
		if _, err := h.SaveMetricsValue(bad); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	if v := h.MetricsValue(); v.HourlyRate != 85 {
		t.Fatalf("kept: %+v", v)
	}
}

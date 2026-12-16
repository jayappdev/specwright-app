package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/dashboard"
)

// A filter narrows the rows and picks the results kept for its value of a
// flow input; a value with no results says so instead of showing another
// value's numbers, and Run again fills the input from the filter.
func TestDashboardFiltersAndVariants(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	runToEnd(t, h, "weekly", map[string]string{"n": "7"})
	runToEnd(t, h, "weekly", map[string]string{"n": "9"})
	d, _ := h.NewDashboard("Teams")
	d.Filters = []dashboard.Filter{
		{ID: "team", Label: "Team", Column: "team", Kind: "one"},
		{ID: "n", Label: "N", Kind: "one", Inputs: []dashboard.FilterInput{{Flow: "weekly", Input: "n"}}},
	}
	d.Pages[0].Tiles = []dashboard.Tile{
		{ID: "t1", Type: "stat", Value: "sum(open)", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}},
		{ID: "t2", Type: "table", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}},
	}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	stat := func(s dashboard.Scope) dashboard.TileView {
		t.Helper()
		v, err := h.DashboardView(d.ID, "", s)
		if err != nil {
			t.Fatal(err)
		}
		return v.Page.Tiles[0]
	}
	if v := stat(dashboard.Scope{}); v.Value != "11" {
		t.Fatalf("no filter: the newest run (9 + 2), got %+v", v)
	}
	one := func(id, val string) dashboard.Scope {
		return dashboard.Scope{Values: map[string]dashboard.FilterValue{id: {One: val}}}
	}
	if v := stat(one("n", "7")); v.Value != "9" {
		t.Fatalf("n = 7: the run for it (7 + 2), got %+v", v)
	}
	if v := stat(one("team", "Payments")); v.Value != "9" {
		t.Fatalf("team = Payments narrows the rows, got %+v", v)
	}
	if v := stat(one("n", "3")); v.State != "waiting" || v.Note != "No data for N = 3 yet: Weekly tickets has not run for it." || v.Action != "run" {
		t.Fatalf("a value with no run: %+v", v)
	}
	rows, _ := h.DashboardRows(d.ID, "t2", dashboard.RowQuery{Page: 1, Size: 10}, one("team", "Search"))
	if rows.Total != 1 || rows.Rows[0][0] != "Search" {
		t.Fatalf("rows narrowed: %+v", rows)
	}
	v, _ := h.DashboardView(d.ID, "", dashboard.Scope{})
	if len(v.Filters) != 2 || strings.Join(v.Filters[0].Choices, ",") != "Payments,Search" || v.Filters[0].Control != "segmented" {
		t.Fatalf("choices: %+v", v.Filters)
	}
	plan, _ := h.DashboardRunPlan(d.ID, "", "", one("n", "12"))
	if in := plan.Flows[0].Inputs; len(in) != 1 || in[0].Value != "12" || !in[0].Locked {
		t.Fatalf("the filter fills the input: %+v", plan.Flows[0])
	}
	runs, err := h.DashboardRunAgain(d.ID, "", "", map[string]map[string]string{"weekly": {"n": "12"}})
	if err != nil || len(runs.Runs) != 1 {
		t.Fatalf("run again: %v %v", runs, err)
	}
	for dl := time.Now().Add(5 * time.Second); time.Now().Before(dl) && stat(one("n", "12")).Value != "14"; time.Sleep(30 * time.Millisecond) {
	}
	if v := stat(one("n", "12")); v.Value != "14" {
		t.Fatalf("after the run for 12: %+v", v)
	}
}

// A click that runs a flow runs only a flow the dashboard's clicks name.
func TestDashboardRunFlowFromClick(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	d, _ := h.NewDashboard("Clicks")
	d.Pages[0].Tiles = []dashboard.Tile{{ID: "t1", Type: "table", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}}}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DashboardRunFlow(d.ID, "weekly", nil); err == nil {
		t.Fatal("no click names the flow: refused")
	}
	d.Pages[0].Tiles[0].Click = &dashboard.Click{Do: "run", Flow: "weekly", Values: map[string]string{"n": "{{row.open}}"}}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	run, err := h.DashboardRunFlow(d.ID, "weekly", map[string]string{"n": "4"})
	if err != nil || run == "" {
		t.Fatalf("run: %q %v", run, err)
	}
	st := waitFlow(t, h, run, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if st.Options.Inputs["n"] != "4" || st.Options.Trigger == nil || st.Options.Trigger.Kind != "dashboard" {
		t.Fatalf("the run: %+v", st.Options)
	}
}

package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
)

func TestDashboardRunAgainInBackground(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	d, _ := h.NewDashboard("Ops")
	d.Pages[0].Tiles = []dashboard.Tile{{Type: "stat", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}, Value: "sum(open)"}}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	plan, err := h.DashboardRunPlan(d.ID, "", "", dashboard.Scope{})
	if err != nil || len(plan.Flows) != 1 || plan.Flows[0].Skip != "" || !strings.Contains(plan.Say, "no AI cost") {
		t.Fatalf("plan: %+v %v", plan, err)
	}
	notes, unsub := h.Bus.Subscribe(16, func(e bus.Event) bool { return e.Type == "notify" })
	defer unsub()
	started, err := h.DashboardRunAgain(d.ID, "", "", nil)
	if err != nil || len(started.Runs) != 1 || !dashboard.ValidRunID(started.ID) {
		t.Fatalf("run again: %+v %v", started, err)
	}
	runs := started.Runs
	st := waitFlow(t, h, runs[0], func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	// the dashboard run is kept, with its flow run and how it went
	dr, err := h.DashboardRuns(d.ID)
	if err != nil || len(dr) != 1 || dr[0].ID != started.ID || dr[0].Why != "Run again" || len(dr[0].Flows) != 1 ||
		dr[0].Flows[0].Run != st.ID || dr[0].Flows[0].Name != st.FlowName || dr[0].Status != st.Status {
		t.Fatalf("dashboard runs: %+v %v", dr, err)
	}
	if !st.Options.Background || st.Options.Review != "marked" || st.Options.Trigger == nil || st.Options.Trigger.Kind != "dashboard" {
		t.Fatalf("options: %+v", st.Options)
	}
	select {
	case e := <-notes:
		if !strings.Contains(e.Summary, "Weekly tickets finished") || e.Data["link"] != "flowrun:"+st.ID {
			t.Fatalf("notify: %+v", e)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no notification for the background run")
	}
}

func TestDashboardRunPlanSkips(t *testing.T) {
	h, _ := newHub(t)
	f := flow.New("needs", "Needs input")
	f.Inputs = []flow.Input{{Name: "team", Type: "text", Required: true}}
	f.Nodes = append(f.Nodes, flow.Node{ID: "ask", Type: "ai", Prompt: "hi", X: 200, Publish: &flow.Publish{Name: "answer", Format: "text"}})
	f.Edges = []flow.Edge{{From: "start", To: "ask"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	d, _ := h.NewDashboard("Plan")
	d.Pages[0].Tiles = []dashboard.Tile{
		{Type: "text", Data: &dashboard.Binding{Flow: "needs", Dataset: "answer"}},
		{Type: "text", Data: &dashboard.Binding{Flow: "gone", Dataset: "x"}},
	}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	plan, _ := h.DashboardRunPlan(d.ID, "", "", dashboard.Scope{})
	// a text input is asked for in the form; a gone flow is skipped
	if len(plan.Flows) != 2 || plan.Flows[0].Skip != "" || len(plan.Flows[0].Inputs) != 1 || !plan.Flows[0].Inputs[0].Required || plan.Flows[1].Skip != "the flow is gone" {
		t.Fatalf("plan: %+v", plan)
	}
	if _, err := h.DashboardRunAgain(d.ID, "", "", nil); err == nil || !strings.Contains(err.Error(), "team is needed") {
		t.Fatalf("a required input left empty stops the flow: %v", err)
	}
	// a file with no default cannot be asked for here
	f.Inputs = []flow.Input{{Name: "doc", Type: "file", Required: true}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	plan, _ = h.DashboardRunPlan(d.ID, "", "", dashboard.Scope{})
	if !strings.Contains(plan.Flows[0].Skip, "no default") || plan.Say != "No flow can start now." {
		t.Fatalf("plan: %+v", plan)
	}
	if _, err := h.DashboardRunAgain(d.ID, "", "", nil); err != nil {
		t.Fatalf("nothing to start is not an error: %v", err)
	}
}

func TestDashboardSchedule(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	d, _ := h.NewDashboard("Timed")
	d.Pages[0].Tiles = []dashboard.Tile{{Type: "stat", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}}}
	d.Schedule = &dashboard.Schedule{Enabled: true, Schedule: flow.Schedule{Mode: "every", Every: 1, Unit: "minutes"}}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	bad := *d
	bad.Schedule = &dashboard.Schedule{Enabled: true, Schedule: flow.Schedule{Mode: "every"}}
	if _, err := h.SaveDashboard(bad); err == nil || !strings.Contains(err.Error(), "schedule") {
		t.Fatalf("a bad schedule is refused: %v", err)
	}
	root := h.Root()
	h.checkDashboardSchedules(root) // first pass: sets the next time
	ts := h.triggers(root)
	ts.mu.Lock()
	ts.get(dashTrigKey(d.ID)).NextRun = time.Now().Add(-time.Second)
	ts.mu.Unlock()
	h.checkDashboardSchedules(root)
	v, _ := h.DashboardView(d.ID, "", dashboard.Scope{})
	if v.Schedule == nil || v.Schedule.Runs != 1 || v.Schedule.NextRun.IsZero() {
		t.Fatalf("schedule: %+v", v.Schedule)
	}
	for dl := time.Now().Add(5 * time.Second); time.Now().Before(dl); time.Sleep(20 * time.Millisecond) {
		if dashboard.Latest(root, "weekly", "open-tickets") != nil {
			return
		}
	}
	t.Fatal("the scheduled run gave no data")
}

package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
)

// An alert fires once when a run's data crosses it (after two runs in a
// row when it says so), starts its flow with the alert's text, shows on
// the tile, and clears when the data is back to normal.
func TestDashboardAlerts(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	// the flow the alert starts
	f := flow.New("page-me", "Page me")
	f.Inputs = []flow.Input{{Name: "why", Type: "text"}}
	f.Nodes = append(f.Nodes, flow.Node{ID: "out", Type: "output", Format: "md", Template: "{{inputs.why}}", X: 200})
	f.Edges = []flow.Edge{{From: "start", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	sub, unsub := h.Bus.Subscribe(256, func(e bus.Event) bool { return e.Type == "notify" })
	defer unsub()
	d, _ := h.NewDashboard("Watch")
	d.Pages[0].Tiles = []dashboard.Tile{{ID: "t1", Type: "stat", Title: "Open", Value: "sum(open)", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}}}
	d.Alerts = []dashboard.Alert{
		{ID: "a1", Tile: "t1", When: "above", Value: 10, Severity: "critical", Notify: true, Flow: "page-me", Inputs: map[string]string{"why": "{{alert.text}}"}},
		{ID: "a2", Tile: "t1", When: "above", Value: 10, Severity: "warning", For: 2, Notify: true},
	}
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	state := func() map[string]*dashboard.AlertState { return loadAlertStates(h.Root(), d.ID) }
	// The alerts are checked after the run's dataset is saved, which is all
	// runToEnd waits for, so wait too until a1 has been checked for the run.
	checked := func(in map[string]string) {
		t.Helper()
		st := runToEnd(t, h, "weekly", in)
		for dl := time.Now().Add(5 * time.Second); time.Now().Before(dl); time.Sleep(20 * time.Millisecond) {
			if s := state()["a1"]; s != nil && s.LastRun == st.ID {
				return
			}
		}
		t.Fatalf("the alerts were not checked for run %s", st.ID)
	}
	checked(map[string]string{"n": "3"}) // 5: below
	if s := state(); s["a1"] == nil || s["a1"].Firing {
		t.Fatalf("not yet: %+v", s["a1"])
	}
	checked(map[string]string{"n": "20"}) // 22: above
	s := state()
	if !s["a1"].Firing || s["a2"].Firing || s["a1"].Text != "Open is 22, above 10." {
		t.Fatalf("a1 fires, a2 waits for a second run: %+v %+v", s["a1"], s["a2"])
	}
	// the run the alert started, by the id its history gives
	hist := s["a1"].History
	if len(hist) != 2 || hist[1].Kind != "flow" {
		t.Fatalf("history: %+v", hist)
	}
	id := hist[1].Text[strings.LastIndex(hist[1].Text, "(")+1 : len(hist[1].Text)-2]
	started := waitFlow(t, h, id, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	if started.Options.Inputs["why"] != "Open is 22, above 10." || started.Options.Trigger.Kind != "alert" {
		t.Fatalf("the alert's flow: %+v", started.Options)
	}
	v, _ := h.DashboardView(d.ID, "", dashboard.Scope{})
	if a := v.Page.Tiles[0].Alert; a == nil || a.Severity != "critical" {
		t.Fatalf("the tile shows it: %+v", a)
	}
	checked(map[string]string{"n": "30"}) // 32: still above
	s = state()
	if !s["a2"].Firing || len(s["a1"].History) != 2 { // fired, flow
		t.Fatalf("a2 after two runs; a1 fires once: %+v %+v", s["a2"], s["a1"].History)
	}
	if err := h.AckDashboardAlert(d.ID, "a1"); err != nil || !state()["a1"].Acked {
		t.Fatalf("ack: %v", err)
	}
	if err := h.SnoozeDashboardAlert(d.ID, "a2", 60); err != nil || !state()["a2"].Snoozed.After(time.Now()) {
		t.Fatalf("snooze: %v", err)
	}
	checked(map[string]string{"n": "1"}) // 3: normal
	s = state()
	if s["a1"].Firing || s["a1"].Acked || s["a1"].History[len(s["a1"].History)-1].Kind != "cleared" {
		t.Fatalf("cleared: %+v", s["a1"])
	}
	var notes []string
	for len(sub) > 0 {
		notes = append(notes, (<-sub).Summary)
	}
	if n := strings.Count(strings.Join(notes, "\n"), "Critical: Open"); n != 1 {
		t.Fatalf("one notification for a1, got %v", notes)
	}
	list, _ := h.DashboardAlerts(d.ID)
	if len(list) != 2 || list[1].Snoozed != true {
		t.Fatalf("the list: %+v", list)
	}
	refs, _ := h.FlowAlertTriggers("page-me")
	if len(refs) != 1 || refs[0].Dashboard != d.ID {
		t.Fatalf("refs: %+v", refs)
	}
}

func TestQuietHoursAndAge(t *testing.T) {
	q := &dashboard.QuietHours{From: "22:00", To: "07:00"}
	at := func(h, m int) time.Time { return time.Date(2026, 12, 16, h, m, 0, 0, time.Local) }
	if !q.Quiet(at(23, 0)) || !q.Quiet(at(6, 59)) || q.Quiet(at(7, 0)) || q.Quiet(at(12, 0)) {
		t.Fatal("quiet hours across midnight")
	}
	now := at(12, 0)
	tile := dashboard.Tile{Title: "Spend", Data: &dashboard.Binding{Flow: "f", Dataset: "d"}}
	hist := []dashboard.Record{{Format: "value", Value: 3.0, At: now.Add(-5 * time.Hour)}}
	f := dashboard.Evaluate(dashboard.Alert{When: "older", Value: 4}, tile, hist, now)
	if !f.Holds || !strings.Contains(f.Text, "5 hours old") {
		t.Fatalf("older: %+v", f)
	}
	hist = append(hist, dashboard.Record{Format: "value", Value: 2.0})
	if f := dashboard.Evaluate(dashboard.Alert{When: "changes", Value: 40}, tile, hist, now); !f.Holds || f.Text != "Spend went up 50% since the run before (2 to 3)." {
		t.Fatalf("changes: %+v", f)
	}
	rows := []dashboard.Record{{Format: "rows", Columns: []string{"room", "temp"}, Rows: []map[string]any{{"room": "201", "temp": 20.0}, {"room": "server", "temp": 31.0}}}}
	if f := dashboard.Evaluate(dashboard.Alert{When: "matches", Match: "temp > 30"}, tile, rows, now); !f.Holds || f.Text != "Spend: 1 row matches temp > 30 (first: server)." {
		t.Fatalf("matches: %+v", f)
	}
}

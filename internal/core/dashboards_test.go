package core

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
)

// a flow whose "table" step publishes a rows dataset, made from its input
func datasetFlow(t *testing.T, h *Hub) {
	t.Helper()
	f := flow.New("weekly", "Weekly tickets")
	f.Inputs = []flow.Input{{Name: "n", Label: "N", Type: "text"}}
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "table", Type: "transform", Title: "Open tickets", Op: "template", X: 200,
			Template: `[{"team":"Payments","open":{{inputs.n}}},{"team":"Search","open":2}]`,
			Publish:  &flow.Publish{Name: "open-tickets", Keep: 5}},
		flow.Node{ID: "out", Type: "output", Format: "md", Template: "{{steps.table}}", X: 400})
	f.Edges = []flow.Edge{{From: "start", To: "table"}, {From: "table", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
}

func runToEnd(t *testing.T, h *Hub, id string, in map[string]string) FlowRunState {
	t.Helper()
	st, err := h.RunFlow(id, FlowRunOptions{Review: "none", Inputs: in})
	if err != nil {
		t.Fatal(err)
	}
	st = waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	// the dataset is saved as the run is recorded, just after its state ends
	for dl := time.Now().Add(5 * time.Second); time.Now().Before(dl); time.Sleep(20 * time.Millisecond) {
		if a := dashboard.LastAttempt(h.Root(), id, "open-tickets"); a != nil && a.Run == st.ID {
			break
		}
	}
	return st
}

func TestDashboardFromARun(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	d, err := h.NewDashboard("Ops this week")
	if err != nil {
		t.Fatal(err)
	}
	bind := &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}
	d.Pages[0].Tiles = []dashboard.Tile{
		{Type: "stat", Title: "Open", Data: bind, Value: "sum(open)"},
		{Type: "chart", Title: "By team", Data: bind, By: "team", Value: "sum(open)"},
		{Type: "table", Data: bind},
		{Type: "status"},
	}
	if d, err = h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}

	// never run: every data tile says so, and offers to run it
	v, err := h.DashboardView(d.ID, "", dashboard.Scope{})
	if err != nil {
		t.Fatal(err)
	}
	if tv := v.Page.Tiles[0]; tv.State != "waiting" || tv.Action != "run" || !strings.Contains(tv.Note, "Weekly tickets has not run") {
		t.Fatalf("before any run: %+v", tv)
	}

	st := runToEnd(t, h, "weekly", map[string]string{"n": "5"})
	if st.Status != "done" {
		t.Fatalf("run: %s %s", st.Status, st.Error)
	}
	v, _ = h.DashboardView(d.ID, "", dashboard.Scope{})
	stat, chart, table, status := v.Page.Tiles[0], v.Page.Tiles[1], v.Page.Tiles[2], v.Page.Tiles[3]
	if stat.Value != "7" || stat.Note != "" || stat.Run != st.ID {
		t.Fatalf("stat: %+v", stat)
	}
	if len(chart.Points) != 2 || chart.Points[0].Value != 5 {
		t.Fatalf("chart: %+v", chart)
	}
	if table.Table == nil || table.Table.Total != 2 || strings.Join(table.Table.Columns, ",") != "team,open" {
		t.Fatalf("table: %+v", table.Table)
	}
	if len(status.Flows) != 1 || status.Flows[0].Name != "Weekly tickets" {
		t.Fatalf("status: %+v", status.Flows)
	}
	page, err := h.DashboardRows(d.ID, table.ID, dashboard.RowQuery{Page: 1, Size: 1, Sort: "open"}, dashboard.Scope{})
	if err != nil || page.Total != 2 || page.Rows[0][0] != "Search" {
		t.Fatalf("rows: %+v %v", page, err)
	}

	ds, _ := h.Datasets()
	if len(ds) != 1 || ds[0].Rows != 2 || ds[0].StepTitle != "Open tickets" {
		t.Fatalf("datasets: %+v", ds)
	}
	// a second run: the stat shows the change against the first
	st2 := runToEnd(t, h, "weekly", map[string]string{"n": "9"})
	v, _ = h.DashboardView(d.ID, "", dashboard.Scope{})
	if v.Page.Tiles[0].Value != "11" || v.Page.Tiles[0].Change == nil {
		t.Fatalf("second run's stat: %+v (run %s %s)", v.Page.Tiles[0], st2.Status, st2.Error)
	}

	rel, err := h.DashboardSnapshot(d.ID, SnapshotOptions{})
	if err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(filepath.Join(h.Root(), filepath.FromSlash(rel)))
	if !strings.Contains(string(b), "Ops this week") || !strings.Contains(string(b), ">11<") || strings.Contains(string(b), "<script") {
		t.Fatalf("snapshot %s:\n%s", rel, b)
	}
	if _, err := h.DashboardSnapshot(d.ID, SnapshotOptions{Format: "doc"}); err == nil {
		t.Fatal("a snapshot as doc should be refused")
	}
	// the tool names the dashboard and its pages as a person would
	res, err := h.toolSnapshot(context.Background(), builtin.SnapshotArgs{Dashboard: "ops this week", Format: "html", Pages: []string{d.Pages[0].Title}})
	if err != nil || res.Ext != "html" || !strings.Contains(string(res.Data), ">11<") {
		t.Fatalf("tool snapshot: %v %q", err, res.Ext)
	}
	if _, err := h.toolSnapshot(context.Background(), builtin.SnapshotArgs{Dashboard: d.ID, Pages: []string{"Nope"}}); err == nil {
		t.Fatal("an unknown page should be refused")
	}
	// Send it on a schedule: a flow that is off until you turn it on
	fid, err := h.DraftSendFlow(d.ID, SendPlan{Format: "pdf", Channel: "slack"})
	if err != nil {
		t.Fatal(err)
	}
	f, _ := h.LoadFlow(fid)
	if len(f.Triggers) != 1 || f.Triggers[0].Enabled || f.Triggers[0].Schedule.Days[0] != "mon" || len(f.Nodes) != 3 {
		t.Fatalf("send flow: %+v", f)
	}
	for _, is := range h.ValidateFlow(*f) {
		if is.Level == "error" {
			t.Fatalf("send flow issue: %+v", is)
		}
	}
}

func TestDatasetBadShapeKeepsLastGood(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	runToEnd(t, h, "weekly", map[string]string{"n": "4"})
	f, _ := h.LoadFlow("weekly")
	for i := range f.Nodes {
		if f.Nodes[i].ID == "table" {
			f.Nodes[i].Publish.Format = "value"
		}
	}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	st := runToEnd(t, h, "weekly", map[string]string{"n": "6"})
	a := dashboard.LastAttempt(h.Root(), "weekly", "open-tickets")
	if a == nil || a.Run != st.ID || a.Status != "bad-shape" {
		t.Fatalf("attempt: %+v", a)
	}
	tv := dashboard.Resolve(dashboard.Tile{ID: "x", Type: "table", Data: &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}},
		dashboard.Inputs{Rec: dashboard.Latest(h.Root(), "weekly", "open-tickets"), Attempt: a, Flow: dashboard.FlowInfo{ID: "weekly", Name: "Weekly tickets", Exists: true}, Now: time.Now()})
	if tv.Table == nil || tv.Table.Total != 2 || !strings.Contains(tv.Note, "not in the expected shape") {
		t.Fatalf("view: %+v", tv)
	}
}

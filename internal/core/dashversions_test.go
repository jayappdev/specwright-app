package core

import (
	"strings"
	"testing"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
)

// A dashboard made from a flow whose run failed shows the results of the
// version that fixed it (as Ask AI saves a fix: "… (v2)", the original
// kept), without the dashboard being changed.
func TestDashboardFollowsTheFixedVersion(t *testing.T) {
	h, _ := newHub(t)
	// a tool that fails, before the step that publishes: the run never
	// reaches it, as with a flow that cannot read its source
	if _, err := h.SaveExtension(extension.Extension{Name: "read-source", Desc: "Read", Lang: "Bash", Scope: "project", Approved: true, Command: "exit 3"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.ApproveExtension("read-source"); err != nil {
		t.Fatal(err)
	}
	broken := flow.New("weekly", "Weekly tickets")
	broken.Nodes = append(broken.Nodes,
		flow.Node{ID: "read", Type: "tool", Tool: "read-source", X: 100},
		flow.Node{ID: "table", Type: "transform", Title: "Open tickets", Op: "template", X: 200,
			Template: `[{"team":"Payments","open":4},{"team":"Search","open":2}]`, Publish: &flow.Publish{Name: "open-tickets", Keep: 5}},
		flow.Node{ID: "out", Type: "output", Format: "md", Template: "{{steps.table}}", X: 400})
	broken.Edges = []flow.Edge{{From: "start", To: "read"}, {From: "read", To: "table"}, {From: "table", To: "out"}}
	if _, err := h.SaveFlow(*broken); err != nil {
		t.Fatal(err)
	}
	d, err := h.NewDashboard("Ops")
	if err != nil {
		t.Fatal(err)
	}
	bind := &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}
	d.Pages[0].Tiles = []dashboard.Tile{{Type: "stat", Title: "Open", Data: bind, Value: "sum(open)"}, {Type: "status"}}
	if d, err = h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	runToEnd(t, h, "weekly", nil)
	v, _ := h.DashboardView(d.ID, "", dashboard.Scope{})
	if tv := v.Page.Tiles[0]; tv.State != "waiting" || tv.Value != "" {
		t.Fatalf("the original's run gave no data: %+v", tv)
	}

	fixed, _ := h.LoadFlow("weekly")
	// the fix: no longer reads through the failing tool
	fixed.Nodes = append(fixed.Nodes[:1], fixed.Nodes[2:]...)
	fixed.Edges = []flow.Edge{{From: "start", To: "table"}, {From: "table", To: "out"}}
	st, err := h.SaveFlowVersion("weekly", *fixed)
	if err != nil {
		t.Fatal(err)
	}
	v2 := st.Flow.ID
	if r := runToEnd(t, h, v2, nil); r.Status != "done" {
		t.Fatalf("the fixed version: %s %s", r.Status, r.Error)
	}

	v, _ = h.DashboardView(d.ID, "", dashboard.Scope{})
	stat, status := v.Page.Tiles[0], v.Page.Tiles[1]
	if stat.Value != "6" || stat.Flow != v2 || !strings.Contains(stat.FlowName, "(v2)") {
		t.Fatalf("the fixed version's data: %+v", stat)
	}
	if len(status.Flows) != 1 || status.Flows[0].ID != v2 {
		t.Fatalf("the runs tile follows too: %+v", status.Flows)
	}
	// only read that way: the dashboard itself still names the original
	if saved, _ := h.LoadDashboard(d.ID); saved.Pages[0].Tiles[0].Data.Flow != "weekly" {
		t.Fatalf("saved: %+v", saved.Pages[0].Tiles[0].Data)
	}

	// the original fails again: the fixed version's data still shows
	runToEnd(t, h, "weekly", nil)
	if v, _ = h.DashboardView(d.ID, "", dashboard.Scope{}); v.Page.Tiles[0].Value != "6" {
		t.Fatalf("after the original failed again: %+v", v.Page.Tiles[0])
	}
}

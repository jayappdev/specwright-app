package core

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/bus"
	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/extension"
	"workflowstudio/internal/flow"
)

// a dashboard over a flow that publishes its open tickets; ran once by Run
// again, so it has one dashboard run
func ticketBoardRun(t *testing.T) (*Hub, *dashboard.Dashboard, DashRunStarted) {
	t.Helper()
	h, _ := newHub(t)
	f := flow.New("tickets", "Ticket board")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "rows", Type: "transform", Title: "Open tickets", Op: "template", X: 200,
			Template: `[{"id":"A","team":"Ops"},{"id":"B","team":"Web"}]`, Publish: &flow.Publish{Name: "open-tickets"}},
		flow.Node{ID: "out", Type: "output", Format: "md", Template: "{{steps.rows}}", X: 400})
	f.Edges = []flow.Edge{{From: "start", To: "rows"}, {From: "rows", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	d, err := h.DashboardFromFlow("tickets")
	if err != nil {
		t.Fatal(err)
	}
	started, err := h.DashboardRunAgain(d.ID, "", "", nil)
	if err != nil || started.ID == "" {
		t.Fatalf("%+v %v", started, err)
	}
	waitFlow(t, h, started.Runs[0], func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	waitDataset(t, h, "tickets", "open-tickets", started.Runs[0])
	return h, d, started
}

func TestDashboardDesignOfARun(t *testing.T) {
	h, d, started := ticketBoardRun(t)
	ctx := context.Background()
	got, err := h.toolDashboardDesign(ctx, builtin.DesignArgs{Dashboard: d.Name, Run: started.ID})
	if err != nil {
		t.Fatal(err)
	}
	var out struct {
		Dashboard dashboard.Dashboard `json:"dashboard"`
		Run       DashRunView         `json:"run"`
		Data      []designData        `json:"data"`
		How       string              `json:"howToChange"`
	}
	if err := json.Unmarshal([]byte(got), &out); err != nil {
		t.Fatal(err)
	}
	if out.Dashboard.ID != d.ID || out.Run.ID != started.ID || out.Run.Status != "done" || len(out.Data) != 1 ||
		!out.Data[0].FromThisRun || out.Data[0].Rows != 2 || !strings.Contains(out.How, "dashboard_edit") ||
		!strings.Contains(got, `"recentRuns"`) {
		t.Fatalf("%s", got)
	}
	// dashboard_data reads the same run
	rows, err := h.toolDashboardData(ctx, builtin.DataArgs{Dashboard: d.ID, Dataset: "open-tickets", Run: started.ID})
	if err != nil || !strings.Contains(rows, `"team":"Web"`) {
		t.Fatalf("%s %v", rows, err)
	}
	if _, err := h.toolDashboardDesign(ctx, builtin.DesignArgs{Dashboard: d.ID, Run: "dr-20200101-000000-0000"}); err == nil {
		t.Fatal("a run that is not kept")
	}
}

func TestDashboardEditByAI(t *testing.T) {
	h, d, _ := ticketBoardRun(t)
	ctx := context.Background()
	ch, unsub := h.Bus.Subscribe(64, func(e bus.Event) bool { return e.Type == "dashboard.saved" })
	defer unsub()
	// the AI adds a text tile and renames the dashboard
	nd := *d
	nd.Name = "Tickets now"
	nd.Pages = append([]dashboard.Page(nil), d.Pages...)
	nd.Pages[0].Tiles = append(append([]dashboard.Tile(nil), d.Pages[0].Tiles...), dashboard.Tile{ID: "t99", Type: "text", Text: "Open: {{count}}"})
	nd.ID = "something-else" // ignored: it changes this dashboard
	design, _ := json.Marshal(nd)
	msg, err := h.toolDashboardEdit(ctx, builtin.EditArgs{Dashboard: d.ID, Design: design, Change: "Added a line with the count"})
	if err != nil || !strings.Contains(msg, "Versions") {
		t.Fatalf("%s %v", msg, err)
	}
	saved, _ := dashboard.Load(h.Root(), d.ID)
	if saved.Name != "Tickets now" || len(saved.Pages[0].Tiles) != len(d.Pages[0].Tiles)+1 {
		t.Fatalf("%+v", saved)
	}
	vs, _ := h.DashboardVersions(d.ID)
	if len(vs) < 2 || !strings.Contains(vs[0].Change, "Changed by the AI in Ask AI: Added a line with the count") {
		t.Fatalf("versions: %+v", vs)
	}
	if e := <-ch; e.Data["dashboard"] != d.ID {
		t.Fatalf("%+v", e)
	}
	// a design that does not check is not saved, and keeps no version
	bad := []byte(`{"name": "x", "pages": [{"id": "p1", "title": "P", "tiles": [{"id": "t1", "type": "nonsense"}]}]}`)
	if _, err := h.toolDashboardEdit(ctx, builtin.EditArgs{Dashboard: d.ID, Design: bad, Change: "x"}); err == nil {
		t.Fatal("a bad design is refused")
	}
	if vs2, _ := h.DashboardVersions(d.ID); len(vs2) != len(vs) {
		t.Fatal("no version for a refused design")
	}
}

// The dashboard tools, listed in full when a dashboard is connected, are
// built-ins; only dashboard_edit changes anything.
func TestDashboardToolsListed(t *testing.T) {
	for _, n := range extension.DashboardTools {
		i := slices.IndexFunc(builtin.Tools(), func(tl builtin.Tool) bool { return tl.Name == n })
		if i < 0 {
			t.Fatal(n)
		}
		if ro := builtin.Tools()[i].ReadOnly; ro != (n != "dashboard_edit") {
			t.Fatalf("%s read-only: %v", n, ro)
		}
	}
}

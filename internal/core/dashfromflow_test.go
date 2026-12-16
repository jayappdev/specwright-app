package core

import (
	"strings"
	"testing"
	"time"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
)

func TestDashboardFromFlow(t *testing.T) {
	h, _ := newHub(t)
	f := flow.New("tickets", "Ticket board")
	f.Nodes = append(f.Nodes,
		flow.Node{ID: "rows", Type: "transform", Title: "Open tickets", Op: "template", X: 200,
			Template: `[{"id":"A","team":"Ops","age":3},{"id":"B","team":"Ops","age":1},{"id":"C","team":"Web","age":7}]`,
			Publish:  &flow.Publish{Name: "open-tickets"}},
		flow.Node{ID: "total", Type: "transform", Title: "Open now", Op: "template", X: 200, Y: 100,
			Template: `3`, Publish: &flow.Publish{Name: "open-count", Format: "value"}},
		flow.Node{ID: "out", Type: "output", Format: "md", Template: "{{steps.rows}}", X: 400})
	f.Edges = []flow.Edge{{From: "start", To: "rows"}, {From: "start", To: "total"}, {From: "rows", To: "out"}, {From: "total", To: "out"}}
	if _, err := h.SaveFlow(*f); err != nil {
		t.Fatal(err)
	}
	// before any run: no columns yet, so no chart
	d, err := h.DashboardFromFlow("tickets")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, x := range d.Pages[0].Tiles {
		kinds = append(kinds, x.Type)
	}
	if d.Name != "Ticket board" || strings.Join(kinds, " ") != "stat stat status table" {
		t.Fatalf("before a run: %s %v", d.Name, kinds)
	}
	// titles in words: the count of a table's rows says what it counts
	if tl := d.Pages[0].Tiles[0].Title; tl != "Number of open tickets" {
		t.Fatalf("count title %q", tl)
	}
	if vs, _ := h.DashboardVersions(d.ID); len(vs) != 1 || !strings.Contains(vs[0].Change, "Made from the flow") {
		t.Fatalf("versions: %+v", vs)
	}

	st, err := h.RunFlow("tickets", FlowRunOptions{Review: "none"})
	if err != nil {
		t.Fatal(err)
	}
	waitFlow(t, h, st.ID, func(s FlowRunState) bool { return s.Status == "done" || s.Status == "failed" })
	waitDataset(t, h, "tickets", "open-tickets", st.ID)

	d2, err := h.DashboardFromFlow("tickets")
	if err != nil || d2.ID == d.ID {
		t.Fatalf("second: %v %v", d2, err)
	}
	chart := d2.Pages[0].Tiles[3]
	if chart.Type != "chart" || chart.By != "team" {
		t.Fatalf("after a run, a chart by team: %+v", d2.Pages[0].Tiles)
	}
	v, _ := h.DashboardView(d2.ID, "", dashboard.Scope{})
	if v.Page.Tiles[0].Value != "3" || v.Page.Tiles[1].Value != "3" {
		t.Fatalf("view: %+v / %+v", v.Page.Tiles[0], v.Page.Tiles[1])
	}

	// a flow that publishes nothing
	g := flow.New("plain", "Plain")
	if _, err := h.SaveFlow(*g); err != nil {
		t.Fatal(err)
	}
	if _, err := h.DashboardFromFlow("plain"); err == nil || !strings.Contains(err.Error(), "Publish as a dataset") {
		t.Fatalf("plain: %v", err)
	}
}

func TestDesignPromptTeachesPublish(t *testing.T) {
	p := designPrompt(DesignRequest{Prompt: "a weekly ticket dashboard"}, nil, nil, nil)
	if !strings.Contains(p, `"publish": {"name"`) || !strings.Contains(p, "dashboards show") {
		t.Fatalf("the designer should be told about publishing:\n%s", p)
	}
}

// waitDataset waits until a run's dataset is saved (just after its state ends).
func waitDataset(t *testing.T, h *Hub, flowID, name, run string) {
	t.Helper()
	for i := 0; i < 250; i++ {
		if a := dashboard.LastAttempt(h.Root(), flowID, name); a != nil && a.Run == run {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("no dataset %s from run %s", name, run)
}

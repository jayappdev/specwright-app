package core

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"workflowstudio/internal/builtin"
	"workflowstudio/internal/chat"
	"workflowstudio/internal/dashboard"
)

// opsBoard: a dashboard on the weekly flow's dataset, after one run.
func opsBoard(t *testing.T, h *Hub) *dashboard.Dashboard {
	t.Helper()
	old := gitUserName
	gitUserName = func(context.Context, []string) string { return "Ada" }
	t.Cleanup(func() { gitUserName = old })
	datasetFlow(t, h)
	runToEnd(t, h, "weekly", map[string]string{"n": "5"})
	d, err := h.NewDashboard("Ops")
	if err != nil {
		t.Fatal(err)
	}
	bind := &dashboard.Binding{Flow: "weekly", Dataset: "open-tickets"}
	d.Filters = []dashboard.Filter{{ID: "team", Label: "Team", Column: "team", Kind: "one"}}
	d.Pages[0].Tiles = []dashboard.Tile{
		{ID: "t1", Type: "stat", Title: "Open", Data: bind, Value: "sum(open)"},
		{ID: "t2", Type: "chart", Title: "By team", Data: bind, By: "team", Value: "sum(open)"},
	}
	if d, err = h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	return d
}

func TestDashboardVersionsNotesPins(t *testing.T) {
	h, _ := newHub(t)
	d := opsBoard(t, h)

	// versions: made, then each save, with what changed
	d.Pages[0].Tiles[1].Chart = "line"
	d.Pages = append(d.Pages, dashboard.Page{ID: "p2", Title: "Building", Tiles: []dashboard.Tile{}})
	if _, err := h.SaveDashboard(*d); err != nil {
		t.Fatal(err)
	}
	vs, _ := h.DashboardVersions(d.ID)
	if len(vs) != 3 || vs[2].Change != "Made the dashboard." || !strings.Contains(vs[0].Change, "New page Building") ||
		!strings.Contains(vs[0].Change, "By team: bar → line") || vs[0].Author != "Ada" {
		t.Fatalf("versions: %+v", vs)
	}
	got, err := h.RestoreDashboardVersion(d.ID, vs[1].ID)
	if err != nil || len(got.Pages) != 1 || got.Pages[0].Tiles[1].Chart != "bar" {
		t.Fatalf("restore: %+v %v", got, err)
	}
	if vs, _ = h.DashboardVersions(d.ID); len(vs) != 4 || !strings.HasPrefix(vs[0].Change, "Restored the version of") {
		t.Fatalf("after restore: %+v", vs)
	}
	if _, err := h.RestoreDashboardVersion(d.ID, "../../etc"); err == nil {
		t.Fatal("a version outside the folder should be refused")
	}

	// notes: on a tile and on a point, shown until their day; kept apart
	// from versions
	n, err := h.AddDashboardNote(d.ID, dashboard.Note{Tile: "t2", Point: "Payments", Text: "The outage"})
	if err != nil || n.ID != "n1" || n.Author != "Ada" {
		t.Fatalf("note: %+v %v", n, err)
	}
	if _, err := h.AddDashboardNote(d.ID, dashboard.Note{Tile: "t1", Text: "Old", Until: "2020-01-01"}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.AddDashboardNote(d.ID, dashboard.Note{Tile: "nope", Text: "x"}); err == nil {
		t.Fatal("a note on no tile should be refused")
	}
	v, _ := h.DashboardView(d.ID, "", dashboard.Scope{})
	if len(v.Page.Tiles[1].Notes) != 1 || len(v.Page.Tiles[0].Notes) != 0 {
		t.Fatalf("notes in view: %+v / %+v", v.Page.Tiles[0].Notes, v.Page.Tiles[1].Notes)
	}
	html, _ := h.SnapshotHTML(d.ID, SnapshotOptions{})
	if !strings.Contains(html, "The outage") {
		t.Fatal("the snapshot should show the note")
	}
	if html, _ = h.SnapshotHTML(d.ID, SnapshotOptions{NoNotes: true}); strings.Contains(html, "The outage") {
		t.Fatal("notes left out should not show")
	}
	if err := h.RemoveDashboardNote(d.ID, "n1"); err != nil {
		t.Fatal(err)
	}

	// pins: a tile and a page on Home, live; a gone tile is marked
	if err := h.PinDashboard(Pin{Dashboard: d.ID, Page: "p1", Tile: "t1"}); err != nil {
		t.Fatal(err)
	}
	if err := h.PinDashboard(Pin{Dashboard: d.ID, Page: "p1"}); err != nil {
		t.Fatal(err)
	}
	_ = h.PinDashboard(Pin{Dashboard: d.ID, Page: "p1"}) // twice: once
	if err := h.PinDashboard(Pin{Dashboard: d.ID, Page: "p9"}); err == nil {
		t.Fatal("a pin on no page should be refused")
	}
	pins, _ := h.DashboardPins()
	if len(pins) != 2 || pins[0].Tile == nil || pins[0].Tile.Value != "7" || pins[1].Tiles != 2 || pins[1].PageTitle != "Overview" {
		t.Fatalf("pins: %+v", pins)
	}
	d2, _ := h.LoadDashboard(d.ID)
	d2.Pages[0].Tiles = d2.Pages[0].Tiles[1:]
	if _, err := h.SaveDashboard(*d2); err != nil {
		t.Fatal(err)
	}
	if pins, _ = h.DashboardPins(); !pins[0].Missing {
		t.Fatalf("a removed tile's pin should be marked: %+v", pins[0])
	}
	if err := h.UnpinDashboard(Pin{Dashboard: d.ID, Page: "p1", Tile: "t1"}); err != nil {
		t.Fatal(err)
	}
	if err := h.DeleteDashboard(d.ID); err != nil {
		t.Fatal(err)
	}
	if pins, _ = h.DashboardPins(); len(pins) != 0 {
		t.Fatalf("a deleted dashboard's pins should go: %+v", pins)
	}
	if len(dashboard.Versions(h.Root(), d.ID)) != 0 {
		t.Fatal("a deleted dashboard's versions should go")
	}
}

func TestDashboardAskAndData(t *testing.T) {
	h, _ := newHub(t)
	d := opsBoard(t, h)
	out, err := h.toolDashboardData(context.Background(), builtin.DataArgs{Dashboard: "Ops", Dataset: "weekly/open-tickets", Filters: map[string]any{"Team": "Search"}})
	var rows []map[string]any
	if err != nil || json.Unmarshal([]byte(out), &rows) != nil || len(rows) != 1 || rows[0]["team"] != "Search" {
		t.Fatalf("data: %s %v", out, err)
	}
	if _, err := h.toolDashboardData(context.Background(), builtin.DataArgs{Dashboard: d.ID, Dataset: "other/x"}); err == nil {
		t.Fatal("a dataset the dashboard does not read should be refused")
	}
	fid, err := h.DashboardChatflow(d.ID)
	if err != nil {
		t.Fatal(err)
	}
	f, _ := h.LoadFlow(fid)
	if !f.IsChatflow() || len(f.Nodes) != 3 || f.Nodes[1].Tool != "builtin:dashboard_data" {
		t.Fatalf("chatflow: %+v", f.Nodes)
	}
	for _, is := range h.ValidateFlow(*f) {
		if is.Level == "error" {
			t.Fatalf("chatflow issue: %+v", is)
		}
	}
	// made again: the same flow, brought up to date
	if again, _ := h.DashboardChatflow(d.ID); again != fid {
		t.Fatalf("again: %s, want %s", again, fid)
	}
	// The filters are typed as plain lines, naming the dashboard's own
	// filters; one it does not have is refused before a session is made.
	if f.Inputs[0].Type != "multiline" || !strings.Contains(f.Inputs[0].Description, "Team") {
		t.Fatalf("filters input: %+v", f.Inputs[0])
	}
	for _, in := range []string{"", "Team: Search", `{"team": "Search"}`} {
		s, err := h.StartChatSession(fid, map[string]string{"filters": in})
		if err != nil {
			t.Fatalf("%q: %v", in, err)
		}
		if got := waitChat(t, h, fid, s.ID, func(x chat.Session) bool { return x.Status != "setup" }); got.Status != "ready" {
			t.Fatalf("%q: %s %s", in, got.Status, got.Error)
		}
	}
	for _, in := range []string{"Folder Discovery", "Region: EU"} {
		if _, err := h.StartChatSession(fid, map[string]string{"filters": in}); err == nil || !strings.Contains(err.Error(), "Team") {
			t.Fatalf("%q should be refused, naming Team: %v", in, err)
		}
	}
}

func TestDescribeDashboard(t *testing.T) {
	h, _ := newHub(t)
	datasetFlow(t, h)
	runToEnd(t, h, "weekly", map[string]string{"n": "5"})
	s := &scripted{replies: []string{"Here it is:\n```json\n" + `{"name": "Tickets", "pages": [{"title": "This week", "tiles": [
		{"type": "stat", "title": "Open", "dataset": "weekly/open-tickets", "value": "sum(open)", "w": 3},
		{"type": "chart", "title": "By team", "dataset": "weekly/open-tickets", "chart": "bar", "by": "team", "value": "sum(open)"},
		{"type": "table", "title": "Builds", "dataset": "ci/builds"},
		{"type": "stat", "title": "Bad", "dataset": "weekly/open-tickets", "value": "median(open)"}]}],
		"missing": ["Build status: no dataset; the CI flow's last step could publish it."]}` + "\n```"}}
	h.Agents.Add(s)
	h.mu.Lock()
	h.agentName = "scripted"
	h.mu.Unlock()
	res, err := h.DescribeDashboard("Open tickets by team and the builds")
	if err != nil {
		t.Fatal(err)
	}
	d := res.Dashboard
	if d == nil || d.Name != "Tickets" || len(d.Pages[0].Tiles) != 2 || len(res.Notes) != 3 {
		t.Fatalf("draft: %+v notes %q", d, res.Notes)
	}
	if !strings.Contains(s.prompts[0], "weekly/open-tickets") || !strings.Contains(s.prompts[0], "Open tickets by team") {
		t.Fatalf("prompt:\n%s", s.prompts[0])
	}
	if v, _ := h.DashboardView(d.ID, "", dashboard.Scope{}); v.Page.Tiles[0].Value != "7" {
		t.Fatalf("the draft's stat: %+v", v.Page.Tiles[0])
	}
}

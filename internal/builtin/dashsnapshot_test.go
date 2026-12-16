package builtin

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestDashboardSnapshotTool(t *testing.T) {
	b, root := box(t)
	callErr(t, b, "dashboard_snapshot", map[string]any{"dashboard": "ops"}) // no hook
	var got SnapshotArgs
	b.snapshot = func(_ context.Context, a SnapshotArgs) (SnapshotResult, error) {
		got = a
		return SnapshotResult{Data: []byte("%PDF-1.7"), Ext: a.Format, Name: "ops"}, nil
	}
	old := shotNow
	shotNow = func() time.Time { return time.Date(2026, 12, 15, 9, 30, 0, 0, time.UTC) }
	t.Cleanup(func() { shotNow = old })

	out := call(t, b, "dashboard_snapshot", map[string]any{"dashboard": "Ops", "pages": "Summary, Floor 2",
		"filters": `{"team": ["Ops", "Web"]}`, "output": "json"})
	var res struct {
		Path   string `json:"path"`
		Format string `json:"format"`
	}
	if err := json.Unmarshal([]byte(out), &res); err != nil || res.Path != "out/dashboards/ops-20261215-093000.pdf" || res.Format != "pdf" {
		t.Fatalf("out = %q", out)
	}
	if got.Dashboard != "Ops" || len(got.Pages) != 2 || got.Pages[1] != "Floor 2" || len(got.Filters["team"].([]any)) != 2 {
		t.Fatalf("args = %+v", got)
	}
	if b, err := os.ReadFile(filepath.Join(root, "out", "dashboards", "ops-20261215-093000.pdf")); err != nil || string(b) != "%PDF-1.7" {
		t.Fatalf("file: %q %v", b, err)
	}
	// a path must match the format, and stays in the workspace
	callErr(t, b, "dashboard_snapshot", map[string]any{"dashboard": "ops", "format": "png", "path": "x.pdf"})
	callErr(t, b, "dashboard_snapshot", map[string]any{"dashboard": "ops", "path": "../x.pdf"})
	callErr(t, b, "dashboard_snapshot", map[string]any{"dashboard": "ops", "filters": "team=Ops"})
}

func TestDashboardDataTool(t *testing.T) {
	b, _ := box(t)
	callErr(t, b, "dashboard_data", map[string]any{"dashboard": "ops", "dataset": "x"}) // no hook
	var got DataArgs
	b.data = func(_ context.Context, a DataArgs) (string, error) {
		got = a
		return `[{"team":"Ops"}]`, nil
	}
	if out := call(t, b, "dashboard_data", map[string]any{"dashboard": "Ops", "dataset": "weekly/open", "filters": `{"team":"Ops"}`}); out != `[{"team":"Ops"}]` {
		t.Fatalf("out = %q", out)
	}
	if got.Dataset != "weekly/open" || got.Filters["team"] != "Ops" {
		t.Fatalf("args = %+v", got)
	}
	callErr(t, b, "dashboard_data", map[string]any{"dashboard": "ops"}) // no dataset
}

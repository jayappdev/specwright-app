package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"workflowstudio/internal/dashboard"
	"workflowstudio/internal/flow"
)

func TestDashboardsAndSnapshot(t *testing.T) {
	ws, st := flowWorkspace(t)
	f, err := flow.Load(ws, "shout")
	if err != nil {
		t.Fatal(err)
	}
	for i := range f.Nodes {
		if f.Nodes[i].ID == "up" {
			f.Nodes[i].Publish = &flow.Publish{Name: "loud", Format: "text"}
		}
	}
	if err := flow.Save(ws, f); err != nil {
		t.Fatal(err)
	}
	d, err := dashboard.New(ws, "Loud things")
	if err != nil {
		t.Fatal(err)
	}
	d.Pages[0].Tiles = []dashboard.Tile{{Type: "text", Title: "Latest", Data: &dashboard.Binding{Flow: "shout", Dataset: "loud"}}}
	if err := dashboard.Save(ws, d); err != nil {
		t.Fatal(err)
	}
	base := []string{"-agent", "mock", "-workspace", ws, "-store", st, "-permissions", "deny"}
	if code, out := headless(t, append(base, "-dashboards")...); code != 0 || !strings.Contains(out, "loud-things") || !strings.Contains(out, "shout/loud   no data yet") {
		t.Fatalf("-dashboards: %d\n%s", code, out)
	}
	if code, out := headless(t, append(base, "-flow", "shout", "-input", "text=hello", "-approve", "auto")...); code != 0 {
		t.Fatalf("run: %d\n%s", code, out)
	}
	file := filepath.Join(t.TempDir(), "snap.html")
	if code, out := headless(t, append(base, "-snapshot", "Loud things", "-out", file)...); code != 0 {
		t.Fatalf("-snapshot: %d\n%s", code, out)
	}
	b, _ := os.ReadFile(file)
	if !strings.Contains(string(b), "HELLO") || !strings.Contains(string(b), "Loud things") {
		t.Fatalf("snapshot:\n%s", b)
	}
	if code, out := headless(t, append(base, "-refresh", "loud-things")...); code != 0 || !strings.Contains(out, "Loud things › Overview") || !strings.Contains(out, "HELLO") {
		t.Fatalf("-refresh: %d\n%s", code, out)
	}
}
